package world

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

// 快捷传送的地名与说明里不写宠物俗称（用宠物正式名），名字加说明每行不超过 17 个全角字（34 个字符宽）。
func TestQuickWarpNoPetNicknamesAndRowWidth(t *testing.T) {
	src, err := os.ReadFile("../../../client/src/quickwarp.ts")
	if err != nil {
		t.Skip("没有客户端原始码")
	}
	body := string(src)
	body = body[strings.Index(body, "export const QUICK_WARP_CATEGORIES"):]
	// 「玛蕾菲雅恢复记忆」一类也一起查（2026-11-28 去掉 Lv65 那行的「送三朵花」后，这一类也都不超宽了）
	banned := []string{"蓝虎", "红虎", "绿虎", "黄虎", "金虎", "红暴", "蓝暴", "绿暴", "金暴", "机暴", "水雷", "红雷", "蓝雷", "绿雷", "金雷", "雷龙",
		"人龙", "白象", "小象", "大象", "穿山甲", "红狗", "红猩", "海骑", "风虎", "遇敌百科"}
	re := regexp.MustCompile(`name: "([^"]+)", note: "([^"]*)"`)
	wd := func(s string) int {
		n := 0
		for _, r := range s {
			if r > 0x7f {
				n += 2
			} else {
				n++
			}
		}
		return n
	}
	cnt := 0
	for _, m := range re.FindAllStringSubmatch(body, -1) {
		cnt++
		for _, b := range banned {
			if strings.Contains(m[1], b) || strings.Contains(m[2], b) {
				t.Errorf("%q / %q 里有宠物俗称 %q，应换成宠物正式名", m[1], m[2], b)
			}
		}
		if w := wd(m[1]) + wd(m[2]); w > 34 {
			t.Errorf("%q + %q 宽 %d，超过 17 个全角字", m[1], m[2], w)
		}
	}
	if cnt < 50 {
		t.Fatalf("只解析到 %d 条快捷传送，解析有问题", cnt)
	}
}

// 2026-11-27：55 级练级点换成五兄弟的山寨地下 1 楼（落点是洞口进来的 (29,49)），名宠直达里吉鲁岛 (105,139) 那项拿掉；
// 「村庄城镇」里加本专案庄园系统的 4 座庄园（落点是庄园门口，纪元门禁照庄园本身，都是 2.5，不用另加白名单）。
func TestQuickWarpFiveBrothersAndManors(t *testing.T) {
	w, _, g := setup(t)
	src, err := os.ReadFile("../../../client/src/quickwarp.ts")
	if err != nil {
		t.Skip("没有客户端原始码")
	}
	body := string(src)
	body = body[strings.Index(body, "export const QUICK_WARP_CATEGORIES"):]
	grind := body[strings.Index(body, `id: "grind"`):strings.Index(body, `id: "caves"`)]
	manors := body[strings.Index(body, `id: "manors"`):strings.Index(body, `id: "grind"`)]
	if !strings.Contains(grind, `{ name: "五兄弟的山寨", note: "Lv50-54 布伊", floor: 31701, x: 29, y: 49 }`) {
		t.Error("分级练级里应有五兄弟的山寨（31701 洞口 (29,49)）")
	}
	if strings.Contains(body, "五兄弟山寨B1") || strings.Count(body, "floor: 31701") != 1 {
		t.Error("特殊区域里的「五兄弟山寨B1」应已删掉，快捷传送里五兄弟只留分级练级那一项")
	}
	if strings.Contains(body, "floor: 300, x: 105, y: 139") {
		t.Error("名宠直达里吉鲁岛 (105,139) 那项应已拿掉")
	}
	for _, m := range []struct {
		name   string
		floor  int
		x, y   int
		maxEra int
	}{
		{"萨姆吉尔庄园", 100, 606, 563, Era25},
		{"玛丽娜丝庄园", 100, 73, 587, Era25},
		{"加加庄园", 200, 496, 354, Era25},
		{"卡鲁它那庄园", 200, 275, 532, Era25},
		{"塔耳塔庄园", 708, 183, 137, Era40},
		{"尼克斯庄园", 702, 129, 52, Era40},
		{"弗烈顿庄园", 705, 175, 279, Era40},
		{"亚伊欧庄园", 704, 308, 273, Era40},
		{"伊甸庄园", 700, 345, 130, Era40},
	} {
		want := fmt.Sprintf(`floor: %d, x: %d, y: %d`, m.floor, m.x, m.y)
		if !strings.Contains(manors, m.name) || !strings.Contains(manors, want) {
			t.Errorf("九大庄园分类里缺 %s (%s)", m.name, want)
		}
		if !qwarpAllowedTarget(m.floor, m.x, m.y) || floorRequiredEra(m.floor) > m.maxEra {
			t.Errorf("%s：楼层 %d 应在白名单且门槛 <= %d", m.name, m.floor, m.maxEra)
		}
		f := g.Floors[m.floor]
		if x, y, ok := w.nearestWalkable(f, m.x, m.y); !ok || x != m.x || y != m.y {
			t.Errorf("%s 落点 (%d,%d) 应正好站得住，实际 (%d,%d) %v", m.name, m.x, m.y, x, y, ok)
		}
	}
	if f := g.Floors[31701]; f == nil || !strings.Contains(f.Name, "五兄弟的山寨") {
		t.Error("31701 的楼层名应含五兄弟的山寨")
	}
}
