package world

import (
	"strings"
	"testing"

	"sa/server/internal/battle"
)

// 讦谯龙任务（官方 4.0 蜥蜴任务，jobdaily 77，npc/eden3/gan）：阶段指引、任务日志与总览登记、捕捉楼层白名单、奖励、行商。

func ganChar(floor int, gold int, items []int, pets ...*Pet) *entity {
	e := g40Ent(floor, nil, items, pets...)
	e.char.Gold = gold
	return e
}

func TestQuestGuideGan(t *testing.T) {
	if questStageGuides[77] == nil {
		t.Fatal("讦谯龙任务（77）没有登记阶段指引")
	}
	emi, lei, gan := &Pet{TempNo: 961, Level: 79}, &Pet{TempNo: 953, Level: 79}, &Pet{TempNo: 962, Level: 79}
	runG40(t, 77, []g40Case{
		{name: "没接", want: []string{"还没接讦谯龙任务", "霍奇斯", "加加村 (94,60)", "76 级", "2 万石币", "猛毒", "改点酒", "可以重复做"}},
		{name: "手电筒", items: []int{20215}, want: []string{"拿到手电筒", "(99,62)", "(99,63)", "水井地下通道", "(28,5)", "庄董 (31,49)", "加加村旅游指南"}},
		{name: "加加指南", items: []int{20216}, want: []string{"拿到加加村旅游指南", "加加的便利商店", "(107,110)", "要打倒不是抓", "逃跑"}},
		{name: "乌鲁力指南", items: []int{20216, 20217}, want: []string{"拿到乌鲁力村旅游指南", "乌鲁力的肉店", "(48,64)", "柯奥海底隧道通行指南", "逃跑"}, not: []string{"拿到加加村旅游指南"}},
		{name: "海底指南", items: []int{20216, 20217, 20218}, want: []string{"拿到柯奥海底隧道通行指南", "海底通路地下 2 楼", "(96,62)", "(18,48)", "庄园旅游指南", "逃跑"}},
		{name: "庄园指南", items: []int{20216, 20217, 20218, 20219}, want: []string{"拿到玛丽娜丝庄园旅游指南", "抓宠要点", "不要带分身", "会被分身打死", "不能打死", "空位", "猛毒", "剧毒", "猛毒抓宠", "逃跑", "74 级", "(74,33)", "(71,588)"}, not: []string{"抓宠定位"}},
		{name: "带着艾蜜", items: []int{20216, 20217, 20218}, pets: []*Pet{emi}, want: []string{"带着艾蜜", "庄董 (31,49)", "布伊比的牙", "换下来", "不要设出战、不要骑乘"}, not: []string{"拿到玛丽娜丝庄园"}},
		{name: "布伊比的牙", items: []int{20223}, want: []string{"有布伊比的牙", "雷诛", "五兄弟的山寨地下 4 楼", "分级练级 → 五兄弟的山寨", "(29,49)", "(343,191)", "抓宠要点", "不要带分身", "会被分身打死", "74 级"}, not: []string{"抓宠定位"}},
		{name: "带着雷诛", pets: []*Pet{lei}, want: []string{"带着雷诛", "庄董 (31,49)", "借据", "换下来"}},
		{name: "有借据没信", items: []int{20221}, want: []string{"借据", "小象区", "不可抓的讦谯龙", "打倒", "石头洞穴", "(247,222)", "(33,48)", "(4,41)", "(36,5)", "(10,6)", "分级练级 → 吉鲁北玛摩那斯区", "(134,50)", "(154,75)", "同一块地", "2 万石币", "别多打", "多的信"}, not: []string{"别的路都是死路"}},
		{name: "只有信没借据", items: []int{20220}, want: []string{"借据不在身上", "口说无凭", "不给收据", "把信从道具栏丢掉", "霍奇斯", "再领手电筒", "都交不了"}},
		{name: "有收据", items: []int{20222}, want: []string{"收据", "可抓的讦谯龙", "抓宠要点", "不要带分身", "会被分身打死", "74 级", "分级练级 → 吉鲁北玛摩那斯区", "(134,50)", "(154,75)", "石头洞穴", "(33,48)", "(182,162)"}, not: []string{"别的路都是死路", "抓宠定位"}},
		{name: "带着讦谯龙", pets: []*Pet{gan}, want: []string{"带着讦谯龙", "庄董 (31,49)", "随机改点酒", "威士忌", "伏特加", "换下来"}},
	})
	// 信和借据都有：石币够不够
	w := &World{}
	g := questStageGuides[77]
	short := g(w, ganChar(3016, 500, []int{20220, 20221}))
	for _, s := range []string{"拿到讦谯龙写的信", "2 万石币", "还差 19500", "什么都不收"} {
		if !strings.Contains(short, s) {
			t.Errorf("石币不够的指引应含「%s」：%s", s, short)
		}
	}
	enough := g(w, ganChar(3016, 30000, []int{20220, 20221}))
	if !strings.Contains(enough, "付 2 万石币") || strings.Contains(enough, "还差") {
		t.Errorf("石币够了不该说还差：%s", enough)
	}
	// 越靠后的阶段越先判断：前面几件指南还在身上时（艾蜜到庄董手上才收走）不会倒退
	if got := g(w, ganChar(3000, 0, []int{20216, 20217, 20218, 20219, 20223})); !strings.Contains(got, "有布伊比的牙") {
		t.Errorf("指南和牙都在身上时应判为拿到牙：%s", got)
	}
	// 三只人宠都没有「已完成」阶段（原版没有任务旗标）
	if got := g(w, ganChar(3000, 0, nil)); strings.Contains(got, "已完成") {
		t.Errorf("讦谯龙任务没有已完成阶段：%s", got)
	}
}

// 任务日志只有「进行中」：身上有 20215–20223 任何一件、或带着 961 / 953 / 962 的宠物；总览标 [4.0]，没到 Era40 锁。
func TestGanQuestLogAndCatalog(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, g := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "gan_log", 100000, 100)
	id := int(c.ID)
	var jb string
	for _, j := range g.Quests {
		if j.ID == 77 {
			jb = j.Name + "|" + j.State
		}
	}
	if jb != "讦谯龙任务|进行中" {
		t.Fatalf("任务日志应有 77 号「讦谯龙任务」进行中一行（没有已完成行）：%q", jb)
	}
	for _, j := range g.Quests {
		if j.ID == 77 && j.State != "进行中" {
			t.Errorf("77 号不该有「%s」行", j.State)
		}
	}
	w.Do(func() {
		p := w.players[id]
		find := func(list func() []questRow) (questRow, bool) {
			for _, q := range list() {
				if q.id == 77 {
					return q, true
				}
			}
			return questRow{}, false
		}
		logRows := func() []questRow {
			var out []questRow
			for _, q := range w.questLog(p) {
				out = append(out, questRow{q.ID, q.Name, q.State, q.Hint})
			}
			return out
		}
		catRows := func() []questRow {
			var out []questRow
			for _, q := range w.questCatalog(p, w.questLog(p), w.availableQuests(p)) {
				out = append(out, questRow{q.ID, q.Name, q.State, q.Hint})
			}
			return out
		}
		p.setEventDone(4) // 成人礼
		w.setEra(p, Era40)
		// 没东西：日志没有，总览「可做」，提示去找霍奇斯
		if _, ok := find(logRows); ok {
			t.Error("什么都没带不该在任务日志里")
		}
		q, ok := find(catRows)
		if !ok || q.state != "[可做]" || q.name != "[4.0] 讦谯龙任务" || !strings.Contains(q.hint, "霍奇斯") {
			t.Errorf("Era40、成人后总览应是 [4.0] 讦谯龙任务 [可做]（霍奇斯）：%+v", q)
		}
		// 没成人礼：差前置
		p.clearEvent(4)
		if q, _ := find(catRows); q.state != "[差前置]" {
			t.Errorf("没成人礼总览应是差前置：%+v", q)
		}
		p.setEventDone(4)
		// 每一件任务道具都算进行中，提示是阶段指引
		for id := 20215; id <= 20223; id++ {
			w.addItem(p.inv, w.newItem(g.Items[id]))
			q, ok := find(logRows)
			if !ok || q.state != "进行中" || !strings.HasPrefix(q.hint, "当前阶段：") {
				t.Errorf("带着 %d 应是进行中的阶段指引：%+v", id, q)
			}
			if q, _ := find(catRows); q.state != "[进行中]" {
				t.Errorf("带着 %d 总览应是进行中：%+v", id, q)
			}
			w.exTake(p, id, 0, true, func(s string) string { return s })
			if _, ok := find(logRows); ok {
				t.Errorf("交掉 %d 后不该还在日志里", id)
			}
		}
		// 三只人宠
		for _, tn := range []int{961, 953, 962} {
			slot := w.addPet(p, &Pet{TempNo: tn, Level: 79})
			if slot < 0 {
				t.Fatal("宠物栏满了")
			}
			if q, ok := find(logRows); !ok || q.state != "进行中" {
				t.Errorf("带着宠物模板 %d 应是进行中：%+v", tn, q)
			}
			p.pets.Pets[slot] = nil
		}
		// 里奥（76，3.0）和讦谯龙（77，4.0）在总览里各自的版本组、三种状态
		both := func() map[int]questRow {
			m := map[int]questRow{}
			for _, q := range catRows() {
				if q.id == 76 || q.id == 77 {
					m[q.id] = q
				}
			}
			return m
		}
		if m := both(); len(m) != 2 || !strings.HasPrefix(m[76].name, "[3.0]") || !strings.HasPrefix(m[77].name, "[4.0]") || m[76].state != "[可做]" || m[77].state != "[可做]" || m[76].hint == "" || m[77].hint == "" {
			t.Errorf("Era40 成人后 76、77 都应在总览且 [可做]、有提示：%+v", m)
		}
		p.clearEvent(4)
		if m := both(); m[77].state != "[差前置]" || m[77].hint == "" {
			t.Errorf("没成人礼 77 应是 [差前置] 且有提示：%+v", m[77])
		}
		p.setEventDone(4)
		w.setEra(p, Era25)
		if m := both(); m[76].state != "[锁·需3.0]" || m[77].state != "[锁·需4.0]" {
			t.Errorf("2.5 纪元 76、77 应锁着：%+v", m)
		}
		w.setEra(p, Era40)
		// 没到 Era40 锁着，标 4.0
		w.setEra(p, Era25)
		if q, _ := find(catRows); q.state != "[锁·需4.0]" || q.name != "[4.0] 讦谯龙任务" {
			t.Errorf("2.5 纪元应是 [锁·需4.0]：%+v", q)
		}
	})
}

type questRow struct {
	id                int
	name, state, hint string
}

// 捕捉楼层白名单：艾蜜 961 只在庄园 2030、雷诛 953 只在山寨地下 4 楼 31704、讦谯龙 962 只在吉鲁岛小象区 300；
// 还要带着对应的必要道具；楼层、道具缺一不可。
func TestGanCaptureFloors(t *testing.T) {
	w, db, _ := setup(t)
	c, _ := petOwner(t, w, db, "gan_cap", 100, 100)
	id := int(c.ID)
	cases := []struct {
		tid, floor, need int
	}{{961, 2030, 20219}, {953, 31704, 20223}, {962, 300, 20222}}
	for _, k := range []struct{ tid int }{{961}, {953}, {962}} {
		if len(questCaptureFloors[k.tid]) != 1 {
			t.Errorf("模板 %d 应登记一个任务楼层：%v", k.tid, questCaptureFloors[k.tid])
		}
	}
	w.Do(func() {
		p := w.players[id]
		p.pets.Pets = [PetSlots]*Pet{}
		p.pets.Battle, p.pets.Ride = -1, -1
		for _, cs := range cases {
			d := &battle.Fighter{Seed: &battle.PetSeed{TempNo: cs.tid, Capture: true}}
			for _, fl := range []int{2000, 3000, 10202, 2030, 31704, 300, 3009} {
				p.floor = fl
				w.addItem(p.inv, w.newItem(w.game.Items[cs.need]))
				want := fl == cs.floor
				if got := w.canCapture(p, d); got != want {
					t.Errorf("模板 %d 在 %d 层带着道具 %d：canCapture=%v，应为 %v", cs.tid, fl, cs.need, got, want)
				}
				w.exTake(p, cs.need, 0, true, func(s string) string { return s })
			}
			p.floor = cs.floor
			if w.canCapture(p, d) {
				t.Errorf("模板 %d 在任务楼层 %d 没带道具 %d 也能抓", cs.tid, cs.floor, cs.need)
			}
		}
	})
}

// 行商不能卖 20218（柯奥海底隧道通行指南，买了能跳过前两站）；奇努伊通行证 2550 照旧在 2.5 任务行商。
func TestGanMerchantNo20218(t *testing.T) {
	has2550 := false
	for _, m := range psQuestMerchants {
		for _, of := range m.Offers {
			for _, id := range of.Items {
				if id >= 20215 && id <= 20223 {
					t.Errorf("%s 的「%s」不该卖讦谯龙任务道具 %d", m.Name, of.Label, id)
				}
				if id == 2550 && m.FnName == "PSQuestShop25" {
					has2550 = true
				}
			}
		}
	}
	if !has2550 {
		t.Error("奇努伊通行证 2550 应还在 2.5 任务行商")
	}
}

// 霍奇斯、庄董是 4.0 的 NPC：2.5 纪元看不到、说不上话，到 Era40 才看得到。
func TestGanNpcEra(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, _ := setup(t)
	w.PrivateServer = true
	hog := findNPC(t, w, "ExChangeMan", "eden3/gan/hoggies")
	zhuang := findNPC(t, w, "ExChangeMan", "eden3/gan/wuwan")
	if hog.floor != 3000 || hog.x != 94 || hog.y != 60 || zhuang.floor != 3016 || zhuang.x != 31 || zhuang.y != 49 {
		t.Fatalf("霍奇斯应在 3000 (94,60)、庄董在 3016 (31,49)：%d (%d,%d) / %d (%d,%d)", hog.floor, hog.x, hog.y, zhuang.floor, zhuang.x, zhuang.y)
	}
	c, _ := enterPlayer(t, w, db, "gan_era", 100000, 100)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era25)
		for _, n := range []*entity{hog, zhuang} {
			if !w.npcLockedFor(p, n) {
				t.Errorf("2.5 纪元不该看得到 %s", n.npc.Name)
			}
		}
		w.setEra(p, Era40)
		for _, n := range []*entity{hog, zhuang} {
			if w.npcLockedFor(p, n) {
				t.Errorf("Era40 应看得到 %s", n.npc.Name)
			}
		}
	})
}

// 庄董的两处领奖：随机一瓶改点酒（20210 威士忌 / 20211 白兰地 / 20212 高梁酒 / 20213 伏特加），不再是装备、GM 委托书、啤酒。
// 同时走一遍收借据的 2 万石币：不够钱不给收据、也不收东西；够了才换。
func TestGanZhuangDong(t *testing.T) {
	w, db, g := setup(t)
	n := findNPC(t, w, "ExChangeMan", "eden3/gan/wuwan")
	c, cl := besideNPC(t, w, db, "gan_zd", n)
	id := int(c.ID)
	for _, id := range []int{20210, 20211, 20212, 20213, 20220, 20221, 20222} {
		if g.Items[id] == nil {
			t.Fatalf("道具表里没有 %d", id)
		}
	}
	// 资料里的 GetRandItem 只准是四种改点酒
	for _, blk := range strings.Split(n.npc.Arg, "EventEnd") {
		if i := strings.Index(blk, "GetRandItem:"); i >= 0 {
			line := blk[i+len("GetRandItem:"):]
			if j := strings.IndexAny(line, "|\n"); j >= 0 {
				line = line[:j]
			}
			if line != "20210,20211,20212,20213" {
				t.Errorf("GetRandItem 应是四种改点酒，得到 %q", line)
			}
		}
	}
	exChar(w, id, func(e *entity) { e.char.Level = 100; e.setEventDone(4) })

	// 石币不够：不给收据、信和借据都留着
	giveItem(w, id, 20220)
	giveItem(w, id, 20221)
	exChar(w, id, func(e *entity) { e.char.Gold = 500 })
	win, _ := exTalk(w, cl, id, n)
	text := exClickThrough(t, w, cl, id, n, win)
	if !strings.Contains(text, "你身上不够钱耶") {
		t.Errorf("石币不够应说「你身上不够钱耶」：%s", text)
	}
	qsCountNoQs(t, w, id, map[int]int{20220: 1, 20221: 1, 20222: 0})
	var gold int
	exChar(w, id, func(e *entity) { gold = e.char.Gold })
	if gold != 500 {
		t.Errorf("不够钱不该扣石币：%d", gold)
	}
	// 够了：收 2 万、信和借据，给收据
	exChar(w, id, func(e *entity) { e.char.Gold = 30000 })
	win, _ = exTalk(w, cl, id, n)
	exClickThrough(t, w, cl, id, n, win)
	qsCountNoQs(t, w, id, map[int]int{20220: 0, 20221: 0, 20222: 1})
	exChar(w, id, func(e *entity) { gold = e.char.Gold })
	if gold != 10000 {
		t.Errorf("应收 2 万石币：剩 %d", gold)
	}
	// 只有信没借据：口说无凭，不给收据
	exChar(w, id, func(e *entity) { w.exTake(e, 20222, 0, true, func(s string) string { return s }) })
	giveItem(w, id, 20220)
	win, _ = exTalk(w, cl, id, n)
	if win == nil || !strings.Contains(win.Text, "借据不见了吗") {
		t.Fatalf("只有信没借据应说借据不见了：%+v", win)
	}
	exReply(w, cl, id, n, win, BtnOK)
	qsCountNoQs(t, w, id, map[int]int{20220: 1, 20222: 0})

	// 领奖：交讦谯龙（带收据 / 不带收据两段），随机一瓶改点酒。庄董是照资料顺序取第一段成立的，
	// 身上留着没借据的信会一直被「借据不见了吗」那段挡住（原版如此），所以先把信丢掉
	exChar(w, id, func(e *entity) { w.exTake(e, 20220, 0, true, func(s string) string { return s }) })
	hits := map[int]int{}
	for i := 0; i < 24; i++ {
		var slot int
		exChar(w, id, func(e *entity) {
			for k := range e.pets.Pets {
				e.pets.Pets[k] = nil
			}
			e.pets.Battle, e.pets.Ride = -1, -1
			slot = w.addPet(e, &Pet{TempNo: 962, Level: 79})
			if i%2 == 0 {
				w.addItem(e.inv, w.newItem(w.game.Items[20222]))
			}
		})
		if slot < 0 {
			t.Fatal("宠物栏满了")
		}
		win, _ = exTalk(w, cl, id, n)
		exClickThrough(t, w, cl, id, n, win)
		var left int
		exChar(w, id, func(e *entity) {
			for _, p := range e.pets.Pets {
				if p != nil && p.TempNo == 962 {
					left++
				}
			}
		})
		if left != 0 {
			t.Fatalf("第 %d 次：讦谯龙应被庄董收走", i)
		}
		if exCount(w, id, 20222) != 0 {
			t.Fatalf("第 %d 次：收据应被收走", i)
		}
		for _, dr := range []int{20210, 20211, 20212, 20213} {
			if n := exCount(w, id, dr); n > 0 {
				hits[dr] += n
				exChar(w, id, func(e *entity) { w.exTake(e, dr, 0, true, func(s string) string { return s }) })
			}
		}
		for _, bad := range []int{21161, 21162, 21163, 21164, 20599, 20600} {
			if exCount(w, id, bad) != 0 {
				t.Fatalf("第 %d 次：不该拿到 %d", i, bad)
			}
		}
	}
	total := 0
	for _, n := range hits {
		total += n
	}
	if total != 24 {
		t.Errorf("24 次领奖应共拿到 24 瓶改点酒：%v", hits)
	}
	if len(hits) < 2 {
		t.Errorf("随机奖励应不只一种：%v", hits)
	}
}

// 庄董收艾蜜给牙：有没有指南两段都能走，收走 20216–20219（缺的略过）、给 20223；
// 交宠不会收走出战 / 骑乘中的那只（玩家练高了的同模板宠物）：只剩出战的那只时不收、不给牙。
func TestGanEmiHandover(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true // 单机版的交宠（exDelPetsSafe）
	n := findNPC(t, w, "ExChangeMan", "eden3/gan/wuwan")
	c, cl := besideNPC(t, w, db, "gan_emi", n)
	id := int(c.ID)
	exChar(w, id, func(e *entity) { e.char.Level = 100; e.setEventDone(4); w.setEra(e, Era40) })
	count := func(tid int) (k int) {
		exChar(w, id, func(e *entity) {
			for _, p := range e.pets.Pets {
				if p != nil && p.TempNo == tid {
					k++
				}
			}
		})
		return
	}
	reset := func(battle, ride bool, emis ...int) {
		exChar(w, id, func(e *entity) {
			for k := range e.pets.Pets {
				e.pets.Pets[k] = nil
			}
			e.pets.Battle, e.pets.Ride = -1, -1
			for _, lv := range emis {
				slot := w.addPet(e, &Pet{TempNo: 961, Level: lv})
				switch {
				case battle:
					e.pets.Battle, battle = slot, false
				case ride:
					e.pets.Ride, ride = slot, false
				}
			}
		})
	}
	for round, items := range [][]int{{20216, 20217, 20218}, {}} {
		// 0 号格是出战中的同模板宠（练高的 90 级），1 号格才是刚抓的 79 级：只收 79 级那只
		reset(true, false, 90, 79)
		for _, it := range items {
			giveItem(w, id, it)
		}
		win, _ := exTalk(w, cl, id, n)
		exClickThrough(t, w, cl, id, n, win)
		var left *Pet
		exChar(w, id, func(e *entity) { left = e.pets.Pets[0] })
		if count(961) != 1 || left == nil || left.Level != 90 {
			t.Errorf("第 %d 轮：应收走 79 级的艾蜜、留下出战的 90 级那只（剩 %d 只）", round, count(961))
		}
		qsCountNoQs(t, w, id, map[int]int{20216: 0, 20217: 0, 20218: 0, 20219: 0, 20223: 1})
		exChar(w, id, func(e *entity) { w.exTake(e, 20223, 0, true, func(s string) string { return s }) })
	}
	// 骑乘中的也不收
	reset(false, true, 79)
	win, _ := exTalk(w, cl, id, n)
	exClickThrough(t, w, cl, id, n, win)
	if count(961) != 1 || exCount(w, id, 20223) != 0 {
		t.Errorf("骑乘中的艾蜜不该被收走（剩 %d 只、牙 %d）", count(961), exCount(w, id, 20223))
	}
	// 只剩出战中的那只：不收，也不给牙
	reset(true, false, 79)
	win, _ = exTalk(w, cl, id, n)
	exClickThrough(t, w, cl, id, n, win)
	if count(961) != 1 || exCount(w, id, 20223) != 0 {
		t.Errorf("只剩出战中的艾蜜时不该交出（剩 %d 只、牙 %d）", count(961), exCount(w, id, 20223))
	}
}

func qsCountNoQs(t *testing.T, w *World, id int, want map[int]int) {
	t.Helper()
	for item, n := range want {
		if got := exCount(w, id, item); got != n {
			t.Errorf("道具 %d 应有 %d 个：%d", item, n, got)
		}
	}
}

// 庄董照资料顺序取第一个成立的段：身上多一封信（没借据）、留着加加指南、宠物栏另有艾蜜 / 雷诛、宠物设成出战或骑乘，都会挡住交宠。
// 每种组合：指引先说要处理什么 → 不处理庄董真的不收 → 照指引处理后庄董真的收。
func TestGanGuideMatchesZhuangDong(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	n := findNPC(t, w, "ExChangeMan", "eden3/gan/wuwan")
	c, cl := besideNPC(t, w, db, "gan_block", n)
	id := int(c.ID)
	exChar(w, id, func(e *entity) { e.char.Level = 100; e.char.Gold = 90000; e.setEventDone(4); w.setEra(e, Era40) })
	guide := func() (s string) {
		exChar(w, id, func(e *entity) { s = questStageGuides[77](w, e) })
		return
	}
	reset := func(items []int, pets ...[2]int) { // pets: {模板, 1=出战 2=骑乘}
		exChar(w, id, func(e *entity) {
			for it := 20215; it <= 20223; it++ {
				w.exTake(e, it, 0, true, func(s string) string { return s })
			}
			for _, d := range []int{20210, 20211, 20212, 20213} {
				w.exTake(e, d, 0, true, func(s string) string { return s })
			}
			for k := range e.pets.Pets {
				e.pets.Pets[k] = nil
			}
			e.pets.Battle, e.pets.Ride = -1, -1
			for _, it := range items {
				w.addItem(e.inv, w.newItem(g.Items[it]))
			}
			for _, p := range pets {
				slot := w.addPet(e, &Pet{TempNo: p[0], Level: 79})
				switch p[1] {
				case 1:
					e.pets.Battle = slot
				case 2:
					e.pets.Ride = slot
				}
			}
		})
	}
	talk := func() {
		win, _ := exTalk(w, cl, id, n)
		exClickThrough(t, w, cl, id, n, win)
	}
	petCount := func(tid int) (k int) {
		exChar(w, id, func(e *entity) {
			for _, p := range e.pets.Pets {
				if p != nil && p.TempNo == tid {
					k++
				}
			}
		})
		return
	}
	drop := func(it int) {
		exChar(w, id, func(e *entity) { w.exTake(e, it, 0, true, func(s string) string { return s }) })
	}
	mustSay := func(name string, subs ...string) {
		t.Helper()
		got := guide()
		for _, sub := range subs {
			if !strings.Contains(got, sub) {
				t.Errorf("%s：指引应含「%s」：%s", name, sub, got)
			}
		}
	}
	drinks := func() (k int) {
		for _, d := range []int{20210, 20211, 20212, 20213} {
			k += exCount(w, id, d)
		}
		return
	}

	// 1. 讦谯龙 + 多一封信：庄董只回「借据不见了吗」；丢信后收讦谯龙、给酒
	reset([]int{20220}, [2]int{962, 0})
	mustSay("讦谯龙+信", "带着讦谯龙", "先把这封信从道具栏丢掉", "借据不见了吗")
	talk()
	if petCount(962) != 1 || drinks() != 0 {
		t.Fatalf("讦谯龙+信：不处理信庄董不该收讦谯龙（讦谯龙 %d、酒 %d）", petCount(962), drinks())
	}
	drop(20220)
	talk()
	if petCount(962) != 0 || drinks() != 1 {
		t.Fatalf("讦谯龙+信：丢信后庄董应收讦谯龙并给酒（讦谯龙 %d、酒 %d）", petCount(962), drinks())
	}
	// 2. 收据 + 信：先丢信再去抓；抓到（有了讦谯龙）后庄董收
	reset([]int{20222, 20220})
	mustSay("收据+信", "收据", "可抓的讦谯龙", "先把这封信从道具栏丢掉")
	drop(20220)
	if got := guide(); strings.Contains(got, "先把这封信从道具栏丢掉") || !strings.Contains(got, "收据") {
		t.Errorf("收据+信：丢信后只剩收据阶段：%s", got)
	}
	// 3. 艾蜜 + 信
	reset([]int{20220}, [2]int{961, 0})
	mustSay("艾蜜+信", "带着艾蜜", "先把这封信从道具栏丢掉")
	talk()
	if petCount(961) != 1 || exCount(w, id, 20223) != 0 {
		t.Fatalf("艾蜜+信：不处理信庄董不该收艾蜜")
	}
	drop(20220)
	talk()
	if petCount(961) != 0 || exCount(w, id, 20223) != 1 {
		t.Fatalf("艾蜜+信：丢信后庄董应收艾蜜给牙")
	}
	// 4. 雷诛 + 信
	reset([]int{20220}, [2]int{953, 0})
	mustSay("雷诛+信", "带着雷诛", "先把这封信从道具栏丢掉")
	talk()
	if petCount(953) != 1 || exCount(w, id, 20221) != 0 {
		t.Fatalf("雷诛+信：不处理信庄董不该收雷诛")
	}
	drop(20220)
	talk()
	if petCount(953) != 0 || exCount(w, id, 20221) != 1 {
		t.Fatalf("雷诛+信：丢信后庄董应收雷诛给借据")
	}
	// 5. 牙 + 信、庄园指南 + 信：阶段还是抓宠，但要先丢信
	reset([]int{20223, 20220})
	mustSay("牙+信", "有布伊比的牙", "雷诛", "先把这封信从道具栏丢掉")
	reset([]int{20216, 20217, 20218, 20219, 20220})
	mustSay("庄园指南+信", "拿到玛丽娜丝庄园旅游指南", "先把这封信从道具栏丢掉")
	// 6. 只有信：整条线重来
	reset([]int{20220})
	mustSay("只有信", "借据不在身上", "把信从道具栏丢掉", "霍奇斯")
	if got := guide(); strings.Contains(got, "先把这封信从道具栏丢掉") {
		t.Errorf("只有信不该再加挡路提醒（已经说了丢信重来）：%s", got)
	}
	// 7. 讦谯龙 + 留着加加指南：庄董回「拜托你了」；丢掉后收
	reset([]int{20216}, [2]int{962, 0})
	mustSay("讦谯龙+指南", "带着讦谯龙", "加加村旅游指南", "丢掉")
	talk()
	if petCount(962) != 1 {
		t.Fatalf("讦谯龙+加加指南：不该收")
	}
	drop(20216)
	talk()
	if petCount(962) != 0 || drinks() != 1 {
		t.Fatalf("讦谯龙+加加指南：丢掉指南后应收讦谯龙并给酒")
	}
	// 8. 讦谯龙 + 宠物栏里出战中的艾蜜：庄董先选「交艾蜜」那段、艾蜜是出战的不收，讦谯龙交不出；换下来后依次收
	reset(nil, [2]int{961, 1}, [2]int{962, 0})
	mustSay("讦谯龙+出战艾蜜", "带着讦谯龙", "艾蜜或雷诛", "宠物仓库", "换下来")
	talk()
	if petCount(962) != 1 || petCount(961) != 1 || drinks() != 0 {
		t.Fatalf("讦谯龙+出战艾蜜：不该收（讦谯龙 %d、艾蜜 %d、酒 %d）", petCount(962), petCount(961), drinks())
	}
	exChar(w, id, func(e *entity) { e.pets.Battle = -1 }) // 换下来
	talk()                                                // 先收艾蜜、给牙
	talk()                                                // 再收讦谯龙、给酒
	if petCount(962) != 0 || petCount(961) != 0 || drinks() != 1 {
		t.Fatalf("换下来后应依次收走艾蜜、讦谯龙（讦谯龙 %d、艾蜜 %d、酒 %d）", petCount(962), petCount(961), drinks())
	}
	// 9. 艾蜜设成出战 / 骑乘：不收，换下来后收
	for _, mode := range []int{1, 2} {
		reset(nil, [2]int{961, mode})
		mustSay("出战/骑乘艾蜜", "带着艾蜜", "换下来", "不要设出战、不要骑乘")
		talk()
		if petCount(961) != 1 || exCount(w, id, 20223) != 0 {
			t.Fatalf("模式 %d：出战 / 骑乘中的艾蜜庄董不该收", mode)
		}
		exChar(w, id, func(e *entity) { e.pets.Battle, e.pets.Ride = -1, -1 })
		talk()
		if petCount(961) != 0 || exCount(w, id, 20223) != 1 {
			t.Fatalf("模式 %d：换下来后应收艾蜜给牙", mode)
		}
	}
	// 10. 艾蜜 + 手电筒（没有加加指南）：要对话两次（第一次换出加加指南）
	reset([]int{20215}, [2]int{961, 0})
	mustSay("艾蜜+手电筒", "带着艾蜜", "手电筒", "再对话一次")
	talk()
	if petCount(961) != 1 || exCount(w, id, 20216) != 1 {
		t.Fatalf("艾蜜+手电筒：第一次对话应只换出加加指南")
	}
	talk()
	if petCount(961) != 0 || exCount(w, id, 20223) != 1 {
		t.Fatalf("艾蜜+手电筒：第二次对话应收艾蜜给牙")
	}
	// 11. 信 + 借据 + 多一封信：付钱只收一封，指引提醒丢掉；丢掉后找讦谯龙（再抓到后）正常
	reset([]int{20220, 20220, 20221})
	mustSay("两封信+借据", "拿到讦谯龙写的信", "多拿的信", "丢掉")
	talk()
	qsCountNoQs(t, w, id, map[int]int{20220: 1, 20221: 0, 20222: 1})
	mustSay("付完钱剩一封信+收据", "收据", "先把这封信从道具栏丢掉")
}
