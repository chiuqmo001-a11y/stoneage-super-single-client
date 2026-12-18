package world

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
	"sa/server/internal/store"
)

// 陪打队友多样化（用户定，2026-11-27）：人物、名字、配点、战宠、骑宠各不相同；等级、总点数随本体；一次召唤内固定，解散重叫重抽。

// mateHero 建一个带出战宠与骑宠（色系匹配的老虎）的本体并上线，回传角色 ID。
func mateHero(t *testing.T, w *World, name string, level, petLv, rideLv int) int {
	t.Helper()
	acc, _ := w.db.CreateAccount(context.Background(), name, "pw", "")
	// 本体加点 3 种都有、敏捷较低（典型的攻敏混合）；总点数 = 20 + 3×(Lv−1)，另留 3 点没分配
	pts := 20 + 3*(level-1)
	c, err := w.db.CreateCharacter(context.Background(), store.Character{AccountID: acc.ID, Name: name, Sprite: 100000, Level: level,
		Floor: 1000, X: 47, Y: 82, Vital: pts * 30 / 100, Str: pts * 40 / 100, Tgh: pts * 10 / 100, Dex: pts - pts*30/100 - pts*40/100 - pts*10/100,
		Earth: 10, Charm: 60})
	if err != nil {
		t.Fatal(err)
	}
	cl := &fakeClient{}
	w.Enter(c, cl)
	id := int(c.ID)
	w.Do(func() {
		e := w.players[id]
		e.char.Points = 3 // 还没分配的点也算在总点数里
		if petLv > 0 {
			p := w.createAuthenticPet(57, e.char.ID, false) // 红人龙
			for p.Level < petLv {
				p.Level++
				w.petLevelUp(p)
			}
			p.HP = w.petMaxHP(p)
			e.pets.Battle = w.addPet(e, p)
		}
		if rideLv > 0 {
			tiger, _, _, _ := w.starterMatchingTigerAndRenlong(e.char.Sprite)
			p := w.createAuthenticPet(tiger, e.char.ID, false)
			for p.Level < rideLv {
				p.Level++
				w.petLevelUp(p)
			}
			p.HP = w.petMaxHP(p)
			p.VariableAI = battle.MaxVariableAI
			e.pets.Ride = w.addPet(e, p)
			if w.rideSprite(e) == 0 {
				t.Fatal("本体应骑得上同色老虎")
			}
		}
		w.updateSprite(e)
	})
	cl.take()
	return id
}

func heroTotal(e *entity) int {
	return e.char.Vital + e.char.Str + e.char.Tgh + e.char.Dex + e.char.Points
}

func mates(e *entity) []*entity {
	var out []*entity
	if e.party == nil {
		return out
	}
	for _, m := range e.party.slots[1:] {
		if m != nil && m.isClone {
			out = append(out, m)
		}
	}
	return out
}

func TestCloneMatesDiverseAndLevelled(t *testing.T) {
	w, _, _ := setup(t)
	id := mateHero(t, w, "matehero", 40, 35, 38)
	w.Do(func() {
		e := w.players[id]
		w.cloneAdd(e, partyMax-1)
		e.cloneBossMode = true // 头目战配置：5 转 140 级、整套档案装备（刷怪配置另有测试，clonepreset_test.go）
		w.alignCloneMates(e)
		ms := mates(e)
		if len(ms) != 4 {
			t.Fatalf("应叫出 4 名队友：%d", len(ms))
		}
		bodies := map[int]bool{(e.char.Sprite - 100000) / 20: true}
		names := map[string]bool{}
		allocs := map[[4]int]bool{}
		temps := map[int]bool{e.pets.Pets[e.pets.Battle].TempNo: true}
		heroRide := e.pets.Pets[e.pets.Ride]
		rides := map[int]bool{heroRide.TempNo: true}
		dragons := 0
		for _, m := range ms {
			mt := m.cloneMate
			if mt == nil {
				t.Fatal("队友应有自己的档案")
			}
			if !slices.Contains(data.PlayerSprites, m.char.Sprite) {
				t.Fatalf("形象 %d 不在可选人物形象里", m.char.Sprite)
			}
			b := (m.char.Sprite - 100000) / 20
			if bodies[b] {
				t.Fatalf("人物形象重复（人物 %d）", b)
			}
			bodies[b] = true
			if strings.Contains(m.name, "·影") || strings.Contains(m.name, e.name) || names[mt.name] {
				t.Fatalf("名字应独立且不重复：%q", m.name)
			}
			names[mt.name] = true
			if !strings.HasSuffix(m.name, "["+cloneRoleLabel(m.cloneRole)+"]") {
				t.Fatalf("头上名字应带定位：%q", m.name)
			}
			// 陪打一律 5 转 140 级 625 点（用户 2026-11-30 定），不跟本体走
			if m.char.Level != cloneMateLevel || m.level != cloneMateLevel || m.char.Trans != cloneMateTrans {
				t.Fatalf("队友应是 %d 级 %d 转：Lv%d %d 转", cloneMateLevel, cloneMateTrans, m.char.Level, m.char.Trans)
			}
			if heroTotal(m) != cloneMatePoints || m.char.Points != 0 {
				t.Fatalf("队友总点数 %d 应是 %d", heroTotal(m), cloneMatePoints)
			}
			a := [4]int{m.char.Vital, m.char.Str, m.char.Tgh, m.char.Dex}
			if allocs[a] {
				t.Fatalf("配点重复：%v", a)
			}
			allocs[a] = true
			for i, v := range a {
				if v*100 < heroTotal(e)*8 {
					t.Fatalf("配点 %v 第 %d 项太少（废配）", a, i)
				}
			}
			bp := m.pets.Pets[m.pets.Battle]
			if bp == nil || m.pets.Battle != 0 {
				t.Fatal("队友应带着自己的战宠")
			}
			if temps[bp.TempNo] {
				t.Fatalf("战宠种类重复：%s", bp.Name)
			}
			temps[bp.TempNo] = true
			if bp.Level != e.pets.Pets[e.pets.Battle].Level {
				t.Fatalf("战宠等级 %d 应等于本体出战宠 %d", bp.Level, e.pets.Pets[e.pets.Battle].Level)
			}
			if m.pets.Ride != 1 || m.pets.Pets[1] == nil {
				t.Fatal("本体骑着时队友也应骑上自己的骑宠")
			}
			rp := m.pets.Pets[1]
			if rp.Level != heroRide.Level {
				t.Fatalf("骑宠等级 %d 应等于本体骑宠 %d", rp.Level, heroRide.Level)
			}
			if w.rideSprite(m) == 0 || m.sprite != w.rideSprite(m) {
				t.Fatal("队友的骑宠要真的骑得上（mountSprite）")
			}
			if !slices.Contains(cloneMateTigers, mt.ride.eid) && !slices.Contains(cloneMateDragons, mt.ride.eid) {
				t.Fatalf("骑宠只能是老虎或雷龙：%d", mt.ride.eid)
			}
			if rides[rp.TempNo] {
				t.Fatalf("骑宠种类重复：%s", rp.Name)
			}
			rides[rp.TempNo] = true
			if slices.Contains(cloneMateDragons, mt.ride.eid) {
				dragons++
			}
			// 装备不抄本体：铠一律真．灵力铠、头盔一律统一的那顶（背包不抄）；武器与饰品按陪打档案（cloneloadout.go）
			if b := m.inv[data.SlotBody]; b == nil || b.ID != cloneArmorItem {
				t.Fatalf("分身的铠应是真．灵力铠：%+v", b)
			}
			if h := m.inv[data.SlotHead]; h == nil || h.ID != cloneHelmetItem {
				t.Fatalf("分身的头盔应是统一的 %d：%+v", cloneHelmetItem, h)
			}
			for i := data.EquipSlots; i < len(m.inv); i++ {
				if m.inv[i] != nil {
					t.Fatal("背包不该抄给队友")
				}
			}
		}
		if dragons > 1 {
			t.Fatalf("雷龙最多 1 只：%d", dragons)
		}
	})
}

// 每一种人物形象都有合法的骑宠（同色老虎 + 对应的一种雷龙）；骑不上的组合一律不骑。
func TestCloneMateRideLegalForEverySprite(t *testing.T) {
	w, _, _ := setup(t)
	id := mateHero(t, w, "rideall", 30, 0, 30)
	w.Do(func() {
		e := w.players[id]
		w.cloneAdd(e, 1)
		m := mates(e)[0]
		for _, sp := range data.PlayerSprites {
			tigers, dragons := 0, 0
			for _, eid := range cloneMateTigers {
				if w.cloneMateCanRide(sp, eid) {
					tigers++
				}
			}
			for _, eid := range cloneMateDragons {
				if w.cloneMateCanRide(sp, eid) {
					dragons++
				}
			}
			if tigers != 1 || dragons != 1 {
				t.Fatalf("形象 %d 应正好骑得上 1 种老虎、1 种雷龙：%d / %d", sp, tigers, dragons)
			}
			for _, eid := range append(append([]int(nil), cloneMateTigers...), cloneMateDragons...) {
				m.cloneMate.sprite = sp
				m.cloneMate.ride = w.newCloneGrowPet(eid, int64(m.id))
				w.cloneAlign(e, m)
				legal := w.cloneMateCanRide(sp, eid)
				if legal != (m.pets.Ride == 1) || legal != (w.rideSprite(m) != 0) {
					t.Fatalf("形象 %d 骑 %d：合法=%v 实际骑乘格=%d", sp, eid, legal, m.pets.Ride)
				}
			}
		}
		// 每个形象 rollCloneMate 都抽得到合法骑宠
		for i := 0; i < 60; i++ {
			mt := w.rollCloneMate(e, m)
			if mt.ride == nil || !w.cloneMateCanRide(mt.sprite, mt.ride.eid) {
				t.Fatalf("形象 %d 抽到的骑宠不合法", mt.sprite)
			}
		}
	})
}

// 本体没骑宠时队友也不骑；骑上后下一次对齐队友跟着骑。
func TestCloneMateRideFollowsOwner(t *testing.T) {
	w, _, _ := setup(t)
	id := mateHero(t, w, "noride", 30, 25, 28)
	w.Do(func() {
		e := w.players[id]
		ride := e.pets.Ride
		e.pets.Ride = -1
		w.cloneAdd(e, 2)
		for _, m := range mates(e) {
			if m.pets.Ride >= 0 || w.rideSprite(m) != 0 {
				t.Fatal("本体没骑时队友不该骑")
			}
		}
		e.pets.Ride = ride
		w.alignCloneMates(e)
		for _, m := range mates(e) {
			if m.pets.Ride != 1 || w.rideSprite(m) == 0 {
				t.Fatal("本体骑上后队友应跟着骑")
			}
		}
	})
}

// 战宠池：每个纪元都只有可当宠物、有普攻、所属纪元不高于该纪元的种类；四圣兽只在 8.0；2.5 没有兑换限定宠。
func TestCloneMatePetPoolPerEra(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, _, g := setup(t)
	holy := []int{1845, 1610, 2258, 2474}
	for _, era := range []int{Era25, Era30, Era40, Era50, Era60, Era70, Era80, EraCleared} {
		pool := cloneMatePetPool(era)
		temps := map[int]bool{}
		for _, eid := range pool {
			en := g.Battle.Enemies[eid]
			if en == nil || en.PetFlag == 0 {
				t.Fatalf("纪元 %d 池里的 %d 不能当宠物", era, eid)
			}
			tp := g.Battle.Temps[en.TempNo]
			if isPurgedPrivatePetTemp(en.TempNo) {
				t.Fatalf("纪元 %d 池里的 %s 是已屏蔽的魔改宠", era, tp.Name)
			}
			if need := petRequiredEra(en.TempNo); need > normEra(era) {
				t.Fatalf("纪元 %d 池里的 %s 属于纪元 %d", era, tp.Name, need)
			}
			if era < Era80 && slices.Contains(holy, eid) {
				t.Fatalf("纪元 %d 不该出四圣兽 %s", era, tp.Name)
			}
			if era == Era25 && exchangeOnlyPetTemps[en.TempNo] {
				t.Fatalf("2.5 池不该有兑换限定宠 %s", tp.Name)
			}
			normal := false
			for _, s := range tp.Skills {
				if sk := g.Battle.Skills[s]; s >= 0 && sk != nil && sk.Func == "PETSKILL_NormalAttack" {
					normal = true
				}
			}
			if !normal {
				t.Fatalf("纪元 %d 池里的 %s 没有普攻（打不出合击）", era, tp.Name)
			}
			temps[en.TempNo] = true
		}
		if len(temps) < partyMax {
			t.Fatalf("纪元 %d 的池只有 %d 种，不够 5 人不重复", era, len(temps))
		}
	}
	// 实际召唤：每个纪元叫出来的战宠都在该纪元的池里
	id := mateHero(t, w, "eramate", 60, 50, 0)
	for _, era := range []int{Era25, Era40, Era50, Era60, Era70, Era80} {
		w.Do(func() {
			e := w.players[id]
			w.clearClones(e)
			e.eraCache = era
			w.cloneAdd(e, partyMax-1)
			for _, m := range mates(e) {
				if !slices.Contains(cloneMatePetPool(era), m.cloneMate.pet.eid) {
					t.Fatalf("纪元 %d 叫出了池外的战宠 %d", era, m.cloneMate.pet.eid)
				}
			}
		})
	}
}

// 战宠照官方规则生成（high=false）：成长率是原版 Base −2..+2，大量抽样一定会抽到低于 Base 的（high=true 只会 +0..+2）。
func TestCloneMatePetGrowthNotHigh(t *testing.T) {
	w, _, g := setup(t)
	below := 0
	w.Do(func() {
		for i := 0; i < 300; i++ {
			eid := cloneMatePetPool(Era25)[i%len(cloneMatePetPool(Era25))]
			gp := w.newCloneGrowPet(eid, 1)
			tp := g.Battle.Temps[g.Battle.Enemies[eid].TempNo]
			for k := 0; k < 4; k++ {
				d := gp.pet.Alloc[k] - tp.Base[k]
				if d < -2 || d > 2 {
					t.Fatalf("%s 成长率 %v 超出原版 Base %v ±2", tp.Name, gp.pet.Alloc, tp.Base)
				}
				if d < 0 {
					below++
				}
			}
		}
	})
	if below == 0 {
		t.Fatal("成长率从没低于 Base：像是用了偏极品的生成")
	}
}

type mateSig struct {
	sprite    int
	name      string
	pet, ride int
}

func mateSigs(e *entity) []mateSig {
	var out []mateSig
	for _, m := range mates(e) {
		mt := m.cloneMate
		s := mateSig{sprite: mt.sprite, name: mt.name}
		if mt.pet != nil {
			s.pet = mt.pet.eid
		}
		if mt.ride != nil {
			s.ride = mt.ride.eid
		}
		out = append(out, s)
	}
	return out
}

// 一次召唤到解散前固定（同步、开打、换定位都不变）；解散再叫重新随机。
func TestCloneMateFixedUntilDismissed(t *testing.T) {
	w, _, g := setup(t)
	ene := petEnemy(t, g, 1)
	id := mateHero(t, w, "fixmate", 30, 25, 28)
	w.Do(func() {
		e := w.players[id]
		w.cloneAdd(e, partyMax-1)
		before := fmt.Sprint(mateSigs(e))
		w.cloneSync(e)
		w.cloneApplyPreset(e, "boss")
		f := enemyFighter(w, ene, 1, battle.EnemySlot(0))
		w.startBattleWith(e, []*battle.Fighter{f}, nil, nil)
		w.abandonBattle(e)
		if after := fmt.Sprint(mateSigs(e)); after != before {
			t.Fatalf("同一次召唤内队友不该变：\n%s\n%s", before, after)
		}
		w.clearClones(e)
		changed := false
		for try := 0; try < 3 && !changed; try++ {
			w.cloneAdd(e, partyMax-1)
			changed = fmt.Sprint(mateSigs(e)) != before
			w.clearClones(e)
		}
		if !changed {
			t.Fatal("解散再叫应换一批队友")
		}
	})
}

// 本体升级、换宠之后：开打前对齐，等级 / 总点数 / 宠物等级跟上；宠物按逐级记录对齐，成长不重抽。
func TestCloneMateFollowsOwnerGrowth(t *testing.T) {
	w, _, g := setup(t)
	ene := petEnemy(t, g, 1)
	id := mateHero(t, w, "growmate", 30, 20, 25)
	w.Do(func() {
		e := w.players[id]
		w.cloneAdd(e, 2)
		e.cloneBossMode = true
		m := mates(e)[0]
		gp := m.cloneMate.pet
		at20 := gp.hist[19]
		// 本体升 5 级、加点；出战宠升到 26 级
		w.gainExp(e, 0)
		e.char.Level += 5
		e.char.Str += 15
		bp := e.pets.Pets[e.pets.Battle]
		for bp.Level < 26 {
			bp.Level++
			w.petLevelUp(bp)
		}
		f := enemyFighter(w, ene, 1, battle.EnemySlot(0))
		f.Tactics = "gu:1"
		w.startBattleWith(e, []*battle.Fighter{f}, nil, nil)
		if m.char.Level != cloneMateLevel || heroTotal(m) != cloneMatePoints {
			t.Fatalf("开打前应是 Lv%d 总点 %d：Lv%d 总点 %d", cloneMateLevel, cloneMatePoints, m.char.Level, heroTotal(m))
		}
		if mp := m.pets.Pets[0]; mp.Level != 26 {
			t.Fatalf("战宠应跟到 26 级：%d", mp.Level)
		}
		if fl := m.fight.b.F[m.fight.slot]; fl.Level != cloneMateLevel {
			t.Fatalf("战斗里的队友应是对齐后的等级：%d", fl.Level)
		}
		w.abandonBattle(e)
		at26 := gp.hist[25]
		if gp.hist[19] != at20 {
			t.Fatal("已长过的等级不该重抽")
		}
		// 本体换一只 10 级的出战宠 → 队友战宠降到 10 级（用记录），再换回 26 级的 → 数值和刚才一样
		low := w.createAuthenticPet(55, e.char.ID, false)
		for low.Level < 10 {
			low.Level++
			w.petLevelUp(low)
		}
		slot := w.addPet(e, low)
		old := e.pets.Battle
		e.pets.Battle = slot
		w.alignCloneMates(e)
		mp := m.pets.Pets[0]
		if mp.Level != 10 || [4]int{mp.Vital, mp.Str, mp.Tgh, mp.Dex} != gp.hist[9] {
			t.Fatalf("降到 10 级应取记录：Lv%d", mp.Level)
		}
		e.pets.Battle = old
		w.alignCloneMates(e)
		if mp.Level != 26 || [4]int{mp.Vital, mp.Str, mp.Tgh, mp.Dex} != at26 {
			t.Fatal("回到 26 级成长应和之前一样（不重抽）")
		}
	})
}

// 打赢一场：本体升级后队友在战后就跟上（不用等下一场）；队友自己不拿经验乱长。
func TestCloneMateAlignedAfterWin(t *testing.T) {
	w, _, g := setup(t)
	ene := petEnemy(t, g, 1)
	id := mateHero(t, w, "winmate", 20, 15, 0)
	w.Do(func() {
		e := w.players[id]
		w.cloneAdd(e, 2)
		e.cloneBossMode = true
		w.alignCloneMates(e)
		e.char.Exp = w.game.Battle.NextLevelExp(e.char.Level) - 1 // 差 1 点经验升级
		f := enemyFighter(w, ene, 5, battle.EnemySlot(0))
		f.HP = 1
		w.startBattleWith(e, []*battle.Fighter{f}, nil, nil)
		room := e.fight.room
		c := battle.Command{Kind: battle.Attack, Target: battle.EnemySlot(0)}
		e.fight.cmd = &c
		e.fight.petCmd = &battle.Command{Kind: battle.Guard, Target: -1}
		w.resolveTurn(room)
		if e.fight != nil {
			t.Skip("这一刀没打死（随机），跳过")
		}
		if e.char.Level != 21 {
			t.Skipf("本体没升级（Lv%d），跳过", e.char.Level)
		}
		for _, m := range mates(e) {
			if m.char.Level != cloneMateLevel || heroTotal(m) != cloneMatePoints {
				t.Fatalf("陪打不跟本体走，应一直是 Lv%d 总点 %d：Lv%d 总点 %d", cloneMateLevel, cloneMatePoints, m.char.Level, heroTotal(m))
			}
		}
	})
}

// 换定位后配点改成适合定位的（奶妈血敏、控场偏敏），总点数不变。
func TestCloneMateRoleAllocation(t *testing.T) {
	w, _, _ := setup(t)
	id := mateHero(t, w, "rolemate", 50, 40, 0)
	w.Do(func() {
		e := w.players[id]
		w.cloneAdd(e, partyMax-1)
		w.cloneApplyPreset(e, "boss") // 输出、输出、控场、奶妈
		ms := mates(e)
		ctrl, heal := e.party.slots[3], e.party.slots[4]
		if ctrl.cloneRole != cloneRoleControl || heal.cloneRole != cloneRoleHealer {
			t.Fatal("预设 boss 的 3、4 号应是控场、奶妈")
		}
		if !(ctrl.char.Dex > ctrl.char.Str && ctrl.char.Dex >= ctrl.char.Vital) {
			t.Fatalf("控场应偏敏：%d/%d/%d/%d", ctrl.char.Vital, ctrl.char.Str, ctrl.char.Tgh, ctrl.char.Dex)
		}
		if !(heal.char.Vital > heal.char.Str && heal.char.Dex > heal.char.Str) {
			t.Fatalf("奶妈应偏血敏：%d/%d/%d/%d", heal.char.Vital, heal.char.Str, heal.char.Tgh, heal.char.Dex)
		}
		for _, m := range ms {
			if heroTotal(m) != cloneMatePoints {
				t.Fatal("换定位后总点数仍应是 625")
			}
		}
		if !strings.HasSuffix(heal.name, "[奶妈]") || !strings.HasPrefix(heal.name, heal.cloneMate.name) {
			t.Fatalf("换定位后名字应是独立名字 + [奶妈]：%q", heal.name)
		}
	})
}

// combatMagicItem 找一件战斗中能用（Field 不是 2）、函数为 fn 的咒术装备。
func combatMagicItem(t *testing.T, g *data.Game, fn string) *data.ItemDef {
	t.Helper()
	for _, def := range g.Items {
		if def.MagicID < 0 || def.MagicMP <= 0 || data.EquipSlot(def.Type) < 0 || def.Level > 1 {
			continue
		}
		if m := g.Battle.Magics[def.MagicID]; m != nil && m.Func == fn && m.Field != 2 {
			return def
		}
	}
	t.Skipf("没有带 %s 的战斗咒术道具", fn)
	return nil
}

// 奶妈靠照抄的本体装备精灵补血；控场放异常；集火按敌方前排从上到下。
func TestCloneMateRolesStillWork(t *testing.T) {
	w, _, g := setup(t)
	ene := petEnemy(t, g, 1)
	heal := combatMagicItem(t, g, "MAGIC_Recovery")
	id := mateHero(t, w, "aimate", 40, 30, 0)
	equipMagicItem(w, id, heal)
	w.Do(func() {
		e := w.players[id]
		e.char.MP = 100
		w.cloneAdd(e, partyMax-1)
		w.cloneApplyPreset(e, "grind") // 输出 ×3 + 奶妈
		var fs []*battle.Fighter
		for _, slot := range []int{15, 17, 10} {
			f := enemyFighter(w, ene, 20, slot)
			f.Tactics, f.HP, f.MaxHP = "gu:1", 100000, 100000
			fs = append(fs, f)
		}
		w.startBattleWith(e, fs, nil, nil)
		room := e.fight.room
		// 集火：前排从上到下第一个活着的是 17（19、17、15、16、18 的顺序）
		for _, m := range room.members {
			if !m.isClone || m.cloneRole != cloneRoleDPS {
				continue
			}
			if m.fight.cmd == nil || m.fight.cmd.Kind != battle.Attack || m.fight.cmd.Target != 17 {
				t.Fatalf("输出队友应集火 17：%+v", m.fight.cmd)
			}
			if m.fight.petCmd == nil || m.fight.petCmd.Target != 17 || m.fight.petCmd.Skill == nil || m.fight.petCmd.Skill.Func != "PETSKILL_NormalAttack" {
				t.Fatalf("输出队友的战宠应用普攻集火 17（合击）：%+v", m.fight.petCmd)
			}
		}
		// 本体残血：奶妈用照抄来的装备精灵补
		room.b.F[e.fight.slot].HP = 1
		for _, m := range room.members {
			if m.isClone {
				m.fight.cmd, m.fight.petCmd = nil, nil
			}
		}
		w.submitCloneCommands(room, 0)
		healer := e.party.slots[4]
		if c := healer.fight.cmd; c == nil || c.Kind != battle.Magic || c.Magic.Func != "MAGIC_Recovery" {
			t.Fatalf("奶妈应放补血精灵：%+v", c)
		}
		w.abandonBattle(e)
	})
	// 控场
	w2, _, g2 := setup(t)
	ene2 := petEnemy(t, g2, 1)
	ctrlItem := combatMagicItem(t, g2, "MAGIC_StatusChange")
	id2 := mateHero(t, w2, "ccmate", 40, 30, 0)
	equipMagicItem(w2, id2, ctrlItem)
	w2.Do(func() {
		e := w2.players[id2]
		e.char.MP = 100
		w2.cloneAdd(e, partyMax-1)
		w2.cloneApplyPreset(e, "boss")
		f := enemyFighter(w2, ene2, 20, 15)
		f.Tactics, f.HP, f.MaxHP = "gu:1", 100000, 100000
		w2.startBattleWith(e, []*battle.Fighter{f}, nil, nil)
		cc := e.party.slots[3]
		if c := cc.fight.cmd; c == nil || c.Kind != battle.Magic || c.Magic.Func != "MAGIC_StatusChange" {
			t.Fatalf("控场应放异常精灵：%+v", c)
		}
		w2.abandonBattle(e)
	})
}

// 抓宠定位与抓宠阵已取消（用户 2026-11-27 定）：定位只剩输出、奶妈、控场；旧的 catch 写法回明确提示，定位不变。
func TestCloneNoCatchRole(t *testing.T) {
	w, _, _ := setup(t)
	id := mateHero(t, w, "nocatch", 40, 35, 0)
	cl := &fakeClient{}
	w.Do(func() {
		e := w.players[id]
		e.client = cl
		w.cloneAdd(e, partyMax-1)
		w.cloneApplyPreset(e, "boss")
		before := []string{}
		for _, m := range mates(e) {
			before = append(before, m.cloneRole)
		}
		for _, arg := range []string{"catch", "cap", "抓宠", "待机"} {
			if r, ok := normalizeCloneRole(arg); ok {
				t.Fatalf("%q 不该再是定位：%q", arg, r)
			}
		}
		cl.take()
		w.handleCloneAndWarpCmd(e, "/clone role all catch")
		w.handleCloneAndWarpCmd(e, "/clone role 1 抓宠")
		w.handleCloneAndWarpCmd(e, "/clone preset catch")
		told := 0
		for _, msg := range cl.take() {
			if c, ok := msg.(*proto.ChatMsg); ok && strings.Contains(c.Text, "抓宠定位与抓宠阵已取消") {
				told++
			}
		}
		if told != 3 {
			t.Fatalf("三种旧写法都应提示「抓宠定位与抓宠阵已取消」：%d 次", told)
		}
		for i, m := range mates(e) {
			if m.cloneRole != before[i] {
				t.Fatalf("旧的抓宠写法不该改动定位：%q → %q", before[i], m.cloneRole)
			}
			if m.cloneRole != cloneRoleDPS && m.cloneRole != cloneRoleHealer && m.cloneRole != cloneRoleControl {
				t.Fatalf("定位只有输出 / 奶妈 / 控场：%q", m.cloneRole)
			}
		}
		for _, r := range []string{cloneRoleDPS, cloneRoleHealer, cloneRoleControl} {
			if strings.Contains(cloneRoleLabel(r), "抓") {
				t.Fatal("定位标签不该再有抓宠")
			}
		}
	})
}

// 队友不写库：资料库里没有队友的角色，本体存下来的宠物栏也没有队友的宠物。
func TestCloneMateNotSaved(t *testing.T) {
	w, db, _ := setup(t)
	id := mateHero(t, w, "nosave", 30, 25, 28)
	var mateIDs []int64
	w.Do(func() {
		e := w.players[id]
		w.cloneAdd(e, partyMax-1)
		for _, m := range mates(e) {
			mateIDs = append(mateIDs, m.char.ID)
			w.saveProgress(m)
			w.save(m)
		}
		e.char.Pets = e.pets.String()
		w.saveProgress(e)
		w.clearClones(e)
	})
	w.Flush(5 * time.Second)
	all, err := db.AllCharacters(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range all {
		if slices.Contains(mateIDs, c.ID) {
			t.Fatalf("队友 %d 被写进资料库了", c.ID)
		}
		if int(c.ID) == id {
			if n := strings.Count(c.Pets, `"temp"`); n != 2 {
				t.Fatalf("本体存档的宠物栏应只有自己的 2 只：%d", n)
			}
		}
	}
	if len(all) != 1 {
		t.Fatalf("资料库里应只有本体 1 个角色：%d", len(all))
	}
}
