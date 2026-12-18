package world

import (
	"sa/server/internal/battle"
	"sa/server/internal/data"
)

// 人物倒下后的规矩（敌我双方对称，涵盖真人、陪打分身与对手队伍）：
//   - 这一方再没有站着的人物（没组队，或队友的人物也都倒下/击飞/逃离）：battle.Over 立即判这一方落败，直接结束战斗，不再多打一轮残留宠物；
//   - 这一方还有别的人物站着：倒下者不再受控（真人不收指令、分身/对手不走智能 AI），其存活宠物进入不受控状态，每回合随机自主行动（submitFallenPetCommands）。

// humanFallen：这个玩家的人物倒下了（血为 0，不是逃跑也不是被击飞）。
func (ft *fight) humanFallen() bool {
	p := ft.b.F[ft.slot]
	return p != nil && p.HP <= 0 && !p.Escaped && !p.Flown
}

// submitFallenPetCommands：任何一方（真人、陪打分身、对手队伍）只要主人已不在场上（倒下/击飞），
// 存活的出战宠进入不受控状态，由系统随机决定本回合行动，不再由玩家或 AI 控制。
func (w *World) submitFallenPetCommands(room *battleRoom) {
	if room == nil || room.b == nil {
		return
	}
	for _, m := range room.members {
		ft := m.fight
		if ft == nil || ft.pet < 0 || ft.petCmd != nil {
			continue
		}
		if hf := room.b.F[ft.slot]; hf != nil && hf.Alive() {
			continue
		}
		pf := room.b.F[ft.slot+5]
		if pf == nil || !pf.Alive() {
			continue
		}
		c := w.randomPetCommand(room.b, pf)
		ft.petCmd = &c
	}
}

// randomPetCommand：从宠物会的、战斗里能用的技能（Field 0 / 1，与 BattlePetCommand 收的一样）里随机挑一个，目标随机挑一个合法的。
// 没有现成的「宠物自己选行动」可用：分身宠物的 pickBestAttackSkill 是挑最优不是随机，敌人 AI 吃的是敌人的行动方针。
//   - 不挑「待机」（什么也不做）与按行 / 列选目标的技能（Target 10、11，目标编码另有一套）；
//   - 目标是自己 / 没有目标 / 我方全体：宠物自己的位置；对方全体：第一个站着的敌人；
//     其余（别人、全部、别人不含自己、自己与宠物以外、整个对方）：随机一个站着的敌人，不打自己人；
//   - 一个技能也挑不出来就普通攻击；敌人都不在了就什么也不做。
func (w *World) randomPetCommand(b *battle.Battle, pf *battle.Fighter) battle.Command {
	var enemies []int
	for i := (1 - pf.Side()) * battle.SideOffset; i < (2-pf.Side())*battle.SideOffset; i++ {
		if f := b.F[i]; f != nil && f.Alive() {
			enemies = append(enemies, i)
		}
	}
	if len(enemies) == 0 {
		return battle.Command{Kind: battle.None}
	}
	pickEnemy := func() int { return enemies[w.rnd.IntN(len(enemies))] }
	var pool []*data.Skill
	for _, s := range pf.Skills {
		if s == nil || (s.Field != 0 && s.Field != 1) || s.Func == "PETSKILL_None" ||
			s.Target == data.MagicTargetOneRow || s.Target == data.MagicTargetAllRows {
			continue
		}
		pool = append(pool, s)
	}
	if len(pool) == 0 {
		return battle.Command{Kind: battle.Attack, Target: pickEnemy()}
	}
	s := pool[w.rnd.IntN(len(pool))]
	target := 0
	switch s.Target {
	case data.MagicTargetMyself, data.MagicTargetNone, data.MagicTargetAllMySide:
		target = pf.Slot
	case data.MagicTargetAllOtherSide:
		target = enemies[0]
	default:
		target = pickEnemy()
	}
	return battle.Command{Kind: battle.Attack, Target: target, Skill: s}
}
