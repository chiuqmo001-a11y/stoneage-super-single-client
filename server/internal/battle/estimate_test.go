package battle

import (
	"math"
	"reflect"
	"testing"
)

// ExpectedDamage 要和真实伤害（damage，BATTLE_DamageCalc）的均值对得上，而且不耗随机数、不改战斗者。
func TestExpectedDamageMatchesMean(t *testing.T) {
	type tc struct {
		name         string
		atk, def     int
		atkAt, defAt [4]int
		defEnemy     bool // 守方是敌人（非玩家非宠物）：防御有随机加成
		atkOther     int
		defOther     int
	}
	cases := []tc{
		{name: "攻远大于防", atk: 1200, def: 300},
		{name: "攻略大于防（落在 1~8/7 区间）", atk: 1000, def: 900},
		{name: "攻小于防", atk: 300, def: 900},
		{name: "相克（火打风）", atk: 900, def: 200, atkAt: [4]int{0, 0, 100, 0}, defAt: [4]int{0, 0, 0, 100}},
		{name: "被克（水打火）", atk: 900, def: 200, atkAt: [4]int{0, 100, 0, 0}, defAt: [4]int{0, 0, 100, 0}},
		{name: "守方是敌人", atk: 900, def: 300, defEnemy: true},
		{name: "额外伤害与减伤", atk: 900, def: 300, atkOther: 60, defOther: 20},
	}
	for _, c := range cases {
		b := New(rnd(5))
		a := &Fighter{Slot: 0, Level: 100, HP: 9999, MaxHP: 9999, Atk: c.atk, Def: 10, Quick: 100, Player: true, Weapon: -1, Attr: c.atkAt, OtherDmg: c.atkOther}
		d := &Fighter{Slot: 10, Level: 100, HP: 9999, MaxHP: 9999, Atk: 10, Def: c.def, Quick: 100, Player: !c.defEnemy, Weapon: -1, Attr: c.defAt, OtherDef: c.defOther}
		b.Add(a)
		b.Add(d)
		a.FixAtk, d.FixDef = a.Atk, d.Def
		sum, n := 0.0, 20000
		for i := 0; i < n; i++ {
			sum += float64(b.damage(a, d))
		}
		mean := sum / float64(n)
		got := b.ExpectedDamage(a, d)
		if math.Abs(float64(got)-mean) > 0.03*mean+2 {
			t.Errorf("%s：估算 %d 与真实均值 %.1f 差太多", c.name, got, mean)
		}
		if c.name == "攻远大于防" && got < 500 {
			t.Errorf("%s：估算应是个正经的大数：%d", c.name, got)
		}
	}
}

func TestExpectedDamageIsReadOnly(t *testing.T) {
	b1, b2 := New(rnd(9)), New(rnd(9))
	for _, b := range []*Battle{b1, b2} {
		b.Add(&Fighter{Slot: 0, Level: 100, HP: 5000, MaxHP: 5000, Atk: 800, Def: 100, Quick: 100, Player: true, Weapon: -1})
		b.Add(&Fighter{Slot: 10, Level: 100, HP: 5000, MaxHP: 5000, Atk: 100, Def: 400, Quick: 100, Weapon: -1})
	}
	before := *b1.F[0]
	for i := 0; i < 50; i++ {
		b1.ExpectedDamage(b1.F[0], b1.F[10])
	}
	if !reflect.DeepEqual(*b1.F[0], before) {
		t.Errorf("估算改了战斗者")
	}
	if b1.rand(0, 1e9) != b2.rand(0, 1e9) {
		t.Errorf("估算耗了随机数")
	}
}
