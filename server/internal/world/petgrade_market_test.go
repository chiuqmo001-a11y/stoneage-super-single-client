package world

import (
	"strings"
	"testing"
)

// 新评级在拍卖行、悬赏、回收里的用法（petgrade.go）：六档、超极品与极品同价同档、1 级没有评级。

// 品相分布表与两张加价表里的档名都是新的六档里的；表里没有「较差」之类的旧名；加价表六档齐全（对不上档名会悄悄按 1.0 倍算）。
func TestMarketGradeNamesAndPrices(t *testing.T) {
	valid := map[string]bool{}
	for _, n := range petGradeNames {
		valid[n] = true
	}
	for name, tbl := range map[string][]marketGradeW{"fresh": marketGradesFresh, "mid": marketGradesMid, "vouch": marketGradesVouch} {
		sum := 0
		for _, g := range tbl {
			if !valid[g.grade] {
				t.Errorf("品相分布表 %s 里有非法档名 %q", name, g.grade)
			}
			sum += g.w
		}
		if sum != 100 {
			t.Errorf("品相分布表 %s 权重合计 %d，应为 100", name, sum)
		}
	}
	for name, m := range map[string]map[string]float64{"点券": marketVoucherGradeMul, "精华": marketEssenceGradeMul, "回收": petRecycleGradeMul} {
		for _, n := range petGradeNames {
			if m[n] == 0 {
				t.Errorf("%s加价表缺档名 %q", name, n)
			}
		}
		if m["超极品"] != m["极品"] {
			t.Errorf("%s：超极品应与极品同倍率（原来的「极品档」= 极品或超极品）：%v %v", name, m["超极品"], m["极品"])
		}
	}
	for _, g := range []string{"极品", "超极品"} {
		if !marketGradeMatch("极品", g) {
			t.Errorf("要极品档时 %s 都算", g)
		}
	}
	if marketGradeMatch("极品", "上等") || marketGradeMatch("上等", "极品") || !marketGradeMatch("普通", "普通") {
		t.Error("极品档以外的档要一模一样")
	}
}

// 拍卖行「指定档位反复抽到中为止」：0 转与一转后，每一档都要抽得出来（极品档 = 极品或超极品）；1 级的看预期档位，2 级以上看玩家看得到的评级。
func TestAuctionMakePetReachesEveryGrade(t *testing.T) {
	w, _, _ := setup(t)
	w.PrivateServer = true
	w.Do(func() {
		stage := marketStage(Era40)
		for i := 0; i < 3; i++ {
			sp, ok := w.marketPickSpecies(stage, 120)
			if !ok {
				t.Fatal("没有可上架的物种")
			}
			for _, g := range []string{"垃圾", "次品", "普通", "上等", "极品"} {
				for _, trans := range []int{0, 1} {
					for _, lv := range []int{1, 30, 120} {
						pet := w.marketMakePet(sp.eid, g, lv, trans)
						if pet == nil {
							t.Fatalf("生成宠物失败：eid %d", sp.eid)
						}
						if pet.Level != lv || pet.Trans != trans {
							t.Fatalf("等级 / 转数不对：%d 转 Lv%d，要 %d 转 Lv%d", pet.Trans, pet.Level, trans, lv)
						}
						if got := w.marketGradeOf(pet); !marketGradeMatch(g, got) {
							t.Errorf("eid %d %d 转 Lv%d 要 %s，抽出来是 %s", sp.eid, trans, lv, g, got)
						}
					}
				}
			}
		}
	})
}

// 拍卖行清单：1 级的宠物没有评级，玩家看到「—」（定价与造货用预期档位，玩家看不到）；2 级以上写评级；清单里没有四项成长、预计成长。
func TestAuctionGradeShown(t *testing.T) {
	w, _, _ := setup(t)
	w.PrivateServer = true
	w.Do(func() {
		sp, ok := w.marketPickSpecies(marketStage(Era40), 120)
		if !ok {
			t.Fatal("没有可上架的物种")
		}
		one := w.marketMakePet(sp.eid, "极品", 1, 0)
		if w.marketGradeShown(one) != "—" || w.petRateText(one) != "—" {
			t.Errorf("1 级的拍卖宠应显示「—」：%s %s", w.marketGradeShown(one), w.petRateText(one))
		}
		if g := w.marketGradeOf(one); !marketGradeMatch("极品", g) {
			t.Errorf("1 级的拍卖宠定价照 1 级四围估的档位，要的是极品档，得到 %s", g)
		}
		// 定价只看玩家看得到的 1 级四围：四围一样、底层成长属性不一样的两只，定价档位一样
		twin := *one
		twin.Alloc = [4]int{one.Alloc[0] - 2, one.Alloc[1] - 2, one.Alloc[2] - 2, one.Alloc[3] - 2}
		if a, b := w.marketGradeOf(one), w.marketGradeOf(&twin); a != b {
			t.Errorf("1 级四围一样，定价档位应一样：%s / %s", a, b)
		}
		// 四围更高的不会更便宜
		rich := *one
		rich.Str, rich.Tgh, rich.Dex = one.Str*12/10, one.Tgh*12/10, one.Dex*12/10
		ga, _ := w.petLv1Grade(one)
		gb, _ := w.petLv1Grade(&rich)
		if gb < ga {
			t.Errorf("1 级四围更高，估的档位不该更低：%d → %d", ga, gb)
		}
		goods := w.marketPetGoods(one, sp.eid, 0)
		if !marketGradeMatch("极品", goods.Grade) {
			t.Errorf("上架的货 Grade 是定价用的档位：%s", goods.Grade)
		}
		lv := w.marketMakePet(sp.eid, "上等", 60, 0)
		shown := w.marketGradeShown(lv)
		if shown == "—" || petGradeFromName(shown) < 0 {
			t.Errorf("60 级的拍卖宠要显示评级：%q", shown)
		}
		if g := w.marketGradeOf(lv); g != shown {
			t.Errorf("2 级以上定价用的档位 %s 应与显示的 %s 一致", g, shown)
		}
		// 点券 / 精华定价：超极品与极品同价
		pv1, _ := marketVoucherPetPrice(1500, "极品", 50, 0)
		pv2, _ := marketVoucherPetPrice(1500, "超极品", 50, 0)
		if pv1 != pv2 {
			t.Errorf("超极品与极品同价：%d %d", pv1, pv2)
		}
	})
}

// 悬赏：每日要上等以上（上等、极品、超极品）、每周要极品档（极品、超极品）；1 级没有评级，交不了，原因里说一句大白话。
func TestBountyUsesNewGradeAndLv1Hint(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "bountygrade", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		sp := w.bountyPetPool(Era40)[0]
		daily := bountyOrder{Kind: bountyKindPet, Species: sp, MinLv: 120, Trans: -1}
		weekly := bountyOrder{Kind: bountyKindPet, Species: sp, MinLv: 140, Trans: 1, Weekly: true}
		for g := gradeTrash; g <= gradeSuper; g++ {
			if got, want := w.bountyPetOK(daily, bountyTestPet(t, w, p, sp, 125, 0, g)), g >= gradeUpper; got != want {
				t.Errorf("每日：%s 交得了 = %v，应为 %v", petGradeName(g), got, want)
			}
			if got, want := w.bountyPetOK(weekly, bountyTestPet(t, w, p, sp, 140, 1, g)), g >= gradeTop; got != want {
				t.Errorf("每周：%s 交得了 = %v，应为 %v", petGradeName(g), got, want)
			}
		}
		lv1 := w.createAuthenticPet(bountyTestEnemy(t, w, sp), p.char.ID, false)
		if w.bountyPetOK(daily, lv1) || w.bountyPetOK(weekly, lv1) {
			t.Error("1 级的宠物没有评级，交不了悬赏")
		}
		pk := &psPetPick{Ok: func(pt *Pet) bool { return w.bountyPetOK(daily, pt) }, Need: "要求", NeedGrade: true}
		p.pets.Pets = [PetSlots]*Pet{lv1}
		if _, why := w.psPetPickReason(p, &psPendingDeal{}, pk, 0, lv1); !strings.Contains(why, "还没有评级") {
			t.Errorf("1 级的宠物不合格时要说没有评级：%q", why)
		}
		if msg := w.bountyMissingMsg(p, daily, nil); !strings.Contains(msg, "还没有评级") {
			t.Errorf("没有可交宠物的提示要提 1 级没有评级：%q", msg)
		}
	})
}

// 回收精华按新评级的倍率：超极品与极品同倍率；1 级没有评级按 1.0。
func TestRecycleMulUsesNewGrade(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "recyclegrade", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		sp := w.bountyPetPool(Era40)[0]
		for g := gradeTrash; g <= gradeSuper; g++ {
			pt := bountyTestPet(t, w, p, sp, 125, 0, g)
			mul, name := w.petSameTransGrowMul(pt)
			if name != petGradeName(g) || mul != petRecycleGradeMul[petGradeName(g)] {
				t.Errorf("%s：倍率 %.2f 档名 %s", petGradeName(g), mul, name)
			}
		}
		lv1 := w.createAuthenticPet(bountyTestEnemy(t, w, sp), p.char.ID, false)
		if mul, _ := w.petSameTransGrowMul(lv1); mul != 1.0 {
			t.Errorf("1 级没有评级，倍率 %.2f", mul)
		}
	})
}
