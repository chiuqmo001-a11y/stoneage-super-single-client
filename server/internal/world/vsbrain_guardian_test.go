package world

import (
	"testing"

	"sa/server/internal/battle"
)

// 考据 8.3 的疑点：头目战配置里奶妈战宠带忠犬时，指令写成 Attack + 目标 0 号位（本体）。
// 引擎里忠犬守的是「自己位置 − 5」（宠物的主人，也就是这个奶妈自己），攻击目标又不会被忠犬改写，所以宠物会照 80% 攻击力去打 0 号位的本体。
// 这条测试先验证疑点，再守住修正：忠犬宠物打对面的集火目标，不打自己人。

func TestHealerPetGuardianDoesNotHitOwnSide(t *testing.T) {
	w, _, g := setup(t)
	e, _ := vsHero(t, w, "vsguard")
	room, _ := vsBegin(t, w, e, 4, vsDefaultTeam(5, 1.0)) // 我方：本体 0、输出 1 2、控场 3、奶妈 4；奶妈的宠物在 9
	w.Do(func() {
		defer w.abandonBattle(e)
		dog := g.Battle.Skills[20]
		if dog == nil || dog.Func != "PETSKILL_Guardian" {
			t.Fatalf("没有忠犬：%+v", dog)
		}
		healer := foeAt(room, 4)
		if healer == nil || healer.cloneRole != cloneRoleHealer {
			t.Fatalf("4 号应是奶妈：%+v", healer)
		}
		pet := room.b.F[9]
		if pet == nil {
			t.Fatal("奶妈没有战宠")
		}
		pet.Skills[3] = dog
		bulk(room, 0)
		bulk(room, 1)
		clearAll(room)
		w.submitCloneCommands(room, 0)
		pc := healer.fight.petCmd
		if pc == nil || pc.Skill != dog {
			t.Fatalf("头目战配置的奶妈战宠有忠犬时应选忠犬：%+v", pc)
		}
		if pc.Target < battle.SideOffset || pc.Target >= 2*battle.SideOffset {
			t.Errorf("忠犬的攻击目标应是对面的人（10..19），不能是自己人：目标 %d", pc.Target)
		}
		// 真的结算：只让这只宠物出手，本体与队友的血不能掉
		for _, m := range room.members {
			m.fight.cmd = &battle.Command{Kind: battle.None}
			m.fight.petCmd = &battle.Command{Kind: battle.None}
		}
		healer.fight.petCmd = pc
		var before [10]int
		for i := range before {
			if f := room.b.F[i]; f != nil {
				before[i] = f.HP
			}
		}
		for try := 0; try < 6; try++ {
			w.resolveTurn(room)
			for i := 0; i < 9; i++ { // 9 号是它自己
				if f := room.b.F[i]; f != nil && f.HP < before[i] {
					t.Fatalf("忠犬宠物打到了自己人：%d 号 %d → %d", i, before[i], f.HP)
				}
			}
			for _, m := range room.members {
				m.fight.cmd = &battle.Command{Kind: battle.None}
				m.fight.petCmd = &battle.Command{Kind: battle.None}
			}
			healer.fight.petCmd = pc
		}
	})
}
