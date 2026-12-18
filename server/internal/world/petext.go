package world

import (
	"math"

	"sa/server/internal/battle"
	"sa/server/internal/proto"
)

// petExt 是宠物窗口的扩展资料（额外新功能，原版客户端看不到这些；类似外挂的"算档"）：
//
//   - 成长率与评级（Rate / Grade，petgrade.go）：所有宠物都给，评级在服务端算好，客户端只显示；1 级没有成长率与评级（0），玛蕾菲雅有成长率、不评级；
//   - 实际每级成长（Real）：捕获以后（GetLevel → 现在）平均每级涨了多少；
//   - 玛蕾菲雅喂灵石要看四项成长属性，所以只有她还照旧给：档次（Rank，决定升级时成长倍率的范围 rankRand）、成长属性（Alloc，CHAR_ALLOCPOINT）、
//     模板标准值（Std）、预计每级成长（Grow：CHAR_PetLevelUp 每级加 (成长属性 + 平均 2.5 点随机) × 档次倍率的中间值，换算成攻防敏与 HP）、
//     1 级时的数值（Init）。别的宠物这五项一律不给（客户端拿不到，就不会漏出底层的成长属性值）。
//
// 成长的数值都是 ×100 的整数（客户端显示两位小数），顺序是攻、防、敏、HP；都不含身上道具的加成。Rate 也是 ×100 的整数（5.12 → 512）；
// Grade 是档位 + 1（1 垃圾 … 6 超极品，0 = 没有评级）。
func (w *World) petExt(p *Pet) proto.PetExt {
	mm := isMarefia(p)
	x := proto.PetExt{GetLevel: p.GetLevel, EnemyID: p.EnemyID, Alloc: []int{}, Std: []int{},
		Grow: []int{}, Real: []int{}, Init: []int{}, Resist: p.Resist[:], Critical: p.Critical, Counter: p.Counter,
		Rare: p.Rare, Vai: p.VariableAI / 100, Magic: []int{}, Limit: p.LimitLevel}
	if r, ok := w.petGrowthRate(p); ok {
		x.Rate = int(math.Round(r * 100))
	}
	if mm {
		x.Rank, x.Alloc = p.Rank, p.Alloc[:]
	} else if g, ok := w.petGrade(p); ok {
		x.Grade = g + 1
	}
	if p.Mag != nil {
		x.Magic = append(append(x.Magic, p.Mag.Lv[:]...), p.Mag.Res[:]...)
	}
	rank := p.Rank
	if rank < 0 || rank > 5 {
		rank = 0
	}
	f := float64(rankRand[rank][0]+rankRand[rank][1]) / 2 * 0.01
	var per [4]float64
	for k := range per {
		per[k] = (float64(p.Alloc[k]) + 2.5) * f
	}
	if mm {
		x.Grow = derive100(per)
	}

	if w.game.Battle == nil {
		return x
	}
	t := w.game.Battle.Temps[p.TempNo]
	if t == nil {
		return x
	}
	if mm {
		x.Std = t.Base[:]
	}
	// 捕获时的体腕耐敏：新抓的宠物记在 Born；旧存档没有，按成长率 + 平均 2.5 点随机推算
	getLv := max(1, p.GetLevel)
	grow0 := float64((getLv-1)*t.LvUpPoint + t.InitNum)
	var born [4]float64
	for k := range born {
		if p.Born != nil {
			born[k] = float64(p.Born[k])
		} else {
			born[k] = grow0 * (float64(p.Alloc[k]) + 2.5)
		}
	}
	if mm && grow0 > 0 {
		k := float64(t.InitNum) / grow0
		d := battle.Derive(born[0]*k, born[1]*k, born[2]*k, born[3]*k)
		x.Init = []int{d.Atk, d.Def, d.Quick, d.HP}
	}
	if n := p.Level - getLv; n > 0 {
		var gain [4]float64
		now := [4]int{p.Vital, p.Str, p.Tgh, p.Dex}
		for k := range gain {
			gain[k] = (float64(now[k]) - born[k]) / float64(n)
		}
		x.Real = derive100(gain)
	}
	return x
}

// derive100 是 battle.Derive 不取整的版本（×100），给每级成长用：攻、防、敏、HP。
func derive100(v [4]float64) []int {
	vit, str, tgh, dex := v[0], v[1], v[2], v[3]
	r := func(f float64) int { return int(math.Round(f)) }
	return []int{
		r(str + tgh*0.1 + vit*0.1 + dex*0.05),
		r(tgh + str*0.1 + vit*0.1 + dex*0.05),
		r(dex),
		r(vit*4 + str + tgh + dex),
	}
}
