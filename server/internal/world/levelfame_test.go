package world

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/store"
)

// 升级给声望（levelfame.go）：人物、宠物、骑宠共用一张表，每升一级都给，1→140 累计约 300（显示值）。

// 表本身：139 项、每级至少 1、等级越高越多（不下降）、累计落在 290~310 显示（内部 29000~31000）；超出 2..140 为 0。
func TestLevelUpFameTable(t *testing.T) {
	if len(levelUpFameTbl) != MaxLevel-1 {
		t.Fatalf("表应有 %d 项（2..%d 级）：%d", MaxLevel-1, MaxLevel, len(levelUpFameTbl))
	}
	sum := 0
	var rows []string
	for lv := 2; lv <= MaxLevel; lv++ {
		v := levelUpFame(lv)
		if v < 1 {
			t.Fatalf("升到 %d 级应至少给 1（内部值）：%d", lv, v)
		}
		if lv > 2 && v < levelUpFame(lv-1) {
			t.Fatalf("曲线不该下降：%d 级 %d < %d 级 %d", lv, v, lv-1, levelUpFame(lv-1))
		}
		sum += v
		if lv%10 == 0 {
			rows = append(rows, strconv.Itoa(lv)+"→"+strconv.Itoa(sum))
		}
	}
	t.Logf("每 10 级累计（内部值）：%s", strings.Join(rows, "  "))
	if sum < 29000 || sum > 31000 {
		t.Fatalf("1→140 累计应在 290~310 显示（内部 29000~31000）：%d", sum)
	}
	for _, lv := range []int{-5, 0, 1, MaxLevel + 1, 200} {
		if v := levelUpFame(lv); v != 0 {
			t.Errorf("升到 %d 级不该给声望：%d", lv, v)
		}
	}
}

// 表的形状是旧人物曲线（所需经验/20000）的等比缩小：总量约一半，不是别的形状。
func TestLevelUpFameHalfOfOldCurve(t *testing.T) {
	w, _, _ := setup(t)
	oldSum, newSum := 0, 0
	for lv := 2; lv <= MaxLevel; lv++ {
		oldSum += w.game.Battle.NextLevelExp(lv-1) / 20000
		newSum += levelUpFame(lv)
	}
	if oldSum < 61000 || oldSum > 61300 {
		t.Fatalf("旧曲线内部累计应约 61146：%d", oldSum)
	}
	if r := float64(newSum) / float64(oldSum); r < 0.47 || r > 0.51 {
		t.Fatalf("新曲线应约为旧人物曲线的一半：新 %d 旧 %d 比 %.3f", newSum, oldSum, r)
	}
	// 高等级段仍然占大头：130 级以后给的占一半以上
	hi := 0
	for lv := 131; lv <= MaxLevel; lv++ {
		hi += levelUpFame(lv)
	}
	if hi*2 < newSum {
		t.Fatalf("曲线形状应是越高越多：131~140 级占 %d / %d", hi, newSum)
	}
}

// totalExp 是从 from 级升到 to 级所需的经验总和。
func totalExp(w *World, from, to int) int {
	n := 0
	for lv := from; lv < to; lv++ {
		n += w.game.Battle.NextLevelExp(lv)
	}
	return n
}

// 人物：1→140 一路升上去（刚好够、剩余经验为 0 也照给），声望增加量就是表的累计；单级也对得上表。
func TestCharLevelUpFameFollowsTable(t *testing.T) {
	w, db, _ := setup(t)
	c, _ := petOwner(t, w, db, "famechar", 1, 60)
	id := int(c.ID)
	want := 0
	for lv := 2; lv <= MaxLevel; lv++ {
		want += levelUpFame(lv)
	}
	w.Do(func() {
		e := w.players[id]
		before := e.char.Fame
		if ups := w.gainExp(e, totalExp(w, 1, MaxLevel)); ups != MaxLevel-1 || e.char.Level != MaxLevel {
			t.Fatalf("应从 1 级升到 %d：升 %d 级、Lv%d", MaxLevel, ups, e.char.Level)
		}
		if got := e.char.Fame - before; got != want {
			t.Fatalf("人物 1→140 应给 %d（内部值），实际 %d", want, got)
		}
		if got := (e.char.Fame - before) / 100; got < 290 || got > 310 {
			t.Fatalf("人物 1→140 显示声望应在 290~310：%d", got)
		}
		// 单级：升到 2、60、131、140 级各是表里的数
		for _, lv := range []int{2, 60, 131, 140} {
			e.char.Level, e.char.Exp = lv-1, 0
			before := e.char.Fame
			w.gainExp(e, w.game.Battle.NextLevelExp(lv-1)+3)
			if got := e.char.Fame - before; got != levelUpFame(lv) {
				t.Errorf("人物升到 %d 级应给 %d，实际 %d", lv, levelUpFame(lv), got)
			}
		}
	})
}

// 宠物：从 1 级起就给；1→140 的累计与人物完全一样；同一级人物和宠物给的数相同；骑乘中的宠物（走 rideResult 同一函数）也给。
func TestPetLevelUpFameSameAsChar(t *testing.T) {
	w, db, g := setup(t)
	c, _ := petOwner(t, w, db, "famepet", 1, 60)
	id := int(c.ID)
	slot := givePet(t, w, id, petEnemy(t, g, 1), 1)
	want := 0
	for lv := 2; lv <= MaxLevel; lv++ {
		want += levelUpFame(lv)
	}
	w.Do(func() {
		e := w.players[id]
		p := e.pets.Pets[slot]
		if p.Level != 1 {
			t.Fatalf("宠物应是 1 级：%d", p.Level)
		}
		// 1 → 2 级就有（旧规则 30 级以下都不给）
		before := e.char.Fame
		w.petGainExp(e, p, w.game.Battle.NextLevelExp(1))
		if got := e.char.Fame - before; p.Level != 2 || got != levelUpFame(2) || got < 1 {
			t.Fatalf("宠物 1→2 级应给 %d：Lv%d 给 %d", levelUpFame(2), p.Level, got)
		}
		// 人物同一级（升到 2 级）给的数相同
		e.char.Level, e.char.Exp = 1, 0
		cb := e.char.Fame
		w.gainExp(e, w.game.Battle.NextLevelExp(1))
		if got := e.char.Fame - cb; got != levelUpFame(2) {
			t.Fatalf("人物升到 2 级应给 %d：%d", levelUpFame(2), got)
		}
		// 一路到 140：刚好够，累计 = 表累计
		before = e.char.Fame
		if ups := w.petGainExp(e, p, totalExp(w, 2, MaxLevel)); p.Level != MaxLevel || ups != MaxLevel-2 {
			t.Fatalf("宠物应升到 %d：升 %d 级、Lv%d", MaxLevel, ups, p.Level)
		}
		if got := e.char.Fame - before; got != want-levelUpFame(2) {
			t.Fatalf("宠物 2→140 应给 %d，实际 %d", want-levelUpFame(2), got)
		}
	})
	// 新的 1 级宠物整条 1→140：显示值 290~310，且和人物同一个数
	slot2 := givePet(t, w, id, petEnemy(t, g, 1), 1)
	w.Do(func() {
		e := w.players[id]
		p := e.pets.Pets[slot2]
		before := e.char.Fame
		w.petGainExp(e, p, totalExp(w, 1, MaxLevel))
		got := e.char.Fame - before
		if got != want || got/100 < 290 || got/100 > 310 {
			t.Fatalf("宠物 1→140 应给 %d（显示 290~310），实际 %d", want, got)
		}
	})
}

// 骑乘中的宠物：战斗结算里 rideResult 升级也给主人声望，数同表。
func TestRidePetLevelUpGivesFame(t *testing.T) {
	w, db, g := setup(t)
	c, _ := petOwner(t, w, db, "famerid", 100, 60)
	id := int(c.ID)
	slot := givePet(t, w, id, petEnemy(t, g, 1), 50)
	w.Do(func() {
		e := w.players[id]
		p := e.pets.Pets[slot]
		e.pets.Ride = slot
		ene := petEnemy(t, g, 1)
		f := enemyFighter(w, ene, 1, battle.EnemySlot(0))
		w.startBattleWith(e, []*battle.Fighter{f}, nil, nil)
		before := e.char.Fame
		res := w.rideResult(e, e.fight, w.game.Battle.NextLevelExp(p.Level))
		if len(res) != 1 || res[0].LevelUp != 1 {
			t.Skipf("骑宠没升 1 级（可能战斗里骑宠没上场）：%+v", res)
		}
		if got := e.char.Fame - before; got != levelUpFame(p.Level) {
			t.Fatalf("骑宠升到 %d 级应给 %d，实际 %d", p.Level, levelUpFame(p.Level), got)
		}
		w.abandonBattle(e)
	})
}

// 宠物升级给主人的声望同时按同一个数加进家族饲育（正式族人），个人气势也同量；其余行为不变。
func TestPetLevelUpFameFamilyFeed(t *testing.T) {
	w, db, g := setup(t)
	cl, cll := petOwner(t, w, db, "饲育族长", 30, 60)
	l := int(cl.ID)
	slot := givePet(t, w, l, petEnemy(t, g, 1), 5)
	w.Do(func() {
		w.players[l].char.Gold = 25000
		w.players[l].setEventDone(4)
	})
	w.Family(l, "A|饲育家族|0|0|主旨|0")
	cll.take()
	w.Do(func() {
		e := w.players[l]
		fm := w.fam.byChar[e.char.ID]
		if fm == nil {
			t.Fatal("没成立家族")
		}
		p := e.pets.Pets[slot]
		feed, fame, mom := fm.Feed, e.char.Fame, e.fmc.Momentum
		w.petGainExp(e, p, totalExp(w, p.Level, 40)) // 5 → 40 级
		want := 0
		for lv := 6; lv <= 40; lv++ {
			want += levelUpFame(lv)
		}
		if got := e.char.Fame - fame; got != want {
			t.Errorf("个人声望应加 %d：%d", want, got)
		}
		if got := fm.Feed - feed; got != want {
			t.Errorf("家族饲育应同量加 %d：%d", want, got)
		}
		if got := e.fmc.Momentum - mom; got != want {
			t.Errorf("个人气势应同量加 %d：%d", want, got)
		}
	})
}

// 经验之壶升的级不给声望（人物、宠物都是），升级本身照常。
func TestExpPotLevelUpGivesNoFameStillNoFame(t *testing.T) {
	w, id, _ := expPotWorld(t, "famejar", 10)
	slot := givePet(t, w, id, petEnemy(t, w.game, 1), 10)
	w.Do(func() {
		e := w.players[id]
		p := e.pets.Pets[slot]
		before := e.char.Fame
		if ups := w.gainExpFame(e, w.game.Battle.NextLevelExp(10)+1, false); ups != 1 || e.char.Fame != before {
			t.Fatalf("壶升人物不给声望：升 %d 级、声望 %d→%d", ups, before, e.char.Fame)
		}
		if ups := w.petGainExpFame(e, p, w.game.Battle.NextLevelExp(10)+1, false); ups != 1 || e.char.Fame != before {
			t.Fatalf("壶升宠物不给声望：升 %d 级、声望 %d→%d", ups, before, e.char.Fame)
		}
		// 对照：正常升级给表里的数
		w.gainExp(e, w.game.Battle.NextLevelExp(e.char.Level)+1)
		if e.char.Fame != before+levelUpFame(12) {
			t.Fatalf("正常升级应给 %d：%d", levelUpFame(12), e.char.Fame-before)
		}
	})
}

// 分身（陪打队友）跟着本体变强，不走升级给声望：本体战后升级只拿本体该拿的，队友不另给玩家声望。
func TestCloneMateLevelUpGivesPlayerNoExtraFame(t *testing.T) {
	w, _, g := setup(t)
	ene := petEnemy(t, g, 1)
	id := mateHero(t, w, "famemate", 20, 15, 0)
	w.Do(func() {
		e := w.players[id]
		w.cloneAdd(e, 2)
		e.char.Exp = w.game.Battle.NextLevelExp(e.char.Level) - 1 // 差 1 点经验升级
		before := e.char.Fame
		f := enemyFighter(w, ene, 5, battle.EnemySlot(0))
		f.HP = 1
		w.startBattleWith(e, []*battle.Fighter{f}, nil, nil)
		room := e.fight.room
		e.fight.cmd = &battle.Command{Kind: battle.Attack, Target: battle.EnemySlot(0)}
		e.fight.petCmd = &battle.Command{Kind: battle.Guard, Target: -1}
		w.resolveTurn(room)
		if e.fight != nil || e.char.Level != 21 {
			t.Skipf("这一刀没打死或没升级（随机），跳过：Lv%d", e.char.Level)
		}
		if got := e.char.Fame - before; got != levelUpFame(21) {
			t.Errorf("本体升到 21 级只该得 %d（队友不加给玩家）：%d", levelUpFame(21), got)
		}
		// 就算有分身实体自己走了升级（庄园助战的分身会），声望也只落在分身自己身上，玩家的声望不变
		for _, m := range mates(e) {
			after := e.char.Fame
			m.char.Level, m.char.Exp = 100, 0
			w.gainExp(m, w.game.Battle.NextLevelExp(100))
			if e.char.Fame != after {
				t.Errorf("分身升级不该给玩家声望：%d→%d", after, e.char.Fame)
			}
		}
	})
}

// 已有存档里的声望读进来不变（不做折算）；只有之后升级才在原数上加。
func TestSavedFameUntouched(t *testing.T) {
	w, db, _ := setup(t)
	acc, _ := db.CreateAccount(context.Background(), "oldfame", "pw", "")
	c, err := db.CreateCharacter(context.Background(), store.Character{AccountID: acc.ID, Name: "oldfame", Sprite: 100000, Level: 50,
		Floor: 1000, X: 47, Y: 82, Vital: 20, Str: 20, Tgh: 10, Dex: 10, Earth: 10, Charm: 60, Fame: 123456})
	if err != nil {
		t.Fatal(err)
	}
	cl := &fakeClient{}
	w.Enter(c, cl)
	id := int(c.ID)
	w.Do(func() {
		e := w.players[id]
		if e.char.Fame != 123456 {
			t.Fatalf("旧存档声望读进来应不变：%d", e.char.Fame)
		}
		w.gainExp(e, w.game.Battle.NextLevelExp(50))
		if e.char.Fame != 123456+levelUpFame(51) {
			t.Fatalf("升级只在原数上加：%d", e.char.Fame)
		}
	})
}
