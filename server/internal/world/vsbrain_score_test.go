package world

import (
	"math"
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/data"
)

// 宠物技能打分（vsPetScore）的单元测试：纯函数，不开世界、不开战斗。每条考虑一个「选它」的局面、一个「不选它」的局面。

// 几个技能（照 gamedata/battle/petskill2.txt 的函数名与参数）。
var vsSkills = map[string]*data.Skill{
	"攻击":   {ID: 1, Name: "攻击", Func: "PETSKILL_NormalAttack"},
	"防御":   {ID: 2, Name: "防御", Func: "PETSKILL_NormalGuard"},
	"破防":   {ID: 3, Name: "破除防御", Func: "PETSKILL_GuardBreak"},
	"连击":   {ID: 10, Name: "连续攻击", Func: "PETSKILL_ContinuationAttack", Option: "2"},
	"三段":   {ID: 11, Name: "三段攻击", Func: "PETSKILL_ContinuationAttack", Option: "3"},
	"忠犬":   {ID: 20, Name: "忠犬", Func: "PETSKILL_Guardian", Option: "攻%-20  COM:攻击"},
	"突击":   {ID: 30, Name: "突击", Func: "PETSKILL_ChargeAttack", Option: "2 攻%+90"},
	"一击必杀": {ID: 40, Name: "一击必杀", Func: "PETSKILL_Mighty", Option: "倍2 回避30"},
	"背水":   {ID: 51, Name: "背水之战其之２", Func: "PETSKILL_PowerBalance", Option: "攻%+45 防%-55"},
	"毒":    {ID: 60, Name: "毒攻击", Func: "PETSKILL_StatusChange", Option: "毒 turn 3 攻%-30"},
	"催眠":   {ID: 110, Name: "催眠攻击", Func: "PETSKILL_StatusChange", Option: "眠 turn 3 攻%-30"},
	"石化":   {ID: 80, Name: "石化攻击", Func: "PETSKILL_StatusChange", Option: "石 turn 3 攻%-30"},
	"地球一周": {ID: 120, Name: "地球一周", Func: "PETSKILL_EarthRound", Option: "攻%+90"},
	"不防守":  {ID: 150, Name: "不防守战法", Func: "PETSKILL_NoGuard", Option: "回避%+30 反击%+50 会心%+20"},
	"落马":   {ID: 210, Name: "落马术", Func: "PETSKILL_FallGround", Option: "攻%-30"},
	"浴血":   {ID: 623, Name: "浴血狂袭", Func: "PETSKILL_DamageToHp2", Option: "50"},
	"嗜血":   {ID: 503, Name: "嗜血技", Func: "PETSKILL_DamageToHp", Option: "30|50"},
	"狂暴":   {ID: 541, Name: "狂暴攻击", Func: "PETSKILL_WildViolentAttack", Option: "攻%+100 防%-35 回避30"},
	"疾速":   {ID: 542, Name: "疾速攻击", Func: "PETSKILL_SpeedyAttack", Option: "防%-30 敏%+30"},
	"水灵滋润": {ID: 602, Name: "水灵滋润", Func: "PETSKILL_SetMagicPet", Option: "3|300|HP"},
	"采光":   {ID: 609, Name: "采光术", Func: "PETSKILL_Lighttakeed", Option: "ABSROB"},
	"破镜":   {ID: 610, Name: "破镜重圆", Func: "PETSKILL_Lighttakeed", Option: "REFLEC"},
	"穿透":   {ID: 611, Name: "穿透术", Func: "PETSKILL_Lighttakeed", Option: "VANISH"},
	"撕裂":   {ID: 615, Name: "撕裂伤口1", Func: "PETSKILL_BattleTearDamage", Option: "20"},
	"回旋":   {ID: 619, Name: "回旋攻击", Func: "PETSKILL_Gyrate", Option: "攻%-50"},
}

// vsFlatDmg 是不看攻击力倍率的线性伤害（攻击力 ×k，伤害 ×k）；vsSuperDmg 是对高防目标的超线性伤害（伤害 ∝ 攻击力的平方）。
func vsFlatDmg(base int) func(int) int {
	return func(pct int) int { return base * pct / 100 }
}
func vsSuperDmg(base int) func(int) int {
	return func(pct int) int { return int(float64(base) * math.Pow(float64(pct)/100, 2)) }
}

// vsTestUnit 是一个普通的对面单位：血 1000、闪避 15%、不太会防御。
func vsTestUnit(slot int, dmg func(int) int) vsUnit {
	return vsUnit{Slot: slot, Human: false, HP: 1000, MaxHP: 1000, Dodge: 0.15, GuardP: vsGuardBase, Row: slot / 5, Out: 120, Poison: 40,
		Dmg: dmg, StatusPct: func(int) float64 { return 50 }}
}

// vsTestCtx 是一个平常的局面：我 1000 / 1000 血，没被集火，主人没事，对面一个单位（集火目标）。
func vsTestCtx(foes ...vsUnit) *vsPetCtx {
	if len(foes) == 0 {
		foes = []vsUnit{vsTestUnit(15, vsFlatDmg(100))}
	}
	return &vsPetCtx{HP: 1000, MaxHP: 1000, HitP: vsHitFresh, Incoming: func(def int) float64 { return 100 * (200 - float64(def)) / 100 },
		OwnerAlive: true, OwnerHP: 1000, OwnerMaxHP: 1000, OwnerHitP: vsHitFresh, OwnerInc: 100, AllyMiss: []float64{0, 0, 0},
		Enemies: foes, Focus: 0, Strip: 0.35 * float64(foes[0].Dmg(100)), ShieldVal: 90}
}

// vsBest 是在「普通攻击 + names 里的技能」里挑分最高的（不加随机扰动），回传名字（普通攻击叫「攻击」）与目标位置。
func vsBest(c *vsPetCtx, names ...string) (string, int) {
	best, name, tgt := math.Inf(-1), "攻击", c.Enemies[c.Focus].Slot
	all := append([]string{"攻击"}, names...)
	for _, n := range all {
		sc, ti, ok := vsPetScore(vsSkills[n], c)
		if ok && sc > best {
			best, name, tgt = sc, n, c.Enemies[ti].Slot
		}
	}
	return name, tgt
}

func vsScoreOf(c *vsPetCtx, name string) float64 {
	sc, _, _ := vsPetScore(vsSkills[name], c)
	return sc
}

func TestVsScoreCoopAttack(t *testing.T) {
	// 4 个队友也普攻同一个目标：合击必中、不被反击，普攻是唯一能合击的，用别的技能掉出合击（也隔开队友）
	c := vsTestCtx()
	c.Mates = 4
	for _, n := range []string{"三段", "一击必杀", "背水", "毒", "疾速", "嗜血"} {
		if got, _ := vsBest(c, n); got != "攻击" {
			t.Errorf("队友都在合击时不该选 %s：选了 %s", n, got)
		}
	}
	// 没人合击（Mates = 0）时合击价值没有了，普攻的分和不带加成的单下攻击一样；用一击必杀赌一把的期望高不过 2 倍伤害 × 对面闪避
	c = vsTestCtx()
	c.Mates = 0
	if vsScoreOf(c, "攻击") >= vsScoreOf(vsCoopOf(c, 4), "攻击") {
		t.Errorf("有队友合击的普攻应该比单打值钱")
	}
}

func vsCoopOf(c *vsPetCtx, mates int) *vsPetCtx {
	cp := *c
	cp.Mates = mates
	return &cp
}

func TestVsScoreMultiHit(t *testing.T) {
	// 目标有守（无效 2 次）：三段每一下各用一次，打穿它；普攻只消耗一次、还白打
	u := vsTestUnit(15, vsFlatDmg(100))
	u.Vanish = 2
	c := vsTestCtx(u)
	c.Mates = 1
	if got, _ := vsBest(c, "三段", "连击"); got != "三段" {
		t.Errorf("对面有守 2 次：该用三段打穿，选了 %s", got)
	}
	// 镜：普攻会被全额反射，三段每一下只反射 1/3
	u = vsTestUnit(15, vsFlatDmg(100))
	u.Reflect = 1
	c = vsTestCtx(u)
	c.Mates = 0
	if got, _ := vsBest(c, "三段"); got != "三段" {
		t.Errorf("对面有镜：普攻会被全额反射，该用三段，选了 %s", got)
	}
	// 光：普攻会把伤害变成对方回血
	u = vsTestUnit(15, vsFlatDmg(100))
	u.Absorb = 1
	c = vsTestCtx(u)
	c.Mates = 0
	if got, _ := vsBest(c, "三段"); got != "三段" {
		t.Errorf("对面有光：该用三段，选了 %s", got)
	}
	// 没有光镜守：多段并不增伤，不该比普攻高（也没有合击）
	c = vsTestCtx()
	c.Mates = 0
	if vsScoreOf(c, "三段") > vsScoreOf(c, "攻击")+1e-9 {
		t.Errorf("对面没有光镜守：三段不该比普攻高：%v > %v", vsScoreOf(c, "三段"), vsScoreOf(c, "攻击"))
	}
	c.Mates = 3
	if got, _ := vsBest(c, "三段", "连击"); got != "攻击" {
		t.Errorf("没有光镜守又有队友合击：该普攻，选了 %s", got)
	}
}

func TestVsScoreLightTake(t *testing.T) {
	cases := []struct {
		shield string
		want   string
	}{{"reflect", "破镜"}, {"absorb", "采光"}, {"vanish", "穿透"}}
	for _, k := range cases {
		u := vsTestUnit(15, vsFlatDmg(100))
		switch k.shield {
		case "reflect":
			u.Reflect = 1
		case "absorb":
			u.Absorb = 1
		case "vanish":
			u.Vanish = 2
		}
		c := vsTestCtx(u)
		c.Mates = 0
		if got, _ := vsBest(c, "采光", "破镜", "穿透"); got != k.want {
			t.Errorf("对面是 %s：该用 %s，选了 %s", k.shield, k.want, got)
		}
	}
	// 对面没有任何光镜守：三个都不选
	c := vsTestCtx()
	c.Mates = 0
	if got, _ := vsBest(c, "采光", "破镜", "穿透"); got != "攻击" {
		t.Errorf("对面没有光镜守：不该用采光 / 破镜 / 穿透，选了 %s", got)
	}
}

func TestVsScoreMighty(t *testing.T) {
	// 睡着、石化、麻痹的目标闪不开：一击必杀 ×2 必中
	for _, st := range []int{battle.StSleep, battle.StStone, battle.StParalysis} {
		u := vsTestUnit(15, vsFlatDmg(100))
		u.Dodge, u.Status = 0, st
		c := vsTestCtx(u)
		c.Mates = 0
		if got, _ := vsBest(c, "一击必杀"); got != "一击必杀" {
			t.Errorf("目标状态 %d 闪不开：该用一击必杀，选了 %s", st, got)
		}
	}
	// 防御中的目标闪不开
	u := vsTestUnit(15, vsFlatDmg(100))
	u.GuardP = 0.9
	c := vsTestCtx(u)
	c.Mates = 0
	if vsScoreOf(c, "一击必杀") <= vsScoreOf(c, "攻击") {
		t.Errorf("目标多半在防御：一击必杀该比普攻高")
	}
	// 人物的控场这回合先手控住它
	u = vsTestUnit(15, vsFlatDmg(100))
	u.Ctl = 0.9
	c = vsTestCtx(u)
	c.Mates = 0
	if got, _ := vsBest(c, "一击必杀"); got != "一击必杀" {
		t.Errorf("控场先手控住目标：该用一击必杀，选了 %s", got)
	}
	// 目标能闪（闪避 35%）、队友在合击：不用
	u = vsTestUnit(15, vsFlatDmg(100))
	u.Dodge = 0.35
	c = vsTestCtx(u)
	c.Mates = 3
	if got, _ := vsBest(c, "一击必杀"); got != "攻击" {
		t.Errorf("目标能闪又有合击：不该用一击必杀，选了 %s", got)
	}
}

func TestVsScorePowerBalance(t *testing.T) {
	// 对高防目标，攻击力 +45% 让伤害超线性增长；上回合没被打（HitP 低），降防的代价小：背水
	u := vsTestUnit(15, vsSuperDmg(100))
	c := vsTestCtx(u)
	c.Mates = 0
	c.HitP = vsHitFresh
	if got, _ := vsBest(c, "背水"); got != "背水" {
		t.Errorf("没被集火：该用背水，选了 %s", got)
	}
	// 正被集火：降防从回合开始就生效，挨的每一下都变痛（对方打手一下 400）
	c = vsTestCtx(u)
	c.Mates = 0
	c.HitP = vsHitAfterHit
	c.Incoming = func(def int) float64 { return 400 * (200 - float64(def)) / 100 }
	if got, _ := vsBest(c, "背水"); got == "背水" {
		t.Errorf("正被集火：不该用背水")
	}
	// 有队友合击时不用（背水掉出合击）
	c = vsTestCtx()
	c.Mates = 3
	if got, _ := vsBest(c, "背水"); got == "背水" {
		t.Errorf("队友在合击：不该用背水")
	}
}

func TestVsScoreGuardBreak(t *testing.T) {
	u := vsTestUnit(15, vsFlatDmg(100))
	u.GuardP = vsGuardGuess // 上回合防御过
	c := vsTestCtx(u)
	c.Mates = 0
	if got, _ := vsBest(c, "破防"); got != "破防" {
		t.Errorf("目标上回合在防御：该用破除防御，选了 %s", got)
	}
	c = vsTestCtx() // 平时不防御：整下判 Miss
	c.Mates = 0
	if got, _ := vsBest(c, "破防"); got == "破防" {
		t.Errorf("目标不防御：破除防御打不出伤害，不该用")
	}
}

func TestVsScoreFallGround(t *testing.T) {
	rider := vsTestUnit(15, vsFlatDmg(100))
	rider.Human, rider.Healer, rider.Riding, rider.RideHP, rider.RideMiss = true, true, true, 3000, 0
	rider.RideVal = 2500 // 骑宠给奶妈的价值很大
	c := vsTestCtx(vsTestUnit(16, vsFlatDmg(100)), rider)
	c.Focus = 0
	c.Mates = 0
	got, tgt := vsBest(c, "落马")
	if got != "落马" || tgt != 15 {
		t.Errorf("对面奶妈骑着贡献大的骑宠：该用落马术打 15 号，选了 %s 打 %d", got, tgt)
	}
	// 骑着但骑宠贡献小（RideVal 小）：成功率一半、自己打七折，不划算
	rider.RideVal = 60
	c = vsTestCtx(vsTestUnit(16, vsFlatDmg(100)), rider)
	c.Mates = 2
	if got, _ := vsBest(c, "落马"); got == "落马" {
		t.Errorf("骑宠贡献小：不该见骑就用落马术")
	}
	// 没人骑着：这个技能没有分
	c = vsTestCtx()
	if _, _, ok := vsPetScore(vsSkills["落马"], c); ok {
		t.Errorf("没人骑着：落马术不该有分")
	}
	// 目标有光镜守：落马要「打中且没被光镜守吃掉」才成立，不加骑宠价值
	rider.RideVal, rider.Vanish = 2500, 2
	c = vsTestCtx(rider)
	c.Mates = 0
	if got, _ := vsBest(c, "落马"); got == "落马" {
		t.Errorf("目标有守：落马打不下来，不该用")
	}
}

func TestVsScoreGuardian(t *testing.T) {
	c := vsTestCtx()
	c.Mates = 0
	c.OwnerHealer, c.OwnerHitP, c.OwnerHP, c.OwnerInc = true, vsHitAfterHit, 200, 250 // 奶妈正被集火、血少
	if got, _ := vsBest(c, "忠犬"); got != "忠犬" {
		t.Errorf("主人是奶妈、被集火、血危险：该用忠犬，选了 %s", got)
	}
	c.GuardTaken = true // 同一回合全队只要一只
	if _, _, ok := vsPetScore(vsSkills["忠犬"], c); ok {
		t.Errorf("这回合已经有宠物选了忠犬：不该再选")
	}
	c = vsTestCtx() // 主人没事、没被集火
	c.Mates = 2
	if got, _ := vsBest(c, "忠犬"); got == "忠犬" {
		t.Errorf("主人没事：不该用忠犬")
	}
	c = vsTestCtx()
	c.OwnerAlive = false
	if _, _, ok := vsPetScore(vsSkills["忠犬"], c); ok {
		t.Errorf("主人倒了：忠犬没有可守的人")
	}
}

func TestVsScoreDrain(t *testing.T) {
	c := vsTestCtx()
	c.Mates = 0
	c.HP = 350 // 自己血不满
	c.HitP = vsHitFresh
	if got, _ := vsBest(c, "嗜血"); got != "嗜血" {
		t.Errorf("自己只剩三成半血：该用嗜血，选了 %s", got)
	}
	if got, _ := vsBest(c, "浴血"); got != "浴血" {
		t.Errorf("自己只剩三成半血：该用浴血狂袭（攻 ×1.2、吸血 50%%），选了 %s", got)
	}
	c = vsTestCtx() // 满血：吸回来的血没处放，和普攻一样还掉出合击
	c.Mates = 0
	if vsScoreOf(c, "嗜血") > vsScoreOf(c, "攻击")+1e-9 {
		t.Errorf("满血：嗜血不该比普攻高")
	}
}

func TestVsScoreEarthRoundAndGuard(t *testing.T) {
	// 自己正被集火、一下就倒：躲一回合（地球一周）或防御
	c := vsTestCtx()
	c.Mates = 0
	c.HP, c.HitP = 150, vsHitAfterHit
	c.Incoming = func(def int) float64 { return 300 * (200 - float64(def)) / 100 }
	if got, _ := vsBest(c, "地球一周", "防御", "不防守"); got == "攻击" {
		t.Errorf("被集火、一下就倒：该躲或防，选了普攻")
	}
	// 没被集火：不躲不防
	c = vsTestCtx()
	c.Mates = 0
	if got, _ := vsBest(c, "地球一周", "防御", "不防守"); got != "攻击" {
		t.Errorf("没被集火：该普攻，选了 %s", got)
	}
	// 被集火但血厚、对面打得不痛：不躲
	c = vsTestCtx()
	c.Mates = 2
	c.HitP = vsHitAfterHit
	if got, _ := vsBest(c, "地球一周", "防御", "不防守"); got != "攻击" {
		t.Errorf("被集火但不危险、有队友合击：该普攻，选了 %s", got)
	}
}

func TestVsScoreStatus(t *testing.T) {
	// 对方关键输出没有任何异常：对它放石化 / 催眠（不是集火目标）
	key := vsTestUnit(16, vsFlatDmg(100))
	key.Human, key.Key, key.Out = true, true, 400
	foc := vsTestUnit(15, vsFlatDmg(100))
	c := vsTestCtx(foc, key)
	c.Mates = 0
	got, tgt := vsBest(c, "石化", "催眠", "毒")
	if got == "攻击" || tgt != 16 {
		t.Errorf("对方关键输出没有异常：该对它放异常攻击，选了 %s 打 %d", got, tgt)
	}
	// 它已经有异常：附加不上，不选
	key.Status = battle.StConfusion
	foc.Status = battle.StPoison
	c = vsTestCtx(foc, key)
	c.Mates = 0
	if got, _ := vsBest(c, "石化", "催眠", "毒"); got != "攻击" {
		t.Errorf("目标已有异常：不该选异常攻击，选了 %s", got)
	}
	// 对正在集火的目标上催眠：全队下一下就把它打醒，价值打折
	foc2 := vsTestUnit(15, vsFlatDmg(100))
	foc2.Human, foc2.Out = true, 400
	c = vsTestCtx(foc2)
	c.Mates = 3
	if got, _ := vsBest(c, "催眠"); got != "攻击" {
		t.Errorf("集火目标 + 合击：不该催眠它，选了 %s", got)
	}
}

func TestVsScoreHeal(t *testing.T) {
	c := vsTestCtx()
	c.Mates = 0
	c.AllyMiss = []float64{500, 450, 400, 0, 350} // 我方多人血少
	if got, _ := vsBest(c, "水灵滋润"); got != "水灵滋润" {
		t.Errorf("我方多人缺血：该用水灵滋润，选了 %s", got)
	}
	c.AllyMiss = []float64{0, 40, 0, 20, 0}
	if got, _ := vsBest(c, "水灵滋润"); got == "水灵滋润" {
		t.Errorf("我方没人缺血：不该用水灵滋润")
	}
}

func TestVsScoreTearAndGyrate(t *testing.T) {
	// 撕裂伤口：目标残血时加上缺的血；满血整下无伤害
	hurt := vsTestUnit(15, vsFlatDmg(100))
	hurt.HP = 200
	c := vsTestCtx(hurt)
	c.Mates = 0
	if got, _ := vsBest(c, "撕裂"); got != "撕裂" {
		t.Errorf("目标只剩两成血：该用撕裂伤口，选了 %s", got)
	}
	c = vsTestCtx()
	c.Mates = 0
	if got, _ := vsBest(c, "撕裂"); got == "撕裂" {
		t.Errorf("目标满血：撕裂整下无伤害，不该用")
	}
	// 回旋：一排站着多个残血
	row := []vsUnit{vsTestUnit(15, vsFlatDmg(100)), vsTestUnit(16, vsFlatDmg(100)), vsTestUnit(17, vsFlatDmg(100)), vsTestUnit(18, vsFlatDmg(100))}
	for i := range row {
		row[i].HP = 55
	}
	c = vsTestCtx(row...)
	c.Mates = 0
	if got, _ := vsBest(c, "回旋"); got != "回旋" {
		t.Errorf("一排 4 个残血：该用回旋，选了 %s", got)
	}
	healthy := []vsUnit{vsTestUnit(15, vsFlatDmg(100))}
	c = vsTestCtx(healthy...)
	c.Mates = 2
	if got, _ := vsBest(c, "回旋"); got == "回旋" {
		t.Errorf("只有一个健康的目标 + 合击：不该用回旋")
	}
}

func TestVsScoreChargeRarelyUsed(t *testing.T) {
	// 突击释放时目标随机、又锁两回合，打折后常见局面下都选不上
	for _, mates := range []int{0, 1, 3} {
		c := vsTestCtx(vsTestUnit(15, vsFlatDmg(100)), vsTestUnit(16, vsFlatDmg(100)))
		c.Mates = mates
		if got, _ := vsBest(c, "突击"); got == "突击" {
			t.Errorf("Mates=%d：不该选突击", mates)
		}
	}
}

func TestVsScoreWildAndSpeedy(t *testing.T) {
	// 狂暴：攻击力 ×2，对高防目标超线性；没被集火时值得
	u := vsTestUnit(15, vsSuperDmg(100))
	c := vsTestCtx(u)
	c.Mates = 0
	if got, _ := vsBest(c, "狂暴"); got != "狂暴" {
		t.Errorf("高防目标、没被集火：该用狂暴，选了 %s", got)
	}
	// 狂暴对光镜守：每一下各用一次（6~7 下），伤害被光镜守吃掉的只是一小份
	u2 := vsTestUnit(15, vsFlatDmg(100))
	u2.Reflect = 1
	c = vsTestCtx(u2)
	c.Mates = 0
	if got, _ := vsBest(c, "狂暴"); got != "狂暴" {
		t.Errorf("对面有镜：狂暴多段不怕反射，选了 %s", got)
	}
	// 有合击时不用
	c = vsTestCtx()
	c.Mates = 4
	if got, _ := vsBest(c, "狂暴", "疾速"); got != "攻击" {
		t.Errorf("队友合击：该普攻，选了 %s", got)
	}
}

// 打分的输出不依赖遍历顺序（同一份输入同一个结果）。
func TestVsScoreDeterministic(t *testing.T) {
	c := vsTestCtx(vsTestUnit(15, vsFlatDmg(100)), vsTestUnit(16, vsFlatDmg(80)), vsTestUnit(17, vsFlatDmg(60)))
	c.Mates = 1
	for _, n := range []string{"回旋", "毒", "三段", "落马", "水灵滋润"} {
		a, ta, _ := vsPetScore(vsSkills[n], c)
		for i := 0; i < 20; i++ {
			b, tb, _ := vsPetScore(vsSkills[n], c)
			if a != b || ta != tb {
				t.Fatalf("%s 打分不稳定", n)
			}
		}
	}
}
