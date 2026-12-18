package battle

import (
	"math"
	"testing"
)

// ExpectedDamageWhatIf：不假设任何东西时与 ExpectedDamage 一模一样；假设战场属性 / 翻转属性时和真的放了精灵之后的估算一致。
func TestExpectedDamageWhatIf(t *testing.T) {
	b := New(rnd(3))
	a := &Fighter{Slot: 0, Level: 100, HP: 9999, MaxHP: 9999, Atk: 900, Def: 10, Quick: 100, Player: true, Weapon: -1, Attr: [4]int{0, 0, 100, 0}}
	d := &Fighter{Slot: 10, Level: 100, HP: 9999, MaxHP: 9999, Atk: 10, Def: 300, Quick: 100, Player: true, Weapon: -1, Attr: [4]int{0, 100, 0, 0}}
	b.Add(a)
	b.Add(d)
	base := b.ExpectedDamage(a, d)
	if got := b.ExpectedDamageWhatIf(a, d, 0, 0, false, false); got != base {
		t.Errorf("没有假设时应和 ExpectedDamage 一样：%d vs %d", got, base)
	}
	// 火打水吃亏（0.6）；把水翻成风（水↔风）：火打风 1.5 倍，估算该大幅升高，而真实状态没变
	if flipped := b.ExpectedDamageWhatIf(a, d, 0, 0, false, true); flipped <= base*2 {
		t.Errorf("守方翻转后（水变风）火打它该贵得多：%d vs %d", flipped, base)
	}
	if again := b.ExpectedDamage(a, d); again != base || d.Reversed() {
		t.Errorf("估算不该改任何东西")
	}
	// 真的翻转之后，ExpectedDamage 就等于刚才的假设
	want := b.ExpectedDamageWhatIf(a, d, 0, 0, false, true)
	d.reversed = true
	if got := b.ExpectedDamage(a, d); got != want {
		t.Errorf("真翻转后的估算应等于假设：%d vs %d", got, want)
	}
	// 再假设翻一次 = 翻回来
	if got := b.ExpectedDamageWhatIf(a, d, 0, 0, false, true); got != base {
		t.Errorf("翻转后再假设翻转应回到原来：%d vs %d", got, base)
	}
	// 战场属性：火的战场（强度 100）下，纯火的攻方 / 纯水的守方 = 1.0 / 0.5 = ×2
	d.reversed = false
	fire := b.ExpectedDamageWhatIf(a, d, 3, 100, false, false)
	if math.Abs(float64(fire)-float64(base)*2) > 2 {
		t.Errorf("火的战场：纯火打纯水该是 ×2：%d vs %d", fire, base)
	}
	b.fieldAttr, b.fieldPow, b.fieldTurns = 3, 100, 3
	if got := b.ExpectedDamage(a, d); got != fire {
		t.Errorf("真放了火的战场后，估算应等于假设：%d vs %d", got, fire)
	}
	if at, pow, turns := b.FieldAttr(); at != 3 || pow != 100 || turns != 3 {
		t.Errorf("FieldAttr 读出来不对：%d %d %d", at, pow, turns)
	}
}

// DodgeChance 与 duck 的实测频率对得上；睡着 / 麻痹的闪不开。
func TestDodgeChanceMatchesDuck(t *testing.T) {
	for _, c := range []struct {
		name      string
		aq, dq    int
		mod       int
		avoid     int
		attackerP bool
	}{{"敏相同", 100, 100, 0, 0, true}, {"守方快很多", 100, 400, 0, 0, true}, {"一击必杀 +30", 100, 250, 30, 0, true}, {"装备回避", 100, 200, 0, 10, true}} {
		b := New(rnd(11))
		a := &Fighter{Slot: 0, Level: 100, HP: 9999, MaxHP: 9999, Atk: 100, Def: 100, Quick: c.aq, Player: true, Weapon: -1}
		d := &Fighter{Slot: 10, Level: 100, HP: 9999, MaxHP: 9999, Atk: 100, Def: 100, Quick: c.dq, Player: true, Weapon: -1, Avoid: c.avoid}
		b.Add(a)
		b.Add(d)
		hit, n := 0, 40000
		for i := 0; i < n; i++ {
			if b.duck(a, d, c.mod) {
				hit++
			}
		}
		got, want := b.DodgeChance(a, d, c.mod), float64(hit)/float64(n)
		if math.Abs(got-want) > 0.015 {
			t.Errorf("%s：估算闪避率 %.3f 与实测 %.3f 差太多", c.name, got, want)
		}
	}
	b := New(rnd(1))
	a := &Fighter{Slot: 0, Level: 100, HP: 9999, MaxHP: 9999, Atk: 100, Def: 100, Quick: 100, Player: true, Weapon: -1}
	d := &Fighter{Slot: 10, Level: 100, HP: 9999, MaxHP: 9999, Atk: 100, Def: 100, Quick: 400, Player: true, Weapon: -1}
	b.Add(a)
	b.Add(d)
	d.SetStatus(StSleep, 3)
	if p := b.DodgeChance(a, d, 30); p != 0 {
		t.Errorf("睡着的闪不开：%v", p)
	}
}
