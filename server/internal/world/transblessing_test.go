package world

import (
	"context"
	"strconv"
	"testing"

	"sa/server/internal/data"
)

// 单机转生公式（transStatus）的两处改动：必做任务组拿满任务项、龙王点（英雄的祝福）累计不被稀释并原数补回。

var mustQuestDone = []int{4, 39, 40, 42, 46, 53, 63, 64}

// transSimChar 让一个 0 转的新角色上线（四项各 5，共 20 点），开单机开关，回传它的 id。
func transSimChar(t *testing.T, private bool) (*World, int) {
	t.Helper()
	w, db, _ := setup(t)
	w.PrivateServer = private
	n := transNPC(t, w)
	c, _ := besideNPC(t, w, db, "tsim", n)
	return w, int(c.ID)
}

func blessKV(t *testing.T, w *World, id int) string {
	t.Helper()
	v, err := w.db.GetKV(context.Background(), "ps_blessing:"+strconv.Itoa(id))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// eatBlessing 用 ItemUse 吃一个英雄的祝福（走真的道具使用流程）。
func eatBlessing(t *testing.T, w *World, id int) {
	t.Helper()
	useItemByID(t, w, id, blessingItem)
}

// useItemByID 给一个道具再用掉（走 ItemUse）。
func useItemByID(t *testing.T, w *World, id, itemID int) {
	t.Helper()
	giveItem(w, id, itemID)
	slot := -1
	w.Do(func() {
		e := w.players[id]
		for s := data.EquipSlots; s < data.ItemSlots; s++ {
			if e.inv[s] != nil && e.inv[s].ID == itemID {
				slot = s
				return
			}
		}
	})
	if slot < 0 {
		t.Fatalf("包里没有道具 %d", itemID)
	}
	w.ItemUse(id, slot, 0)
	w.Do(func() {})
}

// 任务项：必做 8 个全做完 = 20；做 k 个 = k×20/8 向下取整；原来的 20 个老任务不再计；非单机照原版 20 个老任务。
func TestTransQuestGroup(t *testing.T) {
	oldQuests := transQuests
	for _, tc := range []struct {
		name    string
		done    []int
		private bool
		want    int
	}{
		{"全做完", mustQuestDone, true, 20},
		{"做 0 个", nil, true, 0},
		{"做 3 个", mustQuestDone[:3], true, 7},
		{"做 1 个", mustQuestDone[:1], true, 2},
		{"做 7 个（缺漆黑洞窟）", append(append([]int{}, mustQuestDone[:5]...), mustQuestDone[6:]...), true, 17},
		{"做 6 个", mustQuestDone[:6], true, 15},
		{"老任务 19 个（去掉成人礼）不计", append(append([]int{}, oldQuests[:2]...), oldQuests[3:]...), true, 0},
		{"老任务里只有成人礼算在必做组", []int{1, 2, 4, 5}, true, 2},
		{"非单机仍按老任务（40 不在清单）", append([]int{39, 40, 42, 46}, 1, 2, 4), false, 3},
	} {
		w, id := transSimChar(t, tc.private)
		w.Do(func() {
			p := w.players[id]
			for _, ev := range tc.done {
				p.setEventDone(ev)
			}
			w.transStatus(p)
			if got := (p.char.TransEq >> 16) & 0xFFFF; got != tc.want {
				t.Errorf("%s：任务项应为 %d，得到 %d", tc.name, tc.want, got)
			}
		})
	}
}

// 龙王点：吃一个记一个；上限 30，之后照常加点但不再累计；泪之石等同样走 ITEM_useSkup 的不记。
func TestBlessingBank(t *testing.T) {
	w, id := transSimChar(t, true)
	if v := blessKV(t, w, id); v != "" {
		t.Fatalf("新角色不应有累计：%q", v)
	}
	useItemByID(t, w, id, 1680) // 泪之石：同样 +1 点，但不是英雄的祝福
	w.Do(func() {
		if got := w.players[id].char.Points; got != 1 {
			t.Fatalf("泪之石应加 1 点：%d", got)
		}
	})
	if v := blessKV(t, w, id); v != "" {
		t.Fatalf("泪之石不进龙王点累计：%q", v)
	}
	for i := 0; i < 5; i++ {
		eatBlessing(t, w, id)
	}
	if v := blessKV(t, w, id); v != "5" {
		t.Fatalf("吃 5 个应累计 5：%q", v)
	}
	for i := 0; i < 27; i++ { // 共 32 个
		eatBlessing(t, w, id)
	}
	if v := blessKV(t, w, id); v != "30" {
		t.Fatalf("累计上限 30：%q", v)
	}
	w.Do(func() {
		if got := w.players[id].char.Points; got != 1+32 {
			t.Errorf("满了之后吃的也照常加点：%d", got)
		}
	})
	// 非单机不记
	w2, id2 := transSimChar(t, false)
	eatBlessing(t, w2, id2)
	if v := blessKV(t, w2, id2); v != "" {
		t.Errorf("非单机不记累计：%q", v)
	}
}

// 祝福点不被稀释，转生后原数补回，总点数守恒：
// 四项 100/150/50/100 共 400 里有 10 点是祝福 → 按 390 算：ans = int(390/12 + 20/4 + (130−85)/4)。
func TestTransBlessingReturned(t *testing.T) {
	w, id := transSimChar(t, true)
	for i := 0; i < 10; i++ {
		eatBlessing(t, w, id)
	}
	w.Do(func() {
		p := w.players[id]
		c := &p.char
		c.Points = 0
		c.Vital, c.Str, c.Tgh, c.Dex = 100, 150, 50, 100
		c.Level = 140
		for _, ev := range mustQuestDone {
			p.setEventDone(ev)
		}
		c.Trans = 1
		w.transReset(p)
		raw := 390.0/12 + 20.0/4 + float64(130-85)/4 // 32.5 + 5 + 11.25 = 48.75 → 48
		ans := int(raw)
		if ans != 48 {
			t.Fatalf("手算 ans 应为 48：%d", ans)
		}
		if c.Points != 10+10 {
			t.Errorf("可分配点数应为 转生红利 10 + 祝福 10：%d", c.Points)
		}
		sum := c.Vital + c.Str + c.Tgh + c.Dex
		if sum < ans-1 || sum > ans+2 {
			t.Errorf("四项总和应约为 %d（四舍五入±）：%d", ans, sum)
		}
	})
	if v := blessKV(t, w, id); v != "10" {
		t.Errorf("累计数转生后保留：%q", v)
	}
	// 对照：同样的四项、没有祝福记录（旧角色）→ 按 400 算，且不补点
	w.Do(func() { _ = w.db.PutKV(context.Background(), "ps_blessing:"+strconv.Itoa(id), "") })
	w.Do(func() {
		p := w.players[id]
		c := &p.char
		c.TransEq = 0
		for _, ev := range mustQuestDone {
			p.setEventDone(ev) // 上一次转生清掉了旗标
		}
		c.Vital, c.Str, c.Tgh, c.Dex = 100, 150, 50, 100
		c.Level, c.Trans = 140, 1
		w.transReset(p)
		if c.Points != 10 {
			t.Errorf("旧角色没有累计记录，只有转生红利 10：%d", c.Points)
		}
		if sum := c.Vital + c.Str + c.Tgh + c.Dex; sum < 48 || sum > 52 {
			t.Errorf("旧公式 int(400/12+5+11.25)=49 附近：%d", sum)
		}
	})
}

// 累计大于四项总和（极端）时只扣到 0，不出现负数。
func TestTransBlessingNoNegative(t *testing.T) {
	w, id := transSimChar(t, true)
	w.Do(func() {
		p := w.players[id]
		_ = w.db.PutKV(context.Background(), "ps_blessing:"+strconv.Itoa(id), "30")
		c := &p.char
		c.Vital, c.Str, c.Tgh, c.Dex = 2, 3, 4, 5
		c.Level, c.Trans = 100, 1
		w.transReset(p)
		for _, v := range []int{c.Vital, c.Str, c.Tgh, c.Dex} {
			if v < 0 {
				t.Errorf("出现负数：%+v", c)
			}
		}
		if c.Points != 10+30 {
			t.Errorf("仍原数补回：%d", c.Points)
		}
	})
}

// transSimRun 一路模拟 0→5 转：levels[i] 是第 i+1 次转生前练到的等级，last 是 5 转之后练到的等级；
// 每转必做齐全（或 must=false 全不做）、吃 5 个英雄的祝福；点数平均分给四项（余数给力量）。回传每次转生后的（四项总和、可分配点数）与最后的总点数。
func transSimRun(t *testing.T, w *World, id int, levels [5]int, last int, must, bless bool) (rows [][2]int, total int) {
	t.Helper()
	w.Do(func() {
		p := w.players[id]
		c := &p.char
		c.Vital, c.Str, c.Tgh, c.Dex, c.Points, c.Trans, c.TransEq, c.Level = 5, 5, 5, 5, 0, 0, 0, 1
		_ = w.db.PutKV(context.Background(), "ps_blessing:"+strconv.Itoa(id), "")
	})
	spread := func() {
		w.Do(func() {
			c := &w.players[id].char
			q, r := c.Points/4, c.Points%4
			c.Vital, c.Str, c.Tgh, c.Dex = c.Vital+q, c.Str+q+r, c.Tgh+q, c.Dex+q
			c.Points = 0
		})
	}
	eat := func() {
		if !bless {
			return
		}
		for i := 0; i < 5; i++ {
			eatBlessing(t, w, id)
		}
	}
	for _, lv := range levels {
		w.Do(func() {
			p := w.players[id]
			p.char.Points += (lv - 1) * 3
			p.char.Level = lv
			for _, ev := range mustQuestDone {
				if must {
					p.setEventDone(ev)
				}
			}
		})
		eat()
		spread()
		w.Do(func() {
			p := w.players[id]
			p.char.Trans++
			w.transReset(p)
			c := p.char
			rows = append(rows, [2]int{c.Vital + c.Str + c.Tgh + c.Dex, c.Points})
		})
	}
	w.Do(func() { w.players[id].char.Points += (last - 1) * 3 })
	eat()
	w.Do(func() {
		c := w.players[id].char
		total = c.Vital + c.Str + c.Tgh + c.Dex + c.Points
	})
	return
}

// 5 转 140 级满点（每转必做全做、每转 5 个祝福、等级累计每转算到 130）。
func TestTransFullPoints(t *testing.T) {
	w, id := transSimChar(t, true)
	for _, tc := range []struct {
		name   string
		levels [5]int
		last   int
		must   bool
		bless  bool
		want   int
	}{
		{"每转 140、必做全做、祝福全拿", [5]int{140, 140, 140, 140, 140}, 140, true, true, 625},
		{"前四转 131、第五次转生前 140", [5]int{131, 131, 131, 131, 140}, 140, true, true, 625},
		{"第五次转生前只练 131 少 3 点", [5]int{131, 131, 131, 131, 131}, 140, true, true, 622},
		{"必做全不做（任务项 0）", [5]int{140, 140, 140, 140, 140}, 140, false, true, 598},
		{"不拿祝福", [5]int{140, 140, 140, 140, 140}, 140, true, false, 595},
	} {
		rows, got := transSimRun(t, w, id, tc.levels, tc.last, tc.must, tc.bless)
		if got != tc.want {
			t.Errorf("%s：5 转 %d 级总点数应为 %d，得到 %d（各转后 %v）", tc.name, tc.last, tc.want, got, rows)
		}
	}
	// 每转之后：可分配点数 = 红利 + 累计祝福（5 的倍数）
	rows, _ := transSimRun(t, w, id, [5]int{140, 140, 140, 140, 140}, 140, true, true)
	want := [][2]int{{52, 15}, {72, 30}, {92, 45}, {109, 60}, {128, 75}}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("第 %d 次转生后（四项总和, 可分配点数）应为 %v，得到 %v", i+1, want[i], rows[i])
		}
	}
}

// 刚在 16 楼换完精灵王之弓（事件 53）、紧接着到 20 楼找精灵王转生：53 要在清旗标之前算进任务项，转生后才被清掉。
// 走真的精灵王对话；8 个必做都在转生前一刻才设。
func TestTransMustQuest53CountedBeforeClear(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	n := transNPC(t, w)
	c, cl := besideNPC(t, w, db, "tsim53", n)
	id := int(c.ID)
	guardian := enemyPet(t, w, 1373, 50, c.ID)
	w.Do(func() {
		p := w.players[id]
		p.char.Level = 140
		p.char.Vital, p.char.Str, p.char.Tgh, p.char.Dex = 100, 150, 50, 100
		for _, ev := range mustQuestDone {
			p.setEventDone(ev)
		}
		w.addPet(p, guardian)
	})
	cl.take()
	w.Talk(id, n.id)
	win := transWin(t, cl, "帖拉所依朵来到我这里")
	w.NpcWindowReply(id, n.id, win.Seq, BtnNext, "")
	win = transWin(t, cl, "下定决心要进行转生")
	w.NpcWindowReply(id, n.id, win.Seq, BtnOK, "")
	transWin(t, cl, "你被一片光芒包围")
	w.Do(func() {
		p := w.players[id]
		if got := (p.char.TransEq >> 16) & 0xFFFF; got != 20 {
			t.Errorf("8 个必做全做完（含刚做完的 53）任务项应为 20：%d", got)
		}
		if p.char.Trans != 1 || p.eventDone(53) || p.eventDone(4) {
			t.Errorf("转生后应 1 转、旗标已清：%d 转 %q", p.char.Trans, p.char.EndEvents)
		}
	})
}
