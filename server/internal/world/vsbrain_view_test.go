package world

import (
	"testing"

	"sa/server/internal/battle"
)

// 估算读基本值，不读上回合遗留的临时攻防（背水之后 Atk / Def 还是改过的值，要到下回合开头才重置）。
func TestVsViewUsesBaseValues(t *testing.T) {
	f := &battle.Fighter{Slot: 5, Pet: true, Level: 100, HP: 1000, MaxHP: 1000, Atk: 591, Def: 110, Quick: 150, FixAtk: 408, FixDef: 243, FixQuick: 150}
	v := vsView(f)
	if v.Atk != 408 || v.Def != 243 || v.Quick != 150 {
		t.Errorf("视图该是基本值：%d %d %d", v.Atk, v.Def, v.Quick)
	}
	if f.Atk != 591 || f.Def != 110 {
		t.Errorf("视图不该改原来的 Fighter")
	}
	f.SetStatus(battle.StWeaken, 3)
	if v := vsView(f); v.Atk != 408*8/10 || v.Def != 243*8/10 {
		t.Errorf("虚弱 ×0.8：%d %d", v.Atk, v.Def)
	}
	f.SetStatus(battle.StWeaken, 0)
	f.SetStatus(battle.StDrunk, 3)
	if v := vsView(f); v.Quick != 75 || v.Atk != 408 {
		t.Errorf("酒醉敏捷减半：%d %d", v.Atk, v.Quick)
	}
}

// 真战斗里：宠物用过背水之后，下回合脑子估算用的攻防是基本值（打分入口 vsPetCtxFor 读到的伤害与基本值一致）。
func TestVsEstimateIgnoresLeftoverMods(t *testing.T) {
	w, _, _ := setup(t)
	host, _ := vsHero(t, w, "vsview")
	w.Do(func() {
		tm := vsFullTeams()[0]
		room := vsBoth(t, w, host, withBrain(tm, vsBrainAll()), withBrain(tm, vsBrain{}))
		defer vsEnd(w, room)
		enemies := vsAliveSlots(room, 1)
		m := foeAt(room, 2)
		pf := room.b.F[2+5]
		focus := enemies[0]
		c0 := w.vsPetCtxFor(room, m, pf, 0, enemies, focus, 2, false, nil)
		d0, inc0 := c0.Enemies[0].Dmg(100), c0.Incoming(100)
		// 模拟「上回合用了背水」：工作值留着改过的攻防
		pf.Atk, pf.Def = pf.FixAtk*3/2, pf.FixDef/3
		c1 := w.vsPetCtxFor(room, m, pf, 0, enemies, focus, 2, false, nil)
		if d1, inc1 := c1.Enemies[0].Dmg(100), c1.Incoming(100); d1 != d0 || inc1 != inc0 {
			t.Errorf("估算读到了遗留的临时攻防：伤害 %d→%d，挨打 %.0f→%.0f", d0, d1, inc0, inc1)
		}
		// 对面的人也一样
		ef := room.b.F[focus]
		ef.Atk, ef.Def = ef.FixAtk*2, ef.FixDef/4
		c2 := w.vsPetCtxFor(room, m, pf, 0, enemies, focus, 2, false, nil)
		if d2, inc2 := c2.Enemies[0].Dmg(100), c2.Incoming(100); d2 != d0 || inc2 != inc0 {
			t.Errorf("对面遗留的临时攻防不该影响估算：伤害 %d→%d，挨打 %.0f→%.0f", d0, d2, inc0, inc2)
		}
	})
}

// simResetParty：本体与分身队的人物、宠物魔抗经验还原成零，别的状态不动。
func TestSimResetParty(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsreset")
	w.Do(func() {
		w.cloneAdd(e, 4)
		dirty := func(m *entity) {
			m.magic = &battle.MagicSkill{Res: [4]int{50, 60, 70, 80}, DefExp: [4]int{9, 9, 9, 9}}
			for _, p := range m.pets.Pets {
				if p != nil {
					p.Mag = &battle.MagicSkill{Res: [4]int{80, 90, 100, 79}}
				}
			}
		}
		dirty(e)
		for _, m := range e.party.slots {
			if m != nil && m != e {
				dirty(m)
			}
		}
		hp := e.char.Gold
		w.simResetParty(e)
		check := func(m *entity) {
			if m.magic == nil || *m.magic != (battle.MagicSkill{}) {
				t.Errorf("%s 的魔抗经验没清：%+v", m.name, m.magic)
			}
			for _, p := range m.pets.Pets {
				if p != nil && p.Mag != nil && *p.Mag != (battle.MagicSkill{}) {
					t.Errorf("%s 的宠物魔抗经验没清：%+v", m.name, p.Mag)
				}
			}
		}
		check(e)
		n := 0
		for _, m := range e.party.slots {
			if m != nil && m != e {
				check(m)
				n++
			}
		}
		if n != 4 || e.char.Gold != hp {
			t.Errorf("分身数 %d、石币 %d→%d", n, hp, e.char.Gold)
		}
	})
}
