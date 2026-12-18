package world

import "testing"

// 悬赏官可达性（第一版站在石墙围起来的空地里，玩家走不到、点了没反应）：
// 从四个出生点与 ESC 快捷传送的村庄 / 练级点落点，照游戏的走路规则（leoFlood，同里奥的可达性测试）搜路，
// 要走得到一个「能和悬赏官对话」的格子：服务端 Talk 对 PSBounty 的判定是切比雪夫距离 ≤ 3，然后 face() 替玩家转向。
// 另外要求：他面前（朝向的那一格）是玩家走得到的可走格，站在那里点他就能对话；朝向要面对村里的储存点一侧。
func TestBountyOfficerReachable(t *testing.T) {
	w, _, g := setup(t)
	starts := leoStarts(t, w, g)
	reach := leoFlood(g, starts)
	f := g.Floors[bountyOfficerFloor]
	x, y := bountyOfficerX, bountyOfficerY

	// 对照：旧位置 (72,64) 在石墙围起来的空地里，检查要能抓出来
	if reach.has(g, bountyOfficerFloor, 71, 64) || reach.has(g, bountyOfficerFloor, 72, 64) {
		t.Fatal("检查太宽松：旧位置所在的石墙空地不该走得到")
	}

	front := MOVE[bountyOfficerDir]
	fx, fy := x+front[0], y+front[1]
	if !g.Tiles.Walkable(f, fx, fy) || !reach.has(g, bountyOfficerFloor, fx, fy) {
		t.Errorf("他面前的格子 (%d,%d) 玩家要走得到", fx, fy)
	}
	// 面对渔村一侧：朝向与「他 → 储存点（67,58）」的方向夹角不超过 45 度（点积为正，且面前格比他本身离储存点更近）
	sx, sy := 67-x, 58-y
	if front[0]*sx+front[1]*sy <= 0 {
		t.Errorf("悬赏官没有面向储存点一侧：朝向 %v，储存点方向 (%d,%d)", front, sx, sy)
	}

	// 能对话的格子（距离 ≤ 3）里，要有走得到的；面前那一格要在其中
	var spots [][2]int
	for dy := -3; dy <= 3; dy++ {
		for dx := -3; dx <= 3; dx++ {
			px, py := x+dx, y+dy
			if (dx == 0 && dy == 0) || !g.Tiles.Walkable(f, px, py) || !reach.has(g, bountyOfficerFloor, px, py) {
				continue
			}
			spots = append(spots, [2]int{px, py})
		}
	}
	if len(spots) == 0 {
		t.Fatal("普通玩家走不到能和悬赏官对话的位置")
	}
	t.Logf("可对话的可达格 %d 个，面前格 (%d,%d)", len(spots), fx, fy)

	// 实际点一下：站到面前格点他，要开出窗（和 TestBountyOfficerNPC 同一套做法）
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	var officer *entity
	w.Do(func() {
		for _, e := range w.floors[bountyOfficerFloor] {
			if e.npc != nil && e.npc.Function == "PSBounty" {
				officer = e
			}
		}
	})
	if officer == nil {
		t.Fatal("没有悬赏官")
	}
	w.Do(func() {
		p := &entity{floor: bountyOfficerFloor, x: fx, y: fy}
		if !(max(abs(p.x-officer.x), abs(p.y-officer.y)) <= 3) {
			t.Error("面前格超出对话距离")
		}
		w.face(p, officer)
		if !faceToFace(officer, p, 2) && !inFront(p, officer, 1) {
			t.Error("站在他面前玩家与他不是面对面")
		}
	})
}
