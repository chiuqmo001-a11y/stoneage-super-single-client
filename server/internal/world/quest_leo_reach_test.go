package world

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"sa/server/internal/data"
)

// 里奥可达性：他会站的每一个点（NpcWarp 表里的 15 点），普通玩家都要「走得到一个能和他对话的位置」。
//   - 起点：四个出生村庄的出生点，加上 ESC 快捷传送（client/src/quickwarp.ts）「村庄城镇」「分级练级」的落点（和服务端 /qwarp 一样用 nearestWalkable），
//     只取 Era40（晋级 3.0–4.0）之前就去得了的楼层。
//   - 走路规则照服务端 Move：8 个方向各走一格，目标格 TileSet.Walkable（含大物件占地）才走得进去；
//     走进有传送点的格子就被送到传送点的目的地（mapwarp / npcgen_warp，Free 条件传送点取固定目的地）。NPC 与别的玩家不挡路。
//     目的地楼层要 Era40 进得去（和 Move 里的 eraBlocked 一样）。
//   - 能对话的位置：照 world.go Talk 对 ExChangeMan 的判定：和 NPC 的切比雪夫距离 ≤ 2，服务端 face() 替玩家转向，
//     再照 exchangeTalk 的 faceToFace(n, p, 2) || inFront(p, n, 1)。直接用这几个函数，不自己假设距离。

type leoNode struct{ fl, x, y int }

// leoReachSet 从起点出发的可达格（逐层的位图），也回传每个起点的来源说明（出错时好找）。
type leoReachSet map[int][]bool

func (s leoReachSet) has(g *data.Game, fl, x, y int) bool {
	f := g.Floors[fl]
	if f == nil || !f.In(x, y) {
		return false
	}
	v := s[fl]
	return v != nil && v[y*f.W+x]
}

// leoStarts：见上面的说明。
func leoStarts(t *testing.T, w *World, g *data.Game) []leoNode {
	var out []leoNode
	for _, h := range data.Hometowns {
		out = append(out, leoNode{h.Floor, h.X, h.Y})
	}
	src, err := os.ReadFile("../../../client/src/quickwarp.ts")
	if err != nil {
		t.Fatal("读不到 client/src/quickwarp.ts：", err)
	}
	body := string(src)
	i := strings.Index(body, "export const QUICK_WARP_CATEGORIES")
	if i < 0 {
		t.Fatal("找不到 QUICK_WARP_CATEGORIES")
	}
	body = body[i:]
	towns := body[strings.Index(body, `id: "towns"`):strings.Index(body, `id: "caves"`)] // 「村庄城镇」与「分级练级」两类
	re := regexp.MustCompile(`name: "([^"]+)", note: "[^"]*", floor: (\d+), x: (\d+), y: (\d+)`)
	for _, m := range re.FindAllStringSubmatch(towns, -1) {
		fl, _ := strconv.Atoi(m[2])
		x, _ := strconv.Atoi(m[3])
		y, _ := strconv.Atoi(m[4])
		f := g.Floors[fl]
		if f == nil || !qwarpAllowedFloor(fl) || floorRequiredEra(fl) > Era40 {
			continue
		}
		if lx, ly, ok := w.nearestWalkable(f, x, y); ok {
			out = append(out, leoNode{fl, lx, ly})
		}
	}
	return out
}

// leoFlood 多源广度优先，走法见上。
func leoFlood(g *data.Game, starts []leoNode) leoReachSet {
	seen := leoReachSet{}
	mark := func(n leoNode) bool {
		f := g.Floors[n.fl]
		if f == nil || !f.In(n.x, n.y) {
			return false
		}
		if seen[n.fl] == nil {
			seen[n.fl] = make([]bool, f.W*f.H)
		}
		i := n.y*f.W + n.x
		if seen[n.fl][i] {
			return false
		}
		seen[n.fl][i] = true
		return true
	}
	var q []leoNode
	for _, s := range starts {
		if mark(s) {
			q = append(q, s)
		}
	}
	for len(q) > 0 {
		c := q[len(q)-1]
		q = q[:len(q)-1]
		f := g.Floors[c.fl]
		for d := 0; d < 8; d++ {
			nx, ny := c.x+MOVE[d][0], c.y+MOVE[d][1]
			if !g.Tiles.Walkable(f, nx, ny) {
				continue
			}
			n := leoNode{c.fl, nx, ny}
			if wp, ok := g.WarpAt(c.fl, nx, ny); ok {
				if floorRequiredEra(wp.ToFloor) > Era40 {
					continue
				}
				n = leoNode{wp.ToFloor, wp.ToX, wp.ToY}
			}
			if mark(n) {
				q = append(q, n)
			}
		}
	}
	return seen
}

// leoTalkSpots 里奥站在 (fl,x,y) 时，所有「走得到、又能对话」的玩家位置（距离近的在前）。
func leoTalkSpots(w *World, g *data.Game, leo *entity, reach leoReachSet, fl, x, y int) []leoNode {
	var out []leoNode
	f := g.Floors[fl]
	w.Do(func() {
		n := *leo // 拷一份，不动真的里奥
		n.floor, n.x, n.y = fl, x, y
		for dist := 1; dist <= 2; dist++ {
			for dy := -dist; dy <= dist; dy++ {
				for dx := -dist; dx <= dist; dx++ {
					if max(abs(dx), abs(dy)) != dist {
						continue
					}
					px, py := x+dx, y+dy
					if !g.Tiles.Walkable(f, px, py) || !reach.has(g, fl, px, py) {
						continue
					}
					p := &entity{floor: fl, x: px, y: py}
					w.face(p, &n) // Talk 先替玩家转向
					if faceToFace(&n, p, 2) || inFront(p, &n, 1) {
						out = append(out, leoNode{fl, px, py})
					}
				}
			}
		}
	})
	return out
}

// 里奥的 15 个点：每个点都要有一个走得到又能对话的位置；起点是四个出生点与 ESC 快捷传送的村庄 / 练级点落点，跨楼层（村内的点从村口走进去）。
func TestLeoSpotsReachable(t *testing.T) {
	w, _, g := setup(t)
	leo := findLeo(t, w)
	starts := leoStarts(t, w, g)
	if len(starts) < 10 {
		t.Fatalf("起点太少（%d），快捷传送的表可能没解析到", len(starts))
	}
	reach := leoFlood(g, starts)
	// 对照：旧的第 6 点 (665,602) 在和外面不连通的树林死角里，检查要能抓出来（免得这个测试什么都放行）
	if got := leoTalkSpots(w, g, leo, reach, 100, 665, 602); len(got) != 0 {
		t.Errorf("检查太宽松：死角里的 (665,602) 不该走得到，却找到 %v", got)
	}
	for i, s := range g30LeoSpots {
		spots := leoTalkSpots(w, g, leo, reach, s.floor, s.x, s.y)
		if len(spots) == 0 {
			t.Errorf("第 %d 点 %s（%d (%d,%d)）：普通玩家走不到能和他对话的位置", i+1, s.where, s.floor, s.x, s.y)
			continue
		}
		adj := false
		for _, p := range spots {
			if max(abs(p.x-s.x), abs(p.y-s.y)) == 1 {
				adj = true
			}
		}
		if !adj {
			t.Errorf("第 %d 点 %s（%d (%d,%d)）：只能隔 2 格点他（%v），太勉强", i+1, s.where, s.floor, s.x, s.y, spots)
		}
	}
}
