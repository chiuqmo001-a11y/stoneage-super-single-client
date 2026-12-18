//go:build bountysim

package world

import (
	"fmt"
	"sort"
	"testing"

	"sa/server/internal/battle"
)

// TestVsBrainTrace 是调分用的：新脑子（0 边，全开）对现有脑子（1 边），统计新脑子这边每种指令用了几次，看有没有哪一招用得太多 / 太少。
func TestVsBrainTrace(t *testing.T) {
	w := simSetup(t)
	host, _ := vsHero(t, w, "vstrace")
	n := vsEnvInt("BSIM_NT", 100)
	for _, tm := range vsSimTeams() {
		tally := map[string]int{}
		var st vsDuelStat
		w.Do(func() {
			w.Rules.EnemyGuardRate = 0.5
			for i := 0; i < n; i++ {
				room, err := w.vsBothStart(host, withBrain(tm, vsBrainAll()), withBrain(tm, vsBrain{}))
				if err != nil {
					t.Fatal(err)
				}
				turns := 0
				fell := map[int]bool{}
				for turns < 60 && len(room.members) > 0 && !room.ended {
					for _, m := range room.members {
						if m.fight == nil {
							continue
						}
						pre := ""
						if m.fight.slot/battle.SideOffset == 1 {
							pre = "对面"
						}
						ft := m.fight
						if c := ft.cmd; c != nil {
							switch c.Kind {
							case battle.Magic:
								tally[pre+"人:"+c.Magic.Name]++
							case battle.PetSwap:
								tally[pre+"人:换宠"]++
							case battle.UseItem:
								tally[pre+"人:补气"]++
							case battle.Attack:
								tally[pre+"人:攻击"]++
							}
						}
						if c := ft.petCmd; c != nil {
							if c.Skill != nil {
								tally[pre+"宠:"+c.Skill.Name]++
							} else {
								tally[pre+"宠:普攻"]++
							}
						}
					}
					if i == 0 && turns < 8 {
						for _, sl := range []int{0, 10} {
							if m := foeAt(room, sl); m != nil && m.fight.petCmd != nil {
								c := m.fight.petCmd
								nm := "普攻"
								if c.Skill != nil {
									nm = c.Skill.Name
								}
								riders := 0
								for _, f := range room.b.F {
									if f != nil && f.Alive() && f.Ride != nil && !f.Ride.Fell && f.Slot/10 != sl/10 {
										riders++
									}
								}
								t.Logf("   回合 %d 位置 %d 的宠物：%s → %d（对面还骑着 %d 个；它 HP %d）", turns, sl, nm, c.Target, riders, room.b.F[sl+5].HP)
							}
						}
					}
					w.resolveTurn(room)
					turns++
					for i := 0; i < battle.Slots; i++ {
						if f := room.b.F[i]; f != nil && f.Ride != nil && f.Ride.Fell && !fell[i] {
							fell[i] = true
							tally[fmt.Sprintf("落马的人(%d边)", i/battle.SideOffset)]++
						}
					}
				}
				winner, _ := w.vsBothRun(room, 0)
				st.N++
				switch winner {
				case 0:
					st.WinA++
				case 1:
					st.WinB++
				default:
					st.Draw++
				}
			}
		})
		var keys []string
		for k := range tally {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		s := ""
		for _, k := range keys {
			s += fmt.Sprintf(" %s=%.1f", k, float64(tally[k])/float64(n))
		}
		t.Logf("%s：新脑子 %d 胜 %d 负 %d 平；每场用招次数：%s", tm.Name, st.WinA, st.WinB, st.Draw, s)
	}
}
