package world

import (
	"fmt"
	"strings"
	"time"
)

// 命运大轮盘（7003 轮盘游乐间）：npc_gamblemaster.c（主持人）+ npc_gambleroulette.c（扑满乌力）。
// 赛道是 (7,5)–(22,11) 矩形的一圈共 42 格：红 1–20 里的 10 个数字、绿 10 个数字，每个数字 2 格，加上 00 一格、X（通杀）一格。
// 每局：原版主持人 3 秒检查一次；超过 40 秒（约 42 秒）喊「剩下 20 秒」，倒数到 10（约 72 秒）停止下注，再 6 秒开始跑，
// 扑满乌力从中央朝随机方向的下一个角出发，走 RAND(90,150) + 6 次 RAND(0,20) 步（沿四角循环 32 个目标，_OTHER_ROUND），停在哪格开哪格；停下 3 秒后结算，再 3 秒开下一局。
// 原版主持人每 3 秒倒数 2 格；扑满乌力 50ms 走一步。

const (
	rouletteCenterX, rouletteCenterY = 14, 8
	rouletteOpenWarn                 = 42 * time.Second // 原版主持人每 3 秒检查，严格超过 40 秒才第一次提醒
	rouletteOpenClose                = 72 * time.Second // 原版从 30 每 3 秒减 2，倒数到 10 才停止下注
	rouletteStandby                  = 6 * time.Second // 原版倒数 10 到 6：两个 3 秒循环后开始
	rouletteSettleWait               = 3 * time.Second
)

// rouletteEnd 是 EndTypedef 的一项：赛道上的一格开出来是什么。num 是号码（红 n = 10+n、绿 n = 40+n、00 = 75，X = -1）。
type rouletteEnd struct {
	num, rg, eo, si, in int
	label               string
}

var fwDigits = []rune("０１２３４５６７８９")

func fw(n int) string {
	var sb strings.Builder
	for _, c := range fmt.Sprint(n) {
		if c >= '0' && c <= '9' {
			sb.WriteRune(fwDigits[c-'0'])
		} else {
			sb.WriteRune(c)
		}
	}
	return sb.String()
}

// rouletteRed 是红色的号码（其余 1–20 是绿色）。
var rouletteRed = map[int]bool{1: true, 3: true, 5: true, 6: true, 8: true, 9: true, 10: true, 13: true, 17: true, 18: true}

// rouletteRow 是号码属于第几横列（押注台上的三排：EndTypedef 的 m_SI）。
var rouletteRow = map[int]int{1: 1, 2: 1, 3: 1, 4: 1, 5: 1, 11: 1, 12: 1, 13: 2, 14: 2, 15: 2, 18: 2, 19: 2, 20: 2,
	6: 3, 7: 3, 8: 3, 9: 3, 10: 3, 16: 3, 17: 3}

func rouletteNumCode(n int) int {
	if rouletteRed[n] {
		return 10 + n
	}
	return 40 + n
}

func rouletteNumEnd(n int) rouletteEnd {
	e := rouletteEnd{num: rouletteNumCode(n), rg: roulGreen, eo: roulEven, si: 100 + rouletteRow[n], in: roulLow}
	color := "绿"
	if rouletteRed[n] {
		e.rg, color = roulRed, "红"
	}
	if n%2 == 1 {
		e.eo = roulOdd
	}
	if n > 10 {
		e.in = roulHigh
	}
	e.label = "号码" + color + fw(n)
	return e
}

// rouletteTrack 是赛道的 42 格（EndTypedef 的座标）。
var rouletteTrack = func() map[[2]int]rouletteEnd {
	m := map[[2]int]rouletteEnd{}
	for n, cells := range map[int][2][2]int{
		1: {{22, 8}, {7, 8}}, 3: {{22, 10}, {7, 6}}, 5: {{20, 11}, {9, 5}}, 6: {{19, 5}, {10, 11}}, 8: {{17, 5}, {12, 11}},
		9: {{16, 5}, {13, 11}}, 10: {{15, 5}, {14, 11}}, 13: {{12, 5}, {17, 11}}, 17: {{22, 6}, {7, 10}}, 18: {{22, 5}, {7, 11}},
		2: {{22, 9}, {7, 7}}, 4: {{21, 11}, {8, 5}}, 7: {{18, 5}, {11, 11}}, 11: {{19, 11}, {10, 5}}, 12: {{18, 11}, {11, 5}},
		14: {{16, 11}, {14, 5}}, 15: {{15, 11}, {13, 5}}, 16: {{22, 7}, {7, 9}}, 19: {{21, 5}, {8, 11}}, 20: {{20, 5}, {9, 11}},
	} {
		for _, c := range cells {
			m[c] = rouletteNumEnd(n)
		}
	}
	m[[2]int{22, 11}] = rouletteEnd{num: roul00, si: roulRow2, label: "号码００"}
	m[[2]int{7, 5}] = rouletteEnd{num: -1, rg: -1, eo: -1, si: -1, in: -1, label: "号码Ｘ"}
	return m
}()

// rouletteSpotTable 是 casinomap 里 7003 的押注格（char_item.c）。
var rouletteSpotTable = func() []struct {
	x, y, typ int
	label     string
} {
	type spot = struct {
		x, y, typ int
		label     string
	}
	var out []spot
	num := func(x, y, n int) {
		c := "绿"
		if rouletteRed[n] {
			c = "红"
		}
		out = append(out, spot{x, y, rouletteNumCode(n), "轮盘" + c + fw(n)})
	}
	num(21, 15, 1)
	num(17, 15, 3)
	num(13, 15, 5)
	num(21, 21, 6)
	num(17, 21, 8)
	num(15, 21, 9)
	num(13, 21, 10)
	num(13, 18, 13)
	num(9, 21, 17)
	num(21, 18, 18)
	num(19, 15, 2)
	num(15, 15, 4)
	num(19, 21, 7)
	num(11, 15, 11)
	num(9, 15, 12)
	num(11, 18, 14)
	num(9, 18, 15)
	num(11, 21, 16)
	num(19, 18, 19)
	num(17, 18, 20)
	block := func(x0, typ int, label string) {
		for _, d := range [][2]int{{0, 24}, {-1, 24}, {0, 25}, {-1, 25}} {
			out = append(out, spot{x0 + d[0], d[1], typ, label})
		}
	}
	block(17, roulRed, "轮盘红")
	block(14, roulGreen, "轮盘绿")
	block(11, roulOdd, "轮盘单") // WON ADD 修正地图上单双的错误
	block(20, roulEven, "轮盘双")
	dbl := func(x, y, a, b int) {
		name := func(n int) string {
			if n == 0 {
				return "黑００"
			}
			if rouletteRed[n] {
				return "红" + fw(n)
			}
			return "绿" + fw(n)
		}
		code := func(n int) int {
			if n == 0 {
				return roul00
			}
			return rouletteNumCode(n)
		}
		out = append(out, spot{x, y, code(a)<<16 + code(b), "双号" + name(a) + name(b)})
	}
	dbl(20, 15, 1, 2)
	dbl(18, 15, 3, 2)
	dbl(16, 15, 3, 4)
	dbl(14, 15, 5, 4)
	dbl(12, 15, 5, 11)
	dbl(10, 15, 12, 11)
	dbl(20, 18, 18, 19)
	dbl(18, 18, 20, 19)
	dbl(16, 18, 20, 0)
	dbl(14, 18, 13, 0)
	dbl(12, 18, 13, 14)
	dbl(10, 18, 15, 14)
	dbl(20, 21, 6, 7)
	dbl(18, 21, 8, 7)
	dbl(16, 21, 8, 9)
	dbl(14, 21, 10, 9)
	dbl(12, 21, 10, 16)
	dbl(10, 21, 17, 16)
	out = append(out, spot{8, 15, roulRow1, "横列１"}, spot{8, 18, roulRow2, "横列２"}, spot{8, 21, roulRow3, "横列３"})
	for _, d := range [][2]int{{6, 15}, {5, 15}, {6, 16}, {5, 16}} {
		out = append(out, spot{d[0], d[1], roulLow, "号码１－１０"})
	}
	for _, d := range [][2]int{{24, 15}, {23, 15}, {24, 16}, {23, 16}} {
		out = append(out, spot{d[0], d[1], roulHigh, "号码１１－２０"})
	}
	out = append(out, spot{15, 18, roul00, "轮盘(００)"})
	return out
}()

// rouletteCorners 是原版 roulette01.arg 的四个目标角，顺序与 WalkStart 完全相同。
var rouletteCorners = [4][2]int{{7, 5}, {7, 11}, {22, 11}, {22, 5}}

// rouletteStartRip 是 ResetDataStart 的 WalkStart：从第几个角出发、顺（1，往下一个角）还是逆（0）。
var rouletteStartRip = [4]int{1, 0, 1, 0}

type rouletteGame struct {
	master, pig *entity
	phase       int // 0 开放下注、1 停止下注（准备）、2 扑满乌力跑、3 停下等结算、4 结算完等下一局
	at          time.Time
	warned      bool
	route       [][2]int // 要依序走到的角（第一个是出发的角）
	wp, left    int
	nextStep    time.Time // 原版扑满乌力每 50ms 移动一步
}

func (w *World) newRoulette(now time.Time) *rouletteGame {
	ms, pigs := w.casinoFindNPC(casinoFloorRoul, "GambleMaster"), w.casinoFindNPC(casinoFloorRoul, "GambleRoulette")
	if len(ms) == 0 || len(pigs) == 0 {
		return nil
	}
	g := &rouletteGame{master: ms[0], pig: pigs[0], at: now}
	w.casino().open[casinoFloorRoul] = true
	return g
}

// rouletteRunSteps 是 RunRand：RAND(90,150) + 6 次 RAND(0,20)。
func (w *World) rouletteRunSteps() int {
	n := 90 + w.rnd.IntN(61)
	for range 6 {
		n += w.rnd.IntN(21)
	}
	return n
}

// rouletteStart 是 ResetDataStart：挑一个角出发，之后照方向一个角一个角绕（排 32 个角，_OTHER_ROUND 的 TestPointData）。
func rouletteRoute(start int) [][2]int {
	if start < 0 || start >= len(rouletteCorners) {
		return nil
	}
	step := 3 // rip=0：逆向，往前一个角
	if rouletteStartRip[start] == 1 {
		step = 1
	}
	route := make([][2]int, 0, 32)
	for range 32 {
		start = (start + step) % 4
		route = append(route, rouletteCorners[start])
	}
	return route
}

func (w *World) rouletteStart(g *rouletteGame) {
	start := w.rnd.IntN(4)
	g.route = rouletteRoute(start) // 原版从中央出发，第一目标是随机起点之后的下一个角
	g.wp = 0
	g.left = w.rouletteRunSteps()
}

// rouletteTick 是 NPC_Gamble_MasterLoop + NPC_Gamble_RouletteLoop。
func (w *World) rouletteTick(g *rouletteGame, now time.Time) {
	st := w.casino()
	fl := casinoFloorRoul
	switch g.phase {
	case 0:
		if !g.warned && now.Sub(g.at) >= rouletteOpenWarn {
			g.warned = true
			w.casinoSay(fl, g.master, "下注时间剩下２０秒。", colorYellow)
			w.casinoTeleport(g.pig, rouletteCenterX, rouletteCenterY) // 准备：扑满乌力回到中间
		}
		if now.Sub(g.at) >= rouletteOpenClose {
			st.open[fl] = false // SetCasinoMap：不能再押
			w.casinoTeleport(g.pig, rouletteCenterX, rouletteCenterY)
			w.casinoSay(fl, g.master, "停止下注！扑满乌力准备起跑啰！", colorYellow)
			g.phase, g.at = 1, now
		}
	case 1:
		if now.Sub(g.at) >= rouletteStandby {
			w.rouletteStart(g)
			w.casinoSay(fl, g.master, "扑满乌力出发了！", colorYellow)
			g.phase, g.at, g.nextStep = 2, now, now.Add(50*time.Millisecond)
		}
	case 2:
		if now.Before(g.nextStep) {
			return
		}
		pig := g.pig
		t := g.route[g.wp]
		if pig.x == t[0] && pig.y == t[1] { // 到了这个角：换下一个角（这一圈不走）
			if g.wp+1 < len(g.route) {
				g.wp++
				g.nextStep = now.Add(50 * time.Millisecond)
			} else {
				g.left = 0
				g.nextStep = now.Add(50 * time.Millisecond)
			}
			return
		}
		if g.left <= 0 {
			w.doAction(pig, actAttack, false) // 停下来做攻击的动作
			g.phase, g.at = 3, now
			return
		}
		g.left--
		w.casinoStep(pig, t[0], t[1])
		g.nextStep = now.Add(50 * time.Millisecond)
	case 3:
		if now.Sub(g.at) >= rouletteSettleWait {
			w.rouletteSettle(g, g.pig.x, g.pig.y)
			g.phase, g.at = 4, now
		}
	case 4:
		if now.Sub(g.at) >= rouletteSettleWait {
			st.open[fl] = true
			w.casinoSay(fl, g.master, "新的一局开始了，请大家下注！", colorYellow)
			g.phase, g.at, g.warned = 0, now, false
		}
	}
}

// rouletteSettle 是 defPlayerGold + Codef_Gold：扑满乌力停在 (x,y)，这一层押了的人逐张算。
func (w *World) rouletteSettle(g *rouletteGame, x, y int) {
	fl := casinoFloorRoul
	end, ok := rouletteTrack[[2]int{x, y}]
	if !ok { // 不在赛道上（不该发生）：这一局不算，押的积分还回去
		w.casinoSay(fl, g.master, "本回合不算！", colorYellow)
		w.casinoTakeStakes(fl, func(p *entity, types []int) {
			w.setGamblePoints(p, w.gamblePoints(p)+len(types))
		})
		w.casinoClearFloor(fl)
		return
	}
	if end.num <= 0 {
		w.casinoSay(fl, g.master, "号码Ｘ，通杀！", colorYellow)
	} else {
		w.casinoSay(fl, g.master, "中奖号码 ： "+end.label+" ", colorYellow)
	}
	w.casinoTakeStakes(fl, func(p *entity, types []int) {
		acc := w.gamblePoints(p)
		won := false
		for _, t := range types {
			win, label := rouletteWin(end, t)
			if win > 0 {
				won = true
				w.npcSay(p, g.master, fmt.Sprintf("恭喜你中了：%s，可拿得 %d 点积分", label, win))
				acc += win + 1 // _FIX_GAMBLENUM：加上一开始下注扣的积分
			} else {
				w.npcSay(p, g.master, label+"，扣 1 点积分") // 押的时候已经扣过了
			}
		}
		acc = max(0, min(rouletteMaxPoints, acc))
		w.setGamblePoints(p, acc)
		w.npcSay(p, g.master, fmt.Sprintf("你的游乐场积分累计为%d分。", acc))
		if !won {
			w.npcSay(p, g.master, "你所有押注都没中奖！")
		}
	})
	w.casinoClearFloor(fl)
}

// rouletteWin 是 defPlayerGold 对一张押注的判断：回传赔的分（没中为 0）与说明。
func rouletteWin(end rouletteEnd, t int) (int, string) {
	if t <= 0 {
		return 0, ""
	}
	switch {
	case end.num > 0 && t == end.num:
		if t == roul00 {
			return 40, end.label
		}
		return 20, end.label
	case end.rg > 0 && t == end.rg:
		if t == roulRed {
			return 1, "红"
		}
		return 1, "绿"
	case end.eo > 0 && t == end.eo:
		if t == roulOdd {
			return 1, "单"
		}
		return 1, "双"
	case end.si > 0 && t == end.si:
		return 2, "横列" + fw(t-100)
	case end.in > 0 && t == end.in:
		if t == roulLow {
			return 1, "  围１－１０"
		}
		return 1, "  围１１－２０"
	case end.num > 0 && t > roulDoubleK && (t>>16 == end.num || t&0xffff == end.num):
		return 10, "双号－" + end.label
	}
	switch {
	case t >= roulRed && t <= roulEven:
		return 0, "押注 红绿单双 没中"
	case t == roul00:
		return 0, "押注 数字00 没中"
	case t >= roulRow1 && t <= roulRow3:
		return 0, "押注 横列 没中"
	case t == roulLow || t == roulHigh:
		return 0, "押注   围 没中"
	case t > roulDoubleK:
		return 0, "押注 双号 没中"
	}
	return 0, "押注 数字 没中"
}

const (
	rouletteRuleText = "押注的方法：\n先向彩卷兑换员买彩卷，\n站在押注格旁边、面向格子，\n把彩卷丢下去就押好了。\n" +
		"每局最多押５张，押一张扣１分，\n扑满乌力停在哪一格就开哪一格。"
	rouletteRuleText2 = "下注约１分钟，剩下２０秒时\n会提醒大家。开奖时人要在这个\n房间里，离开或登出的话，押的\n" +
		"彩卷和积分都拿不回来唷！\n积分可以到游乐场银行换奖品。"
	rouletteOddsText = "赔率（押一张）：\n号码＋２０　　００＋４０\n双号＋１０　　横列＋２\n红、绿、单、双＋１\n" +
		"１－１０、１１－２０＋１\n没中－１，开出Ｘ全部通杀！"
)
