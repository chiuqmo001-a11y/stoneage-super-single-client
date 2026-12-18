package world

import (
	"math"
	"strings"
	"testing"
)

// TestTower15FloorsMonsterSquadsAndRewards 校验新版试炼之塔 1~15 层：
//   - 纯怪物军团（非人形 NPC），不可捕捉、绝不逃跑、配齐真实战技；
//   - 锚定黑暗精灵王本尊（10 层总血 ≈ 100%，15 层总血 ≈ 150%）；
//   - 不送石币；仅 5 / 10 / 15 层首通发 500 / 1000 / 1500 点券 + 对应宠物池随机 1 只；非 5 倍数层与重刷均不发奖。
func TestTower15FloorsMonsterSquadsAndRewards(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "tower15", 50_000, 140)
	id := int(c.ID)

	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)

		// 1. 核验全部 15 层怪物军团、无逃跑、不可抓、总血量/攻防严格单调递增、锚点、无俗称
		nicks := []string{"机暴", "红暴", "蓝暴", "金暴", "机豹", "MM", "蓝人龙", "红人龙", "绿人龙"}
		prevHP, prevAtk, prevDef := 0, 0, 0
		for fl := 1; fl <= 15; fl++ {
			title, lv, eids, rw := towerStageInfo(fl)
			for _, nk := range nicks {
				if strings.Contains(title, nk) {
					t.Fatalf("第 %d 层标题含俗称 %q: %q", fl, nk, title)
				}
			}
			if lv < 40 || lv > 140 || len(eids) < 6 {
				t.Fatalf("第 %d 层配置异常: lv=%d eids=%d", fl, lv, len(eids))
			}
			fs := w.buildTowerFighters(fl)
			if len(fs) != len(eids) {
				t.Fatalf("第 %d 层怪物实装数量 %d != %d", fl, len(fs), len(eids))
			}
			sumHP, sumAtk, sumDef := 0, 0, 0
			for i, f := range fs {
				if f.Player {
					t.Fatalf("第 %d 层第 %d 只不应是人形 NPC", fl, i+1)
				}
				if f.Seed != nil && f.Seed.Capture {
					t.Fatalf("第 %d 层第 %d 只(%s)不应可捕捉", fl, i+1, f.Name)
				}
				if strings.Contains(f.Tactics, "es:") && !strings.Contains(f.Tactics, "es:0") {
					t.Fatalf("第 %d 层第 %d 只(%s)不应允许逃跑: %q", fl, i+1, f.Name, f.Tactics)
				}
				sumHP += f.MaxHP
				sumAtk += f.Atk
				sumDef += f.Def
			}
			if sumHP <= prevHP || sumAtk <= prevAtk || sumDef <= prevDef {
				t.Fatalf("第 %d 层四维未严格单调递增: HP %d<=%d / Atk %d<=%d / Def %d<=%d", fl, sumHP, prevHP, sumAtk, prevAtk, sumDef, prevDef)
			}
			prevHP, prevAtk, prevDef = sumHP, sumAtk, sumDef
			wantHP := towerDSKAnchorHP * towerFloors15[fl-1].hpAnchor
			if math.Abs(float64(sumHP)-wantHP)/wantHP > 0.03 {
				t.Fatalf("第 %d 层总 HP=%d 偏离黑暗精灵王锚点 %.0f（%.0f%%）", fl, sumHP, wantHP, towerFloors15[fl-1].hpAnchor*100)
			}
			// 仅 5/10/15 层有奖励
			if fl%5 == 0 {
				wantV := (fl / 5) * 500
				if rw.vouchers != wantV || len(rw.petPool) == 0 {
					t.Fatalf("第 %d 层应给 %d 点券 + 宠物池，实际 v=%d pool=%d", fl, wantV, rw.vouchers, len(rw.petPool))
				}
			} else if rw.vouchers != 0 || rw.petID != 0 || len(rw.petPool) != 0 {
				t.Fatalf("第 %d 层非 5 倍数层不应给奖: %+v", fl, rw)
			}
		}

		// 2. 核验三个宠物池全部 ≤4.0 合法、全部 48 种人物形象均精确匹配本人物骑虎与骑雷龙，且发宠严格上等～超极品
		allPool5 := append([]towerPetPoolEntry{}, towerPetPool5Base...)
		for _, eid := range append(append([]int{}, cloneMateTigers...), cloneMateDragons...) {
			en := w.game.Battle.Enemies[eid]
			tp := w.game.Battle.Temps[en.TempNo]
			allPool5 = append(allPool5, towerPetPoolEntry{eid, tp.Name})
		}
		for _, tc := range []struct {
			fl   int
			pool []towerPetPoolEntry
		}{{5, allPool5}, {10, towerPetPool10}, {15, towerPetPool15}} {
			for _, ent := range tc.pool {
				if err := w.vsCheckPet(ent.EID); err != nil {
					t.Fatalf("第 %d 层宠物池 %d(%s) 不合法: %v", tc.fl, ent.EID, ent.Name, err)
				}
				pt, g := w.newTowerRewardPet(ent.EID, p.char.ID)
				if pt == nil || pt.Name != ent.Name || pt.Level != 1 || g < gradeUpper {
					t.Fatalf("第 %d 层宠物池 %d(%s) 生成异常: grade=%d pt=%+v", tc.fl, ent.EID, ent.Name, g, pt)
				}
			}
		}
		// 全部 12 人物×4 色（48 形象）：5 层池必须恰好 10 只，其中骑虎与骑雷龙均为该形象合法可骑宠
		origSpr := p.char.Sprite
		for k := 0; k < 12; k++ {
			for col := 0; col < 4; col++ {
				p.char.Sprite = 100000 + 20*k + 5*col
				pool5 := w.towerRewardPoolFor(p, 5)
				if len(pool5) != 10 {
					t.Fatalf("形象 %d 的 5 层池应为 10 只，实际 %d", p.char.Sprite, len(pool5))
				}
				tiger, dino := pool5[8], pool5[9]
				if !w.cloneMateCanRide(p.char.Sprite, tiger.EID) {
					t.Fatalf("形象 %d 匹配的骑虎 %d(%s) 不可骑", p.char.Sprite, tiger.EID, tiger.Name)
				}
				if !w.cloneMateCanRide(p.char.Sprite, dino.EID) {
					t.Fatalf("形象 %d 匹配的骑雷龙 %d(%s) 不可骑", p.char.Sprite, dino.EID, dino.Name)
				}
			}
		}
		p.char.Sprite = origSpr

		// 3. 实战结算校验：不送石币，非 5 层推进无奖，5/10/15 首通精确给 500/1000/1500 点券 + 对应池宠，重刷无奖
		inPool := func(pool []towerPetPoolEntry, name string) bool {
			for _, ent := range pool {
				if ent.Name == name {
					return true
				}
			}
			return false
		}
		clearFloor := func(fl int) {
			w.startTowerFloor(p, fl)
			if p.fight == nil || p.fight.room == nil {
				t.Fatalf("第 %d 层应成功开战", fl)
			}
			w.endBattle(p.fight.room, 0)
		}

		// 清空宠物栏准备验收
		p.pets.Pets = [PetSlots]*Pet{}
		p.pets.Battle, p.pets.Ride = -1, -1
		gold0 := p.char.Gold
		v0 := w.getVouchers(p)

		// 1F 首通：推进至 1 层，0 石币、0 点券、0 宠
		clearFloor(1)
		if w.getTowerBest(p) != 1 || p.char.Gold != gold0 || w.getVouchers(p) != v0 {
			t.Fatalf("1F 首通不应送石币或点券: best=%d gold=%d/%d v=%d/%d", w.getTowerBest(p), p.char.Gold, gold0, w.getVouchers(p), v0)
		}

		// 5F / 10F / 15F 首通验收
		for _, milestone := range []struct {
			fl    int
			wantV int
			pool  []towerPetPoolEntry
		}{
			{5, 500, w.towerRewardPoolFor(p, 5)},
			{10, 1000, towerPetPool10},
			{15, 1500, towerPetPool15},
		} {
			w.setTowerBest(p, milestone.fl-1)
			p.pets.Pets = [PetSlots]*Pet{}
			p.pets.Battle, p.pets.Ride = -1, -1
			gBefore := p.char.Gold
			vBefore := w.getVouchers(p)

			clearFloor(milestone.fl)
			if w.getTowerBest(p) != milestone.fl {
				t.Fatalf("%dF 首通应更新最高层", milestone.fl)
			}
			if p.char.Gold != gBefore {
				t.Fatalf("%dF 首通不应送石币: before=%d after=%d", milestone.fl, gBefore, p.char.Gold)
			}
			if gotV := w.getVouchers(p) - vBefore; gotV != milestone.wantV {
				t.Fatalf("%dF 首通点券=%d，应为 %d", milestone.fl, gotV, milestone.wantV)
			}
			if p.pets.Pets[0] == nil || !inPool(milestone.pool, p.pets.Pets[0].Name) {
				t.Fatalf("%dF 首通应从对应池抽 1 只宠，实际 %+v", milestone.fl, p.pets.Pets[0])
			}
			if g, ok := w.petPotentialGrade(p.pets.Pets[0]); !ok || g < gradeUpper {
				t.Fatalf("%dF 首通宠应保底上等～超极品，实际 ok=%v grade=%d (%+v)", milestone.fl, ok, g, p.pets.Pets[0])
			}

			// 重刷同一层：0 石币、0 点券、不加宠
			vRedo := w.getVouchers(p)
			clearFloor(milestone.fl)
			if p.char.Gold != gBefore || w.getVouchers(p) != vRedo || p.pets.Pets[1] != nil {
				t.Fatalf("%dF 重刷不应给任何石币/点券/宠物", milestone.fl)
			}
		}

		// 抽样 60 只试炼塔奖励宠，确认 100% 落在上等～超极品（绝不出垃圾/次品/普通）
		for i := 0; i < 60; i++ {
			ent := towerPetPool15[i%len(towerPetPool15)]
			pt, g := w.newTowerRewardPet(ent.EID, p.char.ID)
			if pt == nil || g < gradeUpper {
				t.Fatalf("第 %d 次抽样 %s 未达上等起保底: grade=%d", i, ent.Name, g)
			}
		}

		// 满宠拦在开战前：未通 5F 且宠物栏已满 → 阻止开战
		w.setTowerBest(p, 4)
		for i := 0; i < PetSlots; i++ {
			p.pets.Pets[i] = w.createAuthenticPet(307, p.char.ID, false)
		}
		w.startTowerFloor(p, 5)
		if p.fight != nil {
			w.abandonBattle(p)
			t.Fatal("5F 首通但宠物栏已满时应在开战前拦截")
		}
	})
}
