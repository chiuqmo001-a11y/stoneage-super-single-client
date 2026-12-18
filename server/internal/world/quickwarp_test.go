package world

import (
	"math/rand/v2"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/data"
)

// 客户端 ESC 快捷传送（client/src/quickwarp.ts）每一个点：楼层要在 /qwarp 白名单里，坐标附近要站得住
// （和服务端 /qwarp 一样用 nearestWalkable 找落点）。「村庄城镇」「分级练级」的点另外要连得到这层的传送点（不是被围住的孤岛），
// 练级点还要落在有遇敌的区域。
func TestQuickWarpEntriesReachable(t *testing.T) {
	w, _, g := setup(t)
	src, err := os.ReadFile("../../../client/src/quickwarp.ts")
	if err != nil {
		t.Skip("没有客户端原始码")
	}
	body := string(src)
	i := strings.Index(body, "export const QUICK_WARP_CATEGORIES")
	if i < 0 {
		t.Fatal("找不到 QUICK_WARP_CATEGORIES")
	}
	body = body[i:]
	grind := body[strings.Index(body, `id: "grind"`):strings.Index(body, `id: "caves"`)]
	towns := body[strings.Index(body, `id: "towns"`):strings.Index(body, `id: "grind"`)]
	mmAt := strings.Index(body, `id: "mm"`)
	if mmAt < 0 {
		t.Fatal("找不到「玛蕾菲雅恢复记忆」分类")
	}
	mm := body[mmAt:]
	mmN := 0
	re := regexp.MustCompile(`name: "([^"]+)", note: "[^"]*", floor: (\d+), x: (\d+), y: (\d+)`)
	n := 0
	for _, m := range re.FindAllStringSubmatch(body, -1) {
		n++
		name := m[1]
		fl, _ := strconv.Atoi(m[2])
		x, _ := strconv.Atoi(m[3])
		y, _ := strconv.Atoi(m[4])
		if !qwarpAllowedTarget(fl, x, y) {
			t.Errorf("%s：楼层 %d 不在 /qwarp 白名单", name, fl)
			continue
		}
		f := g.Floors[fl]
		if f == nil {
			t.Errorf("%s：楼层 %d 不存在", name, fl)
			continue
		}
		lx, ly, ok := w.nearestWalkable(f, x, y)
		if !ok {
			t.Errorf("%s：%d(%d,%d) 附近没有可站立的位置", name, fl, x, y)
			continue
		}
		inGrind := strings.Contains(grind, m[0])
		inMM := strings.Contains(mm, m[0])
		if inMM {
			mmN++
			// 玛蕾菲雅要放在面前的地上说话、再捡回来：落点四周 8 格都要能走
			for dx := -1; dx <= 1; dx++ {
				for dy := -1; dy <= 1; dy++ {
					if !g.Tiles.Walkable(f, lx+dx, ly+dy) {
						t.Errorf("%s：%d 落点 (%d,%d) 旁边 (%d,%d) 不能走，放不下玛蕾菲雅", name, fl, lx, ly, lx+dx, ly+dy)
					}
				}
			}
			if floorRequiredEra(fl) != Era25 {
				t.Errorf("%s：%d 要 2.5 就能去（现在要纪元 %d）", name, fl, floorRequiredEra(fl))
			}
		}
		if !inGrind && !inMM && !strings.Contains(towns, m[0]) {
			continue
		}
		// 村庄的点以前放在储存点图腾中心：那一格站得住，可是四周被图腾挡住，传送过去就出不来
		if !reachesWarp(g.Tiles.Walkable, f, g.Warps[fl], lx, ly) {
			t.Errorf("%s：%d 落点 (%d,%d) 走不到这层任何传送点（孤岛）", name, fl, lx, ly)
		}
		if !inGrind {
			continue
		}
		if g.Battle.AreaAt(fl, lx, ly) == nil {
			t.Errorf("%s：练级点落点 %d(%d,%d) 没有遇敌", name, fl, lx, ly)
		}
	}
	if n < 40 {
		t.Fatalf("只解析到 %d 个传送点，格式可能变了", n)
	}
	if mmN != 14 {
		t.Errorf("「玛蕾菲雅恢复记忆」应该有 14 个地点，解析到 %d 个", mmN)
	}
}

// reachesWarp 从 (x,y) 八方向走可走的格子，看能不能走到这层的某个传送点（传送点本身或它旁边一格）。
func reachesWarp(walk func(*data.Floor, int, int) bool, f *data.Floor, warps map[[2]int]data.Warp, x, y int) bool {
	if len(warps) == 0 {
		return true // 这层没有传送点（只能靠 NPC 进出），不检查
	}
	seen := map[[2]int]bool{{x, y}: true}
	q := [][2]int{{x, y}}
	for len(q) > 0 {
		c := q[0]
		q = q[1:]
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				n := [2]int{c[0] + dx, c[1] + dy}
				if _, ok := warps[n]; ok {
					return true
				}
				if !seen[n] && walk(f, n[0], n[1]) {
					seen[n] = true
					q = append(q, n)
				}
			}
		}
	}
	return false
}

// 用户指定：五十年前的波拉岛（500）水雷是 Lv120–140 随机的练级区（2026-11-27 深夜改，原先资料里是固定 140），传送点在 (213,342) 附近；
// 那里的遇敌区要有「带涛之圣石(18557)才出现」的布林帖斯 Lv120–140：每只等机率随机，而不是固定一个等级。
func TestQuickWarpPolaWaterThunder(t *testing.T) {
	w, _, g := setup(t)
	f := g.Floors[500]
	if f == nil || f.Name != "五十年前的波拉岛" {
		t.Skip("没有 500 五十年前的波拉岛")
	}
	x, y, ok := w.nearestWalkable(f, 213, 342)
	if !ok || abs(x-213) > 3 || abs(y-342) > 3 {
		t.Fatalf("(213,342) 附近应可站：(%d,%d) %v", x, y, ok)
	}
	a := g.Battle.AreaAt(500, x, y)
	if a == nil {
		t.Fatal("水雷点应有遇敌")
	}
	found := false
	for _, gid := range a.Groups {
		gr := g.Battle.Groups[gid]
		if gr == nil || gr.AppearItem != 18557 {
			continue
		}
		for _, eid := range gr.Enemies {
			if en := g.Battle.Enemies[eid]; en != nil && en.LvMin == 120 && en.LvMax == 140 && g.Battle.Temps[en.TempNo].Name == "布林帖斯" {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("(213,342) 的遇敌区（idx %d）应有带涛之圣石才出现的布林帖斯 Lv120–140", a.Index)
	}
}

// 水雷点带着涛之遇敌石（18557）：遇到的布林帖斯等级每只都在 120–140 之间，而且是等机率随机（不是固定 140），
// 宠物能力照官方规则生成（NewEnemy 的 ±2 成长率），这里不动。
func TestQuickWarpPolaWaterThunderLevelRange(t *testing.T) {
	_, _, g := setup(t)
	a := g.Battle.AreaAt(500, 213, 342)
	if a == nil {
		t.Skip("没有水雷遇敌区")
	}
	rnd := rand.New(rand.NewPCG(11, 22))
	has := func(item int) bool { return item == 18557 }
	count := map[int]int{}
	total := 0
	for i := 0; i < 4000; i++ {
		for _, sp := range battle.PickEnemies(g.Battle, a, rnd, has) {
			if sp.Temp == nil || sp.Temp.Name != "布林帖斯" {
				continue
			}
			if sp.Level < 120 || sp.Level > 140 {
				t.Fatalf("布林帖斯等级 %d 不在 120–140", sp.Level)
			}
			count[sp.Level]++
			total++
		}
	}
	if total < 2000 {
		t.Fatalf("4000 场只遇到 %d 只布林帖斯，样本太少", total)
	}
	if len(count) != 21 {
		t.Errorf("120–140 共 21 个等级应都遇得到，实际 %d 个：%v", len(count), count)
	}
	// 等机率：每个等级期望 total/21，允许 ±40%
	exp := float64(total) / 21
	for lv := 120; lv <= 140; lv++ {
		if c := float64(count[lv]); c < exp*0.6 || c > exp*1.4 {
			t.Errorf("Lv%d 出现 %d 次，期望约 %.0f（不是等机率）", lv, count[lv], exp)
		}
	}
}

// 2026-11-28 用户要求把快捷传送往 4.0、5.0 补齐：每个新落点的楼层存在、落点正好站得住、在服务端 /qwarp 白名单里，
// 版本门槛等于下面写的纪元（门槛由 floorRequiredEra 决定，客户端 quickwarp.ts 那份由 client/test/qwarpfloors.test.ts 对同一张表）；
// 练级点（练级分类里的新点）还要连得到传送点、落在有遇敌的区域，等级就是备注里写的那一段（带不带戒指都一样）。
// 6.0 以后的遇敌区资料里是空的、7.0 公会门槛不对，所以没有那几个版本的点；这里也守着：二楼 60050 仍不放行。
func TestQuickWarpHighVersionEntries(t *testing.T) {
	w, _, g := setup(t)
	src, err := os.ReadFile("../../../client/src/quickwarp.ts")
	if err != nil {
		t.Skip("没有客户端原始码")
	}
	body := string(src)
	body = body[strings.Index(body, "export const QUICK_WARP_CATEGORIES"):]
	re := regexp.MustCompile(`name: "([^"]+)", note: "([^"]*)", floor: (\d+), x: (\d+), y: (\d+)`)
	entries := map[string][5]string{}
	for _, m := range re.FindAllStringSubmatch(body, -1) {
		entries[m[1]] = [5]string{m[1], m[2], m[3], m[4], m[5]}
	}
	want := []struct {
		name       string
		floor      int
		era        int
		lvLo, lvHi int // 练级点才填
		enemy      string
	}{
		{"瑞尔亚斯之都", 7500, Era50, 0, 0, ""},
		{"库塔伊洞窟B1", 60049, Era40, 126, 130, "嘎吱拉"},
		{"库塔伊洞窟B3", 60051, Era40, 136, 140, "嘎吱拉"},
		{"泪之海海底深处", 817, Era50, 130, 140, ""},
		{"萨伊洛山洞1F入口", 60063, Era30, 0, 0, ""}, // 2026-12-01：两个山洞照 3.0 开放抓宠
		{"库沙达洞窟1F入口", 60072, Era30, 0, 0, ""},
		{"史东尔洞窟1F入口", 8001, Era50, 0, 0, ""},
		{"沙己夫洞窟1F入口", 8010, Era50, 0, 0, ""},
		// 2026-11-28 第二轮：3.0-4.0 补齐（4 座新庄园的门口在野外图上，门槛按野外图；斯洛克、帕拉火是 4.0 洞窟一楼）与 7.0 职业公会
		{"伊甸庄园", 700, Era30, 0, 0, ""},
		{"塔耳塔庄园", 708, Era30, 0, 0, ""},
		{"尼克斯庄园", 702, Era30, 0, 0, ""},
		{"亚伊欧庄园", 704, Era40, 0, 0, ""},
		{"弗烈顿庄园", 705, Era30, 0, 0, ""},
		{"斯洛克洞窟1F入口", 60057, Era40, 0, 0, ""},
		{"帕拉火洞窟入口", 60053, Era40, 0, 0, ""},
		{"白狼勇士公会", 8216, Era70, 0, 0, ""},
		{"追猎者公会", 8217, Era70, 0, 0, ""},
		{"暗灵法师公会", 8218, Era70, 0, 0, ""},
		{"伊甸东南立杜鲁斯区", 705, Era30, 65, 75, "立杜鲁斯"},
		{"凯菈村外砂鲨区", 7402, Era40, 96, 105, "砂鲨"},
		{"凯菈村外蒙哥拉斯区", 7402, Era40, 101, 125, "蒙哥拉斯"},
	}
	for _, c := range want {
		e, ok := entries[c.name]
		if !ok {
			t.Errorf("快捷传送里缺 %s", c.name)
			continue
		}
		fl, _ := strconv.Atoi(e[2])
		x, _ := strconv.Atoi(e[3])
		y, _ := strconv.Atoi(e[4])
		if fl != c.floor {
			t.Errorf("%s 楼层应是 %d，实际 %d", c.name, c.floor, fl)
			continue
		}
		if !qwarpAllowedTarget(fl, x, y) {
			t.Errorf("%s：楼层 %d 不在 /qwarp 白名单", c.name, fl)
		}
		if got := floorRequiredEra(fl); got != c.era {
			t.Errorf("%s：楼层 %d 的版本门槛应是纪元 %d，实际 %d", c.name, fl, c.era, got)
		}
		f := g.Floors[fl]
		if f == nil {
			t.Errorf("%s：楼层 %d 不存在", c.name, fl)
			continue
		}
		lx, ly, ok := w.nearestWalkable(f, x, y)
		if !ok || lx != x || ly != y {
			t.Errorf("%s 落点 (%d,%d) 应正好站得住，实际 (%d,%d) %v", c.name, x, y, lx, ly, ok)
			continue
		}
		if !reachesWarp(g.Tiles.Walkable, f, g.Warps[fl], lx, ly) {
			t.Errorf("%s：%d 落点 (%d,%d) 走不到这层任何传送点", c.name, fl, lx, ly)
		}
		if c.lvLo == 0 {
			continue
		}
		a := g.Battle.AreaAt(fl, lx, ly)
		if a == nil {
			t.Errorf("%s：练级点落点没有遇敌", c.name)
			continue
		}
		if want := "Lv" + strconv.Itoa(c.lvLo) + "-" + strconv.Itoa(c.lvHi); !strings.Contains(e[1], want) {
			t.Errorf("%s 的备注 %q 应写 %s", c.name, e[1], want)
		}
		// 不带任何道具抽 3000 场：等级都在备注那一段里（817 那块有极小机率的 Lv1 待捕捉队，不算），而且抽得到备注里的敌人
		rnd := rand.New(rand.NewPCG(5, 28))
		none := func(int) bool { return false }
		seen := 0
		sawEnemy := c.enemy == ""
		for i := 0; i < 3000; i++ {
			for _, sp := range battle.PickEnemies(g.Battle, a, rnd, none) {
				if sp.Temp == nil {
					continue
				}
				seen++
				if sp.Temp.Name == c.enemy {
					sawEnemy = true
				}
				if sp.Level == 1 {
					continue
				}
				if sp.Level < c.lvLo || sp.Level > c.lvHi {
					t.Fatalf("%s：遇到 %s Lv%d，不在 %d-%d", c.name, sp.Temp.Name, sp.Level, c.lvLo, c.lvHi)
				}
			}
		}
		if seen < 3000 {
			t.Errorf("%s：3000 场只遇到 %d 只，遇敌区不对", c.name, seen)
		}
		if !sawEnemy {
			t.Errorf("%s：3000 场没遇到 %s", c.name, c.enemy)
		}
	}
	// 700、708 是大野外，只放庄园门口那一格附近（手打 /qwarp 到别处不行）；702、704 本来整层放行
	for _, c := range []struct {
		fl, x, y int
		want     bool
	}{{700, 345, 130, true}, {700, 10, 10, false}, {700, 200, 200, false}, {708, 183, 137, true}, {708, 300, 300, false}, {702, 129, 52, true}} {
		if got := qwarpAllowedTarget(c.fl, c.x, c.y); got != c.want {
			t.Errorf("qwarpAllowedTarget(%d,%d,%d)=%v，应是 %v", c.fl, c.x, c.y, got, c.want)
		}
	}
	// 洞窟二楼不放行（只放一楼和三楼），6.0 以后没有任何一个点：快捷传送清单里没有 61000 以后与 7600、8100 以后的楼层（魔法之城 8257 与 7.0 三个公会 8216-8218 除外）
	if qwarpAllowedFloor(60050) {
		t.Error("库塔伊洞窟二楼 60050 不应在 /qwarp 白名单")
	}
	for _, e := range entries {
		fl, _ := strconv.Atoi(e[2])
		if fl >= 61000 || fl == 7600 || (fl >= 8100 && fl <= 8999 && fl != 8257 && (fl < 8216 || fl > 8218)) {
			t.Errorf("%s：楼层 %d 属于 6.0 以后（遇敌区是空的或门槛不对），不该在快捷传送里", e[0], fl)
		}
	}
}
