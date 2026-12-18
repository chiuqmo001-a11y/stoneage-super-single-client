package world

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 2026-11-28 用户定：大厅清单（原版道具店样式）名称栏只写东西本身的名字，详细放进说明区，说明区第一行统一是版本行。
// 这里长期守着：本单范围内每一行的说明区第一行是版本行、名称里没有括号补充、宠物行不写资质 / 成长 / 石币、没有手续费句子、版面放得下。

var psVerLineRe = regexp.MustCompile(`^版本 (2\.5|3\.0-4\.0|5\.0|6\.0|7\.0|8\.0|8\.0 通关)，(已达到|未达到)。$`)

type listWin struct {
	name string
	fn   string // NPC 的 Function；空 = 随身窗口
	open func(p, n *entity)
	pets func(sw *proto.ShopWindow) int // 前几行是宠物 / 蛋 / 专柜宠（说明不能写资质、成长、石币）；nil = 没有
}

func hallListWins(w *World) []listWin {
	var wins []listWin
	for _, m := range psQuestMerchants {
		wins = append(wins, listWin{name: "任务行商 " + m.Name, fn: m.FnName, open: func(p, n *entity) { w.psTalk(p, n) }})
	}
	wins = append(wins,
		listWin{name: "初级军需官", fn: "PSBasicShop", open: func(p, n *entity) { w.openBasicMain(p, n) }},
		listWin{name: "素材行商第一层", fn: "PSMatShop", open: func(p, n *entity) { w.openMatShopMain(p, n) }},
		listWin{name: "PK军需官", fn: "PSPKShop", open: func(p, n *entity) { w.openPKShopMain(p, n) }},
		listWin{name: "中级点券商城", fn: "PSMidShop", open: func(p, n *entity) { w.openMidMain(p, n) }},
		listWin{name: "高级点券商城", fn: "PSExchange", open: func(p, n *entity) { w.openTableAExchangeMain(p, n) },
			pets: func(sw *proto.ShopWindow) int { // 宠物与蛋四节；第五节是觉醒（要写交什么宠物的条件，可以写成长）
				k := 0
				for _, s := range sw.Sections[:4] {
					k += s.Count
				}
				return k
			}},
		listWin{name: "骑乘资格", fn: "PSMidShop", open: func(p, n *entity) { w.openRideCertV2Menu(p, n) }},
		listWin{name: "声望点券", open: func(p, n *entity) { w.openFameVoucherExchange(p, nil) }},
		listWin{name: "玛蕾菲雅专柜", fn: "PSMMShop", open: func(p, n *entity) { w.openEssenceMMList(p, n) }, pets: func(sw *proto.ShopWindow) int { return len(sw.Items) }},
		listWin{name: "PK荣誉店", fn: "PSMidShop", open: func(p, n *entity) { w.openPKHonorShop(p, n) }},
		listWin{name: "宠物装备工坊", fn: "PSMidShop", open: func(p, n *entity) { w.openHubPetEquip(p, n) }},
	)
	for gi := range allMatGroups() {
		wins = append(wins, listWin{name: fmt.Sprintf("素材第二层 #%d", gi+1), fn: "PSMatShop", open: func(p, n *entity) { w.openMatShopGroupShop(p, n, gi) }})
	}
	return wins
}

func TestHallListsStyle(t *testing.T) {
	w, id, cl := psHallSetup(t, "list_style")
	for _, wd := range hallListWins(w) {
		for _, era := range []int{Era25, EraCleared} {
			var n *entity
			if wd.fn != "" {
				n = psFindNPC(w, wd.fn)
				if wd.fn == "PSPKShop" {
					w.Do(func() {
						for _, o := range w.floors[psPKFloor] {
							if o.npc != nil && o.npc.Function == "PSPKShop" {
								n = o
							}
						}
					})
				}
			}
			w.Do(func() {
				p := w.players[id]
				psRichSetup(t, w, p)
				w.setEra(p, era)
				if n != nil {
					w.placeOnFloor(p, n.floor, n.x, n.y+1, 0)
				}
				cl.take()
				wd.open(p, n)
			})
			sw := lastShopOf(cl)
			if sw == nil {
				if era == Era25 && (strings.HasPrefix(wd.name, "任务行商") || strings.HasPrefix(wd.name, "素材第二层") || wd.name == "宠物装备工坊") {
					continue // 版本没到的行商 / 素材分组 / 工坊不开窗（这些窗口开不出来就没有行可看）
				}
				t.Errorf("%s（纪元 %d）没有开窗口", wd.name, era)
				continue
			}
			petRows := 0
			if wd.pets != nil {
				petRows = wd.pets(sw)
			}
			for i, it := range sw.Items {
				at := fmt.Sprintf("%s 第 %d 行「%s」（纪元 %d）", wd.name, i+1, it.Name, era)
				first, _, _ := strings.Cut(it.Info, "\n")
				if !psVerLineRe.MatchString(first) {
					t.Errorf("%s：说明区第一行应是版本行：%q", at, it.Info)
				}
				if strings.ContainsAny(it.Name, "(（)）[]") {
					t.Errorf("%s：名称里不能有括号补充", at)
				}
				if it.State != "" {
					t.Errorf("%s：名称后不再写状态字（%s）", at, it.State)
				}
				if strings.Contains(it.Info, "手续费") {
					t.Errorf("%s：说明区不写手续费：%q", at, it.Info)
				}
				if i < petRows {
					for _, bad := range []string{"资质", "成长", "石币"} {
						if strings.Contains(it.Info, bad) {
							t.Errorf("%s：宠物行说明不能写「%s」：%q", at, bad, it.Info)
						}
					}
				}
				if it.Sealed && strings.HasSuffix(first, "已达到。") && strings.Count(it.Info, "\n") < 1 {
					t.Errorf("%s：版本已达到却灰掉，第二行要写原因：%q", at, it.Info)
				}
				total := 0
				for _, para := range strings.Split(it.Info, "\n") {
					total += len(psWrapBytes(para, 52))
				}
				if total > 4 {
					t.Errorf("%s：说明占 %d 行，说明区只放得下 4 行：%q", at, total, it.Info)
				}
				if bad := psInfoLineTooWide(it.Info); bad != "" {
					t.Errorf("%s：说明有一行写出框了：%q", at, bad)
				}
			}
		}
	}
}

// 灰行的版本行要对：版本没到写「未达到」，到了写「已达到」。
func TestHallListsVersionLineFollowsEra(t *testing.T) {
	w, id, cl := psHallSetup(t, "list_ver")
	mid := psFindNPC(w, "PSMidShop")
	for _, c := range []struct {
		era  int
		line string
	}{{Era25, "版本 3.0-4.0，未达到。"}, {Era40, "版本 3.0-4.0，已达到。"}} {
		w.Do(func() {
			p := w.players[id]
			psRichSetup(t, w, p)
			w.setEra(p, c.era)
			w.placeOnFloor(p, psHallFloor, mid.x, mid.y+1, 0)
			cl.take()
			w.openMidMain(p, mid)
		})
		sw := lastShopOf(cl)
		found := false
		for _, it := range sw.Items {
			if it.Name == "战士枪" {
				found = true
				if first, _, _ := strings.Cut(it.Info, "\n"); first != c.line || it.Sealed != (c.era == Era25) {
					t.Errorf("纪元 %d 战士枪：应是 %q 且灰掉 = %v：%+v", c.era, c.line, c.era == Era25, it)
				}
				if !strings.Contains(it.Info, "攻击 +64") || !strings.Contains(it.Info, "敏捷 -13") {
					t.Errorf("装备的具体数据从道具资料算出来（攻击、敏捷）：%q", it.Info)
				}
			}
		}
		if !found {
			t.Fatal("中级点券商城没有战士枪")
		}
	}
}

// 任务行商：贝壳、三颗遇敌石、玛蕾菲雅喜欢的项链都是免费（0 声望，什么都不扣），排在指定位置；项链和任务里拿到的一模一样。
func TestQuestMerchantFreeRows(t *testing.T) {
	w, id, cl := psHallSetup(t, "list_free")
	open := func(fn string) (*entity, *proto.ShopWindow) {
		n := psFindNPC(w, fn)
		w.Do(func() {
			p := w.players[id]
			psRichSetup(t, w, p)
			w.setEra(p, Era25)
			w.placeOnFloor(p, psHallFloor, n.x, n.y+1, 0)
			cl.take()
			w.psTalk(p, n)
		})
		sw := lastShopOf(cl)
		if sw == nil || !sw.Plain {
			t.Fatalf("%s 应开清单：%+v", fn, sw)
		}
		return n, sw
	}
	// 1.82-2.0 行商：贝壳、岳、涛、岚、其余照旧
	n, sw := open("PSQuestShop182")
	wantFirst := []struct {
		name string
		item int
	}{{"不可思议的贝壳", 2414}, {"岳之遇敌石", 29920}, {"涛之遇敌石", 29921}, {"岚之遇敌石", 29922}}
	for i, wf := range wantFirst {
		if sw.Items[i].Name != wf.name || len(sw.Items[i].Costs) != 0 {
			t.Fatalf("第 %d 行应是免费的「%s」：%+v", i+1, wf.name, sw.Items[i])
		}
		for j, of := range psQuestMerchants[0].Offers[:4] {
			if j == i && (of.CostFame != 0 || of.Items[0] != wf.item) {
				t.Errorf("货单第 %d 项应是 0 声望的 %d：%+v", j+1, wf.item, of)
			}
		}
	}
	if sw.Items[4].Name != "仙尼亚的花" || len(sw.Items[4].Costs) != 1 || sw.Items[4].Costs[0].Amount != 10 {
		t.Errorf("免费的四行后面照旧：%+v", sw.Items[4])
	}
	for i, wf := range wantFirst {
		var g0, f0, v0, e0 int
		w.Do(func() {
			p := w.players[id]
			g0, f0, v0, e0 = p.char.Gold, p.char.Fame, w.getVouchers(p), w.getEssence(p)
		})
		cl.take()
		w.NpcWindowReply(id, n.id, sw.Seq, 0, fmt.Sprintf("%d|1", i+1))
		w.Do(func() {
			p := w.players[id]
			if p.char.Gold != g0 || p.char.Fame != f0 || w.getVouchers(p) != v0 || w.getEssence(p) != e0 {
				t.Errorf("「%s」免费：什么都不能扣", wf.name)
			}
			if w.countItem(p, wf.item) != 1 {
				t.Errorf("「%s」应进背包", wf.name)
			}
		})
	}
	// 2.5 行商：项链排第一
	n, sw = open("PSQuestShop25")
	if sw.Items[0].Name != "玛蕾菲雅喜欢的项链" || len(sw.Items[0].Costs) != 0 || strings.Contains(sw.Items[0].Name, "MM") {
		t.Fatalf("2.5 行商第一行应是免费的「玛蕾菲雅喜欢的项链」：%+v", sw.Items[0])
	}
	if of := psQuestMerchants[1].Offers[0]; of.CostFame != 0 || len(of.Items) != 1 || of.Items[0] != 19624 {
		t.Fatalf("货单第一项应是 0 声望的 19624：%+v", of)
	}
	if sw.Items[1].Name != "豪华船生鱼片" {
		t.Errorf("项链后面照旧：%+v", sw.Items[1])
	}
	var g0, f0 int
	w.Do(func() { p := w.players[id]; g0, f0 = p.char.Gold, p.char.Fame })
	w.NpcWindowReply(id, n.id, sw.Seq, 0, "1|1")
	inv := -1
	w.Do(func() {
		p := w.players[id]
		if p.char.Gold != g0 || p.char.Fame != f0 {
			t.Errorf("项链免费：不扣石币、声望")
		}
		for i := data.EquipSlots; i < data.ItemSlots; i++ {
			if p.inv[i] != nil && p.inv[i].ID == 19624 {
				inv = i
				// 和任务里拿到的一模一样：不被改写成「任务专用(不可卖店)」
				ref := w.newItem(w.game.Items[19624])
				if it := p.inv[i]; it.Arg != ref.Arg || it.Memo != ref.Memo || it.Name != ref.Name {
					t.Errorf("项链应和任务给的一模一样（Arg %q Memo %q），得到 Arg %q Memo %q", ref.Arg, ref.Memo, it.Arg, it.Memo)
				}
			}
		}
	})
	if inv < 0 {
		t.Fatal("项链没进背包")
	}
	// 能照常对玛蕾菲雅溜宠
	pet := enemyPet(t, w, 1479, 10, int64(id))
	slot := -1
	w.Do(func() { slot = w.addPet(w.players[id], pet) })
	cl.take()
	w.ItemUse(id, inv, slot+1)
	w.Do(func() {
		p := w.players[id]
		if o := w.followPetOf(p); o == nil || o.ground.pet != pet || p.pets.Pets[slot] != nil {
			t.Errorf("从行商拿的项链应能让玛蕾菲雅跟着走：%v", o)
		}
		if p.inv[inv] == nil {
			t.Errorf("项链不会用掉")
		}
	})
}

// 合成首饰的抗性说明以道具资料为准（用户 2026-11-28 定）：说明区写的抗性种类要在道具资料的原说明里找得到。
func TestPSItemNotesFollowItemData(t *testing.T) {
	_, _, g := setup(t)
	for _, id := range []int{11125, 11129, 18306, 18307, 18309, 1333, 18356, 18358} {
		def := g.Items[id]
		if def == nil {
			t.Fatalf("道具 %d 资料不存在", id)
		}
		note := psItemNotes[id]
		if note == "" {
			t.Errorf("道具 %d（%s）没有说明", id, def.Name)
			continue
		}
		for _, kind := range []string{"毒", "睡眠", "石化", "混乱", "酒醉"} {
			if strings.Contains(note, kind) != strings.Contains(def.Memo, kind) {
				t.Errorf("道具 %d（%s）说明写「%s」，资料写「%s」：对「%s」的说法不一致", id, def.Name, note, strings.Join(strings.Fields(def.Memo), " "), kind)
			}
		}
	}
}
