package battle

import "math"

// ExpectedDamage 是 a 普通打 d 一下大约会掉多少血，只给电脑队伍挑「这回合能打倒谁」估算用（world/vsteam.go）：
// 不参与结算、不改任何公式，也不消耗随机数。算法照 damage（BATTLE_DamageCalc）：随机项取平均值，
// 不算会心、闪避、防御格挡、合击与技能倍率，所以是个偏保守的估计。
func (b *Battle) ExpectedDamage(a, d *Fighter) int {
	return b.ExpectedDamageWhatIf(a, d, b.fieldAttr, b.fieldPow, false, false)
}

// ExpectedDamageWhatIf 同 ExpectedDamage，但可以假设「战场属性是 attr（1 地 2 水 3 火 4 风，0 无）、强度 pow」，
// 以及攻方 / 守方的属性反转标记各自翻一下（flipA / flipD）。电脑队伍用它估算「放属性精灵 / 属性反转值不值」（world/vsbrain.go），
// 不改任何战场状态、不消耗随机数；两个 flip 与战场属性都不变时和 ExpectedDamage 完全一样。
func (b *Battle) ExpectedDamageWhatIf(a, d *Fighter, attr, pow int, flipA, flipD bool) int {
	attack := a.rideAtk()
	defense := d.rideDef() * 0.70
	if d.magStatus == magSuperWall { // 铁壁：防御 +(n + rand%20)%，随机项取平均 9.5
		defense += defense * (float64(d.magN) + 9.5) / 100
	}
	if d.Enemy() {
		defense += (defense*4.5 + 2) / 100
	}
	if a.Enemy() {
		attack += (attack*4.5 + 2) / 100
	}
	if d.status[StStone] > 0 {
		defense *= 2
	}
	if a.NeglectGuard > 1 {
		defense *= 1 - float64(a.NeglectGuard)/100
	}
	var dmg int
	switch {
	case defense <= attack && attack < defense*8.0/7.0:
		dmg = int(attack / 32)
	case defense > attack:
		dmg = 0
	default:
		dmg = int((attack - defense) * 2.0)
	}
	aa, da := a.attrsFlip(flipA), d.attrsFlip(flipD)
	dmg = attrAdjust(aa, da, dmg)
	dmg = int(float64(dmg) * fieldPowerOf(attr, pow, aa) / fieldPowerOf(attr, pow, da))
	if a.OtherDmg != 0 || d.OtherDef != 0 {
		dmg = max(0, dmg+int(float64(a.OtherDmg)*0.65)-int(float64(d.OtherDef)*0.65))
	}
	return dmg * DamageCalcRate / 100
}

// attrsFlip 是 attrs()，flip 为真时把属性反转的标记再翻一下（只用于估算）。
func (f *Fighter) attrsFlip(flip bool) [4]int {
	a := f.Attr
	if f.reversed != flip {
		a[0], a[2], a[1], a[3] = a[2], a[0], a[3], a[1]
	}
	return a
}

// FieldAttr 是现在的战场属性：1 地 2 水 3 火 4 风（0 无）、强度、剩下的回合（只读，电脑队伍判断要不要换战场属性）。
func (b *Battle) FieldAttr() (attr, pow, turns int) { return b.fieldAttr, b.fieldPow, b.fieldTurns }

// Reversed：这个人现在是不是属性反转中（彩虹 / 极光的精灵，只读）。
func (f *Fighter) Reversed() bool { return f.reversed }

// DodgeChance 是 d 闪开 a 一次普通攻击的机率（0..1），照 duck 的公式取期望：不消耗随机数。
// mod 是攻方技能的闪避加成（一击必杀的「回避」）；d 本回合没在防御（下指令前看不到），所以不计防御；
// 防御中 / 不能动的人闪不开，这里按 d 现在的异常状态算（睡 / 麻 / 石 / 魔障 = 0）。
// 没算的（调用处攻方都是宠物，没有这些）：弓的 +20、d 本回合的不防守加成（duckMod）、攻方装备的命中（HitRight）；酒醉的攻方取 RAND(20,30) 的均值 25。
func (b *Battle) DodgeChance(a, d *Fighter, mod int) float64 {
	if !d.canMove() {
		return 0
	}
	at, df := float64(a.Quick+a.dexBonus()), d.defQuick()+float64(d.dexBonus())
	luck := 0.0
	if d.Player {
		luck = float64(d.Luck)
	}
	switch {
	case a.Enemy() && d.Pet:
		at *= 0.8
	case !a.Enemy() && d.Pet:
		df *= 0.8
	case !a.Player && d.Player:
		at *= 0.6
	case a.Player && !d.Player:
		df *= 0.6
	}
	big, small, wari := df, at, 1.0
	if at > df {
		big, small = at, df
		if big <= 0 {
			wari = 0
		} else {
			wari = small / big
		}
	}
	per := math.Sqrt(math.Max(0, (big-small)/kawashiPara))*wari + luck + float64(mod)
	if a.status[StDrunk] > 0 {
		per += 25 // 酒醉的攻方：RAND(20, 30)
	}
	per += float64(d.Avoid)
	per = math.Min(per, duckMaxRate)
	if per <= 0 {
		per = 0.01
	}
	p := per / 100
	if d.skillDuck > 0 { // 闪避术：RAND(0,99) ≤ 机率 先判，没闪开再走上面的
		pd := float64(d.duckP+1) / 100
		p = pd + (1-pd)*p
	}
	return math.Min(p, 1)
}
