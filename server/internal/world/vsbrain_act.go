package world

import (
	"math"
	"strings"

	"sa/server/internal/battle"
	"sa/server/internal/data"
)

// 对手脑子的落地：把战斗里看得见的局面整理成 vsbrain.go 的打分要的输入，再把结果变成指令。接进 fillCloneCommands（cloneai.go）。

// vsView 是估算用的「回合初视图」：Fighter 的 Atk / Def / Quick 在回合结算后还留着上回合技能的临时加减（背水、狂暴、疾速、忠犬……），
// 下回合才在 Resolve 开头重置；脑子出招时要估的是「基本值 + 本回合确定会有的修正」，所以复制一份、按 Resolve 开头同样的规矩重置
// （基本值；虚弱 ×0.8；酒醉敏捷减半）。只读：不改原 Fighter。
func vsViewInto(f, dst *battle.Fighter) *battle.Fighter {
	*dst = *f
	if f.FixAtk != 0 || f.FixDef != 0 || f.FixQuick != 0 { // 还没进战斗的（备用宠）没有基本值记录，现在的值就是基本值
		dst.Atk, dst.Def, dst.Quick = f.FixAtk, f.FixDef, f.FixQuick
	}
	switch f.Status() {
	case battle.StWeaken:
		dst.Atk, dst.Def, dst.Quick = dst.Atk*8/10, dst.Def*8/10, dst.Quick*8/10
	case battle.StDrunk:
		dst.Quick /= 2
	}
	return dst
}

func vsView(f *battle.Fighter) *battle.Fighter {
	var cp battle.Fighter
	return vsViewInto(f, &cp)
}

// vsED 是 a 普攻 d 一下的预期伤害，两边都用回合初视图（栈上副本，零堆分配）。
func vsED(b *battle.Battle, a, d *battle.Fighter) int {
	var va, vd battle.Fighter
	return b.ExpectedDamage(vsViewInto(a, &va), vsViewInto(d, &vd))
}

// brainOf 是成员 m 的脑子：只有对手队伍的成员（vsFoe）有，按他站的边取；陪打队友永远是零值。
func (r *battleRoom) brainOf(m *entity) vsBrain {
	if m == nil || !m.vsFoe || m.fight == nil {
		return vsBrain{}
	}
	return r.vsBrain[m.fight.slot/battle.SideOffset]
}

// vsPlainFill：纯普攻对照脑子（vsBrain.Plain）：人和宠都只普通攻击集火目标，能合击就合击。
func (w *World) vsPlainFill(room *battleRoom, ft *fight, focus int) {
	b := room.b
	if me := b.F[ft.slot]; me != nil && me.Alive() && ft.cmd == nil {
		ft.cmd = &battle.Command{Kind: battle.Attack, Target: focus}
	}
	if pf := b.F[ft.slot+5]; ft.pet >= 0 && pf != nil && pf.Alive() && ft.petCmd == nil {
		ft.petCmd = &battle.Command{Kind: battle.Attack, Target: focus}
	}
}

// vsAlive 是 side 这一边还站着的战斗者。
func vsAlive(b *battle.Battle, side int) []*battle.Fighter {
	var out []*battle.Fighter
	for i := side * battle.SideOffset; i < (side+1)*battle.SideOffset; i++ {
		if f := b.F[i]; f != nil && f.Alive() {
			out = append(out, f)
		}
	}
	return out
}

// vsAttackers 是 side 这一边会动手打人的：站着的人物（奶妈不算，它去治疗）与宠物。
func (w *World) vsAttackers(room *battleRoom, side int) []*battle.Fighter {
	var out []*battle.Fighter
	for _, f := range vsAlive(room.b, side) {
		if f.Player && w.vsIsHealer(room.member(f.Slot)) {
			continue
		}
		out = append(out, f)
	}
	return out
}

func vsMean(b *battle.Battle, a *battle.Fighter, ds []*battle.Fighter) float64 {
	if len(ds) == 0 {
		return 0
	}
	sum := 0
	for _, d := range ds {
		sum += vsED(b, a, d)
	}
	return float64(sum) / float64(len(ds))
}

// vsControlPlan：这一边的控场人物这回合已经决定放的异常精灵，对哪些人有多大机率让他动不了（睡 / 石 / 麻）。
// 控场与宠物谁先动不一定，按先动的机率 0.7 算。要在人物指令都定了之后才调用。
func (w *World) vsControlPlan(room *battleRoom, side int) map[int]float64 {
	out := map[int]float64{}
	b := room.b
	for _, m := range room.members {
		if m.fight == nil || m.fight.slot/battle.SideOffset != side || m.fight.cmd == nil {
			continue
		}
		c := m.fight.cmd
		if c.Kind != battle.Magic || c.Magic == nil || !cloneHostileMagic(c.Magic) {
			continue
		}
		st := magicStatusIndex(c.Magic.Option)
		if st != battle.StSleep && st != battle.StStone && st != battle.StParalysis {
			continue
		}
		caster := b.F[m.fight.slot]
		per := optInt(c.Magic.Option, "成")
		var targets []int
		switch {
		case c.Target >= 0 && c.Target < battle.Slots:
			targets = []int{c.Target}
		case c.Target == 20 || c.Target == 21:
			for i := (c.Target - 20) * battle.SideOffset; i < (c.Target-19)*battle.SideOffset; i++ {
				targets = append(targets, i)
			}
		}
		for _, t := range targets {
			f := b.F[t]
			if f == nil || !f.Alive() || f.Status() != 0 || t/battle.SideOffset == side {
				continue
			}
			p := cloneStatusChance(caster, f, st, per) / 100 * 0.7
			out[t] = 1 - (1-out[t])*(1-p)
		}
	}
	return out
}

// vsPetCtxFor 把宠物 pf（m 的战宠）这回合的局面整理成打分的输入。enemies 是对面站着的人（视觉顺序），focus 是全队集火的目标位置，
// mates 是这回合还有几个己方单位打算普攻同一个目标，ctl 是我方控场这回合先手控住谁（vsControlPlan）。
func (w *World) vsPetCtxFor(room *battleRoom, m *entity, pf *battle.Fighter, side int, enemies []int, focus, mates int, guardTaken bool, ctl map[int]float64) *vsPetCtx {
	b := room.b
	mem := room.memory()
	ours := vsAlive(b, side)
	var enemyAtt []*battle.Fighter // 对面会动手的（打我的预期伤害按它们平均）
	for _, s := range enemies {
		if f := b.F[s]; f != nil && !(f.Player && w.vsIsHealer(room.member(s))) {
			enemyAtt = append(enemyAtt, f)
		}
	}
	incoming := func(f *battle.Fighter) func(int) float64 {
		return func(defPct int) float64 {
			cp := *vsView(f)
			cp.Def = cp.Def * defPct / 100
			sum := 0.0
			for _, a := range enemyAtt {
				sum += float64(b.ExpectedDamage(vsView(a), &cp))
			}
			return sum / float64(max(1, len(enemyAtt)))
		}
	}
	// 对面这回合最可能集火谁：对面也是电脑队伍时，它们的集火规则就是 vsFocusTarget（能被打倒的 → 奶妈 → 血比例最低的人物），
	// 拿它预测一遍；上回合挨过打的再加上（集火有惯性）
	pred := -1
	var mine []int
	for _, sl := range foeOrder(1 - side) {
		if f := b.F[sl]; f != nil && f.Alive() {
			mine = append(mine, sl)
		}
	}
	if len(mine) > 0 {
		pred = w.vsFocusTarget(room, 1-side, mine)
	}
	hitP := func(slot int, healer bool) float64 {
		switch {
		case slot == pred || mem.hits[slot] > 0:
			return vsHitAfterHit
		case room.turn == 0 && healer:
			return 0.4
		case room.turn == 0:
			return vsHitOpening
		case healer:
			return 0.35
		}
		return vsHitFresh
	}
	c := &vsPetCtx{HP: pf.HP, MaxHP: max(1, pf.MaxHP), Incoming: incoming(pf), Mates: mates, GuardTaken: guardTaken}
	c.HitP = hitP(pf.Slot, false)
	ownerSlot := pf.Slot - 5
	if of := b.F[ownerSlot]; of != nil && of.Alive() {
		c.OwnerAlive = true
		c.OwnerHP, c.OwnerMaxHP = of.HP, max(1, of.MaxHP)
		c.OwnerHealer = w.vsIsHealer(m)
		c.OwnerHitP = hitP(ownerSlot, c.OwnerHealer)
		c.OwnerInc = incoming(of)(100)
	}
	for _, f := range ours {
		c.AllyMiss = append(c.AllyMiss, float64(max(0, f.MaxHP-f.HP)))
	}
	// 对面每个人
	c.Focus = 0
	keyOut := -1.0
	keyAt := -1
	for i, s := range enemies {
		f := b.F[s]
		if s == focus {
			c.Focus = i
		}
		healer := f.Player && w.vsIsHealer(room.member(s))
		out := vsMean(b, f, ours)
		if healer {
			out += 350 // 它不动手去治疗，一次恢复大约这么多
		}
		u := vsUnit{Slot: s, Human: f.Player, Healer: healer, HP: f.HP, MaxHP: max(1, f.MaxHP), Absorb: f.Absorb, Reflect: f.Reflect, Vanish: f.Vanish,
			Status: f.Status(), Out: out, Row: s / 5, Ctl: ctl[s]}
		u.Dodge = b.DodgeChance(vsView(pf), vsView(f), 0)
		u.GuardP = vsGuardBase
		if mem.guarded[s] {
			u.GuardP = vsGuardGuess
		}
		if f.Pet { // 主人（真人）倒下的宠物自己随机行动，常常挑到防御
			if of := b.F[s-5]; of != nil && of.HP <= 0 && !of.Escaped && !of.Flown {
				if om := room.member(s - 5); om != nil && !om.isClone {
					u.GuardP = math.Max(u.GuardP, vsRandomGuard)
				}
			}
		}
		sum := f.Base[0] + f.Base[1] + f.Base[2] + f.Base[3]
		u.Poison = math.Max(1, (sum/100-20)/4)
		if f.Ride != nil && !f.Ride.Fell && f.Ride.HP > 0 {
			u.Riding, u.RideHP, u.RideMiss = true, f.Ride.HP, max(0, f.Ride.MaxHP-f.Ride.HP)
			cp := *vsView(f)
			cp.Ride = nil
			u.RideVal = math.Max(0, out-vsMean(b, &cp, ours))*3 + 0.5*float64(f.Ride.HP)
			u.DmgBare = b.ExpectedDamage(vsView(pf), &cp)
		}
		target := f
		u.Dmg = func(pct int) int {
			cp := *vsView(pf)
			cp.Atk = cp.Atk * pct / 100
			return b.ExpectedDamage(&cp, vsView(target))
		}
		u.StatusPct = func(st int) float64 { return cloneStatusChance(pf, target, st, 30) }
		if f.Player && !healer && out > keyOut {
			keyOut, keyAt = out, i
		}
		c.Enemies = append(c.Enemies, u)
	}
	if keyAt >= 0 {
		c.Enemies[keyAt].Key = true
	}
	dn := float64(c.Enemies[c.Focus].Dmg(100))
	if mates >= 1 {
		c.Strip = 0.85 * dn
	} else {
		c.Strip = 0.35 * dn
	}
	c.ShieldVal = c.HitP * c.Incoming(100) * 0.9
	return c
}

// vsPetPick 替宠物 pf 挑这回合的指令：对技能栏里每个技能打分（vsPetScore）、普通攻击也算一项，加 ±5% 的随机扰动，取最高的。
// guardTaken 是这一边这回合有没有宠物已经选了忠犬（选了就改成 true）。
func (w *World) vsPetPick(room *battleRoom, m *entity, pf *battle.Fighter, side int, enemies []int, focus, mates int, guardTaken *bool, ctl map[int]float64) battle.Command {
	if st := room.brainOf(m).Style; st != 0 { // 打法脚本（只有测试代码能设）：有对应的技能就用，打集火目标
		if sk := vsStyleSkill(pf, st); sk != nil {
			return battle.Command{Kind: battle.Attack, Target: focus, Skill: sk}
		}
	}
	c := w.vsPetCtxFor(room, m, pf, side, enemies, focus, mates, *guardTaken, ctl)
	best := math.Inf(-1)
	var bestSk *data.Skill
	bestTgt := c.Focus
	try := func(sk *data.Skill, probe *data.Skill) {
		sc, ti, ok := vsPetScore(probe, c)
		if !ok {
			return
		}
		if sk != nil {
			sc /= vsSkillMargin // 估计都有误差，几个技能里挑最高的容易挑到估高了的；技能要比普攻（合击）高出这一成才选
		}
		sc += math.Abs(sc) * vsNoise * (2*w.rnd.Float64() - 1)
		if sc > best {
			best, bestSk, bestTgt = sc, sk, ti
		}
	}
	try(nil, &data.Skill{Func: "PETSKILL_NormalAttack"}) // 普通攻击永远可选（指令不带技能）
	seen := map[int]bool{}
	for _, sk := range pf.Skills {
		if sk == nil || (sk.Field != 0 && sk.Field != 1) || sk.Func == "PETSKILL_NormalAttack" || seen[sk.ID] {
			continue
		}
		seen[sk.ID] = true
		try(sk, sk)
	}
	if bestSk != nil && bestSk.Func == "PETSKILL_Guardian" {
		*guardTaken = true
	}
	return battle.Command{Kind: battle.Attack, Target: c.Enemies[bestTgt].Slot, Skill: bestSk}
}

// ---------------- 主动换宠 ----------------

// vsMatch 是一只宠物对上对面的「划不划算」：打对面主要目标的预期伤害 Off、对面打手平均打它的预期伤害 Def。
type vsMatch struct{ Off, Def float64 }

func (x vsMatch) ratio() float64 { return x.Off / math.Max(1, x.Def) }

// vsSwapWorth：现在这只吃亏明显（打出去的不到挨回来的 3/4），备用宠明显更合适（比值至少高三成、自己也不吃亏）才换。
// 用的是引擎现成的 ExpectedDamage（属性克制、攻防都在里面），所以「对面的宠克自己」不用另外查表。
func vsSwapWorth(cur, alt vsMatch) bool {
	if cur.Def < 1 && alt.Def < 1 {
		return false
	}
	rc, ra := cur.ratio(), alt.ratio()
	return rc <= 0.75 && ra >= 1.3*rc && ra >= 0.95
}

// vsMatchOf 是宠物 f（可以是还没上场的备用宠）对上 enemies / 集火目标 focus 的 vsMatch。
func vsMatchOf(b *battle.Battle, f *battle.Fighter, focus *battle.Fighter, attackers []*battle.Fighter) vsMatch {
	x := vsMatch{}
	if focus != nil {
		x.Off = float64(vsED(b, f, focus))
	}
	for _, a := range attackers {
		x.Def += float64(vsED(b, a, f))
	}
	x.Def /= float64(max(1, len(attackers)))
	return x
}

// vsSpareSlots 是 m 还能换上的备用宠（宠物栏格位）：没上过场、还有血、不是现在出战的那只。
func (w *World) vsSpareSlots(m *entity, ft *fight) []int {
	var out []int
	if m.cloneMate == nil {
		return nil
	}
	for _, s := range m.cloneMate.spares {
		if s < 0 || s >= PetSlots || s == ft.pet || ft.petUsed[s] {
			continue
		}
		if p := m.pets.Pets[s]; p != nil && p.HP > 0 {
			out = append(out, s)
		}
	}
	return out
}

func (w *World) vsSwapCmd(m *entity, ft *fight, s int) battle.Command {
	ft.swapTo = s
	return battle.Command{Kind: battle.PetSwap, Target: -1, Swap: w.petFighter(m, s, ft.slot+5)}
}

// vsDeadSpare：出战宠倒下了（没被打飞）、这一边又没有站着的奶妈能复活它，换备用宠（脑子的 Swap 才有；被打飞的照旧走 cloneSpareSlot）。
func (w *World) vsDeadSpare(room *battleRoom, m *entity, ft *fight, side int) int {
	b := room.b
	old := b.F[ft.slot+5]
	if old == nil || old.HP > 0 || old.Escaped || old.Flown || ft.pet < 0 {
		return -1
	}
	need := old.MaxHP * 35 / 100
	for _, f := range vsAlive(b, side) {
		if !f.Player {
			continue
		}
		hm := room.member(f.Slot)
		if hm == nil || !w.vsIsHealer(hm) {
			continue
		}
		for s := 0; s < data.EquipSlots; s++ {
			if mg, _ := w.equipMagic(hm, s); mg != nil &&
				(mg.Func == "MAGIC_Ressurect" || mg.Func == "MAGIC_ResAndDef") &&
				optInt(" "+mg.Option, " ") >= need {
				return -1 // 确有装备能把这只宠救到 35% 以上的奶妈，留给她复活
			}
		}
	}
	if s := w.vsSpareSlots(m, ft); len(s) > 0 {
		return s[0]
	}
	return -1
}

// vsActiveSwap 是开场 / 中途看对面的宠克自己就主动换备用宠。限制：每人最多一次、同一回合全队最多 vsSwapPerTurn 人、
// 备用宠要没上过场且有血；调用处已经保证这个人这回合没有要救人、补血、解控（它们在优先级里排在前面）。
func (w *World) vsActiveSwap(room *battleRoom, m *entity, ft *fight, side, focus int, enemies []int) (battle.Command, bool) {
	b := room.b
	mem := room.memory()
	if mem.swapped[ft.slot] || mem.swapN[side] >= vsSwapPerTurn || ft.pet < 0 || focus < 0 {
		return battle.Command{}, false
	}
	cur := b.F[ft.slot+5]
	if cur == nil || !cur.Alive() {
		return battle.Command{}, false
	}
	var attackers []*battle.Fighter
	for _, s := range enemies {
		if f := b.F[s]; f != nil && !(f.Player && w.vsIsHealer(room.member(s))) {
			attackers = append(attackers, f)
		}
	}
	tgt := b.F[focus]
	curM := vsMatchOf(b, cur, tgt, attackers)
	bestS, bestM := -1, curM
	for _, s := range w.vsSpareSlots(m, ft) {
		alt := w.petFighter(m, s, ft.slot+5)
		if am := vsMatchOf(b, alt, tgt, attackers); bestS < 0 || am.ratio() > bestM.ratio() {
			bestS, bestM = s, am
		}
	}
	if bestS < 0 || !vsSwapWorth(curM, bestM) {
		return battle.Command{}, false
	}
	mem.swapped[ft.slot] = true
	mem.swapN[side]++
	return w.vsSwapCmd(m, ft, bestS), true
}

// ---------------- 人物的辅助精灵 ----------------

// vsSpell 是装备上的一个咒术与要的气。
type vsSpell struct {
	mag *data.Magic
	mp  int
}

// vsMPReserve 是放辅助精灵（守镜光、属性精灵、属性反转）之后至少要剩的气。
const vsMPReserve = 60

// vsSpells 是 m 身上装备带的、现在放得起的 Func 为 fn 的咒术（同一个咒术只列一次）。
func (w *World) vsSpells(m *entity, me *battle.Fighter, fn string) []vsSpell {
	var out []vsSpell
	for eq := 0; eq < data.EquipSlots; eq++ {
		mag, mp := w.equipMagic(m, eq)
		if mag == nil || mag.Field == 2 || mp+vsMPReserve > me.MP || mag.Func != fn {
			continue // 放完要留够气：奶妈的恢复与复活每次 30~50 气，补气一场最多 5 次，辅助精灵不能把气花光
		}
		dup := false
		for _, x := range out {
			dup = dup || x.mag.ID == mag.ID
		}
		if !dup {
			out = append(out, vsSpell{mag, mp})
		}
	}
	return out
}

// 光 / 镜 / 守的价值（单位：预期伤害点数）。引擎事实：三种互斥覆盖；每个「伤害 > 0 的命中」用掉一次；
// 守（无效）：这一下白挨；光（吸收）：这一下变成自己的血（等于少挨一下又回一下）；镜（反射）：这一下全额打回攻击者。
// 次数留着不过期，所以看两回合内会被打几下（vsShieldHorizon 倍上回合的挨打数，对方集火有惯性）。
const (
	vsShieldHorizon = 1.6 // 两回合内预计被打的次数 = 上回合被打的次数 × 这个数
	vsShieldMargin  = 4.0 // 放精灵占一个人一回合（放弃一次攻击），要值得放弃的攻击的这么多倍才放
)

// vsShieldGain 是给一个人上 kind（吸 光 / 无 守 / 反 镜）值多少：inc 是他挨一下预期掉的血，hits 是上回合挨了几下（没有记忆时调用方给个估计）。
func vsShieldGain(kind string, inc, hits float64, healer bool) float64 {
	h := math.Min(3, hits*vsShieldHorizon)
	v := 0.0
	switch kind {
	case "无":
		v = math.Min(2, h) * inc
	case "吸":
		v = math.Min(1, h) * inc * 2
	case "反":
		v = math.Min(1, h) * inc * 1.8
	}
	if healer {
		v *= 1.3 // 奶妈倒了没人补血、复活
	}
	return v
}

// vsShield 给我方正被集火或最可能被集火的人上光 / 镜 / 守：对每个没有任何次数、这回合还没被队友安排的人，按「上回合被打了几下（对方集火有惯性）、对方打手打他一下大约多痛」
// 算每一种的价值（vsShieldGain），挑最高的；值得放弃这个人这回合的一次攻击（vsShieldMargin 倍）才放。三者互斥覆盖，所以目标身上已有次数就不重复，同一回合也不给同一个人上两次。
// 开场（还没有挨打记忆）奶妈按「很可能被集火」估计，别人几乎不上。
func (w *World) vsShield(room *battleRoom, m *entity, me *battle.Fighter, side, focus int) (battle.Command, bool) {
	b := room.b
	spells := w.vsSpells(m, me, "MAGIC_MagicDef")
	if len(spells) == 0 || me.Status() == battle.StNocast {
		return battle.Command{}, false
	}
	mem := room.memory()
	var attackers []*battle.Fighter // 对面会动手的
	for _, f := range vsAlive(b, 1-side) {
		if !(f.Player && w.vsIsHealer(room.member(f.Slot))) {
			attackers = append(attackers, f)
		}
	}
	// 放弃的是这个人这回合的一次普攻
	var tgt *battle.Fighter
	if focus >= 0 {
		tgt = b.F[focus]
	}
	alt := vsAltAttack(b, me, tgt)
	best, bestSlot := 0.0, -1
	var bestSp vsSpell
	for _, f := range vsAlive(b, side) {
		if f.Absorb+f.Reflect+f.Vanish > 0 || mem.shielded[f.Slot] {
			continue
		}
		healer := f.Player && w.vsIsHealer(room.member(f.Slot))
		hits := float64(mem.hits[f.Slot])
		if hits == 0 && room.turn == 0 { // 开场还没有记忆
			hits = 0.15
			if healer {
				hits = 0.6
			}
		}
		if hits <= 0 {
			continue
		}
		inc := vsMean2(b, attackers, f)
		for _, sp := range spells {
			kind := ""
			switch {
			case strings.Contains(sp.mag.Option, "吸"):
				kind = "吸"
			case strings.Contains(sp.mag.Option, "无"):
				kind = "无"
			case strings.Contains(sp.mag.Option, "反"):
				kind = "反"
			}
			v := vsShieldGain(kind, inc, hits, healer)
			if kind == "吸" && float64(f.HP) < float64(f.MaxHP)*0.4 {
				v *= 1.3 // 血低时吸进来的血更要紧
			}
			if float64(f.HP) <= inc*math.Min(2, hits*vsShieldHorizon)*1.1 { // 救命：这两回合多半要被打倒，挡下的那几下保住一条命（奶妈倒了没人补血、复活）
				switch {
				case healer:
					v += 3 * inc
				case f.Player:
					v += 2 * inc
				default:
					v += inc
				}
			}
			if v > best {
				best, bestSlot, bestSp = v, f.Slot, sp
			}
		}
	}
	if bestSlot < 0 || best < vsShieldMargin*alt {
		return battle.Command{}, false
	}
	mem.shielded[bestSlot] = true
	return battle.Command{Kind: battle.Magic, Target: bestSlot, Magic: bestSp.mag, MP: bestSp.mp}, true
}

// vsMean2 是 attackers 里每个打 d 一下的预期伤害的平均。
func vsMean2(b *battle.Battle, attackers []*battle.Fighter, d *battle.Fighter) float64 {
	if len(attackers) == 0 {
		return 0
	}
	sum := 0
	for _, a := range attackers {
		sum += vsED(b, a, d)
	}
	return float64(sum) / float64(len(attackers))
}

// vsWhatIf 是估算用的假设：战场属性（attr 1 地 2 水 3 火 4 风，0 无）与强度，以及翻转谁的属性。
type vsWhatIf struct {
	attr, pow int
	flip      func(*battle.Fighter) bool
	wt        func(slot int) float64 // 按位置加权（Smart：最近两回合实际被打 / 被我方打的人权重大）；nil = 一视同仁
}

// vsMetric 是 side 这一边这回合的「出入」：我方打手打对面的预期伤害合计（一半看集火目标、一半看对面平均）out，
// 和对面打手打我方的预期伤害合计（对每个打手取我方的平均）in。在 wi 的假设下（换战场属性 / 翻转某人的属性）重算，
// 两次的 (out − in) 之差就是每回合多赚的伤害点数。
func (w *World) vsMetric(room *battleRoom, side int, focus *battle.Fighter, wi vsWhatIf) (out, in float64) {
	b := room.b
	us, them := w.vsAttackers(room, side), w.vsAttackers(room, 1-side)
	usAll, themAll := vsAlive(b, side), vsAlive(b, 1-side)
	if len(us) == 0 || len(them) == 0 || len(usAll) == 0 || len(themAll) == 0 {
		return 0, 0
	}
	// 栈上预先缓存本场全部存活战斗者的回合初视图，避免内层循环重复拷贝 Fighter
	var views [battle.Slots]battle.Fighter
	var hasView [battle.Slots]bool
	viewOf := func(f *battle.Fighter) *battle.Fighter {
		if f.Slot >= 0 && f.Slot < battle.Slots {
			if !hasView[f.Slot] {
				vsViewInto(f, &views[f.Slot])
				hasView[f.Slot] = true
			}
			return &views[f.Slot]
		}
		var tmp battle.Fighter
		return vsViewInto(f, &tmp)
	}
	ed := func(a, d *battle.Fighter) float64 {
		return float64(b.ExpectedDamageWhatIf(viewOf(a), viewOf(d), wi.attr, wi.pow, wi.flip != nil && wi.flip(a), wi.flip != nil && wi.flip(d)))
	}
	wt := func(slot int) float64 {
		if wi.wt == nil {
			return 1
		}
		return wi.wt(slot)
	}
	for _, a := range us {
		avg, sw := 0.0, 0.0
		for _, d := range themAll {
			avg += wt(d.Slot) * ed(a, d)
			sw += wt(d.Slot)
		}
		avg /= sw
		fv := avg
		if focus != nil {
			fv = ed(a, focus)
		}
		out += 0.5*avg + 0.5*fv
	}
	for _, x := range them {
		avg, sw := 0.0, 0.0
		for _, u := range usAll {
			avg += wt(u.Slot) * ed(x, u)
			sw += wt(u.Slot)
		}
		in += avg / sw
	}
	return out, in
}

// 放属性精灵 / 翻转属性的价值：每回合多赚的伤害点数 × 持续的回合数（战场属性 3 回合起，翻转整场有效但会被对面翻回去，按 4 回合），
// 要值得放弃这个人这回合的一次攻击（vsShieldMargin 倍）才放。
const (
	vsFieldTurns   = 3.0
	vsReverseTurns = 4.0
	vsWhatIfSlack  = 0.8 // 估算只看一回合的期望、对面也会变，打个折
)

// vsGain 是假设 wi 之下比现在（base）每回合多赚的伤害点数（打出去的多了 + 挨回来的少了）。
func (w *World) vsGain(room *battleRoom, side int, focus *battle.Fighter, wi vsWhatIf, base vsWhatIf) float64 {
	o1, i1 := w.vsMetric(room, side, focus, wi)
	o0, i0 := w.vsMetric(room, side, focus, base)
	return (o1 - o0) + (i0 - i1)
}

// vsAltAttack 是这个人这回合普攻集火目标的预期（放精灵要放弃的东西）。
// 未骑宠或极低攻的奶妈/控场普攻伤害可能接近 0，设最小门槛 40 防止极微弱收益也疯狂甩精灵耗蓝。
func vsAltAttack(b *battle.Battle, me, focus *battle.Fighter) float64 {
	if focus == nil {
		return 0
	}
	return math.Max(40, float64(vsED(b, me, focus))*0.85)
}

// vsElemOf 是属性精灵参数里的战场属性与强度："地 60  turn 3" → (1, 60)；"无"（调和）→ (0, 0)。
func vsElemOf(m *data.Magic) (attr, pow int) {
	opt := strings.TrimSpace(m.Option)
	for i, ch := range []string{"地", "水", "火", "风"} {
		if strings.HasPrefix(opt, ch) {
			attr = i + 1
		}
	}
	if attr == 0 {
		return 0, 0
	}
	pow = 30
	if f := strings.Fields(opt); len(f) > 1 {
		if v := int(vsOptNum(" "+f[1], " ", 30)); v >= 0 && v <= 100 {
			pow = v
		}
	}
	return attr, pow
}

// vsElement 把战场属性换成对我方有利的：身上有地水火风精灵（调和也算，把对我方不利的属性清掉）时，对每一种算「换了之后每回合多赚的伤害」，
// 乘持续回合数、打折，要比放弃一次攻击值钱 vsShieldMargin 倍才放；战场已经是那个属性就不放（也就不会和对面来回覆盖）。
// 战场属性是全场共用的一层：谁在那一属性上的数值高谁占便宜，所以我方战宠属性统一、对面不是时最有用；
// 双方一模一样时（镜像）两边同样得益，算出来就是不值得放。
func (w *World) vsElement(room *battleRoom, m *entity, me *battle.Fighter, side, focus int) (battle.Command, bool) {
	b := room.b
	mem := room.memory()
	if mem.field[side] || me.Status() == battle.StNocast {
		return battle.Command{}, false
	}
	spells := w.vsSpells(m, me, "MAGIC_FieldAttChange")
	if len(spells) == 0 {
		return battle.Command{}, false
	}
	var tgt *battle.Fighter
	if focus >= 0 {
		tgt = b.F[focus]
	}
	curA, curP, _ := b.FieldAttr()
	o0, i0 := w.vsMetric(room, side, tgt, vsWhatIf{attr: curA, pow: curP})
	best := vsShieldMargin * vsAltAttack(b, me, tgt)
	var pick *vsSpell
	for i := range spells {
		a, p := vsElemOf(spells[i].mag)
		if a == curA {
			continue
		}
		o1, i1 := w.vsMetric(room, side, tgt, vsWhatIf{attr: a, pow: p})
		if v := ((o1 - o0) + (i0 - i1)) * vsFieldTurns * vsWhatIfSlack; v > best {
			best, pick = v, &spells[i]
		}
	}
	if pick == nil {
		return battle.Command{}, false
	}
	mem.field[side] = true
	return battle.Command{Kind: battle.Magic, Target: 22, Magic: pick.mag, MP: pick.mp}, true
}

// vsReverse 用彩虹（单人）/ 极光（一整边）的精灵翻转属性：引擎里翻转让那个人地↔火、水↔风对调，攻方与守方两边都变（物理与魔法都读它）。
// 对每个候选对象算「翻了之后每回合多赚的伤害」，同样要值得放弃一次攻击；已经翻过的人再翻会翻回来，算出来不划算就不会再放。
func (w *World) vsReverse(room *battleRoom, m *entity, me *battle.Fighter, side, focus int) (battle.Command, bool) {
	return w.vsReverseWith(room, m, me, side, focus, false)
}

// vsReverseWith：smart 为真时按最近两回合实际被打 / 被打到的人加权（vsWeights），门槛用 vsSmartMargin（vsbrain_react.go）。
func (w *World) vsReverseWith(room *battleRoom, m *entity, me *battle.Fighter, side, focus int, smart bool) (battle.Command, bool) {
	b := room.b
	mem := room.memory()
	if me.Status() == battle.StNocast {
		return battle.Command{}, false
	}
	spells := w.vsSpells(m, me, "MAGIC_AttReverse")
	if len(spells) == 0 {
		return battle.Command{}, false
	}
	var tgt *battle.Fighter
	if focus >= 0 {
		tgt = b.F[focus]
	}
	curA, curP, _ := b.FieldAttr()
	base := vsWhatIf{attr: curA, pow: curP}
	margin := vsShieldMargin
	var wt func(int) float64
	if smart {
		margin, wt = vsSmartMargin, w.vsWeights(room)
		base.wt = wt
	}
	o0, i0 := w.vsMetric(room, side, tgt, base)
	best := margin * vsAltAttack(b, me, tgt)
	var pick *battle.Command
	try := func(wi vsWhatIf, cmd battle.Command) {
		o1, i1 := w.vsMetric(room, side, tgt, wi)
		if v := ((o1 - o0) + (i0 - i1)) * vsReverseTurns * vsWhatIfSlack; v > best {
			best = v
			cc := cmd
			pick = &cc
		}
	}
	flipped := mem.flipped[side]
	if flipped == nil {
		flipped = map[int]bool{}
		mem.flipped[side] = flipped
	}
	for _, sp := range spells {
		if sp.mag.Target == data.MagicTargetWholeOtherSide { // 极光：一整边
			for sd := 0; sd < 2; sd++ {
				sd := sd
				alive := vsAlive(b, sd)
				if len(alive) == 0 {
					continue
				}
				alreadyFlipped := false
				for _, f := range alive {
					if flipped[f.Slot] {
						alreadyFlipped = true
						break
					}
				}
				if alreadyFlipped {
					continue
				}
				try(vsWhatIf{attr: curA, pow: curP, wt: wt, flip: func(f *battle.Fighter) bool { return f.Slot/battle.SideOffset == sd }},
					battle.Command{Kind: battle.Magic, Target: 20 + sd, Magic: sp.mag, MP: sp.mp})
			}
			continue
		}
		for s := 0; s < battle.Slots; s++ { // 彩虹：单人
			f := b.F[s]
			if f == nil || !f.Alive() || flipped[s] {
				continue
			}
			try(vsWhatIf{attr: curA, pow: curP, wt: wt, flip: func(x *battle.Fighter) bool { return x == f }},
				battle.Command{Kind: battle.Magic, Target: s, Magic: sp.mag, MP: sp.mp})
		}
	}
	if pick == nil {
		return battle.Command{}, false
	}
	if pick.Target >= 20 {
		for s := (pick.Target - 20) * battle.SideOffset; s < (pick.Target-19)*battle.SideOffset; s++ {
			flipped[s] = true
		}
	} else {
		flipped[pick.Target] = true
	}
	return *pick, true
}

// vsAct 是对手人物在「复活 → 抬血 → 解控」之后、普通攻击之前的新判断（调用处保证前面的都没选中）：
// 主动换宠 → 守镜光 → 属性反转 → 属性精灵，只有脑子里打开了对应项、装备上也有才会走；回传 false 就照旧去普攻。
func (w *World) vsAct(room *battleRoom, m *entity, ft *fight, side int, role string, brain vsBrain, focus int, enemies []int) (battle.Command, bool) {
	me := room.b.F[ft.slot]
	mem := room.memory()
	mem.newTurn(room.turn)
	if brain.Swap {
		if c, ok := w.vsActiveSwap(room, m, ft, side, focus, enemies); ok {
			return c, true
		}
	}
	if brain.Guard {
		shield := w.vsShield
		if brain.Smart {
			shield = w.vsShieldSmart
		}
		if c, ok := shield(room, m, me, side, focus); ok {
			return c, true
		}
	}
	if brain.Reverse {
		if c, ok := w.vsReverseWith(room, m, me, side, focus, brain.Smart); ok {
			return c, true
		}
	}
	if brain.Element {
		if c, ok := w.vsElement(room, m, me, side, focus); ok {
			return c, true
		}
	}
	return battle.Command{}, false
}
