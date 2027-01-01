package world

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"sa/server/internal/proto"
)

const gambleBankFloor = 7002 // 游乐场银行所在的楼层（只有测试用到；NPC 本身由资料里的 Function 放）

// casinoPlayer 让一个角色站在 floor 的 (x,y)、面向 dir（客户端方向），身上放 n 张彩卷（一格一张）。
func casinoPlayer(t *testing.T, w *World, name string, floor, x, y, dir, tickets int) (int, *fakeClient) {
	t.Helper()
	c := newChar(t, w.db, name, floor, x, y)
	cl := &fakeClient{}
	w.Enter(c, cl)
	id := int(c.ID)
	w.Do(func() {
		w.tickCasino() // 确保游乐场初始化
		p := w.players[id]
		w.placeOnFloor(p, floor, x, y, dir)
		for range tickets {
			w.addItem(p.inv, &Item{ID: casinoTicketID, Pile: 1})
		}
	})
	cl.take()
	return id, cl
}

func ticketSlot(w *World, id int) int {
	slot := -1
	w.Do(func() {
		for i, it := range w.players[id].inv {
			if it != nil && it.ID == casinoTicketID {
				slot = i
				return
			}
		}
	})
	return slot
}

func ticketCount(w *World, id int) int {
	n := 0
	w.Do(func() {
		for _, it := range w.players[id].inv {
			if it != nil && it.ID == casinoTicketID {
				n += it.count()
			}
		}
	})
	return n
}

func casinoHeard(msgs []proto.Message, sub string) bool {
	for _, m := range msgs {
		switch v := m.(type) {
		case *proto.ChatMsg:
			if strings.Contains(v.Text, sub) {
				return true
			}
		case *proto.NpcTalk:
			if strings.Contains(v.Text, sub) {
				return true
			}
		}
	}
	return false
}

func (w *World) testPoints(id int) (n int) {
	w.Do(func() { n = w.gamblePoints(w.players[id]) })
	return
}

// 丢彩卷下注：面前是押注格才算、先扣该格的积分、每局最多 5 张、停止下注时不能押、不是押注格什么都不做。
func TestCasinoDropStake(t *testing.T) {
	w, _, _ := setup(t)
	down := moveDir(0, 1)
	// 7003 (21,14) 面向下：面前 (21,15) 是「轮盘红１」
	id, cl := casinoPlayer(t, w, "roulette1", casinoFloorRoul, 21, 14, down, 7)
	w.Do(func() { w.casino().open[casinoFloorRoul] = true; w.setGamblePoints(w.players[id], 3) })
	for i := 1; i <= 5; i++ {
		w.ItemDrop(id, ticketSlot(w, id))
		if !casinoHeard(cl.take(), "轮盘红１") {
			t.Fatalf("第 %d 张应押在轮盘红１", i)
		}
	}
	if got := w.testPoints(id); got != -2 {
		t.Fatalf("押 5 张各扣 1 分：3 → -2，实际 %d", got)
	}
	if n := ticketCount(w, id); n != 2 {
		t.Fatalf("应剩 2 张彩卷，实际 %d", n)
	}
	w.ItemDrop(id, ticketSlot(w, id))
	if !casinoHeard(cl.take(), "五次") || ticketCount(w, id) != 2 || w.testPoints(id) != -2 {
		t.Fatal("第 6 张应拒绝（每局最多 5 张），彩卷与积分不变")
	}
	var markers int
	w.Do(func() { markers = len(w.casino().markers[casinoFloorRoul]) })
	if markers != 5 {
		t.Fatalf("格子上应摆着 5 张彩卷，实际 %d", markers)
	}

	// 竞速场：押一张扣 2 分；停止下注时不能押；面前不是押注格不丢
	id2, cl2 := casinoPlayer(t, w, "racer1", casinoFloorRace, 22, 20, down, 3)
	w.Do(func() { w.casino().open[casinoFloorRace] = true })
	w.ItemDrop(id2, ticketSlot(w, id2))
	if !casinoHeard(cl2.take(), "竞速场－宠物１") || w.testPoints(id2) != -2 {
		t.Fatalf("竞速押一张扣 2 分：%d", w.testPoints(id2))
	}
	w.Do(func() { w.casino().open[casinoFloorRace] = false })
	w.ItemDrop(id2, ticketSlot(w, id2))
	if !casinoHeard(cl2.take(), "现在无法下注") || ticketCount(w, id2) != 2 {
		t.Fatal("停止下注时应拒绝")
	}
	w.Do(func() {
		w.casino().open[casinoFloorRace] = true
		w.placeOnFloor(w.players[id2], casinoFloorRace, 22, 14, down)
	})
	cl2.take()
	w.ItemDrop(id2, ticketSlot(w, id2))
	if ticketCount(w, id2) != 2 || w.testPoints(id2) != -2 {
		t.Fatal("面前不是押注格时彩卷不该丢出去")
	}
}

// 轮盘赛道 42 格、押注格的数目，与各种开奖的赔付。
func TestRaceAndDiceBetSpotCoordinates(t *testing.T) {
	// 与原版 char_item.c 的 casinomap 逐格核对：竞速场 21 格、十八豆 30 格。
	want := map[int]map[[2]int]casinoSpot{
		casinoFloorRace: {},
		casinoFloorDice: {},
	}
	for x := 22; x <= 28; x++ {
		want[casinoFloorRace][[2]int{x, 21}] = casinoSpot{typ: petRace1, label: "竞速场－宠物１", acc: 2}
		want[casinoFloorRace][[2]int{x, 24}] = casinoSpot{typ: petRace2, label: "竞速场－宠物２", acc: 2}
		want[casinoFloorRace][[2]int{x, 27}] = casinoSpot{typ: petRace3, label: "竞速场－宠物３", acc: 2}
	}
	for y := 13; y <= 15; y++ {
		for x := 13; x <= 17; x++ {
			want[casinoFloorDice][[2]int{x, y}] = casinoSpot{typ: diceBig, label: "骰子－大", acc: 1}
		}
		for x := 8; x <= 12; x++ {
			want[casinoFloorDice][[2]int{x, y}] = casinoSpot{typ: diceSmall, label: "骰子－小", acc: 1}
		}
	}
	for floor, expected := range want {
		actual := casinoSpots[floor]
		if len(actual) != len(expected) {
			t.Errorf("%d 楼下注格应有 %d 格，实际 %d", floor, len(expected), len(actual))
		}
		for pos, exp := range expected {
			got, ok := actual[pos]
			if !ok || got != exp {
				t.Errorf("%d 楼 %v 应为 %+v，实际 %+v（存在=%v）", floor, pos, exp, got, ok)
			}
		}
		for pos, got := range actual {
			if exp, ok := expected[pos]; !ok || exp != got {
				t.Errorf("%d 楼多出或错配下注格 %v：%+v", floor, pos, got)
			}
		}
	}
}

func TestCasinoPickBackRaceAndDice(t *testing.T) {
	w, _, _ := setup(t)
	down := moveDir(0, 1)
	raceID, raceClient := casinoPlayer(t, w, "pick-race", casinoFloorRace, 22, 20, down, 2)
	diceID, diceClient := casinoPlayer(t, w, "pick-dice", casinoFloorDice, 13, 12, down, 2)
	w.Do(func() {
		st := w.casino()
		st.open[casinoFloorRace], st.open[casinoFloorDice] = true, true
		w.setGamblePoints(w.players[raceID], 10)
		w.setGamblePoints(w.players[diceID], 10)
	})
	w.ItemDrop(raceID, ticketSlot(w, raceID)) // 竞速宠物１：扣 2
	w.ItemDrop(diceID, ticketSlot(w, diceID)) // 十八豆大：扣 1
	raceClient.take()
	diceClient.take()
	if w.testPoints(raceID) != 8 || w.testPoints(diceID) != 9 {
		t.Fatalf("下注扣分不符：竞速 %d、十八豆 %d", w.testPoints(raceID), w.testPoints(diceID))
	}
	w.PickUp(raceID, down)
	w.PickUp(diceID, down)
	if !casinoHeard(raceClient.take(), "取回") || !casinoHeard(diceClient.take(), "取回") {
		t.Fatal("竞速与十八豆的本人彩卷应可在开放下注期间取回")
	}
	if w.testPoints(raceID) != 10 || w.testPoints(diceID) != 10 ||
		ticketCount(w, raceID) != 2 || ticketCount(w, diceID) != 2 {
		t.Fatalf("取回应退还原扣积分并返还彩卷：竞速=%d/%d 十八豆=%d/%d",
			w.testPoints(raceID), ticketCount(w, raceID), w.testPoints(diceID), ticketCount(w, diceID))
	}
}

func TestRouletteBetSpotCoordinates(t *testing.T) {
	// 逐格核对原版 char_item.c 的 casinomap（7003），避免只测总数却漏掉错位或错押类型。
	want := map[[2]int]int{}
	put := func(x, y, typ int) { want[[2]int{x, y}] = typ }
	for _, v := range [][3]int{
		{21, 15, 11}, {17, 15, 13}, {13, 15, 15}, {21, 21, 16}, {17, 21, 18},
		{15, 21, 19}, {13, 21, 20}, {13, 18, 23}, {9, 21, 27}, {21, 18, 28},
		{19, 15, 42}, {15, 15, 44}, {19, 21, 47}, {11, 15, 51}, {9, 15, 52},
		{11, 18, 54}, {9, 18, 55}, {11, 21, 56}, {19, 18, 59}, {17, 18, 60},
	} {
		put(v[0], v[1], v[2])
	}
	for _, v := range [][3]int{
		{17, 24, roulRed}, {16, 24, roulRed}, {17, 25, roulRed}, {16, 25, roulRed},
		{14, 24, roulGreen}, {13, 24, roulGreen}, {14, 25, roulGreen}, {13, 25, roulGreen},
		{11, 24, roulOdd}, {10, 24, roulOdd}, {11, 25, roulOdd}, {10, 25, roulOdd},
		{20, 24, roulEven}, {19, 24, roulEven}, {20, 25, roulEven}, {19, 25, roulEven},
		{8, 15, roulRow1}, {8, 18, roulRow2}, {8, 21, roulRow3},
		{6, 15, roulLow}, {5, 15, roulLow}, {6, 16, roulLow}, {5, 16, roulLow},
		{24, 15, roulHigh}, {23, 15, roulHigh}, {24, 16, roulHigh}, {23, 16, roulHigh},
		{15, 18, roul00},
	} {
		put(v[0], v[1], v[2])
	}
	for _, v := range [][4]int{
		{20, 15, 11, 42}, {18, 15, 13, 42}, {16, 15, 13, 44}, {14, 15, 15, 44},
		{12, 15, 15, 51}, {10, 15, 52, 51}, {20, 18, 28, 59}, {18, 18, 60, 59},
		{16, 18, 60, 75}, {14, 18, 23, 75}, {12, 18, 23, 54}, {10, 18, 55, 54},
		{20, 21, 16, 47}, {18, 21, 18, 47}, {16, 21, 18, 19}, {14, 21, 20, 19},
		{12, 21, 20, 56}, {10, 21, 27, 56},
	} {
		put(v[0], v[1], v[2]<<16+v[3])
	}
	got := casinoSpots[casinoFloorRoul]
	if len(got) != len(want) {
		t.Fatalf("原版轮盘押注格应有 %d 格，实际 %d", len(want), len(got))
	}
	for pos, typ := range want {
		if actual, ok := got[pos]; !ok || actual.typ != typ {
			t.Errorf("原版押注格 %v 应为类型 %d，实际 %+v（存在=%v）", pos, typ, actual, ok)
		}
	}
	for pos, actual := range got {
		if typ, ok := want[pos]; !ok || typ != actual.typ {
			t.Errorf("多出或错配押注格 %v：类型 %d", pos, actual.typ)
		}
	}
}

func TestRouletteTables(t *testing.T) {
	if len(rouletteTrack) != 42 {
		t.Fatalf("赛道应有 42 格，实际 %d", len(rouletteTrack))
	}
	for x := 7; x <= 22; x++ {
		for y := 5; y <= 11; y++ {
			_, on := rouletteTrack[[2]int{x, y}]
			ring := x == 7 || x == 22 || y == 5 || y == 11
			if on != ring {
				t.Fatalf("(%d,%d) 在不在赛道上不对", x, y)
			}
		}
	}
	nums := map[int]int{}
	for _, e := range rouletteTrack {
		nums[e.num]++
	}
	for n := 1; n <= 20; n++ {
		if nums[rouletteNumCode(n)] != 2 {
			t.Fatalf("号码 %d 应有 2 格", n)
		}
	}
	if len(casinoSpots[casinoFloorRoul]) != 20+16+18+3+8+1 {
		t.Fatalf("轮盘押注格数目不对：%d", len(casinoSpots[casinoFloorRoul]))
	}

	red1 := rouletteTrack[[2]int{22, 8}] // 红１：单、横列１、1–10
	cases := []struct {
		end  rouletteEnd
		bet  int
		want int
	}{
		{red1, rouletteNumCode(1), 20},
		{red1, roulRed, 1}, {red1, roulGreen, 0},
		{red1, roulOdd, 1}, {red1, roulEven, 0},
		{red1, roulRow1, 2}, {red1, roulRow2, 0},
		{red1, roulLow, 1}, {red1, roulHigh, 0},
		{red1, rouletteNumCode(1)<<16 + rouletteNumCode(2), 10},
		{red1, rouletteNumCode(3)<<16 + rouletteNumCode(2), 0},
		{red1, rouletteNumCode(2), 0},
		{rouletteTrack[[2]int{22, 11}], roul00, 40},
		{rouletteTrack[[2]int{22, 11}], roulRow2, 2},
		{rouletteTrack[[2]int{22, 11}], rouletteNumCode(20)<<16 + roul00, 10},
		{rouletteTrack[[2]int{22, 11}], roulRed, 0},
		{rouletteTrack[[2]int{22, 11}], roulOdd, 0},
		{rouletteTrack[[2]int{7, 5}], roulRed, 0}, // X 通杀
		{rouletteTrack[[2]int{7, 5}], roulRow1, 0},
		{rouletteTrack[[2]int{7, 5}], roulLow, 0},
		{rouletteTrack[[2]int{18, 5}], roulGreen, 1}, // 绿７：单、横列３
		{rouletteTrack[[2]int{18, 5}], roulOdd, 1},
		{rouletteTrack[[2]int{18, 5}], roulRow3, 2},
	}
	for i, c := range cases {
		if got, _ := rouletteWin(c.end, c.bet); got != c.want {
			t.Errorf("第 %d 项：开 %s 押 %d 应赔 %d，实际 %d", i, c.end.label, c.bet, c.want, got)
		}
	}
}

// 轮盘结算：中了加「赔 + 1」，没中不再扣，最低 0、最高 10000；不在房间的押注作废。
func TestRouletteSettle(t *testing.T) {
	w, _, _ := setup(t)
	id, cl := casinoPlayer(t, w, "roulette2", casinoFloorRoul, 14, 14, 0, 0)
	id2, _ := casinoPlayer(t, w, "roulette3", casinoFloorRoul, 15, 14, 0, 0)
	id3, _ := casinoPlayer(t, w, "roulette4", casinoFloorRoul, 16, 14, 0, 0)
	var ok bool
	w.Do(func() {
		st := w.casino()
		ok = st.roulette != nil
		if !ok {
			return
		}
		p := w.players[id]
		// 押了 号码红１、红、绿 三张，押之前 10 分 → 押完 7 分
		w.setGamblePoints(p, 7)
		st.stakes[id] = &casinoStake{floor: casinoFloorRoul, types: []int{rouletteNumCode(1), roulRed, roulGreen}}
		// 积分 0 押一张没中：-1 → 0
		w.setGamblePoints(w.players[id2], -1)
		st.stakes[id2] = &casinoStake{floor: casinoFloorRoul, types: []int{roulGreen}}
		// 离开房间的人：押注作废
		w.setGamblePoints(w.players[id3], 4)
		st.stakes[id3] = &casinoStake{floor: casinoFloorRoul, types: []int{rouletteNumCode(1)}}
		w.placeOnFloor(w.players[id3], 7002, 42, 28, 0)
		w.rouletteSettle(st.roulette, 22, 8) // 开红１
	})
	if !ok {
		t.Fatal("7003 应有轮盘主持人与扑满乌力")
	}
	if got := w.testPoints(id); got != 7+21+2 {
		t.Fatalf("号码 +20(+1)、红 +1(+1)、绿没中：7 → 30，实际 %d", got)
	}
	msgs := cl.take()
	if !casinoHeard(msgs, "中奖号码") || !casinoHeard(msgs, "累计为30分") {
		t.Fatal("应广播中奖号码并告知积分")
	}
	if got := w.testPoints(id2); got != 0 {
		t.Fatalf("积分最低 0：%d", got)
	}
	if got := w.testPoints(id3); got != 4 {
		t.Fatalf("不在房间的押注作废、积分不动：%d", got)
	}
	// 上限 10000
	w.Do(func() {
		st := w.casino()
		w.setGamblePoints(w.players[id], 9990)
		st.stakes[id] = &casinoStake{floor: casinoFloorRoul, types: []int{roul00}}
		w.rouletteSettle(st.roulette, 22, 11)
	})
	if got := w.testPoints(id); got != rouletteMaxPoints {
		t.Fatalf("轮盘积分上限 10000：%d", got)
	}
	// X 通杀
	w.Do(func() {
		st := w.casino()
		w.setGamblePoints(w.players[id], 5)
		st.stakes[id] = &casinoStake{floor: casinoFloorRoul, types: []int{roulRed, roulGreen, roulOdd, roulEven, roulLow}}
		w.rouletteSettle(st.roulette, 7, 5)
	})
	if got := w.testPoints(id); got != 5 || !casinoHeard(cl.take(), "通杀") {
		t.Fatalf("开 X 全输：%d", got)
	}
}

// 整局轮盘：开放下注 → 停止 → 扑满乌力跑 → 停在赛道上 → 结算 → 下一局。
func TestRoulettePayoutTable(t *testing.T) {
	// 逐项对照原版 npc_gamblemaster.c 的 EndTypedef（红绿、单双、横列、围）。
	want := []struct {
		n, code, color, parity, row, rangeCode int
	}{
		{1, 11, roulRed, roulOdd, roulRow1, roulLow},
		{2, 42, roulGreen, roulEven, roulRow1, roulLow},
		{3, 13, roulRed, roulOdd, roulRow1, roulLow},
		{4, 44, roulGreen, roulEven, roulRow1, roulLow},
		{5, 15, roulRed, roulOdd, roulRow1, roulLow},
		{6, 16, roulRed, roulEven, roulRow3, roulLow},
		{7, 47, roulGreen, roulOdd, roulRow3, roulLow},
		{8, 18, roulRed, roulEven, roulRow3, roulLow},
		{9, 19, roulRed, roulOdd, roulRow3, roulLow},
		{10, 20, roulRed, roulEven, roulRow3, roulLow},
		{11, 51, roulGreen, roulOdd, roulRow1, roulHigh},
		{12, 52, roulGreen, roulEven, roulRow1, roulHigh},
		{13, 23, roulRed, roulOdd, roulRow2, roulHigh},
		{14, 54, roulGreen, roulEven, roulRow2, roulHigh},
		{15, 55, roulGreen, roulOdd, roulRow2, roulHigh},
		{16, 56, roulGreen, roulEven, roulRow3, roulHigh},
		{17, 27, roulRed, roulOdd, roulRow3, roulHigh},
		{18, 28, roulRed, roulEven, roulRow2, roulHigh},
		{19, 59, roulGreen, roulOdd, roulRow2, roulHigh},
		{20, 60, roulGreen, roulEven, roulRow2, roulHigh},
	}
	for _, tc := range want {
		end := rouletteNumEnd(tc.n)
		if end.num != tc.code || end.rg != tc.color || end.eo != tc.parity || end.si != tc.row || end.in != tc.rangeCode {
			t.Errorf("号码 %d 对照原版 EndTypedef 错误：%+v", tc.n, end)
		}
		if got, _ := rouletteWin(end, tc.code); got != 20 {
			t.Errorf("号码 %d 本号中奖应 +20，实际 %d", tc.n, got)
		}
		for _, bet := range []struct{ typ, payout int }{
			{tc.color, 1}, {tc.parity, 1}, {tc.row, 2}, {tc.rangeCode, 1},
		} {
			if got, _ := rouletteWin(end, bet.typ); got != bet.payout {
				t.Errorf("号码 %d 押类型 %d 应 +%d，实际 %d", tc.n, bet.typ, bet.payout, got)
			}
		}
	}
	zero := rouletteTrack[[2]int{22, 11}]
	if zero.num != roul00 || zero.si != roulRow2 || zero.rg != 0 || zero.eo != 0 || zero.in != 0 {
		t.Fatalf("00 格应只有 00 号码与横列 2 属性：%+v", zero)
	}
	if got, _ := rouletteWin(zero, roul00); got != 40 {
		t.Fatalf("押 00 应 +40，实际 %d", got)
	}
	if got, _ := rouletteWin(zero, roulRow2); got != 2 {
		t.Fatalf("00 应属于横列 2，实际 +%d", got)
	}
	x := rouletteTrack[[2]int{7, 5}]
	for _, bet := range []int{roulRed, roulGreen, roulOdd, roulEven, roul00, roulRow1, roulRow2, roulRow3, roulLow, roulHigh, 11, 42, (11 << 16) + 42} {
		if got, _ := rouletteWin(x, bet); got != 0 {
			t.Errorf("X 通杀格不应有任何中奖类型，押 %d 却 +%d", bet, got)
		}
	}
	if got, _ := rouletteWin(rouletteNumEnd(1), (11<<16)+42); got != 10 {
		t.Fatalf("双号包含本局号码应 +10，实际 %d", got)
	}
	if got, _ := rouletteWin(rouletteNumEnd(1), (13<<16)+42); got != 0 {
		t.Fatalf("双号未包含本局号码不应中奖，实际 %d", got)
	}
}

func TestRouletteRoutes(t *testing.T) {
	want := [][][2]int{
		{{7, 11}, {22, 11}, {22, 5}, {7, 5}},
		{{7, 5}, {22, 5}, {22, 11}, {7, 11}},
		{{22, 5}, {7, 5}, {7, 11}, {22, 11}},
		{{22, 11}, {7, 11}, {7, 5}, {22, 5}},
	}
	for start := range want {
		got := rouletteRoute(start)
		if len(got) != 32 {
			t.Fatalf("起点 %d 应有 32 个转角目标，实际 %d", start, len(got))
		}
		for i, p := range got {
			if p != want[start][i%4] {
				t.Fatalf("起点 %d 第 %d 个目标应为 %v，实际 %v", start, i, want[start][i%4], p)
			}
		}
	}
	if rouletteRoute(-1) != nil || rouletteRoute(4) != nil {
		t.Fatal("无效起点应回传 nil")
	}
}

func TestRouletteRound(t *testing.T) {
	w, _, _ := setup(t)
	id, cl := casinoPlayer(t, w, "roulette5", casinoFloorRoul, 17, 23, moveDir(0, 1), 1)
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	w.Do(func() {
		w.now = func() time.Time { return clock }
		g := w.casino().roulette
		g.phase, g.at, g.warned = 0, clock, false
		w.casino().open[casinoFloorRoul] = true
		w.setGamblePoints(w.players[id], 10)
	})
	w.ItemDrop(id, ticketSlot(w, id)) // (17,24) 押红
	cl.take()
	advance := func(d time.Duration) {
		w.Do(func() {
			clock = clock.Add(d)
			w.now = func() time.Time { return clock }
			w.tickRoulette()
		})
	}
	advance(73 * time.Second)
	var phase int
	w.Do(func() { phase = w.casino().roulette.phase })
	if phase != 1 || !casinoHeard(cl.take(), "停止下注") {
		t.Fatalf("72 秒后应停止下注：phase %d", phase)
	}
	advance(7 * time.Second)
	var beforeX, beforeY, afterX, afterY int
	w.Do(func() { beforeX, beforeY = w.casino().roulette.pig.x, w.casino().roulette.pig.y })
	advance(49 * time.Millisecond)
	w.Do(func() { afterX, afterY = w.casino().roulette.pig.x, w.casino().roulette.pig.y })
	if afterX != beforeX || afterY != beforeY {
		t.Fatal("轮盘宠物不应在 50ms 间隔前移动")
	}
	advance(time.Millisecond)
	w.Do(func() { afterX, afterY = w.casino().roulette.pig.x, w.casino().roulette.pig.y })
	if afterX == beforeX && afterY == beforeY {
		t.Fatal("轮盘宠物应在 50ms 到期时移动一步")
	}
	for i := 0; i < 400 && phase != 3; i++ {
		advance(200 * time.Millisecond)
		w.Do(func() { phase = w.casino().roulette.phase })
	}
	if phase != 3 {
		t.Fatal("扑满乌力应在 400 步内停下")
	}
	var end rouletteEnd
	var on bool
	w.Do(func() { pig := w.casino().roulette.pig; end, on = rouletteTrack[[2]int{pig.x, pig.y}] })
	if !on {
		t.Fatal("扑满乌力应停在赛道上")
	}
	advance(4 * time.Second)
	want := 9
	if end.rg == roulRed {
		want = 11
	}
	if got := w.testPoints(id); got != want {
		t.Fatalf("开 %s，押红的积分应为 %d，实际 %d", end.label, want, got)
	}
	advance(4 * time.Second)
	var open bool
	w.Do(func() { open = w.casino().open[casinoFloorRoul]; phase = w.casino().roulette.phase })
	if !open || phase != 0 {
		t.Fatal("结算后应开下一局")
	}
	w.Do(func() { open = len(w.casino().markers[casinoFloorRoul]) == 0 })
	if !open {
		t.Fatal("开奖后格子上的彩卷应收走")
	}
}

// 竞速与十八豆的结算（CasinoPay）：押中的种类每张加回 积分×2，最低 0。
func TestCasinoPayRaceDice(t *testing.T) {
	w, _, _ := setup(t)
	id, _ := casinoPlayer(t, w, "racer2", casinoFloorRace, 22, 20, 0, 0)
	id2, _ := casinoPlayer(t, w, "racer3", casinoFloorRace, 23, 20, 0, 0)
	id3, _ := casinoPlayer(t, w, "dicer1", casinoFloorDice, 13, 16, 0, 0)
	w.Do(func() {
		st := w.casino()
		if st.race == nil || st.dice == nil {
			t.Error("7005、7008 应有主持人")
			return
		}
		w.setGamblePoints(w.players[id], 6) // 押之前 10 分，押了宠物１两张
		st.stakes[id] = &casinoStake{floor: casinoFloorRace, types: []int{petRace1, petRace1}}
		w.setGamblePoints(w.players[id2], -2) // 押之前 0 分，押宠物２一张
		st.stakes[id2] = &casinoStake{floor: casinoFloorRace, types: []int{petRace2}}
		w.casinoPay(casinoFloorRace, st.race.master, petRace1)
		w.setGamblePoints(w.players[id3], 3) // 押之前 6 分，大两张、小一张
		st.stakes[id3] = &casinoStake{floor: casinoFloorDice, types: []int{diceBig, diceBig, diceSmall}}
		w.diceSettle(st.dice, 5, 6)
	})
	if got := w.testPoints(id); got != 14 {
		t.Fatalf("竞速押中两张：10 − 4 + 8 = 14，实际 %d", got)
	}
	if got := w.testPoints(id2); got != 0 {
		t.Fatalf("竞速没中，最低 0：%d", got)
	}
	if got := w.testPoints(id3); got != 7 {
		t.Fatalf("十八豆开大：6 − 3 + 大两张各拿回 2 = 7，实际 %d", got)
	}
	for a := 1; a <= 6; a++ {
		for b := 1; b <= 6; b++ {
			sum, want := a+b, diceBig
			switch {
			case sum == 2 || sum == 7 || sum == 12:
				want = diceAllEat
			case sum < 7:
				want = diceSmall
			}
			if got := diceResult(a, b); got != want {
				t.Errorf("%d+%d（%d点）应为 %d，实际 %d", a, b, sum, want, got)
			}
		}
	}
}

// 整局十八豆：停止下注后掷骰、主持人播放投掷动作、结算后开启下一局。
func TestDiceHouseWinsNoPayout(t *testing.T) {
	w, _, _ := setup(t)
	id, _ := casinoPlayer(t, w, "dice-house", casinoFloorDice, 13, 16, 0, 0)
	w.Do(func() {
		g := w.casino().dice
		w.setGamblePoints(w.players[id], 8) // 两张下注后：10 - 2
		w.casino().stakes[id] = &casinoStake{floor: casinoFloorDice, types: []int{diceBig, diceSmall}}
		w.diceSettle(g, 1, 1) // 2 点：庄家通吃
	})
	if got := w.testPoints(id); got != 8 {
		t.Fatalf("2 点庄家通吃时大小两边都不能返还，积分应保持 8，实际 %d", got)
	}
}

func TestDiceRound(t *testing.T) {
	w, _, _ := setup(t)
	_, cl := casinoPlayer(t, w, "dice-round", casinoFloorDice, 13, 16, 0, 0)
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	w.Do(func() {
		w.now = func() time.Time { return clock }
		g := w.casino().dice
		if g == nil || g.master == nil {
			t.Error("7008 应有大小骰子主持人")
			return
		}
		g.phase, g.at, g.warned = 0, clock, false
		w.casino().open[casinoFloorDice] = true
	})
	cl.take()
	advance := func(d time.Duration) {
		w.Do(func() {
			clock = clock.Add(d)
			w.now = func() time.Time { return clock }
			w.tickCasino()
		})
	}
	advance(diceOpenClose + time.Second)
	var phase int
	var open bool
	w.Do(func() { phase, open = w.casino().dice.phase, w.casino().open[casinoFloorDice] })
	if phase != 1 || open {
		t.Fatalf("停止下注后应进入等待掷骰阶段：phase=%d open=%v", phase, open)
	}
	advance(diceRollWait)
	w.Do(func() {
		g := w.casino().dice
		phase = g.phase
		if g.master.act != actThrow+1 {
			t.Errorf("掷骰时主持人应执行投掷动作：act=%d", g.master.act)
		}
	})
	if phase != 2 {
		t.Fatalf("掷骰结算后应进入等待下一局：phase=%d", phase)
	}
	if !casinoHeard(cl.take(), "点") {
		t.Fatal("掷骰后应向玩家广播点数结果")
	}
	advance(diceNextWait)
	w.Do(func() { phase, open = w.casino().dice.phase, w.casino().open[casinoFloorDice] })
	if phase != 0 || !open {
		t.Fatalf("等待结束后应开放下一局：phase=%d open=%v", phase, open)
	}
	if !casinoHeard(cl.take(), "新的一局开始") {
		t.Fatal("下一局开始时应广播提示")
	}
}

// 竞速宠物移动间隔：核对原版 20–100ms 随机步进。
func TestRacePetMoveInterval(t *testing.T) {
	w, _, _ := setup(t)
	_, _ = casinoPlayer(t, w, "race-interval", casinoFloorRace, 22, 20, 0, 0)
	var foundNormal bool
	w.Do(func() {
		now := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
		w.now = func() time.Time { return now }
		g := w.casino().race
		p := g.pets[0]
		start := raceRoute(0)[0]
		for range 100 {
			p.x, p.y = start[0], start[1]
			g.wp[0] = 1
			g.next[0] = now
			w.racePetStep(g, 0, p, now)
			d := g.next[0].Sub(now)
			if d >= 20*time.Millisecond && d <= 100*time.Millisecond {
				foundNormal = true
				break
			}
		}
	})
	if !foundNormal {
		t.Fatal("竞速宠物一般移动间隔应为原版 RAND(20,100) 毫秒")
	}
}

func TestRaceShowstopDisablesPauseAtFirstFinalStraightPoint(t *testing.T) {
	w, _, _ := setup(t)
	_, _ = casinoPlayer(t, w, "race-showstop", casinoFloorRace, 22, 20, 0, 0)
	var failure string
	w.Do(func() {
		now := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
		w.now = func() time.Time { return now }
		g := w.casino().race
		p := g.pets[0]
		route := raceRoute(0)
		targetIndex := -1
		for i, point := range route {
			if point[0] <= route[len(route)-1][0] && point[1] >= raceStretchY {
				targetIndex = i
				break
			}
		}
		if targetIndex <= 0 {
			failure = "找不到原版 showstop 最后一段的第一个目标点"
			return
		}
		for range 20 {
			p.x, p.y = route[targetIndex-1][0], route[targetIndex-1][1]
			g.wp[0] = targetIndex
			g.next[0] = now
			w.racePetStep(g, 0, p, now)
			d := g.next[0].Sub(now)
			if d < 20*time.Millisecond || d > 100*time.Millisecond {
				failure = "进入 showstop 直线后不应再触发停顿，间隔应为 20–100ms，实际 " + d.String()
				return
			}
		}
	})
	if failure != "" {
		t.Fatal(failure)
	}
}

func TestRaceRoutes(t *testing.T) {
	want := [][][2]int{
		{{33, 33}, {33, 12}, {18, 11}, {17, 33}},
		{{35, 26}, {35, 10}, {16, 9}, {15, 33}},
		{{37, 18}, {37, 8}, {14, 7}, {13, 33}},
	}
	for i, expected := range want {
		got := raceRoute(i)
		if len(got) != len(expected) {
			t.Fatalf("第 %d 只宠物路线段数错误：%v", i+1, got)
		}
		for j := range expected {
			if got[j] != expected[j] {
				t.Fatalf("第 %d 只宠物路线第 %d 點错误：得到 %v，预期 %v", i+1, j+1, got[j], expected[j])
			}
		}
	}
	if got := raceRoute(-1); got != nil {
		t.Fatalf("无效宠物编号应返回 nil：%v", got)
	}
	if got := raceRoute(3); got != nil {
		t.Fatalf("无效宠物编号应返回 nil：%v", got)
	}
}

// 整局竞速：2 分钟后开跑，三只都到终点，第一名的押注拿回 4 分，30 秒后换一组宠物。
func TestRaceRound(t *testing.T) {
	w, _, _ := setup(t)
	id, cl := casinoPlayer(t, w, "racer4", casinoFloorRace, 22, 20, moveDir(0, 1), 0)
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	advance := func(d time.Duration) {
		w.Do(func() {
			clock = clock.Add(d)
			w.now = func() time.Time { return clock }
			w.tickRace()
		})
	}
	w.Do(func() {
		w.now = func() time.Time { return clock }
		g := w.casino().race
		w.raceReset(g, clock, false)
		st := w.casino()
		w.setGamblePoints(w.players[id], 4) // 押之前 10 分，三只各押一张
		st.stakes[id] = &casinoStake{floor: casinoFloorRace, types: []int{petRace1, petRace2, petRace3}}
	})
	advance(121 * time.Second)
	if !casinoHeard(cl.take(), "停止下注") {
		t.Fatal("2 分钟后应开跑")
	}
	var firstStep, masterCheck time.Time
	w.Do(func() {
		firstStep = w.casino().race.next[0]
		masterCheck = w.casino().race.masterNext
	})
	if !firstStep.Equal(clock.Add(time.Second)) {
		t.Fatalf("原版开跑后宠物首次 LOOPINTERVAL 应为 1 秒，实际 %v", firstStep.Sub(clock))
	}
	if !masterCheck.Equal(clock.Add(3 * time.Second)) {
		t.Fatalf("原版主持人竞速期间应每 3 秒检查一次，首次检查时间错误：%v", masterCheck.Sub(clock))
	}
	phase := 1
	for i := 0; i < 6000 && phase == 1; i++ {
		advance(20 * time.Millisecond)
		w.Do(func() { phase = w.casino().race.phase })
	}
	if phase != 2 {
		t.Fatal("三只宠物应跑完")
	}
	if !casinoHeard(cl.take(), "胜利的宠物是") {
		t.Fatal("应宣布第一名")
	}
	if got := w.testPoints(id); got != 8 {
		t.Fatalf("三只各押一张（10 − 6 = 4），第一名那张拿回 4：应为 8，实际 %d", got)
	}
	var winnerWins int
	var nextWinnerAction time.Time
	w.Do(func() {
		g := w.casino().race
		winnerWins = g.wins[g.group][g.winner]
		nextWinnerAction = g.say
	})
	if winnerWins != 1 {
		t.Fatalf("原版每局只为第一名累计一场胜利，实际胜场 %d", winnerWins)
	}
	if !nextWinnerAction.Equal(clock.Add(10 * time.Second)) {
		t.Fatalf("原版冠军展示动作应每 10 秒执行一次，首次应延迟 10 秒，实际 %v", nextWinnerAction.Sub(clock))
	}
	advance(31 * time.Second)
	var open bool
	var hidden int
	w.Do(func() {
		g := w.casino().race
		open = w.casino().open[casinoFloorRace] && g.phase == 0
		for i, p := range g.pets {
			if g.hidden[i] || w.floors[casinoFloorRace][p.id] == nil {
				hidden++
			}
		}
	})
	if !open || hidden != 0 {
		t.Fatalf("30 秒后应换组开下一局、三只宠物都回到起点（藏着 %d 只）", hidden)
	}
}

// 游乐场银行：单机版只办积分（存钱、领钱的入口已删，只留 ESC 随身银行），选单不再有存石币 / 领石币。
func TestGambleBank(t *testing.T) {
	w, _, _ := setup(t)
	id, cl := casinoPlayer(t, w, "banker1", gambleBankFloor, 9, 70, moveDir(-1, 0), 0)
	var bank *entity
	w.Do(func() {
		for _, e := range w.floors[gambleBankFloor] {
			if e.npc != nil && e.npc.Function == "GambleBank" {
				bank = e
			}
		}
		w.players[id].char.Gold = 1000
	})
	if bank == nil {
		t.Fatal("7002 (8,70) 的职员应是游乐场银行")
	}
	w.Talk(id, bank.id)
	win, ok := find[*proto.NpcWindow](cl.take())
	if !ok || win.Seq != seqBankMain {
		t.Fatal("应打开银行选单")
	}
	if strings.Contains(win.Text, "《存石币》") || strings.Contains(win.Text, "《领石币》") {
		t.Fatalf("游乐场银行不应再有存钱 / 领钱：%q", win.Text)
	}
	if selectLine(win.Text, 1) != "　　　《积分换奖品》" || selectLine(win.Text, 2) != "　　　《查询积分》" {
		t.Fatalf("选单第 1、2 项应是积分换奖品、查询积分：%q", win.Text)
	}
	w.NpcWindowReply(id, bank.id, seqBankMain, 0, "2")
	if m, ok := find[*proto.NpcWindow](cl.take()); !ok || m.Seq != seqBankEnd || !strings.Contains(m.Text, "积分") {
		t.Fatal("选第 2 项应显示积分")
	}
	var gold int
	w.Do(func() { gold = w.players[id].char.Gold })
	if gold != 1000 {
		t.Fatalf("游乐场银行不应动到身上的石币：%d", gold)
	}

	// 积分换奖品：25 分换「有气势的鱼」（20 分）剩 5 分；再换达那羽毛（10 分）不够
	w.Do(func() { w.setGamblePoints(w.players[id], 25) })
	w.Talk(id, bank.id)
	cl.take()
	w.NpcWindowReply(id, bank.id, seqBankMain, 0, "1")
	sw, ok := find[*proto.ShopWindow](cl.take())
	if !ok || len(sw.Items) != 20 || sw.Items[1].Cur != "积分" || sw.Items[1].Price != 20 || sw.Items[1].Sealed || !sw.Items[2].Sealed {
		t.Fatalf("奖品清单应是 20 档、单位积分、积分不够的灰掉：%+v", sw)
	}
	w.NpcWindowReply(id, bank.id, seqBankPrize, 0, "2|1")
	cl.take()
	has := false
	w.Do(func() {
		for _, it := range w.players[id].inv {
			if it != nil && it.ID == 2435 {
				has = true
			}
		}
	})
	if !has || w.testPoints(id) != 5 {
		t.Fatalf("应换到有气势的鱼、剩 5 分：%v %d", has, w.testPoints(id))
	}
	w.NpcWindowReply(id, bank.id, seqBankPrize, 0, "1|1")
	if !casinoHeard(cl.take(), "积分不足") || w.testPoints(id) != 5 {
		t.Fatal("积分不够不能换")
	}
}

// 彩卷兑换员照原版卖 100 石币一张、不要声望。
func TestLotteryTicketPrice(t *testing.T) {
	w, _, _ := setup(t)
	for _, tc := range []struct {
		floor, x, y int
	}{{gambleBankFloor, 32, 38}, {casinoFloorRace, 7, 26}} {
		var shop *entity
		w.Do(func() {
			for _, e := range w.floors[tc.floor] {
				if e.npc != nil && e.npc.Function == "ItemShop" && e.name == "彩卷兑换员" {
					shop = e
				}
			}
		})
		if shop == nil {
			t.Fatalf("%d 应有彩卷兑换员", tc.floor)
		}
		if shop.x != tc.x || shop.y != tc.y {
			t.Fatalf("%d 彩卷兑换员应在 (%d,%d)，实际在 (%d,%d)", tc.floor, tc.x, tc.y, shop.x, shop.y)
		}
		var goods []shopGood
		w.Do(func() { goods = w.shopGoods(shop.npc.Arg) })
		if len(goods) != 1 || goods[0].def.ID != casinoTicketID || goods[0].price != 100 || goods[0].fame != -1 {
			t.Fatalf("%d 彩卷应 100 石币、不要声望：%+v", tc.floor, goods)
		}
	}
}

// 押注期间可以把自己押的彩卷捡回来，退回扣的积分；停止下注后就捡不回来。
// 登出時未結算的押注作废；積分不退、地上彩卷清除，避免重登領取舊局獎金。
// 競速場結算只支付當下仍在 7005 的玩家；離場者作廢，開獎前返回者仍可領獎。
func TestRaceStakeFloorEligibilityAtSettlement(t *testing.T) {
	for _, tc := range []struct {
		name       string
		returnBeforeSettle bool
		wantPoints int
	}{
		{name: "離場後不領獎", returnBeforeSettle: false, wantPoints: 8},
		{name: "開獎前返回可領獎", returnBeforeSettle: true, wantPoints: 12},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, _, _ := setup(t)
			down := moveDir(0, 1)
			id, cl := casinoPlayer(t, w, "race-floor-"+tc.name, casinoFloorRace, 22, 20, down, 1)
			w.Do(func() {
				w.casino().open[casinoFloorRace] = true
				w.setGamblePoints(w.players[id], 10)
			})
			w.ItemDrop(id, ticketSlot(w, id))
			cl.take()
			if got := w.testPoints(id); got != 8 {
				t.Fatalf("下注後應扣 2 分，實際 %d", got)
			}
			w.Do(func() {
				p := w.players[id]
				w.placeOnFloor(p, gambleBankFloor, 8, 70, down)
				if tc.returnBeforeSettle {
					w.placeOnFloor(p, casinoFloorRace, 22, 20, down)
				}
				masters := w.casinoFindNPC(casinoFloorRace, "PetRaceMaster")
				if len(masters) == 0 {
					t.Fatal("競速場缺少主持人 NPC")
				}
				w.casinoPay(casinoFloorRace, masters[0], petRace1)
			})
			if got := w.testPoints(id); got != tc.wantPoints {
				t.Fatalf("結算後積分應為 %d，實際 %d", tc.wantPoints, got)
			}
			var stakeExists, markerExists bool
			w.Do(func() {
				st := w.casino()
				stakeExists = st.stakes[id] != nil
				markerExists = len(st.markers[casinoFloorRace]) != 0
			})
			if stakeExists || markerExists {
				t.Fatalf("結算後下注與地上標記應清空：stake=%v markers=%v", stakeExists, markerExists)
			}
		})
	}
}

func TestCasinoLogoutForfeitsStake(t *testing.T) {
	w, _, _ := setup(t)
	down := moveDir(0, 1)
	id, cl := casinoPlayer(t, w, "casino-logout", casinoFloorRace, 22, 20, down, 1)
	w.Do(func() {
		w.casino().open[casinoFloorRace] = true
		w.setGamblePoints(w.players[id], 10)
	})
	w.ItemDrop(id, ticketSlot(w, id))
	cl.take()
	if got := w.testPoints(id); got != 8 {
		t.Fatalf("下注後應先扣 2 分，實際 %d", got)
	}
	w.Leave(id, cl)
	var stakeExists, markerExists, markExists bool
	w.Do(func() {
		st := w.casino()
		stakeExists = st.stakes[id] != nil
		markerExists = len(st.markers[casinoFloorRace]) != 0
		for _, info := range st.markOf {
			if info.owner == id {
				markExists = true
			}
		}
	})
	if stakeExists || markerExists || markExists {
		t.Fatalf("登出後舊押注必須清除：stake=%v markers=%v markOf=%v", stakeExists, markerExists, markExists)
	}
	v, err := w.db.GetKV(context.Background(), casinoKVPrefix+strconv.Itoa(id))
	if err != nil {
		t.Fatalf("讀取登出後保存的游樂場積分失敗：%v", err)
	}
	if got, err := strconv.Atoi(v); err != nil || got != 8 {
		t.Fatalf("登出作廢押注不應退回已扣積分，實際 %q（解析錯誤：%v）", v, err)
	}
}

func TestCasinoSwitchFloorDiscardsOldStake(t *testing.T) {
	w, _, _ := setup(t)
	down := moveDir(0, 1)
	id, cl := casinoPlayer(t, w, "casino-switch", casinoFloorRoul, 21, 14, down, 2)
	w.Do(func() {
		st := w.casino()
		st.open[casinoFloorRoul] = true
		st.open[casinoFloorRace] = true
		w.setGamblePoints(w.players[id], 10)
	})
	w.ItemDrop(id, ticketSlot(w, id)) // 轮盘下注：-1
	cl.take()
	w.Do(func() {
		w.placeOnFloor(w.players[id], casinoFloorRace, 22, 20, down)
	})
	w.ItemDrop(id, ticketSlot(w, id)) // 切换到竞速场：旧押注作废，再押 -2
	cl.take()
	if got := w.testPoints(id); got != 7 {
		t.Fatalf("跨赌场下注后应为 10-1-2=7 分，实际 %d", got)
	}
	var oldMarkers, oldStake, oldMarkOf int
	w.Do(func() {
		st := w.casino()
		oldMarkers = len(st.markers[casinoFloorRoul])
		if st.stakes[id] != nil && st.stakes[id].floor == casinoFloorRoul {
			oldStake = len(st.stakes[id].types)
		}
		for _, info := range st.markOf {
			if info.owner == id {
				oldMarkOf++
			}
		}
	})
	if oldMarkers != 0 || oldStake != 0 || oldMarkOf != 1 {
		t.Fatalf("切换赌场后旧轮盘彩卷必须清除，只保留新押注：markers=%d oldStake=%d ownedMarks=%d", oldMarkers, oldStake, oldMarkOf)
	}
	w.Do(func() { w.placeOnFloor(w.players[id], casinoFloorRoul, 21, 14, down) })
	w.PickUp(id, down)
	cl.take()
	if got := w.testPoints(id); got != 7 || ticketCount(w, id) != 0 {
		t.Fatalf("旧房间作废的彩卷不可再拾回套利：积分 %d、彩卷 %d", got, ticketCount(w, id))
	}
}

func TestCasinoPickBack(t *testing.T) {
	w, _, _ := setup(t)
	down := moveDir(0, 1)
	id, cl := casinoPlayer(t, w, "pickback1", casinoFloorRoul, 21, 14, down, 3)
	w.Do(func() { w.casino().open[casinoFloorRoul] = true; w.setGamblePoints(w.players[id], 5) })
	w.ItemDrop(id, ticketSlot(w, id))
	w.ItemDrop(id, ticketSlot(w, id))
	cl.take()
	if w.testPoints(id) != 3 || ticketCount(w, id) != 1 {
		t.Fatalf("押两张后积分应 3、剩 1 张：%d %d", w.testPoints(id), ticketCount(w, id))
	}
	w.PickUp(id, down)
	if !casinoHeard(cl.take(), "取回") || w.testPoints(id) != 4 || ticketCount(w, id) != 2 {
		t.Fatalf("捡回一张应退 1 分：积分 %d 彩卷 %d", w.testPoints(id), ticketCount(w, id))
	}
	var left int
	w.Do(func() { left = len(w.casino().stakes[id].types) })
	if left != 1 {
		t.Fatalf("押注应剩 1 张，实际 %d", left)
	}
	w.Do(func() { w.casino().open[casinoFloorRoul] = false })
	w.PickUp(id, down)
	if !casinoHeard(cl.take(), "无法取回") || w.testPoints(id) != 4 {
		t.Fatal("停止下注后不能捡回")
	}
}
