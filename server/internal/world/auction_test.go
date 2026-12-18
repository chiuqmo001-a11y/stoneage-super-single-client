package world

import (
	"fmt"
	"strings"
	"testing"
)

// 拍卖行（auction.go、auction_price.go，沿用原来摆摊的那一套）的守门测试：各纪元反复刷新，看货品合不合规、分布像不像真人在卖、价钱守不守底线。

var marketTestEras = []int{Era25, Era30, Era40, Era50, Era60, Era70, Era80, EraCleared}

func marketVoucherPetOf(w *World, eid int) (marketVoucherPet, bool) {
	for _, vp := range w.marketVoucherPets() {
		if vp.eid == eid {
			return vp, true
		}
	}
	return marketVoucherPet{}, false
}

func TestAuctionGoodsRules(t *testing.T) {
	w, _, g := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()

	type stat struct {
		refreshes, vendors                   int
		pets, lv1, mid, grand, trans1        int
		top, upper, voucherPets, sacred, zod int
		itemGoods, refined, voucherItems     int
		voucherRefreshes, topRefreshes       int
		transRefreshes                       int
		eraPets                              map[int]bool
	}
	stats := map[int]*stat{}
	w.Do(func() {
		for _, era := range marketTestEras {
			st := &stat{}
			stats[era] = st
			stage := marketStage(era)
			wild := map[int]bool{}
			for _, sp := range w.marketWildPool(stage) {
				wild[sp.tid] = true
			}
			if len(wild) == 0 {
				t.Fatalf("纪元 %d 没有野外抓得到的宠物池", era)
			}
			lo, hi := marketEquipWindow(stage)
			for i := 0; i < 200; i++ {
				w.refreshAuction(0)
				st.refreshes++
				hasVoucher, hasTop, hasTrans := false, false, false
				for _, vd := range w.auction.sellers {
					st.vendors++
					goods := w.sellerGoodsForEra(vd, era)
					if len(goods) == 0 {
						t.Fatalf("纪元 %d 卖家 %s（%s）一件货都没有", era, vd.Name, vd.Specialty)
					}
					seen := map[string]bool{}
					for _, gd := range goods {
						if gd.Currency != marketCurVoucher && gd.Currency != marketCurEssence && gd.Currency != marketCurFame {
							t.Fatalf("%s 的货币 %q 不是点券 / 精华 / 声望", gd.Name, gd.Currency)
						}
						if gd.Price <= 0 || gd.Stock <= 0 {
							t.Fatalf("%s 价钱 %d 库存 %d 不合理", gd.Name, gd.Price, gd.Stock)
						}
						key := fmt.Sprintf("%d|%d|%s", gd.ItemID, gd.Refine, gd.Name)
						if gd.Kind == "item" && seen[key] {
							t.Fatalf("纪元 %d 同一卖家重复上架 %s", era, gd.Name)
						}
						seen[key] = true
						switch gd.Kind {
						case "item":
							st.itemGoods++
							def := g.Items[gd.ItemID]
							if def == nil || marketBannedItem(def) {
								t.Fatalf("拍卖行不该卖的道具 %d %s", gd.ItemID, gd.Name)
							}
							for _, bad := range []string{"灵石", "魔界之门", "恶魔宝石", "经验之壶", "智慧之", "智慧果", "忠诚", "精灵王"} {
								if strings.Contains(def.Name, bad) {
									t.Fatalf("拍卖行不该卖 %s", def.Name)
								}
							}
							if gd.Currency == marketCurVoucher {
								st.voucherItems++
							}
							if strings.HasPrefix(def.Name, "合成") && def.Type != 20 {
								if def.Level < lo || def.Level > hi {
									t.Fatalf("纪元 %d 的装备 %s Lv%d 不在窗口 %d~%d", era, def.Name, def.Level, lo, hi)
								}
								if def.Cost < 1000 {
									t.Fatalf("低级货 %s 原价 %d", def.Name, def.Cost)
								}
							}
							if gd.Refine > 0 {
								st.refined++
								if stage < Era50 || gd.Refine > eraRefineCap(stage) {
									t.Fatalf("纪元 %d 不该出精炼 +%d 的装备", era, gd.Refine)
								}
							}
							if lv, ok := w.mcache().matLv[gd.ItemID]; ok && (lv < 8 || lv > 15) {
								t.Fatalf("素材 %s 等级 %d 不在 8~15", def.Name, lv)
							}
						case "pet":
							st.pets++
							pt := gd.PetSample
							if pt == nil {
								t.Fatal("宠物商品没有样本")
							}
							if _, q := questCaptureFloors[pt.TempNo]; q {
								t.Fatalf("任务宠 %s 不该上架", pt.Name)
							}
							if _, q := captureNeeds[pt.TempNo]; (q && gd.Currency != marketCurVoucher) || isPurgedPrivatePetTemp(pt.TempNo) || isMarefia(pt) {
								t.Fatalf("不该上架的宠物 %s(%d)", pt.Name, pt.TempNo)
							}
							if pt.GetLevel != pt.Level {
								t.Fatalf("%s 得到时等级 %d 应等于现在的等级 %d", pt.Name, pt.GetLevel, pt.Level)
							}
							if pt.Level < 1 || pt.Level > petMaxLevel(pt) {
								t.Fatalf("%s 等级 %d 超过上限 %d", pt.Name, pt.Level, petMaxLevel(pt))
							}
							grade := w.marketGradeOf(pt)
							if grade != gd.Grade {
								t.Fatalf("%s 标的评级 %s 与实际 %s 不一致", pt.Name, gd.Grade, grade)
							}
							if gd.Currency == marketCurFame {
								t.Fatalf("宠物不该用声望标价：%s", pt.Name)
							}
							if gd.Currency == marketCurVoucher {
								vp, ok := marketVoucherPetOf(w, gd.EnemyID)
								if !ok || stage < vp.minEra {
									t.Fatalf("纪元 %d 不该出现点券专卖宠物 %s（eid %d）", era, pt.Name, gd.EnemyID)
								}
								if gd.Price*2 < vp.baseV {
									t.Fatalf("点券宠 %s 价钱 %d 低于商城原价 %d 的一半", pt.Name, gd.Price, vp.baseV)
								}
								st.voucherPets++
								hasVoucher = true
								switch gd.EnemyID {
								case 1610, 1845, 2258, 2474:
									st.sacred++
								case 1794, 1795, 1796, 1797:
									st.zod++
								}
							} else {
								if !wild[pt.TempNo] {
									t.Fatalf("纪元 %d 宠物 %s(%d) 不在野外抓得到的池里", era, pt.Name, pt.TempNo)
								}
								// 买进 → 立刻回收不赚：价钱高过它拿去回收所能换的精华
								if rec := w.marketRecycleHyp(pt); float64(gd.Price) < marketRecycleMargin*float64(rec)-1 {
									t.Fatalf("%s 精华价 %d 低于回收所精华 %d 的 %.1f 倍", pt.Name, gd.Price, rec, marketRecycleMargin)
								}
							}
							switch {
							case pt.Trans >= 1:
								st.trans1++
								hasTrans = true
							case pt.Level == 1:
								st.lv1++
							case pt.Level >= 120:
								st.grand++
							default:
								st.mid++
							}
							if grade == "极品" {
								st.top++
								hasTop = true
							}
							if grade == "极品" || grade == "上等" {
								st.upper++
							}
						}
					}
				}
				if hasVoucher {
					st.voucherRefreshes++
				}
				if hasTop {
					st.topRefreshes++
				}
				if hasTrans {
					st.transRefreshes++
				}
			}
		}
	})
	for _, era := range marketTestEras {
		st := stats[era]
		if st == nil {
			t.FailNow()
		}
		pct := func(n, d int) string { return fmt.Sprintf("%.1f%%", 100*float64(n)/float64(max(1, d))) }
		t.Logf("纪元 %d：%d 次刷新，宠物 %d 只（Lv1 %d / 练级中 %d / 练满 %d / 一转 %d），极品 %s、上等以上 %s；点券宠 %s（每次刷新出现，四圣兽 %d 只、马年兽等年兽 %d 只）；一转出现 %s、极品出现 %s；道具 %d 件（精炼 %d、点券标价 %d）",
			era, st.refreshes, st.pets, st.lv1, st.mid, st.grand, st.trans1, pct(st.top, st.pets), pct(st.upper, st.pets),
			pct(st.voucherRefreshes, st.refreshes), st.sacred, st.zod, pct(st.transRefreshes, st.refreshes), pct(st.topRefreshes, st.refreshes),
			st.itemGoods, st.refined, st.voucherItems)
		if st.pets == 0 || st.itemGoods == 0 {
			t.Fatalf("纪元 %d 货品太少", era)
		}
		if st.mid == 0 || st.grand == 0 || st.lv1 == 0 {
			t.Fatalf("纪元 %d 宠物等级没有分布（Lv1 %d、练级中 %d、练满 %d）", era, st.lv1, st.mid, st.grand)
		}
		if st.trans1 == 0 {
			t.Fatalf("纪元 %d 刷了 %d 次都没有一转宠物", era, st.refreshes)
		}
		if st.upper == 0 {
			t.Fatalf("纪元 %d 没有上等以上的宠物", era)
		}
		// 稀客：会出现，但很少（点券专卖宠物每次刷新约 10%，出现时一只）
		if st.voucherRefreshes == 0 || st.voucherRefreshes > st.refreshes*25/100 {
			t.Fatalf("纪元 %d 点券专卖宠物出现 %d / %d 次刷新，应在 0~20%%（约 10%%）", era, st.voucherRefreshes, st.refreshes)
		}
		if st.top*100 > st.pets*8 {
			t.Fatalf("纪元 %d 极品占 %d / %d，太多了", era, st.top, st.pets)
		}
		if st.trans1*100 > st.pets*15 {
			t.Fatalf("纪元 %d 一转占 %d / %d，太多了", era, st.trans1, st.pets)
		}
		if st.sacred > st.voucherPets && st.voucherPets > 0 {
			t.Fatalf("四圣兽数量不该超过点券宠总数")
		}
		if marketStage(era) < Era50 && st.refined > 0 {
			t.Fatalf("纪元 %d 不该有精炼装备", era)
		}
	}
	if stats[Era80].refined == 0 {
		t.Fatal("8.0 纪元的装备摊应该有带精炼等级的装备")
	}
	// 3.0-4.0 之前没有魔兽（5.0 以后才开放）
	if stats[Era40].voucherPets > 0 {
		w.Do(func() {
			for _, vp := range w.marketVoucherPets() {
				if (vp.eid == 1979 || vp.eid == 1980) && Era40 >= vp.minEra {
					t.Fatalf("魔兽不该在 4.0 之前开放")
				}
			}
		})
	}
}

// 定价：各档品相的例子、等级转生加价、精华价高于回收下限、点券宠不低于商城原价的一半。
func TestAuctionPriceFormulas(t *testing.T) {
	w, _, _ := setup(t)
	w.Do(func() {
		var ex []string
		for _, grade := range []string{"垃圾", "普通", "上等", "极品"} {
			p, f := marketVoucherPetPrice(1500, grade, 1, 0)
			ex = append(ex, fmt.Sprintf("点券宠·年兽 Lv1 %s：%d 点券（%s）", grade, p, f))
		}
		p4, f4 := marketVoucherPetPrice(3000, "极品", 1, 0)
		ex = append(ex, fmt.Sprintf("点券宠·四圣兽 Lv1 极品：%d 点券（%s）", p4, f4))
		if p4 != 4800 {
			t.Fatalf("四圣兽极品应为 3000×1.6=4800，实际 %d", p4)
		}
		if p, _ := marketVoucherPetPrice(1500, "垃圾", 1, 0); p != 750 {
			t.Fatalf("年兽垃圾应是五折 750，实际 %d", p)
		}
		if p, _ := marketVoucherPetPrice(1500, "普通", 1, 0); p != 1500 {
			t.Fatalf("年兽普通应是原价 1500，实际 %d", p)
		}
		if p, _ := marketVoucherPetPrice(1500, "上等", 1, 0); p != 1950 {
			t.Fatalf("年兽上等应加三成 1950，实际 %d", p)
		}
		// 精华宠物
		g := w.game
		for _, c := range []struct {
			eid, lv, trans int
			grade          string
		}{{54, 1, 0, "普通"}, {54, 1, 0, "极品"}, {2689, 1, 0, "普通"}, {54, 60, 0, "上等"}, {54, 140, 0, "普通"}, {54, 1, 1, "普通"}} {
			if g.Battle.Enemies[c.eid] == nil {
				continue
			}
			pt := w.marketMakePet(c.eid, c.grade, c.lv, c.trans)
			if pt == nil {
				t.Fatalf("造不出宠物 eid %d", c.eid)
			}
			pr, f := w.marketEssencePetPrice(pt, w.marketGradeOf(pt))
			ex = append(ex, fmt.Sprintf("精华宠·%s %d转Lv%d %s：%d 精华（%s；回收所下限 %d）", pt.Name, pt.Trans, pt.Level, w.marketGradeOf(pt), pr, f, w.marketRecycleHyp(pt)))
			if float64(pr) < marketRecycleMargin*float64(w.marketRecycleHyp(pt))-1 {
				t.Fatalf("精华价 %d 低于回收下限", pr)
			}
		}
		for _, c := range [][2]int{{60, 0}, {75, 0}, {75, 5}, {85, 7}} {
			pr, f := marketEquipPrice(c[0], c[1])
			ex = append(ex, fmt.Sprintf("装备 Lv%d 精炼+%d：%d 声望（%s）", c[0], c[1], pr, f))
		}
		for _, lv := range []int{8, 10, 13, 15} {
			pr, f := marketMatPrice(lv)
			ex = append(ex, fmt.Sprintf("素材 %d 级：%d 声望（%s）", lv, pr, f))
		}
		cur, pr, f := marketRarePrice(34000, false)
		ex = append(ex, fmt.Sprintf("稀有掉落素材(原价34000)：%d %s（%s）", pr, marketCurUnit(cur), f))
		cur, pr, f = marketRarePrice(27000, false)
		ex = append(ex, fmt.Sprintf("稀有掉落素材(原价27000)：%d %s（%s）", pr, marketCurUnit(cur), f))
		for _, s := range ex {
			t.Log(s)
		}
	})
}
