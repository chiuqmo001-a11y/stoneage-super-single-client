package world

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 单机模拟生态深化 + PK 荣誉体系：
//   2. 热门练级点模拟偶遇玩家（PSWildPlayer）：头顶冒泡喊话 + 友好互动送补给/切磋
//   3. PK 荣誉商店 & 模拟全服 PK 排行榜：消耗 DP 换永久称号光环与限定宠，与模拟高手同榜争第一
//   （世界事件 /ps_event、事件使者、宠装强化与套装特效都已删除。）

const (
	simWildIDBase = npcIDBase + 941000

	// 9300..9302 是已删的渔村收购行选单，别再用
	psSeqPKHonor = 9303
	// 9304、9305 是已删的世界事件与宠装强化选单，9306 是已删的灵石洗髓丹选单，别再用
	psSeqWildTalk = 9307
)

// 渔村收购行（PSMarketBuyer：卖闲置宠物 / 装备换石币）2026-11-27 用户定整个删掉（NPC、选单、处理函数）。

// ---------------- 拍卖行换批货（/ps_auction refresh） ----------------

const (
	psMarketFreeRefresh = 3    // /ps_auction refresh 每天免费次数
	psMarketRefreshGold = 5000 // 免费次数用完后每次收的石币（约 2.5 时期 3～4 场战斗的赏金）
)

// psMarketRefreshCharge /ps_auction refresh 换批货之前收费：每天前 psMarketFreeRefresh 次免费，之后每次 psMarketRefreshGold 石币。
// 付得起（或免费）就记一次并回 true 与说明；付不起回 false（已提示玩家）。次数记在 KV ps_mktref:<角色>（"日期|次数"）。
func (w *World) psMarketRefreshCharge(e *entity) (bool, string) {
	key := fmt.Sprintf("ps_mktref:%d", e.char.ID)
	today := time.Now().Format("2006-01-02")
	used := 0
	if v, err := w.db.GetKV(context.Background(), key); err == nil {
		if d, n, ok := strings.Cut(v, "|"); ok && d == today {
			used, _ = strconv.Atoi(n)
		}
	}
	note := fmt.Sprintf("（今日免费 %d/%d 次）", min(used+1, psMarketFreeRefresh), psMarketFreeRefresh)
	if used >= psMarketFreeRefresh {
		cost := psCost{Gold: psMarketRefreshGold}
		if !w.psCheckPay(e, cost, fmt.Sprintf("今天的 %d 次免费换货用完了，再换一批", psMarketFreeRefresh)) {
			return false, ""
		}
		w.psPay(e, cost)
		note = fmt.Sprintf("（今日免费次数已用完，收 %d 石币）", psMarketRefreshGold)
	}
	_ = w.db.PutKV(context.Background(), key, fmt.Sprintf("%s|%d", today, used+1))
	return true, note
}

// ---------------- 2. PK 荣誉商店 & 模拟全服 PK 排行榜 ----------------

type pkHonorTitle struct {
	ID       string
	Name     string
	Desc     string
	CostDP   int
	AtkPct   int
	DefPct   int
	QuickPct int
	HPPct    int
	Crit     int
	Avoid    int
}

var pkHonorTitles = []pkHonorTitle{
	{"duelist", "尼斯决斗士", "全队攻+3%/血+3%", 150, 3, 0, 0, 3, 2, 0},
	{"streak", "十连胜霸主", "全队敏+4%/回避+3", 350, 0, 0, 4, 0, 0, 3},
	{"king", "无双决斗王", "全队四维+5%/会心+4", 800, 5, 5, 5, 5, 4, 3},
}

func (w *World) loadPKTitles(e *entity) map[string]bool {
	owner := e
	if e != nil && e.isClone {
		owner = w.players[e.cloneOwner]
	}
	if owner == nil {
		return nil
	}
	if owner.pkTitlesLoaded {
		return owner.pkTitlesCache
	}
	m := map[string]bool{}
	if val, err := w.db.GetKV(context.Background(), fmt.Sprintf("ps_pktitle:%d", owner.char.ID)); err == nil && val != "" {
		_ = json.Unmarshal([]byte(val), &m)
	}
	owner.pkTitlesCache = m
	owner.pkTitlesLoaded = true
	return m
}

func (w *World) savePKTitles(e *entity, m map[string]bool) {
	if e == nil || e.isClone {
		return
	}
	e.pkTitlesCache = m
	e.pkTitlesLoaded = true
	b, _ := json.Marshal(m)
	_ = w.db.PutKV(context.Background(), fmt.Sprintf("ps_pktitle:%d", e.char.ID), string(b))
}

func (w *World) pkTitleBonuses(e *entity) (atkPct, defPct, quickPct, hpPct, crit, avoid int) {
	if !w.PrivateServer || e == nil {
		return
	}
	m := w.loadPKTitles(e)
	for _, t := range pkHonorTitles {
		if m[t.ID] {
			atkPct += t.AtkPct
			defPct += t.DefPct
			quickPct += t.QuickPct
			hpPct += t.HPPct
			crit += t.Crit
			avoid += t.Avoid
		}
	}
	return
}

// PK 荣誉店的窗口见 pswin2_pk.go。

// psPKEggHonor PK 专属宠蛋要的荣誉
const psPKEggHonor = 300

// pkEnemyName 敌人编号的正式名字（宠物种类）。
func (w *World) pkEnemyName(eid int) string {
	if en := w.game.Battle.Enemies[eid]; en != nil {
		if tmp := w.game.Battle.Temps[en.TempNo]; tmp != nil {
			return tmp.Name
		}
	}
	return ""
}

// planPKHonor PK 荣誉店：1～3 永久称号，4 PK 专属宠蛋（纯随机）。做不了时说明原因后回到荣誉店表。
func (w *World) planPKHonor(p, n *entity, idx int) psDealPlan {
	rec := w.loadPKRecord(p)
	fail := func(msg string, color int) psDealPlan {
		return psDealPlan{Msg: msg, Fail: func() { w.sysMsg(p, msg, color) }} // 原版道具店样式的荣誉店：说明窗，按「是」回清单
	}
	if idx <= len(pkHonorTitles) {
		t := pkHonorTitles[idx-1]
		if w.loadPKTitles(p)[t.ID] {
			return fail(fmt.Sprintf("【PK荣誉】你已激活永久光环称号【%s】（%s）！", t.Name, t.Desc), colorYellow)
		}
		if rec.Honor < t.CostDP {
			return fail(fmt.Sprintf("PK 荣誉积分不足！需要 %d 荣誉（当前 %d，通过模拟 PK 切磋赢取，不消耗升级 DP）。", t.CostDP, rec.Honor), colorRed)
		}
		return psDealPlan{Deal: &psDeal{Key: "pktitle", Title: "【PK荣誉店】永久称号：" + t.Name, Ask: fmt.Sprintf("确定要买称号「%s」吗？", t.Name), Honor: t.CostDP,
			Get:   []string{fmt.Sprintf("永久称号【%s】", t.Name)},
			Notes: []string{"称号效果：" + t.Desc, "永久生效，与已有的 PK 称号效果相加。"},
			Exec: func() {
				rec := w.loadPKRecord(p)
				rec.Honor -= t.CostDP
				w.savePKRecord(p, rec)
				owned := w.loadPKTitles(p)
				owned[t.ID] = true
				w.savePKTitles(p, owned)
				w.sendStatus(p)
				w.saveProgress(p)
				w.sysMsg(p, fmt.Sprintf("【PK荣誉称号】解锁永久光环【%s】（%s），消耗 %d 荣誉，余 %d 荣誉！", t.Name, t.Desc, t.CostDP, rec.Honor), colorYellow)
			}}}
	}
	if rec.Honor < psPKEggHonor {
		return fail(fmt.Sprintf("PK 荣誉积分不足！兑换 PK 专属宠蛋需要 %d 荣誉（当前 %d）。", psPKEggHonor, rec.Honor), colorRed)
	}
	if p.pets.free() < 0 {
		return fail("宠物栏已满，请先空出 1 个位置！", colorRed)
	}
	_, pool := pkEraPool(w.getEra(p), "dps")
	if len(pool) == 0 {
		return fail("当前版本没有可孵的 PK 战宠。", colorRed)
	}
	names := make([]string, 0, len(pool))
	for _, eid := range pool {
		if nm := w.pkEnemyName(eid); nm != "" && !slices.Contains(names, nm) {
			names = append(names, nm)
		}
	}
	return psDealPlan{Deal: &psDeal{Key: "pkegg", Title: "【PK荣誉店】PK专属宠蛋", Ask: "确定要兑换 PK 专属宠蛋吗？", Honor: psPKEggHonor,
		Get:   []string{"随机一只 PK 战宠（不能指定）"},
		Notes: []string{"当前版本可能孵出：" + strings.Join(names, "、"), "成长为官方随机、无保底。"},
		Exec: func() {
			eid := pool[rand.IntN(len(pool))]
			pt := w.createAuthenticPet(eid, p.char.ID, false) // 纯官方随机无保底
			if pt == nil {
				return
			}
			pt.FreeName = "决斗·" + pt.Name
			rec := w.loadPKRecord(p)
			rec.Honor -= psPKEggHonor
			w.savePKRecord(p, rec)
			slot := w.addPet(p, pt)
			w.petsChanged(p)
			w.sendStatus(p)
			w.sysMsg(p, fmt.Sprintf("【PK荣誉】孵出当前版本 PK 限定战宠【%s】（纯官方随机·第%d格，余 %d 荣誉）！",
				pt.FreeName, slot+1, rec.Honor), colorYellow)
		}}}
}

// 模拟全服 PK 榜的窗口见 pswin2_pk.go。

// ---------------- 3. 热门练级点模拟偶遇玩家 ----------------

type simWildSpot struct {
	floor, x, y int
	name        string
	sprite      int
	lines       []string
}

var simWildSpots = []simWildSpot{
	{100, 616, 462, "练级萌新阿呆", 100020, []string{"渔村门口带新人升级啦！", "乌力乌力好可爱，抓一只玩玩", "听说拍卖行里有特价的肉！"}},
	{10006, 23, 49, "阿布挂机狂魔", 100060, []string{"阿布洞窟挂乌龟稳稳的！", "带滋润铠挂一晚上都不掉血", "谁有多余的羽毛卖一根？"}},
	{31401, 56, 20, "80龟老司机", 100100, []string{"80龟洞来4个稳定挂机的++++", "五开刷80龟经验飞起！", "这把石币快满了，脚本自动存银行真爽"}},
	{32020, 45, 50, "漆黑冲级佬", 100140, []string{"漆黑20楼打完就找精灵王转生！", "MM戴满灵石项链再转宠才极品", "有没有一起打2.5黑暗精灵王的？"}},
	{500, 322, 378, "英雄岛抓暴侠", 100180, []string{"英雄岛抓1级红雷中，出极品啦！", "刚才在PK竞技场赢了个5v5战队爽翻！", "刚占下萨村庄园，全队攻击+5%真香"}},
}

func (w *World) initSimWildPlayers() {
	for i, sp := range simWildSpots {
		fo := w.game.Floors[sp.floor]
		if fo == nil {
			continue
		}
		wx, wy, ok := w.nearestWalkable(fo, sp.x, sp.y)
		if !ok {
			continue
		}
		id := simWildIDBase + i + 1
		e := &entity{
			id:        id,
			kind:      "npc",
			name:      sp.name,
			sprite:    sp.sprite,
			floor:     sp.floor,
			x:         wx,
			y:         wy,
			dir:       rand.IntN(8),
			npc:       &data.NPC{Name: sp.name, Floor: sp.floor, X: wx, Y: wy, Dir: 0, Sprite: sp.sprite, Function: "PSWildPlayer"},
			dispTrans: randDispTrans(),
		}
		w.addToFloor(e)
		w.simWild = append(w.simWild, e)
	}
}

func (w *World) psWildTalk(p, n *entity) {
	idx := n.id - simWildIDBase - 1
	line := "一起刷怪呀，加油升级！"
	if idx >= 0 && idx < len(simWildSpots) {
		ls := simWildSpots[idx].lines
		line = ls[rand.IntN(len(ls))]
	} else if l, ok := w.simPartyLine(n); ok { // 练级点 / 渔村的模拟队伍成员（simparty.go）
		line = l
	}
	// 原版道具店样式的清单（2026-11-28 起，pswin2_pk.go 登记回传）：两行都免费，点一下就办（切磋先出确认窗）
	rows := []psShopRow{
		{name: "友好寒暄", act: psActDeal, info: "获赠一块练级补给肉（最棒的肉）\n半小时 1 次，免费。"},
		{name: "1v1 切磋热身", act: psActDeal, info: fmt.Sprintf("不扣东西；赢了获赠 %d 点券\n半小时 1 次（赢了才开始计时）。", wildDuelVoucher)},
	}
	w.psPlainSend(p, n, psSeqWildTalk, n.name, "「"+line+"」", rows, nil)
}

// planWildDuel 偶遇玩家的 1v1 切磋热身确认：不花东西；还在冷却、已在战斗中就说明窗；按「是」才开战（psWildReply 开战前仍会再查）。
func (w *World) planWildDuel(p, n *entity) psDealPlan {
	if p.fight != nil || p.watch != nil {
		return psDealFail(w, p, "已在战斗中！")
	}
	if left := w.wildDuelCooldownLeft(p); left > 0 {
		return psDealFail(w, p, fmt.Sprintf("【偶遇玩家】%s 摆摆手：「刚切磋完还没缓过来，%d 分钟后再来找我比划！」", n.name, (left+59)/60))
	}
	return psDealPlan{Deal: &psDeal{Key: "wildduel", Title: "【偶遇切磋】" + n.name, Ask: fmt.Sprintf("确定要和「%s」切磋热身吗？", n.name),
		AskLines: []string{"形式：1v1 单挑（人＋宠）", fmt.Sprintf("赢了获赠 %d 点券（半小时 1 次）", wildDuelVoucher), "不扣东西，输了不扣经验，打完全队自动恢复。"},
		Exec:     func() { w.psWildReply(p, n, 0, "2") }}}
}

func (w *World) psWildReply(p, n *entity, button int, rawData string) {
	if button == BtnCancel {
		return
	}
	switch data.Atoi(rawData) {
	case 1:
		now := time.Now().Unix()
		if p.lastWildGift > 0 && now-p.lastWildGift < 1800 {
			w.sysMsg(p, fmt.Sprintf("【偶遇玩家】%s 笑道：「兄弟挂机加油！半小时后再来找我蹭补给哈~」", n.name), colorYellow)
			return
		}
		def := w.game.Items[1239]
		if def == nil {
			return
		}
		if w.addItem(p.inv, w.newItem(def)) < 0 {
			w.sysMsg(p, fmt.Sprintf("【偶遇玩家】%s 笑道：「你的道具栏已经满啦，腾出一格再来拿肉吧！」", n.name), colorRed)
			return
		}
		p.lastWildGift = now
		w.itemsChanged(p)
		w.saveProgress(p)
		w.sysMsg(p, fmt.Sprintf("【偶遇奇遇】%s 塞给你一块【最棒的肉】当作练级补给！", n.name), colorYellow)
	case 2:
		if p.fight != nil || p.watch != nil {
			return
		}
		// 野外切磋给点券，和寒暄一样 30 分钟一次（胜了才开始计时）；红线是点券主要来自 1% 战斗彩蛋
		if left := w.wildDuelCooldownLeft(p); left > 0 {
			w.sysMsg(p, fmt.Sprintf("【偶遇玩家】%s 摆摆手：「刚切磋完还没缓过来，%d 分钟后再来找我比划！」", n.name, (left+59)/60), colorYellow)
			return
		}
		era := w.getEra(p)
		team := wildDuelVsTeam(era, n.name)
		ok := w.startBattleVsTeam(p, team, func(result string, members []*entity) {
			if w.players[p.id] != p {
				return
			}
			w.fullHealPartyWithClones(p)
			if result == "abort" {
				w.sysMsg(p, fmt.Sprintf("【野外切磋】与 %s 的切磋意外中断，已满血恢复！", n.name), colorYellow)
				return
			}
			if result == "win" {
				w.markWildDuelWin(p)
				totV := w.addVouchers(p, wildDuelVoucher)
				w.saveProgress(p)
				w.sysMsg(p, fmt.Sprintf("【野外切磋】切磋战胜 %s，获赠 +%d 点券（共%d）！", n.name, wildDuelVoucher, totV), colorYellow)
			} else {
				w.sysMsg(p, fmt.Sprintf("【野外切磋】与 %s 切磋惜败，友谊赛无损耗并已满血恢复！", n.name), colorYellow)
			}
		})
		if !ok {
			w.sysMsg(p, "【野外切磋】开战失败，请检查队伍状态后再试。", colorRed)
		}
	}
}

// wildDuelCooldown 野外切磋两次给点券之间至少隔 30 分钟（与寒暄补给同一个间隔）。
const wildDuelCooldown = 1800

// wildDuelCooldownLeft 距离下次可以野外切磋还剩几秒；0 表示现在就能切磋。
// 记在 KV（ps_wildduel:<角色>），重新登录也不会重置。
func (w *World) wildDuelCooldownLeft(p *entity) int64 {
	v, err := w.db.GetKV(context.Background(), fmt.Sprintf("ps_wildduel:%d", p.char.ID))
	if err != nil || v == "" {
		return 0
	}
	last, _ := strconv.ParseInt(v, 10, 64)
	if left := last + wildDuelCooldown - time.Now().Unix(); left > 0 {
		return left
	}
	return 0
}

func (w *World) markWildDuelWin(p *entity) {
	_ = w.db.PutKV(context.Background(), fmt.Sprintf("ps_wildduel:%d", p.char.ID), strconv.FormatInt(time.Now().Unix(), 10))
}

// broadcastNpcSpeech 让模拟玩家在同楼层真实玩家头顶冒出原版聊天气泡！
func (w *World) broadcastNpcSpeech(npc *entity, text string) {
	if npc == nil || text == "" {
		return
	}
	msg := &proto.ChatMsg{Channel: "near", FromID: npc.id, From: npc.name, Text: text, Color: colorWhite}
	for _, p := range w.floors[npc.floor] {
		if p != nil && p.client != nil && !p.isClone && p.visible[npc.id] && p.fight == nil {
			p.client.Send(msg)
		}
	}
}

// tickSimWorld 每 5 秒由世界协程驱动：野外挂机冒泡与庄园战书。
func (w *World) tickSimWorld() {
	if !w.PrivateServer || len(w.players) == 0 {
		return
	}
	// 每 35 秒（7 ticks）让野外模拟玩家冒一句怀旧闲聊气泡
	if w.ticks%7 == 0 && len(w.simWild) > 0 {
		for i, wp := range w.simWild {
			if i >= len(simWildSpots) {
				break
			}
			for _, p := range w.floors[wp.floor] {
				if p != nil && p.client != nil && !p.isClone && p.visible[wp.id] && p.fight == nil {
					ls := simWildSpots[i].lines
					w.broadcastNpcSpeech(wp, ls[rand.IntN(len(ls))])
					break
				}
			}
		}
	}
	// 每 20 分钟（240 ticks）偶发给已占庄园发来敌对家族「踢馆战书」
	if w.ticks > 0 && w.ticks%240 == 0 {
		w.maybeTriggerManorSiege()
	}
}

// ---------------- 4. 纪元同步 / 图鉴同步 ----------------

// sendEraSyncBanner 登录或晋级时：聊天栏一句给玩家看的纪元横幅，资料另送 proto.EraSync（客户端 ESC 快捷传送据此灰显版本锁）。
func (w *World) sendEraSyncBanner(e *entity) {
	if !w.PrivateServer || e == nil || e.isClone || e.client == nil {
		return
	}
	era := w.getEra(e)
	e.client.Send(&proto.EraSync{Era: era, Dex: dexCount(w.loadPokedex(e))})
	w.sysMsg(e, fmt.Sprintf("【当前纪元:%s】石器时代我的家，大家都要爱护她！", eraShortLabel(era)), colorYellow)
}

// handlePokedexListCmd 送图鉴资料（proto.PokedexSync）给 ASSA 抓宠雷达（/pokedex_sync）。
func (w *World) handlePokedexListCmd(e *entity) {
	if e == nil || e.client == nil {
		return
	}
	m := w.loadPokedex(e)
	ids := make([]int, 0, len(m))
	for k := range m {
		ids = append(ids, k)
	}
	slices.Sort(ids)
	e.client.Send(&proto.PokedexSync{Era: w.getEra(e), Pct: w.pokedexBonusPct(e), IDs: ids})
}
