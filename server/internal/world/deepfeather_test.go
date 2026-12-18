package world

import (
	"fmt"
	"testing"
)

// 漆黑的深层羽毛（用户 2026-11-30 定）：送到地下 20 楼精灵王面前（精灵王 (31,28)，落点 (31,30)），50 万石币，要先到过精灵王殿。
func TestSikkokuFeather(t *testing.T) {
	w, id, cl := psHallSetup(t, "sikkoku_feather")
	var f psDeepFeatherDef
	for _, d := range psDeepFeathers {
		if d.Floor == sikkokuKingFloor {
			f = d
		}
	}
	if f.Price != 500000 || f.X != 31 || f.Y != 30 {
		t.Fatalf("漆黑羽毛应是 50 万石币、送到 32021 (31,30)：%+v", f)
	}
	for _, d := range psDeepFeathers {
		if d.Floor == sikkokuOldFloor {
			t.Errorf("不该还有送 18 楼的羽毛：%+v", d)
		}
	}
	w.Do(func() {
		p := w.players[id]
		fo := w.game.Floors[sikkokuKingFloor]
		if fo == nil {
			t.Fatal("没有 32021 这一层")
		}
		if x, y, ok := w.nearestWalkable(fo, f.X, f.Y); !ok || x != f.X || y != f.Y {
			t.Fatalf("落点 (%d,%d) 要能站人：得到 (%d,%d) %v", f.X, f.Y, x, y, ok)
		}
		// 没到过、没转生过：不算去过；人物转生过、做过宠物转生的旧存档算去过
		if deepFeatherVisited(p, f, w.loadVisitedFloors(p)) {
			t.Errorf("新人物不该算去过")
		}
		p.char.Trans = 1
		if !deepFeatherVisited(p, f, w.loadVisitedFloors(p)) {
			t.Errorf("转生过的人物到过精灵王面前，应算去过")
		}
		p.char.Trans = 0
		p.setEventNow(71)
		if !deepFeatherVisited(p, f, w.loadVisitedFloors(p)) {
			t.Errorf("做过宠物转生（事件 71）应算去过")
		}
		// 手上还留着的旧 18F 羽毛：用了送到新落点，不再落进封死的那块地
		base := w.game.Items[13062]
		it := w.newItem(base)
		it.Name = "漆黑18F羽毛"
		it.Arg = fmt.Sprintf("DEEPWARP:%d,25,25,%s", sikkokuOldFloor, it.Name)
		slot := w.addItem(p.inv, it)
		cl.take()
		if !w.tryUseCustomPackOrFeather(p, slot) {
			t.Fatal("旧羽毛应能用")
		}
		if p.floor != sikkokuKingFloor || p.x != f.X || p.y != f.Y || p.inv[slot] != nil {
			t.Errorf("旧羽毛应送到 32021 (31,30) 并用掉：%d (%d,%d) %v", p.floor, p.x, p.y, p.inv[slot])
		}
		// 精灵王就在落点正前方隔一格
		king := false
		for _, o := range w.floors[sikkokuKingFloor] {
			if o.npc != nil && o.x == f.X && o.y == f.Y-2 {
				king = true
			}
		}
		if !king {
			t.Errorf("落点 (%d,%d) 正前方隔一格应是精灵王", f.X, f.Y)
		}
	})
}
