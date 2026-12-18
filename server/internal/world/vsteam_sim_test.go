//go:build bountysim

package world

// 真人式对手队伍的强度表（2026-12-02）：参照队伍 simMaxedAt(Era40, 4)（练满 5 转 140、3.0-4.0 装备、满编陪打）打默认五人阵，
// 强度系数一档一档扫，每档 BSIM_N 场（默认 200，出表用 100），交 胜率 / 平均回合 / 胜场剩血 / 平均倒地。
// 参照队伍的陪打有两种配置各出一份：模拟器里 simBuildHero 建的是刷怪配置（grind：等级点数跟本体、装备抄本体的模拟装备），
// 另一份把同一个本体的陪打切成头目战配置（boss：5 转 140、625 点、整套档案装备、头目打法）。
//
// 运行：go test -tags bountysim -run TestVsTeamStrengthTable -v -timeout 3600s ./internal/world
// 环境变量：BSIM_N、BSIM_KS（逗号分隔的强度）、BSIM_OUT（结果档目录）。

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"sa/server/internal/battle"
)

type vsSimStat struct {
	N, Wins, Timeouts int
	Turns, HPLeft, KO float64
}

func (s vsSimStat) String() string {
	wins := float64(max(1, s.Wins))
	return fmt.Sprintf("胜率 %5.1f%%  回合 %5.1f  胜场剩血 %3.0f%%  倒地 %.2f  超时 %d", float64(s.Wins)*100/float64(max(1, s.N)), s.Turns/wins, s.HPLeft/wins*100, s.KO/float64(max(1, s.N)), s.Timeouts)
}

// simFightVs 打一场对手队伍：同 simFight（本体每回合普攻集火、宠物用最好的攻击技，陪打队友照他们自己的 AI），只是开战用 startBattleVsTeam。
func (w *World) simFightVs(h *simHero, e *entity, team vsTeamDef) (win bool, turns int, hpLeft float64, ko int, timeout bool) {
	e.char = h.snapChar
	e.inv = parseInventory(h.snapInv)
	e.pets = parsePets(h.snapPets)
	w.fullHealPartyWithClones(e)
	w.simResetParty(e) // 同 simFight：魔抗经验等跨场累加的状态每场还原
	e.char.Exp = -1 << 40
	for _, pt := range e.pets.Pets {
		if pt != nil {
			pt.Exp = -1 << 40
			pt.VariableAI = battle.MaxVariableAI
		}
	}
	result := ""
	if !w.startBattleVsTeam(e, team, func(res string, members []*entity) { result = res }) || e.fight == nil {
		return false, 0, 0, 0, false
	}
	room := e.fight.room
	visual := foeOrder(0)
	for e.fight != nil && turns < simTurnLimit {
		focus := -1
		for _, s := range visual {
			if f := room.b.F[s]; f != nil && f.Alive() {
				focus = s
				break
			}
		}
		if focus < 0 {
			break
		}
		ft := e.fight
		if room.b.F[ft.slot].Alive() {
			ft.cmd = &battle.Command{Kind: battle.Attack, Target: focus}
			w.syncCloneFocusTarget(room, e, *ft.cmd)
		}
		if pf := room.b.F[ft.slot+5]; ft.pet >= 0 && pf != nil && pf.Alive() {
			ft.petCmd = &battle.Command{Kind: battle.Attack, Target: focus, Skill: pickBestAttackSkill(pf, true)}
		}
		w.resolveTurn(room)
		turns++
	}
	if room.timer != nil {
		room.timer.Stop()
	}
	timeout = e.fight != nil
	if e.fight != nil {
		w.abandonBattle(e)
	}
	var hp, mx float64
	for slot := 0; slot < battle.SideOffset; slot++ {
		if f := room.b.F[slot]; f != nil && (f.Player || f.Pet) {
			mx += float64(f.MaxHP)
			hp += float64(max(0, f.HP))
			if f.Player && !f.Alive() {
				ko++
			}
		}
	}
	if mx > 0 {
		hpLeft = hp / mx
	}
	win = !timeout && result == "win"
	return
}

func (w *World) simRunVs(h *simHero, team vsTeamDef, n int) vsSimStat {
	var r vsSimStat
	w.Do(func() {
		e := w.players[h.id]
		w.Rules.EnemyGuardRate = 0.5
		for i := 0; i < n; i++ {
			win, turns, hpLeft, ko, to := w.simFightVs(h, e, team)
			r.N++
			r.KO += float64(ko)
			if to {
				r.Timeouts++
			}
			if win {
				r.Wins++
				r.Turns += float64(turns)
				r.HPLeft += hpLeft
			}
		}
	})
	return r
}

func vsSimStrengths() []float64 {
	if s := os.Getenv("BSIM_KS"); s != "" {
		var out []float64
		for _, p := range strings.Split(s, ",") {
			if v, err := strconv.ParseFloat(strings.TrimSpace(p), 64); err == nil {
				out = append(out, v)
			}
		}
		return out
	}
	return []float64{0.6, 0.65, 0.72, 0.85, 0.92, 0.95, 1.0, 1.08, 1.12, 1.2}
}

// TestVsTeamStrengthTable：参照队伍（满编陪打：刷怪配置 / 头目战配置）× 默认五人阵 × 强度。
// 2026-12-02 审查后的新测法：每种陪打配置独立构造 10 支参照队伍、每场开战前还原魔抗经验（simResetParty）、每格报 10 支的均值与标准差
// （旧表用一支队伍连着打，魔抗经验跨场累加，数字作废）。每格 BSIM_N 场（默认 200，平分给 10 支）。
func TestVsTeamStrengthTable(t *testing.T) {
	w := simSetup(t)
	n := simN() / simRefTeams
	o := &simOutput{t: t}
	rs, pn := w.simBuildRefSet(t, simRefTeams)
	o.line("# 真人式对手队伍强度表（新测法；每格 %d 支参照队伍 × %d 场 = %d 场）", simRefTeams, n, simRefTeams*n)
	o.line("参照队伍：练满 5 转 140（点 625、%s 装备、战宠 %s Lv140 上等、骑 Lv140 老虎）＋ 4 名陪打；本体每回合普攻集火，宠物用最好的攻击技。", simMaxedGearFor(Era40).Name, pn)
	o.line("对手：默认五人阵（高敏控场、高敏攻击、低敏攻击、高敏医生、低敏医生），5 转 140、625 点 × 强度，宠物等级 140 × 强度，骑宠、备用宠，AI 同陪打（头目战配置）。")
	o.line("格内：参照队伍胜率均值（±10 支的标准差）/ 胜场平均回合 / 胜场剩血。")
	for _, ref := range []struct {
		name string
		hs   []*simHero
	}{{"陪打＝刷怪配置（模拟器默认：抄本体装备、3 输出 + 1 奶妈）", rs.grind}, {"陪打＝头目战配置（5 转 140、档案装备、2 输出 + 1 控场 + 1 奶妈）", rs.boss}} {
		o.line("")
		o.line("## %s", ref.name)
		o.line("| 强度 | 胜率 | 平均回合 | 胜场剩血 |")
		o.line("|---|---|---|---|")
		for _, k := range vsSimStrengths() {
			r := w.simVsMulti(ref.hs, vsDefaultTeam(5, k), n)
			o.line("| %.2f | %s | %.1f | %.0f%% |", k, r, r.Turns, r.HP)
		}
	}
	o.save("vsteam_strength.txt")
}

// TestVsRealEndgame40Benchmark 只按「顶配 4.0 双奶点杀」（5转140 + 1转140极品宠 + 4.0精炼7顶配装 + 图鉴15% + 4庄园光环 + 2攻1控2奶 + 优先点杀奶妈）
// 实测全部 9 大庄园 × 3 轮（共 27 场）的真实胜率（平摊 4 种双属性 地5水5/水5火5/火5风5/风5地5 消除单属性偏置）。
// 运行：BSIM_N=60 go test -tags bountysim -run TestVsRealEndgame40Benchmark -v -timeout 600s ./internal/world
func TestVsRealEndgame40Benchmark(t *testing.T) {
	w := simSetup(t)
	n := 60
	if s := os.Getenv("BSIM_N"); s != "" {
		if v, err := strconv.Atoi(s); v > 0 && err == nil {
			n = v
		}
	}

	elems := [4][4]int{{5, 5, 0, 0}, {0, 5, 5, 0}, {0, 0, 5, 5}, {5, 0, 0, 5}}
	buildTop2H := func(idx int, el [4]int) *simHero {
		c, _ := enterPlayer(t, w, w.db, fmt.Sprintf("top2h_%d", idx), 1_000_000, 140)
		id := int(c.ID)
		var h *simHero
		w.Do(func() {
			e := w.players[id]
			w.setEra(e, Era40)
			e.char.Level, e.char.Trans = 140, 5
			pts := cloneAllocate(cloneMatePoints, [4]int{20, 40, 10, 30})
			e.char.Vital, e.char.Str, e.char.Tgh, e.char.Dex, e.char.Points = pts[0], pts[1], pts[2], pts[3], 0
			e.char.Earth, e.char.Water, e.char.Fire, e.char.Wind = el[0], el[1], el[2], el[3]

			// 顶配 4.0 毕业装（精炼 +7）
			e.inv = &inventory{}
			put := func(slot, itemID int) {
				if def := w.game.Items[itemID]; def != nil {
					it := w.newItem(def)
					it.Refine = eraRefineCap(Era40)
					e.inv[slot] = it
				}
			}
			put(0, 20275) // 铜兜3
			put(1, 1292)  // 真灵力铠
			put(2, 20281) // 铁棍3
			put(3, 1337)  // 英雄手环
			put(4, 18307) // B3 毒石抗
			e.char.Items = e.inv.String()

			// 真实 1 转 140 极品战宠（机暴 353）+ 备用（机豹 1946）+ 统一坐骑（白虎 1610）
			e.pets = &petBag{Battle: -1, Ride: -1, LearnRide: RidePetLevel}
			wt := w.newVsPet(1610, e.char.ID, 140, 1, vsGradeTop)
			mb := w.newVsPet(353, e.char.ID, 140, 1, vsGradeTop)
			vsSetSkills(mb, []int{1, 2, 41, 52, 12})
			jp := w.newVsPet(1946, e.char.ID, 140, 1, vsGradeTop)
			vsSetSkills(jp, []int{1, 2, 11, 40, 51})
			sWT := w.addPet(e, wt)
			sMB := w.addPet(e, mb)
			sJP := w.addPet(e, jp)
			if idx := w.game.Ride.LicenceIndex(wt.Sprite); idx >= 0 {
				e.pets.Licence[0] |= 1 << idx
			}
			e.pets.Battle = sMB
			e.pets.Ride = sWT
			e.char.Pets = e.pets.String()

			// 满图鉴（+15%）+ 尼斯 4 庄园光环
			dm := w.loadPokedex(e)
			cat := w.pokedexCatalog()
			for i := 0; i < len(cat) && i < 120; i++ {
				dm[cat[i].TempNo] = cat[i].Name
			}
			w.savePokedex(e)
			st := w.loadManorState(e)
			for i := 0; i < 4; i++ {
				st.Manors[i].Owned = true
			}
			w.saveManorState(e, st)

			// 4 名 Boss 分身：实战双奶阵（1攻 + 1控 + 2奶），统一白虎坐骑 + 1转极品机暴/机豹 + 复制玩家精炼+7装
			w.cloneAdd(e, 4)
			w.handleCloneAndWarpCmd(e, "/clone preset boss")
			w.handleCloneAndWarpCmd(e, "/clone role 2 healer")
			w.cloneConfigure(e, 0, "ride_all", fmt.Sprintf("b:%d", sWT))
			for sl := 1; sl <= 4; sl++ {
				w.cloneConfigure(e, sl, "pet", fmt.Sprintf("b:%d", sMB))
				w.cloneConfigure(e, sl, "spare", fmt.Sprintf("b:%d", sJP))
				w.cloneConfigure(e, sl, "armor", "1292")
				if sl == 1 {
					w.cloneConfigure(e, sl, "weapon", "20281")
					w.cloneConfigure(e, sl, "deco1", "1337")
				}
			}
			w.alignCloneMates(e)
			w.fullHealPartyWithClones(e)
			h = &simHero{id: id, snapChar: e.char, snapInv: e.inv.String(), snapPets: e.pets.String()}
		})
		return h
	}

	heroes := make([]*simHero, 4)
	for i, el := range elems {
		heroes[i] = buildTop2H(i, el)
	}

	runTop2HSmart := func(team vsTeamDef) vsSimStat {
		var r vsSimStat
		per := max(1, n/len(heroes))
		w.Do(func() {
			w.Rules.EnemyGuardRate = 0.5
			for _, h := range heroes {
				e := w.players[h.id]
				for i := 0; i < per; i++ {
					e.char = h.snapChar
					e.inv = parseInventory(h.snapInv)
					e.pets = parsePets(h.snapPets)
					w.fullHealPartyWithClones(e)
					w.simResetParty(e)
					e.char.Exp = -1 << 40
					for _, pt := range e.pets.Pets {
						if pt != nil {
							pt.Exp = -1 << 40
							pt.VariableAI = battle.MaxVariableAI
						}
					}
					result := ""
					if !w.startBattleVsTeam(e, team, func(res string, _ []*entity) { result = res }) || e.fight == nil {
						continue
					}
					room := e.fight.room
					visual := foeOrder(0)
					turns := 0
					for e.fight != nil && turns < 60 {
						focus := -1
						// 真人点杀：优先击杀站着的奶妈，其次低血人物，其次前排
						for _, m := range room.members {
							if m.vsFoe && m.cloneRole == cloneRoleHealer && m.fight != nil {
								if f := room.b.F[m.fight.slot]; f != nil && f.Alive() {
									focus = m.fight.slot
									break
								}
							}
						}
						if focus < 0 {
							bestHP := 1 << 30
							for s := 10; s < 15; s++ {
								if f := room.b.F[s]; f != nil && f.Alive() && f.HP < bestHP {
									bestHP = f.HP
									focus = s
								}
							}
						}
						if focus < 0 {
							for _, s := range visual {
								if f := room.b.F[s]; f != nil && f.Alive() {
									focus = s
									break
								}
							}
						}
						if focus < 0 {
							break
						}
						ft := e.fight
						if room.b.F[ft.slot].Alive() {
							ft.cmd = &battle.Command{Kind: battle.Attack, Target: focus}
							w.syncCloneFocusTarget(room, e, *ft.cmd)
						}
						if pf := room.b.F[ft.slot+5]; ft.pet >= 0 && pf != nil && pf.Alive() {
							ft.petCmd = &battle.Command{Kind: battle.Attack, Target: focus, Skill: pickBestAttackSkill(pf, true)}
						}
						w.resolveTurn(room)
						turns++
					}
					if room.timer != nil {
						room.timer.Stop()
					}
					timeout := e.fight != nil
					if e.fight != nil {
						w.abandonBattle(e)
					}
					var hp, mx float64
					ko := 0
					for slot := 0; slot < battle.SideOffset; slot++ {
						if f := room.b.F[slot]; f != nil && (f.Player || f.Pet) {
							mx += float64(f.MaxHP)
							hp += float64(max(0, f.HP))
							if f.Player && !f.Alive() {
								ko++
							}
						}
					}
					r.N++
					r.KO += float64(ko)
					if timeout {
						r.Timeouts++
					} else if result == "win" {
						r.Wins++
						r.Turns += float64(turns)
						if mx > 0 {
							r.HPLeft += hp / mx
						}
					}
				}
			}
		})
		return r
	}

	totN := max(1, n/len(heroes)) * len(heroes)
	t.Logf("=== 九大庄园全 27 场（仅顶配 4.0 双奶点杀，每场 %d 局，4 双属性均衡，目标 30%%–50%%）===", totN)
	t.Logf("| 庄园 | 第1场·先锋 | 第2场·精锐 | 第3场·族长王牌 |")
	t.Logf("|---|---|---|---|")
	fmtCell := func(s vsSimStat) string {
		wr := float64(s.Wins) * 100 / float64(max(1, s.N))
		if s.Wins == 0 {
			return fmt.Sprintf("0.0%% (超%d)", s.Timeouts)
		}
		avgT := s.Turns / float64(s.Wins)
		hp := s.HPLeft / float64(s.Wins) * 100
		return fmt.Sprintf("%.1f%% / %.1f回 / 剩%.0f%%", wr, avgT, hp)
	}
	inRange, outRange := 0, 0
	for mid := 0; mid < manorCount; mid++ {
		var cells [3]string
		for rd := 0; rd < manorRoundsPerMatch; rd++ {
			tm := manorVsTeam(mid, rd, manorDefaultClan(mid))
			s := runTop2HSmart(tm)
			wr := float64(s.Wins) * 100 / float64(max(1, s.N))
			mark := "✓"
			if wr < 30 || wr > 50 {
				mark = "✗"
				outRange++
			} else {
				inRange++
			}
			cells[rd] = mark + " " + fmtCell(s)
		}
		t.Logf("| %s | %s | %s | %s |", classicManors[mid].ShortName, cells[0], cells[1], cells[2])
	}
	t.Logf("汇总：落在 30%%–50%% 区间 %d/27，越界 %d/27", inRange, outRange)
}
