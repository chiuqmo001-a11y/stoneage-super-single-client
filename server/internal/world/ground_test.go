package world

import (
	"strings"
	"testing"
	"time"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// groundPair 建两个在同一处的角色：a 面向一格能走的地方，b 站在那一格的旁边。
func groundPair(t *testing.T) (*World, *data.Game, int, int, *fakeClient, *fakeClient, [2]int) {
	t.Helper()
	w, db, g := setup(t)
	ca, cla := petOwner(t, w, db, "dropper", 30, 60)
	cb, clb := petOwner(t, w, db, "picker", 30, 60)
	a, b := int(ca.ID), int(cb.ID)
	var tile [2]int
	w.Do(func() {
		e := w.players[a]
		f := w.game.Floors[e.floor]
		for d, m := range MOVE {
			x, y := e.x+m[0], e.y+m[1]
			if w.game.Tiles.Walkable(f, x, y) {
				e.dir, tile = d, [2]int{x, y}
				break
			}
		}
		// b 站在 a 的脚下，面向那一格
		pb := w.players[b]
		pb.x, pb.y, pb.dir = e.x, e.y, e.dir
		w.refreshView(pb)
		w.refreshView(e)
	})
	cla.take()
	clb.take()
	return w, g, a, b, cla, clb, tile
}

// 丢道具（CHAR_DropItem）：放在面前那格，附近的人看得到；别人能捡（ITEMUP=1），捡到说"拾获"；20 秒后没人捡就消失。
func TestGroundItem(t *testing.T) {
	w, _, a, b, _, clb, tile := groundPair(t)
	giveItem(w, a, 13088)
	slot := -1
	w.Do(func() {
		for i, it := range w.players[a].inv {
			if it != nil && it.ID == 13088 {
				slot = i
			}
		}
	})
	w.ItemDrop(a, slot)
	app, ok := find[*proto.ObjAppear](clb.take())
	if !ok || app.Objs[0].Kind != "item" || app.Objs[0].X != tile[0] || app.Objs[0].Y != tile[1] {
		t.Fatalf("道具应放在面前那格：%+v %v", app, tile)
	}
	w.Do(func() {
		if w.players[a].inv[slot] != nil {
			t.Error("丢了的道具应离开道具栏")
		}
	})
	var dir int
	w.Do(func() { dir = w.players[b].dir })
	w.PickUp(b, dir)
	if !strings.Contains(fmtMsgs(clb.take()), "拾获 ") {
		t.Fatal("别人也能捡")
	}
	w.Do(func() {
		got := false
		for _, it := range w.players[b].inv {
			got = got || it != nil && it.ID == 13088
		}
		if !got {
			t.Error("捡到的道具应进道具栏")
		}
	})
	// 放太久就消失
	giveItem(w, a, 13088)
	w.ItemDrop(a, slot)
	clb.take()
	w.Do(func() {
		start := time.Now()
		w.now = func() time.Time { return start.Add(itemDeleteTime + time.Second) }
		w.sweepGround()
	})
	if _, ok := find[*proto.ObjDisappear](clb.take()); !ok {
		t.Error("放了 20 秒的道具应消失")
	}
}

// 丢石币（CHAR_DropMoney）：同一格合起来；捡起来加到身上。
func TestGroundGold(t *testing.T) {
	w, _, a, b, _, clb, _ := groundPair(t)
	w.Do(func() { w.players[a].char.Gold = 1000 })
	w.GoldDrop(a, 300)
	w.GoldDrop(a, 200)
	w.GoldDrop(a, 5000) // 不够就不丢
	n := 0
	w.Do(func() {
		for _, o := range w.floors[w.players[a].floor] {
			if o.kind == "gold" {
				n++
				if o.ground.gold != 500 || o.name != "500 Stone" {
					t.Errorf("同一格的石币应合起来：%+v", o.ground)
				}
			}
		}
		if w.players[a].char.Gold != 500 {
			t.Errorf("身上应剩 500：%d", w.players[a].char.Gold)
		}
	})
	if n != 1 {
		t.Fatalf("应只有一堆石币：%d", n)
	}
	clb.take()
	var dir int
	w.Do(func() { dir = w.players[b].dir })
	w.PickUp(b, dir)
	if !strings.Contains(fmtMsgs(clb.take()), "拾获 500 Stone") {
		t.Error("应捡到 500 Stone")
	}
}

// 丢宠物（_PET_dropPet）：放在地上，只有丢的人能捡回来（PETUP=0）。
func TestGroundPet(t *testing.T) {
	w, g, a, b, cla, clb, _ := groundPair(t)
	slot := givePet(t, w, a, petEnemy(t, g, 1), 5)
	w.PetDrop(a, slot)
	app, ok := find[*proto.ObjAppear](clb.take())
	if !ok || app.Objs[0].Kind != "pet" || app.Objs[0].Level != 5 {
		t.Fatalf("宠物应放在地上：%+v", app)
	}
	var dir int
	w.Do(func() { dir = w.players[b].dir })
	w.PickUp(b, dir)
	if !strings.Contains(fmtMsgs(clb.take()), "无法拾获该宠物。") {
		t.Error("别人的宠物捡不起来")
	}
	cla.take()
	w.Do(func() { dir = w.players[a].dir })
	w.PickUp(a, dir)
	if !strings.Contains(fmtMsgs(cla.take()), "拾获 ") {
		t.Fatal("丢的人能捡回来")
	}
	w.Do(func() {
		if w.players[a].pets.Pets[0] == nil {
			t.Error("宠物应回到宠物栏")
		}
	})
}

// 外挂的自动丢肉、自动清包（聊天指令 /trash <格位>）：整叠一次销毁，不落到地上；
// 经验之壶不销毁，装备栏的格位、空格、乱写的格位都不处理。
// 以前自动丢走的是丢到地上那条路：一叠一次只丢一个，身边八格占满后就丢不出去，背包被肉塞满。
func TestTrashItemWholePile(t *testing.T) {
	w, _, a, _, cla, clb, _ := groundPair(t)
	meat, pot := -1, -1
	w.Do(func() {
		p := w.players[a]
		for i := data.EquipSlots; i < data.ItemSlots; i++ {
			if p.inv[i] != nil {
				continue
			}
			if meat < 0 {
				meat = i
				p.inv[i] = &Item{ID: 13088, Pile: 7}
			} else if pot < 0 {
				pot = i
				p.inv[i] = &Item{ID: expPotItemID, Pile: 1}
				break
			}
		}
	})
	if meat < 0 || pot < 0 {
		t.Fatal("背包里找不到两个空格")
	}
	cla.take()
	clb.take()
	w.Do(func() {
		p := w.players[a]
		for _, cmd := range []string{"/trash", "/trash x", "/trash -1", "/trash 0", "/trash 999"} {
			if !w.handleCloneAndWarpCmd(p, cmd) {
				t.Errorf("%q 应当被当成指令吃掉，不能当聊天说出去", cmd)
			}
		}
		if p.inv[meat] == nil || p.inv[meat].Pile != 7 {
			t.Fatal("乱写的格位不该动到背包")
		}
		w.handleCloneAndWarpCmd(p, "/trash "+itoa(pot))
		if p.inv[pot] == nil {
			t.Error("经验之壶不能被销毁")
		}
		w.handleCloneAndWarpCmd(p, "/trash "+itoa(meat))
		if p.inv[meat] != nil {
			t.Errorf("整叠应当一次销毁，还剩 %+v", p.inv[meat])
		}
	})
	if _, ok := find[*proto.ObjAppear](clb.take()); ok {
		t.Error("销毁的道具不该出现在地上")
	}
	// 战斗中先记下、不动背包，这一场收场时才销毁；按道具本身认，那一格换了别的东西就不动
	w.Do(func() {
		p := w.players[a]
		m1, m2 := &Item{ID: 13088, Pile: 3}, &Item{ID: 13088, Pile: 2}
		p.inv[meat], p.inv[pot] = m1, m2
		p.fight = &fight{}
		if !w.trashItem(p, meat) || !w.trashItem(p, meat) || !w.trashItem(p, pot) {
			t.Error("战斗中应当记下来")
		}
		if p.inv[meat] != m1 || p.inv[pot] != m2 || len(p.trashQueue) != 2 {
			t.Errorf("战斗中不该动背包，也不该重复记：%d", len(p.trashQueue))
		}
		other := &Item{ID: 13088, Pile: 1}
		p.inv[pot] = other // 战斗里那一格换成了别的道具
		p.fight = nil
		w.flushTrash(p)
		if p.inv[meat] != nil || p.inv[pot] != other || p.trashQueue != nil {
			t.Error("收场后只销毁记下的那一件，换过的格子不动")
		}
		// 交易中不处理
		p.trade = &trade{}
		if w.trashItem(p, pot) || p.inv[pot] != other {
			t.Error("交易中不该销毁")
		}
		p.trade = nil
	})
}

// 原地遇敌「够数就停」（/eo stopitem <道具名> <件数>）：战斗收场后那种道具够数了就关原地遇敌并通知客户端；
// 不够数不停；停一次就失效；/eo stopitem off 取消。按件数认，不看空位（背包里别的东西再多也不影响）。
func TestStayStopItem(t *testing.T) {
	w, _, a, _, cla, _, _ := groundPair(t)
	var name string
	w.Do(func() {
		p := w.players[a]
		name = w.itemName(&Item{ID: 13088})
		if !w.handleStayCmd(p, "/eo stopitem "+name+" 3") {
			t.Fatal("/eo stopitem 应当被当成指令")
		}
		if p.stayStopItem != name || p.stayStopCount != 3 {
			t.Fatalf("没记下：%q %d", p.stayStopItem, p.stayStopCount)
		}
		p.stay = true
		free := []int{}
		for i := data.EquipSlots; i < data.ItemSlots && len(free) < 3; i++ {
			if p.inv[i] == nil {
				free = append(free, i)
			}
		}
		p.inv[free[0]] = &Item{ID: 13088, Pile: 2}
		w.stayStopCheck(p)
		if !p.stay || p.stayStopCount != 3 {
			t.Error("2 个不够 3 个，不该停")
		}
		p.inv[free[1]] = &Item{ID: 13088, Pile: 1}
		w.stayStopCheck(p)
		if p.stay || p.stayStopCount != 0 {
			t.Error("够 3 个应当关原地遇敌，并且失效")
		}
		// 取消
		w.handleStayCmd(p, "/eo stopitem "+name+" 1")
		w.handleStayCmd(p, "/eo stopitem off")
		p.stay = true
		w.stayStopCheck(p)
		if !p.stay {
			t.Error("取消之后不该再停")
		}
		p.stay = false
	})
	msgs := cla.take()
	if se, ok := find[*proto.StayEncount](msgs); !ok || se.On {
		t.Errorf("应当通知客户端原地遇敌已关：%+v", se)
	}
	if !strings.Contains(fmtMsgs(msgs), "停止原地遇敌") {
		t.Error("应当说一句停了")
	}
}

// 捡取药水与材料时，应合并进背包中同编号的堆叠，而不是占用新格位。
func TestGroundPickupStacksPotionsAndMaterials(t *testing.T) {
	w, g, _, picker, _, clb, _ := groundPair(t)
	const potionID, materialID = 990001, 990002
	g.Items[potionID] = &data.ItemDef{ID: potionID, Name: "测试药水", Type: data.ItemOther, UseFunc: "ITEM_useRecovery", MaxPile: 999}
	g.Items[materialID] = &data.ItemDef{ID: materialID, Name: "测试材料", Type: data.ItemOther, CanMergeFrom: true, MaxPile: 999}

	var floor, x, y, dir int
	w.Do(func() {
		e := w.players[picker]
		floor, x, y, dir = e.floor, e.x, e.y, -1
		e.inv[data.EquipSlots] = &Item{ID: potionID, Pile: 4}
		e.inv[data.EquipSlots+1] = &Item{ID: materialID, Pile: 6}
		w.putGround(floor, x, y, "item", "测试药水", 1, &ground{item: &Item{ID: potionID, Pile: 3}})
		w.putGround(floor, x, y, "item", "测试材料", 1, &ground{item: &Item{ID: materialID, Pile: 5}})
	})
	clb.take()
	w.PickUp(picker, dir)
	w.PickUp(picker, dir)
	w.Do(func() {
		e := w.players[picker]
		if got := e.inv[data.EquipSlots].count(); got != 7 {
			t.Errorf("药水应由 4 堆叠为 7，得到 %d", got)
		}
		if got := e.inv[data.EquipSlots+1].count(); got != 11 {
			t.Errorf("材料应由 6 堆叠为 11，得到 %d", got)
		}
	})
}
