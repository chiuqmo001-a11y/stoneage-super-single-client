package world

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"sa/server/internal/data"
)

// 宠物成长率与六档评级（petgrade.go，2026-11-29 ~ 11-30 定稿）的测试。

// 测试用：成长率（旧测试里叫总成长）。
func (w *World) petGrowthSum(p *Pet) float64 {
	r, _ := w.petGrowthRate(p)
	return r
}

// testSetGrade 把一只（等级已设好、GetLevel=1 且有出生记录的）宠物的体腕耐敏改成：每级成长刚好落在 grade 这一档的中间。
func (w *World) testSetGrade(t *testing.T, pt *Pet, grade int) {
	t.Helper()
	l := w.petLinesOf(pt.TempNo, pt.Trans)
	if l == nil {
		t.Fatalf("没有模板 %d 的线", pt.TempNo)
	}
	var target float64
	switch grade {
	case gradeTrash:
		target = l[0] - 0.3
	case gradeSuper:
		target = l[4] + 0.3
	default:
		target = (l[grade-1] + l[grade]) / 2
	}
	inc := target * 100 / (petRateCoef[0] + petRateCoef[1] + petRateCoef[2] + petRateCoef[3])
	n := float64(pt.Level - 1)
	if pt.Born == nil {
		t.Fatal("测试宠物要有出生记录")
	}
	pt.Vital = pt.Born[0] + int(inc*n)
	pt.Str = pt.Born[1] + int(inc*n)
	pt.Tgh = pt.Born[2] + int(inc*n)
	pt.Dex = pt.Born[3] + int(inc*n)
	pt.GradeMark = 0
	if g, ok := w.petGrade(pt); !ok || g != grade {
		t.Fatalf("造宠物失败：档位 %d（ok=%v），要 %d；线 %v", g, ok, grade, *l)
	}
}

// ---------------- 五条线：对照用户用真实公式算的参考值 ----------------

// 参考值（用户 2026-11-30 给的，未做「取整少半点」校准）：0 转、1 转各 最低~最高 + 五条线。
var petLineRefs = []struct {
	temp          int
	min0, max0    float64
	l0            [5]float64
	min1, max1    float64
	l1            [5]float64
	pinned0, pin1 [5]float64 // 校准后的线（钉住，误差 0.002 内）
}{
	{304, 4.53, 5.20, [5]float64{4.70, 4.80, 4.94, 5.03, 5.13}, 5.19, 6.34, [5]float64{5.56, 5.71, 5.89, 6.05, 6.16},
		[5]float64{4.684, 4.779, 4.921, 5.016, 5.111}, [5]float64{5.540, 5.693, 5.876, 6.030, 6.139}},
	{94, 4.39, 5.05, [5]float64{4.55, 4.65, 4.79, 4.89, 4.98}, 5.04, 6.30, [5]float64{5.41, 5.57, 5.75, 5.93, 6.06},
		[5]float64{4.536, 4.632, 4.774, 4.869, 4.964}, [5]float64{5.396, 5.550, 5.738, 5.911, 6.040}},
	{777, 5.04, 5.71, [5]float64{5.21, 5.30, 5.45, 5.54, 5.64}, 5.67, 6.87, [5]float64{5.92, 6.03, 6.18, 6.35, 6.50},
		[5]float64{5.192, 5.287, 5.429, 5.524, 5.619}, [5]float64{5.904, 6.009, 6.166, 6.337, 6.484}},
	{252, 3.70, 4.37, [5]float64{3.87, 3.96, 4.11, 4.20, 4.30}, 4.40, 5.72, [5]float64{4.84, 4.99, 5.17, 5.34, 5.47},
		[5]float64{3.852, 3.947, 4.090, 4.185, 4.280}, [5]float64{4.822, 4.970, 5.154, 5.322, 5.451}},
	{968, 5.32, 5.98, [5]float64{5.48, 5.58, 5.72, 5.82, 5.91}, 5.84, 7.05, [5]float64{6.12, 6.24, 6.42, 6.60, 6.74},
		[5]float64{5.467, 5.562, 5.705, 5.800, 5.895}, [5]float64{6.099, 6.223, 6.403, 6.579, 6.721}},
}

// 校准量：实际养出来的平均值比「（成长属性 + 2.5）× 平均倍率」低约 0.0175（每级四项各少半点，换算三围后 1.75 个百分点）。
const petRateCalib = 0.0175

func histMinMax(hist []uint64) (lo, hi float64) {
	first := true
	for bin, n := range hist {
		if n == 0 {
			continue
		}
		v := float64(bin) / petRateQuant
		if first {
			lo, first = v, false
		}
		hi = v
	}
	return
}

func TestPetLinesMatchReference(t *testing.T) {
	_, _, g := setup(t)
	for _, ref := range petLineRefs {
		tp := g.Battle.Temps[ref.temp]
		if tp == nil {
			t.Fatalf("没有模板 %d", ref.temp)
		}
		for trans, c := range []struct {
			lo, hi float64
			line   [5]float64
			pinned [5]float64
		}{{ref.min0, ref.max0, ref.l0, ref.pinned0}, {ref.min1, ref.max1, ref.l1, ref.pin1}} {
			hist, total := petRateHist(tp.Base, trans)
			lines := petLinesFromHist(hist, total, trans)
			lo, hi := histMinMax(hist)
			// 参考值是未校准的口径：我们的值加上校准量以后应在 0.01 内
			if math.Abs(lo+petRateCalib-c.lo) > 0.01 || math.Abs(hi+petRateCalib-c.hi) > 0.01 {
				t.Errorf("%s %d 转：最低~最高 %.3f~%.3f（+校准 %.3f），参考 %.2f~%.2f", tp.Name, trans, lo, hi, petRateCalib, c.lo, c.hi)
			}
			for i := range lines {
				if math.Abs(lines[i]+petRateCalib-c.line[i]) > 0.01 {
					t.Errorf("%s %d 转第 %d 条线 %.3f（+校准 %.3f），参考 %.2f", tp.Name, trans, i+1, lines[i], petRateCalib, c.line[i])
				}
				if math.Abs(lines[i]-c.pinned[i]) > 0.002 {
					t.Errorf("%s %d 转第 %d 条线 %.4f，钉住的是 %.3f", tp.Name, trans, i+1, lines[i], c.pinned[i])
				}
			}
		}
	}
}

// 六档占比接近规定的比例：0 转 10 / 20 / 40 / 20 / 8 / 2，1 转与 2 转 5 / 15 / 35 / 30 / 12 / 3。
func TestPetLinesShares(t *testing.T) {
	_, _, g := setup(t)
	want := [3][6]float64{{10, 20, 40, 20, 8, 2}, {5, 15, 35, 30, 12, 3}, {5, 15, 35, 30, 12, 3}}
	for _, tn := range []int{304, 94, 777, 252, 968, 191} {
		tp := g.Battle.Temps[tn]
		if tp == nil {
			continue
		}
		for trans := 0; trans <= 2; trans++ {
			hist, total := petRateHist(tp.Base, trans)
			lines := petLinesFromHist(hist, total, trans)
			var cnt [6]uint64
			for bin, n := range hist {
				if n > 0 {
					cnt[petGradeByRate(&lines, float64(bin)/petRateQuant)] += n
				}
			}
			tol := 1.5
			if trans > 0 {
				tol = 0.6
			}
			for i := range cnt {
				share := float64(cnt[i]) * 100 / float64(total)
				if math.Abs(share-want[trans][i]) > tol {
					t.Errorf("%s %d 转 %s 占 %.2f%%，应约 %.0f%%", tp.Name, trans, petGradeNames[i], share, want[trans][i])
				}
			}
			// 线递增
			for i := 1; i < 5; i++ {
				if lines[i] <= lines[i-1] {
					t.Errorf("%s %d 转线不递增：%v", tp.Name, trans, lines)
				}
			}
		}
	}
}

// 线是确定的（同样的资料每次算出同样的线）、按（模板，转数）取、算过会存起来；转数不同是不同的尺；占位的空模板不会混进别的模板的线。
func TestPetLinesDeterministicAndKeyed(t *testing.T) {
	w, _, g := setup(t)
	tp := g.Battle.Temps[304]
	a, b := petComputeLines(tp.Base, 1), petComputeLines(tp.Base, 1)
	if a != b {
		t.Fatalf("同样的资料两次算出不同的线：%v %v", a, b)
	}
	l0, l1, l2 := w.petLinesOf(304, 0), w.petLinesOf(304, 1), w.petLinesOf(304, 2)
	if l0 == nil || l1 == nil || l2 == nil || *l0 == *l1 || *l1 == *l2 {
		t.Fatalf("0 / 1 / 2 转应各有一把尺：%v %v %v", l0, l1, l2)
	}
	if w.petLinesOf(304, 1) != l1 {
		t.Error("算过的线应存起来（同一个指针）")
	}
	if *w.petLinesOf(304, 5) != *l2 {
		t.Error("转数超过 2 按 2 转算")
	}
	if w.petLinesOf(99999999, 0) != nil {
		t.Error("没有模板就没有线")
	}
}

// ---------------- 校准：用真实升级公式养出来的平均值与单级标准差 ----------------

func TestPetRateCalibrationAndSigma(t *testing.T) {
	w, _, g := setup(t)
	tp := g.Battle.Temps[304]
	alloc := [4]int{tp.Base[0] + 1, tp.Base[1] - 1, tp.Base[2], tp.Base[3] + 2}
	rank := data.EnemyRank(tp)
	w.Do(func() {
		const pets, levels = 120, 139
		var sumRate, sumGain, sumGain2 float64
		n := 0
		for i := 0; i < pets; i++ {
			pt := &Pet{TempNo: 304, Alloc: alloc, Rank: rank, Level: 1, GetLevel: 1, Born: &[4]int{2000, 2000, 2000, 2000}, Vital: 2000, Str: 2000, Tgh: 2000, Dex: 2000}
			for pt.Level < 140 {
				before := petRateOf([4]float64{float64(pt.Vital), float64(pt.Str), float64(pt.Tgh), float64(pt.Dex)})
				pt.Level++
				w.petLevelUp(pt)
				after := petRateOf([4]float64{float64(pt.Vital), float64(pt.Str), float64(pt.Tgh), float64(pt.Dex)})
				d := (after - before) / 100
				sumGain += d
				sumGain2 += d * d
				n++
			}
			r, ok := w.petGrowthRate(pt)
			if !ok {
				t.Fatal("140 级应有成长率")
			}
			sumRate += r
		}
		mean := sumRate / pets
		exp := petRateExpect(alloc, rank)
		if math.Abs(mean-exp) > 0.006 {
			t.Errorf("养到 140 级的平均成长率 %.4f，线用的期望 %.4f，差超过 0.006", mean, exp)
		}
		naive := 0.0
		f := float64(rankRand[rank][0]+rankRand[rank][1]) / 2 * 0.01
		for k, a := range alloc {
			naive += petRateCoef[k] * (float64(a) + 2.5) * f
		}
		naive /= 100
		if diff := naive - mean; diff < 0.0175-0.006 || diff > 0.0175+0.006 {
			t.Errorf("「（成长属性 + 2.5）× 平均倍率」比实养的高 %.4f，应约 0.0175", diff)
		}
		avg := sumGain / float64(n)
		sigma := math.Sqrt(sumGain2/float64(n) - avg*avg)
		if sigma < 0.13 || sigma > 0.19 {
			t.Errorf("升一级的成长率标准差 %.4f，应约 0.16（防跳动的缓冲按它定）", sigma)
		}
		t.Logf("实养平均 %.4f，期望 %.4f，单级标准差 %.4f", mean, exp, sigma)
	})
}

// ---------------- 成长率公式 ----------------

func TestPetGrowthRateFormula(t *testing.T) {
	w, _, g := setup(t)
	tp := g.Battle.Temps[304]
	var avg [4]float64
	for k := range avg {
		avg[k] = float64(tp.InitNum) * (float64(tp.Base[k]) + 2.5)
	}
	avg1 := petRateOf(avg)
	// 自己从 1 级养的：用自己 1 级的数
	own := &Pet{TempNo: 304, Level: 11, GetLevel: 1, Born: &[4]int{3000, 3100, 3200, 3300}, Vital: 3000 + 1000, Str: 3100 + 1000, Tgh: 3200 + 1000, Dex: 3300 + 1000}
	r, ok := w.petGrowthRate(own)
	if !ok || math.Abs(r-petRateCoef[0]*0-(petRateCoef[0]+petRateCoef[1]+petRateCoef[2]+petRateCoef[3])*1000/10/100) > 1e-9 {
		t.Errorf("自己养的：成长率 %.4f", r)
	}
	// 体力不算：只涨体力，成长率只有 0.2 的那一份（体力经 0.1 影响攻防，血本身不算）
	vit := &Pet{TempNo: 304, Level: 11, GetLevel: 1, Born: &[4]int{3000, 3000, 3000, 3000}, Vital: 4000, Str: 3000, Tgh: 3000, Dex: 3000}
	if r, _ := w.petGrowthRate(vit); math.Abs(r-0.2*1000/10/100) > 1e-9 {
		t.Errorf("只涨体力：成长率 %.4f，应为 0.02（体力只通过攻防的 0.1 影响）", r)
	}
	// 野外抓来不是 1 级的：一律用这种宠物平均的 1 级三围，不管它抓到时的数
	wild := &Pet{TempNo: 304, Level: 50, GetLevel: 30, Born: &[4]int{9000, 9000, 9000, 9000}, Vital: 20000, Str: 20000, Tgh: 20000, Dex: 20000}
	r, ok = w.petGrowthRate(wild)
	want := (petRateOf([4]float64{20000, 20000, 20000, 20000}) - avg1) / 49 / 100
	if !ok || math.Abs(r-want) > 1e-9 {
		t.Errorf("野外抓来的：成长率 %.4f，应为 %.4f（用平均 1 级三围）", r, want)
	}
	// 旧存档里 1 级到手但没有出生记录的，也用平均值
	old := &Pet{TempNo: 304, Level: 21, GetLevel: 1, Vital: 5000, Str: 5000, Tgh: 5000, Dex: 5000}
	r, ok = w.petGrowthRate(old)
	want = (petRateOf([4]float64{5000, 5000, 5000, 5000}) - avg1) / 20 / 100
	if !ok || math.Abs(r-want) > 1e-9 {
		t.Errorf("没有出生记录的：成长率 %.4f，应为 %.4f", r, want)
	}
	// 1 级没有成长率、没有评级；2 级开始有
	one := &Pet{TempNo: 304, Level: 1, GetLevel: 1, Born: &[4]int{3000, 3000, 3000, 3000}, Vital: 3000, Str: 3000, Tgh: 3000, Dex: 3000}
	if _, ok := w.petGrowthRate(one); ok {
		t.Error("1 级不该有成长率")
	}
	if _, ok := w.petGrade(one); ok {
		t.Error("1 级不该有评级")
	}
	if w.petGradeText(one) != "—" || w.petRateText(one) != "—" {
		t.Error("1 级显示「—」")
	}
	one.Level = 2
	one.Vital, one.Str, one.Tgh, one.Dex = 3100, 3300, 3200, 3400
	if _, ok := w.petGrade(one); !ok {
		t.Error("2 级开始有评级")
	}
	// 玛蕾菲雅不评级
	mm := &Pet{TempNo: transPetRebel, Level: 50, GetLevel: 1, Born: &[4]int{1000, 1000, 1000, 1000}, Vital: 9000, Str: 9000, Tgh: 9000, Dex: 9000}
	if _, ok := w.petGrade(mm); ok {
		t.Error("玛蕾菲雅不评级")
	}
	if _, ok := w.petGrowthRate(mm); !ok {
		t.Error("玛蕾菲雅有成长率（觉醒的门槛要用）")
	}
	// 没有模板资料
	if _, ok := w.petGrowthRate(&Pet{TempNo: 99999999, Level: 5}); ok {
		t.Error("没有模板资料算不出成长率")
	}
	if _, ok := w.petGrowthRate(nil); ok {
		t.Error("空宠物没有成长率")
	}
}

// 线的两侧：刚好在线上算高的一档；越好档位不会越低。
func TestPetGradeByRate(t *testing.T) {
	l := [5]float64{1, 2, 3, 4, 5}
	cases := []struct {
		r float64
		g int
	}{{0.5, 0}, {0.999, 0}, {1, 1}, {1.5, 1}, {2, 2}, {3, 3}, {4, 4}, {4.999, 4}, {5, 5}, {9, 5}}
	for _, c := range cases {
		if got := petGradeByRate(&l, c.r); got != c.g {
			t.Errorf("成长率 %.3f：档位 %d，应为 %d", c.r, got, c.g)
		}
	}
	if petGradeName(0) != "垃圾" || petGradeName(5) != "超极品" || petGradeName(6) != "" || petGradeFromName("超极品") != 5 || petGradeFromName("较差") != -1 {
		t.Error("档名对不上")
	}
}

// ---------------- 防跳动 ----------------

// 贴着线的宠物（预期成长率正好在线上）连升几十级：档位的方向最多反一次，整段平均只换一次档左右。
func TestPetGradeNoFlipping(t *testing.T) {
	w, _, g := setup(t)
	tp := g.Battle.Temps[304]
	l := petLinesFor(tp.Base, 0)
	rank := data.EnemyRank(tp)
	w.Do(func() {
		for k := 0; k < 5; k++ {
			best, bd := [4]int{}, 9.0
			for a := -2; a <= 2; a++ {
				for b := -2; b <= 2; b++ {
					for c := -2; c <= 2; c++ {
						for d := -2; d <= 2; d++ {
							al := [4]int{tp.Base[0] + a, tp.Base[1] + b, tp.Base[2] + c, tp.Base[3] + d}
							if x := math.Abs(petRateExpect(al, rank) - l[k]); x < bd {
								bd, best = x, al
							}
						}
					}
				}
			}
			if bd > 0.01 {
				t.Fatalf("找不到贴第 %d 条线的成长属性（差 %.4f）", k+1, bd)
			}
			bad, changes := 0, 0
			const runs = 300
			for r := 0; r < runs; r++ {
				pt := &Pet{TempNo: 304, Alloc: best, Rank: rank, Level: 1, GetLevel: 1, Born: &[4]int{1000, 1000, 1000, 1000}, Vital: 1000, Str: 1000, Tgh: 1000, Dex: 1000}
				prev, reversals, last := -1, 0, 0
				for pt.Level < 80 {
					pt.Level++
					w.petLevelUp(pt)
					gr, ok := w.petGrade(pt)
					if !ok {
						continue
					}
					if prev >= 0 && gr != prev {
						changes++
						d := 1
						if gr < prev {
							d = -1
						}
						if last != 0 && d != last {
							reversals++
						}
						last = d
					}
					prev = gr
				}
				if reversals > 1 {
					bad++
				}
			}
			if bad > runs/50 {
				t.Errorf("贴第 %d 条线的宠物连升 79 级：%d / %d 只方向反了超过一次（应在 2%% 以内）", k+1, bad, runs)
			}
			if avg := float64(changes) / runs; avg > 2.0 {
				t.Errorf("贴第 %d 条线的宠物整段平均换了 %.2f 次档，太多了", k+1, avg)
			}
		}
	})
}

// 换档要越过线再多出一个缓冲，缓冲随升级数缩小；没有记忆（旧存档）时直接对线。
func TestPetGradeBufferRule(t *testing.T) {
	w, _, g := setup(t)
	tp := g.Battle.Temps[304]
	l := petLinesFor(tp.Base, 0)
	mk := func(level int, rate float64) *Pet {
		pt := &Pet{TempNo: 304, Level: level, GetLevel: 1, Born: &[4]int{1000, 1000, 1000, 1000}}
		inc := rate * 100 / (petRateCoef[0] + petRateCoef[1] + petRateCoef[2] + petRateCoef[3]) * float64(level-1)
		pt.Vital, pt.Str, pt.Tgh, pt.Dex = 1000+int(inc), 1000+int(inc), 1000+int(inc), 1000+int(inc)
		return pt
	}
	line := l[2]
	buf := petGradeBuffer(20)
	if buf <= petGradeBuffer(80) || petGradeBuffer(1) <= petGradeBuffer(20) {
		t.Error("缓冲应随升级数缩小")
	}
	// 记着是 普通（2）：成长率刚过线（不到缓冲）不升档，过了缓冲才升
	p := mk(21, line+buf*0.5)
	if gr, _ := w.petGradeStable(p, gradeNormal+1); gr != gradeNormal {
		t.Errorf("刚过线没越过缓冲，应还是普通，得到 %s", petGradeName(gr))
	}
	if raw, _ := w.petRawGrade(p); raw != gradeUpper {
		t.Errorf("对线本来是上等，得到 %s", petGradeName(raw))
	}
	p = mk(21, line+buf*1.5)
	if gr, _ := w.petGradeStable(p, gradeNormal+1); gr != gradeUpper {
		t.Errorf("越过缓冲应升到上等，得到 %s", petGradeName(gr))
	}
	// 记着是 上等：落到线下不到缓冲不降
	p = mk(21, line-buf*0.5)
	if gr, _ := w.petGradeStable(p, gradeUpper+1); gr != gradeUpper {
		t.Errorf("落到线下没越过缓冲，应还是上等，得到 %s", petGradeName(gr))
	}
	p = mk(21, line-buf*1.5)
	if gr, _ := w.petGradeStable(p, gradeUpper+1); gr != gradeNormal {
		t.Errorf("越过缓冲应降到普通，得到 %s", petGradeName(gr))
	}
	// 没有记忆：直接对线
	p = mk(21, line+0.02)
	if gr, _ := w.petGradeStable(p, 0); gr != gradeUpper {
		t.Errorf("没有记忆直接对线，应是上等，得到 %s", petGradeName(gr))
	}
}

// ---------------- 协议：玛蕾菲雅照旧、别的宠物不再发底层数字 ----------------

func TestPetExtHidesAllocForNonMarefia(t *testing.T) {
	w, _, g := setup(t)
	tp := g.Battle.Temps[304]
	pt := &Pet{TempNo: 304, Name: "机暴", Alloc: [4]int{24, 36, 26, 22}, Rank: 0, Level: 30, GetLevel: 1, Born: &[4]int{2300, 3600, 2600, 2200},
		Vital: 2300 + 3000, Str: 3600 + 4800, Tgh: 2600 + 3300, Dex: 2200 + 2900}
	x := w.petExt(pt)
	if len(x.Alloc) != 0 || len(x.Std) != 0 || len(x.Grow) != 0 || len(x.Init) != 0 || x.Rank != 0 {
		t.Errorf("非玛蕾菲雅不该下发 Alloc / Std / Grow / Init / Rank：%+v", x)
	}
	if x.Rate <= 0 || x.Grade < 1 || x.Grade > 6 {
		t.Errorf("30 级的宠物该有成长率与评级：rate=%d grade=%d", x.Rate, x.Grade)
	}
	if len(x.Real) < 4 {
		t.Error("实测的每级成长照旧给")
	}
	raw, _ := json.Marshal(x)
	if s := string(raw); strings.Contains(s, `"alloc":[2`) || strings.Contains(s, "24,36") {
		t.Errorf("序列化里不该有成长属性：%s", s)
	}
	pt.Level = 1
	x = w.petExt(pt)
	if x.Rate != 0 || x.Grade != 0 {
		t.Errorf("1 级没有成长率与评级：%+v", x)
	}
	// 玛蕾菲雅：四项数值、档次、预计成长照旧；不评级
	mm := &Pet{TempNo: transPetRebel, Name: "玛蕾菲雅", Alloc: [4]int{50, 49, 48, 47}, Rank: 1, Level: 40, GetLevel: 1,
		Born: &[4]int{1000, 1000, 1000, 1000}, Vital: 9000, Str: 9000, Tgh: 9000, Dex: 9000}
	x = w.petExt(mm)
	if len(x.Alloc) != 4 || x.Alloc[0] != 50 || x.Alloc[3] != 47 || len(x.Grow) != 4 || x.Rank != 1 || len(x.Std) != 4 {
		t.Errorf("玛蕾菲雅的 Alloc / Rank / Grow / Std 要照旧给：%+v", x)
	}
	if x.Grade != 0 {
		t.Errorf("玛蕾菲雅不评级：grade=%d", x.Grade)
	}
	_ = tp
}

// ---------------- 旧存档 ----------------

// 旧存档的宠物（没有 gmark、没有 born、可能没有 getlv）读进来不报错、能算成长率与评级、升级后开始记档。
func TestPetOldSaveLoads(t *testing.T) {
	w, _, _ := setup(t)
	old := `{"pets":[{"temp":304,"enemy":0,"name":"机暴","owner":1,"sprite":0,"lv":60,"exp":0,"hp":100,"vit":9000,"str":14000,"tgh":10000,"dex":9500,` +
		`"alloc":[23,35,25,21],"rank":0,"attr":[0,0,0,0],"resist":[0,0,0,0,0,0],"skills":[-1,-1,-1,-1,-1,-1,-1],"slot":7,"modai":100,"vai":0,"rare":0,"cri":0,"ctr":0,"getlv":1}],` +
		`"battle":-1,"standby":0,"ride":-1}`
	bag := parsePets(old)
	pt := bag.Pets[0]
	if pt == nil {
		t.Fatal("旧存档的宠物没读进来")
	}
	if pt.GradeMark != 0 || pt.Born != nil {
		t.Fatal("旧存档不该有记忆与出生记录")
	}
	r, ok := w.petGrowthRate(pt)
	if !ok || r <= 3 || r > 9 {
		t.Fatalf("旧存档的宠物成长率 %.3f ok=%v", r, ok)
	}
	if _, ok := w.petGrade(pt); !ok {
		t.Fatal("旧存档的宠物该有评级")
	}
	x := w.petExt(pt)
	if x.Grade == 0 || x.Rate == 0 || len(x.Alloc) != 0 {
		t.Errorf("旧存档宠物的资料：%+v", x)
	}
	w.Do(func() {
		before, _ := w.petGrade(pt)
		pt.Level++
		w.petLevelUp(pt)
		if pt.GradeMark == 0 {
			t.Error("升一级以后应开始记档")
		}
		_ = before
	})
	// 存回去再读：记忆带着走
	back := parsePets(bag.String())
	if back.Pets[0].GradeMark != pt.GradeMark {
		t.Error("记忆应随存档保存")
	}
}

// 宠物转生：转后变回 1 级、记忆清掉、有自己的出生记录，之后练几级评级跟着转数的线走。
func TestPetRebornGrade(t *testing.T) {
	w, _, g := setup(t)
	tp := g.Battle.Temps[304]
	w.Do(func() {
		e := &entity{}
		pet := &Pet{TempNo: 304, Name: "机暴", Alloc: tp.Base, Rank: data.EnemyRank(tp), Level: 130, GetLevel: 1, GradeMark: 3, Born: &[4]int{1, 1, 1, 1}}
		work := petTransWork([4]int{50, 50, 50, 50}, pet.Alloc, pet.Level, pet.Rank, 0)
		e.char.ID = 7
		w.petReborn(e, pet, tp, work)
		if pet.Trans != 1 || pet.Level != 1 || pet.GradeMark != 0 || pet.Born == nil || pet.GetLevel != 1 {
			t.Fatalf("转生后应是 1 转 Lv1、记忆清掉、有出生记录：%+v", pet)
		}
		if _, ok := w.petGrade(pet); ok {
			t.Error("转生回 1 级没有评级")
		}
		for pet.Level < 40 {
			pet.Level++
			w.petLevelUp(pet)
		}
		gr, ok := w.petGrade(pet)
		if !ok || pet.GradeMark != gr+1 {
			t.Fatalf("转后练到 40 级应有评级并记下：ok=%v mark=%d", ok, pet.GradeMark)
		}
		rate, _ := w.petGrowthRate(pet)
		l := w.petLinesOf(304, 1)
		if got := petGradeByRate(l, rate); math.Abs(float64(got-gr)) > 1 {
			t.Errorf("转后评级 %s 与 1 转线对出的 %s 相差太远", petGradeName(gr), petGradeName(got))
		}
		if rate < l[0]-0.6 || rate > l[4]+0.6 {
			t.Errorf("转后成长率 %.3f 离 1 转的线 %v 太远（该落在 1 转的范围里，不是 0 转的）", rate, *l)
		}
	})
}

// 任务、转生送的 1 级宠（petFromEnemy：GetLevel = 0）：从 1 级升上来时记下自己 1 级的数，成长率用它算，不用种族平均（2026-11-30）。
func TestPetLv1RecordedOnFirstLevelUp(t *testing.T) {
	w, _, g := setup(t)
	en := g.Battle.Enemies[1381] // 转生送的帖拉所伊朵，1 级
	if en == nil || en.LvMin != 1 || en.LvMax != 1 {
		t.Fatalf("敌人 1381 应是 1 级的转生送宠：%+v", en)
	}
	p := w.petFromEnemy(en)
	if p.GetLevel != 0 || p.Lv1 != nil {
		t.Fatalf("刚拿到：GetLevel %d Lv1 %v", p.GetLevel, p.Lv1)
	}
	born := [4]int{p.Vital, p.Str, p.Tgh, p.Dex}
	for p.Level < 10 {
		p.Level++
		w.petLevelUp(p)
	}
	if p.Lv1 == nil || *p.Lv1 != born {
		t.Fatalf("升级后要记下 1 级的数 %v，得到 %v", born, p.Lv1)
	}
	now := petRateOf([4]float64{float64(p.Vital), float64(p.Str), float64(p.Tgh), float64(p.Dex)})
	own := petRateOf([4]float64{float64(born[0]), float64(born[1]), float64(born[2]), float64(born[3])})
	want := (now - own) / 9 / 100
	if r, ok := w.petGrowthRate(p); !ok || math.Abs(r-want) > 1e-9 {
		t.Errorf("成长率 %.4f，应为用自己 1 级的数算的 %.4f", r, want)
	}
	// 不是从 1 级升的（30 级到手）：不记
	q := &Pet{TempNo: p.TempNo, Level: 31, GetLevel: 30, Alloc: p.Alloc, Vital: 9000, Str: 9000, Tgh: 9000, Dex: 9000}
	w.petLevelUp(q)
	if q.Lv1 != nil {
		t.Errorf("30 级到手的不该记 1 级的数")
	}
}
