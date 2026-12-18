package world

import (
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 玛蕾菲雅（MM）按原版：灵石项链（ITEM_useOtherEditBase）、三种扣点（Pet_Check_Die、20 的倍数级、非原主人升级）、
// 愿藏的祖母镶项链（king/event69_7）、灵石要带项链 19624 才遇得到的四色精灵王人龙（group 830..833）。

// mmChat 取出宠物（或任何人）说的话。
func mmChat(msgs []proto.Message) []string {
	var out []string
	for _, m := range msgs {
		if c, ok := m.(*proto.ChatMsg); ok {
			out = append(out, c.From+"："+c.Text)
		}
	}
	return out
}

func allocSum(a [4]int) int { return a[0] + a[1] + a[2] + a[3] }

// 灵石项链：腕耐敏体（Alloc[1,2,3,0]）加上道具的攻防敏 HP 修正，夹 0..50；74 级以上或不是 MM 不生效，但道具都用掉。
func TestMarefiaNecklace(t *testing.T) {
	w, db, g := setup(t)
	for _, id := range []int{19629, 19630, 19631, 19632, 19672, 19675, 19687} {
		if d := g.Items[id]; d == nil || d.UseFunc != "ITEM_useOtherEditBase" {
			t.Fatalf("灵石项链 %d 应是 ITEM_useOtherEditBase：%+v", id, d)
		}
	}
	// 资料：地灵（19629）防 +2、水灵（19630）HP +2、火灵（19631）攻 +2、风灵（19632）敏 +2
	if g.Items[19629].Mods[data.ModDef] != [2]int{2, 2} || g.Items[19630].Mods[data.ModHP] != [2]int{2, 2} ||
		g.Items[19631].Mods[data.ModAtk] != [2]int{2, 2} || g.Items[19632].Mods[data.ModQuick] != [2]int{2, 2} {
		t.Fatal("四色灵石项链的修正与原版资料不符")
	}
	c, cl := petOwner(t, w, db, "necklace", 30, 60)
	id := int(c.ID)
	mm := enemyPet(t, w, 1479, 30, c.ID)
	other := enemyPet(t, w, petEnemy(t, g, 1).ID, 30, c.ID)
	mmSlot, otherSlot := -1, -1
	w.Do(func() {
		p := w.players[id]
		mmSlot = w.addPet(p, mm)
		otherSlot = w.addPet(p, other)
	})
	use := func(it *Item, target int) []proto.Message {
		slot := -1
		w.Do(func() { slot = w.addItem(w.players[id].inv, it) })
		cl.take()
		w.ItemUse(id, slot, target)
		msgs := cl.take()
		w.Do(func() {
			if w.players[id].inv[slot] != nil {
				t.Errorf("项链 %d 用了应该消失", it.ID)
			}
		})
		return msgs
	}
	newIt := func(id int) *Item {
		var it *Item
		w.Do(func() { it = w.newItem(g.Items[id]) })
		return it
	}

	// 地灵项链：耐 49 + 2 → 夹到 50
	w.Do(func() { mm.Alloc = [4]int{10, 20, 49, 30} })
	texts := strings.Join(mmChat(use(newIt(19629), mmSlot+1)), "|")
	if mm.Alloc != [4]int{10, 20, 50, 30} {
		t.Fatalf("地灵项链应加耐、夹 50：%v", mm.Alloc)
	}
	if !strings.Contains(texts, "好美丽的项链") || !strings.Contains(texts, "耐久力成长率 已经达到最高了") {
		t.Errorf("MM 应说收到项链、耐久力达到最高：%s", texts)
	}

	// 风灵项链 19687：敏 -2 → 从 1 夹到 0
	w.Do(func() { mm.Alloc = [4]int{10, 20, 30, 1} })
	texts = strings.Join(mmChat(use(newIt(19687), mmSlot+1)), "|")
	if mm.Alloc != [4]int{10, 20, 30, 0} || !strings.Contains(texts, "速度成长率 已经为零了") {
		t.Fatalf("风灵项链 19687 应扣敏、最低 0：%v %s", mm.Alloc, texts)
	}

	// 火灵项链 19680：攻 +2（略为提高）、防 -1（略为减少）；修正 +3 的道具说「大幅提高」
	w.Do(func() { mm.Alloc = [4]int{10, 20, 30, 40} })
	texts = strings.Join(mmChat(use(newIt(19680), mmSlot+1)), "|")
	if mm.Alloc != [4]int{10, 22, 29, 40} || !strings.Contains(texts, "腕力成长率 略为提高") || !strings.Contains(texts, "耐久力成长率 略为减少") {
		t.Fatalf("火灵项链 19680 应腕 +2、耐 -1：%v %s", mm.Alloc, texts)
	}
	big := newIt(19630)
	big.Mods[data.ModHP] = 3
	texts = strings.Join(mmChat(use(big, mmSlot+1)), "|")
	if mm.Alloc[0] != 13 || !strings.Contains(texts, "体力成长率 大幅提高") {
		t.Fatalf("HP 修正 +3 应体 +3、说大幅提高：%v %s", mm.Alloc, texts)
	}

	// 74 级以上：不生效、不说话，项链照样用掉
	w.Do(func() { mm.Level, mm.Alloc = 74, [4]int{10, 10, 10, 10} })
	texts = strings.Join(mmChat(use(newIt(19631), mmSlot+1)), "|")
	if mm.Alloc != [4]int{10, 10, 10, 10} || texts != "" {
		t.Fatalf("74 级的 MM 用项链不该变化：%v %s", mm.Alloc, texts)
	}
	// 别的宠物、对自己用：不生效，项链也用掉
	before := other.Alloc
	use(newIt(19631), otherSlot+1)
	use(newIt(19631), 0)
	if other.Alloc != before {
		t.Fatalf("项链对别的宠物不该生效：%v → %v", before, other.Alloc)
	}
}

// 20 的倍数级（升级前的等级）升级时随机扣 3 点；非原主人带着升级每级四项各扣 2..10 并说话；旧档没记主人的当作现在的主人。
func TestMarefiaLevelUpLoss(t *testing.T) {
	w, db, _ := setup(t)
	c, cl := petOwner(t, w, db, "mmlevel", 80, 60)
	id := int(c.ID)
	mm := enemyPet(t, w, 1479, 19, c.ID)
	mm.LimitLevel = 79
	w.Do(func() { w.addPet(w.players[id], mm) })
	gain := func(levels int) []string {
		w.Do(func() {
			need := 0
			for i := 0; i < levels; i++ {
				need += w.game.Battle.NextLevelExp(mm.Level + i)
			}
			mm.Exp = 0
			w.petGainExp(w.players[id], mm, need)
		})
		return mmChat(cl.take())
	}

	// 19 → 20：升级前 19 级，不扣
	w.Do(func() { mm.Alloc = [4]int{30, 30, 30, 30} })
	gain(1)
	if mm.Level != 20 || mm.Alloc != [4]int{30, 30, 30, 30} {
		t.Fatalf("19→20 不该扣：Lv%d %v", mm.Level, mm.Alloc)
	}
	// 20 → 21：扣 3 点（可能同一项）
	gain(1)
	if mm.Level != 21 || allocSum(mm.Alloc) != 117 {
		t.Fatalf("20→21 应共扣 3 点：Lv%d %v", mm.Level, mm.Alloc)
	}
	// 40 → 41 时成长率是 0 的不会变负
	w.Do(func() { mm.Level, mm.Alloc = 40, [4]int{0, 0, 0, 1} })
	gain(1)
	if mm.Level != 41 || mm.Alloc[0] != 0 || mm.Alloc[1] != 0 || mm.Alloc[2] != 0 || mm.Alloc[3] > 1 {
		t.Fatalf("40→41 扣点最低 0：%v", mm.Alloc)
	}

	// 不是原主人带着升级也不扣（用户定：交易给谁谁就是主人），也不说「我不认识你呀」
	w.Do(func() { mm.Level, mm.Owner, mm.Alloc = 30, c.ID+999, [4]int{40, 40, 40, 40} })
	texts := gain(2)
	if mm.Alloc != [4]int{40, 40, 40, 40} {
		t.Errorf("非原主人升级不该扣点：%v", mm.Alloc)
	}
	if strings.Contains(strings.Join(texts, "|"), "我不认识你呀") {
		t.Errorf("不该再说「我不认识你呀」：%q", texts)
	}

	// 旧档 Owner 0：一样不扣
	w.Do(func() { mm.Level, mm.Owner, mm.Alloc = 30, 0, [4]int{40, 40, 40, 40} })
	gain(1)
	if mm.Alloc != [4]int{40, 40, 40, 40} {
		t.Fatalf("没记主人的 MM 升级不该扣：%v", mm.Alloc)
	}

	// 别的宠物不受影响
	w.Do(func() {
		p := petFromFighter(enemyFighter(w, w.game.Battle.Enemies[mm.EnemyID], 20, 15), c.ID+999)
		p.TempNo, p.Level, p.Alloc = 1, 20, [4]int{30, 30, 30, 30}
		w.marefiaLevelUpLoss(w.players[id], p, 20)
		if p.Alloc != [4]int{30, 30, 30, 30} {
			t.Errorf("不是 MM 不该扣：%v", p.Alloc)
		}
	})
}

// 祖母给的 MM 记着拿到的人当主人（原版 ENEMY_createPetFromEnemyIndex 设 OWNERCDKEY）。
func TestNPCGivenPetOwner(t *testing.T) {
	w, db, _ := setup(t)
	c, _ := petOwner(t, w, db, "mmgift", 30, 60)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		if !w.exGetPet(p, "1479", 0) {
			t.Fatal("应拿到玛蕾菲雅")
		}
		for _, pet := range p.pets.Pets {
			if pet != nil && pet.TempNo == transPetRebel && pet.Owner != c.ID {
				t.Fatalf("NPC 给的 MM 主人应是拿到的人：%d", pet.Owner)
			}
		}
	})
}

// 战斗中倒下（Pet_Check_Die）：体扣 1..8、腕耐敏各扣 1..4，夹 0..50；忠诚度修正 ×95%。只有模板 718。
func TestMarefiaDeathLoss(t *testing.T) {
	w, db, g := setup(t)
	c, _ := petOwner(t, w, db, "mmdie", 30, 100)
	id := int(c.ID)
	mm := enemyPet(t, w, 1479, 30, c.ID)
	mm.Alloc, mm.ModAI = [4]int{50, 50, 2, 50}, 100
	ene := petEnemy(t, g, 1)
	w.Do(func() {
		e := w.players[id]
		e.pets.Battle = w.addPet(e, mm)
		f := enemyFighter(w, ene, 1, battle.EnemySlot(0))
		f.Tactics, f.HP, f.MaxHP = "gu:1", 100000, 100000
		w.startBattleWith(e, []*battle.Fighter{f}, nil, nil)
		if e.fight == nil || e.fight.pet < 0 {
			t.Fatal("MM 应出战")
		}
		e.fight.b.F[e.fight.slot+5].HP = 0 // MM 倒下
		w.settlePet(e, e.fight)
	})
	if mm.Alloc[0] < 42 || mm.Alloc[0] > 49 || mm.Alloc[1] < 46 || mm.Alloc[1] > 49 || mm.Alloc[2] > 1 || mm.Alloc[3] < 46 || mm.Alloc[3] > 49 {
		t.Fatalf("MM 倒下：体应扣 1..8、腕耐敏各扣 1..4、最低 0：%v", mm.Alloc)
	}
	if mm.ModAI != 95 {
		t.Fatalf("MM 倒下忠诚度修正应 ×95%%：%d", mm.ModAI)
	}
	// 超过 50 的（旧档）倒下后夹回 50；不是 718 的不扣
	w.Do(func() {
		p := &Pet{TempNo: transPetRebel, Alloc: [4]int{70, 70, 70, 70}, ModAI: 40}
		w.marefiaDeathLoss(p)
		if p.Alloc != [4]int{50, 50, 50, 50} || p.ModAI != 38 {
			t.Errorf("应夹在 50、忠诚度修正 40→38：%v %d", p.Alloc, p.ModAI)
		}
		q := &Pet{TempNo: transPetRebl2, Alloc: [4]int{30, 30, 30, 30}, ModAI: 40}
		w.marefiaDeathLoss(q)
		if q.Alloc != [4]int{30, 30, 30, 30} || q.ModAI != 40 {
			t.Errorf("Pet_Check_Die 只认 718：%v %d", q.Alloc, q.ModAI)
		}
	})
}

// 愿藏的祖母（king/event69_7）：带项链 19624 + 一颗灵石 → 收走灵石、随机给五档灵石项链之一（项链 19624 留着）；
// 身上已有灵石项链时拒绝。
func TestGrandmaSpiritNecklace(t *testing.T) {
	w, db, g := setup(t)
	var gma *entity
	w.Do(func() {
		for _, es := range w.floors {
			for _, e := range es {
				if e.npc == nil || e.npc.Function != "ExChangeMan" {
					continue
				}
				for _, a := range e.npc.Args {
					if strings.HasSuffix(a, "king/event69_7") {
						gma = e
					}
				}
			}
		}
	})
	if gma == nil {
		t.Fatal("没有摆放愿藏的祖母（king/event69_7）")
	}
	stones := []struct {
		stone int
		out   []int
		name  string
	}{
		{19625, []int{19629, 19672, 19673, 19674, 19675}, "地灵石"},
		{19626, []int{19630, 19676, 19677, 19678, 19679}, "水灵石"},
		{19627, []int{19631, 19680, 19681, 19682, 19683}, "火灵石"},
		{19628, []int{19632, 19684, 19685, 19686, 19687}, "风灵石"},
	}
	for i, s := range stones {
		c, cl := besideNPC(t, w, db, "grandma"+string(rune('a'+i)), gma)
		id := int(c.ID)
		exChar(w, id, func(p *entity) {
			for _, ev := range []int{4, 69, 70} {
				p.setEventDone(ev)
			}
		})
		giveItem(w, id, 19624)
		giveItem(w, id, s.stone)
		win, _ := exTalk(w, cl, id, gma)
		if win == nil || !strings.Contains(win.Text, "这就是"+s.name) {
			t.Fatalf("%s：祖母应问要不要镶：%+v", s.name, win)
		}
		exFinish(w, cl, id, gma, win)
		got := 0
		for _, o := range s.out {
			got += exCount(w, id, o)
		}
		if got != 1 || exCount(w, id, s.stone) != 0 || exCount(w, id, 19624) != 1 {
			t.Fatalf("%s：应收走灵石、给一条灵石项链、19624 留着：项链 %d 灵石 %d 19624 %d", s.name, got, exCount(w, id, s.stone), exCount(w, id, 19624))
		}
		// 已有灵石项链，再带灵石来：拒绝
		giveItem(w, id, s.stone)
		win, _ = exTalk(w, cl, id, gma)
		if win == nil || !strings.Contains(win.Text, "你已经有一条灵石项链了") || exCount(w, id, s.stone) != 1 {
			t.Fatalf("%s：已有灵石项链应拒绝：%+v", s.name, win)
		}
	}
	_ = g
}

// 四色精灵王人龙（敌人 1661..1664，掉地 / 水 / 火 / 风灵石）：遇敌组 830..833 要身上带项链 19624 才会出现。
func TestSpiritStoneEncounterNeedsNecklace(t *testing.T) {
	_, _, g := setup(t)
	drops := map[int]int{1661: 19625, 1662: 19626, 1663: 19627, 1664: 19628}
	for eid, item := range drops {
		en := g.Battle.Enemies[eid]
		// 原版 150‰；用户 2026-11-29 定：喂满一只玛蕾菲雅要控制在一小时内，掉率调到 250‰（同时祖母的品质分布调好一些，见下面的测试）
		if en == nil || en.Items[0] != item || en.ItemProbs[0] != 250 {
			t.Fatalf("敌人 %d 应以 250‰ 掉 %d：%+v", eid, item, en)
		}
	}
	groupEnemy := map[int]int{830: 1661, 831: 1662, 832: 1663, 833: 1664}
	for gid, eid := range groupEnemy {
		gr := g.Battle.Groups[gid]
		if gr == nil || gr.AppearItem != 19624 {
			t.Fatalf("遇敌组 %d 应要项链 19624 才出现：%+v", gid, gr)
		}
		var area *data.EncountArea
		for i := range g.Battle.Areas {
			a := &g.Battle.Areas[i]
			for _, x := range a.Groups {
				if x == gid && a.ProbMax > 0 {
					area = a
				}
			}
		}
		if area == nil {
			t.Fatalf("没有区域会遇到遇敌组 %d", gid)
		}
		if floorRequiredEra(area.Floor) != Era25 {
			t.Errorf("遇敌组 %d 的楼层 %d 应 2.5 就能去", gid, area.Floor)
		}
		rnd := rand.New(rand.NewPCG(uint64(gid), 7))
		seen := func(has func(int) bool) bool {
			for i := 0; i < 2000; i++ {
				for _, s := range battle.PickEnemies(g.Battle, area, rnd, has) {
					if s.Enemy.ID == eid {
						return true
					}
				}
			}
			return false
		}
		if seen(nil) || seen(func(int) bool { return false }) {
			t.Errorf("没带项链不该遇到敌人 %d（楼层 %d）", eid, area.Floor)
		}
		if !seen(func(id int) bool { return id == 19624 }) {
			t.Errorf("带着项链应遇得到敌人 %d（楼层 %d）", eid, area.Floor)
		}
	}
}

// 单机版 2026-11-28：做过一次宠物转生（事件 71）而没做二代玛蕾菲雅任务（事件 180）的人，原版的祖母只说「幸好有你才让她又和光明精灵王见面了」、
// 祖父只说「真是辛苦你让玛蕾菲雅和光明精灵王重聚了」，不再镶灵石、不看品质——可是单机版玛蕾菲雅在精华专柜买得到、项链在任务行商免费领，
// 玩家打了一堆灵石却换不成项链。king/event69_7、event69_3 把那两段挪到了镶项链 / 看品质之后：带着东西来照样办，没带时还是那句话。
func TestGrandparentsStillServeAfterPetTrans(t *testing.T) {
	w, db, _ := setup(t)
	find := func(key string) *entity {
		var out *entity
		w.Do(func() {
			for _, es := range w.floors {
				for _, e := range es {
					if e.npc == nil || e.npc.Function != "ExChangeMan" {
						continue
					}
					for _, a := range e.npc.Args {
						if strings.HasSuffix(a, key) {
							out = e
						}
					}
				}
			}
		})
		if out == nil {
			t.Fatalf("没有摆放 %s", key)
		}
		return out
	}
	gma, gpa := find("king/event69_7"), find("king/event69_3")
	prep := func(name string, n *entity) (int, *fakeClient) {
		c, cl := besideNPC(t, w, db, name, n)
		id := int(c.ID)
		exChar(w, id, func(p *entity) {
			for _, ev := range []int{4, 69, 70} {
				p.setEventDone(ev)
			}
			p.setEventNow(71) // 宠物转生之后的状态（transmigration.go：setEventNow(71)）
		})
		return id, cl
	}
	// 祖母：带项链加灵石 → 照样镶
	id, cl := prep("gp71a", gma)
	giveItem(w, id, 19624)
	giveItem(w, id, 19627)
	win, _ := exTalk(w, cl, id, gma)
	if win == nil || !strings.Contains(win.Text, "这就是火灵石") {
		t.Fatalf("转生过一次的人带项链和火灵石：祖母应问要不要镶：%+v", win)
	}
	exFinish(w, cl, id, gma, win)
	got := 0
	for _, o := range []int{19631, 19680, 19681, 19682, 19683} {
		got += exCount(w, id, o)
	}
	if got != 1 || exCount(w, id, 19627) != 0 || exCount(w, id, 19624) != 1 {
		t.Fatalf("应收走火灵石、给一条火灵项链、19624 留着：项链 %d 灵石 %d 19624 %d", got, exCount(w, id, 19627), exCount(w, id, 19624))
	}
	// 祖母：带着项链、没有灵石也没有灵石项链 → 还是原来那句话
	id2, cl2 := prep("gp71b", gma)
	giveItem(w, id2, 19624)
	if win, _ := exTalk(w, cl2, id2, gma); win == nil || !strings.Contains(win.Text, "和光明精灵王见面了") {
		t.Fatalf("转生过一次、没带灵石：祖母应说原来那句话：%+v", win)
	}
	// 祖父：五档项链各说各的品质
	says := map[int]string{19629: "这是很好的宝石", 19676: "还好嘛", 19681: "普普通通", 19686: "质地有点差", 19675: "质地很差"}
	i := 0
	for item, want := range says {
		pid, pcl := prep("gp71g"+string(rune('a'+i)), gpa)
		i++
		giveItem(w, pid, item)
		if win, _ := exTalk(w, pcl, pid, gpa); win == nil || !strings.Contains(win.Text, want) {
			t.Fatalf("转生过一次的人带灵石项链 %d：祖父应说「%s」：%+v", item, want, win)
		}
	}
	// 祖父：什么都没带 → 还是原来那句话
	pid, pcl := prep("gp71z", gpa)
	if win, _ := exTalk(w, pcl, pid, gpa); win == nil || !strings.Contains(win.Text, "和光明精灵王重聚了") {
		t.Fatalf("转生过一次、没带灵石项链：祖父应说原来那句话：%+v", win)
	}
}

// 愿藏的祖母镶项链的品质分布（king/event69_7 的 GetRandItem，九个名额）：很好 2、还好 3、普通 2、稍差 1、很差 1。
// 原版是 1、2、3、2、1；用户 2026-11-29 定：喂满一只零石的玛蕾菲雅要控制在一小时以内（原来要 100~130 分钟），
// 所以品质调好一些、灵兽掉率 150‰ → 250‰，两处都只收敛地调，不改每条项链加减多少点。四种灵石分布一样。
func TestSpiritNecklaceQualityOdds(t *testing.T) {
	raw, err := os.ReadFile("../../../gamedata/npc/king/event69_7")
	if err != nil {
		t.Skip("读不到祖母的事件文件：", err)
	}
	rows := 0
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "GetRandItem:") {
			continue
		}
		rows++
		ids := strings.Split(strings.TrimPrefix(line, "GetRandItem:"), ",")
		if len(ids) != 9 {
			t.Fatalf("应当是九个名额：%s", line)
		}
		// 前五个依次是 很好、还好、普通、稍差、很差 各一条
		cnt := map[string]int{}
		for _, id := range ids {
			cnt[id]++
		}
		got := [5]int{cnt[ids[0]], cnt[ids[1]], cnt[ids[2]], cnt[ids[3]], cnt[ids[4]]}
		if got != [5]int{2, 3, 2, 1, 1} {
			t.Errorf("品质分布应是 很好 2、还好 3、普通 2、稍差 1、很差 1：%v（%s）", got, line)
		}
	}
	if rows != 4 {
		t.Errorf("地水火风应各有一行：%d", rows)
	}
}
