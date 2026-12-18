package world

import (
	"fmt"
	"strings"
	"testing"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 3.0「捉迷藏的里奥」（单机补的：gamedata/npc/add80/eden1/leo/、jobdaily_h5.txt 第 76 条、quest_guide30.go 的 guide30Leo）。

func findLeo(t *testing.T, w *World) *entity {
	t.Helper()
	var leo *entity
	w.Do(func() {
		for _, es := range w.floors {
			for _, e := range es {
				if e.npc != nil && e.name == "里奥" {
					if leo != nil {
						t.Error("里奥不止一个")
					}
					leo = e
				}
			}
		}
	})
	if leo == nil {
		t.Fatal("数据里没有里奥")
	}
	return leo
}

func leoAt(w *World, leo *entity) (fl, x, y int) {
	w.Do(func() { fl, x, y = leo.floor, leo.x, leo.y })
	return
}

// leoSpotIndex：里奥现在站在第几个躲藏点（1 起），不在任何点回 0。
func leoSpotIndex(w *World, leo *entity) int {
	fl, x, y := leoAt(w, leo)
	for i, s := range g30LeoSpots {
		if s.floor == fl && s.x == x && s.y == y {
			return i + 1
		}
	}
	return 0
}

// leoBeside：把玩家传到里奥旁边（里奥换楼层、换位置后每次都要重新走过去），点他对话，回传窗口与全部消息。
func leoTalk(t *testing.T, w *World, cl *fakeClient, id int, leo *entity) (*proto.NpcWindow, []proto.Message) {
	t.Helper()
	cl.take()
	w.Do(func() { w.placeOnFloor(w.players[id], leo.floor, leo.x+1, leo.y, 2) })
	cl.take()
	return exTalk(w, cl, id, leo)
}

func leoDolls(w *World, id int) (n int) {
	for d := g30LeoDoll1; d <= g30LeoDoll9; d++ {
		if exCount(w, id, d) > 0 {
			n = d - g30LeoDoll1 + 1
		}
	}
	return
}

func fillBag(t *testing.T, w *World, id int) {
	t.Helper()
	w.Do(func() {
		p := w.players[id]
		for i := 0; i < 40 && w.freeBagSlots(p) > 0; i++ {
			w.addItem(p.inv, w.newItem(w.game.Items[2613]))
		}
		if w.freeBagSlots(p) != 0 {
			t.Fatal("背包塞不满")
		}
	})
}

func fillPets(w *World, id int) {
	w.Do(func() {
		p := w.players[id]
		for p.pets.free() >= 0 {
			w.addPet(p, &Pet{TempNo: 1, Level: 1})
		}
	})
}

func emptyPets(w *World, id int) {
	w.Do(func() {
		p := w.players[id]
		for i := range p.pets.Pets {
			p.pets.Pets[i] = nil
		}
	})
}

func giveDoll(w *World, id, n int) {
	w.Do(func() {
		p := w.players[id]
		for d := g30LeoDoll1; d <= g30LeoDoll9; d++ {
			w.exTake(p, d, 0, true, func(string) string { return "" })
		}
		if n > 0 {
			w.addItem(p.inv, w.newItem(w.game.Items[g30LeoDoll1+n-1]))
		}
	})
}

// 数据：NPC 出生在第 1 点、形象与纪元；对话档每个段的 NpcWarp 都是「第 2 点到第 15 点、最后第 1 点」，和指引用的点表一致；15 点都走得到。
func TestLeoData(t *testing.T) {
	w, _, g := setup(t)
	leo := findLeo(t, w)
	if fl, x, y := leoAt(w, leo); fl != 100 || x != 215 || y != 92 {
		t.Fatalf("里奥应出生在第 1 点 floor 100 (215,92)：%d (%d,%d)", fl, x, y)
	}
	if leo.npc.Function != "ExChangeMan" || leo.npc.Sprite != 16009 {
		t.Fatalf("里奥应是任务交换 NPC、形象 16009：%s %d", leo.npc.Function, leo.npc.Sprite)
	}
	if !strings.HasPrefix(leo.npc.Source, "add80/eden1/leo/") || npcRequiredEra(leo.npc) != Era40 {
		t.Fatalf("里奥要登记 Era40：%s %d", leo.npc.Source, npcRequiredEra(leo.npc))
	}
	var want []string
	for _, s := range append(append([]g30LeoSpot{}, g30LeoSpots[1:]...), g30LeoSpots[0]) {
		want = append(want, fmt.Sprintf("%d.%d.%d", s.floor, s.x, s.y))
	}
	blocks := 0
	for _, b := range strings.Split(leo.npc.Arg, "EventEnd") {
		if _, ok := data.ArgField(b, "EventNo"); !ok {
			continue
		}
		blocks++
		if got, _ := data.ArgField(b, "NpcWarp"); got != strings.Join(want, ",") {
			t.Errorf("NpcWarp 应是第 2 点…第 15 点、第 1 点：\n got %s\nwant %s", got, strings.Join(want, ","))
		}
		// 每行不超过 17 个全角字
		for _, key := range []string{"NomalWindowMsg", "ItemFullMsg", "PetFullMsg"} {
			if msg, ok := data.ArgField(b, key); ok {
				lines := strings.Split(msg, `\n`)
				for _, line := range lines {
					if n := len([]rune(line)); n > 17 {
						t.Errorf("%s 的一行超过 17 个字（%d）：%q", key, n, line)
					}
				}
				// 对话窗口放得下 8 行但第 8 行会压到「确定」按钮（实机看到最后一行被吃掉），最多 7 行（含空行）
				if len(lines) > 7 {
					t.Errorf("%s 超过 7 行（%d 行），窗口放不下：%q", key, len(lines), msg)
				}
			}
		}
	}
	if blocks != 10 {
		t.Errorf("对话档应有 10 段（9/10、8/10…1/10、没有娃娃）：%d", blocks)
	}
	for i, s := range g30LeoSpots {
		f := g.Floors[s.floor]
		if f == nil || !g.Tiles.Walkable(f, s.x, s.y) {
			t.Errorf("第 %d 点 floor %d (%d,%d) 走不到", i+1, s.floor, s.x, s.y)
		}
	}
}

// 纪元：只有晋级 3.0–4.0（Era40）才看得到里奥、点得到；Era25 点他没有反应。
func TestLeoEraGate(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, _ := setup(t)
	leo := findLeo(t, w)
	w.Do(func() { w.PrivateServer = true })
	c, cl := besideNPC(t, w, db, "leo_era", leo)
	id := int(c.ID)
	w.Do(func() { w.setEra(w.players[id], Era25) })
	if win, _ := leoTalk(t, w, cl, id, leo); win != nil || leoDolls(w, id) != 0 {
		t.Fatalf("Era25 不该和里奥说得上话：%+v", win)
	}
	w.Do(func() {
		p := w.players[id]
		if !w.npcLockedFor(p, leo) {
			t.Error("Era25 应看不到里奥")
		}
		w.setEra(p, Era40)
		if w.npcLockedFor(p, leo) {
			t.Error("Era40 应看得到里奥")
		}
	})
	if win, _ := leoTalk(t, w, cl, id, leo); win == nil || leoDolls(w, id) != 1 {
		t.Fatalf("Era40 应和里奥对话拿到 1/10：%+v", win)
	}
}

// 对话：没娃娃 → 1/10；n/10 → (n+1)/10；9/10 → 收走娃娃、给素材 + Lv1 宠；每次成功里奥换到下一个点；15 点走完回第 1 点；领完奖再找从 1/10 重来。
func TestLeoDialogueCycle(t *testing.T) {
	w, db, _ := setup(t)
	leo := findLeo(t, w)
	c, cl := besideNPC(t, w, db, "leo_cycle", leo)
	id := int(c.ID)
	if leoSpotIndex(w, leo) != 1 {
		t.Fatal("里奥应在第 1 点")
	}
	materials := map[int]bool{11927: true, 11887: true, 2705: true, 11907: true, 11987: true, 11995: true, 11876: true, 13082: true}
	spot := 1
	for talk := 1; talk <= 32; talk++ {
		before := leoDolls(w, id)
		win, _ := leoTalk(t, w, cl, id, leo)
		if win == nil || win.Seq != seqExStart || strings.Contains(win.Text, `\n`) {
			t.Fatalf("第 %d 次：应有对话窗口：%+v", talk, win)
		}
		wantDoll := before + 1
		if before == 9 {
			wantDoll = 0
			got := 0
			for id2 := range materials {
				got += exCount(w, id, id2)
			}
			if got != 1 {
				t.Fatalf("第 %d 次：9/10 领奖应拿到 1 件素材：%d", talk, got)
			}
			var pets []*Pet
			w.Do(func() {
				for _, p := range w.players[id].pets.Pets {
					if p != nil {
						pets = append(pets, p)
					}
				}
			})
			if len(pets) != 1 || pets[0].Level != 1 || pets[0].EventPet {
				t.Fatalf("第 %d 次：9/10 领奖应拿到 1 只 1 级的一般宠物：%+v", talk, pets)
			}
			// 清掉，让后面的第二轮还有位置
			emptyPets(w, id)
			w.Do(func() {
				p := w.players[id]
				for i := range materials {
					w.exTake(p, i, 0, true, func(string) string { return "" })
				}
			})
		}
		if d := leoDolls(w, id); d != wantDoll {
			t.Fatalf("第 %d 次：娃娃应从 %d/10 变成 %d/10：%d/10", talk, before, wantDoll, d)
		}
		if spot = spot%15 + 1; leoSpotIndex(w, leo) != spot {
			fl, x, y := leoAt(w, leo)
			t.Fatalf("第 %d 次：里奥应换到第 %d 点，实际 %d (%d,%d)", talk, spot, fl, x, y)
		}
	}
}

// 奖励：素材 8 选 1、宠物 5 选 1，各自等概率、各种都出得来；宠物都是 1 级、一般宠物、名字正常；9/10 之外不发奖。
func TestLeoRewardRandom(t *testing.T) {
	w, db, _ := setup(t)
	leo := findLeo(t, w)
	c, cl := besideNPC(t, w, db, "leo_reward", leo)
	id := int(c.ID)
	mats := map[int]int{}
	pets := map[string]int{}
	for i := 0; i < 250; i++ {
		giveDoll(w, id, 9)
		emptyPets(w, id)
		if win, _ := leoTalk(t, w, cl, id, leo); win == nil {
			t.Fatal("领奖应有窗口")
		}
		w.Do(func() {
			p := w.players[id]
			for _, mid := range []int{11927, 11887, 2705, 11907, 11987, 11995, 11876, 13082} {
				if n := w.countItem(p, mid); n > 0 {
					mats[mid] += n
					w.exTake(p, mid, 0, true, func(string) string { return "" })
				}
			}
			for _, pt := range p.pets.Pets {
				if pt != nil {
					if pt.Level != 1 || pt.EventPet {
						t.Fatalf("宠物应是 1 级的一般宠物：%+v", pt)
					}
					pets[pt.Name]++
				}
			}
		})
	}
	if len(mats) != 8 {
		t.Errorf("8 种素材都该出得来：%v", mats)
	}
	if len(pets) != 5 {
		t.Errorf("5 种宠物都该出得来：%v", pets)
	}
	for _, n := range []string{"石龟", "卡拉宝斯", "鲁尼帖斯", "姆伊", "卡克尔"} {
		if pets[n] == 0 {
			t.Errorf("没有出过宠物「%s」：%v", n, pets)
		}
	}
}

// 放不下：背包满拿不了娃娃、宠物栏满领不了奖 → 不收娃娃、不发奖、里奥不换位置，窗口提示先空出位置；空出来再找就正常。
// （n/10 换 (n+1)/10 是一进一出，背包满也换得成；9/10 收走娃娃会空出一格，素材放得下。）
func TestLeoFullBagOrPets(t *testing.T) {
	w, db, _ := setup(t)
	leo := findLeo(t, w)
	c, cl := besideNPC(t, w, db, "leo_full", leo)
	id := int(c.ID)

	// 没有娃娃 + 背包满：拿不到 1/10
	fillBag(t, w, id)
	spot := leoSpotIndex(w, leo)
	win, _ := leoTalk(t, w, cl, id, leo)
	if win == nil || !strings.Contains(win.Text, "背包") || leoDolls(w, id) != 0 || leoSpotIndex(w, leo) != spot {
		t.Fatalf("背包满：应提示背包、不给娃娃、里奥不换位置：%+v 娃娃%d 位置%d→%d", win, leoDolls(w, id), spot, leoSpotIndex(w, leo))
	}
	// 清出一格就拿得到
	w.Do(func() {
		p := w.players[id]
		w.exTake(p, 2613, 1, false, func(string) string { return "" })
	})
	if win, _ = leoTalk(t, w, cl, id, leo); win == nil || leoDolls(w, id) != 1 || leoSpotIndex(w, leo) != spot%15+1 {
		t.Fatalf("空出一格后应拿到 1/10 并换位置：%+v", win)
	}
	spot = leoSpotIndex(w, leo)

	// 背包满、宠物栏满，持有 1/10：换成 2/10 不需要空位（一进一出），照常换位置
	fillBag(t, w, id)
	fillPets(w, id)
	if win, _ = leoTalk(t, w, cl, id, leo); win == nil || leoDolls(w, id) != 2 || leoSpotIndex(w, leo) != spot%15+1 {
		t.Fatalf("1/10 换 2/10 不需要空位：%+v 娃娃%d", win, leoDolls(w, id))
	}

	// 9/10 + 宠物栏满：不收娃娃、不发奖、里奥不换位置
	giveDoll(w, id, 9)
	spot = leoSpotIndex(w, leo)
	bagBefore := 0
	w.Do(func() { bagBefore = w.freeBagSlots(w.players[id]) })
	win, _ = leoTalk(t, w, cl, id, leo)
	if win == nil || !strings.Contains(win.Text, "宠物栏") {
		t.Fatalf("宠物栏满：应提示宠物栏：%+v", win)
	}
	var bagAfter, petsN int
	w.Do(func() {
		p := w.players[id]
		bagAfter = w.freeBagSlots(p)
		for _, pt := range p.pets.Pets {
			if pt != nil {
				petsN++
			}
		}
	})
	if leoDolls(w, id) != 9 || exCount(w, id, g30LeoDoll9) != 1 || bagAfter != bagBefore || petsN != PetSlots || leoSpotIndex(w, leo) != spot {
		t.Fatalf("宠物栏满：娃娃要还在 9/10、背包与宠物不变、里奥不换位置：娃娃%d 背包%d→%d 宠物%d 位置%d→%d",
			leoDolls(w, id), bagBefore, bagAfter, petsN, spot, leoSpotIndex(w, leo))
	}
	// 空出宠物栏一格再来：领到奖励、换位置
	w.Do(func() { w.players[id].pets.Pets[PetSlots-1] = nil })
	if win, _ = leoTalk(t, w, cl, id, leo); win == nil || leoDolls(w, id) != 0 || leoSpotIndex(w, leo) != spot%15+1 {
		t.Fatalf("空出宠物栏后应领到奖励并换位置：%+v 娃娃%d", win, leoDolls(w, id))
	}
	w.Do(func() {
		if w.players[id].pets.free() >= 0 {
			t.Error("领奖后宠物栏应又满了（拿到 1 只宠物）")
		}
	})
}

// 任务总览与任务日志：身上有 2719–2727 任何一个是「进行中」（没有「已完成」）；没接且到了 Era40 总览是 [可做]，没到是 [锁·需3.0]；标签 3.0、排在 4.0 前面。
func TestLeoQuestLogAndCatalog(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, _ := setup(t)
	leo := findLeo(t, w)
	c, cl := besideNPC(t, w, db, "leo_log", leo)
	id := int(c.ID)
	if got, ver := questEraInfo(76); got != Era40 || ver != "3.0" {
		t.Fatalf("76 应是 Era40 / 3.0：%d %s", got, ver)
	}
	_ = cl
	catalog := func() (entry proto.QuestEntry, idx76, idx40 int) {
		w.Do(func() {
			p := w.players[id]
			act := w.questLog(p)
			cat := w.questCatalog(p, act, w.availableQuests(p))
			idx76, idx40 = -1, -1
			for i, q := range cat {
				switch q.ID {
				case 76:
					entry, idx76 = q, i
				case 40:
					idx40 = i
				}
			}
		})
		return
	}
	logStates := func() (st []string) {
		w.Do(func() {
			for _, q := range w.questLog(w.players[id]) {
				if q.ID == 76 {
					st = append(st, q.State+"|"+q.Name)
				}
			}
		})
		return
	}
	// 没到 Era40：总览锁住
	w.Do(func() { w.setEra(w.players[id], Era25) })
	if e, _, _ := catalog(); e.State != "[锁·需3.0]" || !strings.Contains(e.Name, "[3.0] 捉迷藏的里奥") {
		t.Fatalf("Era25 总览应显示锁：%+v", e)
	}
	// 到了 Era40、没接：[可做]，提示里有里奥现在的位置
	w.Do(func() { w.setEra(w.players[id], Era40) })
	e, i76, i40 := catalog()
	if e.State != "[可做]" || !strings.Contains(e.Hint, "里奥现在躲在第 1 个点") || !strings.Contains(e.Hint, "卡坦村外左方") {
		t.Fatalf("Era40 没接应是 [可做] 并带位置提示：%+v", e)
	}
	if i76 < 0 || i40 < 0 || i76 > i40 {
		t.Fatalf("3.0 的里奥应排在 4.0 任务前面：%d %d", i76, i40)
	}
	// 3.0 组（32–39）最后一个就是 76，紧接着才是 4.0
	w.Do(func() {
		p := w.players[id]
		cat := w.questCatalog(p, w.questLog(p), w.availableQuests(p))
		last30, first40 := -1, -1
		for i, q := range cat {
			if _, ver := questEraInfo(q.ID); ver == "3.0" {
				last30 = i
			} else if ver == "4.0" && first40 < 0 {
				first40 = i
			}
		}
		if cat[last30].ID != 76 || first40 != last30+1 {
			t.Errorf("76 应是 3.0 组最后一项、下一项是 4.0：最后一项 %d，下一项起 4.0 在 %d（最后一项下标 %d）", cat[last30].ID, first40, last30)
		}
		for i, q := range cat {
			if q.ID >= 32 && q.ID <= 39 && i > last30 {
				t.Errorf("3.0 的 %d 号排到了里奥后面", q.ID)
			}
		}
	})
	if got := logStates(); len(got) != 0 {
		t.Fatalf("没娃娃不该在任务日志里：%v", got)
	}
	// 每个娃娃都是进行中，没有已完成；任务日志的提示是阶段指引；总览是 [进行中]
	for n := 1; n <= 9; n++ {
		giveDoll(w, id, n)
		got := logStates()
		if len(got) != 1 || got[0] != "进行中|捉迷藏的里奥" {
			t.Fatalf("%d/10：任务日志应是进行中：%v", n, got)
		}
		if e, _, _ := catalog(); e.State != "[进行中]" || !strings.Contains(e.Hint, fmt.Sprintf("愿藏娃娃 %d/10", n)) {
			t.Fatalf("%d/10：总览应是 [进行中] 并带阶段指引：%+v", n, e)
		}
	}
	// 领完奖（娃娃收走）回到没接
	giveDoll(w, id, 0)
	if e, _, _ := catalog(); e.State != "[可做]" {
		t.Fatalf("领完奖应回到 [可做]（可重复）：%+v", e)
	}
}

// 里奥换位置：别的玩家的任务日志马上重算（里奥在 guideNpcNames 里）：持有娃娃的人看到指引里的位置跟着变。
func TestLeoGuideFollowsNpc(t *testing.T) {
	w, db, _ := setup(t)
	leo := findLeo(t, w)
	c, cl := besideNPC(t, w, db, "leo_follow", leo)
	c2, cl2 := besideNPC(t, w, db, "leo_watcher", leo)
	id, id2 := int(c.ID), int(c2.ID)
	giveDoll(w, id2, 3)
	w.Do(func() { w.sendQuests(w.players[id2]) })
	cl2.take()
	if win, _ := leoTalk(t, w, cl, id, leo); win == nil {
		t.Fatal("应能对话")
	}
	ql, ok := find[*proto.QuestLog](cl2.take())
	if !ok {
		t.Fatal("里奥换位置后，另一个玩家的任务日志应重送")
	}
	found := false
	for _, q := range ql.Quests {
		if q.ID == 76 {
			found = true
			if !strings.Contains(q.Hint, "第 2 个点") || !strings.Contains(q.Hint, "(581,333)") {
				t.Errorf("指引应说里奥在第 2 点 (581,333)：%q", q.Hint)
			}
		}
	}
	if !found {
		t.Error("任务日志里没有 76")
	}
}

// 各阶段的指引文字：没晋级 / 没娃娃 / n/10 / 9/10；位置读里奥实际站的点（地名 + 楼层名 + 坐标）。
func TestGuide30Leo(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, _, _ := setup(t)
	leo := findLeo(t, w)
	c := newGuide30Char(t, w, 100)
	c.expect(76, "还不能找里奥", "精灵王任务", "晋级 3.0–4.0")
	c.done(71, 72).expect(76, "还不能找里奥") // 只是做完精灵王：goalReady 要 PrivateServer，这里不测
	c.p.eraCache = Era40
	c.expect(76, "身上没有愿藏娃娃（还没开始，或上一轮已经领过奖）", "「里奥的愿藏娃娃」1/10", "背包要留 1 格", "里奥现在躲在第 1 个点", "卡坦村外左方", "(215,92)", "石龟", "出水草", "重新开始")
	if g := w.stageGuide(76, c.p); !strings.Contains(g, w.g30FloorName(100)) {
		t.Fatalf("指引应带楼层名 %q：%s", w.g30FloorName(100), g)
	}
	c.item(2719).expect(76, "愿藏娃娃 1/10", "已经找到里奥 1 次", "2/10", "第 1 个点", "宠物栏要留 1 格")
	if g := w.stageGuide(76, c.p); strings.Contains(g, "背包") {
		t.Fatalf("持有 1–8/10 时换下一级是一进一出，不用提背包留格：%s", g)
	}
	c.drop(2719).item(2724).expect(76, "愿藏娃娃 6/10", "7/10")
	c.drop(2724).item(2727).expect(76, "9/10", "最后一次", "宠物栏要留 1 格", "不会换位置")
	if g := w.stageGuide(76, c.p); strings.Contains(g, "背包") {
		t.Fatalf("9/10 领奖先收走娃娃再发素材，背包不用另外留格，指引不该提背包：%s", g)
	}
	// 里奥换了点，指引跟着说新的位置（含楼层名）
	w.Do(func() { w.exMoveNpc(nil, leo, 1000, 126, 64) })
	c.expect(76, "第 3 个点", "萨姆吉尔村内酒保上方", w.g30FloorName(1000), "(126,64)")
	w.Do(func() { w.exMoveNpc(nil, leo, 1200, 35, 62) })
	c.expect(76, "第 10 个点", "柯尔克村里", w.g30FloorName(1200), "(35,62)")
	w.Do(func() { w.exMoveNpc(nil, leo, 100, 658, 597) })
	c.expect(76, "第 6 个点", "(658,597)")
	// 站在不是躲藏点的地方（不该发生）也只说坐标，不乱编地名
	w.Do(func() { w.exMoveNpc(nil, leo, 100, 300, 300) })
	c.expect(76, "里奥现在在", "(300,300)")
	w.Do(func() { w.exMoveNpc(nil, leo, 100, 215, 92) })
	// 找不到里奥的位置（资料没载入）时说 15 个点的顺序
	if r := w.g30LeoRoute(); !strings.Contains(r, "第 1 点是卡坦村外左方 (215,92)") || !strings.Contains(r, "15 阿布洞口前不远处 (167,399)") || !strings.Contains(r, "3 萨姆吉尔村内酒保上方") {
		t.Fatalf("15 点顺序不对：%s", r)
	}
}

// 9/10 + 背包塞满 + 宠物栏有空位：照样领得到奖（先收走娃娃空出一格，素材放进那一格），里奥换位置。
func TestLeoRewardWithFullBag(t *testing.T) {
	w, db, _ := setup(t)
	leo := findLeo(t, w)
	c, cl := besideNPC(t, w, db, "leo_fullbag", leo)
	id := int(c.ID)
	emptyPets(w, id)
	giveDoll(w, id, 9)
	fillBag(t, w, id)
	spot := leoSpotIndex(w, leo)
	if win, _ := leoTalk(t, w, cl, id, leo); win == nil || !strings.Contains(win.Text, "十次") {
		t.Fatalf("背包满也该领到奖：%+v", win)
	}
	mats := 0
	for _, mid := range []int{11927, 11887, 2705, 11907, 11987, 11995, 11876, 13082} {
		mats += exCount(w, id, mid)
	}
	var pets int
	w.Do(func() {
		for _, pt := range w.players[id].pets.Pets {
			if pt != nil {
				pets++
			}
		}
	})
	if leoDolls(w, id) != 0 || mats != 1 || pets != 1 || leoSpotIndex(w, leo) != spot%15+1 {
		t.Fatalf("9/10 + 背包满：娃娃应收走、拿到 1 件素材 1 只宠物、里奥换位置：娃娃%d 素材%d 宠物%d 位置%d→%d", leoDolls(w, id), mats, pets, spot, leoSpotIndex(w, leo))
	}
}

// 具备晋级资格（做完精灵王任务）但还没去找版本纪元导师晋级：指引和总览都要说去导师那里晋级。
func TestLeoEraGoalReady(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, _ := setup(t)
	leo := findLeo(t, w)
	w.Do(func() { w.PrivateServer = true })
	c, _ := besideNPC(t, w, db, "leo_goal", leo)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era25)
		p.setEventDone(getEraDef(Era25).GoalEv)
		if !w.eraGoalReady(p) {
			t.Fatal("做完精灵王任务应具备晋级资格")
		}
		if g := w.stageGuide(76, p); !strings.Contains(g, "还不能找里奥") || !strings.Contains(g, "你已具备晋级资格") || !strings.Contains(g, "版本纪元导师") || strings.Contains(g, "先完成精灵王任务") {
			t.Errorf("具备资格的指引：%s", g)
		}
		cat := w.questCatalog(p, w.questLog(p), w.availableQuests(p))
		found := false
		for _, q := range cat {
			if q.ID == 76 {
				found = true
				if q.State != "[锁·需3.0]" || !strings.Contains(q.Hint, "你已具备晋级资格") {
					t.Errorf("具备资格的总览应是锁、提示去导师晋级：%+v", q)
				}
			}
		}
		if !found {
			t.Error("总览里没有 76")
		}
	})
}

// questLogsWith 取出消息里所有的任务日志，并回传含 qid 的那几份（按送出顺序）。
func questLogsWith(msgs []proto.Message, qid int) (all, with []*proto.QuestLog) {
	for _, m := range msgs {
		if ql, ok := m.(*proto.QuestLog); ok {
			all = append(all, ql)
			for _, q := range ql.Quests {
				if q.ID == qid {
					with = append(with, ql)
					break
				}
			}
		}
	}
	return
}

func questHint76(ql *proto.QuestLog) string {
	for _, q := range ql.Quests {
		if q.ID == 76 {
			return q.Hint
		}
	}
	return ""
}

// 第一次找里奥：对话里先发娃娃（道具栏变动）、再换位置。任务日志要等对话结尾才送，所以客户端收到的第一份含 76 的日志
// 提示里就是里奥的新位置（第 2 点），不能有任何一份写着第 1 点（客户端只在任务第一次出现时印「接到任务」，用的就是第一份）。
func TestLeoFirstQuestLogHasNewSpot(t *testing.T) {
	w, db, _ := setup(t)
	leo := findLeo(t, w)
	c, cl := besideNPC(t, w, db, "leo_firstlog", leo)
	id := int(c.ID)
	_, msgs := leoTalk(t, w, cl, id, leo)
	all, with := questLogsWith(msgs, 76)
	if len(with) == 0 {
		t.Fatalf("对话后应送出含 76 的任务日志（共 %d 份）", len(all))
	}
	for i, ql := range with {
		h := questHint76(ql)
		if strings.Contains(h, "第 1 个点") || !strings.Contains(h, "第 2 个点") || !strings.Contains(h, "(581,333)") {
			t.Errorf("第 %d 份含 76 的任务日志提示应是第 2 点 (581,333)：%q", i+1, h)
		}
	}
	if len(all) != 1 {
		t.Errorf("对话处理期间的任务日志应只在结尾送一次：%d 份", len(all))
	}
}

// 用道具记进度的旧任务（JOT，jobdaily_h5 9001）：对话（说暗语）里 2553 换成 2554，任务日志只在结尾送一次，内容是新的一站。
func TestQuestLogSentOnceAfterJotExchange(t *testing.T) {
	w, db, g := setup(t)
	n := exactNPC(t, w, "ExChangeMan", "jaruga/event/oev_2")
	if g.Items[2553] == nil || g.Items[2554] == nil {
		t.Skip("没有检查证明石")
	}
	c, cl := besideNPC(t, w, db, "jot_once", n)
	id := int(c.ID)
	giveItem(w, id, 2553)
	w.Do(func() { w.sendQuests(w.players[id]) })
	cl.take()
	w.Do(func() { w.players[id].dir = 1 }) // 面向西边的检查人员（说暗语要面对面）
	w.Chat(id, "near", "逃走呼拔拔的骨头", 0, 3)
	msgs := cl.take()
	if exCount(w, id, 2554) != 1 || exCount(w, id, 2553) != 0 {
		t.Fatal("应交出 2553、拿到 2554")
	}
	all, with := questLogsWith(msgs, 9001)
	if len(all) != 1 || len(with) != 1 {
		t.Fatalf("对话里换道具，任务日志应只在结尾送一次：共 %d 份、含 9001 的 %d 份", len(all), len(with))
	}
	found := false
	for _, q := range all[0].Quests {
		if q.ID == 9001 && strings.Contains(q.Name, "第3检查站") && strings.Contains(q.Hint, "检查人员(A-3)") {
			found = true
		}
	}
	if !found {
		t.Fatalf("送出的任务日志应是 JOT 第 3 站：%+v", all[0].Quests)
	}
}

// 对话外的道具变动（GM 给、丢掉）：任务日志照旧当场更新。
func TestQuestLogImmediateOutsideDialogue(t *testing.T) {
	w, db, _ := setup(t)
	leo := findLeo(t, w)
	c, cl := besideNPC(t, w, db, "leo_outside", leo)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.addItem(p.inv, w.newItem(w.game.Items[2719]))
		w.itemsChanged(p)
	})
	_, with := questLogsWith(cl.take(), 76)
	if len(with) != 1 {
		t.Fatalf("拿到娃娃（对话外）应当场送含 76 的任务日志：%d 份", len(with))
	}
	w.Do(func() {
		p := w.players[id]
		w.exTake(p, 2719, 0, true, func(string) string { return "" })
		w.itemsChanged(p)
	})
	all, with := questLogsWith(cl.take(), 76)
	if len(all) != 1 || len(with) != 0 {
		t.Fatalf("丢掉娃娃（对话外）应当场送不含 76 的任务日志：共 %d 份、含 76 的 %d 份", len(all), len(with))
	}
}

// holdQuests 嵌套：内层结束不解除、也不提前送；最外层结束才还原并送出。
func TestHoldQuestsNested(t *testing.T) {
	w, db, _ := setup(t)
	leo := findLeo(t, w)
	c, cl := besideNPC(t, w, db, "hold_nested", leo)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		outer := w.holdQuests(p)
		inner := w.holdQuests(p)
		p.questDirty = false
		w.refreshQuests(p)
		if !p.questDirty || !p.questHold {
			t.Error("hold 期间 refreshQuests 应只记 questDirty")
		}
		inner()
		if !p.questHold || !p.questDirty {
			t.Error("内层结束不该解除 hold、也不该送")
		}
		outer()
		if p.questHold || p.questDirty {
			t.Errorf("最外层结束应还原 hold 并送出（questHold=%v questDirty=%v）", p.questHold, p.questDirty)
		}
	})
	if _, ok := find[*proto.QuestLog](cl.take()); !ok {
		t.Error("最外层结束应送出任务日志")
	}
}
