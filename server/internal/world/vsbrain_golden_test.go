package world

import (
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"testing"

	"sa/server/internal/battle"
)

// 「脑子」设定全关（零值）时，对手队伍的出招必须和加脑子之前逐场一致。
//
// 战斗引擎自己（行动顺序用 map 遍历取随机数）不是逐场可重现的，所以不比战斗结果，比「出招」：固定随机种子造队伍，
// 然后按一份固定的剧本摆局面（压血、倒人、上异常、打飞宠物、气不足……），每个局面清掉指令、让 AI 填一遍，
// 把每个对手的人物指令与宠物指令（种类、目标、技能、咒术、换宠）喂进一个哈希。AI 填指令不用随机数，所以同一份代码每次都得到同一个指纹。
// 预期值是加脑子之前（vsteam.go 刚合并时）的代码跑出来的。
// 如果这条失败了，说明改动动到了默认行为：先查清楚是哪一步变了，不要直接改预期值。

// vsGoldenScript 是局面剧本：每一步改一点局面，然后记一次指令。
var vsGoldenScript = []func(room *battleRoom){
	func(room *battleRoom) {}, // 开场
	func(room *battleRoom) { room.b.F[0].HP = room.b.F[0].MaxHP / 10 },
	func(room *battleRoom) { room.b.F[4].HP = 0 },
	func(room *battleRoom) { room.b.F[7].HP = room.b.F[7].MaxHP/50 + 1 },
	func(room *battleRoom) {
		room.b.F[2].SetStatus(battle.StSleep, 3)
		room.b.F[1].SetStatus(battle.StStone, 3)
	},
	func(room *battleRoom) {
		for i := 10; i < 15; i++ {
			if f := room.b.F[i]; f != nil {
				f.HP = f.MaxHP * 55 / 100
			}
		}
	},
	func(room *battleRoom) {
		for i := 10; i < 15; i++ {
			if f := room.b.F[i]; f != nil {
				f.MP = 10
			}
		}
	},
	func(room *battleRoom) {
		if f := room.b.F[11+5]; f != nil {
			f.HP, f.Flown = 0, true
		}
		if f := room.b.F[13+5]; f != nil {
			f.HP = 0
		}
	},
	func(room *battleRoom) {
		if f := room.b.F[0]; f != nil {
			f.Ride = &battle.Mount{Name: "骑宠", Level: 100, HP: 5000, MaxHP: 5000, Atk: 10, Def: 10, Quick: 10}
		}
		if f := room.b.F[10]; f != nil {
			f.HP = 0
		}
	},
	func(room *battleRoom) {
		for i := 0; i < 10; i++ {
			if f := room.b.F[i]; f != nil {
				f.HP, f.MaxHP = 1_000_000, 1_000_000
			}
		}
	},
}

func vsGoldenRun(t *testing.T, team vsTeamDef) uint64 {
	t.Helper()
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsgold")
	var sum uint64
	w.Do(func() {
		// 整个剧本在一次 Do 里跑完，换一个固定种子的随机源：期间世界的别的循环插不进来
		w.rnd = rand.New(rand.NewPCG(20261202, 7))
		w.foeSeq = 0
		w.cloneAdd(e, 4)
		e.cloneBossMode = true
		w.cloneSetRole(e, "all", "dps")
		w.cloneSetRole(e, "3", "control")
		w.cloneSetRole(e, "4", "healer")
		if !w.startBattleVsTeam(e, team, func(string, []*entity) {}) {
			t.Error("没有开战")
			return
		}
		defer w.abandonBattle(e)
		room := e.fight.room
		h := fnv.New64a()
		for step, mut := range vsGoldenScript {
			mut(room)
			clearAll(room)
			w.submitCloneCommands(room, 0)
			for _, m := range room.members {
				if !m.vsFoe || m.fight == nil {
					continue
				}
				ft := m.fight
				fmt.Fprintf(h, "[%d %d]", step, ft.slot)
				for _, c := range []*battle.Command{ft.cmd, ft.petCmd} {
					if c == nil {
						fmt.Fprint(h, "nil;")
						continue
					}
					sk, mg, sw := 0, 0, -1
					if c.Skill != nil {
						sk = c.Skill.ID
					}
					if c.Magic != nil {
						mg = c.Magic.ID
					}
					if c.Swap != nil {
						sw = c.Swap.TempNo
					}
					fmt.Fprintf(h, "%s,%d,%d,%d,%d,%d,%s;", c.Kind, c.Target, sk, mg, sw, c.MP, c.ItemFunc)
				}
			}
		}
		sum = h.Sum64()
	})
	return sum
}

// vsGoldenWant 是默认脑子（零值）的指纹：队伍名 → 哈希。
// 2026-12-03：全灭人物立即结束战斗（不再多打一轮残留宠物）+ 敌我双方主人倒下后宠物不受控随机行动，故刷新黄金指纹。
var vsGoldenWant = map[string]uint64{
	"对手队伍":  7177809806896751514,
	"毒雾游击队": 10875589443112276448,
	"重击战斧队": 9278178280462774260,
	"圣兽卫队":  8060251671913641805,
}

func TestVsZeroBrainGolden(t *testing.T) {
	teams := []vsTeamDef{vsDefaultTeam(5, 1.0)}
	teams = append(teams, vsPresetTeams...)
	for _, tm := range teams {
		got := vsGoldenRun(t, tm)
		t.Logf("GOLDEN %s %d", tm.Name, got)
		if want, ok := vsGoldenWant[tm.Name]; ok && got != want {
			t.Errorf("%s：默认脑子的出招变了：指纹 %d → %d", tm.Name, want, got)
		}
	}
}
