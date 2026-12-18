package world

import (
	"context"
	"encoding/json"
	"fmt"
)

// 宠物深度经济流转系统（单机可玩性核心，入口：24H 大厅「精华回收所」NPC（2026-11-27 从培育大师拆出，原叫宠物经济中心）或 /ps_petbox）：
//   1. 宠物仓库只有一个：原版的宠物寄放栏（账号共用的随身寄放，stash.go），原版宠物店 NPC 与 ESC 随身寄放看到的是同一批宠物；
//      单机版容量 psPetPoolMax（60，照原本随身 60 格宠仓那个较大的容量）。旧档的随身宠仓（ps_peteco 的 box）登入时整批搬进寄放栏。
//   2. 宠物精华回收所：Lv120+ 自己养上来的宠回收成精华，只做这一件事（2026-11-27 起「精华商店」拿掉：回炉、限定 T 技在宠物培育大师，
//      玛蕾菲雅在玛蕾菲雅精华专柜）。
//   极品寄售行、在线牧场 2026-11-27 用户定删掉；旧档还挂在寄售栏、派遣中的宠物上线时原样放回寄放栏（psOnLogin），不发补偿。
//   驯兽师悬赏榜（每日 3 单）同日重做成「悬赏官」（psbounty.go，渔村羽毛店旁的石墙里）：旧档 ps_peteco 里的 bounty 状态读进来直接忽略，下次存档时消失。

const (
	psPetPoolMax = 60 // 单机版宠物寄放栏容量（petshop.go poolLimit）

	// 9320 是已删的宠物经济中心主选单，9321～9323 是已并进宠物寄放栏的随身 60 格宠仓选单，9324～9327 是已删的极品寄售行、
	// 9328 是已删的驯兽师悬赏榜（现在的悬赏官用 9340～9342）、9332、9333 是已删的在线牧场选单、9329 是已删的回收所主选单、
	// 9331 是已删的精华商店，别再用
	psSeqGeneExtract = 9330 // 精华回收所（NPC 与 /ps_petbox 的第一层）
)

// psConsignEntry 旧档的极品寄售单（寄售已删）：只读来把宠物放回寄放栏。
type psConsignEntry struct {
	Pet *Pet `json:"pet"`
}

// psRanchSlot 旧档的在线牧场派遣（牧场已删）：只读来把宠物放回寄放栏。
type psRanchSlot struct {
	Pet *Pet `json:"pet"`
}

type psPetEcoData struct {
	Box         []*Pet           `json:"box,omitempty"` // 旧档的随身 60 格宠仓，登入时搬进宠物寄放栏（psMigratePetBox），之后永远是空的
	GeneEssence int              `json:"gene"`
	Consign     []psConsignEntry `json:"consign,omitempty"` // 旧档的寄售单，登入时放回寄放栏（psMigrateConsign），之后永远是空的
	Bty         psBountyRec      `json:"bty"`               // 悬赏官的完成记录（psbounty.go）；旧档的 "bounty"（每天 3 单）不再读，下次存档就没了
	Ranch       []psRanchSlot    `json:"ranch,omitempty"`   // 旧档的牧场派遣，登入时放回寄放栏（psMigrateRanch），之后永远是空的
}

func psPetEcoKey(p *entity) string { return fmt.Sprintf("ps_peteco:%d", p.char.ID) }

func (w *World) loadPetEco(p *entity) *psPetEcoData {
	d := &psPetEcoData{}
	raw, err := w.db.GetKV(context.Background(), psPetEcoKey(p))
	if err == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), d)
	}
	p.setEssenceCache(d.GeneEssence)
	return d
}

func (w *World) savePetEco(p *entity, d *psPetEcoData) {
	b, err := json.Marshal(d)
	if err != nil {
		return
	}
	_ = w.db.PutKV(context.Background(), psPetEcoKey(p), string(b))
	p.setEssenceCache(d.GeneEssence)
	if !p.isClone && p.client != nil {
		w.sendStatus(p)
	}
}

// ---------------- 登入 / 登出：旧宠仓、旧牧场搬家 ----------------

// psOnLogin 私服角色上线：发新手礼包、把旧档随身宠仓、寄售栏、牧场派遣中的宠物搬进宠物寄放栏。
func (w *World) psOnLogin(e *entity) {
	w.migrateVouchersX10(e) // 点券压缩 10 倍：老存档的点券折算一次（psvoucher.go）；要在新手礼包之前
	w.grantBornStarterKit(e)
	if !w.PrivateServer || e.isClone {
		return
	}
	d := w.loadPetEco(e)
	moved := w.psMigratePetBox(e, d)
	ranch := w.psMigrateRanch(e, d) + w.psMigrateConsign(e, d)
	if moved+ranch == 0 {
		return
	}
	w.psSaveEcoAtomic(e, d) // 宠物寄放栏与 KV 同一次写入；宠物栏、寄放栏稍后由上线流程送出
	if moved > 0 {
		w.sysMsg(e, fmt.Sprintf("【宠物仓库合并】随身宠仓的 %d 只宠物已搬进宠物寄放栏（原版宠物店与 ESC 随身寄放共用，现有 %d / %d 只）。",
			moved, w.poolPetCount(e), w.poolLimit(e)), colorYellow)
	}
	if ranch > 0 {
		w.sysMsg(e, fmt.Sprintf("【寄售行、在线牧场已关闭】寄售中、派遣中的 %d 只宠物已原样回到宠物寄放栏（现有 %d / %d 只）。", ranch, w.poolPetCount(e), w.poolLimit(e)), colorYellow)
	}
}

// psOnLogout 私服角色下线（在线牧场删掉后没有要记的事；留着给上线 / 下线的呼叫处）。
func (w *World) psOnLogout(e *entity) {}

// psMigratePetBox 把旧档随身宠仓（d.Box）整批搬进宠物寄放栏，回传搬了几只（呼叫的人负责 psCommitEco 一起存）。
// 两边原有的宠物都保住：合起来超过容量也照搬（只是满了不能再寄放），绝不丢、不复制。
func (w *World) psMigratePetBox(e *entity, d *psPetEcoData) int {
	n := 0
	w.stashEdit(e, func(s *acctStash) bool {
		for _, pt := range d.Box {
			if pt != nil {
				s.Pets = append(s.Pets, pt)
				n++
			}
		}
		return n > 0
	})
	d.Box = nil
	return n
}

// psMigrateRanch 在线牧场删掉了：旧档派遣中的宠物原样放回宠物寄放栏（不发奖励），回传几只。
// 和旧宠仓搬家一样，寄放栏满了也照放（超过容量只是不能再寄放），绝不丢、不复制；呼叫的人负责一起存（清掉牧场 KV）。
func (w *World) psMigrateRanch(e *entity, d *psPetEcoData) int {
	n := 0
	w.stashEdit(e, func(s *acctStash) bool {
		for _, r := range d.Ranch {
			if r.Pet != nil {
				s.Pets = append(s.Pets, r.Pet)
				n++
			}
		}
		return n > 0
	})
	d.Ranch = nil
	return n
}

// psMigrateConsign 极品寄售行删掉了：旧档还挂在寄售栏的宠物原样放回宠物寄放栏（不发补偿），回传几只。规则同 psMigrateRanch。
func (w *World) psMigrateConsign(e *entity, d *psPetEcoData) int {
	n := 0
	w.stashEdit(e, func(s *acctStash) bool {
		for _, c := range d.Consign {
			if c.Pet != nil {
				s.Pets = append(s.Pets, c.Pet)
				n++
			}
		}
		return n > 0
	})
	d.Consign = nil
	return n
}

// openPetEcoHub 精华回收所的入口（NPC 与 /ps_petbox）：只做回收一件事，直接开回收的表。
func (w *World) openPetEcoHub(p *entity) {
	w.openGeneExtractList(p, w.loadPetEco(p))
}

func (w *World) handlePetEcoReply(p *entity, seq, button int, rawData string) bool {
	if seq != psSeqGeneExtract {
		return false
	}
	if button&(BtnCancel|BtnPrev) != 0 {
		return true
	}
	// 回收所是原版道具店样式的清单（psshopwin.go；pswin2_pet.go 登记）：点一只宠物 → 确认窗
	return w.psShopTableReply(p, nil, seq, button, rawData)
}

// ---------------- 会交出宠物的几项：预览与成交共用的 plan ----------------

// planRecycle 精华回收所：Lv120+ 自己养上来的宠物分解成精华（数目和 ASSA 分解同一个算式 calcPetRecycleEssence）。
func (w *World) planRecycle(p *entity, slot int, pt *Pet) psDealPlan {
	if p.pets.Pets[slot] != pt {
		return psDealFail(w, p, "【宠物回收】宠物栏变了，请重新选择。")
	}
	if why := psPetRefuse(p, slot); why != "" {
		return psDealFail(w, p, "【宠物回收】"+why)
	}
	if slot == p.pets.Battle {
		return psDealFail(w, p, "【宠物回收】出战中的宠物不能回收，请先把它换下来。")
	}
	if pt.Level < 120 {
		return psDealFail(w, p, fmt.Sprintf("【宠物回收】硬门槛：无论 0转还是 1转，宠物必须达到 Lv.120 以上才可回收（%s 当前 Lv.%d）！", pt.displayName(), pt.Level))
	}
	if petRecycleWildCaught(pt) {
		return psDealFail(w, p, fmt.Sprintf("【宠物回收】只收自己养上来的宠物：%s 抓到时就已经 Lv.%d，不能回收成精华。", pt.displayName(), pt.GetLevel))
	}
	ge, tier, grade := w.calcPetRecycleEssence(pt)
	if ge <= 0 {
		return psDealFail(w, p, "该宠物不可回收为精华！")
	}
	return psDealPlan{Deal: &psDeal{Key: "recycle", Title: "【精华回收所】回收宠物", Ask: fmt.Sprintf("确定要回收「%s」换精华吗？", pt.displayName()), Pets: []int{slot}, PetVerb: "回收", GetE: ge,
		Notes: []string{fmt.Sprintf("T%d稀缺·同转评级「%s」，宠物会被销毁", tier, grade)},
		Exec: func() {
			d := w.loadPetEco(p)
			if _, why := w.psTakePet(p, slot); why != "" {
				w.sysMsg(p, "【宠物回收】"+why, colorRed)
				return
			}
			d.GeneEssence += ge
			w.psCommitEco(p, d)
			w.sysMsg(p, fmt.Sprintf("【宠物回收完成】分解 %s（%d转 Lv.%d · T%d稀缺 · 同转评级:%s），获得 +%d 宠物精华（当前精华：%d；精华与石币/点券严格隔离）！",
				pt.displayName(), pt.Trans, pt.Level, tier, grade, ge, d.GeneEssence), colorYellow)
			w.openPetEcoHub(p)
		}}}
}
