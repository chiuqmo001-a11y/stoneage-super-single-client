//go:build bountysim

package world

// 参照队伍的新测法（2026-12-02 审查后）：
//   - 每场开战前把本体与分身队里跨场累加的状态还原（simResetParty：魔抗经验）；对手队伍每场重新构造；所以格与格、表与表之间不互相污染，和测量顺序无关；
//   - 参照队伍至少独立构造 10 支（陪打队友的宠物是随机抽的），每支各打固定场数，每格报这 10 支的均值与标准差（标准差里含每支只打几场的抽样波动）。

import (
	"fmt"
	"math"
	"testing"
)

const simRefTeams = 10 // 每种陪打配置独立构造的参照队伍数

// simRefSet 是一批独立构造的参照队伍（simMaxedAt(Era40, 4)）：grind = 刷怪配置的陪打，boss = 头目战配置的陪打。
type simRefSet struct{ grind, boss []*simHero }

func (w *World) simBuildRefSet(t *testing.T, n int) (simRefSet, string) {
	t.Helper()
	pl, pn := w.simMaxedAt(Era40, 4)
	var rs simRefSet
	for i := 0; i < n; i++ {
		rs.grind = append(rs.grind, w.simBuildHero(t, pl))
		b := w.simBuildHero(t, pl)
		w.Do(func() {
			e := w.players[b.id]
			w.cloneApplyPreset(e, "boss")
			if !e.cloneBossMode {
				t.Errorf("本体应是头目战配置")
			}
			b.snapChar, b.snapInv, b.snapPets = e.char, e.inv.String(), e.pets.String()
		})
		rs.boss = append(rs.boss, b)
	}
	return rs, pn
}

// simAgg 是一格的汇总：10 支队伍各自的胜率（%）的均值与标准差，以及胜场平均回合、剩血。
type simAgg struct {
	Mean, Std    float64
	Turns, HP    float64
	Timeouts, N  int
	PerTeamRates []float64
}

func (a simAgg) String() string { return fmt.Sprintf("%.0f%%（±%.0f）", a.Mean, a.Std) }

func simAggregate(rates []float64, turns, hp []float64, timeouts, n int) simAgg {
	var m float64
	for _, r := range rates {
		m += r
	}
	m /= float64(len(rates))
	var v float64
	for _, r := range rates {
		v += (r - m) * (r - m)
	}
	a := simAgg{Mean: m, Std: math.Sqrt(v / float64(max(1, len(rates)-1))), Timeouts: timeouts, N: n, PerTeamRates: rates}
	for i := range turns {
		a.Turns += turns[i] / float64(len(turns))
		a.HP += hp[i] / float64(len(hp))
	}
	return a
}

// simKingMulti：每支参照队伍各打 k 场黑暗精灵王。
func (w *World) simKingMulti(heroes []*simHero, king simBoss, k int) simAgg {
	var rates, turns, hp []float64
	to, n := 0, 0
	for _, h := range heroes {
		r := w.simRun(h, king, k)
		rates = append(rates, r.WinPct())
		turns = append(turns, r.Turns/float64(max(1, r.Wins)))
		hp = append(hp, r.HPLeft/float64(max(1, r.Wins))*100)
		to += r.Timeouts
		n += r.N
	}
	return simAggregate(rates, turns, hp, to, n)
}

// simVsMulti：每支参照队伍各打 k 场对手队伍 team。
func (w *World) simVsMulti(heroes []*simHero, team vsTeamDef, k int) simAgg {
	var rates, turns, hp []float64
	to, n := 0, 0
	for _, h := range heroes {
		r := w.simRunVs(h, team, k)
		rates = append(rates, float64(r.Wins)*100/float64(max(1, r.N)))
		turns = append(turns, r.Turns/float64(max(1, r.Wins)))
		hp = append(hp, r.HPLeft/float64(max(1, r.Wins))*100)
		to += r.Timeouts
		n += r.N
	}
	return simAggregate(rates, turns, hp, to, n)
}

// TestVsRefNoDrift：同一支参照队伍连打 100 场，前 50 场与后 50 场没有系统性爬升（审查发现的毛病：魔抗经验跨场累加，
// 打有咒术攻击的头目时越打越耐打）。头目战配置的陪打十支队伍合起来比前后两半：
// 打黑暗精灵王看「撑了几回合」（新方法下基本全输，胜率是 0，用撑的回合数才灵敏），打「圣兽卫队 0.95」看胜率。
func TestVsRefNoDrift(t *testing.T) {
	w := simSetup(t)
	rs, _ := w.simBuildRefSet(t, simRefTeams)
	king := simBoss{Name: "黑暗精灵王(Lv120)", NPCFloor: 30619, NPCName: "黑暗精灵王"}
	team := withBrain(vsFullTeams()[2], vsBrainAll())
	team.Strength = 0.95
	for _, c := range []struct {
		name string
		fn   func(h *simHero, e *entity) float64
	}{
		{"黑暗精灵王（撑的回合数）", func(h *simHero, e *entity) float64 {
			_, turns, _, _, _, _ := w.simFight(h, e, w.simBossFighters(king))
			return float64(turns)
		}},
		{"圣兽卫队 0.95（胜率）", func(h *simHero, e *entity) float64 {
			if win, _, _, _, _ := w.simFightVs(h, e, team); win {
				return 1
			}
			return 0
		}},
	} {
		var a, b []float64
		for _, h := range rs.boss {
			var vals []float64
			w.Do(func() {
				e := w.players[h.id]
				w.Rules.EnemyGuardRate = 0.5
				for i := 0; i < 100; i++ {
					vals = append(vals, c.fn(h, e))
				}
			})
			a = append(a, vals[:50]...)
			b = append(b, vals[50:]...)
		}
		mean := func(x []float64) (m, v float64) {
			for _, y := range x {
				m += y
			}
			m /= float64(len(x))
			for _, y := range x {
				v += (y - m) * (y - m)
			}
			return m, v / float64(len(x)-1)
		}
		m1, v1 := mean(a)
		m2, v2 := mean(b)
		se := math.Sqrt(v1/float64(len(a))+v2/float64(len(b))) + 1e-9
		t.Logf("%s：前 50 场均值 %.3f，后 50 场 %.3f（%d 支队伍合计），标准误 %.3f", c.name, m1, m2, simRefTeams, se)
		if math.Abs(m2-m1) > 3*se {
			t.Errorf("%s：前后两半差 %.3f（> 3 倍标准误 %.3f）：状态在跨场变化", c.name, m2-m1, se)
		}
	}
}
