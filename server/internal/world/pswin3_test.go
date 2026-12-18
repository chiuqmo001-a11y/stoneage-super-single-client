package world

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"sa/server/internal/proto"
)

// pswin3_test.go：第三批（悬赏官、版本纪元导师、家族庄园总管、拍卖行）统一成原版道具店样式（2026-11-28 用户定：窗口要改就全改）。
// 清单每行 名称｜货币单位｜价钱，其余信息收进说明区；会花东西的先确认窗（写清交出、花费、手续费、得到、能否撤回）；锁住的行灰字写原因。
// 价钱、手续费、条件、成交结果都是改之前的函数，这里核对「清单写的 = 实际扣的」。

// w3Seq 角色现在手上窗口的 NPC 编号与窗口编号。
func w3Seq(w *World, id int) (npc, seq int) {
	w.Do(func() {
		if win := w.players[id].window; win != nil {
			npc, seq = win.npc, win.seq
		}
	})
	return
}

// w3Click 点清单的第 idx 行（回传「第几项|1」）；回传随后送出的最后一个窗口。
func w3Click(w *World, id int, cl *fakeClient, idx int) *proto.ShopWindow {
	npc, seq := w3Seq(w, id)
	cl.take()
	w.NpcWindowReply(id, npc, seq, 0, fmt.Sprintf("%d|1", idx))
	return lastShopOf(cl)
}

// w3Raw 回传一段原样的数据（确认窗「1」是 / 「0」否，清单的「0」返回）。
func w3Raw(w *World, id int, cl *fakeClient, raw string) *proto.ShopWindow {
	npc, seq := w3Seq(w, id)
	cl.take()
	w.NpcWindowReply(id, npc, seq, 0, raw)
	return lastShopOf(cl)
}

// w3Fight 角色现在有没有在战斗。
func w3Fight(w *World, id int) (f bool) {
	w.Do(func() { f = w.players[id].fight != nil })
	return
}

// w3Fit 说明区放得下（最多 4 行、每行 52 个半角字）、名称加状态不超过 18 个全角字、不放图。
func w3Fit(t *testing.T, where string, sw *proto.ShopWindow) {
	t.Helper()
	for i, it := range sw.Items {
		if it.Image != 0 {
			t.Errorf("%s 第 %d 行不该放图", where, i+1)
		}
		total := 0
		for _, para := range strings.Split(it.Info, "\n") {
			total += len(psWrapBytes(para, 52))
		}
		if total > 4 {
			t.Errorf("%s 第 %d 行「%s」说明占 %d 行，说明区只放得下 4 行：%q", where, i+1, it.Name, total, it.Info)
		}
		if bad := psInfoLineTooWide(it.Info); bad != "" {
			t.Errorf("%s 第 %d 行「%s」说明有一行写出框了：%q", where, i+1, it.Name, bad)
		}
		label := it.Name
		if it.State != "" {
			label += "（" + it.State + "）"
		}
		if len([]rune(label)) > 18 {
			t.Errorf("%s 第 %d 行名称加状态超过 18 个全角字：%q", where, i+1, label)
		}
		if it.Info == "" {
			t.Errorf("%s 第 %d 行「%s」没有说明", where, i+1, it.Name)
		}
	}
	for i, sec := range sw.Sections {
		if len([]rune(sec.Title)) > 24 || sec.Msg == "" || len(psWrapBytes(sec.Msg, 88)) > 2 {
			t.Errorf("%s 第 %d 节的页头 / 说明行太长或没写：%+v", where, i+1, sec)
		}
	}
	n := 0
	for _, ln := range strings.Split(sw.Main, "\n") {
		n += len(psWrapBytes(ln, 44)) // 客户端 split(main, 44, 2)：每行 44 个半角字，最多 2 行
	}
	if n > 2 {
		t.Errorf("%s 页头说明最多 2 行（每行 44 个半角字）：%q", where, sw.Main)
	}
	if bad := psHeadLine2TooWide(sw.Main, len(sw.Purse)); bad != "" {
		t.Errorf("%s 页头第二行会压到右边的余额：%q", where, bad)
	}
	for i, sec := range sw.Sections {
		if bad := psHeadLine2TooWide(sec.Msg, len(sw.Purse)); bad != "" {
			t.Errorf("%s 第 %d 节页头第二行会压到右边的余额：%q", where, i+1, bad)
		}
	}
}

// 这批窗口都登记成原版道具店样式的清单（init 的顺序对：pswin3_reg.go 在 psshopwin.go 之后）。
func TestWin3WindowsRegistered(t *testing.T) {
	for name, seq := range map[string]int{"悬赏主表": psSeqBountyMain, "今日领奖": psSeqBountyReward, "本周领奖": psSeqBountyRewardW,
		"导师": psSeqEraMain, "融合蛋": psSeqEraFusion2, "职业": psSeqEraJob, "总管": psSeqGuildMain, "庄园总览": psSeqManorList,
		"尼斯四座": psSeqManorNisi, "伊甸五座": psSeqManorEden, "防守战书": psSeqManorDefend, "战前备战": psSeqManorPrep,
		"战队": psSeqClanRoster, "里程碑": psSeqHubMile, "拍卖行": psSeqAuction} {
		tb, ok := psShopTbls[seq]
		if !ok || tb.reopen == nil || (tb.buyN == nil && tb.secs == nil) {
			t.Errorf("%s(%d) 没有登记成道具店样式的清单：%+v", name, seq, tb)
		}
		if _, ok := psPlainShops[seq]; !ok {
			t.Errorf("%s(%d) 没有登记进 psPlainShops", name, seq)
		}
	}
	for _, seq := range []int{psSeqBountyReward, psSeqBountyRewardW, psSeqEraFusion2, psSeqEraJob, psSeqManorList, psSeqManorNisi, psSeqManorEden, psSeqManorDefend, psSeqManorPrep, psSeqClanRoster, psSeqHubMile} {
		if psShopTbls[seq].back == nil {
			t.Errorf("%d 是下一层，要有「返回」", seq)
		}
	}
	for _, seq := range []int{psSeqBountyMain, psSeqEraMain, psSeqGuildMain, psSeqAuction} {
		if psShopTbls[seq].back != nil {
			t.Errorf("%d 是第一层，只有「离开」", seq)
		}
	}
}

// ---------------- 悬赏官 ----------------

func TestWin3BountyPetFlow(t *testing.T) {
	w, id, cl := psHallSetup(t, "w3_bpet")
	officer := btnFindNPC(w, "PSBounty")
	var species int
	var essence0, gold0 int
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		day := bountyFindDay(t, w, Era40, false, bountyKindPet)
		bountyClock(w, day)
		o := w.bountyOrder(p, day, false)
		species = o.Species
		a := bountyTestPet(t, w, p, species, 121, 0, gradeUpper)
		b := bountyTestPet(t, w, p, species, 130, 0, gradeUpper)
		bad := bountyTestPet(t, w, p, species, 100, 0, gradeUpper) // 等级不够
		p.pets.Pets = [PetSlots]*Pet{nil, a, b, bad, nil}
		p.pets.Battle, p.pets.Ride = -1, -1
		w.petsChanged(p)
		w.placeOnFloor(p, 2000, 69, 64, 6)
		essence0, gold0 = w.loadPetEco(p).GeneEssence, p.char.Gold
		cl.take()
		w.psTalk(p, officer)
	})
	main := lastShopOf(cl)
	if main == nil || !main.Plain || !main.SellOnly || len(main.Items) != 2 || main.Title != "悬赏官" {
		t.Fatalf("悬赏官主表应是两行、只有「离开」的道具店样式清单：%+v", main)
	}
	w3Fit(t, "悬赏主表", main)
	it := main.Items[0]
	if it.Sealed || it.Act != psActDeal || it.UnitText != "奖励" || it.PriceText != "500" || !strings.HasPrefix(it.Name, "今日交宠：") {
		t.Fatalf("今日交宠单应可点、单位栏写奖励、价钱栏写 500：%+v", it)
	}
	for _, want := range []string{"目标：", "要求：", "状态：可交（身上有 2 只合格）", "奖励：点券 / 精华 / 声望 三选一，各 500"} {
		if !strings.Contains(it.Info, want) {
			t.Errorf("说明区应写 %q：%q", want, it.Info)
		}
	}
	// 点今日：领奖清单（三选一）；余额列在右上角
	rw := w3Click(w, id, cl, 1)
	if rw == nil || rw.Seq != psSeqBountyReward || len(rw.Items) != 3 || rw.SellOnly {
		t.Fatalf("应进今日领奖清单（三行、有返回）：%+v", rw)
	}
	w3Fit(t, "领奖清单", rw)
	for i, unit := range []string{"点券", "精华", "声望"} {
		if x := rw.Items[i]; x.UnitText != unit || x.PriceText != "500" || x.Act != psActDeal {
			t.Errorf("领奖第 %d 行应是 %s 500：%+v", i+1, unit, x)
		}
	}
	if len(rw.Purse) != 3 {
		t.Errorf("领奖清单右上角列点券、精华、声望余额：%+v", rw.Purse)
	}
	// 选精华：合格的有两只，先出「你的宠物」清单（不合格的灰掉写原因），再确认窗
	pick := w3Click(w, id, cl, 2)
	if pick == nil || pick.Seq != psSeqDealPick || len(pick.Items) != 3 {
		t.Fatalf("应出「你的宠物」清单（3 只都列）：%+v", pick)
	}
	wantState := []string{"", "", "不符合"}
	for i, x := range pick.Items {
		if x.State != wantState[i] || x.Sealed != (wantState[i] != "") {
			t.Errorf("第 %d 只：状态应为「%s」：%+v", i+1, wantState[i], x)
		}
	}
	if !strings.Contains(pick.Items[2].Info, "不符合要求，要 ") || !strings.Contains(pick.Items[2].Info, "Lv120以上 上等以上") {
		t.Errorf("不合格的要写原因：%q", pick.Items[2].Info)
	}
	ask := w3Click(w, id, cl, 2) // 选第二只合格的（#3，Lv130）
	if ask == nil || ask.Mode != "ask" {
		t.Fatalf("应出确认窗：%+v", ask)
	}
	for _, want := range []string{"确定要交宠物、领 500 精华吗？", "交出：#3 ", "得到：精华 500", "此操作无法撤回。"} {
		if !strings.Contains(ask.Main, want) {
			t.Errorf("确认窗应写 %q：%q", want, ask.Main)
		}
	}
	if strings.Contains(ask.Main, "石币") {
		t.Errorf("悬赏不给石币也不收石币：%q", ask.Main)
	}
	// 按「否」：回领奖清单，什么都没动
	back := w3Raw(w, id, cl, "0")
	if back == nil || back.Seq != psSeqBountyReward {
		t.Fatalf("按否应回领奖清单：%+v", back)
	}
	w.Do(func() {
		p := w.players[id]
		if p.pets.Pets[2] == nil || w.loadPetEco(p).GeneEssence != essence0 {
			t.Fatal("按否不该动东西")
		}
	})
	// 再选一次、按「是」：交出 #3、精华 +500、石币不动；回主表，这一行灰掉写已完成
	w3Click(w, id, cl, 2)
	w3Click(w, id, cl, 2)
	done := w3Raw(w, id, cl, "1")
	if done == nil || done.Seq != psSeqBountyMain {
		t.Fatalf("成交后应回悬赏主表：%+v", done)
	}
	w.Do(func() {
		p := w.players[id]
		if p.pets.Pets[2] != nil || p.pets.Pets[1] == nil || p.pets.Pets[3] == nil {
			t.Errorf("只该交出 #3")
		}
		if got := w.loadPetEco(p).GeneEssence; got != essence0+500 || p.char.Gold != gold0 {
			t.Errorf("应只加 500 精华：精华 %d→%d 石币 %d→%d", essence0, got, gold0, p.char.Gold)
		}
	})
	if x := done.Items[0]; !x.Sealed || x.State != "已完成" {
		t.Errorf("领完这一行应灰掉写已完成：%+v", x)
	}
	// 点灰掉的行（绕过窗口回传）：不开任何窗口
	if got := w3Click(w, id, cl, 1); got != nil && got.Seq != psSeqBountyMain {
		t.Errorf("已完成的行点不动：%+v", got)
	}
}

// 交宠单身上没有合格的宠物：灰掉写「条件不足」，说明区写要什么；只有出战 / 骑乘中的合格就写先换下来。
func TestWin3BountyPetLocked(t *testing.T) {
	w, id, cl := psHallSetup(t, "w3_block")
	officer := btnFindNPC(w, "PSBounty")
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		day := bountyFindDay(t, w, Era40, false, bountyKindPet)
		bountyClock(w, day)
		o := w.bountyOrder(p, day, false)
		p.pets.Pets = [PetSlots]*Pet{bountyTestPet(t, w, p, o.Species, 125, 0, gradeUpper), nil, nil, nil, nil}
		p.pets.Battle, p.pets.Ride = 0, -1 // 合格的在出战
		w.petsChanged(p)
		w.placeOnFloor(p, 2000, 69, 64, 6)
		cl.take()
		w.psTalk(p, officer)
	})
	main := lastShopOf(cl)
	it := main.Items[0]
	if !it.Sealed || it.State != psStateCond || !strings.Contains(it.Info, "出战 / 骑乘中，先换下来") {
		t.Fatalf("合格的在出战：灰掉写条件不足，说明区写先换下来：%+v", it)
	}
	if got := w3Click(w, id, cl, 1); got != nil && got.Seq != psSeqBountyMain {
		t.Errorf("灰掉的行点不动：%+v", got)
	}
	w.Do(func() {
		p := w.players[id]
		p.pets.Pets[0] = nil
		p.pets.Battle = -1
		cl.take()
		w.openBountyMain(p, officer)
	})
	if it := lastShopOf(cl).Items[0]; !it.Sealed || !strings.Contains(it.Info, "身上没有合格的宠物") || !strings.Contains(it.Info, "Lv120以上 上等以上") {
		t.Errorf("一只都没有：写身上没有合格的宠物与要求：%+v", it)
	}
	// 绕过窗口直接回传 / 直接选：用说明窗告诉他原因（不是灰掉没反应）
	w.Do(func() { cl.take(); w.openBountyMain(w.players[id], officer) })
	w.Do(func() {
		p := w.players[id]
		lw := *p.window
		p.psLastWin, p.window = &lw, nil
		w.psWindowReply(p, officer, psSeqBountyMain, 0, "1|1")
	})
	if note := lastShopOf(cl); note != nil && note.Mode != "" && note.Mode != "buy" {
		t.Errorf("灰掉的行绕过窗口回传：服务端照样不办（只重开清单）：%+v", note)
	}
}

// 讨伐单点一下直接开战（不花东西、不用确认）；打赢了变成「待领奖」，点一下进领奖清单，选一种领，确认窗只写得到什么。
func TestWin3BountyFight(t *testing.T) {
	w, id, cl := psHallSetup(t, "w3_bfight")
	officer := btnFindNPC(w, "PSBounty")
	var day time.Time
	var v0, g0, f0 int
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		day = bountyFindDay(t, w, Era40, false, bountyKindFight)
		bountyClock(w, day)
		w.placeOnFloor(p, 2000, 69, 64, 6)
		cl.take()
		w.psTalk(p, officer)
		v0, g0, f0 = w.getVouchers(p), p.char.Gold, p.char.Fame/100
	})
	main := lastShopOf(cl)
	it := main.Items[0]
	if it.Sealed || !strings.HasPrefix(it.Name, "今日讨伐：") || it.UnitText != "奖励" || !strings.Contains(it.Info, "状态：可挑战") || !strings.Contains(it.Info, "头目不逃跑") {
		t.Fatalf("今日讨伐：可点、名称写讨伐什么、说明区写目标要求状态奖励：%+v", it)
	}
	// 点一下：直接开战，不出任何窗口，不扣东西
	if got := w3Click(w, id, cl, 1); got != nil {
		t.Errorf("讨伐开战不该再出清单窗口：%+v", got)
	}
	if !w3Fight(w, id) {
		t.Fatal("点讨伐单应直接开战")
	}
	// 打赢（用战斗结束的回调）：变成待领奖，不弹窗；再找悬赏官对话、点那一行才进领奖清单
	w.Do(func() {
		p := w.players[id]
		onEnd := p.fight.room.onEnd
		p.fight = nil
		onEnd("win", []*entity{p})
		if p.window != nil {
			t.Error("打赢后不该直接开领奖清单（2026-11-30：要再找悬赏官对话才选奖励）")
		}
		cl.take()
		w.openBountyMain(p, officer)
	})
	main = lastShopOf(cl)
	if it := main.Items[0]; it.Sealed || it.UnitText != "待领奖" || !strings.Contains(it.Info, "已击败，待领奖") {
		t.Fatalf("打赢后这一行写待领奖：%+v", it)
	}
	rw := w3Click(w, id, cl, 1)
	if rw == nil || rw.Seq != psSeqBountyReward {
		t.Fatalf("待领奖点一下进领奖清单：%+v", rw)
	}
	ask := w3Click(w, id, cl, 3) // 声望
	if ask == nil || ask.Mode != "ask" || !strings.Contains(ask.Main, "确定要领取 500 声望吗？") || !strings.Contains(ask.Main, "得到：声望 500") || strings.Contains(ask.Main, "交出") {
		t.Fatalf("讨伐领奖的确认窗只写得到什么：%+v", ask)
	}
	w3Raw(w, id, cl, "1")
	w.Do(func() {
		p := w.players[id]
		if p.char.Fame/100 != f0+500 || p.char.Gold != g0 || w.getVouchers(p) != v0 {
			t.Errorf("应只加声望 500：声望 %d→%d 石币 %d→%d 点券 %d→%d", f0, p.char.Fame/100, g0, p.char.Gold, v0, w.getVouchers(p))
		}
	})
}

// 每周单：奖励 1500，要极品；其余同每日。
func TestWin3BountyWeekly(t *testing.T) {
	w, id, cl := psHallSetup(t, "w3_bweek")
	officer := btnFindNPC(w, "PSBounty")
	var v0 int
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		day := bountyFindDay(t, w, Era40, true, bountyKindPet)
		bountyClock(w, day)
		o := w.bountyOrder(p, day, true)
		pt := bountyTestPet(t, w, p, o.Species, 140, 1, gradeTop) // 一转 Lv140 极品
		p.pets.Pets = [PetSlots]*Pet{nil, pt, nil, nil, nil}
		p.pets.Battle, p.pets.Ride = -1, -1
		w.petsChanged(p)
		w.placeOnFloor(p, 2000, 69, 64, 6)
		cl.take()
		w.psTalk(p, officer)
		v0 = w.getVouchers(p)
	})
	main := lastShopOf(cl)
	it := main.Items[1]
	if it.Sealed || !strings.HasPrefix(it.Name, "本周交宠：") || it.PriceText != "3,000" || !strings.Contains(it.Info, "1转Lv140 极品") {
		t.Fatalf("每周交宠：3,000、1 转 Lv140 极品：%+v", it)
	}
	rw := w3Click(w, id, cl, 2)
	if rw == nil || rw.Seq != psSeqBountyRewardW || rw.Title != "本周悬赏奖励" || rw.Items[0].PriceText != "3,000" {
		t.Fatalf("本周领奖清单：%+v", rw)
	}
	ask := w3Click(w, id, cl, 1) // 点券；只有一只合格，直接确认
	if ask == nil || ask.Mode != "ask" || !strings.Contains(ask.Main, "得到：点券 3,000") || !strings.Contains(ask.Main, "交出：#2 ") {
		t.Fatalf("本周领奖的确认窗：%+v", ask)
	}
	w3Raw(w, id, cl, "1")
	w.Do(func() {
		p := w.players[id]
		if p.pets.Pets[1] != nil || w.getVouchers(p) != v0+3000 {
			t.Errorf("应交出宠物、点券 +3000：%d→%d", v0, w.getVouchers(p))
		}
	})
}

// ---------------- 版本纪元导师 ----------------

func w3Egg(w *World, p *entity, f func(e *fusionEggState)) {
	e := w.loadFusionEgg(p)
	f(&e)
	b, _ := json.Marshal(e)
	_ = w.db.PutKV(context.Background(), fmt.Sprintf("ps_fegg:%d", p.char.ID), string(b))
}

func TestWin3EraHub(t *testing.T) {
	w, id, cl := psHallSetup(t, "w3_era")
	hub := psFindNPC(w, "PSHub")
	open := func(era int, setup func(p *entity)) *proto.ShopWindow {
		w.Do(func() {
			p := w.players[id]
			psRichSetup(t, w, p)
			w.setEra(p, era)
			if setup != nil {
				setup(p)
			}
			w.placeOnFloor(p, psHallFloor, hub.x, hub.y-1, 4)
			p.window, p.psLastWin = nil, nil
			cl.take()
			w.psTalk(p, hub)
		})
		return lastShopOf(cl)
	}
	// 2.5：晋级条件没达到灰掉；融合、职业版本未到
	sw := open(Era25, func(p *entity) { p.char.Trans, p.char.Level = 0, 50 })
	if sw == nil || len(sw.Items) != 3 || !sw.Plain || !sw.SellOnly {
		t.Fatalf("导师主表三行、只有「离开」：%+v", sw)
	}
	w3Fit(t, "导师主表@2.5", sw)
	if x := sw.Items[0]; !x.Sealed || x.State != psStateCond || x.UnitText != "点券" || !strings.HasPrefix(x.PriceText, "+") || !strings.Contains(x.Info, "现在：还没完成") {
		t.Errorf("2.5 晋级条件没达到：灰掉写条件不足、单位栏点券、价钱栏写奖励：%+v", x)
	}
	if !sw.Items[1].Sealed || sw.Items[1].State != psStateVer || !sw.Items[2].Sealed || sw.Items[2].State != psStateVer {
		t.Errorf("融合、职业应写版本未到：%+v", sw.Items)
	}
	// 融合的价钱栏 = 实际要付的（精华 160 加石币手续费 80,000）
	if c := sw.Items[1].Costs; len(c) != 2 || c[0] != (proto.ShopCost{Unit: "精华", Amount: psFusionEssence}) || c[1] != (proto.ShopCost{Unit: "石币", Amount: psFeeGold(0, psFusionEssence)}) {
		t.Errorf("融合的价钱栏应是 精华 160 + 石币 80,000：%+v", c)
	}
	// 3.0-4.0：晋级战（够格）可点，点了开战
	sw = open(Era40, func(p *entity) { p.char.Trans, p.char.Level = 1, 95 })
	if x := sw.Items[0]; x.Sealed || !strings.HasPrefix(x.Name, "晋级战：") || x.UnitText != "点券" || x.PriceText != "+"+psComma(getEraDef(Era40).RewardV) {
		t.Fatalf("3.0-4.0 够格：晋级战可点：%+v", x)
	}
	w3Fit(t, "导师主表@4.0", sw)
	w3Click(w, id, cl, 1)
	if !w3Fight(w, id) {
		t.Error("点晋级战应直接开战")
	}
	w.Do(func() { w.players[id].fight = nil })
	// 不够格：灰掉写条件不足、点不动
	sw = open(Era40, func(p *entity) { p.char.Trans, p.char.Level = 0, 50 })
	if x := sw.Items[0]; !x.Sealed || x.State != psStateCond || !strings.Contains(x.Info, "条件：人物 1 转 90 级以上") {
		t.Errorf("不够格：灰掉写条件不足，说明区写条件：%+v", x)
	}
	w3Click(w, id, cl, 1)
	if w3Fight(w, id) {
		t.Error("不够格点不开战")
	}
	// 8.0 通关：第 1 行是四圣兽专属骑乘，点进骑乘资格清单，「返回」回导师
	sw = open(EraCleared, nil)
	if x := sw.Items[0]; x.Name != "四圣兽专属骑乘" || x.Act != psActEnter || x.Sealed || x.UnitText != "宠物" {
		t.Fatalf("通关后第 1 行是四圣兽专属骑乘：%+v", x)
	}
	if sw.Items[1].Sealed || sw.Items[2].Sealed {
		t.Errorf("8.0 融合、职业都开放：%+v", sw.Items)
	}
	ride := w3Click(w, id, cl, 1)
	if ride == nil || ride.Seq != psSeqRideCertV2 || ride.SellOnly {
		t.Fatalf("应进骑乘资格清单（有返回）：%+v", ride)
	}
	if back := w3Raw(w, id, cl, "0"); back == nil || back.Seq != psSeqEraMain {
		t.Errorf("骑乘资格「返回」应回导师：%+v", back)
	}
}

// 融合：点宠物融合 → 「你的宠物」清单挑客宠 → 确认窗（交出两只、花费精华加手续费、得到融合蛋、无法撤回）→ 成交；喂营养剂点一下直接成交，孵化先确认。
func TestWin3EraFusionFlow(t *testing.T) {
	w, id, cl := psHallSetup(t, "w3_fusion")
	hub := psFindNPC(w, "PSHub")
	var e0, g0 int
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p) // 8.0 通关；#1 出战宠、#2 #3 #4 各一只、#5 空
		w.placeOnFloor(p, psHallFloor, hub.x, hub.y-1, 4)
		p.window, p.psLastWin = nil, nil
		e0, g0 = w.loadPetEco(p).GeneEssence, p.char.Gold
		cl.take()
		w.psTalk(p, hub)
	})
	main := lastShopOf(cl)
	pick := w3Click(w, id, cl, 2)
	if pick == nil || pick.Seq != psSeqDealPick || len(pick.Items) != 4 {
		t.Fatalf("应出「你的宠物」清单（宠物栏 4 只都列）：%+v", pick)
	}
	if !pick.Items[0].Sealed || pick.Items[0].State != "出战中" || pick.Items[1].Sealed {
		t.Errorf("出战的主宠灰掉写出战中、其余能选：%+v", pick.Items)
	}
	if !strings.Contains(pick.Main, "选要融合的客宠") {
		t.Errorf("顶上说明行写这一步选什么：%q", pick.Main)
	}
	// 「返回」回导师
	if back := w3Raw(w, id, cl, "0"); back == nil || back.Seq != psSeqEraMain {
		t.Fatalf("「返回」应回导师主表：%+v", back)
	}
	w3Click(w, id, cl, 2)
	ask := w3Click(w, id, cl, 2) // 客宠：第二只（#2）
	if ask == nil || ask.Mode != "ask" {
		t.Fatalf("应出确认窗：%+v", ask)
	}
	for _, want := range []string{"确定要融合这两只宠物吗？", "融合：#1 ", "融合：#2 ", "花费：精华 160", "另收手续费：石币 80,000", "合计：精华 160 ＋ 石币 80,000", "得到：融合蛋×1", "此操作无法撤回。"} {
		if !strings.Contains(ask.Main, want) {
			t.Errorf("确认窗应写 %q：%q", want, ask.Main)
		}
	}
	// 按否：回导师，什么都没动
	w3Raw(w, id, cl, "0")
	w.Do(func() {
		p := w.players[id]
		if p.pets.Pets[0] == nil || p.pets.Pets[1] == nil || w.loadPetEco(p).GeneEssence != e0 || p.char.Gold != g0 {
			t.Fatal("按否不该动东西")
		}
	})
	w3Click(w, id, cl, 2)
	w3Click(w, id, cl, 2)
	eggWin := w3Raw(w, id, cl, "1")
	w.Do(func() {
		p := w.players[id]
		if p.pets.Pets[0] != nil || p.pets.Pets[1] != nil {
			t.Error("主宠与客宠都应消失")
		}
		if got := w.loadPetEco(p).GeneEssence; got != e0-160 || p.char.Gold != g0-80000 {
			t.Errorf("应扣精华 160、石币 80,000：精华 %d→%d 石币 %d→%d", e0, got, g0, p.char.Gold)
		}
		if egg := w.loadFusionEgg(p); !egg.Active || egg.FeedMax != 10 {
			t.Errorf("应得到一颗融合蛋：%+v", egg)
		}
	})
	if eggWin == nil || eggWin.Seq != psSeqEraFusion2 || len(eggWin.Items) != 5 || eggWin.SellOnly {
		t.Fatalf("成交后应开融合蛋清单（四种营养剂加孵化）：%+v", eggWin)
	}
	w3Fit(t, "融合蛋清单", eggWin)
	for i := 0; i < 4; i++ {
		if x := eggWin.Items[i]; x.Sealed || len(x.Costs) != 1 || x.Costs[0] != (proto.ShopCost{Unit: "石币", Amount: 5000}) || x.Act != psActDeal {
			t.Errorf("第 %d 种营养剂应是 石币 5,000、点一下先确认：%+v", i+1, x)
		}
	}
	if x := eggWin.Items[4]; !x.Sealed || x.State != "未成熟" {
		t.Errorf("还没喂满：孵化灰掉写未成熟：%+v", x)
	}
	// 主表上这一行改成「融合蛋培育中」
	w.Do(func() { cl.take(); w.openEraHub(w.players[id], hub) })
	if x := lastShopOf(cl).Items[1]; x.Name != "融合蛋培育中" || x.Act != psActEnter || x.Sealed {
		t.Errorf("有蛋在培育：这一行写融合蛋培育中、点进融合蛋清单：%+v", x)
	}
	w.Do(func() { cl.take(); w.openFusionEggMenu(w.players[id], hub, w.loadFusionEgg(w.players[id])) })
	// 喂一次：点一下直接成交，不出确认窗（2026-11-28 用户定；花费与效果写在清单的说明里）
	g1 := g0 - 80000
	after := w3Click(w, id, cl, 1)
	w.Do(func() {
		p := w.players[id]
		egg := w.loadFusionEgg(p)
		if egg.FeedCount != 1 || egg.FeedBonus[0] != 1 || p.char.Gold != g1-5000 {
			t.Errorf("喂一次：石币 -5,000、体倾向 +1：%+v 石币 %d→%d", egg, g1, p.char.Gold)
		}
	})
	if after == nil || after.Seq != psSeqEraFusion2 {
		t.Fatalf("喂完回融合蛋清单：%+v", after)
	}
	// 冷却中再喂：说明窗，不扣
	note := w3Click(w, id, cl, 2)
	if note == nil || note.Mode != "note" || !strings.Contains(note.Main, "吸收营养") {
		t.Fatalf("冷却中应出说明窗：%+v", note)
	}
	if back := w3Raw(w, id, cl, "0"); back == nil || back.Seq != psSeqEraFusion2 {
		t.Fatalf("说明窗按是回融合蛋清单：%+v", back)
	}
	// 喂满：孵化先确认，要空 1 格宠物栏
	w.Do(func() {
		p := w.players[id]
		w3Egg(w, p, func(e *fusionEggState) { e.FeedCount, e.LastFeedUnix = e.FeedMax, 0 })
		cl.take()
		w.openFusionEggMenu(p, hub, w.loadFusionEgg(p))
	})
	for i := 0; i < 4; i++ { // 喂满后四种营养剂都灰掉点不动（绕过窗口回传：只重开清单）；计算那一层仍拒绝并说原因
		if x := w3Click(w, id, cl, i+1); x == nil || x.Mode != "buy" || x.Seq != psSeqEraFusion2 || !x.Items[i].Sealed || x.Items[i].State != "已喂满" {
			t.Fatalf("喂满后再喂：这一行灰掉写已喂满、点不动：%+v", x)
		}
		w.Do(func() {
			if plan := w.planFusionFeed(w.players[id], hub, i); plan.Deal != nil || !strings.Contains(plan.Msg, "已喂满") {
				t.Errorf("喂满后再喂：计算那一层应拒绝并写已喂满：%+v", plan)
			}
		})
	}
	ask = w3Click(w, id, cl, 5)
	if ask == nil || ask.Mode != "ask" || !strings.Contains(ask.Main, "确定要孵化融合蛋吗？") || !strings.Contains(ask.Main, "得到：5.0 融合专属形态的宠物 ×1") || !strings.Contains(ask.Main, "此操作无法撤回。") {
		t.Fatalf("孵化确认窗：%+v", ask)
	}
	free0 := 0
	w.Do(func() { free0 = w.players[id].pets.freeCount() })
	hatched := w3Raw(w, id, cl, "1")
	w.Do(func() {
		p := w.players[id]
		if p.pets.freeCount() != free0-1 || w.loadFusionEgg(p).Active {
			t.Errorf("孵出一只融合宠、蛋清空：空位 %d→%d", free0, p.pets.freeCount())
		}
	})
	if hatched == nil || hatched.Seq != psSeqEraMain {
		t.Fatalf("孵化后回导师主表：%+v", hatched)
	}
	_ = main
}

// 职业专精：七点零开放；三行，点一行直接换，使用中的灰掉写使用中。
func TestWin3EraJob(t *testing.T) {
	w, id, cl := psHallSetup(t, "w3_job")
	hub := psFindNPC(w, "PSHub")
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p)
		w.placeOnFloor(p, psHallFloor, hub.x, hub.y-1, 4)
		cl.take()
		w.psTalk(p, hub)
	})
	jobs := w3Click(w, id, cl, 3)
	if jobs == nil || jobs.Seq != psSeqEraJob || len(jobs.Items) != 3 || jobs.SellOnly {
		t.Fatalf("职业清单三行、有返回：%+v", jobs)
	}
	w3Fit(t, "职业清单", jobs)
	for _, it := range jobs.Items {
		if it.Sealed || it.Act != psActDeal || len(it.Costs) != 0 {
			t.Errorf("没选职业时三行都能点、免费：%+v", it)
		}
	}
	after := w3Click(w, id, cl, 2)
	w.Do(func() {
		if got := w.getJobSpec(w.players[id]); got != "hunter" {
			t.Errorf("应换成追猎者，实际 %q", got)
		}
	})
	if after == nil || after.Seq != psSeqEraJob || !after.Items[1].Sealed || after.Items[1].State != "使用中" || after.Items[0].Sealed {
		t.Fatalf("换完重开：第 2 行灰掉写使用中：%+v", after)
	}
	if got := w3Click(w, id, cl, 2); got != nil && got.Seq != psSeqEraJob {
		t.Errorf("使用中的行点不动：%+v", got)
	}
	if back := w3Raw(w, id, cl, "0"); back == nil || back.Seq != psSeqEraMain {
		t.Errorf("职业「返回」应回导师：%+v", back)
	}
}

// ---------------- 家族庄园总管 ----------------

func TestWin3GuildFlow(t *testing.T) {
	w, id, cl := psHallSetup(t, "w3_guild")
	guild := psFindNPC(w, "PSGuild")
	var g0, v0, e0 int
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p)
		*p.inv = inventory{}
		w.placeOnFloor(p, psHallFloor, guild.x, guild.y+1, 0)
		p.window, p.psLastWin = nil, nil
		cl.take()
		w.psTalk(p, guild)
	})
	hub := lastShopOf(cl)
	if hub == nil || len(hub.Items) != 3 || !hub.SellOnly || hub.Title != "家族庄园总管" {
		t.Fatalf("总管主表三行、只有「离开」：%+v", hub)
	}
	w3Fit(t, "总管主表", hub)
	for i, it := range hub.Items {
		if it.Act != psActEnter || it.Sealed {
			t.Errorf("总管第 %d 行点一下进下一层：%+v", i+1, it)
		}
	}
	// 九大庄园总览：尼斯四大、伊甸五大、本周防守战书、领取周一税收、庄园光环总览
	list := w3Click(w, id, cl, 1)
	if list == nil || list.Seq != psSeqManorList || len(list.Items) != 5 || list.SellOnly {
		t.Fatalf("九大庄园总览五行、有返回：%+v", list)
	}
	w3Fit(t, "九大庄园总览", list)
	if x := list.Items[3]; x.Sealed || x.UnitText != "待领" || !strings.HasPrefix(x.PriceText, "+") {
		t.Errorf("周一税收应显示待领：%+v", x)
	}
	// 领取周一税收：不加石币，准确加待领点券 + 宠物精华，之后灰掉
	w.Do(func() {
		p := w.players[id]
		g0, v0, e0 = p.char.Gold, w.getVouchers(p), w.loadPetEco(p).GeneEssence
	})
	list = w3Click(w, id, cl, 4)
	w.Do(func() {
		p := w.players[id]
		if p.char.Gold != g0 || w.getVouchers(p)-v0 != 800 || w.loadPetEco(p).GeneEssence-e0 != 800 {
			t.Errorf("领税应不发石币且加 800 券 + 800 精华：gold=%d->%d v=%d e=%d", g0, p.char.Gold, w.getVouchers(p)-v0, w.loadPetEco(p).GeneEssence-e0)
		}
	})
	if list == nil || list.Seq != psSeqManorList || !list.Items[3].Sealed || list.Items[3].State != "暂无" {
		t.Fatalf("领完重开：周一税收灰掉写暂无：%+v", list)
	}
	// 光环总览：点击后留在总览
	list = w3Click(w, id, cl, 5)
	if list == nil || list.Seq != psSeqManorList {
		t.Fatalf("光环总览后应重开九大庄园总览：%+v", list)
	}
	// 尼斯四大庄园（4 行）
	nisi := w3Click(w, id, cl, 1)
	if nisi == nil || nisi.Seq != psSeqManorNisi || len(nisi.Items) != 4 || nisi.SellOnly {
		t.Fatalf("尼斯四大庄园应有 4 行且有返回：%+v", nisi)
	}
	w3Fit(t, "尼斯四大庄园", nisi)
	// 返回总览 → 进伊甸五大庄园（5 行）
	w3Raw(w, id, cl, "0")
	eden := w3Click(w, id, cl, 2)
	if eden == nil || eden.Seq != psSeqManorEden || len(eden.Items) != 5 || eden.SellOnly {
		t.Fatalf("伊甸五大庄园应有 5 行且有返回：%+v", eden)
	}
	w3Fit(t, "伊甸五大庄园", eden)
	// 点第 1 座未占的伊甸庄园（塔耳塔）→ 战前备战页（3 行：亲自出战、派族人代打观战、查看情报）
	prep := w3Click(w, id, cl, 1)
	if prep == nil || prep.Seq != psSeqManorPrep || len(prep.Items) != 3 || prep.SellOnly {
		t.Fatalf("战前备战页应有 3 行且有返回：%+v", prep)
	}
	w3Fit(t, "战前备战页", prep)
	if prep.Items[0].Sealed || prep.Items[1].Sealed {
		t.Errorf("未占庄园第 1 场应允许亲自出战与派族人代打观战：%+v", prep.Items)
	}
	// 点第 1 行亲自出战：进入 5v5 战斗
	w3Click(w, id, cl, 1)
	if !w3Fight(w, id) {
		t.Fatal("战前备战点亲自出战应直接开战")
	}
	w.Do(func() { w.abandonBattle(w.players[id]) })
	// 重开备战页 → 返回伊甸 → 返回总览 → 本周防守战书 → 返回总览 → 返回总管
	w.Do(func() { cl.take(); w.openManorPrep(w.players[id], guild, 4, psSeqManorEden) })
	if back := w3Raw(w, id, cl, "0"); back == nil || back.Seq != psSeqManorEden {
		t.Errorf("备战页「返回」应回伊甸五大庄园：%+v", back)
	}
	if back := w3Raw(w, id, cl, "0"); back == nil || back.Seq != psSeqManorList {
		t.Errorf("伊甸五大庄园「返回」应回九大庄园总览：%+v", back)
	}
	def := w3Click(w, id, cl, 3)
	if def == nil || def.Seq != psSeqManorDefend || len(def.Items) < 1 {
		t.Fatalf("本周防守战书清单异常：%+v", def)
	}
	w3Fit(t, "本周防守战书", def)
	w3Raw(w, id, cl, "0")
	if back := w3Raw(w, id, cl, "0"); back == nil || back.Seq != psSeqGuildMain {
		t.Errorf("九大庄园总览「返回」应回总管主表：%+v", back)
	}
}

func TestWin3GuildClanAndMilestones(t *testing.T) {
	w, id, cl := psHallSetup(t, "w3_clan")
	guild := psFindNPC(w, "PSGuild")
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p)
		w.placeOnFloor(p, psHallFloor, guild.x, guild.y+1, 0)
		cl.take()
		w.psTalk(p, guild)
	})
	roster := w3Click(w, id, cl, 2)
	if roster == nil || roster.Seq != psSeqClanRoster || len(roster.Items) < 3 || roster.SellOnly {
		t.Fatalf("战队清单：%+v", roster)
	}
	w3Fit(t, "战队", roster)
	// 招新、打印名单都是直接办（聊天栏回话），清单重开
	cl.take()
	last := len(roster.Items)
	if got := w3Click(w, id, cl, last-1); got == nil || got.Seq != psSeqClanRoster {
		t.Errorf("招新后清单重开：%+v", got)
	}
	w3Raw(w, id, cl, "0") // 返回总管
	ms := w3Click(w, id, cl, 3)
	if ms == nil || ms.Seq != psSeqHubMile || len(ms.Items) != len(psMilestones) {
		t.Fatalf("里程碑清单：%+v", ms)
	}
	w3Fit(t, "里程碑", ms)
	if x := ms.Items[0]; x.Sealed || x.UnitText != "点券" || x.PriceText != "+30" || !strings.Contains(x.Info, "条件：") || !strings.Contains(x.Info, "奖励：30 点券") {
		t.Fatalf("初出茅庐 Lv30（人物 140 级）：可领 +30 点券：%+v", x)
	}
	var v0 int
	w.Do(func() { v0 = w.getVouchers(w.players[id]) })
	ms = w3Click(w, id, cl, 1)
	w.Do(func() {
		if got := w.getVouchers(w.players[id]); got != v0+30 {
			t.Errorf("领 30 点券：%d→%d", v0, got)
		}
	})
	if ms == nil || !ms.Items[0].Sealed || ms.Items[0].State != "已领取" {
		t.Fatalf("领完灰掉写已领取：%+v", ms)
	}
	// 没达到条件的灰掉写条件不足、点不动
	var unmet int
	for i, x := range ms.Items {
		if x.State == psStateCond {
			unmet = i + 1
		}
	}
	if unmet == 0 {
		t.Log("所有里程碑都已达成（测试角色很强）")
		return
	}
	w.Do(func() { v0 = w.getVouchers(w.players[id]) })
	w3Click(w, id, cl, unmet)
	w.Do(func() {
		if w.getVouchers(w.players[id]) != v0 {
			t.Error("没达到条件的里程碑点了不该发奖")
		}
	})
}

// ---------------- 拍卖行 ----------------

// 拍卖行每一件货：清单写的价钱（点券 / 精华 / 声望之一）与说明区写的石币手续费 = 实际扣的；宠物 +1 或道具 +1；那件从清单消失、库存减一。
func TestWin3AuctionChargesWhatTheyShow(t *testing.T) {
	w, id, cl := psHallSetup(t, "w3_auc")
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p)
		w.setEra(p, Era50)
		w.refreshAuction(len(auctionPersonas))
		cl.take()
		w.openAuction(p)
	})
	sw := lastShopOf(cl)
	if sw == nil || len(sw.Sections) != 3 || len(sw.Items) < 10 {
		t.Fatalf("拍卖行应是三节、货不少：%+v", sw)
	}
	w3Fit(t, "拍卖行", sw)
	bought := map[int]int{}
	for tab := range auctionTabs {
		// 每一类各买 3 件（从这一节的第 1 项买起：买掉了那件消失，下一件顶上来）
		for k := 0; k < 3; k++ {
			sw = nil
			w.Do(func() {
				p := w.players[id]
				psRichSetup(t, w, p)
				w.setEra(p, Era50)
				*p.inv = inventory{}
				cl.take()
				w.sendAuction(p)
			})
			sw = lastShopOf(cl)
			start := 1
			for i := 0; i < tab; i++ {
				start += sw.Sections[i].Count
			}
			if sw.Sections[tab].Count == 0 {
				break
			}
			it := sw.Items[start-1]
			if len(it.Costs) != 1 || it.Act != psActDeal {
				t.Fatalf("%s 第 1 项：价钱栏只写货品的价、点一下先确认：%+v", auctionTabs[tab], it)
			}
			var before psSnap
			var stock, lots int
			var g *auctionGoods
			w.Do(func() {
				p := w.players[id]
				before = psTakeSnap(w, p)
				g = p.aucSnap[tab][0]
				stock, lots = g.Stock, len(p.aucSnap[tab])
			})
			ask := w3Click(w, id, cl, start)
			if ask == nil || ask.Mode != "ask" || !strings.HasPrefix(ask.Main, "确定要买「") {
				t.Fatalf("%s：应出确认窗：%+v", auctionTabs[tab], ask)
			}
			c := it.Costs[0]
			var fee int
			w.Do(func() {
				p := w.players[id]
				fee = auctionFee(w.auctionCost(p, g).Voucher, w.auctionCost(p, g).Essence, w.auctionCost(p, g).Fame)
			})
			for _, want := range []string{"花费：" + c.Unit + " " + psComma(c.Amount), "另收手续费：石币 " + psComma(fee), "合计：", "得到：", "此操作无法撤回。"} {
				if !strings.Contains(ask.Main, want) {
					t.Errorf("%s「%s」确认窗应写 %q：%q", auctionTabs[tab], it.Name, want, ask.Main)
				}
			}
			if !strings.Contains(it.Info, psComma(fee)) {
				t.Errorf("%s「%s」说明区应写手续费 %s：%q", auctionTabs[tab], it.Name, psComma(fee), it.Info)
			}
			after := w3Raw(w, id, cl, "1")
			w.Do(func() {
				p := w.players[id]
				a := psTakeSnap(w, p)
				spent := map[string]int{"点券": before.v - a.v, "精华": before.e - a.e, "声望": before.fame - a.fame}
				for unit, got := range spent {
					want := 0
					if unit == c.Unit {
						want = c.Amount
					}
					if got != want {
						t.Errorf("%s「%s」清单写 %s %d，实际扣 %s %d", auctionTabs[tab], it.Name, c.Unit, c.Amount, unit, got)
					}
				}
				if before.gold-a.gold != fee {
					t.Errorf("%s「%s」应只扣手续费 %d 石币，实际 %d", auctionTabs[tab], it.Name, fee, before.gold-a.gold)
				}
				if g.Stock != stock-1 {
					t.Errorf("库存应减一：%d→%d", stock, g.Stock)
				}
				if tab == 0 {
					n0, n1 := 0, 0
					for _, pt := range before.pets {
						if pt != nil {
							n0++
						}
					}
					for _, pt := range p.pets.Pets {
						if pt != nil {
							n1++
						}
					}
					if n1 != n0+1 {
						t.Errorf("宠物应 +1：%d→%d", n0, n1)
					}
				} else {
					got := 0
					for _, x := range p.inv {
						if x != nil {
							got++
						}
					}
					if got != 1 {
						t.Errorf("%s「%s」应拿到 1 件，实际 %d", auctionTabs[tab], it.Name, got)
					}
				}
				if g.Stock == 0 && len(p.aucSnap[tab]) != lots-1 {
					t.Errorf("卖完的那件应从清单消失：%d→%d", lots, len(p.aucSnap[tab]))
				}
			})
			if after == nil || after.Seq != psSeqAuction {
				t.Fatalf("成交后应回拍卖行清单：%+v", after)
			}
			bought[tab]++
		}
	}
	for tab, n := range bought {
		if n == 0 {
			t.Errorf("%s 没买到东西", auctionTabs[tab])
		}
	}
	if len(bought) != 3 {
		t.Errorf("三类都要买到：%v", bought)
	}
}

// 拍卖行刷新后手上旧清单点的行：照发出去的快照找货，旧货已经不在就说「已经卖掉了」，不会买到别的。
func TestWin3AuctionStaleList(t *testing.T) {
	w, id, cl := psHallSetup(t, "w3_stale")
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p)
		w.setEra(p, Era50)
		w.refreshAuction(len(auctionPersonas))
		cl.take()
		w.openAuction(p)
	})
	sw := lastShopOf(cl)
	w.Do(func() { w.refreshAuction(len(auctionPersonas)) }) // 整张清单换掉
	var before psSnap
	w.Do(func() { before = psTakeSnap(w, w.players[id]) })
	ask := w3Click(w, id, cl, 1)
	if ask == nil || ask.Mode != "note" || !strings.Contains(ask.Main, "已经卖掉了") {
		t.Fatalf("刷新后点旧清单的货：应出说明窗说已经卖掉了：%+v", ask)
	}
	w.Do(func() {
		if lost := psLost(before, psTakeSnap(w, w.players[id])); len(lost) > 0 {
			t.Errorf("什么都不该扣：%v", lost)
		}
	})
	if back := w3Raw(w, id, cl, "0"); back == nil || back.Seq != psSeqAuction || len(back.Items) == 0 {
		t.Errorf("说明窗按是回拍卖行（新清单）：%+v", back)
	}
	_ = sw
}

// 钱不够：确认窗之前的说明窗写清差多少（石币手续费不足也一样），不扣。
func TestWin3AuctionCannotAfford(t *testing.T) {
	w, id, cl := psHallSetup(t, "w3_poor")
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p)
		w.setEra(p, Era50)
		w.refreshAuction(len(auctionPersonas))
		p.char.Gold = 100 // 连手续费都付不起
		cl.take()
		w.openAuction(p)
	})
	var before psSnap
	w.Do(func() { before = psTakeSnap(w, w.players[id]) })
	note := w3Click(w, id, cl, 1)
	if note == nil || note.Mode != "note" || !strings.Contains(note.Main, "石币手续费不足") {
		t.Fatalf("石币不够：应出说明窗写手续费不足：%+v", note)
	}
	w.Do(func() {
		if lost := psLost(before, psTakeSnap(w, w.players[id])); len(lost) > 0 {
			t.Errorf("什么都不该扣：%v", lost)
		}
	})
}
