package world

import (
	"context"
	"fmt"
	"os"
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/store"
)

// 队伍强度对比（只在 CLONE_STRENGTH=1 时跑，结果写进实施回报）：
// 旧 = 本体 + 4 个整个复制本体的分身；新 = 本体 + 4 个陪打队友（同等级同总点数、配点不同、自己的同纪元战宠与骑宠）。
// 三种测法各打 N 场取平均：输出（敌人不还手、血很多，6 回合打掉的血）、生存（敌人正常打、血 ×10，6 回合我方掉的血与倒地数）、
// 实战（5 只同级敌人，打赢要几回合、胜率）。阵容一律标准刷怪阵（3 输出 + 1 奶妈、集火开），本体每回合普攻集火目标。

type strengthCase struct {
	name                 string
	level, petLv, rideLv int
	era                  int
}

type strengthResult struct {
	dmg, taken, ko, turns, wins float64
	atk, hp, quick              float64
}

func TestCloneMateStrengthReport(t *testing.T) {
	if os.Getenv("CLONE_STRENGTH") == "" {
		t.Skip("设 CLONE_STRENGTH=1 才跑")
	}
	w, _, _ := setup(t)
	heal := combatMagicItem(t, w.game, "MAGIC_Recovery")
	cases := []strengthCase{
		{"低 Lv20 无骑", 20, 18, 0, Era25},
		{"中 Lv60 无骑", 60, 58, 0, Era25},
		{"中 Lv60 骑虎", 60, 58, 60, Era25},
		{"高 Lv110 骑虎（3.0-4.0）", 110, 105, 110, Era40},
		{"高 Lv110 无骑（3.0-4.0）", 110, 105, 0, Era40},
	}
	const n = 30
	for ci, sc := range cases {
		var old, neu strengthResult
		for run := 0; run < n; run++ {
			for _, mode := range []string{"old", "new"} {
				name := fmt.Sprintf("st%d%s%d", ci, mode, run)
				id := strengthHero(t, w, name, sc)
				equipMagicItem(w, id, heal)
				r := &old
				if mode == "new" {
					r = &neu
				}
				w.Do(func() {
					e := w.players[id]
					e.char.MP = 100
					e.eraCache = sc.era
					e.char.Exp = -1 << 40 // 不让打几场就升级，新旧两组才比得准
					w.cloneAdd(e, partyMax-1)
					if mode == "old" {
						for i, m := range mates(e) {
							oldStyleClone(w, e, m, i+1)
						}
					}
					w.cloneApplyPreset(e, "grind")
					// 拆因素用：CLONE_STRENGTH_SAMEPET 让新队友都带红人龙（和本体同种），CLONE_STRENGTH_ALLDPS 全员输出（不放奶妈）
					if mode == "new" && os.Getenv("CLONE_STRENGTH_SAMEPET") != "" {
						for _, m := range mates(e) {
							m.cloneMate.pet = w.newCloneGrowPet(57, int64(m.id))
							w.cloneAlign(e, m)
						}
					}
					if os.Getenv("CLONE_STRENGTH_ALLDPS") != "" {
						w.cloneSetRole(e, "all", "dps")
					}
					for _, m := range append([]*entity{e}, mates(e)...) {
						s := w.stats(m)
						r.atk += float64(s.Atk) / n
						r.hp += float64(s.MaxHP) / n
						r.quick += float64(s.Quick) / n
						if bp := m.pets.Battle; bp >= 0 && m.pets.Pets[bp] != nil {
							d, _ := w.petDerive(m.pets.Pets[bp])
							r.atk += float64(d.Atk) / n
							r.hp += float64(d.HP) / n
						}
					}
					dmg, _, _, _ := strengthFight(w, e, sc, "dummy")
					r.dmg += dmg / n
					_, taken, ko, _ := strengthFight(w, e, sc, "tank")
					r.taken += taken / n
					r.ko += ko / n
					_, _, _, turns := strengthFight(w, e, sc, "real")
					if turns > 0 {
						r.turns += float64(turns) / n
						r.wins += 1.0 / n
					}
					w.clearClones(e)
				})
			}
		}
		pct := func(a, b float64) string {
			if a == 0 {
				return "—"
			}
			return fmt.Sprintf("%+.0f%%", (b-a)/a*100)
		}
		t.Logf("%s | 输出(6回合伤害) 旧 %.0f 新 %.0f %s | 生存(6回合掉血比例) 旧 %.2f 新 %.2f %s、倒地 旧 %.2f 新 %.2f | 实战 胜率 旧 %.0f%% 新 %.0f%%、回合 旧 %.1f 新 %.1f | 面板 攻 %s 血 %s 敏 %s",
			sc.name, old.dmg, neu.dmg, pct(old.dmg, neu.dmg), old.taken, neu.taken, pct(old.taken, neu.taken), old.ko, neu.ko,
			old.wins*100, neu.wins*100, old.turns/max(old.wins, 0.01), neu.turns/max(neu.wins, 0.01),
			pct(old.atk, neu.atk), pct(old.hp, neu.hp), pct(old.quick, neu.quick))
	}
}

// strengthHero：本体（攻 40% 体 30% 敏 20% 耐 10%）+ 红人龙出战宠 + 同色老虎（rideLv > 0 时骑上）。
func strengthHero(t *testing.T, w *World, name string, sc strengthCase) int {
	t.Helper()
	acc, _ := w.db.CreateAccount(context.Background(), name, "pw", "")
	pts := 20 + 3*(sc.level-1)
	c, err := w.db.CreateCharacter(context.Background(), store.Character{AccountID: acc.ID, Name: name, Sprite: 100000, Level: sc.level,
		Floor: 1000, X: 47, Y: 82, Vital: pts * 30 / 100, Str: pts * 40 / 100, Tgh: pts * 10 / 100, Dex: pts - pts*30/100 - pts*40/100 - pts*10/100,
		Earth: 10, Charm: 60})
	if err != nil {
		t.Fatal(err)
	}
	w.Enter(c, &fakeClient{})
	id := int(c.ID)
	w.Do(func() {
		e := w.players[id]
		p := w.createAuthenticPet(57, e.char.ID, false)
		for p.Level < sc.petLv {
			p.Level++
			w.petLevelUp(p)
		}
		p.HP = w.petMaxHP(p)
		e.pets.Battle = w.addPet(e, p)
		if sc.rideLv > 0 {
			tiger, _, _, _ := w.starterMatchingTigerAndRenlong(e.char.Sprite)
			r := w.createAuthenticPet(tiger, e.char.ID, false)
			for r.Level < sc.rideLv {
				r.Level++
				w.petLevelUp(r)
			}
			r.HP, r.VariableAI = w.petMaxHP(r), battle.MaxVariableAI
			e.pets.Ride = w.addPet(e, r)
		}
		w.updateSprite(e)
	})
	return id
}

// oldStyleClone 照改版前的 cloneSnapshot 把 m 变回「整个复制本体」的分身（对照组）。
func oldStyleClone(w *World, src, dst *entity, idx int) {
	dst.cloneMate = nil
	dst.char = src.char
	dst.char.ID = int64(dst.id)
	dst.name = fmt.Sprintf("%s·影%d", src.name, idx)
	dst.char.Name = dst.name
	dst.inv = parseInventory(src.inv.String())
	dst.pets = parsePets(src.pets.String())
	for _, pt := range dst.pets.Pets {
		if pt != nil {
			pt.Owner = dst.char.ID
			pt.VariableAI = battle.MaxVariableAI
			pt.HP = w.petMaxHP(pt)
		}
	}
	dst.magic = parseMagic(magicString(src.magic))
	dst.char.HP, dst.char.MP = w.maxHPMP(dst)
	dst.sprite = w.equipSprite(dst)
	dst.level = dst.char.Level
	dst.fm = src.fm
}

// strengthFight 打一场：dummy 敌人不还手、血很多；tank 敌人正常打、血 ×10；real 5 只同级敌人。
// 回传 6 回合打掉的敌血、我方掉血比例（掉的血 / 我方满血总和）、倒地数、real 打赢用的回合（输或超过 30 回合为 0）。
func strengthFight(w *World, e *entity, sc strengthCase, kind string) (dmg, taken, ko float64, turns int) {
	w.fullHealPartyWithClones(e)
	eids := []int{330, 307, 57, 38, 352}
	var fs []*battle.Fighter
	for i, slot := range []int{15, 17, 19, 10, 12} {
		en := w.game.Battle.Enemies[eids[i]]
		f := enemyFighter(w, en, sc.level, slot)
		switch kind {
		case "dummy":
			f.HP, f.MaxHP, f.Atk, f.FixAtk, f.Tactics = 1_000_000, 1_000_000, 0, 0, "gu:0"
		case "tank":
			f.HP *= 10
			f.MaxHP *= 10
		}
		fs = append(fs, f)
	}
	w.startBattleWith(e, fs, nil, nil)
	room := e.fight.room
	allyMax := 0
	for slot := 0; slot < battle.SideOffset; slot++ {
		if f := room.b.F[slot]; f != nil {
			allyMax += f.MaxHP
		}
	}
	limit := 6
	if kind == "real" {
		limit = 30
	}
	t := 0
	for ; t < limit && e.fight != nil; t++ {
		focus := -1
		for _, s := range []int{19, 17, 15, 16, 18, 14, 12, 10, 11, 13} {
			if f := room.b.F[s]; f != nil && f.Alive() {
				focus = s
				break
			}
		}
		if focus < 0 {
			break
		}
		if room.b.F[e.fight.slot].Alive() {
			e.fight.cmd = &battle.Command{Kind: battle.Attack, Target: focus}
			w.syncCloneFocusTarget(room, e, *e.fight.cmd)
		}
		if pf := room.b.F[e.fight.slot+5]; e.fight.pet >= 0 && pf != nil && pf.Alive() {
			e.fight.petCmd = &battle.Command{Kind: battle.Attack, Target: focus, Skill: pickBestAttackSkill(pf, true)}
		}
		w.resolveTurn(room)
	}
	if kind != "real" || e.fight != nil {
		for slot := battle.SideOffset; slot < battle.SideOffset*2; slot++ {
			if f := room.b.F[slot]; f != nil {
				dmg += float64(f.MaxHP - max(0, f.HP))
			}
		}
		lost := 0
		for slot := 0; slot < battle.SideOffset; slot++ {
			if f := room.b.F[slot]; f != nil {
				lost += f.MaxHP - max(0, f.HP)
				if !f.Alive() {
					ko++
				}
			}
		}
		taken = float64(lost) / float64(max(1, allyMax))
		if e.fight != nil {
			w.abandonBattle(e)
		}
		if room.timer != nil {
			room.timer.Stop()
		}
		return dmg, taken, ko, 0
	}
	// real 打完了：看赢没赢
	alive := false
	for slot := battle.SideOffset; slot < battle.SideOffset*2; slot++ {
		if f := room.b.F[slot]; f != nil && f.Alive() {
			alive = true
		}
	}
	if room.timer != nil {
		room.timer.Stop()
	}
	if alive {
		return 0, 0, 0, 0
	}
	return 0, 0, 0, t
}
