package world

import (
	"context"
	"encoding/json"
	"fmt"
)

// pspay.go：私服各兑换共用的「付钱」「交宠物」「宠物跨存档搬家」三件事。
//   - psCheckPay / psPay：查券 → 查精华 → 查石币（自动加手续费：点券×100 + 精华×500，红线 4）→ 查声望 → 查空位，够了才扣、扣完存档。
//   - psTakePet：交出宠物统一挡骑乘中、送信中、家族守护兽，用 removePet 拿掉。
//   - psCommitEco：宠物在角色存档（宠物栏、寄放栏）和 KV（精华）之间搬家时，同一次写入一起存。

// psCost 是一笔兑换要付的东西。Gold 是石币本价（不含手续费，手续费由 Voucher、Essence 自动算）。
type psCost struct {
	Gold    int // 石币本价
	Voucher int // 点券
	Essence int // 宠物精华
	Fame    int // 声望（显示值）
	Pets    int // 要空出几格宠物栏
	Items   int // 要空出几格道具栏
	// FeeGold 自定的石币手续费（> 0 时取代 点券×100 + 精华×500 的公式；拍卖行成交用，见 auction_price.go 的 auctionFee）
	FeeGold int
}

// Fee 是这笔兑换的石币手续费。
func (c psCost) Fee() int {
	if c.FeeGold > 0 {
		return c.FeeGold
	}
	return psFeeGold(c.Voucher, c.Essence)
}

// psCheckPay 检查付不付得起、空位够不够；不够就跟玩家说明（what 是兑换的东西，例如「兑换【佩露夏】」）并回 false。
func (w *World) psCheckPay(p *entity, c psCost, what string) bool {
	if msg := w.psPayProblem(p, c, what); msg != "" {
		w.sysMsg(p, msg, colorRed)
		return false
	}
	return true
}

// psPayProblem 是 psCheckPay 的判断部分：付得起、空位够就回空字串，不然回要跟玩家说的原因（预览确认的 plan 也用它）。
func (w *World) psPayProblem(p *entity, c psCost, what string) string {
	if c.Voucher > 0 {
		if v := w.getVouchers(p); v < c.Voucher {
			return fmt.Sprintf("点券不足！%s需要 %d 点券（当前 %d）。", what, c.Voucher, v)
		}
	}
	if c.Essence > 0 {
		if ge := w.getEssence(p); ge < c.Essence {
			return fmt.Sprintf("宠物精华不足！%s需要 %d 精华（当前 %d）。", what, c.Essence, ge)
		}
	}
	fee := c.Fee()
	if need := c.Gold + fee; need > 0 && p.char.Gold < need {
		switch {
		case c.Gold == 0:
			return fmt.Sprintf("石币手续费不足！%s需另付 %d 石币手续费（当前 %d，还差 %d）。", what, fee, p.char.Gold, need-p.char.Gold)
		case fee > 0:
			return fmt.Sprintf("石币不足！%s需要 %d 石币（含 %d 手续费，当前 %d）。", what, need, fee, p.char.Gold)
		default:
			return fmt.Sprintf("石币不足！%s需要 %d 石币（当前 %d，还差 %d）。", what, need, p.char.Gold, need-p.char.Gold)
		}
	}
	if c.Fame > 0 {
		if f := p.char.Fame / 100; f < c.Fame {
			return fmt.Sprintf("声望不足！%s需要 %d 声望（当前 %d，还差 %d）。", what, c.Fame, f, c.Fame-f)
		}
	}
	if c.Pets > 0 && p.pets.freeCount() < c.Pets {
		return fmt.Sprintf("宠物栏已满，请先留出 %d 个空位！", c.Pets)
	}
	if c.Items > 0 && w.freeBagSlots(p) < c.Items {
		return fmt.Sprintf("道具栏已满，请先留出 %d 格空位！", c.Items)
	}
	return ""
}

// psPay 扣款并存档（先用 psCheckPay 检查过）：点券、精华立刻写进各自的 KV，石币（本价 + 手续费）与声望进角色存档，
// 最后 itemsChanged 存档并更新画面。回传收了多少石币手续费。
func (w *World) psPay(p *entity, c psCost) int {
	fee := c.Fee()
	if c.Voucher > 0 {
		w.addVouchers(p, -c.Voucher)
	}
	if c.Essence > 0 {
		d := w.loadPetEco(p)
		d.GeneEssence -= c.Essence
		w.savePetEco(p, d)
	}
	if c.Fame > 0 {
		w.earnFame(p, -c.Fame*100)
	}
	p.char.Gold -= c.Gold + fee
	w.itemsChanged(p)
	return fee
}

// psPetRefuse 第 i 格的宠物能不能交出去（兑换、回收、寄放……）；能就回空字串，不能就回原因。
func psPetRefuse(p *entity, i int) string {
	if i < 0 || i >= len(p.pets.Pets) || p.pets.Pets[i] == nil {
		return "那一格没有宠物。"
	}
	pt := p.pets.Pets[i]
	switch {
	case i == p.pets.Ride:
		return "骑乘中的宠物不能交出，请先下骑！"
	case pt.Away:
		return "送信中的宠物不能交出，等它回来再说！"
	case pt.Guard:
		return "家族守护兽不能交出！"
	}
	return ""
}

// psPetGivable 第 i 格有宠物而且能交出去（挑兑换祭品、悬赏交付时用）。
func psPetGivable(p *entity, i int) bool { return psPetRefuse(p, i) == "" }

// psTakePet 交出第 i 格的宠物：骑乘中、送信中、家族守护兽一律不行（回 nil 与原因），能交就从宠物栏拿掉并回传那只宠。
// 呼叫的人负责之后 petsChanged（或 psCommitEco）。
func (w *World) psTakePet(p *entity, i int) (*Pet, string) {
	if why := psPetRefuse(p, i); why != "" {
		return nil, why
	}
	pt := p.pets.Pets[i]
	w.removePet(p, i)
	return pt, ""
}

// ---------------- 精华数字缓存（照点券的做法，状态窗口每次刷新都要用，不再每次读库解整包 JSON） ----------------

// getEssence 是身上的宠物精华数。
func (w *World) getEssence(e *entity) int {
	if !e.essenceLoaded {
		w.loadPetEco(e)
	}
	return e.essence
}

// setEssenceCache 别处直接写了 ps_peteco（例如 5.0 融合用 SaveProgressAndKV）之后，用这个把缓存对上。
func (e *entity) setEssenceCache(n int) {
	e.essence, e.essenceLoaded = n, true
}

// ---------------- 宠物跨存档搬家 ----------------

// psCommitEco 把角色存档（宠物栏、寄放栏、石币……）与宠物经济 KV 放在同一次写入里存下：
// 宠物在身上 / 寄放栏与 KV 之间搬家时，进程中途被杀也不会一边有一边没有（复制或弄丢）。
// 存完照常 petsChanged / itemsChanged 更新画面（会再排一次存档，内容相同，顺便盖掉排队中的旧快照）。
func (w *World) psCommitEco(p *entity, d *psPetEcoData) {
	w.psSaveEcoAtomic(p, d)
	w.petsChanged(p)
	w.itemsChanged(p)
}

// psSaveEcoAtomic 是 psCommitEco 的写库部分（不送画面，上线流程用）。写库失败就退回原本的两次写入。
func (w *World) psSaveEcoAtomic(p *entity, d *psPetEcoData) {
	p.char.Pets = p.pets.String()
	p.char.Items = p.inv.String()
	b, err := json.Marshal(d)
	kvs := map[string]string{}
	if err == nil && !p.isClone {
		kvs[psPetEcoKey(p)] = string(b)
		w.stashKVs(p, kvs) // 寄放（账号共用）也在同一个事务里：宠物在寄放与 KV 之间搬家不会一边有一边没有
		err = w.db.SaveProgressAndKV(context.Background(), p.char, kvs)
	}
	if err != nil {
		w.log.Error("宠物经济存档失败，改用分开写入", "char", p.char.ID, "err", err)
		for k, v := range kvs {
			if k != psPetEcoKey(p) { // 精华那份下面 savePetEco 会写；这里补上寄放
				_ = w.db.PutKV(context.Background(), k, v)
			}
		}
		w.savePetEco(p, d)
		w.saveProgress(p)
		return
	}
	// 存档队列里可能还排着这个角色更早的快照（例如上线流程先排的存档，宠物栏还是搬家前的样子），
	// 它会在这次同步写入之后才执行、把搬好的寄放栏盖回去。同一个键再排一次最新快照，队列只留最后一份。
	w.saveProgress(p)
	p.setEssenceCache(d.GeneEssence)
}

// ---------------- 选单文字 ----------------

// psMenuWidth 选单一行的宽度：全角算 1、半角算 0.5（红线 8：每行不超过 17 全角字）。
func psMenuWidth(s string) float64 {
	w := 0.0
	for _, r := range s {
		if r < 0x80 {
			w += 0.5
		} else {
			w++
		}
	}
	return w
}

// psFitLine 从几种写法里挑第一个不超过 17 全角字的（都太长就用最后一个）。
func psFitLine(cands ...string) string {
	for _, c := range cands {
		if psMenuWidth(c) <= 17 {
			return c
		}
	}
	return cands[len(cands)-1]
}
