package world

import (
	"context"
	"testing"
	"time"

	"sa/server/internal/data"
)

// 刷怪配置的「默认普通套」（用户 2026-12-02 批准，cloneplain.go）。

// plainMates 叫出 4 个刷怪配置的队友（3 输出 + 1 奶妈）。
func plainMates(t *testing.T, w *World, e *entity) []*entity {
	t.Helper()
	w.cloneAdd(e, partyMax-1)
	w.handleCloneAndWarpCmd(e, "/clone preset grind")
	ms := mates(e)
	if len(ms) != 4 || e.cloneBossMode {
		t.Fatal("应是 4 个刷怪配置的队友")
	}
	return ms
}

// 默认抄本体：不动开关时队友的装备就是本体身上穿的；开关默认关。
func TestClonePlainDefaultCopiesOwner(t *testing.T) {
	w, _, g := setup(t)
	id := mateHero(t, w, "pdef", 30, 25, 28)
	w.Do(func() {
		e := w.players[id]
		e.inv[data.SlotArm] = w.newItem(g.Items[5072])
		e.inv[data.SlotBody] = w.newItem(g.Items[29902])
		if w.clonePlainPref(e) || w.clonePlainOn(e) {
			t.Fatal("默认是抄本体")
		}
		for _, m := range plainMates(t, w, e) {
			grindMateOK(t, w, e, m)
		}
	})
}

// 普通套三档各取到对的那几件；本体等级低也穿得上高门槛的货；其余格留空、不给饰品。
func TestClonePlainTiers(t *testing.T) {
	cases := []struct {
		level                                     int
		claw, axe, spear, club, armor, heal, helm int
	}{
		{1, 330, 30, 230, 130, 1030, 1035, 830},
		{20, 330, 30, 230, 130, 1030, 1035, 830},
		{21, 360, 70, 270, 170, 1060, 1078, 860},
		{40, 360, 70, 270, 170, 1060, 1078, 860},
		{41, 380, 80, 270, 180, 1060, 1078, 890}, // 41 级的本体穿 60 级门槛的头盔 890、50 级门槛的 380
		{100, 380, 80, 270, 180, 1060, 1078, 890},
	}
	for _, c := range cases {
		w, _, g := setup(t)
		id := mateHero(t, w, "ptier", c.level, 0, 0)
		w.Do(func() {
			e := w.players[id]
			e.inv[data.SlotArm] = w.newItem(g.Items[5072]) // 本体的装备不该被抄
			w.handleCloneAndWarpCmd(e, "/clone gear plain")
			ms := plainMates(t, w, e)
			want := []int{c.claw, c.axe, c.spear} // 三个输出：爪、斧、枪
			for i, m := range ms[:3] {
				if m.cloneRole != cloneRoleDPS || slotID(m, data.SlotArm) != want[i] || slotID(m, data.SlotBody) != c.armor {
					t.Fatalf("Lv%d %d 号输出：武器 %d（要 %d）铠 %d（要 %d）", c.level, i+1, slotID(m, data.SlotArm), want[i], slotID(m, data.SlotBody), c.armor)
				}
			}
			if h := ms[3]; h.cloneRole != cloneRoleHealer || slotID(h, data.SlotArm) != c.club || slotID(h, data.SlotBody) != c.heal {
				t.Fatalf("Lv%d 奶妈：武器 %d（要 %d）铠 %d（要 %d）", c.level, slotID(h, data.SlotArm), c.club, slotID(h, data.SlotBody), c.heal)
			}
			for i, m := range ms {
				if slotID(m, data.SlotHead) != c.helm {
					t.Fatalf("Lv%d %d 号头盔 %d（要 %d）", c.level, i+1, slotID(m, data.SlotHead), c.helm)
				}
				for s := range m.inv {
					if s != data.SlotArm && s != data.SlotBody && s != data.SlotHead && m.inv[s] != nil {
						t.Fatalf("Lv%d %d 号栏位 %d 该留空：%d", c.level, i+1, s, m.inv[s].ID)
					}
				}
				// 等级、转数、总点数照旧跟本体（不看装备）
				if m.char.Level != e.char.Level || m.char.Trans != e.char.Trans || heroTotal(m) != heroTotal(e) {
					t.Fatalf("普通套只换装备，等级转数点数照旧：Lv%d %d点", m.char.Level, heroTotal(m))
				}
			}
			// 本体一件没动
			if slotID(e, data.SlotArm) != 5072 {
				t.Fatal("本体的装备不该动")
			}
		})
	}
}

// 第四个输出回到爪；控场拿棍、普通铠。
func TestClonePlainFourthDPSAndControl(t *testing.T) {
	w, _, _ := setup(t)
	id := mateHero(t, w, "pfour", 30, 0, 0)
	w.Do(func() {
		e := w.players[id]
		w.handleCloneAndWarpCmd(e, "/clone gear plain")
		w.cloneAdd(e, partyMax-1) // 新建分身默认都是输出
		ms := mates(e)
		want := []int{360, 70, 270, 360}
		for i, m := range ms {
			if slotID(m, data.SlotArm) != want[i] {
				t.Fatalf("%d 号输出该拿 %d：%d", i+1, want[i], slotID(m, data.SlotArm))
			}
		}
		w.handleCloneAndWarpCmd(e, "/clone role 4 control")
		if m := mates(e)[3]; slotID(m, data.SlotArm) != 170 || slotID(m, data.SlotBody) != 1060 {
			t.Fatalf("控场拿棍 170、铠 1060：%d %d", slotID(m, data.SlotArm), slotID(m, data.SlotBody))
		}
	})
}

// 奶妈的铠带滋润精灵：装备上的咒术是单人回复，气够放。
func TestClonePlainHealerArmorHeals(t *testing.T) {
	for _, lv := range []int{10, 30, 60} {
		w, _, _ := setup(t)
		id := mateHero(t, w, "pheal", lv, 0, 0)
		w.Do(func() {
			e := w.players[id]
			w.handleCloneAndWarpCmd(e, "/clone gear plain")
			h := plainMates(t, w, e)[3]
			mag, mp := w.equipMagic(h, data.SlotBody)
			if mag == nil || mag.Func != "MAGIC_OtherRecovery" {
				t.Fatalf("Lv%d 奶妈的铠该带滋润（MAGIC_OtherRecovery）：%+v", lv, mag)
			}
			if mp > h.char.MP || mp <= 0 {
				t.Fatalf("Lv%d 滋润耗气 %d，奶妈有 %d", lv, mp, h.char.MP)
			}
		})
	}
}

// 一律有骑宠：本体没骑也有；等级 = 本体骑宠的，否则本体出战宠的，再没有就本体等级。
func TestClonePlainAlwaysRide(t *testing.T) {
	check := func(name string, level, petLv, rideLv, want int) {
		w, _, _ := setup(t)
		id := mateHero(t, w, name, level, petLv, rideLv)
		w.Do(func() {
			e := w.players[id]
			w.handleCloneAndWarpCmd(e, "/clone gear plain")
			for i, m := range plainMates(t, w, e) {
				if m.pets.Ride < 0 || m.pets.Pets[m.pets.Ride] == nil {
					t.Fatalf("%s：%d 号该有骑宠", name, i+1)
				}
				r := m.pets.Pets[m.pets.Ride]
				if r.Level != want {
					t.Fatalf("%s：%d 号骑宠该是 Lv%d：Lv%d", name, i+1, want, r.Level)
				}
				if w.mountSprite(m, r.Sprite) == 0 {
					t.Fatalf("%s：%d 号骑得上才算", name, i+1)
				}
			}
		})
	}
	check("pridea", 40, 35, 38, 38) // 本体骑着：用本体骑宠等级
	check("prideb", 40, 35, 0, 35)  // 没骑：用出战宠等级
	check("pridec", 40, 0, 0, 40)   // 都没有：用人物等级
	// 默认（抄本体）时本体没骑就不骑，和以前一样
	w, _, _ := setup(t)
	id := mateHero(t, w, "pridex", 40, 35, 0)
	w.Do(func() {
		for _, m := range plainMates(t, w, w.players[id]) {
			if m.pets.Ride >= 0 {
				t.Fatal("抄本体时本体没骑就不骑")
			}
		}
	})
}

// 开关按角色存 KV：重登还在；/clone preset grind、解散都不改它；切回 copy 清掉。
func TestClonePlainPersist(t *testing.T) {
	w, db, _ := setup(t)
	id := mateHero(t, w, "ppersist", 30, 25, 28)
	var charID, accID int64
	kv := func() string {
		v, _ := w.db.GetKV(context.Background(), clonePlainKey(charID))
		return v
	}
	var cl Client
	w.Do(func() {
		e := w.players[id]
		charID, accID, cl = e.char.ID, e.char.AccountID, e.client
		if kv() != "" {
			t.Fatal("默认没有存档")
		}
		w.handleCloneAndWarpCmd(e, "/clone gear plain")
		if kv() != "plain" || !w.clonePlainOn(e) {
			t.Fatalf("开了普通套该存档：%q", kv())
		}
		plainMates(t, w, e)
		w.handleCloneAndWarpCmd(e, "/clone preset boss")
		w.handleCloneAndWarpCmd(e, "/clone preset grind")
		w.handleCloneAndWarpCmd(e, "/clone clear")
		if kv() != "plain" || !w.clonePlainPref(e) {
			t.Fatal("preset 与解散不改开关")
		}
	})
	w.Leave(id, cl)
	w.Flush(5 * time.Second)
	saved, err := db.GetCharacter(context.Background(), accID, charID)
	if err != nil {
		t.Fatal(err)
	}
	w.Enter(saved, &fakeClient{})
	w.Do(func() {
		e := w.players[id]
		if e.clonePlain != 0 {
			t.Fatal("新上线的角色还没读开关")
		}
		ms := plainMates(t, w, e)
		if !w.clonePlainOn(e) || slotID(ms[0], data.SlotArm) != 360 {
			t.Fatalf("重登后普通套还在：武器 %d", slotID(ms[0], data.SlotArm))
		}
		w.handleCloneAndWarpCmd(e, "/clone gear copy")
		if kv() != "" || w.clonePlainOn(e) {
			t.Fatal("切回抄本体该清存档")
		}
		for _, m := range mates(e) {
			grindMateOK(t, w, e, m)
		}
		w.handleCloneAndWarpCmd(e, "/clone gear")
		if !w.clonePlainPref(e) {
			t.Fatal("不带参数是切换")
		}
	})
}

// 头目战配置与照抄本人开着时普通套不生效；关掉后回来。
func TestClonePlainIgnoredInBossAndMirror(t *testing.T) {
	w, _, g := setup(t)
	id := mateHero(t, w, "pboss", 30, 25, 28)
	w.Do(func() {
		e := w.players[id]
		e.inv[data.SlotArm] = w.newItem(g.Items[5072])
		w.handleCloneAndWarpCmd(e, "/clone gear plain")
		ms := plainMates(t, w, e)
		if slotID(ms[1], data.SlotArm) != 70 {
			t.Fatal("先确认普通套生效")
		}
		w.handleCloneAndWarpCmd(e, "/clone preset boss")
		for _, m := range mates(e) {
			bossMateOK(t, m) // 头目战配置：档案装备
		}
		w.handleCloneAndWarpCmd(e, "/clone preset grind")
		if slotID(mates(e)[1], data.SlotArm) != 70 {
			t.Fatal("切回刷怪配置后普通套该又生效")
		}
		// 刷怪配置下照抄本人开着：照抄
		w.handleCloneAndWarpCmd(e, "/clone mirror on")
		for _, m := range mates(e) {
			mirrorSame(t, w, e, m)
		}
		w.handleCloneAndWarpCmd(e, "/clone mirror off")
		if slotID(mates(e)[1], data.SlotArm) != 70 {
			t.Fatal("关掉照抄后普通套该又生效")
		}
	})
}
