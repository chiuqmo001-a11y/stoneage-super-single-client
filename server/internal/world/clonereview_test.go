package world

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"sa/server/internal/data"
	"sa/server/internal/proto"
	"sa/server/internal/store"
)

// 审查（2026-12-02）后补的几条测试。

// 头目战配置已有存档时再 /clone add（例如踢掉一个队友再补）：新队友加进队伍后就按存档对齐，
// 加点、装备、出战宠都是存档里的，名册和实际一致。
func TestCloneAddInBossAppliesSavedCfg(t *testing.T) {
	w, _, _ := setup(t)
	id := customHero(t, w, "caddboss")
	w.Do(func() {
		e := w.players[id]
		w.cloneConfigure(e, 4, "weapon", "14277")
		w.cloneConfigure(e, 4, "stat", "pwr_atk")
		w.cloneConfigure(e, 4, "pet", "b:2")
		w.cloneConfigure(e, 4, "deco1", "2159")

		old := mates(e)[3]
		w.leaveParty(old, false)
		w.removeFromFloor(old)
		if len(mates(e)) != 3 {
			t.Fatal("先踢掉 4 号")
		}
		w.cloneAdd(e, 1)
		ms := mates(e)
		if len(ms) != 4 {
			t.Fatalf("应补回 4 人：%d", len(ms))
		}
		m := ms[3]
		if cloneSlotIndex(e, m) != 4 {
			t.Fatalf("新队友该在 4 号位：%d", cloneSlotIndex(e, m))
		}
		if slotID(m, data.SlotArm) != 14277 || slotID(m, data.SlotDeco1) != 2159 {
			t.Fatalf("新队友的武器、饰品该是存档的：%d %d", slotID(m, data.SlotArm), slotID(m, data.SlotDeco1))
		}
		if got := [4]int{m.char.Vital, m.char.Str, m.char.Tgh, m.char.Dex}; got != cloneAllocate(cloneMatePoints, cloneStatProfiles["pwr_atk"]) {
			t.Fatalf("新队友的加点该是重攻方案：%v", got)
		}
		if m.pets.Battle != 2 || m.pets.Pets[2] == nil || m.pets.Pets[2].EnemyID != 54 {
			t.Fatalf("新队友的出战宠该是存档指定的 54：battle=%d", m.pets.Battle)
		}
		// 面板（名册）与实际一致
		r := w.buildCloneRoster(e)
		s := r.Slots[3]
		if s.Weapon != 14277 || s.WeaponName != w.itemName(m.inv[data.SlotArm]) || s.Stat != "pwr_atk" || s.Pet == "" {
			t.Fatalf("名册与实际不一致：%+v", s)
		}
	})
}

// 普通套下按位置的装备也一样：踢掉中间的输出再补，武器按补进去之后的位置排。
func TestClonePlainAddIntoGap(t *testing.T) {
	w, _, _ := setup(t)
	id := mateHero(t, w, "pgap", 30, 0, 0)
	w.Do(func() {
		e := w.players[id]
		w.handleCloneAndWarpCmd(e, "/clone gear plain")
		w.cloneAdd(e, partyMax-1) // 四个输出：爪 斧 枪 爪
		old := mates(e)[1]
		w.leaveParty(old, false)
		w.removeFromFloor(old)
		w.cloneAdd(e, 1) // 补进 2 号位，现在 1、2、3、4 号的输出序号是 0、1、2、3
		want := []int{360, 70, 270, 360}
		for i, m := range mates(e) {
			if slotID(m, data.SlotArm) != want[i] {
				t.Fatalf("%d 号输出武器该是 %d：%d", i+1, want[i], slotID(m, data.SlotArm))
			}
		}
	})
}

// failKV 让 GetKV 可以按需出错（别的都走真库）。
type failKV struct {
	store.Store
	fail bool
}

func (f *failKV) GetKV(ctx context.Context, key string) (string, error) {
	if f.fail {
		return "", errors.New("读库失败")
	}
	return f.Store.GetKV(ctx, key)
}

// 读 KV 失败时：改配置的请求被拒并提示、不覆盖库里原有的存档；库好了以后还在原存档上继续改。
func TestCloneCfgLoadFailureKeepsSaved(t *testing.T) {
	w, _, _ := setup(t)
	id := customHero(t, w, "cfail")
	cl := w.players[id].client.(*fakeClient)
	w.Do(func() {
		e := w.players[id]
		w.cloneConfigure(e, 1, "weapon", "14277")
		w.cloneConfigure(e, 2, "stat", "pwr_atk")
		saved := cfgKV(t, w, e.char.ID)
		if saved == "" {
			t.Fatal("先要有存档")
		}

		real := w.db
		fk := &failKV{Store: real, fail: true}
		w.db = fk
		defer func() { w.db = real }()
		e.cloneCfg = nil // 好像刚上线、还没读过
		cl.take()
		w.cloneConfigure(e, 1, "weapon", "auto")
		red := false
		for _, m := range cl.take() {
			if c, ok := m.(*proto.ChatMsg); ok && c.Color == colorRed && strings.Contains(c.Text, "读取失败") {
				red = true
			}
		}
		if !red {
			t.Fatal("读库失败该红字拒绝")
		}
		w.handleCloneAndWarpCmd(e, "/clone role 3 healer") // 头目战配置下改定位也要存档：读不出来就不存
		if raw, _ := real.GetKV(context.Background(), cloneCfgKey(e.char.ID)); e.cloneCfg != nil || raw != saved {
			t.Fatal("读库失败不该缓存空配置、不该覆盖库里的存档")
		}

		fk.fail = false
		w.cloneConfigure(e, 1, "weapon", "191")
		c := w.cloneCfgOf(e).Slots
		if c[0].Weapon != 191 || c[1].Stat != "pwr_atk" {
			t.Fatalf("库好了以后该在原存档上改：武器 %d 加点 %q", c[0].Weapon, c[1].Stat)
		}
	})
}

// 面板要名册走 CloneConfig 的 info、不出聊天行；玩家自己打 /clone info 才出那一行；加人、预设、改定制也不多出这一行。
func TestCloneRosterWithoutChatLine(t *testing.T) {
	w, _, _ := setup(t)
	id := mateHero(t, w, "cquiet", 40, 35, 38)
	cl := w.players[id].client.(*fakeClient)
	w.Do(func() {
		e := w.players[id]
		count := func() (lines, rosters int) {
			for _, m := range cl.take() {
				switch x := m.(type) {
				case *proto.ChatMsg:
					if strings.HasPrefix(x.Text, "【分身配置】配置=") {
						lines++
					}
				case *proto.CloneRoster:
					rosters++
				}
			}
			return
		}
		cl.take()
		w.cloneConfigure(e, 0, "info", "")
		if l, r := count(); l != 0 || r != 1 {
			t.Fatalf("面板要名册：聊天行 %d 名册 %d", l, r)
		}
		w.cloneAdd(e, 2)
		w.handleCloneAndWarpCmd(e, "/clone preset boss")
		w.cloneConfigure(e, 1, "stat", "pwr_atk")
		w.handleCloneAndWarpCmd(e, "/clone role 1 healer")
		w.handleCloneAndWarpCmd(e, "/clone clear")
		if l, r := count(); l != 0 || r == 0 {
			t.Fatalf("加人、预设、改定制、解散：不该多聊天行（%d），仍要发名册（%d）", l, r)
		}
		w.handleCloneAndWarpCmd(e, "/clone info")
		if l, r := count(); l != 1 || r != 1 {
			t.Fatalf("/clone info：聊天行 %d 名册 %d", l, r)
		}
	})
}

// 普通套的骑宠沿用现有挑法：本体骑着老虎时只剩 3 种老虎，第 4 个队友拿到雷龙（全队最多一只）；骑宠种类队内不重复。
func TestClonePlainRideKindsPinned(t *testing.T) {
	w, _, _ := setup(t)
	id := mateHero(t, w, "pridekind", 40, 35, 38)
	w.Do(func() {
		e := w.players[id]
		w.handleCloneAndWarpCmd(e, "/clone gear plain")
		ms := plainMates(t, w, e)
		dragons, seen := 0, map[int]bool{e.pets.Pets[e.pets.Ride].TempNo: true}
		for i, m := range ms {
			r := m.pets.Pets[m.pets.Ride]
			if r == nil {
				t.Fatalf("%d 号该有骑宠", i+1)
			}
			if slices.Contains(cloneMateDragons, r.EnemyID) {
				dragons++
				if i != 3 {
					t.Fatalf("雷龙只在老虎用完之后给（第 4 个），却在 %d 号", i+1)
				}
			} else if !slices.Contains(cloneMateTigers, r.EnemyID) {
				t.Fatalf("%d 号骑宠既不是老虎也不是雷龙：%d", i+1, r.EnemyID)
			}
			if seen[r.TempNo] {
				t.Fatalf("%d 号骑宠种类和别人重复了", i+1)
			}
			seen[r.TempNo] = true
		}
		if dragons != 1 {
			t.Fatalf("本体骑着老虎时第 4 个队友该拿雷龙（共 1 只）：%d 只", dragons)
		}
	})
}
