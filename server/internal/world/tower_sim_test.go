//go:build bountysim

package world

import (
	"fmt"
	"testing"

	"sa/server/internal/battle"
)

func TestTower15FloorsBenchmark(t *testing.T) {
	w := simSetup(t)

	// Verify all 3 pet pools are 100% legal <= Era 4.0 authentic pets
	w.Do(func() {
		allPool5 := append([]towerPetPoolEntry{}, towerPetPool5Base...)
		for _, eid := range append(append([]int{}, cloneMateTigers...), cloneMateDragons...) {
			en := w.game.Battle.Enemies[eid]
			tp := w.game.Battle.Temps[en.TempNo]
			allPool5 = append(allPool5, towerPetPoolEntry{eid, tp.Name})
		}
		for _, pc := range []struct {
			fl   int
			pool []towerPetPoolEntry
		}{{5, allPool5}, {10, towerPetPool10}, {15, towerPetPool15}} {
			for _, ent := range pc.pool {
				if err := w.vsCheckPet(ent.EID); err != nil {
					t.Errorf("塔%d层奖池宠物 %d(%s) 不合法：%v", pc.fl, ent.EID, ent.Name, err)
				}
				pt, g := w.newTowerRewardPet(ent.EID, 1)
				if pt == nil || pt.Name != ent.Name || g < gradeUpper {
					t.Errorf("塔%d层奖池宠物 %d 期望名 %s 上等起，生成 %v grade=%d", pc.fl, ent.EID, ent.Name, pt, g)
				}
			}
		}
	})

	elems := [4][4]int{{5, 5, 0, 0}, {0, 5, 5, 0}, {0, 0, 5, 5}, {5, 0, 0, 5}}
	buildTop2H := func(idx int, el [4]int) *simHero {
		c, _ := enterPlayer(t, w, w.db, fmt.Sprintf("tsim_%d", idx), 1_000_000, 140)
		id := int(c.ID)
		var h *simHero
		w.Do(func() {
			e := w.players[id]
			w.setEra(e, Era40)
			e.char.Level, e.char.Trans = 140, 5
			pts := cloneAllocate(cloneMatePoints, [4]int{20, 40, 10, 30})
			e.char.Vital, e.char.Str, e.char.Tgh, e.char.Dex, e.char.Points = pts[0], pts[1], pts[2], pts[3], 0
			e.char.Earth, e.char.Water, e.char.Fire, e.char.Wind = el[0], el[1], el[2], el[3]
			e.inv = &inventory{}
			put := func(slot, itemID int) {
				if def := w.game.Items[itemID]; def != nil {
					it := w.newItem(def)
					it.Refine = eraRefineCap(Era40)
					e.inv[slot] = it
				}
			}
			put(0, 20275)
			put(1, 1292)
			put(2, 20281)
			put(3, 1337)
			put(4, 18307)
			e.char.Items = e.inv.String()
			e.pets = &petBag{Battle: -1, Ride: -1, LearnRide: RidePetLevel}
			wt := w.newVsPet(1610, e.char.ID, 140, 1, vsGradeTop)
			mb := w.newVsPet(353, e.char.ID, 140, 1, vsGradeTop)
			vsSetSkills(mb, []int{1, 2, 41, 52, 12})
			jp := w.newVsPet(1946, e.char.ID, 140, 1, vsGradeTop)
			vsSetSkills(jp, []int{1, 2, 11, 40, 51})
			sWT, sMB, sJP := w.addPet(e, wt), w.addPet(e, mb), w.addPet(e, jp)
			if li := w.game.Ride.LicenceIndex(wt.Sprite); li >= 0 {
				e.pets.Licence[0] |= 1 << li
			}
			e.pets.Battle, e.pets.Ride = sMB, sWT
			e.char.Pets = e.pets.String()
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
	buildEra25 := func(idx int, el [4]int) *simHero {
		c, _ := enterPlayer(t, w, w.db, fmt.Sprintf("tsim25_%d", idx), 1_000_000, 100)
		id := int(c.ID)
		var h *simHero
		w.Do(func() {
			e := w.players[id]
			w.setEra(e, Era25)
			e.char.Level, e.char.Trans = 100, 0
			pts := cloneAllocate(300, [4]int{25, 40, 10, 25})
			e.char.Vital, e.char.Str, e.char.Tgh, e.char.Dex, e.char.Points = pts[0], pts[1], pts[2], pts[3], 0
			e.char.Earth, e.char.Water, e.char.Fire, e.char.Wind = el[0], el[1], el[2], el[3]
			e.inv = &inventory{}
			put := func(slot, itemID int) {
				if def := w.game.Items[itemID]; def != nil {
					it := w.newItem(def)
					it.Refine = eraRefineCap(Era25)
					e.inv[slot] = it
				}
			}
			put(0, 1545) // 2.5 合成斧
			put(1, 1292) // 滋润铠
			put(2, 1347) // 合成兜
			put(3, 1337) // 恩惠饰品
			put(4, 18307)
			e.char.Items = e.inv.String()
			e.pets = &petBag{Battle: -1, Ride: -1, LearnRide: RidePetLevel}
			rideEnt := w.towerMatchRideEntry(e.char.Sprite, cloneMateTigers)
			rt := w.newVsPet(rideEnt.EID, e.char.ID, 100, 0, vsGradeUpper)
			mainP := w.newVsPet(55, e.char.ID, 100, 0, vsGradeUpper) // 0转 Lv100 扬奇洛斯
			vsSetSkills(mainP, []int{1, 2, 41, 52, 12})
			spP := w.newVsPet(352, e.char.ID, 100, 0, vsGradeUpper) // 0转 Lv100 巴朵兰恩
			vsSetSkills(spP, []int{1, 2, 41, 52, 12})
			sRT, sM, sSP := w.addPet(e, rt), w.addPet(e, mainP), w.addPet(e, spP)
			e.pets.Battle, e.pets.Ride = sM, sRT
			e.char.Pets = e.pets.String()
			w.cloneAdd(e, 4)
			w.handleCloneAndWarpCmd(e, "/clone preset boss")
			w.handleCloneAndWarpCmd(e, "/clone role 2 healer")
			for sl := 1; sl <= 4; sl++ {
				w.cloneConfigure(e, sl, "pet", fmt.Sprintf("b:%d", sM))
				w.cloneConfigure(e, sl, "spare", fmt.Sprintf("b:%d", sSP))
				w.cloneConfigure(e, sl, "armor", "1292")
			}
			w.alignCloneMates(e)
			w.fullHealPartyWithClones(e)
			h = &simHero{id: id, snapChar: e.char, snapInv: e.inv.String(), snapPets: e.pets.String()}
		})
		return h
	}
	heroes25 := make([]*simHero, 4)
	for i, el := range elems {
		heroes25[i] = buildEra25(i, el)
	}
	heroes := make([]*simHero, 4)
	for i, el := range elems {
		heroes[i] = buildTop2H(i, el)
	}

	runFloor := func(hs []*simHero, fl int, n int) {
		var wins, timeouts int
		var totTurns, totHP float64
		var sampleHP, sampleAtk, sampleDef, sampleCnt int
		per := max(1, n/4)
		title, lv, _, _ := towerStageInfo(fl)
		w.Do(func() {
			w.Rules.EnemyGuardRate = 0.5
			for hi, h := range hs {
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
					enemies := w.buildTowerFighters(fl)
					if hi == 0 && i == 0 {
						sampleCnt = len(enemies)
						for _, ef := range enemies {
							sampleHP += ef.MaxHP
							sampleAtk += ef.Atk
							sampleDef += ef.Def
						}
					}
					res := ""
					w.startBattleWith(e, enemies, nil, func(r string, _ []*entity) { res = r })
					if e.fight == nil {
						continue
					}
					room := e.fight.room
					turns := 0
					for e.fight != nil && turns < 60 {
						focus := -1
						bestMaxHP := -1
						for s := battle.SideOffset; s < battle.Slots; s++ {
							if f := room.b.F[s]; f != nil && f.Alive() && f.MaxHP > bestMaxHP {
								bestMaxHP = f.MaxHP
								focus = s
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
					if e.fight != nil {
						timeouts++
						w.abandonBattle(e)
					} else if res == "win" {
						wins++
						totTurns += float64(turns)
						var hp, mx float64
						for s := 0; s < battle.SideOffset; s++ {
							if f := room.b.F[s]; f != nil && (f.Player || f.Pet) {
								mx += float64(f.MaxHP)
								hp += float64(max(0, f.HP))
							}
						}
						if mx > 0 {
							totHP += hp / mx
						}
					}
				}
			}
		})
		tot := per * 4
		avgT, avgHP := 0.0, 0.0
		if wins > 0 {
			avgT = totTurns / float64(wins)
			avgHP = totHP / float64(wins) * 100
		}
		t.Logf("| %2dF | %-22s | Lv%3d | %2d只 | 血%3.0f%%/攻%3.0f%% | 总HP%5d 攻%4d 防%4d | 胜率 %5.1f%% | %4.1f回 | 剩%2.0f%% |",
			fl, title, lv, sampleCnt, towerFloors15[fl-1].hpAnchor*100, towerFloors15[fl-1].atkAnchor*100, sampleHP, sampleAtk, sampleDef,
			float64(wins)*100/float64(tot), avgT, avgHP)
	}

	t.Log("=== 试炼之塔 1–5 层实测（2.5 五人队 0转Lv100，每层 200 局）===")
	for fl := 1; fl <= 5; fl++ {
		runFloor(heroes25, fl, 200)
	}
	t.Log("=== 试炼之塔 1–15 层实测（顶配 4.0 双奶点杀，1–7层200局 / 8–15层400局，参照：黑暗精灵王 100%=45.0% / 150%=12.5%）===")
	for fl := 1; fl <= 15; fl++ {
		n := 200
		if fl >= 8 {
			n = 400
		}
		runFloor(heroes, fl, n)
	}
}
