package world

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"sa/server/internal/proto"
)

// 四大洞窟与漆黑洞窟的快捷传送门槛（2026-11-28 用户定）：
//   - ESC 快捷传送的落点在洞口外、守人面前，进洞要自己和守人说话（资格由原版守人把关）；
//   - 洞里第一层仍在 /qwarp 白名单里（行动脚本直接 qwarp 进洞），但 /qwarp 落到那里要和守人一样的资格：
//     等级、成人礼（漆黑另要四洞事件），不查组队；21201（碧青）带着玛蕾菲雅也放行（玛蕾菲雅恢复记忆 Lv45）。

// 守人资料：洞里第一层 → 守人的 wpm 档与站位（gamedata/npc/genout/genou.create、sikkoku.create、dungeon01.create）
var caveGuards = []struct {
	cave         int
	wpm          string
	gFloor       int
	gx, gy       int
	name         string
	landX, landY int
}{
	{11201, "wpm_100_278_325", 100, 278, 325, "玄黄洞窟洞口", 278, 326},
	{21201, "wpm_200_73_696", 200, 73, 696, "碧青洞窟洞口", 73, 697},
	{21001, "wpm_200_358_671", 200, 358, 671, "琉璃洞窟洞口", 358, 672},
	{30001, "wpm_30502_45_41", 30502, 45, 41, "深红洞窟洞口", 44, 41},
	{32001, "wpm_300_108_225", 300, 108, 225, "漆黑洞窟洞口", 108, 226},
}

// 门槛表和守人资料（FREE 条件）一致：LV>n 就是 n+1 级，ENDEV=k 就是事件 k。
func TestQwarpCaveGatesMatchGuardData(t *testing.T) {
	setup(t)
	reLv := regexp.MustCompile(`LV>(\d+)`)
	reEv := regexp.MustCompile(`ENDEV=(\d+)`)
	for _, c := range caveGuards {
		raw, err := os.ReadFile("../../../gamedata/npc/genout/" + c.wpm)
		if err != nil {
			t.Fatalf("读不到守人资料 %s：%v", c.wpm, err)
		}
		var free string
		for _, ln := range strings.Split(string(raw), "\n") {
			if strings.HasPrefix(ln, "FREE:") {
				free = ln
			}
		}
		g, ok := qwarpCaveGates[c.cave]
		if !ok {
			t.Fatalf("洞 %d 没有门槛", c.cave)
		}
		lv, _ := strconv.Atoi(reLv.FindStringSubmatch(free)[1])
		if g.MinLevel != lv+1 {
			t.Errorf("%s 等级门槛：表里 %d，守人资料 %q", g.Name, g.MinLevel, free)
		}
		var evs []int
		for _, m := range reEv.FindAllStringSubmatch(free, -1) {
			n, _ := strconv.Atoi(m[1])
			evs = append(evs, n)
		}
		if len(evs) != len(g.Events) {
			t.Errorf("%s 事件门槛：表里 %v，守人资料 %q", g.Name, g.Events, free)
			continue
		}
		for i := range evs {
			if evs[i] != g.Events[i] {
				t.Errorf("%s 事件门槛：表里 %v，守人资料 %q", g.Name, g.Events, free)
			}
		}
	}
	if len(qwarpCaveGates) != len(caveGuards) {
		t.Errorf("门槛表有 %d 项，守人 %d 个", len(qwarpCaveGates), len(caveGuards))
	}
}

// ESC 快捷传送的洞口条目：落点就是资料里守人面前紧邻的一格，站得住、走得出去（不是孤岛）。
func TestCaveMouthQuickWarpEntries(t *testing.T) {
	w, _, g := setup(t)
	src, err := os.ReadFile("../../../client/src/quickwarp.ts")
	if err != nil {
		t.Skip("没有客户端原始码")
	}
	re := regexp.MustCompile(`name: "([^"]+)", note: "[^"]*", floor: (\d+), x: (\d+), y: (\d+)`)
	found := map[string][3]int{}
	for _, m := range re.FindAllStringSubmatch(string(src), -1) {
		fl, _ := strconv.Atoi(m[2])
		x, _ := strconv.Atoi(m[3])
		y, _ := strconv.Atoi(m[4])
		found[m[1]] = [3]int{fl, x, y}
	}
	for _, c := range caveGuards {
		e, ok := found[c.name]
		if !ok {
			t.Errorf("快捷传送里找不到「%s」", c.name)
			continue
		}
		if e != [3]int{c.gFloor, c.landX, c.landY} {
			t.Errorf("%s：落点 %v，应是守人所在楼层 %d 的 (%d,%d)", c.name, e, c.gFloor, c.landX, c.landY)
		}
		if !qwarpAllowedTarget(e[0], e[1], e[2]) {
			t.Errorf("%s：落点 %v 不在 /qwarp 放行里", c.name, e)
			continue
		}
		f := g.Floors[e[0]]
		lx, ly, ok := w.nearestWalkable(f, e[1], e[2])
		if !ok || lx != e[1] || ly != e[2] {
			t.Errorf("%s：落点 %v 站不住（最近可站 %d,%d）", c.name, e, lx, ly)
			continue
		}
		if abs(lx-c.gx) > 1 || abs(ly-c.gy) > 1 || (lx == c.gx && ly == c.gy) {
			t.Errorf("%s：落点 (%d,%d) 不在守人 (%d,%d) 紧邻的格子上", c.name, lx, ly, c.gx, c.gy)
		}
		if !reachesWarp(g.Tiles.Walkable, f, g.Warps[e[0]], lx, ly) {
			t.Errorf("%s：落点 (%d,%d) 走不到这层任何传送点（孤岛）", c.name, lx, ly)
		}
	}
	for _, old := range []string{"玄黄洞窟B1入口", "碧青洞窟B1入口", "琉璃洞窟1F入口", "深红洞窟B1入口", "漆黑洞窟B1入口"} {
		if _, ok := found[old]; ok {
			t.Errorf("旧条目「%s」应该已经换成洞口", old)
		}
	}
	// 快捷传送不能再有直达洞里的条目（落点楼层是洞里第一层）
	for name, e := range found {
		if _, inCave := qwarpCaveGates[e[0]]; inCave && !strings.HasPrefix(name, "Lv45 ") {
			t.Errorf("条目「%s」直达洞里 %d，会绕过守人", name, e[0])
		}
	}
}

// 30502 只放守人面前的落点，那一层其他地方不开放；也不进整层白名单（客户端镜像照旧）。
func TestQwarpGuardLandingOnly(t *testing.T) {
	if qwarpAllowedFloor(30502) {
		t.Fatal("30502 不该整层放行")
	}
	if !qwarpAllowedTarget(30502, 44, 41) || !qwarpAllowedTarget(30502, 43, 40) {
		t.Fatal("守人面前的落点应放行")
	}
	for _, p := range [][2]int{{10, 10}, {45, 20}, {31, 30}, {16, 3}, {44, 45}} {
		if qwarpAllowedTarget(30502, p[0], p[1]) {
			t.Fatalf("30502 (%d,%d) 不该放行", p[0], p[1])
		}
	}
	if !qwarpAllowedTarget(100, 278, 326) || qwarpAllowedTarget(30501, 33, 35) {
		t.Fatal("其他楼层的放行判断不该变")
	}
}

// 实际走 /qwarp：不合格的人传不进洞，合格的照常传（脚本进洞靠它）；碧青带着玛蕾菲雅也行。
func TestQwarpCaveGateE2E(t *testing.T) {
	w, db, _ := setup(t)
	run := func(name string, level int, events []int, mm bool, cave int, x, y int) (floor int, texts string) {
		t.Helper()
		c, cl := petOwner(t, w, db, name, level, 80)
		id := int(c.ID)
		w.Do(func() {
			p := w.players[id]
			for _, ev := range events {
				p.setEventDone(ev)
			}
		})
		if mm {
			mmPet := enemyPet(t, w, 1479, 19, c.ID)
			w.Do(func() {
				if !isMarefia(mmPet) {
					t.Fatalf("1479 不是玛蕾菲雅：TempNo=%d", mmPet.TempNo)
				}
				w.addPet(w.players[id], mmPet)
			})
		}
		w.Chat(id, "near", "/qwarp "+strconv.Itoa(cave)+" "+strconv.Itoa(x)+" "+strconv.Itoa(y), 0, 3)
		w.Do(func() { floor = w.players[id].floor })
		var sb strings.Builder
		for _, m := range cl.take() {
			if cm, ok := m.(*proto.ChatMsg); ok {
				sb.WriteString(cm.Text)
			}
		}
		return floor, sb.String()
	}

	type row struct {
		cave    int
		x, y    int
		minLv   int
		events  []int
		mmPass  bool
		nameTag string
	}
	rows := []row{
		{11201, 34, 34, 70, []int{4}, false, "xh"},
		{21001, 45, 39, 65, []int{4}, false, "ll"},
		{21201, 59, 59, 65, []int{4}, true, "bq"},
		{30001, 24, 24, 65, []int{4}, false, "sh"},
		{32001, 28, 26, 80, []int{4, 39, 40, 42, 46}, false, "qh"},
	}
	for _, r := range rows {
		// 等级够、没做任务 → 不行
		if fl, _ := run("gA"+r.nameTag, r.minLv+10, nil, false, r.cave, r.x, r.y); fl == r.cave {
			t.Errorf("洞 %d：没做完任务不该传得进", r.cave)
		}
		// 任务做完、等级差 1 → 不行
		if fl, _ := run("gB"+r.nameTag, r.minLv-1, r.events, false, r.cave, r.x, r.y); fl == r.cave {
			t.Errorf("洞 %d：等级差一级不该传得进", r.cave)
		}
		// 漆黑：四洞事件缺一个 → 不行
		if len(r.events) > 2 {
			if fl, _ := run("gC"+r.nameTag, r.minLv+5, r.events[:len(r.events)-1], false, r.cave, r.x, r.y); fl == r.cave {
				t.Errorf("洞 %d：缺一个洞窟事件不该传得进", r.cave)
			}
		}
		// 刚好够 → 传得进（行动脚本、ESC 都照常）
		if fl, _ := run("gD"+r.nameTag, r.minLv, r.events, false, r.cave, r.x, r.y); fl != r.cave {
			t.Errorf("洞 %d：资格够了应该传得进，现在在 %d", r.cave, fl)
		}
	}
	// 不合格的提示要说清楚条件
	if _, msg := run("gMsg", 10, nil, false, 11201, 34, 34); !strings.Contains(msg, "70 级以上") || !strings.Contains(msg, "成人礼") {
		t.Errorf("提示应写明条件：%q", msg)
	}
	// 玛蕾菲雅：碧青带着她、等级不够也能传（Lv45 恢复记忆），不带的同等级传不进；别的洞带她也不行
	if fl, _ := run("gMM1", 30, nil, true, 21201, 59, 56); fl != 21201 {
		t.Errorf("带着玛蕾菲雅应能传进碧青 B1，现在在 %d", fl)
	}
	if fl, _ := run("gMM2", 30, nil, false, 21201, 59, 56); fl == 21201 {
		t.Error("没带玛蕾菲雅、等级不够的人不该传进碧青 B1")
	}
	if fl, _ := run("gMM3", 30, nil, true, 11201, 34, 34); fl == 11201 {
		t.Error("玛蕾菲雅只放行碧青，不放行玄黄")
	}
	// 30502：整层不开放，只有守人面前
	if fl, _ := run("gG1", 10, nil, false, 30502, 10, 10); fl == 30502 {
		t.Error("30502 其他地方不该传得进")
	}
	if fl, _ := run("gG2", 10, nil, false, 30502, 44, 41); fl != 30502 {
		t.Errorf("30502 守人面前应该传得进，现在在 %d", fl)
	}
}
