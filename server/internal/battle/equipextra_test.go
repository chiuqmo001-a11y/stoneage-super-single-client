package battle

import "testing"

// 装备的附加数值（原版 _ADD_DEAMGEDEFC、_EQUIT_NEGLECTGUARD、_EQUIT_HITRIGHT、_EQUIT_SEQUENCE）。

// avgDamage 同一个随机种子下打 n 下的平均伤害（不走闪避、会心，只看 BATTLE_DamageCalc）。
func avgDamage(a, d *Fighter, n int) float64 {
	b := New(rnd(11))
	sum := 0
	for i := 0; i < n; i++ {
		sum += b.damage(a, d)
	}
	return float64(sum) / float64(n)
}

// 额外伤害：每一下 + RAND(30%, 100%)，再乘最终伤害倍率；减伤反过来；减成负的当 0。
func TestOtherDamageAndDefence(t *testing.T) {
	a := &Fighter{Slot: 0, Player: true, Level: 100, HP: 1000, MaxHP: 1000, Atk: 600, Def: 100, Quick: 100}
	d := &Fighter{Slot: 10, Level: 100, HP: 100000, MaxHP: 100000, Atk: 100, Def: 300, Quick: 100}
	base := avgDamage(a, d, 4000)
	a.OtherDmg = 100
	plus := avgDamage(a, d, 4000)
	// RAND(30,100) 平均 65，乘 DamageCalcRate%
	want := 65.0 * DamageCalcRate / 100
	if got := plus - base; got < want-4 || got > want+4 {
		t.Fatalf("额外伤害 100：平均应多约 %.1f，实际多 %.1f（%.1f → %.1f）", want, got, base, plus)
	}
	a.OtherDmg = 0
	d.OtherDef = 100
	minus := avgDamage(a, d, 4000)
	if got := base - minus; got < want-4 || got > want+4 {
		t.Fatalf("减伤 100：平均应少约 %.1f，实际少 %.1f（%.1f → %.1f）", want, got, base, minus)
	}
	// 本来就打不动的：减完不会变成负数
	weak := &Fighter{Slot: 0, Player: true, Level: 1, HP: 10, MaxHP: 10, Atk: 5, Def: 5, Quick: 5}
	b := New(rnd(3))
	for i := 0; i < 500; i++ {
		if dmg := b.damage(weak, d); dmg < 0 {
			t.Fatalf("伤害不该是负数：%d", dmg)
		}
	}
	// 都是 0 时一个随机数也不多用：结果和原来一模一样
	d.OtherDef = 0
	b1, b2 := New(rnd(5)), New(rnd(5))
	for i := 0; i < 50; i++ {
		if x, y := b1.damage(a, d), b2.damage(a, d); x != y {
			t.Fatalf("没有附加数值时结果不该变：%d %d", x, y)
		}
	}
}

// 忽视防御：对方防御力 × (1 − n%)。
func TestNeglectGuard(t *testing.T) {
	a := &Fighter{Slot: 0, Player: true, Level: 100, HP: 1000, MaxHP: 1000, Atk: 600, Def: 100, Quick: 100}
	d := &Fighter{Slot: 10, Level: 100, HP: 100000, MaxHP: 100000, Atk: 100, Def: 500, Quick: 100}
	base := avgDamage(a, d, 4000)
	a.NeglectGuard = 30
	got := avgDamage(a, d, 4000)
	// 伤害约 (攻 − 防×0.7)×2×70%：防 500 少算 30% = 防御项少 105，伤害多约 105×2×0.7 = 147
	if diff := got - base; diff < 135 || diff > 160 {
		t.Fatalf("忽视防御 30%%：平均应多约 147，实际多 %.1f（%.1f → %.1f）", diff, base, got)
	}
}

// 命中：只算玩家攻击，对方闪避率减 RAND(80%, 120%)（万分之一）；减到 0 就一定打得中。
func TestHitRight(t *testing.T) {
	duckCount := func(hit int, player bool) int {
		b := New(rnd(21))
		a := &Fighter{Slot: 0, Player: player, Level: 50, HP: 100, MaxHP: 100, Atk: 100, Def: 10, Quick: 100, HitRight: hit}
		d := &Fighter{Slot: 10, Level: 50, HP: 100, MaxHP: 100, Atk: 10, Def: 10, Quick: 100}
		n := 0
		for i := 0; i < 20000; i++ {
			if b.duck(a, d, 0) {
				n++
			}
		}
		return n
	}
	// 这个对手本来有两成多的闪避率（万分之两千多）
	base := duckCount(0, true)
	if base < 2000 {
		t.Fatalf("对照组应有明显的闪避：%d / 20000", base)
	}
	// 命中 40 只减万分之 32..48：少闪开的次数在千分之四上下，这里只确认没有变多太多
	if n := duckCount(40, true); n > base+200 {
		t.Fatalf("带命中 40 不该更容易被闪开：%d → %d", base, n)
	}
	// 命中大到把闪避率减光：一次也闪不开
	if n := duckCount(10000, true); n != 0 {
		t.Fatalf("命中把闪避率减到 0 之后不该被闪开：%d 次", n)
	}
	if a, b := duckCount(10000, false), duckCount(0, false); a != b || a == 0 {
		t.Fatalf("不是玩家攻击，命中不算：%d / %d", a, b)
	}
}

// 合击的击飞照原版 BATTLE_Combo：几个人的伤害加起来算一次，合计 ≥ 最大 HP × 1.2 + 20 就是「一下打飞」（Fly 2，转圈撞边），
// 记在最后一个人那一下上；单看每一下都不够门槛。合计不够的不算。
func TestCoopUltimateUsesTotalDamage(t *testing.T) {
	run := func(atk int) (evs []Event, e *Fighter) {
		b := New(rnd(7))
		p := player(0)
		p.Atk, p.Quick = atk, 100
		pet := &Fighter{Slot: 5, Name: "宠", Pet: true, Level: 50, HP: 500, MaxHP: 500, Atk: atk, Quick: 100, Loyalty: 100}
		e = &Fighter{Slot: 15, Name: "怪", Level: 10, HP: 1000, MaxHP: 1000, Def: 1, Quick: 10}
		b.Add(p)
		b.Add(pet)
		b.Add(e)
		for _, x := range b.Resolve(map[int]Command{0: {Kind: Attack, Target: 15}, 5: {Kind: Attack, Target: 15}}) {
			if x.Coop > 0 {
				evs = append(evs, x)
			}
		}
		return
	}
	// 每人一下约 700：单下不到门槛 1220，两下合计约 1400 过门槛
	evs, e := run(500)
	if len(evs) != 2 {
		t.Fatalf("应是 2 人合击：%d", len(evs))
	}
	total := evs[0].Damage + evs[1].Damage
	if evs[0].Damage >= 1220 || evs[1].Damage >= 1220 || total < 1220 {
		t.Fatalf("测试前提不成立：两下 %d、%d", evs[0].Damage, evs[1].Damage)
	}
	if evs[0].Fly != 0 || evs[1].Fly != 2 || !evs[1].Dead || !e.Flown || e.HP != 0 {
		t.Fatalf("合计 %d 过门槛：最后一下应记一下打飞（Fly 2）：%d / %d，Flown=%v", total, evs[0].Fly, evs[1].Fly, e.Flown)
	}
	// 每人一下约 420：合计约 840，打不死，也不飞
	evs, e = run(300)
	if evs[0].Fly != 0 || evs[1].Fly != 0 || e.Flown {
		t.Fatalf("合计不够门槛不该击飞：%d / %d", evs[0].Fly, evs[1].Fly)
	}
}
