package world

import (
	"fmt"
	"strings"
	"testing"

	"sa/server/internal/proto"
)

// pspointshop_test.go：2026-11-28 点券商城（中级、高级）、声望↔点券、合成素材行商第一层、骑乘资格统一成原版道具店样式（《原版样式窗口做法》）。
// 清单每行 名称｜货币单位｜价钱，说明收进滑鼠停着时下面的说明区；要交宠物的先挑「你的宠物」再确认；确认窗「确定要……吗？是 / 否」写清楚交出 / 花费 / 得到 / 能不能撤回。

// dealDrive 点完一行之后把后面的窗口走完：「你的宠物」清单选第一只合格的；确认窗回「是」（yes = false 回「否」）；说明窗回「0」。
// 回传走过的窗口（最后一个是结果）；picked 是挑过宠物清单的次数。
func dealDrive(t *testing.T, w *World, id int, cl *fakeClient, yes bool) (wins []*proto.ShopWindow, picked int) {
	t.Helper()
	for range 8 {
		var sw *proto.ShopWindow
		for _, m := range cl.take() {
			if s, ok := m.(*proto.ShopWindow); ok {
				sw = s
			}
		}
		if sw == nil {
			return
		}
		wins = append(wins, sw)
		switch {
		case sw.Seq == psSeqDealPick:
			picked++
			first := 0
			for i, it := range sw.Items {
				if !it.Sealed {
					first = i + 1
					break
				}
			}
			if first == 0 {
				t.Fatalf("「你的宠物」清单里没有能选的：%+v", sw.Items)
			}
			w.NpcWindowReply(id, sw.ID, sw.Seq, 0, fmt.Sprintf("%d|1", first))
		case sw.Mode == "ask":
			ans := "0"
			if yes {
				ans = "1"
			}
			w.NpcWindowReply(id, sw.ID, sw.Seq, 0, ans)
			return append(wins, lastShopOf(cl)), picked
		case sw.Mode == "note":
			return
		default:
			return
		}
	}
	t.Fatal("后面的窗口走不完")
	return
}

func lastShopOf(cl *fakeClient) *proto.ShopWindow {
	var out *proto.ShopWindow
	for _, m := range cl.take() {
		if s, ok := m.(*proto.ShopWindow); ok {
			out = s
		}
	}
	return out
}

// 点券商城、声望↔点券里每一个要确认的行：清单上写的价钱（点券、精华、声望、石币含手续费）就是实际扣的，
// 得到的也对（宠物栏 +1、蛋进背包、骑乘证学会、洗点归零、声望 ↔ 点券照 10% 税）。
func TestPointShopDealsChargeWhatTheyShow(t *testing.T) {
	w, id, cl := psHallSetup(t, "pts_charge")
	type window struct {
		name  string
		fn    string // 空 = 随身窗口
		open  func(p, n *entity)
		check func(p *entity, it proto.ShopItem, before psSnap, sec string) // 额外核对得到的东西
	}
	var wins []window
	wins = append(wins,
		window{"中级点券商城", "PSMidShop", func(p, n *entity) { w.psTalk(p, n) }, nil},
		window{"高级点券商城", "PSExchange", func(p, n *entity) { w.psTalk(p, n) }, nil},
		window{"声望↔点券", "", func(p, n *entity) { w.openFameVoucherExchange(p, nil) }, nil},
	)
	executed := map[string]int{}
	for _, wd := range wins {
		var n *entity
		if wd.fn != "" {
			n = psFindNPC(w, wd.fn)
		}
		setup := func() {
			w.Do(func() {
				p := w.players[id]
				psRichSetup(t, w, p)
				if n != nil {
					w.placeOnFloor(p, psHallFloor, n.x, n.y+1, 0)
				}
				p.psPending, p.psLastWin, p.window = nil, nil, nil
				cl.take()
				wd.open(p, n)
			})
		}
		setup()
		sw := lastShopOf(cl)
		if sw == nil || !sw.Plain || len(sw.Items) == 0 {
			t.Fatalf("%s 应开原版道具店样式的清单：%+v", wd.name, sw)
		}
		listSeq, rows := sw.Seq, append([]proto.ShopItem(nil), sw.Items...)
		for i, it := range rows {
			if it.Act != psActDeal || it.Sealed {
				continue
			}
			setup()
			var before psSnap
			var pets0 int
			w.Do(func() {
				p := w.players[id]
				before = psTakeSnap(w, p)
				for _, pt := range p.pets.Pets {
					if pt != nil {
						pets0++
					}
				}
				cl.take()
			})
			npcID := 0
			if n != nil {
				npcID = n.id
			}
			w.NpcWindowReply(id, npcID, listSeq, 0, fmt.Sprintf("%d|1", i+1))
			seen, _ := dealDrive(t, w, id, cl, true)
			if len(seen) == 0 {
				t.Errorf("%s 第 %d 行「%s」点了什么窗口都没出", wd.name, i+1, it.Name)
				continue
			}
			var ask *proto.ShopWindow
			for _, s := range seen {
				if s.Mode == "ask" {
					ask = s
				}
			}
			if ask == nil { // 做不了（例如没有对的宠物）：只能是说明窗，而且什么都没扣
				if seen[len(seen)-1].Mode != "note" {
					t.Errorf("%s 第 %d 行「%s」既没有确认窗也没有说明窗：%+v", wd.name, i+1, it.Name, seen[len(seen)-1])
				}
				w.Do(func() {
					if lost := psLost(before, psTakeSnap(w, w.players[id])); len(lost) > 0 {
						t.Errorf("%s 第 %d 行「%s」做不了却扣了东西：%v", wd.name, i+1, it.Name, lost)
					}
				})
				continue
			}
			if !strings.HasPrefix(ask.Main, "确定要") || !strings.Contains(ask.Main, "吗？") || !strings.Contains(ask.Main, "撤回") {
				t.Errorf("%s 第 %d 行确认窗要「确定要……吗？」并写能不能撤回：%q", wd.name, i+1, ask.Main)
			}
			executed[wd.name]++
			w.Do(func() {
				p := w.players[id]
				after := psTakeSnap(w, p)
				want := map[string]int{}
				for _, c := range it.Costs {
					want[c.Unit] = c.Amount
				}
				got := map[string]int{"石币": before.gold - after.gold, "点券": before.v - after.v, "精华": before.e - after.e, "声望": before.fame - after.fame}
				for unit, g := range got {
					// 声望 ↔ 点券的「得到」另核对；这里只看付出（点券换声望的点券、声望换点券的声望都在 Costs 里）
					if g < 0 && wd.name == "声望↔点券" {
						continue
					}
					if g != want[unit] {
						t.Errorf("%s 第 %d 行「%s」清单写 %s %d，实际扣 %d（确认窗：%q）", wd.name, i+1, it.Name, unit, want[unit], g, ask.Main)
					}
				}
				pets1 := 0
				for _, pt := range p.pets.Pets {
					if pt != nil {
						pets1++
					}
				}
				switch {
				case strings.HasSuffix(it.Name, "骑乘证"):
					if pets1 != pets0-1 {
						t.Errorf("%s「%s」应交出 1 只宠物：%d→%d", wd.name, it.Name, pets0, pets1)
					}
				case strings.HasSuffix(it.Name, "蛋"):
					if pets1 != pets0 {
						t.Errorf("%s「%s」买蛋不该动宠物栏：%d→%d", wd.name, it.Name, pets0, pets1)
					}
					n0, n1 := 0, 0
					for _, c := range before.items {
						n0 += c
					}
					for _, c := range after.items {
						n1 += c
					}
					if n1 != n0+1 {
						t.Errorf("%s「%s」应得到 1 颗蛋放进背包：%d→%d", wd.name, it.Name, n0, n1)
					}
				case it.Name == "四维洗点重置":
					if p.char.Vital+p.char.Str+p.char.Tgh+p.char.Dex != 0 {
						t.Errorf("洗点后体腕耐敏应归零")
					}
				case it.Name == perfectName:
					got := false
					for _, bi := range p.inv {
						got = got || bi != nil && bi.ID == perfectItem
					}
					if !got {
						t.Errorf("极品人卡买完应在背包里")
					}
				case strings.HasPrefix(it.Name, "换 ") && strings.HasSuffix(it.Name, "点券"):
					var gain int
					fmt.Sscanf(strings.TrimSuffix(strings.TrimPrefix(it.Name, "换 "), " 点券"), "%d", &gain)
					if after.v-before.v != gain {
						t.Errorf("「%s」应得 %d 点券，实际 %d", it.Name, gain, after.v-before.v)
					}
				case strings.HasPrefix(it.Name, "换 ") && strings.HasSuffix(it.Name, "声望"):
					var gain int
					fmt.Sscanf(strings.ReplaceAll(strings.TrimSuffix(strings.TrimPrefix(it.Name, "换 "), " 声望"), ",", ""), "%d", &gain)
					if after.fame-before.fame != gain {
						t.Errorf("「%s」应得 %d 声望，实际 %d", it.Name, gain, after.fame-before.fame)
					}
				default: // 买宠物
					if pets1 != pets0+1 && it.Name != "帖伊诺斯觉醒" {
						t.Errorf("%s「%s」应得到 1 只宠物：%d→%d", wd.name, it.Name, pets0, pets1)
					}
				}
			})
		}
	}
	// 至少走到这些：中级（骑乘证 1 种有本体 + 洗点 + 极品人卡）、高级（宠物 17、蛋 8、帖伊诺斯觉醒）、声望↔点券 4
	for name, min := range map[string]int{"中级点券商城": 3, "高级点券商城": 17 + 8 + 1, "声望↔点券": 4} {
		if executed[name] < min {
			t.Errorf("%s 走到成交的行太少：%d 行（至少 %d）", name, executed[name], min)
		}
	}
	t.Logf("成交核对：%v", executed)
}

// 要交宠物的兑换：骑乘证。点一行 →（符合的有好几只）「你的宠物」清单：全部宠物都列出，不合格的灰掉、名称后括号写原因、说明区写完整原因，点不动；
// 选一只 → 确认窗写清楚交出什么、得到什么、不收钱、不能撤回；「否」回清单、什么都没动；「是」才交出并学会；没有合格的宠物 → 说明窗，按「是」回清单。
func TestPointShopRideCertPickAndAsk(t *testing.T) {
	w, id, cl := psHallSetup(t, "pts_ride")
	mid := psFindNPC(w, "PSMidShop")
	var zd = func(p *entity, lv, trans int) *Pet {
		pt := w.createAuthenticPet(351, p.char.ID, false) // 左迪洛斯
		pt.Level, pt.Trans, pt.GetLevel = lv, trans, 1
		return pt
	}
	rideIdx := 0 // 左迪洛斯证在清单里的位置
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p)
		w.placeOnFloor(p, psHallFloor, mid.x, mid.y+1, 0)
		// #1 出战的 1转140 左迪洛斯（不能交）、#2 没转生的 Lv140（不合格）、#3 1转140（合格）、#4 1转140（合格）
		p.pets.Pets = [PetSlots]*Pet{zd(p, 140, 1), zd(p, 140, 0), zd(p, 140, 1), zd(p, 140, 1), nil}
		p.pets.Battle, p.pets.Ride = 0, -1
		w.petsChanged(p)
		w.psTalk(p, mid)
	})
	sw := lastShopOf(cl)
	ridesAt := secStart(sw, len(psQuestEquipTiers))
	for i, r := range psAllRideCertsV2 {
		if r.ReqTempNo == 302 {
			rideIdx = ridesAt + i
		}
	}
	if rideIdx == 0 {
		t.Fatal("清单里没有左迪洛斯骑乘证")
	}
	w.NpcWindowReply(id, mid.id, sw.Seq, 0, fmt.Sprintf("%d|1", rideIdx))
	pick := lastShopOf(cl)
	if pick == nil || pick.Seq != psSeqDealPick || !pick.Plain || pick.Title != "你的宠物" || len(pick.Items) != 4 {
		t.Fatalf("两只合格时应出「你的宠物」清单（宠物栏里 4 只都列出）：%+v", pick)
	}
	// #1 出战中、#2 不符合：灰掉写原因；#3 #4 能选；名称写宠物名与等级，说明区写转生、成长、评级
	wantState := []string{"出战中", "不符合", "", ""}
	for i, it := range pick.Items {
		if it.State != wantState[i] || it.Sealed != (wantState[i] != "") || !it.NoPrice || it.Act != psActDeal || len(it.Costs) != 0 {
			t.Errorf("第 %d 只：状态应为「%s」、两栏价钱都空、点一下就选：%+v", i+1, wantState[i], it)
		}
		if !strings.Contains(it.Name, "左迪洛斯 Lv140") || !strings.Contains(it.Info, "转") || !strings.Contains(it.Info, "成长") || !strings.Contains(it.Info, "评级") {
			t.Errorf("第 %d 只名称要写宠物名与等级、说明区写转生、成长、评级：%+v", i+1, it)
		}
		if wantState[i] != "" && len(strings.Split(it.Info, "\n")) < 3 {
			t.Errorf("灰掉的要在说明区写完整原因：%+v", it)
		}
	}
	if !strings.Contains(pick.Items[0].Info, "出战中的宠物不能交出") || !strings.Contains(pick.Items[1].Info, "不符合要求，要 1 转 Lv140 的左迪洛斯") {
		t.Errorf("原因写得不对：%q / %q", pick.Items[0].Info, pick.Items[1].Info)
	}
	// 点灰掉的行（绕过窗口回传）：不往下走
	cl.take()
	w.NpcWindowReply(id, mid.id, pick.Seq, 0, "2|1")
	if got := lastShopOf(cl); got != nil {
		t.Errorf("点不合格的宠物不该有新窗口：%+v", got)
	}
	// 「返回」回清单（同一张，重新送）
	w.Do(func() {
		w.psDealReply(w.players[id], &npcWindow{npc: mid.id, seq: psSeqDealPick, kind: "shop"}, 0, "0")
	})
	if back := lastShopOf(cl); back == nil || back.Seq != psSeqMidMain {
		t.Errorf("「返回」应回中级点券商城的清单：%+v", back)
	}
	// 重新点、选 #4，确认窗
	w.NpcWindowReply(id, mid.id, psSeqMidMain, 0, fmt.Sprintf("%d|1", rideIdx))
	pick = lastShopOf(cl)
	w.NpcWindowReply(id, mid.id, pick.Seq, 0, "4|1")
	ask := lastShopOf(cl)
	if ask == nil || ask.Mode != "ask" || ask.Seq != psSeqConfirmDeal {
		t.Fatalf("选好宠物应出确认窗：%+v", ask)
	}
	for _, want := range []string{"确定要换「左迪洛斯骑乘证」吗？", "交出：#4 左迪洛斯 1转Lv140", "成长", "不收点券、精华、石币", "得到：【左迪洛斯】永久骑乘资格", "此操作无法撤回。"} {
		if !strings.Contains(ask.Main, want) {
			t.Errorf("确认窗少了「%s」：\n%s", want, ask.Main)
		}
	}
	// 「否」：回清单，什么都没交
	w.NpcWindowReply(id, mid.id, ask.Seq, 0, "0")
	if back := lastShopOf(cl); back == nil || back.Seq != psSeqMidMain {
		t.Errorf("确认窗按「否」应回清单：%+v", back)
	}
	w.Do(func() {
		p := w.players[id]
		if p.pets.Pets[3] == nil || p.pets.Licence[0]&(1<<psAllRideCertsV2[0].Bit) != 0 {
			t.Error("按「否」不该交出宠物或学到证")
		}
	})
	// 「是」：交出 #4，学会，清单重开时这一行写「已拥有」
	w.NpcWindowReply(id, mid.id, psSeqMidMain, 0, fmt.Sprintf("%d|1", rideIdx))
	pick = lastShopOf(cl)
	w.NpcWindowReply(id, mid.id, pick.Seq, 0, "4|1")
	ask = lastShopOf(cl)
	w.NpcWindowReply(id, mid.id, ask.Seq, 0, "1")
	back := lastShopOf(cl)
	w.Do(func() {
		p := w.players[id]
		if p.pets.Pets[3] != nil || p.pets.Pets[2] == nil || p.pets.Licence[0]&(1<<psAllRideCertsV2[0].Bit) == 0 {
			t.Errorf("按「是」应只交出挑的 #4 并学会骑乘证：%v", p.pets.Pets)
		}
	})
	if back == nil || back.Seq != psSeqMidMain {
		t.Fatalf("成交后应重开清单：%+v", back)
	}
	if it := back.Items[rideIdx-1]; !it.Sealed || !strings.Contains(it.Info, "已经掌握") {
		t.Errorf("学会之后这一行应锁住写「已拥有」：%+v", it)
	}
	// 没有合格的宠物：说明窗，按「是」回清单
	w.Do(func() {
		p := w.players[id]
		p.pets.Pets = [PetSlots]*Pet{nil, zd(p, 100, 0), nil, nil, nil}
		p.pets.Battle = -1
		p.pets.Licence = [3]uint32{}
		w.petsChanged(p)
		cl.take()
		w.openMidMain(p, mid) // 清单是新的（骑乘证那一行不再「已拥有」）
		cl.take()
	})
	w.NpcWindowReply(id, mid.id, psSeqMidMain, 0, fmt.Sprintf("%d|1", rideIdx))
	note := lastShopOf(cl)
	if note == nil || note.Mode != "note" || note.Seq != psSeqPlainNote || !strings.Contains(note.Main, "左迪洛斯") {
		t.Fatalf("没有合格的宠物应出说明窗：%+v", note)
	}
	w.NpcWindowReply(id, mid.id, note.Seq, 0, "0")
	if back := lastShopOf(cl); back == nil || back.Seq != psSeqMidMain {
		t.Errorf("说明窗按「是」应回清单：%+v", back)
	}
}

// 声望↔点券：ESC 随身的窗口（没有 NPC，窗口编号 0）也是原版道具店样式；四行都不收石币手续费，只扣 10% 的税。
func TestPointShopFameExchangePortable(t *testing.T) {
	w, id, cl := psHallSetup(t, "pts_fame")
	w.Do(func() {
		p := w.players[id]
		p.char.Fame = 6000 * 100
		w.addVouchers(p, 100-w.getVouchers(p))
		p.char.Gold = 1234
		cl.take()
		w.openFameVoucherExchange(p, nil)
	})
	sw := lastShopOf(cl)
	if sw == nil || !sw.Plain || sw.ID != 0 || sw.Seq != psSeqFameEx || !sw.SellOnly || len(sw.Items) != 4 || len(sw.Sections) != 2 {
		t.Fatalf("声望↔点券应是两页、每页两行、没有上一层的清单（随身窗口 id 0）：%+v", sw)
	}
	want := []struct {
		name string
		cost proto.ShopCost
	}{{"换 9 点券", proto.ShopCost{Unit: "声望", Amount: 1000}}, {"换 45 点券", proto.ShopCost{Unit: "声望", Amount: 5000}},
		{"换 900 声望", proto.ShopCost{Unit: "点券", Amount: 10}}, {"换 4,500 声望", proto.ShopCost{Unit: "点券", Amount: 50}}}
	for i, wt := range want {
		it := sw.Items[i]
		if it.Name != wt.name || it.Act != psActDeal || len(it.Costs) != 1 || it.Costs[0] != wt.cost || !strings.Contains(it.Info, "10%") || strings.Contains(it.Info, "手续费") {
			t.Errorf("第 %d 行应是「%s」只收 %v、说明写 10%% 税、不写手续费：%+v", i+1, wt.name, wt.cost, it)
		}
	}
	if len(sw.Purse) != 2 || sw.Purse[0] != (proto.ShopCost{Unit: "声望", Amount: 6000}) || sw.Purse[1] != (proto.ShopCost{Unit: "点券", Amount: 100}) {
		t.Errorf("顶上列声望与点券余额：%+v", sw.Purse)
	}
	// 声望换点券：1000 声望 → 9 点券；石币不动
	w.NpcWindowReply(id, 0, sw.Seq, 0, "1|1")
	ask := lastShopOf(cl)
	if ask == nil || ask.Mode != "ask" || !strings.Contains(ask.Main, "花费：声望 1,000") || !strings.Contains(ask.Main, "得到：点券 9") || strings.Contains(ask.Main, "手续费") || !strings.Contains(ask.Main, "可以撤回：") {
		t.Fatalf("确认窗应写 花费声望 1,000、得到点券 9、没有手续费、能撤回：%+v", ask)
	}
	w.NpcWindowReply(id, 0, ask.Seq, 0, "1")
	w.Do(func() {
		p := w.players[id]
		if p.char.Fame/100 != 5000 || w.getVouchers(p) != 109 || p.char.Gold != 1234 {
			t.Errorf("1000 声望换 9 点券：声望 %d 点券 %d 石币 %d", p.char.Fame/100, w.getVouchers(p), p.char.Gold)
		}
	})
	// 点券换声望：10 点券 → 900 声望
	cl.take()
	w.NpcWindowReply(id, 0, sw.Seq, 0, "3|1")
	ask = lastShopOf(cl)
	w.NpcWindowReply(id, 0, ask.Seq, 0, "1")
	w.Do(func() {
		p := w.players[id]
		if p.char.Fame/100 != 5900 || w.getVouchers(p) != 99 || p.char.Gold != 1234 {
			t.Errorf("10 点券换 900 声望：声望 %d 点券 %d 石币 %d", p.char.Fame/100, w.getVouchers(p), p.char.Gold)
		}
	})
	// 钱不够：客户端挡（不回传），绕过窗口回传的服务端出说明窗、不扣
	w.Do(func() { w.players[id].char.Fame = 100 * 100; cl.take() })
	w.NpcWindowReply(id, 0, sw.Seq, 0, "2|1")
	note := lastShopOf(cl)
	if note == nil || note.Mode != "note" || !strings.Contains(note.Main, "声望不足") {
		t.Fatalf("声望不够应出说明窗：%+v", note)
	}
	w.NpcWindowReply(id, 0, note.Seq, 0, "0")
	if back := lastShopOf(cl); back == nil || back.Seq != psSeqFameEx || back.ID != 0 {
		t.Errorf("说明窗按「是」应回声望↔点券：%+v", back)
	}
}

// 点券商城每一行的说明：说明区最多 4 行（客户端每行 52 个半角字），名称加状态不超过 17 个全角字，没有「[2.5]」这类版本标签，不放图。
func TestPointShopRowsFitTheWindow(t *testing.T) {
	w, id, cl := psHallSetup(t, "pts_fit")
	type win struct {
		name string
		fn   string
		open func(p, n *entity)
	}
	for _, wd := range []win{
		{"中级点券商城", "PSMidShop", func(p, n *entity) { w.openMidMain(p, n) }},
		{"高级点券商城", "PSExchange", func(p, n *entity) { w.openTableAExchangeMain(p, n) }},
		{"骑乘资格", "PSMidShop", func(p, n *entity) { w.openRideCertV2Menu(p, n) }},
		{"声望↔点券", "", func(p, n *entity) { w.openFameVoucherExchange(p, nil) }},
		{"素材行商第一层", "PSMatShop", func(p, n *entity) { w.openMatShopMain(p, n) }},
	} {
		for _, era := range []int{Era25, EraCleared} {
			var n *entity
			if wd.fn != "" {
				n = psFindNPC(w, wd.fn)
			}
			w.Do(func() {
				p := w.players[id]
				psRichSetup(t, w, p)
				w.setEra(p, era)
				if n != nil {
					w.placeOnFloor(p, psHallFloor, n.x, n.y+1, 0)
				}
				cl.take()
				wd.open(p, n)
			})
			sw := lastShopOf(cl)
			if sw == nil || !sw.Plain {
				t.Fatalf("%s 应开道具店样式的清单", wd.name)
			}
			for i, it := range sw.Items {
				if it.Image != 0 {
					t.Errorf("%s 第 %d 行不该放图", wd.name, i+1)
				}
				total := 0
				for _, para := range strings.Split(it.Info, "\n") {
					total += len(psWrapBytes(para, 52))
				}
				if total > 4 {
					t.Errorf("%s 第 %d 行「%s」说明占 %d 行，说明区只放得下 4 行：%q", wd.name, i+1, it.Name, total, it.Info)
				}
				if bad := psInfoLineTooWide(it.Info); bad != "" {
					t.Errorf("%s 第 %d 行「%s」说明有一行写出框了：%q", wd.name, i+1, it.Name, bad)
				}
				label := it.Name
				if it.State != "" {
					label += "（" + it.State + "）"
				}
				if it.Act != "" && len([]rune(label)) > 18 { // 名称栏约 18 个全角字宽（买道具的行名字长的，客户端自己截短）
					t.Errorf("%s 第 %d 行名称加状态超过 18 个全角字：%q", wd.name, i+1, label)
				}
				if strings.HasPrefix(it.Name, "[") || strings.Contains(it.Name, "MM") {
					t.Errorf("%s 第 %d 行名称不该有版本标签或俗称：%q", wd.name, i+1, it.Name)
				}
				if it.Info == "" {
					t.Errorf("%s 第 %d 行「%s」没有说明", wd.name, i+1, it.Name)
				}
			}
			for i, sec := range sw.Sections {
				if len([]rune(sec.Title)) > 24 || sec.Msg == "" || len(psWrapBytes(sec.Msg, 88)) > 2 {
					t.Errorf("%s 第 %d 节的页头 / 说明行太长或没写：%+v", wd.name, i+1, sec)
				}
				if bad := psHeadLine2TooWide(sec.Msg, len(sw.Purse)); bad != "" {
					t.Errorf("%s 第 %d 节页头第二行会压到右边的余额：%q", wd.name, i+1, bad)
				}
			}
			if bad := psHeadLine2TooWide(sw.Main, len(sw.Purse)); bad != "" {
				t.Errorf("%s 页头第二行会压到右边的余额：%q", wd.name, bad)
			}
		}
	}
}
