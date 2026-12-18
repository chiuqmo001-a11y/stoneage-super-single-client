package world

import (
	"math/rand/v2"
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/data"
)

// P1: 战斗中 /clone role 被拦截，不改队友定位。
func TestP1CloneSetRoleBlockedInBattle(t *testing.T) {
	w, e, _, _ := squadSetup(t, false)
	w.Do(func() {
		origRole := e.party.slots[1].cloneRole
		nextRole := cloneRoleHealer
		if origRole == cloneRoleHealer {
			nextRole = cloneRoleDPS
		}
		w.cloneSetRole(e, "1", nextRole)
		if e.party.slots[1].cloneRole != origRole {
			t.Fatalf("战斗中不应允许切换分身定位：原 %s 变成了 %s", origRole, e.party.slots[1].cloneRole)
		}
	})
}

// P1: 复制建队只有 1 件某饰品，且该饰品正好是默认档案的 Deco1 时，不能再把它设到 Deco2。
func TestP1CloneSingleDecoConflictWithProfileDefault(t *testing.T) {
	w, _, _ := setup(t)
	id := customHero(t, w, "p1deco")
	w.Do(func() {
		e := w.players[id]
		// 1 号分身切为奶妈（高敏医生·守默认 SlotDeco1=2159），玩家寄放里只有 1 件 2159
		w.cloneSetRole(e, "1", cloneRoleHealer)
		w.cloneConfigure(e, 1, "deco2", "2159")
		sc := w.cloneCfgOf(e).Slots[0]
		if sc.Deco2 != 0 {
			t.Fatalf("只有 1 件 2159 且 Deco1 沿用默认 2159 时，deco2 应被拒绝，实际=%d", sc.Deco2)
		}
	})
}

// P1: vsStatusValue 对麻痹（StParalysis）正确赋正分。
func TestP1VsStatusValueIncludesParalysis(t *testing.T) {
	u := &vsUnit{HP: 1000, MaxHP: 1000, Out: 200, Healer: true, Human: true}
	v := vsStatusValue(u, battle.StParalysis, 3, false)
	if v <= 0 {
		t.Fatalf("StParalysis 应有正价值，实际 %v", v)
	}
}

// P1: 未骑宠低攻奶/控 vsAltAttack 不再归零导致胡乱甩精灵。
func TestP1VsAltAttackFloorForZeroAtk(t *testing.T) {
	b := battle.New(rand.New(rand.NewPCG(1, 1)))
	me := &battle.Fighter{Slot: 0, HP: 500, MaxHP: 500, Atk: 0, FixAtk: 0, Def: 100, FixDef: 100, Level: 100}
	tgt := &battle.Fighter{Slot: 10, HP: 500, MaxHP: 500, Atk: 100, FixAtk: 100, Def: 500, FixDef: 500, Level: 100}
	if v := vsAltAttack(b, me, tgt); v < 40 {
		t.Fatalf("极低攻单位 vsAltAttack 应有最小门槛 40，实际 %v", v)
	}
}

// P1: 野外偶遇 NPC 满包领肉时不消耗 30 分钟冷却。
func TestP1WildGiftFullBagNoCooldown(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "p1wild", 1000, 50)
	w.Do(func() {
		p := w.players[int(c.ID)]
		filler := w.game.Items[1239]
		if filler == nil {
			t.Skip("缺少 1239 最棒的肉")
		}
		for s := data.EquipSlots; s < data.ItemSlots; s++ {
			p.inv[s] = w.newItem(filler)
		}
		npc := &entity{id: 99999, name: "路人甲"}
		w.psWildReply(p, npc, 0, "1")
		if p.lastWildGift != 0 {
			t.Fatalf("满包领肉失败时不应记录 lastWildGift 冷却，实际=%d", p.lastWildGift)
		}
	})
}
