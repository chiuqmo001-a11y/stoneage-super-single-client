package world

import (
	"fmt"
	"sort"
	"strings"
	"testing"
)

// 宠物百科的「去哪抓」与抓宠传送（dexspot.go）。

func dexTempByName(t *testing.T, w *World, name string) int {
	t.Helper()
	best := 0
	for id, tmp := range w.game.Battle.Temps {
		if tmp.Name == name && dexCanon(id) == id && (best == 0 || len(w.dexSpots()[id]) > len(w.dexSpots()[best])) {
			best = id
		}
	}
	if best == 0 {
		t.Fatalf("资料里没有 %s", name)
	}
	return best
}

func dexSpecies1(w *World, temp int) *dexSpecies {
	for _, sp := range w.pokedexCatalog() {
		if sp.TempNo == temp {
			return sp
		}
	}
	return nil
}

func TestDexCatchInfo(t *testing.T) {
	w, _, _ := setup(t)
	w.PrivateServer = true
	spots := w.dexSpots()
	nWarp, var_ := 0, []string{}
	for temp, list := range spots {
		if dexNotes[temp] != "" {
			continue
		}
		if list[0].Warp {
			nWarp++
		} else {
			var_ = append(var_, fmt.Sprintf("%s@%s", w.game.Battle.Temps[temp].Name, w.game.Floors[list[0].Floor].Name))
		}
	}
	sort.Strings(var_)
	t.Logf("有 1 级抓宠点的 %d 种，其中能直接送的 %d 种；只写地点的 %d 种：%s", len(spots), nWarp, len(var_), strings.Join(var_, "、"))
	if len(spots) < 150 || nWarp < 120 {
		t.Fatalf("抓宠点太少，像是算错了：%d 种，能送 %d 种", len(spots), nWarp)
	}
	info := func(name string) (string, bool) {
		sp := dexSpecies1(w, dexTempByName(t, w, name))
		if sp == nil {
			t.Fatalf("%s 不在名册里", name)
		}
		return w.dexCatchInfo(sp)
	}
	for _, tc := range []struct {
		name string
		warp bool
		has  []string
	}{
		{"加美", true, []string{"1 级：", "拉多拉"}},
		{"奇卡洛斯", false, []string{"天空之岛火之界", "要自己走进去"}}, // 官方资料没有这一处，照本游戏的地点写；天空之岛不给传送
		{"普鲁夏", true, []string{"碧青的洞窟"}},
		{"卡卡金宝", false, []string{"蛙洞", "要自己走进去"}},
		{"嘎吱拉", true, []string{"库塔伊洞窟", "要带"}},
		{"夏普德", true, []string{"泪之海", "要带"}},
		{"洛奇安", true, []string{"琉璃的洞窟"}},
		{"乌力乌力", false, []string{"任务行商免费领", "海底通路"}},
		{"威伯", false, []string{"任务行商免费领"}},
		{"森林乌力", false, []string{"追猎者试练洞窟", "就职任务"}},
	} {
		text, warp := info(tc.name)
		if warp != tc.warp {
			t.Errorf("%s 能不能送应为 %v：%q", tc.name, tc.warp, text)
		}
		for _, h := range tc.has {
			if !strings.Contains(text, h) {
				t.Errorf("%s 的说明应含「%s」：%q", tc.name, h, text)
			}
		}
		if strings.Contains(text, "|") || strings.Contains(text, "\n") {
			t.Errorf("%s 的说明不能有分栏符号：%q", tc.name, text)
		}
	}
	// 任务奖励宠：只写任务名（它们没有野外抓宠点，不一定在名册里，直接看表）
	for temp, want := range map[int]string{12: "猜谜三兄弟", 171: "卡坦的愿望", 173: "恐龙博士", 312: "黄金羚羊之谜"} {
		if !strings.Contains(dexNotes[temp], "任务奖励："+want) || len(spots[temp]) != 0 {
			t.Errorf("模板 %d 应写任务奖励「%s」且没有野外 1 级：%q，%d 处", temp, want, dexNotes[temp], len(spots[temp]))
		}
	}
	// 不能送的楼层：新手岛、试练洞窟、天空之岛
	ok := w.dexWarpFloors()
	for _, f := range []int{816, 8220, 30692, 30693, 30601, 30606, 7025} {
		if ok[f] {
			t.Errorf("楼层 %d 不该能直接送", f)
		}
	}
	for _, f := range []int{100, 200, 300, 21013, 32018, 60052, 817} {
		if !ok[f] {
			t.Errorf("楼层 %d 应该能直接送", f)
		}
	}
}

func TestDexWarpCommand(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := enterPlayer(t, w, db, "dexwarp", 100000, 10)
	id := int(c.ID)
	jiamei, luoqian, qika := dexTempByName(t, w, "加美"), dexTempByName(t, w, "洛奇安"), dexTempByName(t, w, "奇卡洛斯")
	lastMsg := func() string {
		out := ""
		for _, m := range cl.take() {
			out += fmt.Sprintf("%+v\n", m)
		}
		return out
	}
	floorOf := func() (f int) { w.Do(func() { f = w.players[id].floor }); return }
	cmd := func(text string) string {
		cl.take()
		w.Do(func() { w.handleCloneAndWarpCmd(w.players[id], text) })
		return lastMsg()
	}
	// 加美：普通地图，10 级也送得到
	want := w.dexSpots()[jiamei][0].Floor
	if msg := cmd(fmt.Sprintf("/dexwarp %d", jiamei)); floorOf() != want || !strings.Contains(msg, "加美") {
		t.Fatalf("应送到加美的抓宠点 %d，现在在 %d：%s", want, floorOf(), msg)
	}
	// 洛奇安在琉璃洞窟深层：10 级过不了守人，不送
	before := floorOf()
	if msg := cmd(fmt.Sprintf("/dexwarp %d", luoqian)); floorOf() != before || !strings.Contains(msg, "琉璃洞窟") {
		t.Fatalf("10 级不该进得了琉璃洞窟：在 %d，%s", floorOf(), msg)
	}
	w.Do(func() {
		p := w.players[id]
		p.char.Level = 80
		p.setEventDone(4)
	})
	if cmd(fmt.Sprintf("/dexwarp %d", luoqian)); floorOf() != w.dexSpots()[luoqian][0].Floor {
		t.Fatalf("80 级、做完成人礼应送到琉璃洞窟里的抓宠点：在 %d", floorOf())
	}
	// 奇卡洛斯在天空之岛：只写地点，不送
	before = floorOf()
	if msg := cmd(fmt.Sprintf("/dexwarp %d", qika)); floorOf() != before || !strings.Contains(msg, "要自己走进去") {
		t.Fatalf("天空之岛不该直接送：在 %d，%s", floorOf(), msg)
	}
	// 长老宠、乱写的编号：不送
	for _, bad := range []string{"/dexwarp 2", "/dexwarp 99999999", "/dexwarp abc", "/dexwarp"} {
		before = floorOf()
		if cmd(bad); floorOf() != before {
			t.Fatalf("%q 不该传送", bad)
		}
	}
}

// 百科的行：末尾两栏是去哪抓、能不能送；没开放纪元的不透露。
func TestPetDexRowsCatchColumns(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "dexrows", 100000, 10)
	id := int(c.ID)
	jiamei := dexTempByName(t, w, "加美")
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era25)
		rows, _ := w.petDexRows(p)
		found, lockedLeak := false, ""
		for _, r := range rows {
			f := strings.Split(r, "|")
			if len(f) != 13 {
				t.Fatalf("百科一行应是 13 栏：%d 栏 %q", len(f), r)
			}
			if f[0] == fmt.Sprint(jiamei) {
				found = true
				if !strings.Contains(f[11], "拉多拉") || f[12] != "1" {
					t.Errorf("加美这一行应写去哪抓、能送：%q", r)
				}
			}
			if f[8] == "1" && (f[11] != "" || f[12] != "0") {
				lockedLeak = r
			}
		}
		if !found {
			t.Error("名册里应有加美")
		}
		if lockedLeak != "" {
			t.Errorf("没开放纪元的不该写去哪抓、不该能送：%q", lockedLeak)
		}
	})
}

// ESC「名宠直达」删掉以后，原来那 26 只都要能从百科传送，而且还是送到原来那一层。
func TestDexWarpCoversOldCatchList(t *testing.T) {
	w, _, _ := setup(t)
	w.PrivateServer = true
	old := map[string]int{
		"贝鲁卡": 200, "贝鲁伊卡": 200, "格鲁西斯": 300, "利则诺顿": 21013, "扬奇洛斯": 300, "邦奇诺": 300, "奥卡洛斯": 31806,
		"布洛多斯": 5507, "布林帖斯": 32018, "布拉奇多斯": 400, "卡梅兰恩": 11003, "卡达鲁卡斯": 10601, "拉奇鲁哥": 300, "格尔格": 31204,
		"邦恩多斯": 500, "普鲁夏": 21206, "玛斯贝卡": 7402, "莱姆洛斯": 702, "朱利洛斯": 704, "立杜鲁斯": 704, "斑尼迪克": 60054,
		"嘎吱拉": 60052, "史卡鲁": 817, "罗多克雷": 817, "特利斯克": 817, "奇格拉": 817,
	}
	for name, floor := range old {
		temp := dexTempByName(t, w, name)
		spots := w.dexSpots()[temp]
		if len(spots) == 0 || !spots[0].Warp {
			t.Errorf("%s 原来在名宠直达里，现在百科应能传送：%+v", name, spots)
			continue
		}
		has := false
		for _, sp := range spots {
			has = has || sp.Floor == floor && sp.Warp
		}
		if !has {
			t.Errorf("%s 原来送到楼层 %d，现在的抓宠点里没有这一层：%+v", name, floor, spots)
		}
	}
}
