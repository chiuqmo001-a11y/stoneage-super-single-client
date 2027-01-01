package world

import (
	"fmt"
	"time"
)

// 机会十八豆（7008 骰子游乐间）：人龙杨格斯掷骰子，猜大小，押一张扣 1 分，猜中拿回 2 分（CasinoPay，押注格见 casinomap）。
// 掷骰主持人的源码查不到，以下是推定：
//   - 骰子用两颗（17173 3.0 游乐场介绍：「人龙杨格斯掷两颗骰子」），点数和 2–6 是小、8–12 是大，
//     7 点庄家通吃（char_base.h 有 DICE_ALLEAT「骰子_通吃」这一种，两颗骰子大小对称，只能落在 7）。
//   - 一局的节奏照命运大轮盘：开放下注 40 秒后提醒剩 20 秒，再 20 秒停止下注，3 秒后掷骰、结算，5 秒后开下一局。

const (
	diceOpenWarn  = 40 * time.Second
	diceOpenClose = 60 * time.Second
	diceRollWait  = 3 * time.Second
	diceNextWait  = 5 * time.Second
)

type diceGame struct {
	master *entity
	phase  int // 0 开放下注、1 停止下注、2 掷完等下一局
	at     time.Time
	warned bool
}

func (w *World) newDice(now time.Time) *diceGame {
	ms := w.casinoFindNPC(casinoFloorDice, "DiceMaster")
	if len(ms) == 0 {
		return nil
	}
	w.casino().open[casinoFloorDice] = true
	return &diceGame{master: ms[0], at: now}
}

// diceResult：原版 bigsmall.conf 明确规定 2、7、12 点由庄家通吃；只有 3–6 是小、8–11 是大。
func diceResult(a, b int) int {
	switch s := a + b; {
	case s == 2 || s == 7 || s == 12:
		return diceAllEat
	case s < 7:
		return diceSmall
	default:
		return diceBig
	}
}

func (w *World) diceTick(g *diceGame, now time.Time) {
	fl := casinoFloorDice
	switch g.phase {
	case 0:
		if !g.warned && now.Sub(g.at) >= diceOpenWarn {
			g.warned = true
			w.casinoSay(fl, g.master, "下注时间剩下２０秒。", colorYellow)
		}
		if now.Sub(g.at) >= diceOpenClose {
			w.casino().open[fl] = false
			w.casinoSay(fl, g.master, "停止下注！杨格斯要掷骰子啰！", colorYellow)
			g.phase, g.at = 1, now
		}
	case 1:
		if now.Sub(g.at) >= diceRollWait {
			a, b := 1+w.rnd.IntN(6), 1+w.rnd.IntN(6)
			w.diceSettle(g, a, b)
			g.phase, g.at = 2, now
		}
	case 2:
		if now.Sub(g.at) >= diceNextWait {
			w.casino().open[fl] = true
			w.casinoSay(fl, g.master, "新的一局开始了，请大家下注！", colorYellow)
			g.phase, g.at, g.warned = 0, now, false
		}
	}
}

// diceSettle 掷出 a、b 两颗，广播并结算。
func (w *World) diceSettle(g *diceGame, a, b int) {
	fl := casinoFloorDice
	w.doAction(g.master, actThrow, false)
	res := diceResult(a, b)
	text := fmt.Sprintf("杨格斯掷出了%s点和%s点，合计%s点：", fw(a), fw(b), fw(a+b))
	switch res {
	case diceBig:
		text += "大！"
	case diceSmall:
		text += "小！"
	default:
		text += "庄家通吃！"
	}
	w.casinoSay(fl, g.master, text, colorYellow)
	w.casinoPay(fl, g.master, res)
}

const diceRuleText = "机会十八豆的规则：\n杨格斯会掷两颗骰子，\n合计３～６点是小，\n" +
	"８～１１点是大，２、７、１２点庄家通吃。\n把彩卷丢在「大」或「小」的格子上，\n押一张扣１分，猜中拿回２分。\n" +
	"每局最多押５张，开奖时要在房间里。"
