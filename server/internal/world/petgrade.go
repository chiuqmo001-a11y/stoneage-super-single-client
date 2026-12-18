package world

import (
	"fmt"
	"math"
	"sync"

	"sa/server/internal/data"
)

// petgrade.go：宠物成长率与六档评级（用户 2026-11-29 ~ 11-30 定稿，取代 11-28 的「Alloc 差值五档」）。全游戏只有这一处实现：
// 服务端算好成长率与档位，随宠物资料（proto.PetExt.Rate / Grade）发给客户端，客户端只显示、不再自己算。
//
// 成长率 = （现在的攻 + 防 + 敏 − 1 级时的攻 + 防 + 敏）÷（等级 − 1）。体力不算；三围是不含装备、图鉴、庄园等加成的裸值
// （battle.Derive 的换算，不取整，和宠物扩展资料里的「实测成长」同一个换算）。
//   - 自己从 1 级养的（孵蛋、兑换、转生出来的：GetLevel = 1 且有出生记录 Born；拍卖行买来的另有 Lv1 记录）用它自己 1 级的数；
//   - 野外抓来、不是 1 级的，以及旧存档里 1 级到手却没有出生记录的，一律用「这种宠物平均的 1 级三围」：
//     模板标准成长属性 + 平均 2.5 点（出生时随机分的 10 点），乘 InitNum，再换算三围；
//   - 1 级的宠物没有成长率、没有评级（显示「—」）；升到 2 级开始有。
//
// 评级六档，由低到高：垃圾、次品、普通、上等、极品、超极品。把成长率拿去对「这种宠物、这个转数」的五条线（petLines）。
// 线是程序用真实公式算出来的，不手填；玛蕾菲雅不评级。
//
// 线怎么算（全部确定性：同样的资料每次算出同样的线，不用随机数）：
//   - 0 转：出生四项成长属性（Alloc）各在模板标准值上 ±2，625 种机率一样；档次 = data.EnemyRank（看模板标准值总和）；
//     每种练满后的平均成长率 = 每级四项成长的数学期望换算三围（升级公式：每项 int((Alloc + 随机分的 10 点) × 档次倍率)，
//     倍率在 rankRand 范围里等机率随机；每项取整会少半点，所以线用精确的期望，不用「（成长属性 + 2.5）× 平均倍率」的近似，
//     后者比真实养出来的高约 0.0175）。取第 10 / 30 / 70 / 90 / 98 百分位做五条线（垃圾 10%、次品 20%、普通 40%、上等 20%、极品 8%、超极品 2%）。
//   - 1 转：父本是 0 转的 625 种（机率一样），配满石玛蕾菲雅（四项各 50）、130 级去转（petTransWork），转后四项各 ±2（625 种），
//     按合计定档次（petReborn 的 130 / 100 / 95 / 85 / 80），共 625 × 625 种，取第 5 / 20 / 55 / 85 / 97 百分位（垃圾 5%、次品 15%、普通 35%、上等 30%、极品 12%、超极品 3%）。
//   - 2 转：同样往上接：父本用 1 转的结果分布（按个数加权），配满石的二转玛蕾菲雅、130 级，百分位同 1 转。
//   - 百分位取法：把所有结果按成长率排好（每个结果算它的个数），第 p 百分位 = 排好后第 (N−1)×p/100 位，落在两位之间时线性内插（numpy 的默认算法）；
//     成长率先量化到 1e-5 再数个数，所以结果与计算顺序无关。
//   - 数据结构按（宠物模板，转数）取线（petLines），算过的存起来；用到时才算（0 转约 1 毫秒、1 转约 0.1 秒、2 转约 1 秒），不拖慢开服。
//     线只取决于模板的四项标准值与转数，所以内部实际按（四项标准值，转数）去重。

// 六档的名字，下标 0..5 由低到高。
const (
	gradeTrash  = iota // 垃圾
	gradeLow           // 次品
	gradeNormal        // 普通
	gradeUpper         // 上等
	gradeTop           // 极品
	gradeSuper         // 超极品
	petGradeN
)

var petGradeNames = [petGradeN]string{"垃圾", "次品", "普通", "上等", "极品", "超极品"}

// petGradeName 档位下标 → 档名（越界回空）。
func petGradeName(g int) string {
	if g < 0 || g >= petGradeN {
		return ""
	}
	return petGradeNames[g]
}

// petGradeFromName 档名 → 档位下标，不认识回 -1。
func petGradeFromName(s string) int {
	for i, n := range petGradeNames {
		if n == s {
			return i
		}
	}
	return -1
}

// 五条线对应的百分位：0 转一组，1 转与 2 转一组。
var (
	petLinePct0 = [5]int{10, 30, 70, 90, 98}
	petLinePct1 = [5]int{5, 20, 55, 85, 97}
)

// 三围（攻 + 防 + 敏）对体腕耐敏的系数：攻 = 腕 + 耐×0.1 + 体×0.1 + 敏×0.05，防 = 耐 + 腕×0.1 + 体×0.1 + 敏×0.05，敏 = 敏；
// 三项相加：体 0.2、腕 1.1、耐 1.1、敏 1.1（体力只通过 0.1 的那部分影响攻防，它自己的血不算）。
var petRateCoef = [4]float64{0.2, 1.1, 1.1, 1.1}

// petRateOf 把体腕耐敏（原版内部单位，×100）换成三围之和（攻 + 防 + 敏，不取整）。
func petRateOf(v [4]float64) float64 {
	return petRateCoef[0]*v[0] + petRateCoef[1]*v[1] + petRateCoef[2]*v[2] + petRateCoef[3]*v[3]
}

// ---------------- 每级成长的数学期望 ----------------

const gainTabLo, gainTabHi = -16, 300 // 成长属性（Alloc 一项）查表范围；超出的直接算

var (
	gainTabOnce sync.Once
	gainTab     [6][gainTabHi - gainTabLo + 1]float64
	binom10     [11]float64 // 10 点随机分到四项，落在某一项上的点数 ~ 二项分布(10, 1/4)
)

// gainExpect 是 petLevelUp 里一项每级成长（体腕耐敏内部单位）的精确期望：
// E[max(0, int((a + 点数) × f))]，点数 ~ B(10, 1/4)，f = (lo..hi)/100 等机率；浮点算法与 petLevelUp 完全一样。
func gainExpect(rank, a int) float64 {
	gainTabOnce.Do(func() {
		c := [11]float64{1, 10, 45, 120, 210, 252, 210, 120, 45, 10, 1}
		for i := range binom10 {
			binom10[i] = c[i] * math.Pow(0.25, float64(i)) * math.Pow(0.75, float64(10-i))
		}
		for r := range gainTab {
			for i := range gainTab[r] {
				gainTab[r][i] = gainExpectCalc(r, gainTabLo+i)
			}
		}
	})
	if a >= gainTabLo && a <= gainTabHi {
		return gainTab[clampRank(rank)][a-gainTabLo]
	}
	return gainExpectCalc(clampRank(rank), a)
}

func clampRank(r int) int {
	if r < 0 || r > 5 {
		return 0
	}
	return r
}

func gainExpectCalc(rank, a int) float64 {
	lo, hi := rankRand[rank][0], rankRand[rank][1]
	sum := 0.0
	for m := lo; m <= hi; m++ {
		f := float64(m) * 0.01
		for par, pr := range binom10 {
			sum += pr * float64(max(0, int(float64(a)*f+float64(par)*f)))
		}
	}
	return sum / float64(hi-lo+1)
}

// petRateExpect 是一只宠物（成长属性 alloc、档次 rank）每级成长率的期望（三围之和 ÷ 100，显示单位）。
func petRateExpect(alloc [4]int, rank int) float64 {
	s := 0.0
	for k, a := range alloc {
		s += petRateCoef[k] * gainExpect(rank, a)
	}
	return s / 100
}

// petRankOfTransSum 是 petReborn 按转后四项合计定档次（130 / 100 / 95 / 85 / 80）。
func petRankOfTransSum(sum int) int {
	for i, lo := range [5]int{130, 100, 95, 85, 80} {
		if sum >= lo {
			return i
		}
	}
	return 5
}

// ---------------- 五条线 ----------------

type petLineKey struct {
	base  [4]int
	trans int
}

var petLineCache sync.Map // petLineKey → *[5]float64

const (
	petRateQuant = 100000 // 成长率量化到 1e-5
	petRateBins  = 2_000_000
	petMMFull    = 50 // 满石玛蕾菲雅每项成长属性
	petMMTransLv = 130
)

// petComputeLines 算（四项标准值，转数）的五条线。转数 >= 2 都按 2 转算（宠物最多转两次）。
func petComputeLines(base [4]int, trans int) [5]float64 {
	hist, total := petRateHist(base, trans)
	return petLinesFromHist(hist, total, trans)
}

// petRateHist 数出（四项标准值，转数）所有结果的每级成长率分布：下标 = 成长率 × 1e5 取整，值 = 这个成长率有几个结果。
func petRateHist(base [4]int, trans int) (hist []uint64, total uint64) {
	trans = max(0, min(2, trans))
	rank0 := data.EnemyRank(&data.EnemyTemp{Base: base})
	type ent struct {
		alloc [4]int
		rank  int
		n     uint64
	}
	// 0 转出生：四项各 ±2
	var cur []ent
	for a := -2; a <= 2; a++ {
		for b := -2; b <= 2; b++ {
			for c := -2; c <= 2; c++ {
				for d := -2; d <= 2; d++ {
					cur = append(cur, ent{[4]int{base[0] + a, base[1] + b, base[2] + c, base[3] + d}, rank0, 1})
				}
			}
		}
	}
	hist = make([]uint64, petRateBins)
	add := func(alloc [4]int, rank int, n uint64) {
		bin := int(math.Round(petRateExpect(alloc, rank) * petRateQuant))
		bin = max(0, min(petRateBins-1, bin))
		hist[bin] += n
		total += n
	}
	mm := [4]int{petMMFull, petMMFull, petMMFull, petMMFull}
	// 转生一次：父本 → 满石玛蕾菲雅 + 130 级 → petTransWork → 转后四项各 ±2 → 按合计定档次
	reborn := func(alloc [4]int, rank, tran int, emit func(a [4]int, rank int)) {
		work := petTransWork(mm, alloc, petMMTransLv, rank, tran)
		for a := -2; a <= 2; a++ {
			for b := -2; b <= 2; b++ {
				for c := -2; c <= 2; c++ {
					for d := -2; d <= 2; d++ {
						ch := [4]int{max(0, work[0]+a), max(0, work[1]+b), max(0, work[2]+c), max(0, work[3]+d)}
						emit(ch, petRankOfTransSum(ch[0]+ch[1]+ch[2]+ch[3]))
					}
				}
			}
		}
	}
	for t := 0; t < trans; t++ {
		last := t == trans-1
		next := map[[5]int]uint64{}
		for _, e := range cur {
			e := e
			reborn(e.alloc, e.rank, t, func(a [4]int, rank int) {
				if last {
					add(a, rank, e.n)
				} else {
					next[[5]int{a[0], a[1], a[2], a[3], rank}] += e.n
				}
			})
		}
		if !last {
			cur = cur[:0]
			for k, n := range next {
				cur = append(cur, ent{[4]int{k[0], k[1], k[2], k[3]}, k[4], n})
			}
		}
	}
	if trans == 0 {
		for _, e := range cur {
			add(e.alloc, e.rank, e.n)
		}
	}
	return hist, total
}

// petLinesFromHist 从成长率分布取五条线（百分位见文件开头的说明）。
func petLinesFromHist(hist []uint64, total uint64, trans int) [5]float64 {
	pct := petLinePct0
	if trans > 0 {
		pct = petLinePct1
	}
	// 第 p 百分位：排好后第 (N−1)×p/100 位，两位之间线性内插
	at := func(idx uint64) float64 { // 第 idx 位（从 0 起）的成长率
		var acc uint64
		for bin, n := range hist {
			acc += n
			if acc > idx {
				return float64(bin) / petRateQuant
			}
		}
		return float64(petRateBins-1) / petRateQuant
	}
	var out [5]float64
	for i, p := range pct {
		num := (total - 1) * uint64(p)
		lo, rem := num/100, num%100
		v := at(lo)
		if rem > 0 && lo+1 < total {
			v += (at(lo+1) - v) * float64(rem) / 100
		}
		out[i] = v
	}
	return out
}

// petLinesOf 取（模板，转数）的五条线；没有模板资料回 nil。
func (w *World) petLinesOf(tempNo, trans int) *[5]float64 {
	if w.game == nil || w.game.Battle == nil {
		return nil
	}
	t := w.game.Battle.Temps[tempNo]
	if t == nil {
		return nil
	}
	return petLinesFor(t.Base, trans)
}

func petLinesFor(base [4]int, trans int) *[5]float64 {
	key := petLineKey{base, max(0, min(2, trans))}
	if v, ok := petLineCache.Load(key); ok {
		return v.(*[5]float64)
	}
	l := petComputeLines(key.base, key.trans)
	v, _ := petLineCache.LoadOrStore(key, &l)
	return v.(*[5]float64)
}

// petGradeByRate 把成长率对到五条线上：不到第一条垃圾，过了第五条超极品（刚好在线上算高的一档）。
func petGradeByRate(l *[5]float64, rate float64) int {
	g := 0
	for g < 5 && rate >= l[g] {
		g++
	}
	return g
}

// ---------------- 一只宠物的成长率与评级 ----------------

// petBornRate 是这只宠物 1 级时的三围之和（内部单位）：自己从 1 级养的用出生记录，其余用这种宠物的平均值。
func petBornRate(p *Pet, t *data.EnemyTemp) float64 {
	if p.Lv1 != nil {
		return petRateOf([4]float64{float64(p.Lv1[0]), float64(p.Lv1[1]), float64(p.Lv1[2]), float64(p.Lv1[3])})
	}
	if p.GetLevel == 1 && p.Born != nil {
		return petRateOf([4]float64{float64(p.Born[0]), float64(p.Born[1]), float64(p.Born[2]), float64(p.Born[3])})
	}
	var avg [4]float64
	for k := range avg {
		avg[k] = float64(t.InitNum) * (float64(t.Base[k]) + 2.5)
	}
	return petRateOf(avg)
}

// petGrowthRate 是这只宠物现在的成长率（三围每级成长，显示单位）。1 级、没有模板资料时 ok = false。
func (w *World) petGrowthRate(p *Pet) (rate float64, ok bool) {
	if p == nil || p.Level < 2 || w.game == nil || w.game.Battle == nil {
		return 0, false
	}
	t := w.game.Battle.Temps[p.TempNo]
	if t == nil {
		return 0, false
	}
	now := petRateOf([4]float64{float64(p.Vital), float64(p.Str), float64(p.Tgh), float64(p.Dex)})
	return (now - petBornRate(p, t)) / float64(p.Level-1) / 100, true
}

// petRateAtLeast 是成长率够不够某个门槛（觉醒等凭「成长率 ≥ 某数」的条件用）；1 级没有成长率，一律不够。
func (w *World) petRateAtLeast(p *Pet, min float64) bool {
	r, ok := w.petGrowthRate(p)
	return ok && r >= min
}

// petRawGrade 是成长率直接对线得到的档位（不带防跳动的记忆）。玛蕾菲雅、1 级、没有资料的宠物 ok = false。
func (w *World) petRawGrade(p *Pet) (g int, ok bool) {
	if isMarefia(p) {
		return 0, false
	}
	rate, ok := w.petGrowthRate(p)
	if !ok {
		return 0, false
	}
	l := w.petLinesOf(p.TempNo, p.Trans)
	if l == nil {
		return 0, false
	}
	return petGradeByRate(l, rate), true
}

// petGradeBuffer 是换档要多越过线的缓冲：升了 n 级的平均成长率的波动是 σ/√n，升一级的标准差 σ ≈ 0.16（petgrade_test.go 用真实升级公式实测），
// 缓冲取 σ/√n（petGradeBufK = σ）。原先建议的一半（0.08）实测贴线的宠物连升 80 级，约 10%~17% 会来回换档超过一次；取 0.16 以后降到 1% 以下，
// 平均整段只换 1 次档左右。
func petGradeBuffer(levels int) float64 {
	return petGradeBufK / math.Sqrt(float64(max(1, levels)))
}

var petGradeBufK = 0.16

// petGradeStable 是带记忆的档位：宠物身上记着上次显示的档（Pet.GradeMark），要换档，成长率得越过线再多出一个缓冲，
// 贴着线的宠物才不会每升一级就在两档之间跳。没有记忆（旧存档、刚到手）时直接用对线的结果。
func (w *World) petGradeStable(p *Pet, mark int) (g int, ok bool) {
	raw, ok := w.petRawGrade(p)
	if !ok {
		return 0, false
	}
	if mark <= 0 || mark > petGradeN {
		return raw, true
	}
	rate, _ := w.petGrowthRate(p)
	l := w.petLinesOf(p.TempNo, p.Trans)
	buf := petGradeBuffer(p.Level - 1)
	g = mark - 1
	for g < raw && rate >= l[g]+buf {
		g++
	}
	for g > raw && rate < l[g-1]-buf {
		g--
	}
	return g, true
}

// petGrade 是显示给玩家的档位（带防跳动的记忆）。
func (w *World) petGrade(p *Pet) (int, bool) {
	if p == nil {
		return 0, false
	}
	return w.petGradeStable(p, p.GradeMark)
}

// petGradeRemember 升级之后更新宠物身上记着的档位。prev 是升级之前显示的档（-1 = 之前没有）。
func (w *World) petGradeRemember(p *Pet, prev int) {
	if isMarefia(p) {
		p.GradeMark = 0
		return
	}
	mark := 0
	if prev >= 0 {
		mark = prev + 1
	}
	if g, ok := w.petGradeStable(p, mark); ok {
		p.GradeMark = g + 1
	} else {
		p.GradeMark = 0
	}
}

// petPotentialGrade 是一只宠物练满后的预期档位（由成长属性 Alloc 与档次定，玩家看不到；拍卖行造货、定价用）：
// 把「Alloc 与档次对应的每级成长率期望」拿去对线。没有模板资料时 ok = false。
func (w *World) petPotentialGrade(p *Pet) (int, bool) {
	if isMarefia(p) {
		return 0, false
	}
	l := w.petLinesOf(p.TempNo, p.Trans)
	if l == nil {
		return 0, false
	}
	return petGradeByRate(l, petRateExpect(p.Alloc, p.Rank)), true
}

// petLv1Grade 是 1 级宠物照「1 级四围」估的档位（用户 2026-11-29 定：拍卖行的 1 级货按 1 级四围定价）。
// 只用玩家看得到的东西：1 级的体腕耐敏 ÷ 这种宠物的初始成长次数 = 每项的成长点（成长属性 + 出生时随机分到的那几点，
// 平均每项 2.5 点），乘上档次的平均倍率就是照 1 级四围估出来的每级成长率，再拿去对同一套线。
// 档次也只从看得到的推：0 转是这种宠物固定的；转生过的照 1 级四围的合计（减掉随机的 10 点）按 130 / 100 / 95 / 85 / 80 定。
// 不是 1 级、玛蕾菲雅、没有资料时 ok = false。
func (w *World) petLv1Grade(p *Pet) (int, bool) {
	if p == nil || p.Level != 1 || isMarefia(p) || w.game == nil || w.game.Battle == nil {
		return 0, false
	}
	t := w.game.Battle.Temps[p.TempNo]
	l := w.petLinesOf(p.TempNo, p.Trans)
	if t == nil || l == nil || t.InitNum <= 0 {
		return 0, false
	}
	per := [4]float64{float64(p.Vital), float64(p.Str), float64(p.Tgh), float64(p.Dex)}
	sum := 0.0
	for k := range per {
		per[k] /= float64(t.InitNum)
		sum += per[k]
	}
	rank := data.EnemyRank(t)
	if p.Trans > 0 {
		rank = petRankOfTransSum(int(math.Round(sum)) - 10)
	}
	f := float64(rankRand[rank][0]+rankRand[rank][1]) / 2 * 0.01
	// 每级四项各取整，平均各少半点（和线的校准同一个口径）
	rate := (petRateOf(per)*f - 0.5*(petRateCoef[0]+petRateCoef[1]+petRateCoef[2]+petRateCoef[3])) / 100
	return petGradeByRate(l, rate), true
}

// petGradeText 是评级的文字：1 级、玛蕾菲雅、没有资料都写「—」。
func (w *World) petGradeText(p *Pet) string {
	if g, ok := w.petGrade(p); ok {
		return petGradeName(g)
	}
	return "—"
}

// petRateText 是成长率的文字（两位小数），1 级写「—」。
func (w *World) petRateText(p *Pet) string {
	if r, ok := w.petGrowthRate(p); ok {
		return fmtRate(r)
	}
	return "—"
}

func fmtRate(r float64) string {
	return fmt.Sprintf("%.2f", r)
}

// petIsTopGrade 是不是极品档（极品或超极品；悬赏每周收）。
func (w *World) petIsTopGrade(p *Pet) bool {
	g, ok := w.petGrade(p)
	return ok && g >= gradeTop
}

// petIsUpperGrade 是不是上等以上（上等、极品、超极品；悬赏每日收）。
func (w *World) petIsUpperGrade(p *Pet) bool {
	g, ok := w.petGrade(p)
	return ok && g >= gradeUpper
}
