package world

import (
	"math"
	"strings"

	"sa/server/internal/battle"
	"sa/server/internal/data"
)

// 会看对手打法的守镜光与属性反转（vsBrain.Smart，2026-12-02 用户质疑后加）。
//
// 引擎事实（考据 3.1、〇.5）：光 / 镜 / 守按「次数」挡，每个伤害 > 0 的命中用掉一次——合击里每个人各耗一次、多段每一下各耗一次。
// 所以一次守镜光能挡掉多少伤害，取决于挨的那几下各有多痛：对手靠少数几下大伤害打人，一次镜 / 守就挡掉几百上千；
// 对手靠多人小伤害合击或多段连打，一次次数只挡掉一小下，不值得占一个人一回合。老的保守放法只看静态估算和一个 4 倍门槛，分不出这两种局面；
// 这里改成看最近两回合的实际事实（vsMemory：每个位置挨了几下、已知的单下伤害合计与最大、几下是合击 / 多段，对手用过哪种打穿光镜守的技能），
// 按「预期每下多痛 × 次数内会被打几下」算期望，对手开始用穿透 / 采光 / 破镜来破，对应的那一种就收手。
// 进攻这一边同样会反应：目标身上有光 / 镜 / 守时，全队集火改打没有的人（vsAvoidShielded）；宠物的单发大招 / 多段已经在 vsPetScore 里按次数算过
// （镜：单发会被全额弹回来、扣掉；光：把伤害送过去回血、扣掉；守：多段每下耗一次，用来耗）。

const (
	vsSmartMargin   = 1.5 // 放一次值得放弃的一次普攻的这么多倍（有了真实受击数据，不用再靠高门槛压着）
	vsBreakDiscount = 0.3 // 对手最近用过专破这一种的技能：这一种的价值打这个折
)

// vsShieldGainSmart 是给一个人上 kind（吸 光 / 无 守 / 反 镜）值多少：avg 是最近挨一下的平均伤害，hpt 是平均每回合被打几下，
// broken 是对手最近两回合用过的打穿技能（vsBreak*）。
func vsShieldGainSmart(kind string, avg, hpt float64, healer bool, broken uint8) float64 {
	h := math.Min(3, hpt*vsShieldHorizon) // 次数留着不过期，看两回合内会被打几下
	v, bit := 0.0, uint8(0)
	switch kind {
	case "无":
		v, bit = math.Min(2, h)*avg, vsBreakVanish
	case "吸":
		v, bit = math.Min(1, h)*avg*2, vsBreakAbsorb
	case "反":
		v, bit = math.Min(1, h)*avg*1.8, vsBreakReflect
	}
	if broken&bit != 0 {
		v *= vsBreakDiscount
	}
	if healer {
		v *= 1.3
	}
	return v
}

// vsKindBit 是 kind 对应的「专破它」的技能位。
func vsKindBit(kind string) uint8 {
	switch kind {
	case "无":
		return vsBreakVanish
	case "吸":
		return vsBreakAbsorb
	case "反":
		return vsBreakReflect
	}
	return 0
}

// vsShieldSmart：同 vsShield 的接口，价值按实际受击数据算（vsShieldGainSmart）。
// 每个人：最近两回合挨了几下 → 平均每回合几下；已知的伤害合计 ÷ 已知的下数 → 每下多痛（没有已知的就按对面打手的静态估算）；
// 开场没有记忆时只给奶妈一个「很可能被集火」的预判（0.6 下 / 回合、按静态估算的痛度）。
func (w *World) vsShieldSmart(room *battleRoom, m *entity, me *battle.Fighter, side, focus int) (battle.Command, bool) {
	b := room.b
	spells := w.vsSpells(m, me, "MAGIC_MagicDef")
	if len(spells) == 0 || me.Status() == battle.StNocast {
		return battle.Command{}, false
	}
	mem := room.memory()
	var attackers []*battle.Fighter
	for _, f := range vsAlive(b, 1-side) {
		if !(f.Player && w.vsIsHealer(room.member(f.Slot))) {
			attackers = append(attackers, f)
		}
	}
	var tgt *battle.Fighter
	if focus >= 0 {
		tgt = b.F[focus]
	}
	alt := vsAltAttack(b, me, tgt)
	broken := mem.brokenBy(1 - side)
	// 对手在绕开：我方有人带着光 / 镜（没有守——守不会被绕开），最近两回合一下没挨，而同一时间别的人在挨打；
	// 那光 / 镜就成了「别打我」的牌子，火力会转到没有的人身上，再给别人上光 / 镜只是换个人挨打，两种都按被破处理
	var ownShielded, ownHit bool
	for _, f := range vsAlive(b, side) {
		r, _ := mem.recent(f.Slot)
		if f.Absorb+f.Reflect > 0 && r.hits == 0 {
			ownShielded = true
		}
		if r.hits > 0 && f.Absorb+f.Reflect == 0 {
			ownHit = true
		}
	}
	if ownShielded && ownHit && mem.seen > 0 {
		broken |= vsBreakAbsorb | vsBreakReflect
	}
	best, bestSlot := 0.0, -1
	var bestSp vsSpell
	for _, f := range vsAlive(b, side) {
		if f.Absorb+f.Reflect+f.Vanish > 0 || mem.shielded[f.Slot] {
			continue
		}
		healer := f.Player && w.vsIsHealer(room.member(f.Slot))
		inc := vsMean2(b, attackers, f)
		r, turns := mem.recent(f.Slot)
		var hpt, avg float64
		switch {
		case r.hits > 0:
			hpt = float64(r.hits) / float64(max(1, turns))
			avg = inc
			if r.known > 0 {
				avg = float64(r.dmg) / float64(r.known)
			}
		case healer && room.turn == 0:
			hpt, avg = 0.6, inc
		default:
			continue
		}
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
			v := vsShieldGainSmart(kind, avg, hpt, healer, broken)
			if kind == "吸" && float64(f.HP) < float64(f.MaxHP)*0.4 {
				v *= 1.3
			}
			if float64(f.HP) <= avg*math.Min(2, hpt*vsShieldHorizon)*1.1 { // 救命：这两回合多半要被打倒（对手专破这一种时这份也要打折）
				life := avg
				switch {
				case healer:
					life = 3 * avg
				case f.Player:
					life = 2 * avg
				}
				if broken&vsKindBit(kind) != 0 {
					life *= vsBreakDiscount
				}
				v += life
			}
			if v > best {
				best, bestSlot, bestSp = v, f.Slot, sp
			}
		}
	}
	if bestSlot < 0 || best < vsSmartMargin*alt {
		return battle.Command{}, false
	}
	mem.shielded[bestSlot] = true
	return battle.Command{Kind: battle.Magic, Target: bestSlot, Magic: bestSp.mag, MP: bestSp.mp}, true
}

// vsWeights 是属性反转估算的加权：最近两回合实际被打 / 被我方打的位置权重大（1 + 2 × 下数），没被打到的权重 1。
func (w *World) vsWeights(room *battleRoom) func(slot int) float64 {
	mem := room.memory()
	return func(slot int) float64 {
		r, _ := mem.recent(slot)
		return 1 + 2*float64(r.hits)
	}
}

// vsAvoidShielded：进攻方的反应。全队集火的候选里去掉身上有光 / 镜的人（打上去伤害被弹回自己、或变成对方的血），
// 只有所有候选身上都有时才照旧。守（无效 2 次）不躲：躲开的话，刚被复活（复活守护精灵自带守）的残血人就永远打不倒；
// 守的应对是用多段去耗（宠物打分里已经算了），合击里每个人各耗一次本身也在耗。enemies 是对面站着的人（视觉顺序）。
func vsAvoidShielded(b *battle.Battle, enemies []int) []int {
	var out []int
	for _, s := range enemies {
		if f := b.F[s]; f != nil && f.Absorb+f.Reflect == 0 {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return enemies
	}
	return out
}

// vsStyleSkill 是「打法脚本」（vsBrain.Style，只有测试代码能设）下这只宠物该用的技能：重击流用一击必杀 / 背水（伤害大的优先），
// 多段流用狂暴 / 连击 / 三段（下数多的优先），混合流站位单数的宠物走重击、双数的走多段；技能栏里没有就回 nil（照常打分）。
func vsStyleSkill(pf *battle.Fighter, style int) *data.Skill {
	if style == 3 {
		style = 2 - (pf.Slot/battle.SideOffset+pf.Slot)%2
	}
	var best *data.Skill
	rank := -1.0
	for _, sk := range pf.Skills {
		if sk == nil || (sk.Field != 0 && sk.Field != 1) {
			continue
		}
		r := -1.0
		switch {
		case style == 1 && sk.Func == "PETSKILL_Mighty":
			r = 10 + vsOptNum(sk.Option, "倍", 2)
		case style == 1 && sk.Func == "PETSKILL_PowerBalance":
			r = vsOptNum(sk.Option, "攻%", 0) / 100
		case style == 2 && sk.Func == "PETSKILL_WildViolentAttack":
			r = 20
		case style == 2 && sk.Func == "PETSKILL_ContinuationAttack":
			r = vsOptNum(" "+sk.Option, " ", 1)
		}
		if r > rank {
			best, rank = sk, r
		}
	}
	return best
}
