package world

import (
	"math"
	"strconv"
	"strings"

	"sa/server/internal/battle"
	"sa/server/internal/data"
)

// 对手队伍的「脑子」（2026-12-02）：宠物技能打分、主动换宠、人物的辅助精灵（守镜光、属性精灵、属性反转）。
// 只对 vsBrain 里打开了对应项的对手成员生效（battleRoom.vsBrain[side]）；零值（三个预置阵、/vsteam 默认阵）一步都不走这里，出招和以前逐场一致
// （vsbrain_golden_test.go 守着）。陪打队友（玩家自己的队伍）永远是零值。
//
// 所有判断只用场上看得见的东西：血量、骑宠、光 / 镜 / 守的次数、异常状态、上一回合谁挨了打、谁在防御（vsMemory）、
// 以及引擎现成的估算（battle.ExpectedDamage / ExpectedDamageWhatIf / DodgeChance）。引擎事实以
// reports/考据_宠物技能与精灵实效_2026-12-02.md 为准。分值的单位都是「预期伤害点数」（预期打掉对方多少血、预期少挨多少血），
// 这样不同种类的技能放在一起比得起来；每一条规则的理由写在对应的函数上。

// ---------------- 场面记忆 ----------------

// vsHitRec 是一个位置在一回合里挨的攻击汇总（都是公开已发生的事实）：几下、其中伤害已知的几下与合计、单下最大、几下来自合击、几下来自多段。
// 被守（无效）挡掉、闪开的那几下算一下，但伤害不知道（known 不加）。
type vsHitRec struct{ hits, known, dmg, maxDmg, coop, multi int }

// 对手用过的「能打穿光镜守」的技能：穿透术拿走守、采光术拿走光、破镜重圆拿走镜（lightTake），按技能名认。
const (
	vsBreakVanish  = 1 // 穿透术：对付守
	vsBreakAbsorb  = 2 // 采光术：对付光
	vsBreakReflect = 4 // 破镜重圆：对付镜
)

// vsMemory 是对手脑子要用的场面记忆：最近两回合每个位置挨了什么样的攻击、谁选了防御、对手用过哪种打穿光镜守的技能，以及换宠与辅助精灵的限额。
type vsMemory struct {
	hits     [battle.Slots]int         // 上回合每个位置被攻击的次数（按攻击指向的人算，守护者替挡也算在被指向的人身上）
	guarded  [battle.Slots]bool        // 上回合选了防御的位置
	rec      [2][battle.Slots]vsHitRec // [0] 上回合、[1] 再上一回合的受击汇总
	broke    [2][2]uint8               // [0 上回合 / 1 再上回合][攻击方那一边]：这一边用过哪几种打穿光镜守的技能（vsBreak*）
	seen     int                       // 已经记过几回合（最多算 2）
	swapped  map[int]bool              // 已经主动换过宠的人物位置（每人最多一次）
	turn     int                       // 下面这些「本回合」的记录属于哪一回合
	swapN    [2]int                    // 本回合每边已经主动换宠的人数（上限 vsSwapPerTurn）
	shielded map[int]bool              // 本回合已经决定要上光 / 镜 / 守的位置（三者互斥覆盖，一个人一回合只上一次）
	field    [2]bool                   // 本回合每边是否已经有人要换战场属性
	flipped  [2]map[int]bool           // 本回合每边各自已经决定要翻转属性的位置
}

const vsSwapPerTurn = 2 // 同一回合全队最多几个人主动换宠

// memory 取这场战斗的场面记忆（第一次用时建）。
func (r *battleRoom) memory() *vsMemory {
	if r.vsMem == nil {
		r.vsMem = &vsMemory{
			swapped:  map[int]bool{},
			shielded: map[int]bool{},
			flipped:  [2]map[int]bool{{}, {}},
			turn:     -1,
		}
	}
	return r.vsMem
}

// observe 在一回合结算后看事件：谁挨了打（对方打过来的物理攻击）、挨了多重、是合击还是多段、谁选了防御、对手用过什么能打穿光镜守的技能。
// 只用公开的结算事件，不读任何人的指令。
func (m *vsMemory) observe(ev []battle.Event) {
	m.hits = [battle.Slots]int{}
	m.guarded = [battle.Slots]bool{}
	m.rec[1], m.rec[0] = m.rec[0], [battle.Slots]vsHitRec{}
	m.broke[1], m.broke[0] = m.broke[0], [2]uint8{}
	if m.seen < 2 {
		m.seen++
	}
	in := func(s int) bool { return s >= 0 && s < battle.Slots }
	// 同一个人这回合不是合击地连打了几下 = 多段
	solo := map[int]int{}
	for _, e := range ev {
		if e.Kind == battle.Attack && e.Coop == 0 && in(e.Actor) && in(e.Target) && e.Target/battle.SideOffset != e.Actor/battle.SideOffset {
			solo[e.Actor]++
		}
	}
	for _, e := range ev {
		switch e.Kind {
		case battle.Attack:
			if !(in(e.Target) && in(e.Actor) && e.Target/battle.SideOffset != e.Actor/battle.SideOffset) {
				continue
			}
			m.hits[e.Target]++
			r := &m.rec[0][e.Target]
			r.hits++
			switch e.Result {
			case battle.Normal, battle.Critical, battle.Absorbed, battle.Reflected, battle.AllGuard:
				r.known++
				r.dmg += e.Damage
				r.maxDmg = max(r.maxDmg, e.Damage)
			}
			switch {
			case e.Coop != 0:
				r.coop++
			case solo[e.Actor] > 1:
				r.multi++
			}
			side := e.Actor / battle.SideOffset
			switch e.Skill {
			case "穿透术":
				m.broke[0][side] |= vsBreakVanish
			case "采光术":
				m.broke[0][side] |= vsBreakAbsorb
			case "破镜重圆":
				m.broke[0][side] |= vsBreakReflect
			}
		case battle.Guard:
			if in(e.Actor) {
				m.guarded[e.Actor] = true
			}
		}
	}
}

// recent 是 slot 这个位置最近两回合合计的受击汇总，以及记了几回合。
func (m *vsMemory) recent(slot int) (r vsHitRec, turns int) {
	for i := 0; i < 2; i++ {
		x := m.rec[i][slot]
		r.hits += x.hits
		r.known += x.known
		r.dmg += x.dmg
		r.maxDmg = max(r.maxDmg, x.maxDmg)
		r.coop += x.coop
		r.multi += x.multi
	}
	return r, m.seen
}

// brokenBy 是 side 这一边（攻击方）最近两回合用过的打穿光镜守的技能（vsBreak* 的组合）。
func (m *vsMemory) brokenBy(side int) uint8 { return m.broke[0][side] | m.broke[1][side] }

// newTurn：进入新的一回合时清掉「本回合」的记录。
func (m *vsMemory) newTurn(turn int) {
	if m.turn == turn {
		return
	}
	m.turn = turn
	m.swapN = [2]int{}
	m.shielded = map[int]bool{}
	m.field = [2]bool{}
	m.flipped = [2]map[int]bool{{}, {}}
}

// ---------------- 宠物技能打分 ----------------

// 打分用的几个常数（都是读引擎得来的，理由见各自的注释）。
const (
	vsGuardCut        = 0.175 // 防御中挨一下，伤害平均只剩这么多（考据 1.0：按 RAND(1,100) 分档乘 0 / .1 / .2 / .3 / .4 / .5 的平均）
	vsCoopCounter     = 0.15  // 合击不被反击：一下普攻平均因此少挨的反击，占这一下伤害的比例
	vsGuardGuess      = 0.55  // 上回合选过防御的人，这回合还防御的机率估计
	vsGuardBase       = 0.03  // 平时随手防御的机率
	vsRandomGuard     = 0.40  // 主人（真人）倒下的宠物自己随机行动，挑到防御的机率估计
	vsHitAfterHit     = 0.80  // 上回合挨过打，这回合还被打的机率估计（对方集火记忆）
	vsHitFresh        = 0.12  // 上回合没挨打的人，这回合被打的机率
	vsHitOpening      = 0.20  // 开场第一回合还没有记忆时的估计
	vsSpreadBias      = 0.85  // 不打集火目标的技能（异常、一击必杀换目标…）打折：全队集火目标是说好的，随便换人会打散
	vsChargePenalty   = 0.6   // 蓄力类（突击）释放时目标随机、又锁两回合，打折
	vsNoise           = 0.05  // 打分的随机扰动（±5%），用世界的随机源
	vsGuardKeepHealer = 1.2   // 忠犬替奶妈挨一下，每点伤害值多少（相对于这一下伤害本身）
	vsGuardKeepHuman  = 0.3   // 替别的人物挨
	vsUnseatOffFocus  = 0.25  // 落的不是集火目标时，骑宠价值只算这么多
	vsSkillMargin     = 1.5   // 技能的分要高出普攻这么多倍才选（估计有误差，几个里挑最高的容易挑到估高的）
	vsCounterRisk     = 0.25  // 降防的攻击（背水、狂暴、疾速）可以被反击，没被集火的人也有这么大机率因此多挨一下
)

// vsUnit 是一个对面单位（人物或宠物）在出招的宠物眼里的样子：只含场上看得见的东西与引擎的估算。
type vsUnit struct {
	Slot                    int
	Human, Healer, Key      bool    // 人物？对方的奶妈？关键输出（敌方人物里每回合打得最痛的那个）？
	HP, MaxHP               int     // 自己的血
	RideHP, RideMiss        int     // 骑着没落马的宠物：现在的血、缺的血（没骑 = 0）
	Riding                  bool    // 骑着没落马的宠物
	RideVal                 float64 // 把它打下马的价值：骑宠每回合给它多打的伤害（×3 回合）加上骑宠这口血池的一半
	DmgBare                 int     // 它没有骑宠的话，我普攻它一下的预期伤害（落马之后全队打它每下的伤害；没骑 = 0）
	Absorb, Reflect, Vanish int     // 光、镜、守的次数
	Status                  int     // 异常状态（battle.St*，0 无）
	GuardP                  float64 // 它这回合会防御的机率
	Dodge                   float64 // 它闪开我一下普攻的机率（防御 / 不能动的不闪；DodgeChance）
	Ctl                     float64 // 我方控场这回合先手让它动不了（睡 / 石 / 麻）的机率
	Out                     float64 // 它每回合预计打我方的伤害（它「不动手」值多少、杀了它值多少）
	Poison                  float64 // 中毒每回合扣的血
	Row                     int     // 站的排（slot / 5），回旋攻击打一整排
	// Dmg：我（出招的宠物）把攻击力改成 atkPct%（100 = 普攻）打它一下的预期伤害（ExpectedDamage，不算闪避与防御）
	Dmg func(atkPct int) int
	// StatusPct：我的物理异常攻击打中后给它附加 st 的成功率（0..100）
	StatusPct func(st int) float64
}

// miss 是它缺的血（含骑宠）。
func (u *vsUnit) miss() float64 { return float64(u.MaxHP-u.HP) + float64(u.RideMiss) }

// vsPetCtx 是一只宠物这回合出招前看得见的局面。
type vsPetCtx struct {
	HP, MaxHP   int
	HitP        float64                  // 我这回合被打的机率（上回合挨过打 → 高）
	Incoming    func(defPct int) float64 // 我被打一下的预期伤害（我的防御改成 defPct%；对方打手的平均）
	OwnerAlive  bool
	OwnerHealer bool
	OwnerHP     int
	OwnerMaxHP  int
	OwnerHitP   float64   // 主人这回合被打的机率
	OwnerInc    float64   // 主人被打一下的预期伤害
	AllyMiss    []float64 // 我方站着的每个单位缺多少血（水灵滋润）
	Enemies     []vsUnit
	Focus       int     // 全队集火目标在 Enemies 里的下标
	Mates       int     // 这回合还有几个己方单位打算普攻同一个集火目标（合击候选）
	Strip       float64 // 消耗掉对方一次光 / 镜 / 守的价值（让后面的人少挨一次挡）
	GuardTaken  bool    // 这一边这回合已经有宠物选了忠犬
	ShieldVal   float64 // 我自己多一次光 / 镜 / 守的价值
}

func vsWorth(u *vsUnit) float64 {
	switch {
	case u.Healer:
		return 1.35 // 打奶妈比打别人值：它不动手就没人补血、复活
	case u.Human:
		return 1.10
	}
	return 1.0
}

// vsHitP 是我一下攻击打中的机率（没有防御时）：mod 是一击必杀这类「回避」加成（百分点），sure 是合击这类必中。
// 控场这回合先手让它动不了的机率也算进去（动不了的闪不开）。
func vsHitP(u *vsUnit, mod float64, sure bool) float64 {
	if sure {
		return 1
	}
	h := 1 - math.Min(0.75, u.Dodge+mod/100)
	if u.Dodge <= 0 { // 本来就闪不开（睡 / 麻 / 石 / 魔障）
		h = 1
	}
	return u.Ctl + (1-u.Ctl)*h
}

// vsHits 是对 u 连打 n 下、每下伤害 each、每下打中的机率 hit 的预期价值（单位：预期伤害点数）：
//   - 对方有守 / 光 / 镜的次数时，每一下先去消耗一次（引擎：先守「无效」、再光「吸收」、最后镜「反射」，每个伤害 > 0 的命中用掉一次）：
//     守的那一下白打；光的那一下变成对方回血；镜的那一下全额打回自己。消耗掉的次数让后面的人少挨一次挡，值 strip。
//   - 次数用完之后的才是真伤害：伤害 × 对方的防御系数（防御中只剩 vsGuardCut）× 打中的机率 × 对象的价值（vsWorth）。
//   - 多段攻击（连击、三段、狂暴）正是靠「每一下各用一次」来打穿。
//
// 打到对方一击就倒的程度越高，另有一份击杀加成（对方少一个人动手）。
func vsHits(u *vsUnit, n int, each, hit, strip float64) float64 {
	left := [3]int{u.Vanish, u.Absorb, u.Reflect} // 守、光、镜
	g := u.GuardP
	connect := g + (1-g)*hit // 对方防御时不能闪，一定打中
	land := g*vsGuardCut + (1-g)*hit
	total, dealt := 0.0, 0.0
	for i := 0; i < n; i++ {
		k := -1
		for j := range left {
			if left[j] > 0 {
				k = j
				break
			}
		}
		if k < 0 {
			total += each * land * vsWorth(u)
			dealt += each * land
			continue
		}
		left[k]--
		v := connect * strip
		if k >= 1 { // 光 / 镜：这一下不但白打，还帮了对方或伤了自己
			v -= connect * each
		}
		total += v
	}
	hp := float64(u.HP + u.RideHP)
	if hp > 0 && dealt > 0 {
		f := math.Min(1, dealt/hp)
		total += 0.3 * hp * f * f * f // 击杀加成：越接近一击打倒越高
	}
	return total
}

// vsStatusValue 是给 u 上异常状态 st、持续 turns 次行动值多少（预期伤害点数）。
// 睡着的挨一下就醒、石化的防御翻倍：对全队正在集火的目标上睡 / 石化不划算（isFocus 打折）；奶妈与关键输出被控住最值。
func vsStatusValue(u *vsUnit, st, turns int, isFocus bool) float64 {
	out := u.Out
	v := 0.0
	switch st {
	case battle.StPoison:
		v = u.Poison*float64(max(0, turns-1)) + 0.04*float64(u.HP)
	case battle.StSleep:
		v = out * float64(max(0, turns-1)) * 0.9
		if isFocus {
			v *= 0.12 // 全队集火它：下一下就醒了，常常还没轮到它动手就醒
		}
	case battle.StStone:
		v = out * float64(max(0, turns-1)) * 0.85
		if isFocus {
			v *= 0.4
		}
	case battle.StParalysis:
		v = out * float64(max(0, turns-1)) * 0.9
	case battle.StConfusion:
		v = out * float64(max(0, turns-1)) * 0.6
	case battle.StDrunk:
		v = out * float64(turns) * 0.3
	}
	switch { // 控住谁值：奶妈最值，关键输出次之，其余人物不太值，宠物很少值得
	case u.Healer:
		v *= 1.5
	case u.Key:
		v *= 1.3
	case u.Human:
		v *= 0.8
	default:
		v *= 0.4
	}
	return v
}

// vsOptNum 取技能参数里关键字后面的数字（可带 + -），没有回 def。
func vsOptNum(opt, key string, def float64) float64 {
	i := strings.Index(opt, key)
	if i < 0 {
		return def
	}
	s := strings.TrimLeft(opt[i+len(key):], " :")
	end := 0
	for end < len(s) && (s[end] >= '0' && s[end] <= '9' || s[end] == '.' || end == 0 && (s[end] == '+' || s[end] == '-')) {
		end++
	}
	f, err := strconv.ParseFloat(s[:end], 64)
	if err != nil {
		return def
	}
	return f
}

// vsPetScore 给技能 sk 在局面 c 下打分，回传（分数, 目标在 c.Enemies 里的下标, 这个技能有没有打分规则）。纯函数：不碰战斗、不用随机数。
//
// 每条规则对着考据里的引擎事实：
//   - 普通攻击：唯一能合击的技能。这回合还有 Mates 个队友也普攻同一个目标时，合击让每个人必中（不被闪）、不被反击；
//     我用任何别的技能都会掉出合击，还会把后面的人隔开，所以普攻的分里加上这份合击价值（我自己 + 被我隔开的队友）。
//   - 连击 / 三段 / 狂暴：每一下各用对方一次光 / 镜 / 守，对方有次数时用它打穿（每一下只带 1/N 的伤害，镜反射、光吸收的也只是 1/N）；
//     没有次数时多段的总伤害并不比普攻高（狂暴例外：攻击力 ×2，公式对高防是超线性），却掉出合击。
//   - 采光 / 破镜 / 穿透：对方「无效 > 吸收 > 反射」排第一的正好是这一种时，自己也得到对方剩下的次数。
//   - 一击必杀：最终伤害 ×2 / ×3，目标闪避 +30 / +15；睡着、石化、麻痹、魔障的、防御中的闪不开，这时用最值；本回合我方控场先手控住的目标也算。
//   - 背水：从回合开始就降防（挨打、被反击都吃）：上回合没被打才划算，正被集火时扣掉多挨的伤害。
//   - 破除防御：只伤得了防御中的目标，上回合防御过的人这回合很可能还防御；不防御时伤害为 0。
//   - 落马术：只有目标骑着宠才有分；打中后约一半机率落马（骑宠给它的伤害、血池没了），自己攻击打七折；奶妈与关键输出骑着时最值。
//   - 忠犬：守的是自己的主人（引擎登记「位置 − 5」）；主人是奶妈或正被集火、血少时分高，同一回合全队只一只。
//   - 嗜血：打中后伤害的 50 / 70 / 100% 回到自己；血不满时分高。
//   - 地球一周：钻地躲一回合，下回合伤害 ×1.9；自己被集火、血少时用来躲。
//   - 不防守战法 / 防御：不攻击，只在自己被集火、没有更好的选择时有分。
//   - 异常攻击：目标没有任何异常才有分，按异常的价值 × 成功率；对集火目标上睡眠、石化打折。
//   - 水灵滋润：我方全体当场回血，我方多人缺血时分高。
//   - 撕裂伤口：伤害加上目标缺的血的 20 / 50 / 80%，满血的目标整下无伤害；回旋：一整排每人一下，一排多个残血时分高。
//   - 突击这类蓄力：释放时目标随机，只算平均、再打折，基本不会被选。
func vsPetScore(sk *data.Skill, c *vsPetCtx) (score float64, tgt int, ok bool) {
	if len(c.Enemies) == 0 || c.Focus < 0 || c.Focus >= len(c.Enemies) {
		return 0, 0, false
	}
	foc := &c.Enemies[c.Focus]
	opt := sk.Option
	dmg := func(u *vsUnit, pct float64) float64 { return float64(u.Dmg(int(pct))) }
	dn := dmg(foc, 100)
	hitOf := func(u *vsUnit) float64 { return vsHitP(u, 0, false) }
	// 对每个可选的目标取最高分（不打集火目标的打 vsSpreadBias 折）
	over := func(f func(u *vsUnit) float64) (float64, int) {
		best, bi := math.Inf(-1), c.Focus
		for i := range c.Enemies {
			v := f(&c.Enemies[i])
			if i != c.Focus {
				v *= vsSpreadBias
			}
			if v > best {
				best, bi = v, i
			}
		}
		return best, bi
	}
	lethal := func(cost float64) float64 { // 这回合被打 + 一下就倒的话，活下去的价值：再输出三回合
		if c.HitP*c.Incoming(100) >= float64(c.HP)*0.9 {
			return c.HitP * 3 * dn * 0.8
		}
		return 0
	}
	switch sk.Func {
	case "PETSKILL_NormalAttack":
		sure := c.Mates >= 1
		sc := vsHits(foc, 1, dn, vsHitP(foc, 0, sure), c.Strip)
		if sure { // 合击价值：被我隔开的队友也要算（只有 1 个队友时，我走了他就落单；人多时链还接得上，只算一部分）
			chain := 1.0
			if c.Mates >= 2 {
				chain = 0.4 * float64(c.Mates)
			}
			sc += dn * vsWorth(foc) * ((1 - hitOf(foc)) + vsCoopCounter) * chain
		}
		return sc, c.Focus, true
	case "PETSKILL_ContinuationAttack":
		n := int(vsOptNum(" "+opt, " ", 1))
		n = max(1, min(10, n))
		sc, i := over(func(u *vsUnit) float64 { return vsHits(u, n, math.Max(1, dmg(u, 100)/float64(n)), hitOf(u), c.Strip) })
		return sc, i, true
	case "PETSKILL_WildViolentAttack":
		atk, def, dodge := vsOptNum(opt, "攻%", 0), vsOptNum(opt, "防%", 0), vsOptNum(opt, "回避", 0)
		cost := math.Min(1, c.HitP+vsCounterRisk) * (c.Incoming(100+int(def)) - c.Incoming(100))
		sc, i := over(func(u *vsUnit) float64 {
			d := dmg(u, 100+atk)
			h := vsHitP(u, dodge, false)
			a := vsHits(u, 6, math.Max(1, d/6), h, c.Strip) // 3..10 下，平均 6.5
			b := vsHits(u, 7, math.Max(1, d/7), h, c.Strip)
			return (a+b)/2 - cost
		})
		return sc, i, true
	case "PETSKILL_Lighttakeed":
		sc, i := over(func(u *vsUnit) float64 {
			v := vsHits(u, 1, dmg(u, 70), hitOf(u), c.Strip)
			kind := strings.TrimSpace(opt)
			switch {
			case u.Vanish > 0 && kind == "VANISH":
				v += hitOf(u) * float64(u.Vanish) * c.ShieldVal
			case u.Vanish == 0 && u.Absorb > 0 && kind == "ABSROB":
				v += hitOf(u) * float64(u.Absorb) * c.ShieldVal
			case u.Vanish == 0 && u.Absorb == 0 && u.Reflect > 0 && kind == "REFLEC":
				v += hitOf(u) * c.ShieldVal
			}
			return v - c.HitP*(c.Incoming(50)-c.Incoming(100))
		})
		return sc, i, true
	case "PETSKILL_Mighty":
		mult, dodge := vsOptNum(opt, "倍", 2), vsOptNum(opt, "避", 0)
		sc, i := over(func(u *vsUnit) float64 { return vsHits(u, 1, dmg(u, 100)*mult, vsHitP(u, dodge, false), c.Strip) })
		return sc, i, true
	case "PETSKILL_PowerBalance":
		atk, def := vsOptNum(opt, "攻%", 0), vsOptNum(opt, "防%", 0)
		cost := math.Min(1, c.HitP+vsCounterRisk) * (c.Incoming(100+int(def)) - c.Incoming(100))
		sc, i := over(func(u *vsUnit) float64 { return vsHits(u, 1, dmg(u, 100+atk), hitOf(u), c.Strip) - cost })
		return sc, i, true
	case "PETSKILL_GuardBreak", "PETSKILL_GuardBreak2":
		two := sk.Func == "PETSKILL_GuardBreak2"
		sc, i := over(func(u *vsUnit) float64 {
			g, d, hit := u.GuardP, dmg(u, 100), hitOf(u)
			connect, raw := g, g*d
			if two { // 防御中 ×1.3（不走防御分档），不在防御中 ×0.7
				connect = g + (1-g)*hit
				raw = g*1.3*d + (1-g)*0.7*d*hit
			}
			// 破防与破防2 均不设 noBarrier，会被守 / 光 / 镜依次吃掉
			if u.Vanish > 0 {
				return connect * c.Strip
			}
			if u.Absorb > 0 || u.Reflect > 0 {
				return connect*c.Strip - raw
			}
			return vsWorth(u) * raw
		})
		return sc, i, true
	case "PETSKILL_FallGround":
		best, bi := math.Inf(-1), c.Focus
		for i := range c.Enemies {
			u := &c.Enemies[i]
			if !u.Riding {
				continue
			}
			v := vsHits(u, 1, dmg(u, 70), hitOf(u), c.Strip)
			if u.Vanish+u.Absorb+u.Reflect == 0 {
				role := 0.9
				switch {
				case u.Healer:
					role = 1.5
				case u.Key:
					role = 1.25
				}
				rv := u.RideVal
				if i != c.Focus {
					rv *= vsUnseatOffFocus // 不是全队正在打的那个：骑宠没了也没人趁势打它，好处要等以后
				}
				v += 0.495 * hitOf(u) * rv * role           // 落马：RAND(0,100) > 50
				if i == c.Focus && u.DmgBare > u.Dmg(100) { // 落的是全队正在打的那个：骑宠的防御、血池一没，这回合后面所有人的每一下都变重
					v += 0.495 * hitOf(u) * float64(c.Mates) * float64(u.DmgBare-u.Dmg(100)) * vsWorth(u)
				}
			}
			if i != c.Focus {
				v *= vsSpreadBias
			}
			if v > best {
				best, bi = v, i
			}
		}
		if math.IsInf(best, -1) {
			return 0, 0, false // 没人骑着
		}
		return best, bi, true
	case "PETSKILL_Guardian":
		if !c.OwnerAlive || c.GuardTaken {
			return 0, 0, false
		}
		own := vsHits(foc, 1, dmg(foc, 80), hitOf(foc), c.Strip)
		// 忠犬把主人要挨的那一下换成我来挨：伤害没少，但挨在我这条血池上（人宠是两条血池，主人倒了要占别人一回合去复活，
		// 奶妈倒了更是没人补血），所以主人是奶妈时每一点替挡的伤害值半条以上（vsGuardKeep），别的人物值一小半；
		// 主人这回合有可能被打倒（血低、又被集火）时再加一份；我自己也快倒了就要扣
		hits := c.OwnerHitP * (1 + c.OwnerHitP) // 被集火时约 1.4 下
		keep := vsGuardKeepHuman
		if c.OwnerHealer {
			keep = vsGuardKeepHealer
		}
		bonus := keep * hits * c.OwnerInc
		if float64(c.OwnerHP) <= c.OwnerInc*1.6 {
			bonus += 0.5 * float64(c.OwnerMaxHP) * c.OwnerHitP
		}
		if float64(c.HP) <= c.Incoming(100)*1.6 {
			bonus -= 0.4 * float64(c.MaxHP) * c.OwnerHitP
		}
		return own + bonus, c.Focus, true
	case "PETSKILL_DamageToHp", "PETSKILL_DamageToHp2":
		atk := 100.0
		parts := strings.Split(opt, "|") // 嗜血 "30|50"（攻击力下降 | 吸血 %，攻击力下降引擎没生效）；浴血狂袭 "50"
		pct := vsOptNum(" "+parts[len(parts)-1], " ", 0)
		if sk.Func == "PETSKILL_DamageToHp2" {
			atk = 120
		}
		missing := float64(c.MaxHP - c.HP)
		sc, i := over(func(u *vsUnit) float64 {
			d := dmg(u, atk)
			v := vsHits(u, 1, d, hitOf(u), c.Strip)
			if u.Vanish+u.Absorb+u.Reflect == 0 {
				heal := math.Min(d*pct/100*hitOf(u), missing)
				v += heal * (1 + (1 - float64(c.HP)/float64(max(1, c.MaxHP))))
			}
			return v
		})
		return sc, i, true
	case "PETSKILL_EarthRound":
		mult := 1 + vsOptNum(opt, "攻%", 90)/100
		next := vsHits(foc, 1, dmg(foc, 100)*mult, hitOf(foc), c.Strip)
		avoid := c.HitP*c.Incoming(100)*0.6 + lethal(0)
		return (0.9*next + avoid) / 2, c.Focus, true // 两回合才出一次手：算平均到这一回合
	case "PETSKILL_NoGuard":
		dodge, ctr := vsOptNum(opt, "避%", 0)/100, vsOptNum(opt, "击%", 0)/100
		avoid := c.HitP * c.Incoming(100) * math.Min(0.75, dodge)
		counter := c.HitP * math.Min(1, ctr+0.25) * 0.75 * dn
		return avoid + counter + lethal(0)*math.Min(0.75, dodge), c.Focus, true
	case "PETSKILL_NormalGuard":
		return c.HitP*c.Incoming(100)*(1-vsGuardCut) + lethal(0)*(1-vsGuardCut), c.Focus, true
	case "PETSKILL_StatusChange":
		st := 0
		for k, ch := range cloneStatusChar {
			if strings.Contains(opt, ch) && (st == 0 || strings.Index(opt, ch) < strings.Index(opt, cloneStatusChar[st])) {
				st = k
			}
		}
		if st == 0 {
			return 0, 0, false
		}
		turns := int(vsOptNum(opt, "turn", 3)) + 1
		atk := 100 + vsOptNum(opt, "攻%", 0)
		sc, i := over(func(u *vsUnit) float64 {
			v := vsHits(u, 1, dmg(u, atk), hitOf(u), c.Strip)
			if u.Status == 0 && u.Vanish+u.Absorb+u.Reflect == 0 {
				isFocus := u.Slot == foc.Slot
				v += hitOf(u) * u.StatusPct(st) / 100 * vsStatusValue(u, st, turns, isFocus)
			}
			return v
		})
		return sc, i, true
	case "PETSKILL_SetMagicPet":
		if !strings.HasSuffix(strings.TrimSpace(opt), "HP") {
			return 0, 0, false // 其余加成类引擎里没有数值效果（vsDeadSkills）；风之吹息 / 束缚只改闪避，这里不打分
		}
		parts := strings.Split(opt, "|")
		if len(parts) < 3 {
			return 0, 0, false
		}
		heal := vsOptNum(" "+parts[1], " ", 0)
		sum := 0.0
		for _, m := range c.AllyMiss {
			sum += math.Min(heal, m)
		}
		return sum, c.Focus, true
	case "PETSKILL_BattleTearDamage":
		pct := vsOptNum(" "+opt, " ", 0) / 100
		sc, i := over(func(u *vsUnit) float64 {
			d := dmg(u, 90)
			if u.Vanish+u.Absorb+u.Reflect > 0 {
				return vsHits(u, 1, d, hitOf(u), c.Strip) // 有光镜守时没有加成
			}
			if u.miss() <= 0 {
				return 0 // 满血：整下无伤害
			}
			return vsHits(u, 1, d+pct*u.miss(), hitOf(u), c.Strip)
		})
		return sc, i, true
	case "PETSKILL_Gyrate":
		atk := 100 + vsOptNum(opt, "攻%", -50)
		rows := map[int]float64{}
		pick := map[int]int{}
		for i := range c.Enemies {
			u := &c.Enemies[i]
			rows[u.Row] += vsHits(u, 1, dmg(u, atk), hitOf(u), c.Strip)
			if _, ok := pick[u.Row]; !ok || i == c.Focus {
				pick[u.Row] = i
			}
		}
		best, bi := math.Inf(-1), c.Focus
		for r, v := range rows {
			if v > best || v == best && pick[r] < bi {
				best, bi = v, pick[r]
			}
		}
		return best, bi, true
	case "PETSKILL_ChargeAttack":
		n := math.Max(1, vsOptNum(" "+opt, " ", 1))
		atk := 100 + vsOptNum(opt, "攻%", 0)
		sum := 0.0
		for i := range c.Enemies { // 释放时目标随机：取所有敌人的平均
			u := &c.Enemies[i]
			sum += vsHits(u, 1, dmg(u, atk), hitOf(u), c.Strip)
		}
		return sum / float64(len(c.Enemies)) / n * vsChargePenalty, c.Focus, true
	case "PETSKILL_SpeedyAttack":
		cost := math.Min(1, c.HitP+vsCounterRisk) * (c.Incoming(70) - c.Incoming(100))
		sc, i := over(func(u *vsUnit) float64 {
			d := dmg(u, 100)
			v := vsHits(u, 1, d, hitOf(u), c.Strip)
			if d*hitOf(u) >= float64(u.HP+u.RideHP) {
				v += u.Out // 抢先打倒它：它这回合就不动手了
			} else {
				v += 0.1 * d
			}
			return v - cost
		})
		return sc, i, true
	}
	return 0, 0, false
}
