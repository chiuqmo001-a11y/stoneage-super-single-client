package world

import (
	"fmt"
	"strings"
	"testing"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// pswin2_test.go：2026-11-28 第二批——宠物培育大师、精华回收所、玛蕾菲雅精华专柜、PK 场（裁判、荣誉店、榜、模拟玩家）、试炼之塔守卫、精炼装备铁匠
// 统一成原版道具店样式（做法见 psshopwin.go / psplainask.go 开头）。每一项都核对：清单写的价钱 = 实际扣的、确认窗写清楚交出 / 得到、否 = 不扣、锁住的行不办。

// pswin2Seqs 第二批的窗口编号 → 只准哪位 NPC 开（精华回收所也是随身窗口，写 PSPetEco）。
var pswin2Seqs = map[int]string{
	psSeqTrainMain: "PSPetTrain", psSeqEssenceSkill: "PSPetTrain", psSeqSkillSlot: "PSPetTrain",
	psSeqEssenceMM: "PSMMShop", psSeqGeneExtract: "PSPetEco",
	psSeqPKRef: "PSPKRef", psSeqPKHonor: "PSPKRef", psSeqPKRank: "PSPKRef", psSeqPKChallenge: "PSPKDuelist",
	psSeqWildTalk: "PSWildPlayer", psSeqHubTower: "PSTower", psSeqBlacksmith: "PSBlacksmith", psSeqRefinePick: "PSBlacksmith", psSeqHubPetEq: "PSBlacksmith",
}

func w2Click(w *World, id int, sw *proto.ShopWindow, k int) {
	w.NpcWindowReply(id, sw.ID, sw.Seq, 0, fmt.Sprintf("%d|1", k))
}

func w2Back(w *World, id int, sw *proto.ShopWindow) { w.NpcWindowReply(id, sw.ID, sw.Seq, 0, "0") }

func w2Ans(w *World, id int, sw *proto.ShopWindow, yes bool) {
	a := "0"
	if yes {
		a = "1"
	}
	w.NpcWindowReply(id, sw.ID, sw.Seq, 0, a)
}

// w2Row 清单里名称含 sub 的第一行（从 1 起）；找不到 Fatal。
func w2Row(t *testing.T, sw *proto.ShopWindow, sub string) int {
	t.Helper()
	for i, it := range sw.Items {
		if strings.Contains(it.Name, sub) {
			return i + 1
		}
	}
	t.Fatalf("窗口 %d「%s」里没有名称含「%s」的行：%+v", sw.Seq, sw.Title, sub, sw.Items)
	return 0
}

// w2Cost 一行的某种货币标价（没有写 0）。
func w2Cost(it proto.ShopItem, unit string) int {
	for _, c := range it.Costs {
		if c.Unit == unit {
			return c.Amount
		}
	}
	return 0
}

func w2Purse(sw *proto.ShopWindow, unit string) int {
	for _, c := range sw.Purse {
		if c.Unit == unit {
			return c.Amount
		}
	}
	return -1
}

func w2Next(t *testing.T, cl *fakeClient, seq int, mode string) *proto.ShopWindow {
	t.Helper()
	sw := lastShopOf(cl)
	if sw == nil || sw.Seq != seq || (mode != "" && sw.Mode != mode) {
		t.Fatalf("应开窗口 %d（%s），实际 %+v", seq, mode, sw)
	}
	return sw
}

func w2State(w *World, id int, f func(p *entity)) { w.Do(func() { f(w.players[id]) }) }

// 宠物培育大师：第一层「你的宠物」→ 第二层（回炉、限定技）→ 确认窗；玛蕾菲雅等做不了的灰字；否不扣、是照价钱扣。
func TestWin2TrainMaster(t *testing.T) {
	w, id, cl := psHallSetup(t, "w2_train")
	trainer, mmShop := psFindNPC(w, "PSPetTrain"), psFindNPC(w, "PSMMShop")
	var bat, ride, mm, plain *Pet
	w2State(w, id, func(p *entity) {
		psRichSetup(t, w, p)
		mk := func(eid, lv int) *Pet {
			pt := w.createAuthenticPet(eid, p.char.ID, false)
			for pt.Level < lv {
				pt.Level++
				w.petLevelUp(pt)
			}
			return pt
		}
		bat, ride, mm, plain = mk(55, 60), mk(353, 30), mk(psEssenceMMEnemy, 20), mk(46, 40)
		p.pets.Pets = [PetSlots]*Pet{bat, ride, mm, plain, nil}
		p.pets.Battle, p.pets.Ride = 0, 1
		w.placeOnFloor(p, psHallFloor, trainer.x, trainer.y+1, 0)
		cl.take()
		w.psTalk(p, trainer)
	})
	main := w2Next(t, cl, psSeqTrainMain, "buy")
	if !main.Plain || !main.SellOnly || len(main.Items) != 4 || main.Title != "宠物培育大师" || w2Purse(main, "精华") < 0 {
		t.Fatalf("第一层应是「你的宠物」清单（4 只、只有离开、列精华余额）：%+v", main)
	}
	for i, it := range main.Items {
		if !it.NoPrice || it.Act != psActEnter || it.Image != 0 || len(it.Costs) != 0 {
			t.Errorf("第 %d 行：名称之外两栏都空、点一下进下一层、不放图：%+v", i+1, it)
		}
	}
	if it := main.Items[0]; !strings.Contains(it.Name, "#1 扬奇洛斯 Lv60") || !strings.Contains(it.Info, "出战中") || !strings.Contains(it.Info, "限定技：没有可学的") || it.Sealed {
		t.Errorf("出战宠那一行：名称写宠物名与等级、说明区写出战中与没有可学的限定技、仍可进（能回炉）：%+v", it)
	}
	if it := main.Items[1]; !strings.Contains(it.Info, "骑乘中") || !strings.Contains(it.Info, "限定技：可学 6 种") || !strings.Contains(it.Info, "回炉：") {
		t.Errorf("骑宠那一行写骑乘中、可学 6 种、回炉价：%+v", it)
	}
	if it := main.Items[2]; it.Sealed || !strings.Contains(it.Info, "玛蕾菲雅不能回炉") || !strings.Contains(it.Info, "普通技能：31 种") {
		t.Errorf("玛蕾菲雅那一行：不能回炉，但能学普通技能，可以进：%+v", it)
	}
	// 玛蕾菲雅的第二层：回炉那一行灰掉，普通技能照列；点回炉不办
	w2Click(w, id, main, 3)
	mmSub := w2Next(t, cl, psSeqEssenceSkill, "buy")
	if len(mmSub.Items) != 1+len(psTrainCommonIDs) || !mmSub.Items[0].Sealed || mmSub.Items[1].Sealed {
		t.Fatalf("玛蕾菲雅第二层：回炉灰掉、普通技能能学：%+v", mmSub.Items[:2])
	}
	w.NpcWindowReply(id, mmSub.ID, mmSub.Seq, 0, "1|1")
	mmSub = w2Next(t, cl, psSeqEssenceSkill, "buy")
	w2State(w, id, func(p *entity) {
		if p.psPending != nil || mm.Level != 20 {
			t.Fatal("玛蕾菲雅不能回炉")
		}
	})
	w2Back(w, id, mmSub)
	main = w2Next(t, cl, psSeqTrainMain, "buy")
	// 第 4 行（拉奇鲁哥，不是出战宠）→ 第二层：回炉一行，其后是普通技能（分在下一页）
	w2Click(w, id, main, 4)
	sub := w2Next(t, cl, psSeqEssenceSkill, "buy")
	if sub.SellOnly || len(sub.Items) != 1+len(psTrainCommonIDs) || sub.Items[0].Name != "回炉" || !strings.Contains(sub.Title, "#4") ||
		len(sub.Sections) != 2 || sub.Sections[0].Count != 1 || sub.Sections[1].Count != len(psTrainCommonIDs) {
		t.Fatalf("没有限定技的宠物，第二层第一页只有回炉一行（带返回），下一页起是普通技能：%d 行 %+v", len(sub.Items), sub.Sections)
	}
	tier, _, costE := w.petRarityTier(plain.TempNo)
	_ = tier
	if got := w2Cost(sub.Items[0], "精华"); got != costE || w2Cost(sub.Items[0], "石币") != psFeeGold(0, costE) {
		t.Errorf("回炉一行写精华 %d + 石币手续费 %d：%+v", costE, psFeeGold(0, costE), sub.Items[0].Costs)
	}
	var e0, g0 int
	w2State(w, id, func(p *entity) { e0, g0 = w.getEssence(p), p.char.Gold })
	w2Click(w, id, sub, 1)
	ask := w2Next(t, cl, psSeqConfirmDeal, "ask")
	for _, want := range []string{"确定要回炉「", "回炉：#4", "花费：精华 " + itoa(costE), "另收手续费：石币 " + psComma(psFeeGold(0, costE)), "得到：变回0转Lv1", "此操作无法撤回"} {
		if !strings.Contains(ask.Main, want) {
			t.Errorf("确认窗缺「%s」：%q", want, ask.Main)
		}
	}
	w2Ans(w, id, ask, false)
	sub = w2Next(t, cl, psSeqEssenceSkill, "buy")
	w2State(w, id, func(p *entity) {
		if w.getEssence(p) != e0 || p.char.Gold != g0 || plain.Level != 40 {
			t.Error("按否不该扣精华、不该回炉")
		}
	})
	w2Click(w, id, sub, 1)
	ask = w2Next(t, cl, psSeqConfirmDeal, "ask")
	w2Ans(w, id, ask, true)
	sub = w2Next(t, cl, psSeqEssenceSkill, "buy")
	w2State(w, id, func(p *entity) {
		if plain.Level != 1 || bat.Level != 60 || p.pets.Pets[0] != bat || p.pets.Battle != 0 || p.pets.Ride != 1 {
			t.Fatalf("应回炉选中的第 4 只、出战宠与状态不变：plain Lv%d bat Lv%d", plain.Level, bat.Level)
		}
		if w.getEssence(p) != e0-costE || p.char.Gold != g0-psFeeGold(0, costE) {
			t.Fatalf("清单写的 = 实际扣的：精华 %d→%d（应扣 %d）石币 %d→%d（应扣 %d）", e0, w.getEssence(p), costE, g0, p.char.Gold, psFeeGold(0, costE))
		}
	})
	// 返回回第一层
	w2Back(w, id, sub)
	main = w2Next(t, cl, psSeqTrainMain, "buy")
	if !strings.Contains(main.Items[3].Name, "Lv1") {
		t.Errorf("回炉后第一层要刷新：%+v", main.Items[3])
	}
	// 骑乘中的帖拉所伊朵：第二层 = 回炉 + 6 个 T 技；学「T四段攻击」学给它而不是出战宠
	w2Click(w, id, main, 2)
	sub = w2Next(t, cl, psSeqEssenceSkill, "buy")
	if len(sub.Items) != 1+len(psTrainSkills(ride))+len(psTrainCommonIDs) || sub.Sections[0].Count != 1+len(psTrainSkills(ride)) {
		t.Fatalf("第二层应是回炉加 6 个限定技，下一页起是普通技能：%d 行", len(sub.Items))
	}
	k := w2Row(t, sub, "T四段攻击")
	var ofr essenceSkillOffer
	for _, of := range psTrainSkills(ride) {
		if of.SkillID == 12 {
			ofr = of
		}
	}
	if sub.Items[k-1].Info == "" || w2Cost(sub.Items[k-1], "精华") != ofr.CostE || w2Cost(sub.Items[k-1], "石币") != psFeeGold(0, ofr.CostE) {
		t.Errorf("T四段攻击一行写精华 %d + 石币手续费、有说明：%+v", ofr.CostE, sub.Items[k-1])
	}
	w2State(w, id, func(p *entity) { e0, g0 = w.getEssence(p), p.char.Gold })
	w2Click(w, id, sub, k)
	ask = w2Next(t, cl, psSeqConfirmDeal, "ask")
	if !strings.Contains(ask.Main, "确定要让「帖拉所伊朵」学【T四段攻击】吗？") || !strings.Contains(ask.Main, "#2") {
		t.Errorf("学限定技的确认窗要写学给第 2 只：%q", ask.Main)
	}
	w2Ans(w, id, ask, true)
	sub = w2Next(t, cl, psSeqEssenceSkill, "buy")
	w2State(w, id, func(p *entity) {
		if !psSkillLearned(ride, 12) || psSkillLearned(bat, 12) {
			t.Fatal("限定技应学给选中的骑宠，不是出战宠")
		}
		if w.getEssence(p) != e0-ofr.CostE || p.char.Gold != g0-psFeeGold(0, ofr.CostE) {
			t.Fatalf("学技能扣的 = 清单写的：精华 %d→%d 石币 %d→%d", e0, w.getEssence(p), g0, p.char.Gold)
		}
	})
	if it := sub.Items[k-1]; !it.Sealed || it.State != "已学会" {
		t.Errorf("学完那一项变灰写已学会：%+v", it)
	}
	// 已学会的灰行：绕过窗口点也不办
	w2State(w, id, func(p *entity) { e0 = w.getEssence(p) })
	w2Click(w, id, sub, k)
	sub = w2Next(t, cl, psSeqEssenceSkill, "buy")
	w2State(w, id, func(p *entity) {
		if w.getEssence(p) != e0 || p.psPending != nil {
			t.Fatal("已学会的灰行不该再办")
		}
	})
	// 宠物栏空：提示
	w2State(w, id, func(p *entity) {
		p.pets.Pets = [PetSlots]*Pet{}
		p.pets.Battle, p.pets.Ride = -1, -1
		cl.take()
		w.psTalk(p, trainer)
	})
	empty := w2Next(t, cl, psSeqTrainMain, "buy")
	if len(empty.Items) != 0 || !strings.Contains(empty.Main, "宠物栏是空的") {
		t.Fatalf("宠物栏空时要提示：%+v", empty)
	}

	// 玛蕾菲雅精华专柜（独立 NPC）：第一层（只有离开），价格和原来一样；点一种 → 确认窗；否回专柜
	w2State(w, id, func(p *entity) {
		p.pets.Pets[0] = w.createAuthenticPet(55, p.char.ID, false)
		w.placeOnFloor(p, psHallFloor, mmShop.x, mmShop.y+1, 0)
		cl.take()
		w.psTalk(p, mmShop)
	})
	mw := w2Next(t, cl, psSeqEssenceMM, "buy")
	if !mw.Plain || !mw.SellOnly || len(mw.Items) != len(psEssenceMMOffers) || strings.Contains(mw.Title, "MM") {
		t.Fatalf("玛蕾菲雅精华专柜应是道具店样式清单（第一层、写全名）：%+v", mw)
	}
	for i, of := range psEssenceMMOffers {
		if it := mw.Items[i]; w2Cost(it, "精华") != of.CostE || w2Cost(it, "石币") != psFeeGold(0, of.CostE) || it.Info != "版本 2.5，已达到。" {
			t.Errorf("专柜价格要和原来一样（%s %d 精 + 手续费）：%+v", of.Name, of.CostE, it)
		}
	}
	w2State(w, id, func(p *entity) { e0, g0 = w.getEssence(p), p.char.Gold })
	w2Click(w, id, mw, 2) // Lv79 体满单项
	ask = w2Next(t, cl, psSeqConfirmDeal, "ask")
	of := psEssenceMMOffers[1]
	if !strings.Contains(ask.Main, "确定要兑换「"+of.Name+"」吗？") || !strings.Contains(ask.Main, "花费：精华 "+itoa(of.CostE)) || !strings.Contains(ask.Main, "得到：【"+of.Name+"】×1") {
		t.Errorf("专柜确认窗要写花费与得到：%q", ask.Main)
	}
	w2Ans(w, id, ask, false)
	mw = w2Next(t, cl, psSeqEssenceMM, "buy")
	w2State(w, id, func(p *entity) {
		if w.getEssence(p) != e0 || p.char.Gold != g0 {
			t.Fatal("按否不该扣")
		}
	})
	w2Click(w, id, mw, 2)
	ask = w2Next(t, cl, psSeqConfirmDeal, "ask")
	w2Ans(w, id, ask, true)
	w2Next(t, cl, psSeqEssenceMM, "buy")
	w2State(w, id, func(p *entity) {
		if w.getEssence(p) != e0-of.CostE || p.char.Gold != g0-psFeeGold(0, of.CostE) {
			t.Fatalf("专柜扣的 = 清单写的：精华 %d→%d 石币 %d→%d", e0, w.getEssence(p), g0, p.char.Gold)
		}
		got := false
		for _, pt := range p.pets.Pets {
			if pt != nil && isMarefia(pt) && pt.Level == of.Lv {
				got = true
			}
		}
		if !got {
			t.Fatal("应得到 Lv79 玛蕾菲雅")
		}
	})
}

// 精华回收所（随身窗口）：每只宠物一行，出战、骑乘中的灰字写原因；点一只 → 确认窗；否不收、是照写的精华数换。
func TestWin2Recycle(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := enterPlayer(t, w, db, "w2_eco", 100000, 140)
	id := int(c.ID)
	w2State(w, id, func(p *entity) {
		psRichSetup(t, w, p)
		p.pets.Battle, p.pets.Ride = 0, 1
		cl.take()
		w.openPetEcoHub(p)
	})
	sw := w2Next(t, cl, psSeqGeneExtract, "buy")
	if !sw.Plain || !sw.SellOnly || sw.ID != 0 || len(sw.Items) != 4 || sw.Title != "精华回收所" {
		t.Fatalf("回收所应是随身的道具店样式清单（窗口编号 0、4 只宠物、只有离开）：%+v", sw)
	}
	if it := sw.Items[0]; !it.Sealed || it.State != "出战中" || !it.NoPrice {
		t.Errorf("出战宠灰字写出战中：%+v", it)
	}
	if it := sw.Items[1]; !it.Sealed || it.State != "骑乘中" {
		t.Errorf("骑宠灰字写骑乘中：%+v", it)
	}
	var want int
	w2State(w, id, func(p *entity) { want, _, _ = w.calcPetRecycleEssence(p.pets.Pets[3]) })
	it := sw.Items[3]
	if it.Sealed || it.UnitText != "精华" || it.PriceText != "+"+psComma(want) || !strings.Contains(it.Info, psComma(want)) {
		t.Fatalf("#4 可回收：单位精华、价钱写 +%d：%+v", want, it)
	}
	// 绕过窗口点灰行：不办
	w.NpcWindowReply(id, 0, psSeqGeneExtract, 0, "1|1")
	sw = w2Next(t, cl, psSeqGeneExtract, "buy")
	var e0 int
	w2State(w, id, func(p *entity) { e0 = w.getEssence(p) })
	w2Click(w, id, sw, 4)
	ask := w2Next(t, cl, psSeqConfirmDeal, "ask")
	for _, want := range []string{"确定要回收「", "回收：#4", "得到：精华 " + itoa(want), "此操作无法撤回"} {
		if !strings.Contains(ask.Main, want) {
			t.Errorf("回收确认窗缺「%s」：%q", want, ask.Main)
		}
	}
	w2Ans(w, id, ask, false)
	sw = w2Next(t, cl, psSeqGeneExtract, "buy")
	w2State(w, id, func(p *entity) {
		if w.getEssence(p) != e0 || p.pets.Pets[3] == nil {
			t.Fatal("按否不该回收")
		}
	})
	w2Click(w, id, sw, 4)
	ask = w2Next(t, cl, psSeqConfirmDeal, "ask")
	w2Ans(w, id, ask, true)
	sw = w2Next(t, cl, psSeqGeneExtract, "buy")
	w2State(w, id, func(p *entity) {
		if w.getEssence(p) != e0+want || p.pets.Pets[3] != nil {
			t.Fatalf("回收得到的精华要和清单写的一样：%d→%d（应 +%d）", e0, w.getEssence(p), want)
		}
	})
	if len(sw.Items) != 3 {
		t.Errorf("回收后清单只剩 3 只：%d", len(sw.Items))
	}
	// 没满 Lv120：灰字写原因；抓来就高等级：灰字
	w2State(w, id, func(p *entity) {
		p.pets.Pets[3] = w.createAuthenticPet(54, p.char.ID, false)
		cl.take()
		w.openPetEcoHub(p)
	})
	sw = w2Next(t, cl, psSeqGeneExtract, "buy")
	if it := sw.Items[3]; !it.Sealed || it.State != "未满Lv120" || !strings.Contains(it.Info, "Lv120") {
		t.Errorf("Lv1 的宠物灰字写未满 Lv120：%+v", it)
	}
}

// PK 场：裁判（五行）→ 荣誉店（名称｜荣誉｜价钱）→ 确认窗；榜只看；回渔村广场不重开窗口。
func TestWin2PKReferee(t *testing.T) {
	w, id, cl, n := pkcSetup(t, "w2_pkref", "PSPKRef")
	ref := w2Next(t, cl, psSeqPKRef, "buy")
	if !ref.Plain || !ref.SellOnly || len(ref.Items) != 5 || ref.Items[2].Act != psActEnter || ref.Items[2].UnitText != "荣誉" || ref.Items[3].Act != psActEnter || w2Purse(ref, "荣誉") < 0 {
		t.Fatalf("PK 竞技裁判应是 5 行的清单（荣誉店、榜进下一层，列荣誉余额）：%+v", ref)
	}
	w2State(w, id, func(p *entity) { w.savePKRecord(p, pkRecord{Honor: 1000}) })
	w2Click(w, id, ref, 3)
	shop := w2Next(t, cl, psSeqPKHonor, "buy")
	if len(shop.Items) != len(pkHonorTitles)+1 || shop.SellOnly || w2Purse(shop, "荣誉") != 1000 {
		t.Fatalf("PK 荣誉店：三个称号加宠蛋、有返回、余额写荣誉 1000：%+v", shop)
	}
	for i, tt := range pkHonorTitles {
		if shop.Items[i].Costs[0].Unit != "荣誉" || shop.Items[i].Costs[0].Amount != tt.CostDP || !strings.Contains(shop.Items[i].Info, tt.Desc) {
			t.Errorf("称号 %s 一行要写 %d 荣誉与效果：%+v", tt.Name, tt.CostDP, shop.Items[i])
		}
	}
	if shop.Items[3].Costs[0].Amount != psPKEggHonor {
		t.Errorf("宠蛋一行要写 %d 荣誉：%+v", psPKEggHonor, shop.Items[3])
	}
	t1 := pkHonorTitles[0]
	w2Click(w, id, shop, 1)
	ask := w2Next(t, cl, psSeqConfirmDeal, "ask")
	for _, want := range []string{"确定要买称号「" + t1.Name + "」吗？", "花费：PK荣誉 " + itoa(t1.CostDP), "得到：永久称号【" + t1.Name + "】", t1.Desc, "此操作无法撤回"} {
		if !strings.Contains(ask.Main, want) {
			t.Errorf("称号确认窗缺「%s」：%q", want, ask.Main)
		}
	}
	w2State(w, id, func(p *entity) {
		if w.loadPKRecord(p).Honor != 1000 || w.loadPKTitles(p)[t1.ID] {
			t.Fatal("确认窗出来时不能扣荣誉、不能给称号")
		}
	})
	w2Ans(w, id, ask, false)
	shop = w2Next(t, cl, psSeqPKHonor, "buy")
	w2State(w, id, func(p *entity) {
		if w.loadPKRecord(p).Honor != 1000 {
			t.Fatal("按否不该扣荣誉")
		}
	})
	w2Click(w, id, shop, 1)
	ask = w2Next(t, cl, psSeqConfirmDeal, "ask")
	w2Ans(w, id, ask, true)
	shop = w2Next(t, cl, psSeqPKHonor, "buy")
	w2State(w, id, func(p *entity) {
		if got := w.loadPKRecord(p).Honor; got != 1000-t1.CostDP || !w.loadPKTitles(p)[t1.ID] {
			t.Fatalf("确认后应扣 %d 荣誉并得称号：荣誉 %d", t1.CostDP, got)
		}
	})
	if it := shop.Items[0]; !it.Sealed || !strings.Contains(it.Info, "已经有这个称号") || w2Purse(shop, "荣誉") != 1000-t1.CostDP {
		t.Fatalf("买下后该行灰字写已拥有、余额更新：%+v", shop)
	}
	w2Click(w, id, shop, 1) // 已拥有：不办
	shop = w2Next(t, cl, psSeqPKHonor, "buy")
	w2State(w, id, func(p *entity) {
		if w.loadPKRecord(p).Honor != 1000-t1.CostDP {
			t.Fatal("已拥有的灰行不该再扣")
		}
	})
	// 荣誉不足：绕过窗口点（客户端会先挡）→ 说明窗，按是回荣誉店，不扣
	w2State(w, id, func(p *entity) { w.savePKRecord(p, pkRecord{Honor: 10}) })
	w2Click(w, id, shop, 2)
	note := w2Next(t, cl, psSeqPlainNote, "note")
	if !strings.Contains(note.Main, "荣誉积分不足") {
		t.Fatalf("荣誉不足的说明窗：%q", note.Main)
	}
	w2Ans(w, id, note, false)
	shop = w2Next(t, cl, psSeqPKHonor, "buy")
	if w2Purse(shop, "荣誉") != 10 {
		t.Fatalf("说明窗按是回荣誉店：%+v", shop)
	}
	// 宠蛋
	w2State(w, id, func(p *entity) {
		w.savePKRecord(p, pkRecord{Honor: 500})
		for i := range p.pets.Pets {
			if i != 0 {
				p.pets.Pets[i] = nil
			}
		}
	})
	cl.take()
	w2State(w, id, func(p *entity) { w.openPKHonorShop(p, n) })
	shop = w2Next(t, cl, psSeqPKHonor, "buy")
	w2Click(w, id, shop, 4)
	ask = w2Next(t, cl, psSeqConfirmDeal, "ask")
	if !strings.Contains(ask.Main, "确定要兑换 PK 专属宠蛋吗？") || !strings.Contains(ask.Main, "花费：PK荣誉 300") || !strings.Contains(ask.Main, "随机") || !strings.Contains(ask.Main, "当前版本可能孵出：") {
		t.Fatalf("宠蛋确认窗要写 300 荣誉、随机、可能孵出：%q", ask.Main)
	}
	w2Ans(w, id, ask, true)
	w2Next(t, cl, psSeqPKHonor, "buy")
	w2State(w, id, func(p *entity) {
		pets := 0
		for _, pt := range p.pets.Pets {
			if pt != nil {
				pets++
			}
		}
		if got := w.loadPKRecord(p).Honor; got != 200 || pets != 2 {
			t.Fatalf("宠蛋确认后应扣 300 荣誉、多 1 只宠物：荣誉 %d，宠物 %d", got, pets)
		}
		w.savePKRecord(p, pkRecord{Honor: 500})
		for i := range p.pets.Pets {
			if p.pets.Pets[i] == nil {
				p.pets.Pets[i] = w.createAuthenticPet(54, p.char.ID, false)
			}
		}
	})
	w2Click(w, id, shop, 4) // 宠物栏满：说明窗
	note = w2Next(t, cl, psSeqPlainNote, "note")
	if !strings.Contains(note.Main, "宠物栏已满") {
		t.Fatalf("宠物栏满的说明窗：%q", note.Main)
	}
	w2Ans(w, id, note, false)
	shop = w2Next(t, cl, psSeqPKHonor, "buy")
	w2State(w, id, func(p *entity) {
		if w.loadPKRecord(p).Honor != 500 {
			t.Fatal("宠物栏满不该扣荣誉")
		}
	})
	// 返回回裁判；榜只看
	w2Back(w, id, shop)
	ref = w2Next(t, cl, psSeqPKRef, "buy")
	w2Click(w, id, ref, 4)
	rank := w2Next(t, cl, psSeqPKRank, "buy")
	if rank.SellOnly || len(rank.Items) < 6 {
		t.Fatalf("榜：前五名加你自己、有返回：%+v", rank)
	}
	me := -1
	for i, it := range rank.Items {
		if it.Act != psActView || it.UnitText != "DP" || it.PriceText == "" || !strings.HasPrefix(it.Name, "第 ") || it.Info == "" {
			t.Errorf("榜的每一行：名称写名次与名字、单位 DP、价钱写积分、只看：%+v", it)
		}
		if strings.Contains(it.Name, "（你）") {
			me = i
		}
	}
	if me < 0 {
		t.Fatalf("榜上要有「（你）」：%+v", rank.Items)
	}
	w2Click(w, id, rank, 1) // 只看的行：服务端不办，榜重开
	rank = w2Next(t, cl, psSeqPKRank, "buy")
	w2Back(w, id, rank)
	ref = w2Next(t, cl, psSeqPKRef, "buy")
	// 免费恢复
	w2State(w, id, func(p *entity) { p.char.HP = 1 })
	w2Click(w, id, ref, 2)
	ref = w2Next(t, cl, psSeqPKRef, "buy")
	w2State(w, id, func(p *entity) {
		if maxHP, _ := w.maxHPMP(p); p.char.HP != maxHP {
			t.Fatalf("免费恢复应回满血：%d/%d", p.char.HP, maxHP)
		}
	})
	// 换一批
	w2Click(w, id, ref, 1)
	ref = w2Next(t, cl, psSeqPKRef, "buy")
	// 回渔村广场：传送、不再重开窗口
	w2Click(w, id, ref, 5)
	w2State(w, id, func(p *entity) {
		if p.floor != 2000 || p.window != nil {
			t.Fatalf("回渔村广场应传送到 2000 且不重开窗口：floor %d window %+v", p.floor, p.window)
		}
	})
}

// 模拟 PK 玩家：发起切磋（点一下 → 确认窗 → 开战，不扣东西），对手与主力宠两行只看。
func TestWin2Duelist(t *testing.T) {
	w, id, cl, _ := pkcSetup(t, "w2_duel", "PSPKDuelist")
	win := w2Next(t, cl, psSeqPKChallenge, "buy")
	if !win.Plain || !win.SellOnly || len(win.Items) != 3 || win.Items[0].Act != psActDeal || len(win.Items[0].Costs) != 0 || win.Items[1].Act != psActView || win.Items[2].Act != psActView {
		t.Fatalf("模拟 PK 玩家应是 3 行：发起切磋（免费）+ 对手 + 主力宠（只看）：%+v", win)
	}
	for _, bad := range []string{"＞", "情报:"} {
		for _, it := range win.Items {
			if strings.Contains(it.Name, bad) {
				t.Errorf("不该留着旧选单的写法 %q：%q", bad, it.Name)
			}
		}
	}
	var gold0, v0 int
	w2State(w, id, func(p *entity) { gold0, v0 = p.char.Gold, w.getVouchers(p) })
	w2Click(w, id, win, 2) // 只看的行：不开战
	win = w2Next(t, cl, psSeqPKChallenge, "buy")
	w2Click(w, id, win, 1)
	ask := w2Next(t, cl, psSeqConfirmDeal, "ask")
	for _, want := range []string{"确定要向「", "发起切磋吗？", "对手：", "主力宠：", "不扣东西"} {
		if !strings.Contains(ask.Main, want) {
			t.Errorf("切磋确认窗缺「%s」：%q", want, ask.Main)
		}
	}
	w2Ans(w, id, ask, false)
	win = w2Next(t, cl, psSeqPKChallenge, "buy")
	w2State(w, id, func(p *entity) {
		if p.fight != nil {
			t.Fatal("按否不该开战")
		}
	})
	w2Click(w, id, win, 1)
	ask = w2Next(t, cl, psSeqConfirmDeal, "ask")
	w2Ans(w, id, ask, true)
	w2State(w, id, func(p *entity) {
		if p.fight == nil {
			t.Fatal("确认后应开战")
		}
		if p.char.Gold != gold0 || w.getVouchers(p) != v0 {
			t.Fatal("切磋不花东西")
		}
	})
}

// 试炼之塔守卫：挑战 / 重刷（点一下 → 确认窗 → 开战，不扣东西）、查看首通奖；到了版本上限灰字。
func TestWin2Tower(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, id, cl := psHallSetup(t, "w2_tower")
	n := psFindNPC(w, "PSTower")
	w2State(w, id, func(p *entity) {
		psRichSetup(t, w, p)
		w.setEra(p, Era25)
		w.placeOnFloor(p, psHallFloor, n.x, n.y+1, 0)
		cl.take()
		w.psTalk(p, n)
	})
	sw := w2Next(t, cl, psSeqHubTower, "buy")
	if !sw.Plain || !sw.SellOnly || len(sw.Items) != 3 || !strings.Contains(sw.Items[0].Name, "挑战") || sw.Items[0].Sealed || !strings.Contains(sw.Main, "已通 0 层") {
		t.Fatalf("试炼之塔应是 3 行的清单（挑战、重刷、首通奖）：%+v", sw)
	}
	var gold0 int
	w2State(w, id, func(p *entity) { gold0 = p.char.Gold })
	w2Click(w, id, sw, 3) // 查看首通奖：聊天栏
	sw = w2Next(t, cl, psSeqHubTower, "buy")
	w2Click(w, id, sw, 1)
	ask := w2Next(t, cl, psSeqConfirmDeal, "ask")
	for _, want := range []string{"确定要挑战第 1 层吗？", "守卫", "每 5 层", "不扣东西"} {
		if !strings.Contains(ask.Main, want) {
			t.Errorf("试炼塔确认窗缺「%s」：%q", want, ask.Main)
		}
	}
	w2Ans(w, id, ask, false)
	sw = w2Next(t, cl, psSeqHubTower, "buy")
	w2State(w, id, func(p *entity) {
		if p.fight != nil {
			t.Fatal("按否不该开战")
		}
	})
	w2Click(w, id, sw, 1)
	ask = w2Next(t, cl, psSeqConfirmDeal, "ask")
	w2Ans(w, id, ask, true)
	w2State(w, id, func(p *entity) {
		if p.fight == nil || p.char.Gold != gold0 {
			t.Fatalf("确认后应开战、不扣东西：fight=%v gold %d→%d", p.fight != nil, gold0, p.char.Gold)
		}
	})
	if p := lastShopOf(cl); p != nil {
		t.Fatalf("开战后不该再开清单窗口：%+v", p)
	}
	// 已通到开放的上限：挑战一行灰字写已达上限（2026-12-01 起不再写「本版」，不提版本）
	w2State(w, id, func(p *entity) {
		p.fight = nil
		p.window = nil
		w.setTowerBest(p, eraTowerCap(Era25))
		cl.take()
		w.openHubTower(p, n)
	})
	sw = w2Next(t, cl, psSeqHubTower, "buy")
	if it := sw.Items[0]; !it.Sealed || it.State != "已达上限" {
		t.Errorf("到了本版上限，挑战一行灰字：%+v", it)
	}
}

// 精炼装备铁匠：第一层两行（宠物装备工坊 8.0 前灰字）→「你的装备」清单（价钱 = 下一次精炼）→ 确认窗；宠物装备工坊 → 点券买。
func TestWin2Blacksmith(t *testing.T) {
	w, id, cl := psHallSetup(t, "w2_smith")
	n := psFindNPC(w, "PSBlacksmith")
	if n == nil {
		t.Fatal("没有铁匠")
	}
	w2State(w, id, func(p *entity) {
		psRichSetup(t, w, p)
		w.setEra(p, Era50)
		w.placeOnFloor(p, psHallFloor, n.x, n.y+1, 0)
		for s := 0; s < data.EquipSlots; s++ {
			p.inv[s] = nil
		}
		def := w.game.Items[29901]
		it := w.newItem(def)
		it.Refine = 3
		p.inv[0] = it
		cl.take()
		w.psTalk(p, n)
	})
	top := w2Next(t, cl, psSeqBlacksmith, "buy")
	if !top.Plain || !top.SellOnly || len(top.Items) != 2 || top.Items[0].Act != psActEnter || top.Items[0].UnitText != "石币" || top.Items[1].Act != psActEnter || !top.Items[1].Sealed || top.Items[1].State != psStateVer {
		t.Fatalf("铁匠第一层：版本装备精炼、宠物装备工坊（5.0 灰字写版本未到）：%+v", top)
	}
	w2Click(w, id, top, 2) // 灰行：不办
	top = w2Next(t, cl, psSeqBlacksmith, "buy")
	w2Click(w, id, top, 1)
	pick := w2Next(t, cl, psSeqRefinePick, "buy")
	if pick.SellOnly || pick.Title != "你的装备" || len(pick.Items) != 1 {
		t.Fatalf("你的装备清单：1 件、有返回：%+v", pick)
	}
	rc := refineCost(3)
	fee := psFeeGold(rc.Voucher, 0)
	it := pick.Items[0]
	if !strings.Contains(it.Name, "新手猛毒枪 +3") || w2Cost(it, "点券") != rc.Voucher || w2Cost(it, "石币") != rc.Gold+fee || !strings.Contains(it.Info, "成功率 80%") || !strings.Contains(it.Info, psComma(fee)+" 石币手续费") {
		t.Fatalf("+3→+4 一行写点券 %d、石币 %d（含手续费 %d）、成功率：%+v", rc.Voucher, rc.Gold+fee, fee, it)
	}
	var g0, v0 int
	w2State(w, id, func(p *entity) { g0, v0 = p.char.Gold, w.getVouchers(p) })
	w2Click(w, id, pick, 1)
	ask := w2Next(t, cl, psSeqConfirmDeal, "ask")
	for _, want := range []string{"确定要精炼「新手猛毒枪」+3→+4吗？", "花费：点券 " + itoa(rc.Voucher), "另收手续费：石币 " + psComma(fee), "成功率80%", "费用不退", "此操作无法撤回"} {
		if !strings.Contains(ask.Main, want) {
			t.Errorf("精炼确认窗缺「%s」：%q", want, ask.Main)
		}
	}
	w2Ans(w, id, ask, false)
	pick = w2Next(t, cl, psSeqRefinePick, "buy")
	w2State(w, id, func(p *entity) {
		if p.char.Gold != g0 || w.getVouchers(p) != v0 || p.inv[0].Refine != 3 {
			t.Fatal("按否不该扣、不该精炼")
		}
	})
	w2Click(w, id, pick, 1)
	ask = w2Next(t, cl, psSeqConfirmDeal, "ask")
	w2Ans(w, id, ask, true)
	pick = w2Next(t, cl, psSeqRefinePick, "buy")
	w2State(w, id, func(p *entity) {
		if p.char.Gold != g0-rc.Gold-fee || w.getVouchers(p) != v0-rc.Voucher {
			t.Fatalf("精炼扣的 = 清单写的：石币 %d→%d（应扣 %d）点券 %d→%d（应扣 %d）", g0, p.char.Gold, rc.Gold+fee, v0, w.getVouchers(p), rc.Voucher)
		}
	})
	// 到了版本上限：灰字写已达上限、不办
	w2State(w, id, func(p *entity) {
		p.inv[0].Refine = eraRefineCap(Era50)
		cl.take()
		w.openRefinePicker(p, n)
	})
	pick = w2Next(t, cl, psSeqRefinePick, "buy")
	if it := pick.Items[0]; !it.Sealed || it.State != "已达上限" || !it.NoPrice {
		t.Errorf("到了上限灰字写已达上限：%+v", it)
	}
	// 返回回铁匠；8.0 开宠物装备工坊
	w2Back(w, id, pick)
	top = w2Next(t, cl, psSeqBlacksmith, "buy")
	w2State(w, id, func(p *entity) {
		w.setEra(p, Era80)
		cl.take()
		w.openBlacksmithHub(p, n)
	})
	top = w2Next(t, cl, psSeqBlacksmith, "buy")
	if top.Items[1].Sealed {
		t.Fatalf("8.0 宠物装备工坊要开：%+v", top.Items[1])
	}
	w2Click(w, id, top, 2)
	eq := w2Next(t, cl, psSeqHubPetEq, "buy")
	if eq.SellOnly || len(eq.Items) == 0 {
		t.Fatalf("宠物装备工坊要有清单与返回：%+v", eq)
	}
	for i, it := range eq.Items {
		if w2Cost(it, "点券") != petEquipWorkshopCostV || w2Cost(it, "石币") != psFeeGold(petEquipWorkshopCostV, 0) || it.Image != 0 {
			t.Errorf("宠物装备第 %d 行写点券 %d + 手续费：%+v", i+1, petEquipWorkshopCostV, it)
		}
	}
	w2State(w, id, func(p *entity) { g0, v0 = p.char.Gold, w.getVouchers(p) })
	w2Click(w, id, eq, 1)
	ask = w2Next(t, cl, psSeqConfirmDeal, "ask")
	if !strings.Contains(ask.Main, "确定要买宠物装备「") || !strings.Contains(ask.Main, "花费：点券 200") {
		t.Fatalf("宠物装备确认窗：%q", ask.Main)
	}
	w2Ans(w, id, ask, true)
	w2Next(t, cl, psSeqHubPetEq, "buy")
	w2State(w, id, func(p *entity) {
		if w.getVouchers(p) != v0-petEquipWorkshopCostV || p.char.Gold != g0-psFeeGold(petEquipWorkshopCostV, 0) {
			t.Fatalf("宠物装备扣的 = 清单写的：点券 %d→%d 石币 %d→%d", v0, w.getVouchers(p), g0, p.char.Gold)
		}
	})
	w2Back(w, id, eq)
	w2Next(t, cl, psSeqBlacksmith, "buy")
}

// 第二批每一层窗口：说明区最多 4 行（每行 52 个半角字）、不放图、没有版本标签与俗称；名称加状态不超 18 个全角字；页头第二行别压到余额。
func TestWin2RowsFitTheWindow(t *testing.T) {
	w, id, cl, _ := pkcSetup(t, "w2_fit", "PSPKRef")
	npcs := map[string]*entity{}
	for _, fn := range []string{"PSPetTrain", "PSMMShop", "PSTower", "PSBlacksmith"} {
		npcs[fn] = psFindNPC(w, fn)
	}
	npcs["PSPKRef"], npcs["PSPKDuelist"] = pkcFindNPC(w, "PSPKRef"), pkcFindNPC(w, "PSPKDuelist") // 要在 w.Do 外面找（它们自己进 w.Do）
	hall := func(fn string) *entity { return npcs[fn] }
	type win struct {
		name string
		open func(p *entity)
	}
	check := func(name string) {
		sw := lastShopOf(cl)
		if sw == nil || !sw.Plain {
			t.Fatalf("%s 应开道具店样式的清单：%+v", name, sw)
		}
		for _, l := range strings.Split(sw.Main, "\n") {
			if len([]rune(l)) > 20 {
				t.Errorf("%s 页头说明行太长（右上角有余额）：%q", name, l)
			}
		}
		if bad := psHeadLine2TooWide(sw.Main, len(sw.Purse)); bad != "" {
			t.Errorf("%s 页头第二行会压到右边的余额：%q", name, bad)
		}
		for i, it := range sw.Items {
			if it.Image != 0 {
				t.Errorf("%s 第 %d 行不该放图", name, i+1)
			}
			total := 0
			for _, para := range strings.Split(it.Info, "\n") {
				total += len(psWrapBytes(para, 52))
			}
			if total > 4 {
				t.Errorf("%s 第 %d 行「%s」说明占 %d 行：%q", name, i+1, it.Name, total, it.Info)
			}
			if bad := psInfoLineTooWide(it.Info); bad != "" {
				t.Errorf("%s 第 %d 行「%s」说明有一行写出框了：%q", name, i+1, it.Name, bad)
			}
			label := it.Name
			if it.State != "" {
				label += "（" + it.State + "）"
			}
			if len([]rune(label)) > 22 {
				t.Errorf("%s 第 %d 行名称加状态太长：%q", name, i+1, label)
			}
			if strings.HasPrefix(it.Name, "[") || strings.Contains(it.Name, "MM") {
				t.Errorf("%s 第 %d 行名称不该有版本标签或俗称：%q", name, i+1, it.Name)
			}
			if it.Info == "" {
				t.Errorf("%s 第 %d 行「%s」没有说明", name, i+1, it.Name)
			}
		}
	}
	for _, wd := range []win{
		{"培育大师第一层", func(p *entity) { w.openPetTrainMain(p, hall("PSPetTrain")) }},
		{"培育大师第二层", func(p *entity) { p.psTrainPet = 3; w.openEssenceSkillTable(p, hall("PSPetTrain")) }},
		{"技能栏满", func(p *entity) {
			pt := p.pets.Pets[3]
			w.openSkillSlotList(p, hall("PSPetTrain"), pt, pendingSkillLearn{PetSlot: 3, SkillID: 12, Cost: psCost{Essence: 130}, Label: "T四段攻击"})
		}},
		{"玛蕾菲雅专柜", func(p *entity) { w.openEssenceMMList(p, hall("PSMMShop")) }},
		{"精华回收所", func(p *entity) { w.openPetEcoHub(p) }},
		{"PK裁判", func(p *entity) { w.psPKRefTalk(p, hall("PSPKRef")) }},
		{"PK荣誉店", func(p *entity) { w.openPKHonorShop(p, hall("PSPKRef")) }},
		{"PK榜", func(p *entity) { w.showSimulatedPKRank(p, hall("PSPKRef")) }},
		{"模拟玩家", func(p *entity) { w.psPKDuelistTalk(p, hall("PSPKDuelist")) }},
		{"试炼塔", func(p *entity) { w.openHubTower(p, hall("PSTower")) }},
		{"铁匠", func(p *entity) { w.openBlacksmithHub(p, hall("PSBlacksmith")) }},
		{"你的装备", func(p *entity) { w.openRefinePicker(p, hall("PSBlacksmith")) }},
		{"宠物装备工坊", func(p *entity) { w.openHubPetEquip(p, hall("PSBlacksmith")) }},
	} {
		for _, era := range []int{Era50, EraCleared} {
			if wd.name == "宠物装备工坊" && era < Era80 { // 8.0 前不开（铁匠第一层灰字）
				continue
			}
			w2State(w, id, func(p *entity) {
				psRichSetup(t, w, p)
				w.setEra(p, era)
				if tera := w.createAuthenticPet(353, p.char.ID, false); tera != nil {
					p.pets.Pets[3] = tera
				}
				p.pets.Pets[3].Skills[1] = 2
				cl.take()
				wd.open(p)
			})
			check(wd.name)
		}
	}
}

// 余额栏最多四种货币（荣誉、声望、点券、精华、石币按这个顺序，只列用到的）：荣誉店列荣誉，培育大师第二层列精华与石币。
func TestWin2PurseUnits(t *testing.T) {
	w, id, cl, ref := pkcSetup(t, "w2_purse", "PSPKRef")
	w2State(w, id, func(p *entity) {
		psRichSetup(t, w, p)
		w.savePKRecord(p, pkRecord{Honor: 777})
		cl.take()
		w.openPKHonorShop(p, ref)
	})
	sw := lastShopOf(cl)
	if len(sw.Purse) != 1 || sw.Purse[0].Unit != "荣誉" || sw.Purse[0].Amount != 777 {
		t.Fatalf("荣誉店余额栏只列荣誉：%+v", sw.Purse)
	}
}

// 第二批 NPC 每一层窗口逐层走一遍（探索器）：全是原版道具店样式、只准各自的 NPC 用；每一层都走到过；没有「确认就扣东西」之外的扣款由 TestPSDealExplorer 管。
func TestWin2WalkAllLayers(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	ex := &psExplorer{t: t, w: w, db: db}
	mine := map[string]bool{"PSPetTrain": true, "PSMMShop": true, "PSPetEco": true, "PSPKRef": true, "PSPKDuelist": true, "PSTower": true, "PSBlacksmith": true}
	type node struct {
		root psExRoot
		path []psExStep
	}
	var queue []node
	for _, r := range psExploreRoots(w) {
		if r.npc != nil && mine[r.npc.npc.Function] || r.name == "宠物经济中心(/ps_petbox)" {
			queue = append(queue, node{root: r})
		}
	}
	if len(queue) != 8 {
		t.Fatalf("应从 7 位 NPC 加随身的回收所走起，实际 %d 个入口", len(queue))
	}
	okKind := func(root psExRoot, win *npcWindow) bool {
		if win.kind != "shop" {
			return false
		}
		if win.seq == psSeqDealPick || win.seq == psSeqConfirmDeal || win.seq == psSeqPlainNote {
			return true
		}
		fn, ok := pswin2Seqs[win.seq]
		return ok && (root.npc == nil && fn == "PSPetEco" || root.npc != nil && root.npc.npc.Function == fn)
	}
	seen := map[int]bool{}
	visited := map[string]bool{}
	for len(queue) > 0 && ex.count < 3000 {
		nd := queue[0]
		queue = queue[1:]
		id := ex.fresh(nd.root, nd.path)
		if id == 0 {
			continue
		}
		win := ex.window(id)
		if win == nil {
			continue
		}
		if !okKind(nd.root, win) {
			t.Errorf("%s → %v：窗口不是第二批的道具店样式窗口：kind=%q seq=%d", nd.root.name, nd.path, win.kind, win.seq)
		}
		seen[win.seq] = true
		if !psIsMenu(win) {
			continue
		}
		key := fmt.Sprintf("%s|%d|%s", nd.root.name, win.seq, psWinKey(win))
		if visited[key] {
			continue
		}
		visited[key] = true
		for _, act := range psMenuActs(win) {
			id2 := ex.fresh(nd.root, nd.path)
			if id2 == 0 {
				continue
			}
			ex.reply(id2, act)
			got := ex.window(id2)
			if got == nil {
				continue
			}
			if !okKind(nd.root, got) {
				t.Errorf("%s → %v 之后出现了别的窗口：kind=%q seq=%d", nd.root.name, append(append([]psExStep(nil), nd.path...), act), got.kind, got.seq)
			}
			if psIsMenu(got) && got.seq != psSeqDealPick {
				queue = append(queue, node{root: nd.root, path: append(append([]psExStep(nil), nd.path...), act)})
			}
		}
	}
	t.Logf("共走了 %d 个角色、%d 份清单", ex.count, len(visited))
	for seq, fn := range pswin2Seqs {
		if seq == psSeqWildTalk { // 偶遇玩家散在练级点，另有 TestWin2WildPlayer 走
			continue
		}
		if seq == psSeqSkillSlot { // 技能栏满才有，另有 TestPSDealSkillReplace 走
			continue
		}
		if !seen[seq] {
			t.Errorf("总测试没有走到窗口 %d（%s）", seq, fn)
		}
	}
}

// 练级点偶遇的模拟玩家：两行（友好寒暄、1v1 切磋热身）都免费；寒暄得一块肉；切磋先出确认窗，否不开战、是才开战、冷却中说明窗。
func TestWin2WildPlayer(t *testing.T) {
	w, id, cl := psHallSetup(t, "w2_wild")
	var n *entity
	w.Do(func() {
		for _, fl := range w.floors {
			for _, o := range fl {
				if o.npc != nil && o.npc.Function == "PSWildPlayer" && (n == nil || o.id < n.id) {
					n = o
				}
			}
		}
	})
	if n == nil {
		t.Fatal("没有偶遇玩家")
	}
	w2State(w, id, func(p *entity) {
		p.char.Level, p.char.Trans = 140, 5
		w.setEra(p, EraCleared)
		w.placeOnFloor(p, n.floor, n.x, n.y+1, 0)
		cl.take()
		w.psWildTalk(p, n)
	})
	sw := w2Next(t, cl, psSeqWildTalk, "buy")
	if !sw.Plain || !sw.SellOnly || len(sw.Items) != 2 || len(sw.Items[0].Costs) != 0 || len(sw.Items[1].Costs) != 0 || sw.Title != n.name {
		t.Fatalf("偶遇玩家应是 2 行免费的清单：%+v", sw)
	}
	meat := func(p *entity) int {
		c := 0
		for _, it := range p.inv {
			if it != nil && it.ID == 1239 {
				c++
			}
		}
		return c
	}
	var m0 int
	w2State(w, id, func(p *entity) { m0 = meat(p) })
	w2Click(w, id, sw, 1)
	sw = w2Next(t, cl, psSeqWildTalk, "buy")
	w2State(w, id, func(p *entity) {
		if meat(p) != m0+1 {
			t.Fatalf("友好寒暄应得一块最棒的肉：%d→%d", m0, meat(p))
		}
	})
	w2Click(w, id, sw, 2)
	ask := w2Next(t, cl, psSeqConfirmDeal, "ask")
	if !strings.Contains(ask.Main, "确定要和「"+n.name+"」切磋热身吗？") || !strings.Contains(ask.Main, "点券") {
		t.Fatalf("切磋确认窗：%q", ask.Main)
	}
	w2Ans(w, id, ask, false)
	sw = w2Next(t, cl, psSeqWildTalk, "buy")
	w2State(w, id, func(p *entity) {
		if p.fight != nil {
			t.Fatal("按否不该开战")
		}
	})
	w2Click(w, id, sw, 2)
	ask = w2Next(t, cl, psSeqConfirmDeal, "ask")
	w2Ans(w, id, ask, true)
	w2State(w, id, func(p *entity) {
		if p.fight == nil {
			t.Fatal("确认后应开战")
		}
	})
}

// psAsciiPx 客户端 14 号字（ui.ts 的 measure）里每个半角 ASCII（32..126）的实际像素宽，2026-11-28 在 Chrome 里逐个量的。
// 数字 8.4、大写 9～13、小写 7～8，比「半角 = 7 像素」宽，所以光数半角字数会低估数字、英文多的行。
var psAsciiPx = [95]float64{4.7, 4.7, 6, 8.4, 8.4, 13.6, 10.2, 3.4, 4.7, 4.7, 7.1, 8.5, 3.7, 8.5, 3.7, 7, 8.4, 5.6, 8.4, 8.4, 8.4, 8.4, 8.4, 7.7, 8.4, 8.4, 3.7, 3.7, 8.5, 8.5, 8.5, 7.5,
	12, 9.2, 9.5, 10.2, 9.9, 8.9, 8.1, 10.5, 10.1, 3.3, 7.2, 9.7, 8.2, 12.3, 10.1, 10.7, 9, 10.7, 9.5, 8.8, 8.7, 10, 8.9, 13, 8.9, 9.3, 8.7, 4.7, 7, 4.7, 7.3, 7,
	4.7, 7.8, 8.2, 7.7, 8.2, 7.8, 5.2, 8.3, 7.8, 3.6, 3.7, 7.4, 3.3, 12, 7.8, 8.2, 8.2, 8.2, 5.1, 7.1, 5, 7.8, 6.7, 10.6, 7.1, 6.9, 6.8, 4.7, 2.7, 4.7, 7}

// psPx 一行字在客户端 14 号字下的像素宽：全角（中文、全角标点、箭头）一律 14，半角 ASCII 查 psAsciiPx，
// 「·」7、「×」8.5（这两个不是 14）。
func psPx(s string) float64 {
	n := 0.0
	for _, r := range s {
		switch {
		case r >= 32 && r <= 126:
			n += psAsciiPx[r-32]
		case r == '·':
			n += 7
		case r == '×':
			n += 8.5
		default:
			n += 14
		}
	}
	return n
}

// 页头说明在窗口里从左边 19.4 像素起写；右上角余额：一两行从 244 像素起，三四行（排成两列，字号 12）从 226 像素起。
// 第二行写到余额的位置就叠上去了（2026-11-28 回收所的截图里叠过）。再留 10 像素的空隙：一两行 214 像素（15 个全角字多一点）、
// 三四行 196 像素（14 个全角字）。2026-11-28 实机复查：原来数「半角字 30 / 28 个」，全角字为主时与这两个数一致，
// 数字、英文多的行会低估（数字 8.4 像素，不是 7），所以改成按像素量。
const (
	psHeadPxPurse12 = 214.0
	psHeadPxPurse34 = 196.0
	// 说明区每行从窗口左边 27 像素起写，右边框内缘约在 414：写到 380 像素以内留出余地。
	psInfoPxMax = 380.0
)

// psHeadLine2TooWide 页头说明的第二行与右上角的余额在同一行上（见上面的常量）。
// 回传超宽的那一行，没有就回空字串。
func psHeadLine2TooWide(msg string, purse int) string {
	var lines []string
	for _, l := range strings.Split(msg, "\n") {
		lines = append(lines, psWrapBytes(l, 44)...) // 客户端每行 44 个半角字自动折行，折下来的也算第二行
	}
	if len(lines) < 2 || purse == 0 {
		return ""
	}
	limit := psHeadPxPurse12
	if purse > 2 {
		limit = psHeadPxPurse34
	}
	if psPx(lines[1]) > limit {
		return lines[1]
	}
	return ""
}

// psInfoLineTooWide 说明区（滑鼠停着时下面最多 4 行、每行 52 个半角字折行）里写出框的那一行；没有就回空字串。
// 折行是按字节数折的，数字、英文多的行会比全角行宽，要按像素再量一次。
func psInfoLineTooWide(info string) string {
	for _, para := range strings.Split(info, "\n") {
		for _, l := range psWrapBytes(para, 52) {
			if psPx(l) > psInfoPxMax {
				return l
			}
		}
	}
	return ""
}

// 培育大师的普通技能（用户 2026-11-30 定）：原版各村宠物技能店卖过的全部技能加渔村饲育员补卖的，一共 31 个；收石币、任何宠物都能学。
func TestTrainCommonSkills(t *testing.T) {
	w, id, cl := psHallSetup(t, "train_common")
	train := psFindNPC(w, "PSPetTrain")
	// 清单 = 所有宠物技能店 NPC 的 pet_skill 并上 psPetShopExtraSkills
	want := map[int]bool{}
	for _, ex := range psPetShopExtraSkills {
		want[ex.SkillID] = true
	}
	w.Do(func() {
		for _, objs := range w.floors {
			for _, o := range objs {
				if o.npc == nil || o.npc.Function != "PetSkillShop" {
					continue
				}
				list, _ := data.ArgField(o.npc.Arg, "pet_skill")
				for _, s := range strings.Split(list, ",") {
					if strings.TrimSpace(s) != "" && w.game.Battle.Skills[data.Atoi(s)] != nil {
						want[data.Atoi(s)] = true
					}
				}
			}
		}
	})
	if len(want) != 31 || len(psTrainCommonIDs) != 31 {
		t.Fatalf("原版村店卖的加补卖的应是 31 个：%d，清单 %d", len(want), len(psTrainCommonIDs))
	}
	for _, sid := range psTrainCommonIDs {
		if !want[sid] {
			t.Errorf("技能 %d 不在任何一家宠物技能店的清单里", sid)
		}
		if _, special := psEssenceSkillOffer(sid); special {
			t.Errorf("技能 %d 是限定技，不该进普通技能", sid)
		}
	}
	var mm *Pet
	var g0, e0, price int
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p)
		// 价钱：渔村饲育员补卖的照它的价，其余照技能表原价；和渔村饲育员卖的一样
		offers := w.psTrainCommonSkills()
		for _, of := range offers {
			wantP := w.game.Battle.Skills[of.SkillID].Price
			for _, ex := range psPetShopExtraSkills {
				if ex.SkillID == of.SkillID {
					wantP = ex.Price
				}
			}
			if of.Price != wantP {
				t.Errorf("%s 应是 %d 石币：%d", of.Label, wantP, of.Price)
			}
		}
		// 玛蕾菲雅也能学：放在第 1 格、技能栏留空位
		mm = w.createAuthenticPet(psEssenceMMEnemy, p.char.ID, false)
		p.pets.Pets[0] = mm
		for i := range mm.Skills {
			mm.Skills[i] = -1
		}
		mm.Skills[0] = 1
		g0, e0 = p.char.Gold, w.getEssence(p)
		w.placeOnFloor(p, psHallFloor, train.x, train.y+1, 0)
		cl.take()
		w.psTalk(p, train)
	})
	main := w2Next(t, cl, psSeqTrainMain, "buy")
	w2Click(w, id, main, 1)
	sub := w2Next(t, cl, psSeqEssenceSkill, "buy")
	k := w2Row(t, sub, "三段攻击")
	w.Do(func() { price = w.game.Battle.Skills[11].Price })
	if it := sub.Items[k-1]; w2Cost(it, "石币") != price || w2Cost(it, "精华") != 0 || it.Sealed {
		t.Fatalf("三段攻击一行只写石币 %d：%+v", price, it)
	}
	w2Click(w, id, sub, k)
	ask := w2Next(t, cl, psSeqConfirmDeal, "ask")
	if !strings.Contains(ask.Main, "学【三段攻击】") || strings.Contains(ask.Main, "精华") {
		t.Errorf("确认窗只该提石币：%q", ask.Main)
	}
	w2Ans(w, id, ask, true)
	sub = w2Next(t, cl, psSeqEssenceSkill, "buy")
	w.Do(func() {
		p := w.players[id]
		if !psSkillLearned(mm, 11) || p.char.Gold != g0-price || w.getEssence(p) != e0 {
			t.Fatalf("玛蕾菲雅应学会三段攻击、只扣 %d 石币：石币 %d→%d 精华 %d→%d", price, g0, p.char.Gold, e0, w.getEssence(p))
		}
	})
	if it := sub.Items[w2Row(t, sub, "三段攻击")-1]; !it.Sealed || it.State != "已学会" {
		t.Errorf("学会后那一行灰掉写已学会：%+v", it)
	}
}
