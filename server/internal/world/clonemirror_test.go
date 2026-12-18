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
)

// 分身「照抄本人」开关（用户 2026-11-29）：开着时分身的形象、脸、名字、四项能力、等级、装备、咒术、战宠、骑宠都和本体一样
// （宠物是复制品）；本体换宠、升级、换装备，分身在对齐时机跟着变；关掉回到原来的陪打队友（档案不重抽）。默认关。

// mirrorSame 检查队友 m 是不是本体 e 的照抄。
func mirrorSame(t *testing.T, w *World, e, m *entity) {
	t.Helper()
	if m.char.Sprite != e.char.Sprite || m.char.Face != e.char.Face {
		t.Fatalf("形象 / 脸应和本体一样：%d/%d 本体 %d/%d", m.char.Sprite, m.char.Face, e.char.Sprite, e.char.Face)
	}
	if m.name != e.char.Name || m.char.Name != e.char.Name {
		t.Fatalf("名字应和本体一样：%q 本体 %q", m.name, e.char.Name)
	}
	if m.char.Vital != e.char.Vital || m.char.Str != e.char.Str || m.char.Tgh != e.char.Tgh || m.char.Dex != e.char.Dex || m.char.Points != e.char.Points {
		t.Fatalf("四项能力应照本体的分配：%d/%d/%d/%d+%d 本体 %d/%d/%d/%d+%d",
			m.char.Vital, m.char.Str, m.char.Tgh, m.char.Dex, m.char.Points, e.char.Vital, e.char.Str, e.char.Tgh, e.char.Dex, e.char.Points)
	}
	if m.char.Level != e.char.Level || m.level != e.char.Level {
		t.Fatalf("等级应和本体一样：%d 本体 %d", m.char.Level, e.char.Level)
	}
	if m.sprite != e.sprite {
		t.Fatalf("头上的图（含骑乘、武器）应和本体一样：%d 本体 %d", m.sprite, e.sprite)
	}
	if m.inv == nil {
		t.Fatal("分身该有装备栏")
	}
	for i := 0; i < len(m.inv); i++ {
		if i >= data.EquipSlots { // 只抄身上穿的
			if m.inv[i] != nil {
				t.Fatal("背包不该抄给分身")
			}
			continue
		}
		if (e.inv[i] == nil) != (m.inv[i] == nil) || e.inv[i] != nil && e.inv[i].ID != m.inv[i].ID {
			t.Fatalf("装备第 %d 格应照抄本体", i)
		}
	}
	// 战宠、骑宠：同格位的复制品（不是同一个对象）
	for slot := 0; slot < PetSlots; slot++ {
		isB, isR := slot == e.pets.Battle, slot == e.pets.Ride
		mp := m.pets.Pets[slot]
		if !isB && !isR {
			if mp != nil {
				t.Fatalf("分身宠物栏第 %d 格不该有东西（本体既没出战也没骑）", slot)
			}
			continue
		}
		ep := e.pets.Pets[slot]
		if mp == nil || mp == ep {
			t.Fatalf("第 %d 格应是本体那只宠物的复制品（不是同一个对象）：%v", slot, mp)
		}
		if mp.TempNo != ep.TempNo || mp.Level != ep.Level || mp.Name != ep.Name || mp.Vital != ep.Vital || mp.Str != ep.Str ||
			mp.Tgh != ep.Tgh || mp.Dex != ep.Dex || mp.Skills != ep.Skills || mp.Rank != ep.Rank {
			t.Fatalf("复制品的种类、等级、成长、技能应和本体那只一样：%+v / %+v", mp, ep)
		}
		if mp.Owner != m.char.ID || ep.Owner != e.char.ID {
			t.Fatalf("复制品的主人是分身、本体那只的主人不变：%d %d", mp.Owner, ep.Owner)
		}
	}
	if (m.pets.Battle < 0) != (e.pets.Battle < 0) || m.pets.Battle != e.pets.Battle {
		t.Fatalf("出战宠格位应同本体：%d 本体 %d", m.pets.Battle, e.pets.Battle)
	}
	if m.pets.Ride != e.pets.Ride {
		t.Fatalf("骑宠格位应同本体：%d 本体 %d", m.pets.Ride, e.pets.Ride)
	}
	if (w.rideSprite(m) != 0) != (w.rideSprite(e) != 0) {
		t.Fatal("本体骑着分身就骑着、本体没骑分身也不骑")
	}
}

func TestCloneMirrorOffByDefaultAndCommand(t *testing.T) {
	w, _, _ := setup(t)
	id := mateHero(t, w, "mirdef", 30, 25, 28)
	w.Do(func() {
		e := w.players[id]
		if e.cloneMirror {
			t.Fatal("默认应关")
		}
		w.cloneAdd(e, 1)
		m := mates(e)[0]
		if m.name == e.char.Name || m.char.Sprite == e.char.Sprite {
			t.Fatalf("默认的分身应是各不相同的陪打队友：%q %d", m.name, m.char.Sprite)
		}
		// 指令：不带参数切换，on / off 指定
		w.handleCloneAndWarpCmd(e, "/clone mirror")
		if !e.cloneMirror {
			t.Fatal("不带参数应切换成开")
		}
		w.handleCloneAndWarpCmd(e, "/clone mirror")
		if e.cloneMirror {
			t.Fatal("再切一次应关")
		}
		w.handleCloneAndWarpCmd(e, "/clone mirror on")
		w.handleCloneAndWarpCmd(e, "/clone mirror on")
		if !e.cloneMirror {
			t.Fatal("on 应开（重复 on 不翻回去）")
		}
		w.handleCloneAndWarpCmd(e, "/clone mirror off")
		if e.cloneMirror {
			t.Fatal("off 应关")
		}
		w.handleCloneAndWarpCmd(e, "/clone mirror 乱写")
		if e.cloneMirror {
			t.Fatal("乱写的参数不该改动开关")
		}
	})
}

func TestCloneMirrorCopiesOwner(t *testing.T) {
	w, _, _ := setup(t)
	id := mateHero(t, w, "mircopy", 40, 35, 38)
	heal := combatMagicItem(t, w.game, "MAGIC_Recovery")
	equipMagicItem(w, id, heal)
	w.Do(func() {
		e := w.players[id]
		e.cloneMirror = true
		w.cloneAdd(e, partyMax-1)
		ms := mates(e)
		if len(ms) != 4 {
			t.Fatalf("应叫出 4 个分身：%d", len(ms))
		}
		if e.pets.Battle < 0 || e.pets.Ride < 0 {
			t.Fatal("本体应有出战宠与骑宠")
		}
		for _, m := range ms {
			mirrorSame(t, w, e, m)
			if m.pets.Ride < 0 || w.rideSprite(m) == 0 {
				t.Fatal("本体骑着，分身也该骑着")
			}
		}
		// 复制品只活在分身身上：本体宠物栏、存档里的宠物都没有变多
		if n := countPets(e); n != 2 {
			t.Fatalf("本体宠物栏应还是 2 只：%d", n)
		}
		before := e.pets.String()
		for _, m := range ms {
			m.pets.Pets[m.pets.Battle].Level = 1 // 改分身的复制品不会动到本体那只
			m.pets.Pets[m.pets.Battle].HP = 1
			m.pets.Pets[m.pets.Ride].Name = "改过的"
		}
		if e.pets.String() != before {
			t.Fatal("动分身的宠物不该影响本体的宠物栏")
		}
		// 分身的定位 / 集火照旧由现有开关管：换定位后还是照抄的，名字不带定位
		w.cloneApplyPreset(e, "grind")
		w.cloneSetRole(e, "all", "healer")
		for _, m := range ms {
			if m.cloneRole != cloneRoleHealer {
				t.Fatalf("定位应能换：%s", m.cloneRole)
			}
		}
		w.alignCloneMates(e)
		for _, m := range ms {
			mirrorSame(t, w, e, m)
		}
	})
}

func countPets(e *entity) int {
	n := 0
	for _, p := range e.pets.Pets {
		if p != nil {
			n++
		}
	}
	return n
}

// 本体换出战宠 / 骑宠、升级、换装备、分点：对齐之后分身跟着变；本体没出战宠 / 没骑宠，分身也没有。
func TestCloneMirrorFollowsOwner(t *testing.T) {
	w, _, _ := setup(t)
	id := mateHero(t, w, "mirfollow", 30, 25, 28)
	heal := combatMagicItem(t, w.game, "MAGIC_Recovery")
	w.Do(func() {
		e := w.players[id]
		e.cloneMirror = true
		w.cloneAdd(e, 2)
		check := func(why string) {
			t.Helper()
			for _, m := range mates(e) {
				func() {
					defer func() {
						if t.Failed() {
							t.Logf("出错的步骤：%s", why)
						}
					}()
					mirrorSame(t, w, e, m)
				}()
			}
		}
		check("刚叫出来")

		// 换一只出战宠（15 级的另一种）
		low := w.createAuthenticPet(55, e.char.ID, false)
		for low.Level < 15 {
			low.Level++
			w.petLevelUp(low)
		}
		slot := w.addPet(e, low)
		old := e.pets.Battle
		e.pets.Battle = slot
		w.alignCloneMates(e)
		check("换出战宠")
		for _, m := range mates(e) {
			if m.pets.Pets[m.pets.Battle].TempNo != low.TempNo || m.pets.Pets[m.pets.Battle].Level != 15 {
				t.Fatal("分身的战宠应换成本体新出战的那只")
			}
		}
		e.pets.Battle = old

		// 升级、加点、换装备
		e.char.Level += 5
		e.char.Str += 7
		e.char.Points = 2
		e.inv[data.EquipSlot(heal.Type)] = w.newItem(heal)
		w.alignCloneMates(e)
		check("升级加点换装备")

		// 本体下马：分身也下马
		ride := e.pets.Ride
		e.pets.Ride = -1
		w.updateSprite(e)
		w.alignCloneMates(e)
		check("本体下马")
		for _, m := range mates(e) {
			if m.pets.Ride >= 0 || w.rideSprite(m) != 0 {
				t.Fatal("本体没骑，分身也不骑")
			}
			if m.pets.Pets[ride] != nil {
				t.Fatal("本体没骑的宠物不用复制给分身")
			}
		}
		// 再骑上
		e.pets.Ride = ride
		w.updateSprite(e)
		w.alignCloneMates(e)
		check("本体又骑上")

		// 本体没有出战宠：分身也没有
		e.pets.Battle = -1
		w.alignCloneMates(e)
		check("本体没出战宠")
		for _, m := range mates(e) {
			if m.pets.Battle >= 0 {
				t.Fatal("本体没出战宠，分身也不该有")
			}
		}
		// 本体什么宠物都没有
		e.pets.Ride = -1
		w.updateSprite(e)
		w.alignCloneMates(e)
		check("本体宠物都没出")
		for _, m := range mates(e) {
			if countPets(m) != 0 {
				t.Fatalf("分身不该有宠物：%d", countPets(m))
			}
		}
	})
}

// 战斗中不动：本体换了东西，战斗里的分身不变，战后（对齐时机）才跟上。开着照抄打一场，分身带着战宠与骑宠上场。
func TestCloneMirrorBattle(t *testing.T) {
	w, _, g := setup(t)
	ene := petEnemy(t, g, 1)
	id := mateHero(t, w, "mirfight", 30, 25, 28)
	w.Do(func() {
		e := w.players[id]
		e.cloneMirror = true
		w.cloneAdd(e, 2)
		f := enemyFighter(w, ene, 1, battle.EnemySlot(0))
		f.Tactics = "gu:1"
		w.startBattleWith(e, []*battle.Fighter{f}, nil, nil)
		for _, m := range mates(e) {
			if m.fight == nil {
				t.Fatal("分身该在战斗里")
			}
			fl := m.fight.b.F[m.fight.slot]
			if fl.Ride == nil || m.fight.pet < 0 {
				t.Fatalf("照抄的分身应带着骑宠与战宠上场：ride=%v pet=%d", fl.Ride, m.fight.pet)
			}
		}
		// 战斗中切开关：战斗里的分身不动
		lv := mates(e)[0].char.Level
		e.char.Level += 3
		w.handleCloneAndWarpCmd(e, "/clone mirror off")
		for _, m := range mates(e) {
			if m.char.Level != lv {
				t.Fatalf("战斗中不该对齐：%d", m.char.Level)
			}
			if m.name != e.char.Name {
				t.Fatalf("战斗中的分身名字不该变：%q", m.name)
			}
		}
		w.abandonBattle(e)
		w.alignCloneMates(e)
		for _, m := range mates(e) {
			if m.name == e.char.Name || m.char.Level != e.char.Level { // 默认是刷怪配置：等级跟本体走
				t.Fatalf("战后应按关掉后的模式对齐：%q Lv%d", m.name, m.char.Level)
			}
		}
	})
}

// 开了又关：回到原来的陪打队友（形象、名字、战宠、骑宠、配点都是原来那份，不重抽）。
func TestCloneMirrorOffRestoresMates(t *testing.T) {
	w, _, _ := setup(t)
	id := mateHero(t, w, "mirback", 40, 35, 38)
	type snap struct {
		sig         string
		sprite      int
		name        string
		alloc       [4]int
		petEid      int
		petPtr      *Pet
		ridePtr     *Pet
		petLv, rLv  int
		petStat     [4]int
		battleSlot  int
		rideSlot    int
		cloneRole   string
		clonePetSrc int
	}
	take := func(e *entity) []snap {
		var out []snap
		for _, m := range mates(e) {
			bp, rp := m.pets.Pets[m.pets.Battle], m.pets.Pets[1]
			out = append(out, snap{sig: fmt.Sprint(mateSigs(e)), sprite: m.char.Sprite, name: m.name,
				alloc:  [4]int{m.char.Vital, m.char.Str, m.char.Tgh, m.char.Dex},
				petEid: m.cloneMate.pet.eid, petPtr: bp, ridePtr: rp, petLv: bp.Level, rLv: rp.Level,
				petStat: [4]int{bp.Vital, bp.Str, bp.Tgh, bp.Dex}, battleSlot: m.pets.Battle, rideSlot: m.pets.Ride,
				cloneRole: m.cloneRole, clonePetSrc: m.clonePetSrc})
		}
		return out
	}
	w.Do(func() {
		e := w.players[id]
		w.cloneAdd(e, partyMax-1)
		w.cloneSetRole(e, "2", "healer")
		w.cloneSetPet(e, "3", "0") // 3 号指派本体第 0 格的宠物
		before := take(e)
		w.handleCloneAndWarpCmd(e, "/clone mirror on")
		for _, m := range mates(e) {
			mirrorSame(t, w, e, m)
		}
		// 开着的时候本体升了级：档案里的战宠逐级记录没被动过
		e.char.Level += 2
		w.alignCloneMates(e)
		w.handleCloneAndWarpCmd(e, "/clone mirror off")
		after := take(e)
		for i := range before {
			b, a := before[i], after[i]
			if b.sprite != a.sprite || b.name != a.name || b.petEid != a.petEid || b.battleSlot != a.battleSlot ||
				b.rideSlot != a.rideSlot || b.cloneRole != a.cloneRole || b.clonePetSrc != a.clonePetSrc {
				t.Fatalf("关掉后应回到原来的队友档案：\n%+v\n%+v", b, a)
			}
			if b.sig != a.sig {
				t.Fatalf("档案签名变了（重抽了）：\n%s\n%s", b.sig, a.sig)
			}
		}
		// 总点数仍同本体、名字带定位、形象不是本体的
		for _, m := range mates(e) {
			if heroTotal(m) != heroTotal(e) || m.char.Points != 0 { // 默认是刷怪配置：总点数同本体
				t.Fatalf("关掉后总点数应同本体 %d：%d", heroTotal(e), heroTotal(m))
			}
			if !strings.HasSuffix(m.name, "["+cloneRoleLabel(m.cloneRole)+"]") {
				t.Fatalf("关掉后名字应带定位：%q", m.name)
			}
		}
		if m := mates(e)[2]; m.clonePetSrc != 0 || m.pets.Battle != 2 {
			t.Fatalf("关掉后 3 号分身的指派应还在：src=%d battle=%d", m.clonePetSrc, m.pets.Battle)
		}
	})
}

// 照抄开着时 /clone pet 不生效（说一句），不改指派。
func TestCloneMirrorPetAssignIgnored(t *testing.T) {
	w, _, _ := setup(t)
	id := mateHero(t, w, "mirpet", 30, 25, 28)
	w.Do(func() {
		e := w.players[id]
		e.cloneMirror = true
		w.cloneAdd(e, 1)
		cl := e.client.(*fakeClient)
		cl.take()
		w.handleCloneAndWarpCmd(e, "/clone pet 1 0")
		m := mates(e)[0]
		if m.clonePetSrc != -1 {
			t.Fatalf("照抄时不该记下指派：%d", m.clonePetSrc)
		}
		var said bool
		for _, msg := range cl.take() {
			if c, ok := msg.(*proto.ChatMsg); ok && strings.Contains(c.Text, "照抄本人") {
				said = true
			}
		}
		if !said {
			t.Fatal("该说一句照抄时指派不生效")
		}
		mirrorSame(t, w, e, m)
	})
}

// 分身与它的复制品不写库：资料库里只有本体，本体存下来的宠物栏也没有多出东西。
func TestCloneMirrorNotSaved(t *testing.T) {
	w, db, _ := setup(t)
	id := mateHero(t, w, "mirsave", 30, 25, 28)
	var mateIDs []int64
	var petsBefore, itemsBefore string
	w.Do(func() {
		e := w.players[id]
		e.cloneMirror = true
		petsBefore, itemsBefore = e.pets.String(), e.inv.String()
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
			t.Fatalf("分身 %d 被写进资料库了", c.ID)
		}
		if int(c.ID) == id {
			if n := strings.Count(c.Pets, `"temp"`); n != 2 {
				t.Fatalf("本体存档的宠物栏应只有自己的 2 只：%d", n)
			}
			if c.Pets != petsBefore {
				t.Fatalf("本体的宠物栏存档不该变：\n%s\n%s", petsBefore, c.Pets)
			}
			if c.Items != itemsBefore {
				t.Fatal("本体的道具栏存档不该变")
			}
		}
	}
	if len(all) != 1 {
		t.Fatalf("资料库里应只有本体 1 个角色：%d", len(all))
	}
}

// 照抄的分身打赢了也不拿经验：宠物、人物都不长（战后对齐只照本体），本体的宠物栏不受影响。
func TestCloneMirrorNoExpForClones(t *testing.T) {
	w, _, g := setup(t)
	ene := petEnemy(t, g, 1)
	id := mateHero(t, w, "mirexp", 20, 15, 18)
	w.Do(func() {
		e := w.players[id]
		e.cloneMirror = true
		w.cloneAdd(e, 2)
		e.char.Exp = -1 << 40
		ownerPet := e.pets.Pets[e.pets.Battle]
		petExp := ownerPet.Exp
		f := enemyFighter(w, ene, 5, battle.EnemySlot(0))
		f.HP = 1
		w.startBattleWith(e, []*battle.Fighter{f}, nil, nil)
		room := e.fight.room
		c := battle.Command{Kind: battle.Attack, Target: battle.EnemySlot(0)}
		e.fight.cmd = &c
		e.fight.petCmd = &battle.Command{Kind: battle.Guard, Target: -1}
		w.resolveTurn(room)
		for _, m := range mates(e) {
			if m.char.Exp != 0 && m.char.Exp != e.char.Exp {
				t.Fatalf("分身的人物经验不是自己赚的：%d", m.char.Exp)
			}
			mirrorSame(t, w, e, m)
			if p := m.pets.Pets[m.pets.Battle]; p.Exp != ownerPet.Exp {
				t.Fatalf("分身战宠的经验应只是对齐本体那只：%d / %d", p.Exp, ownerPet.Exp)
			}
		}
		_ = petExp
	})
}

// 四圣兽骑乘要 8.0 通关：本体骑着，照抄的分身也得骑着（分身自己没有纪元，借本体的）。
func TestCloneMirrorSacredRide(t *testing.T) {
	w, _, _ := setup(t)
	id := mateHero(t, w, "mirsacred", 30, 25, 28)
	w.Do(func() {
		e := w.players[id]
		e.eraCache = EraCleared
		e.pets.Licence[0] |= 1 << rideBitQinglong
		rp := e.pets.Pets[e.pets.Ride]
		rp.Sprite = spriteQinglong
		w.updateSprite(e)
		if w.rideSprite(e) == 0 {
			t.Skip("本体骑不上四圣兽（资料不齐），跳过")
		}
		e.cloneMirror = true
		w.cloneAdd(e, 1)
		m := mates(e)[0]
		if w.rideSprite(m) != w.rideSprite(e) || m.pets.Ride != e.pets.Ride {
			t.Fatalf("分身该和本体一样骑着四圣兽：%d / %d", w.rideSprite(m), w.rideSprite(e))
		}
		// 关掉照抄后换回自己的骑宠，不再带着本体的四圣兽
		w.handleCloneAndWarpCmd(e, "/clone mirror off")
		for i, p := range m.pets.Pets {
			if p != nil && p.Sprite == spriteQinglong {
				t.Fatalf("关掉照抄后分身不该还带着本体的四圣兽（第 %d 格）", i)
			}
		}
	})
}
