package world

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 伊甸游乐场（3.0）：命运大轮盘（7003）、宠物竞速场（7005）、机会十八豆（7008）与游乐场银行（7002 (8,70)）。
// 照 gmsv 的 _DROPSTAKENEW / _FIX_GAMBLENUM 版本（char/char_item.c CHAR_DropStakeByDropItem、CasinoPay，
// npc/npc_gamblemaster.c、npc_gambleroulette.c、npc_petracemaster.c、npc_petracepet.c、npc_gamblebank.c）：
//   - 向彩卷兑换员买彩卷（20121，100 石币一张），站在押注格旁边、面向格子把彩卷丢下去（DI）就是下注；
//     这三层丢彩卷一律只丢到面前那一格，不是押注格就什么都不做（原版 CHAR_DropStakeByDropItem 直接 return）。
//   - 每局每人最多押 5 张；丢下去的同时先扣该格的积分（轮盘、十八豆 1 分，竞速 2 分），积分可以暂时变成负的。
//   - 开奖时：轮盘中了加「赔的分 + 1」（把押的那 1 分还回来），竞速与十八豆中了加「押的分 × 2」；没中不再扣。
//     最后积分最低 0（所以积分 0 的人押注只赌彩卷），轮盘最高 10000（gamblemaster.c），竞速与十八豆最高 1000000（MAXACCUMULATION）。
//   - 押着的彩卷放在格子上，开奖后收走；开奖时人不在这一层，押注作废、积分不还。
//   - 押注期间可以捡回自己放的彩卷，退回该张扣掉的积分；停止下注后不可取回。
//   - 积分存在角色身上（原版 CHAR_GAMBLENUM），单机存 KV ps_gamble:<角色ID>。

const (
	casinoTicketID    = 20121 // CASINOTOKENID
	casinoMaxStake    = 5     // MAXSTAKENUM
	casinoFloorRoul   = 7003
	casinoFloorRace   = 7005
	casinoFloorDice   = 7008
	casinoMaxPoints   = 1_000_000 // MAXACCUMULATION（竞速、十八豆）
	rouletteMaxPoints = 10_000    // gamblemaster.c defPlayerGold 的上限
	casinoKVPrefix    = "ps_gamble:"
)

// 押注的种类（GAMBLE_TYPE，char_base.h）
const (
	diceBig     = 1
	diceSmall   = 2
	diceAllEat  = 3
	petRace1    = 5
	petRace2    = 6
	petRace3    = 7
	roulRed     = 71 // ROULETTE41
	roulGreen   = 72
	roulOdd     = 73 // 单
	roulEven    = 74 // 双
	roul00      = 75 // ROULETTE45
	roulRow1    = 101
	roulRow2    = 102
	roulRow3    = 103
	roulLow     = 111 // 号码 1–10
	roulHigh    = 112 // 号码 11–20
	roulDoubleK = 1 << 16
)

// 窗口编号（单机自订，9600 段）
const (
	seqCasinoMain  = 9600
	seqCasinoInfo  = 9601
	seqCasinoInfo2 = 9602
	seqBankMain    = 9610
	// 9611、9612 是已删的游乐场银行存款 / 领钱输入窗
	seqBankEnd   = 9613
	seqBankPrize = 9614
)

// casinoSpot 是一个押注格（casinomap 的一项）。
type casinoSpot struct {
	typ   int
	label string
	acc   int // 押一张扣的积分（accumulation）
}

// casinoStake 是一个人这一局押的东西（CHAR_WORKSTAKETYPE1..5）。
type casinoStake struct {
	floor int
	types []int
}

// casinoMark 是格子上一张彩卷的来历。
type casinoMark struct {
	owner, typ, acc int
}

// casinoState 是一条线路上游乐场的状态（不存档；服务端重开时押注作废）。
type casinoState struct {
	inited   bool
	stakes   map[int]*casinoStake // 角色 ID → 押注
	markers  map[int][]*entity    // 楼层 → 放在押注格上的彩卷
	markOf   map[int]casinoMark   // 彩卷 entity id → 谁押的、押哪种（押注期间捡回来退积分用）
	open     map[int]bool         // 楼层 → 现在能不能押（SetCasinoMap 的 dropflag）
	roulette *rouletteGame
	race     *raceGame
	dice     *diceGame
}

// 各线路的游乐场状态（只在该线路的世界协程里读写；sync.Map 只是让不同线路不互相踩）。
var casinoStates sync.Map

func (w *World) casino() *casinoState {
	if v, ok := casinoStates.Load(w); ok {
		return v.(*casinoState)
	}
	st := &casinoState{stakes: map[int]*casinoStake{}, markers: map[int][]*entity{}, open: map[int]bool{}, markOf: map[int]casinoMark{}}
	casinoStates.Store(w, st)
	return st
}

// casinoSpots 是 char_item.c 的 casinomap：楼层 → 格子 → 押注种类。
var casinoSpots = func() map[int]map[[2]int]casinoSpot {
	m := map[int]map[[2]int]casinoSpot{casinoFloorRoul: {}, casinoFloorRace: {}, casinoFloorDice: {}}
	put := func(fl, x, y, typ int, label string, acc int) { m[fl][[2]int{x, y}] = casinoSpot{typ, label, acc} }
	for y := 13; y <= 15; y++ {
		for x := 13; x <= 17; x++ {
			put(casinoFloorDice, x, y, diceBig, "骰子－大", 1)
		}
		for x := 8; x <= 12; x++ {
			put(casinoFloorDice, x, y, diceSmall, "骰子－小", 1)
		}
	}
	for x := 22; x <= 28; x++ {
		put(casinoFloorRace, x, 21, petRace1, "竞速场－宠物１", 2)
		put(casinoFloorRace, x, 24, petRace2, "竞速场－宠物２", 2)
		put(casinoFloorRace, x, 27, petRace3, "竞速场－宠物３", 2)
	}
	for _, s := range rouletteSpotTable {
		put(casinoFloorRoul, s.x, s.y, s.typ, s.label, 1)
	}
	return m
}()

// casinoSpotAcc 是某种押注一张扣几分（CasinoAccumulation 照种类找 casinomap 的第一项）。
func casinoSpotAcc(fl, typ int) int {
	for _, s := range casinoSpots[fl] {
		if s.typ == typ {
			return s.acc
		}
	}
	return 0
}

// ---------------- 积分 ----------------

func casinoKey(e *entity) string { return casinoKVPrefix + strconv.FormatInt(int64(e.char.ID), 10) }

// gamblePoints 是存着的积分（下注期间可能暂时是负的）。
func (w *World) gamblePoints(e *entity) int {
	v, err := w.db.GetKV(context.Background(), casinoKey(e))
	if err != nil || v == "" {
		return 0
	}
	n, _ := strconv.Atoi(v)
	return n
}

func (w *World) setGamblePoints(e *entity, v int) {
	_ = w.db.PutKV(context.Background(), casinoKey(e), strconv.Itoa(v))
}

// shownPoints 是给人看的积分（_FIX_GAMBLENUM：负的当 0）。
func (w *World) shownPoints(e *entity) int { return max(0, w.gamblePoints(e)) }

// ---------------- 下注（丢彩卷） ----------------

// casinoDrop 是 lssproto_DI_recv 里彩卷在游乐场三层的分支（CHAR_DropStakeByDropItem）：回传 true 表示这次丢道具已经处理完了。
func (w *World) casinoDrop(e *entity, slot int) bool {
	it := e.inv[slot]
	if it == nil || it.ID != casinoTicketID {
		return false
	}
	spots := casinoSpots[e.floor]
	if spots == nil {
		return false
	}
	st := w.casino()
	id := int(e.char.ID)
	sk := st.stakes[id]
	if sk != nil && sk.floor != e.floor { // 同一角色切换赌场：旧房间的押注作废，不留可拾回的孤儿彩卷
		w.casinoDiscardStakes(id, sk.floor)
		delete(st.stakes, id)
		sk = nil
	}
	if sk != nil && len(sk.types) >= casinoMaxStake {
		w.sysMsg(e, "你已经下注五次了，无法再下注！", colorYellow)
		return true
	}
	m := MOVE[e.dir]
	x, y := e.x+m[0], e.y+m[1]
	spot, ok := spots[[2]int{x, y}]
	if !ok {
		// 原版什么都不说；这里提示一下要面向押注格
		w.sysMsg(e, "彩卷要面向押注的格子丢下去才算下注。", colorYellow)
		return true
	}
	if !st.open[e.floor] {
		w.sysMsg(e, "现在无法下注！", colorYellow)
		return true
	}
	def := w.game.Items[it.ID]
	if it.count() > 1 {
		it.Pile = it.count() - 1
	} else {
		e.inv[slot] = nil
	}
	// 彩卷放在格子上（ITEM_PUTTIME = 现在 + 30 分钟）：只是摆着给大家看，不能捡，开奖时收走
	w.groundSeq++
	mk := &entity{id: groundIDBase + w.groundSeq, kind: "item", name: "彩卷", sprite: 0, floor: e.floor, x: x, y: y}
	if def != nil {
		mk.name, mk.sprite = def.Name, def.Image
	}
	w.addToFloor(mk)
	w.announce(mk)
	st.markers[e.floor] = append(st.markers[e.floor], mk)
	st.markOf[mk.id] = casinoMark{owner: id, typ: spot.typ, acc: spot.acc}
	if sk == nil {
		sk = &casinoStake{floor: e.floor}
		st.stakes[id] = sk
	}
	sk.types = append(sk.types, spot.typ)
	w.setGamblePoints(e, w.gamblePoints(e)-spot.acc) // _FIX_GAMBLENUM：丢下去就先扣
	w.sysMsg(e, fmt.Sprintf("你在 %s 下注了一张彩券", spot.label), colorYellow)
	w.itemsChanged(e)
	return true
}

// casinoDiscardStakes 移除指定玩家在某一层的所有押注彩卷；切换赌场使押注作废时调用。
// casinoLeave 在角色登出時清除尚未結算的押注；已扣除的積分不退，避免同角色重登後領取舊押注獎金。
func (w *World) casinoLeave(e *entity) {
	if e == nil {
		return
	}
	id := int(e.char.ID)
	st := w.casino()
	if sk := st.stakes[id]; sk != nil {
		w.casinoDiscardStakes(id, sk.floor)
		delete(st.stakes, id)
	}
}

func (w *World) casinoDiscardStakes(owner, fl int) {
	st := w.casino()
	list := st.markers[fl]
	kept := list[:0]
	for _, mk := range list {
		info, ok := st.markOf[mk.id]
		if ok && info.owner == owner {
			w.removeFromFloor(mk)
			delete(st.markOf, mk.id)
			continue
		}
		kept = append(kept, mk)
	}
	if len(kept) == 0 {
		delete(st.markers, fl)
	} else {
		st.markers[fl] = kept
	}
}

// casinoClearFloor 收走这一层格子上的彩卷（NPC_MAPCLEANGOLD / CasinoPay 的清除）。
func (w *World) casinoClearFloor(fl int) {
	st := w.casino()
	for _, mk := range st.markers[fl] {
		w.removeFromFloor(mk)
		delete(st.markOf, mk.id)
	}
	delete(st.markers, fl)
}

// casinoTakeStakes 取出这一层所有押注并清掉：人在这一层的回传给 f 结算，不在的作废。
func (w *World) casinoTakeStakes(fl int, f func(p *entity, types []int)) {
	st := w.casino()
	for id, sk := range st.stakes {
		if sk.floor != fl {
			continue
		}
		delete(st.stakes, id)
		if p := w.players[id]; p != nil && p.floor == fl && len(sk.types) > 0 {
			f(p, sk.types)
		}
	}
}

// casinoPay 是 CasinoPay + CasinoAccumulation（竞速、十八豆）：押中的那种每张加回 积分×2，最后夹在 0..上限。
func (w *World) casinoPay(fl int, n *entity, win int) {
	w.casinoTakeStakes(fl, func(p *entity, types []int) {
		acc := w.gamblePoints(p)
		for _, t := range types {
			if t == win {
				acc += casinoSpotAcc(fl, t) * 2
			}
		}
		acc = max(0, min(casinoMaxPoints, acc))
		w.setGamblePoints(p, acc)
		w.npcSay(p, n, fmt.Sprintf("您现在总共有%4d点游乐场积分", acc))
	})
	w.casinoClearFloor(fl)
}

// casinoStakedCount 是这个人在这一层押着几张（ROULETTE_LOOK 显示积分时加回去）。
func (w *World) casinoStakedCount(p *entity) int {
	if sk := w.casino().stakes[int(p.char.ID)]; sk != nil && sk.floor == p.floor {
		return len(sk.types)
	}
	return 0
}

// ---------------- 楼层广播、NPC 移动 ----------------

// casinoSay 是 CHAR_talkToFloor：这一层的人都听到 NPC 说的话。
func (w *World) casinoSay(fl int, n *entity, text string, color int) {
	for _, o := range w.floors[fl] {
		if o.client != nil && o.kind == "player" {
			o.client.Send(&proto.ChatMsg{Channel: "near", FromID: n.id, From: n.name, Text: text, Color: color})
		}
	}
}

// casinoStep 让 NPC 朝 (tx,ty) 走一格（NPC_Util_getDirFromTwoPoint + CHAR_walk，不查通行）。
func (w *World) casinoStep(n *entity, tx, ty int) {
	dx, dy := sign(tx-n.x), sign(ty-n.y)
	if dx == 0 && dy == 0 {
		return
	}
	n.x, n.y, n.dir = n.x+dx, n.y+dy, moveDir(dx, dy)
	w.broadcastMove(n)
}

// casinoTeleport 是 CHAR_warpToSpecificPoint（同一层）：NPC 换到 (x,y)。
func (w *World) casinoTeleport(n *entity, x, y int) {
	if n.x == x && n.y == y {
		return
	}
	for _, o := range w.floors[n.floor] {
		if o.client != nil && o.visible[n.id] {
			delete(o.visible, n.id)
			o.client.Send(&proto.ObjDisappear{IDs: []int{n.id}})
		}
	}
	n.x, n.y = x, y
	w.announce(n)
}

// casinoFindNPC 找某一层上某种对话行为的 NPC。
func (w *World) casinoFindNPC(fl int, fn string) []*entity {
	var out []*entity
	for _, e := range w.floors[fl] {
		if e.npc != nil && e.npc.Function == fn {
			out = append(out, e)
		}
	}
	for i := 1; i < len(out); i++ { // 按 id 排，资料的先后
		for j := i; j > 0 && out[j].id < out[j-1].id; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// ---------------- 时钟 ----------------

// tickCasino 每 200 ms 更新十八豆；轮盘与竞速分别由专用时钟驱动。
func (w *World) tickCasino() {
	st := w.casino()
	if !st.inited {
		st.inited = true
		now := w.now()
		st.roulette = w.newRoulette(now)
		st.race = w.newRace(now)
		st.dice = w.newDice(now)
	}
	if st.dice != nil {
		w.diceTick(st.dice, w.now())
	}
}

// tickRace 由 20ms 专用时钟驱动，宠物各自按原版 20–100ms 随机间隔移动。
func (w *World) tickRace() {
	st := w.casino()
	if !st.inited {
		st.inited = true
		now := w.now()
		st.roulette = w.newRoulette(now)
		st.race = w.newRace(now)
		st.dice = w.newDice(now)
	}
	if st.race != nil {
		w.raceTick(st.race, w.now())
	}
}

// tickRoulette 由 world.go 的 50ms 专用时钟调用；不影响竞速 20ms 与十八豆 200ms 的更新频率。
func (w *World) tickRoulette() {
	st := w.casino()
	if !st.inited {
		st.inited = true
		now := w.now()
		st.roulette = w.newRoulette(now)
		st.race = w.newRace(now)
		st.dice = w.newDice(now)
	}
	if st.roulette != nil {
		w.rouletteTick(st.roulette, w.now())
	}
}

// ---------------- 对话 ----------------

// casinoTalk 是 GambleMaster / PetRaceMaster / DiceMaster / GambleBank 的 Talked。
func (w *World) casinoTalk(p, n *entity, dist int) {
	if dist > 2 {
		return
	}
	w.face(p, n)
	switch n.npc.Function {
	case "GambleMaster":
		w.sendWindow(p, n, "select", 0, seqCasinoMain, "3\n　　　　★命运大轮盘★\n欢迎光临！想知道什么呢？\n\n"+
			"　　　《押注的方法》\n　　　《赔率说明》\n　　　《查看我的积分》\n　　　《离开》")
	case "PetRaceMaster":
		w.sendWindow(p, n, "select", 0, seqCasinoMain, "3\n　　　　★宠物竞速场★\n你好，想要知道什么情报吗？\n\n"+
			"　　　《察看游戏规则》\n　　　《宠物状况》\n　　　《查看我的积分》\n　　　《离开》")
	case "DiceMaster":
		w.sendWindow(p, n, "select", 0, seqCasinoMain, "3\n　　　　★机会十八豆★\n嘿嘿，要来猜大小吗？\n\n"+
			"　　　《游戏规则》\n　　　《查看我的积分》\n　　　《离开》")
	case "GambleBank":
		w.gambleBankOpen(p, n)
	}
}

// casinoReply 是这几位 NPC 的 WindowTalked。
func (w *World) casinoReply(p, n *entity, win *npcWindow, button int, raw string) {
	if max(abs(n.x-p.x), abs(n.y-p.y)) > 2 {
		return
	}
	if n.npc.Function == "GambleBank" {
		w.gambleBankReply(p, n, win, button, raw)
		return
	}
	look := func() {
		w.sendWindow(p, n, "message", BtnOK, seqCasinoInfo, fmt.Sprintf("\n\n　　你的游乐场积分为%d。", w.shownPoints(p)+w.casinoStakedCount(p)))
	}
	sel := data.Atoi(raw)
	switch {
	case win.seq == seqCasinoMain && n.npc.Function == "GambleMaster":
		switch sel {
		case 1:
			w.sendWindow(p, n, "message", BtnNext, seqCasinoInfo2, rouletteRuleText)
		case 2:
			w.sendWindow(p, n, "message", BtnOK, seqCasinoInfo, rouletteOddsText)
		case 3:
			look()
		}
	case win.seq == seqCasinoInfo2 && n.npc.Function == "GambleMaster" && button == BtnNext:
		w.sendWindow(p, n, "message", BtnOK, seqCasinoInfo, rouletteRuleText2)
	case win.seq == seqCasinoMain && n.npc.Function == "PetRaceMaster":
		switch sel {
		case 1:
			w.sendWindow(p, n, "message", BtnOK, seqCasinoInfo, raceRuleText)
		case 2:
			w.sendWindow(p, n, "message", BtnOK, seqCasinoInfo, w.raceStatusText())
		case 3:
			look()
		}
	case win.seq == seqCasinoMain && n.npc.Function == "DiceMaster":
		switch sel {
		case 1:
			w.sendWindow(p, n, "message", BtnOK, seqCasinoInfo, diceRuleText)
		case 2:
			look()
		}
	}
}

// ---------------- 游乐场银行（npc_gamblebank.c，GAMBLE_TYPE 4：积分换奖品） ----------------
// 原版这位职员还能存钱、领钱；单机版个人银行只留 ESC 随身银行（/ps_bank 是它的指令版），这里只办积分的事。
// 存款本来就和随身银行共用同一个帐户（KV ps_bank:<角色>），拿掉入口不会少钱。

// gambleBankPrizes 是 GB_ITEMS（17173 3.0 游乐场介绍的 20 档；编号照 itemset6 的名字对过）。
var gambleBankPrizes = []struct {
	cost, itemID int
	name         string
}{
	{10, 13067, "精灵的羽毛（达那）"}, {20, 2435, "有气势的鱼"}, {30, 11879, "千年龟的壳"}, {40, 10075, "合成手环 4"},
	{50, 19011, "宠物项圈 Lv 1"}, {70, 1452, "柯雅拉Lv3护身符"}, {90, 13090, "精灵的羽毛（碧青）"}, {110, 13092, "精灵的羽毛（深红）"},
	{140, 18558, "炎之圣石"}, {170, 8998, "合成铠 10"}, {200, 10090, "合成手环 5"}, {230, 18312, "合成首饰 B3"},
	{260, 18364, "合成首饰 B4"}, {290, 18547, "太阳神的首饰 Lv 2"}, {320, 19013, "宠物项圈 Lv 3"}, {350, 15206, "合成弓箭 11"},
	{380, 14634, "合成枪 12"}, {400, 14933, "合成爪 12"}, {450, 17559, "合成服 12"}, {500, 17060, "合成铠 12"},
}

func (w *World) gambleBankOpen(p, n *entity) {
	if w.gamblePoints(p) < 0 { // _FIX_GAMBLENUM：负的积分在这里补成 0
		w.setGamblePoints(p, 0)
	}
	w.sendWindow(p, n, "select", 0, seqBankMain, "3\n　　　　游乐场银行\n欢迎光临，要办什么呢？\n（存钱、领钱请用 ESC 随身银行）\n"+
		"　　　《积分换奖品》\n　　　《查询积分》\n　　　《离开》")
}

func (w *World) gambleBankEnd(p, n *entity, text string) {
	w.sendWindow(p, n, "message", BtnOK, seqBankEnd, text)
}

func (w *World) gambleBankReply(p, n *entity, win *npcWindow, button int, raw string) {
	switch win.seq {
	case seqBankMain:
		switch data.Atoi(raw) {
		case 1:
			w.gambleBankPrizeList(p, n)
		case 2:
			w.gambleBankEnd(p, n, fmt.Sprintf("\n\n　　你的游乐场积分为%d。", w.shownPoints(p)))
		}
	case seqBankPrize:
		w.gambleBankPrizeReply(p, n, raw)
	}
}

// gambleBankPrizeList 用原版道具店窗口列出奖品，价钱的单位是「积分」；积分不够的灰掉。
func (w *World) gambleBankPrizeList(p, n *entity) {
	pts := w.shownPoints(p)
	rows := make([]psShopRow, 0, len(gambleBankPrizes))
	for _, g := range gambleBankPrizes {
		rows = append(rows, psShopRow{name: g.name, itemID: g.itemID, price: g.cost, cur: "积分", sealed: pts < g.cost})
	}
	w.psItemShop(p, n, seqBankPrize, "游乐场银行", fmt.Sprintf("你有%d积分，想换哪一个奖品呢？", pts), rows)
}

// gambleBankPrizeReply：道具店窗口回传 "第几项|个数"（1 起），"0" 是回上一页。
func (w *World) gambleBankPrizeReply(p, n *entity, raw string) {
	a, b, has := strings.Cut(raw, "|")
	if !has {
		if data.Atoi(raw) == 0 {
			w.gambleBankOpen(p, n)
		}
		return
	}
	idx, count := data.Atoi(a)-1, max(1, min(20, data.Atoi(b)))
	if idx < 0 || idx >= len(gambleBankPrizes) {
		return
	}
	for range count {
		if !w.gambleBankExchange(p, idx) {
			break
		}
	}
	w.gambleBankPrizeList(p, n)
}

// gambleBankExchange 是 NPC_GambleBank_AddItem：积分够、道具栏有空才换。
func (w *World) gambleBankExchange(p *entity, idx int) bool {
	g := gambleBankPrizes[idx]
	def := w.game.Items[g.itemID]
	if def == nil {
		return false
	}
	pts := w.shownPoints(p)
	if pts < g.cost {
		w.sysMsg(p, "游乐场积分不足！", colorWhite)
		return false
	}
	if w.addItem(p.inv, w.newItem(def)) < 0 {
		w.sysMsg(p, "物品栏空间不足！！", colorWhite)
		return false
	}
	pts -= g.cost
	w.setGamblePoints(p, pts)
	w.itemsChanged(p)
	w.sysMsg(p, "拿到"+def.Name, colorWhite)
	w.sysMsg(p, fmt.Sprintf("游乐场积分剩馀： %d", pts), colorWhite)
	return true
}

// casinoPick 是原版押注期间把自己的彩卷捡回来（CHAR_PickUpItem 对 ITEM_CASINO 的处理）：退回这一张扣的积分、拿回彩卷。
// 回传 true 表示这一格是游乐场的彩卷，这次捡东西到此为止。
func (w *World) casinoPick(e *entity, x, y int) bool {
	st := w.casino()
	list := st.markers[e.floor]
	for i, mk := range list {
		if mk.x != x || mk.y != y {
			continue
		}
		info, ok := st.markOf[mk.id]
		if !ok || info.owner != int(e.char.ID) {
			continue
		}
		if !st.open[e.floor] {
			w.sysMsg(e, "现在无法取回彩卷！", colorYellow)
			return true
		}
		free := -1
		for j := data.EquipSlots; j < data.ItemSlots; j++ {
			if e.inv[j] == nil {
				free = j
				break
			}
		}
		if free < 0 {
			w.sysMsg(e, "道具栏已满。", colorWhite)
			return true
		}
		def := w.game.Items[casinoTicketID]
		if def == nil {
			return true
		}
		e.inv[free] = w.newItem(def)
		if sk := st.stakes[info.owner]; sk != nil {
			for k, t := range sk.types {
				if t == info.typ {
					sk.types = append(sk.types[:k], sk.types[k+1:]...)
					break
				}
			}
			if len(sk.types) == 0 {
				delete(st.stakes, info.owner)
			}
		}
		st.markers[e.floor] = append(list[:i:i], list[i+1:]...)
		delete(st.markOf, mk.id)
		w.removeFromFloor(mk)
		w.setGamblePoints(e, w.gamblePoints(e)+info.acc)
		w.sysMsg(e, "取回了一张彩卷。", colorWhite)
		w.itemsChanged(e)
		return true
	}
	return false
}
