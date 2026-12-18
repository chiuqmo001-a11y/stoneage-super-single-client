//go:build bountysim

package world

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"sa/server/internal/data"
)

// 参照物：列出所有战斗 NPC（NPCEnemy，各版本任务头目）与各纪元终章头目、试炼之塔守关阵容的数值。
// 数值 = 同一套 battle.NewEnemy 在敌人编号的等级（LvMin..LvMax 的中间值）算出来的平均四围（成长随机，取 100 次平均）。

type refEnemy struct {
	id               int
	name             string
	lvMin, lvMax     int
	hp, atk, def, qk float64
	skills           string
	tactic           string
}

func (w *World) refEnemyStats(eid, lv int) refEnemy {
	en := w.game.Battle.Enemies[eid]
	if en == nil {
		return refEnemy{id: eid, name: "?"}
	}
	r := refEnemy{id: eid, lvMin: en.LvMin, lvMax: en.LvMax, tactic: en.Tactics}
	if lv <= 0 {
		lv = (en.LvMin + en.LvMax) / 2
	}
	const n = 100
	var sk []string
	for i := 0; i < n; i++ {
		f := enemyFighter(w, en, lv, 15)
		r.hp += float64(f.MaxHP) / n
		r.atk += float64(f.Atk) / n
		r.def += float64(f.Def) / n
		r.qk += float64(f.Quick) / n
		r.name = f.Name
		if i == 0 {
			for _, s := range f.Skills {
				if s != nil && s.Func != "PETSKILL_NormalAttack" && s.Func != "PETSKILL_NormalGuard" {
					sk = append(sk, s.Name)
				}
			}
		}
	}
	r.skills = strings.Join(sk, "/")
	return r
}

func TestBountySimDumpBossNPCs(t *testing.T) {
	w, _, _ := setup(t)
	type line struct {
		era     int
		floor   int
		name    string
		ids     []int
		sumHP   float64
		maxLv   int
		text    string
		sortKey float64
	}
	var lines []line
	for fl, m := range w.floors {
		for _, n := range m {
			if n.npc == nil || n.npc.Function != "NPCEnemy" {
				continue
			}
			arg := n.npc.Arg
			var ids []int
			for i, s := range enemyNo(arg, 64) {
				if i >= 10 {
					break
				}
				ids = append(ids, data.Atoi(s))
			}
			if len(ids) == 0 {
				continue
			}
			l := line{era: floorRequiredEra(fl), floor: fl, name: n.name, ids: ids}
			var parts []string
			for _, id := range ids {
				r := w.refEnemyStats(id, 0)
				l.sumHP += r.hp
				l.maxLv = max(l.maxLv, r.lvMax)
				l.sortKey += r.hp + (r.atk+r.def)*5
				parts = append(parts, fmt.Sprintf("%s#%d(Lv%d-%d HP%.0f 攻%.0f 防%.0f 敏%.0f %s)", r.name, id, r.lvMin, r.lvMax, r.hp, r.atk, r.def, r.qk, r.skills))
			}
			l.text = strings.Join(parts, " + ")
			lines = append(lines, l)
		}
	}
	sort.Slice(lines, func(i, j int) bool {
		if lines[i].era != lines[j].era {
			return lines[i].era < lines[j].era
		}
		return lines[i].sortKey > lines[j].sortKey
	})
	var sb strings.Builder
	for _, l := range lines {
		sb.WriteString(fmt.Sprintf("纪元%d 楼层%d NPC[%s] 只数%d 最高等级%d 总HP%.0f :: %s\n", l.era, l.floor, l.name, len(l.ids), l.maxLv, l.sumHP, l.text))
	}
	_ = os.WriteFile(bountySimOut+"boss_npcs.txt", []byte(sb.String()), 0o644)
	t.Logf("%d 个战斗 NPC", len(lines))
}

func TestBountySimDumpEraBosses(t *testing.T) {
	w, _, _ := setup(t)
	var sb strings.Builder
	for _, d := range eraDefs {
		sb.WriteString(fmt.Sprintf("== 纪元%d %s 终章 %s Lv%d\n", d.Era, d.Ver, d.BossName, d.BossLv))
		for _, id := range d.BossEIDs {
			r := w.refEnemyStats(id, d.BossLv)
			sb.WriteString(fmt.Sprintf("   %s#%d HP%.0f 攻%.0f 防%.0f 敏%.0f 技:%s 方针:%s\n", r.name, id, r.hp, r.atk, r.def, r.qk, r.skills, r.tactic))
		}
	}
	for fl := 5; fl <= 30; fl += 5 {
		title, lv, eids, _ := towerStageInfo(fl)
		sb.WriteString(fmt.Sprintf("== 塔%d层 %s Lv%d\n", fl, title, lv))
		for _, id := range eids {
			r := w.refEnemyStats(id, lv)
			sb.WriteString(fmt.Sprintf("   %s#%d HP%.0f 攻%.0f 防%.0f 敏%.0f 技:%s 方针:%s\n", r.name, id, r.hp, r.atk, r.def, r.qk, r.skills, r.tactic))
		}
	}
	_ = os.WriteFile(bountySimOut+"era_bosses.txt", []byte(sb.String()), 0o644)
	t.Log(sb.String())
}
