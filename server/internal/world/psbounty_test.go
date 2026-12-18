package world

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"sa/server/internal/proto"
)

// 悬赏官（psbounty.go）与宠物个体品相（petgrade.go）的测试。

// ---------------- 日期、订单：确定性与轮换 ----------------

// bountyDays 从 start 起 n 天（本地日期，正午）。
func bountyDays(start time.Time, n int) []time.Time {
	out := make([]time.Time, n)
	for i := range out {
		out[i] = start.AddDate(0, 0, i)
	}
	return out
}

var bountyT0 = time.Date(2026, 11, 23, 12, 0, 0, 0, time.Local) // 周一

func TestBountyDateMath(t *testing.T) {
	if bountyWeekday(bountyT0) != 0 {
		t.Fatalf("2026-11-23 是周一，bountyWeekday=%d", bountyWeekday(bountyT0))
	}
	wk := bountyWeekIdx(bountyT0)
	for i, d := range bountyDays(bountyT0, 7) {
		if bountyWeekIdx(d) != wk || bountyWeekday(d) != i {
			t.Errorf("周一到周日同一周：%s weekIdx=%d weekday=%d", bountyDateKey(d), bountyWeekIdx(d), bountyWeekday(d))
		}
	}
	if bountyWeekIdx(bountyT0.AddDate(0, 0, 7)) != wk+1 || bountyWeekIdx(bountyT0.AddDate(0, 0, -1)) != wk-1 {
		t.Error("周一换周、周日算上一周")
	}
	// 同一天不同钟点序号相同；午夜换日
	a := time.Date(2026, 11, 24, 0, 0, 1, 0, time.Local)
	b := time.Date(2026, 11, 24, 23, 59, 59, 0, time.Local)
	if bountyDayIdx(a) != bountyDayIdx(b) || bountyDayIdx(b)+1 != bountyDayIdx(b.Add(2*time.Second)) {
		t.Error("按本地自然日换")
	}
}

func TestBountyOrdersDeterministicAndRotate(t *testing.T) {
	w, _, _ := setup(t)
	for _, era := range []int{Era25, Era40, Era50, Era60, Era70, Era80, EraCleared} {
		pool := w.bountyPetPool(era)
		if len(pool) == 0 {
			t.Fatalf("纪元 %d 的交宠池是空的", era)
		}
		// 同一天、同一周：不管几点、算几次都一样（也没有全局随机数）
		for _, d := range bountyDays(bountyT0, 14) {
			for _, weekly := range []bool{false, true} {
				o1 := bountyOrderFor(d, era, weekly, pool)
				o2 := bountyOrderFor(d.Add(7*time.Hour), era, weekly, pool)
				if !weekly && o1 != o2 {
					t.Errorf("era=%d %s 同一天内容该固定：%+v / %+v", era, bountyDateKey(d), o1, o2)
				}
				if weekly {
					o3 := bountyOrderFor(d.AddDate(0, 0, 6-bountyWeekday(d)), era, true, pool)
					if o1 != o3 {
						t.Errorf("era=%d 同一周内容该固定：%+v / %+v", era, o1, o3)
					}
				}
			}
		}
		// 每日：一天交宠、一天讨伐轮流；每周：一周交宠、一周讨伐轮流
		prev := bountyOrderFor(bountyT0, era, false, pool).Kind
		for _, d := range bountyDays(bountyT0.AddDate(0, 0, 1), 20) {
			k := bountyOrderFor(d, era, false, pool).Kind
			if k == prev {
				t.Fatalf("era=%d %s 每日应与前一天交替", era, bountyDateKey(d))
			}
			prev = k
		}
		prevW := bountyOrderFor(bountyT0, era, true, pool).Kind
		for i := 1; i <= 8; i++ {
			k := bountyOrderFor(bountyT0.AddDate(0, 0, 7*i), era, true, pool).Kind
			if k == prevW {
				t.Fatalf("era=%d 第 %d 周每周应与上一周交替", era, i)
			}
			prevW = k
		}
		// 换日 / 换周内容会换（讨伐单换的是交替，交宠单换的是物种）
		species := map[int]bool{}
		for _, d := range bountyDays(bountyT0, 70) {
			if o := bountyOrderFor(d, era, false, pool); o.Kind == bountyKindPet {
				species[o.Species] = true
			}
		}
		if len(pool) > 1 && len(species) < 2 {
			t.Errorf("era=%d 70 天内每日交宠只出过 %d 种", era, len(species))
		}
		wspecies := map[int]bool{}
		for i := 0; i < 30; i++ {
			if o := bountyOrderFor(bountyT0.AddDate(0, 0, 7*i), era, true, pool); o.Kind == bountyKindPet {
				wspecies[o.Species] = true
			}
		}
		if len(pool) > 1 && len(wspecies) < 2 {
			t.Errorf("era=%d 30 周内每周交宠只出过 %d 种", era, len(wspecies))
		}
		// 条件与奖励
		d := bountyOrderFor(bountyT0, era, false, pool)
		wk := bountyOrderFor(bountyT0, era, true, pool)
		if d.Reward != 500 || wk.Reward != 3000 { // 每周交宠、讨伐都是 3000（2026-12-01）
			t.Errorf("奖励应是每日 500、每周 3000：%d / %d", d.Reward, wk.Reward)
		}
		if d.Kind == bountyKindPet && (d.MinLv != 120 || d.Trans != -1) {
			t.Errorf("每日交宠要 Lv120 以上：%+v", d)
		}
		if wk.Kind == bountyKindPet && (wk.MinLv != 140 || wk.Trans != 1) {
			t.Errorf("每周交宠要 1 转 Lv140：%+v", wk)
		}
	}
}

// 每日交宠一周内物种不重复（池子够大时）。
func TestBountyDailyPetsDistinctWithinWeek(t *testing.T) {
	w, _, _ := setup(t)
	for _, era := range []int{Era25, Era40, Era50, Era60, Era70, Era80} {
		pool := w.bountyPetPool(era)
		t.Logf("era=%d 交宠池 %d 种", era, len(pool))
		for wkI := 0; wkI < 40; wkI++ {
			mon := bountyT0.AddDate(0, 0, 7*wkI)
			seen := map[int]string{}
			for _, d := range bountyDays(mon, 7) {
				o := bountyOrderFor(d, era, false, pool)
				if o.Kind != bountyKindPet {
					continue
				}
				if len(pool) >= 7 {
					if prev, dup := seen[o.Species]; dup {
						t.Fatalf("era=%d 一周内每日交宠重复：%s 与 %s 都是 %s", era, prev, bountyDateKey(d), w.bountyPetName(o.Species))
					}
				}
				seen[o.Species] = bountyDateKey(d)
			}
		}
	}
}

// 各纪元挑出来的宠物：当前纪元已开放、野外抓得到 1 级（独立再扫一遍遇敌资料核对）。
func TestBountyPoolIsWildLv1AndEraOpen(t *testing.T) {
	w, _, g := setup(t)
	bd := g.Battle
	eras := []int{Era25, Era40, Era50, Era60, Era70, Era80}
	var prev []int
	for _, era := range eras {
		pool := w.bountyPetPool(era)
		for _, tid := range pool {
			if exchangeOnlyPetTemps[tid] || isPurgedPrivatePetTemp(tid) {
				t.Errorf("era=%d %d 是兑换限定 / 屏蔽宠", era, tid)
			}
			if _, ok := questCaptureFloors[tid]; ok {
				t.Errorf("era=%d %d 是任务限定宠", era, tid)
			}
			if _, ok := captureNeeds[tid]; ok {
				t.Errorf("era=%d %d 要带道具才抓得到", era, tid)
			}
			if petRequiredEra(tid) > Era25 && normEra(petRequiredEra(tid)) > era {
				t.Errorf("era=%d %d 物种要更晚的纪元", era, tid)
			}
			ok := false
			for i := range bd.Areas {
				a := &bd.Areas[i]
				if a.ProbMax <= 0 || normEra(floorRequiredEra(a.Floor)) > era {
					continue
				}
				for _, gid := range a.Groups {
					gr := bd.Groups[gid]
					if gr == nil {
						continue
					}
					for _, eid := range gr.Enemies {
						if en := bd.Enemies[eid]; en != nil && en.TempNo == tid && en.PetFlag != 0 && en.LvMin <= 1 {
							ok = true
						}
					}
				}
			}
			if !ok {
				t.Errorf("era=%d %s(%d)：该纪元的遇敌区里没有 1 级可抓的", era, w.bountyPetName(tid), tid)
			}
			if tmp := bd.Temps[tid]; tmp == nil || tmp.LimitLevel != 0 && tmp.LimitLevel < 140 {
				t.Errorf("era=%d %d 等级上限不到 140", era, tid)
			}
		}
		// 池子随纪元只增不减（已开放的不会关）
		for _, tid := range prev {
			if !slices.Contains(pool, tid) {
				t.Errorf("era=%d 少了前一纪元就有的 %s", era, w.bountyPetName(tid))
			}
		}
		prev = pool
		// 每一天、每一周挑出来的都在池子里
		for _, d := range bountyDays(bountyT0, 60) {
			for _, weekly := range []bool{false, true} {
				if o := bountyOrderFor(d, era, weekly, pool); o.Kind == bountyKindPet && !slices.Contains(pool, o.Species) {
					t.Errorf("era=%d 挑出池外的物种 %d", era, o.Species)
				}
			}
		}
	}
	// 2.5 不能有 3.0 以后才开放的物种
	for _, tid := range w.bountyPetPool(Era25) {
		if petRequiredEra(tid) != Era25 {
			t.Errorf("2.5 池里有后面纪元的物种 %d", tid)
		}
	}
}

// ---------------- 交宠条件 ----------------

// bountyTestEnemy 找一个能生出 tid 这种宠物的敌人编号。
func bountyTestEnemy(t *testing.T, w *World, tid int) int {
	t.Helper()
	best := -1
	for id, en := range w.game.Battle.Enemies {
		if en.TempNo == tid && en.PetFlag != 0 && (best < 0 || id < best) {
			best = id
		}
	}
	if best < 0 {
		t.Fatalf("没有 %d 的敌人资料", tid)
	}
	return best
}

// bountyTestPet 造一只指定评级的宠物（自己从 1 级养上来的）：等级 lv、转生 trans、评级档位 grade（gradeTrash..gradeSuper）。
func bountyTestPet(t *testing.T, w *World, p *entity, tid, lv, trans, grade int) *Pet {
	t.Helper()
	pt := w.createAuthenticPet(bountyTestEnemy(t, w, tid), p.char.ID, false)
	pt.Level, pt.Trans, pt.GetLevel = lv, trans, 1
	w.testSetGrade(t, pt, grade)
	return pt
}

func TestBountyPetConditions(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "bountycond", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		pool := w.bountyPetPool(Era40)
		sp := pool[0]
		other := pool[1]
		daily := bountyOrder{Kind: bountyKindPet, Species: sp, MinLv: 120, Trans: -1}
		weekly := bountyOrder{Kind: bountyKindPet, Species: sp, MinLv: 140, Trans: 1, Weekly: true}
		cases := []struct {
			name string
			o    bountyOrder
			pt   *Pet
			want bool
		}{
			{"每日 Lv120 极品", daily, bountyTestPet(t, w, p, sp, 120, 0, gradeTop), true},
			{"每日 Lv120 上等（+3 边界）可以", daily, bountyTestPet(t, w, p, sp, 120, 0, gradeUpper), true},
			{"每日 Lv140 上等（+5）可以", daily, bountyTestPet(t, w, p, sp, 140, 0, gradeUpper), true},
			{"每日 Lv120 普通（+2）不行", daily, bountyTestPet(t, w, p, sp, 120, 0, gradeNormal), false},
			{"每日 Lv120 持平不行", daily, bountyTestPet(t, w, p, sp, 120, 0, gradeNormal-1), false},
			{"每日 Lv119 极品不行", daily, bountyTestPet(t, w, p, sp, 119, 0, gradeTop), false},
			{"每日 1 转 Lv120 上等（1 转基准）可以", daily, bountyTestPet(t, w, p, sp, 120, 1, gradeUpper), true},
			{"每日 1 转 Lv120 普通不行", daily, bountyTestPet(t, w, p, sp, 120, 1, gradeNormal), false},
			{"每日 别的物种不行", daily, bountyTestPet(t, w, p, other, 130, 0, gradeUpper), false},
			{"每周 1 转 Lv140 极品", weekly, bountyTestPet(t, w, p, sp, 140, 1, gradeTop), true},
			{"每周 0 转 Lv140 极品不行", weekly, bountyTestPet(t, w, p, sp, 140, 0, gradeTop), false},
			{"每周 2 转不行", weekly, bountyTestPet(t, w, p, sp, 140, 2, gradeTop), false},
			{"每周 1 转 Lv139 不行", weekly, bountyTestPet(t, w, p, sp, 139, 1, gradeTop), false},
			{"每周 1 转 Lv140 上等（+5）不行", weekly, bountyTestPet(t, w, p, sp, 140, 1, gradeUpper), false},
		}
		for _, c := range cases {
			if got := w.bountyPetOK(c.o, c.pt); got != c.want {
				t.Errorf("%s：得到 %v，应为 %v", c.name, got, c.want)
			}
		}
		// 必须 1 级捕获的（捕获时就高等级的不行；经验之壶升上来的不影响捕获等级，所以可以）
		wild := bountyTestPet(t, w, p, sp, 130, 0, gradeTop)
		wild.GetLevel = 100
		if w.bountyPetOK(daily, wild) {
			t.Error("捕获时 Lv100 的不算练上来的")
		}
		wild.GetLevel = 0
		if w.bountyPetOK(daily, wild) {
			t.Error("没有捕获等级资料（NPC 给的）不算")
		}
		jar := bountyTestPet(t, w, p, sp, 125, 0, gradeUpper)
		jar.Exp = 0 // 经验之壶只改等级与经验，GetLevel 仍是 1
		if !w.bountyPetOK(daily, jar) {
			t.Error("1 级捕获、经验之壶升上来的应该算")
		}
	})
}

// ---------------- 领奖：交宠 / 讨伐、三选一、不给石币、不能重复 ----------------

// bountyFindDay 找一个日期：每日（或每周）这一天是 kind 这个种类，纪元 era。
func bountyFindDay(t *testing.T, w *World, era int, weekly bool, kind int) time.Time {
	t.Helper()
	pool := w.bountyPetPool(era)
	for _, d := range bountyDays(bountyT0, 40) {
		if bountyOrderFor(d, era, weekly, pool).Kind == kind {
			return d
		}
	}
	t.Fatal("找不到合适的日期")
	return time.Time{}
}

func bountyClock(w *World, d time.Time) { w.now = func() time.Time { return d } }

// bountyRowText 悬赏官主表第 idx 行（1 今日、2 本周）所有看得到的字：名称、单位栏、价钱栏、状态、说明区。
func bountyRowText(w *World, p *entity, idx int) string {
	r := w.bountyMainRows(p)[idx-1]
	return strings.Join([]string{r.name, r.unitTxt, r.priceTxt, r.state, r.info}, "|")
}

func TestBountyClaimPetThreeChoices(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	for _, weekly := range []bool{false, true} {
		for reward := 1; reward <= 3; reward++ {
			name := fmt.Sprintf("bclaim%v%d", weekly, reward)
			c, _ := enterPlayer(t, w, db, name, 100000, 140)
			id := int(c.ID)
			w.Do(func() {
				p := w.players[id]
				w.setEra(p, Era40)
				day := bountyFindDay(t, w, Era40, weekly, bountyKindPet)
				bountyClock(w, day)
				o := w.bountyOrder(p, day, weekly)
				lv, trans := 120, 0
				want, goodDelta := 500, gradeUpper // 每日收上等以上
				if weekly {
					lv, trans, want, goodDelta = 140, 1, 3000, gradeTop // 每周只收极品档，奖 3000
				}
				good := bountyTestPet(t, w, p, o.Species, lv, trans, goodDelta)
				bad := bountyTestPet(t, w, p, o.Species, lv, trans, goodDelta-1) // 差一点点，不合格
				mount := bountyTestPet(t, w, p, o.Species, lv, trans, gradeTop)
				p.pets.Pets = [PetSlots]*Pet{mount, bad, good, nil, nil}
				p.pets.Battle, p.pets.Ride = 0, -1 // #1（也合格）出战中：不能被选
				g0, v0, f0 := p.char.Gold, w.getVouchers(p), p.char.Fame/100
				e0 := w.loadPetEco(p).GeneEssence

				// 候选只有 #3（出战的 #1 不在候选，#2 品相差一点）：直接进预览
				w.psOffer(p, func(picks []int) psDealPlan { return w.planBountyClaim(p, weekly, reward, picks) })
				pv := psTestPreview(p)
				if !strings.Contains(pv, "交出：#3") {
					t.Fatalf("应只交 #3：%q", pv)
				}
				rn := [...]string{"", "点券", "精华", "声望"}[reward]
				if !strings.Contains(pv, fmt.Sprintf("%s%d", rn, want)) {
					t.Errorf("预览应写 %s%d：%q", rn, want, pv)
				}
				for _, s := range []string{fmt.Sprintf("点券%d", want), fmt.Sprintf("精华%d", want), fmt.Sprintf("声望%d", want), "三选一"} {
					if !strings.Contains(pv, s) {
						t.Errorf("预览要写明三种各能拿多少，缺「%s」：%q", s, pv)
					}
				}
				if strings.Contains(pv, "石币") {
					t.Errorf("不给石币：%q", pv)
				}
				psTestAnswer(t, w, p, BtnYes)
				if p.pets.Pets[2] != nil || p.pets.Pets[0] != mount || p.pets.Pets[1] != bad {
					t.Fatalf("只该交出 #3")
				}
				if p.char.Gold != g0 {
					t.Errorf("不能给石币：%d → %d", g0, p.char.Gold)
				}
				dv, de, df := w.getVouchers(p)-v0, w.loadPetEco(p).GeneEssence-e0, p.char.Fame/100-f0
				wantV, wantE, wantF := 0, 0, 0
				switch reward {
				case 1:
					wantV = want
				case 2:
					wantE = want
				case 3:
					wantF = want
				}
				if dv != wantV || de != wantE || df != wantF {
					t.Errorf("weekly=%v reward=%d：点券 %+d 精华 %+d 声望 %+d，应为 %d / %d / %d", weekly, reward, dv, de, df, wantV, wantE, wantF)
				}
				// 完成后不能重复领
				if rec := w.loadPetEco(p).Bty; !rec.done(weekly, day) {
					t.Fatal("应记为已完成")
				}
				p.pets.Pets[2] = bountyTestPet(t, w, p, o.Species, lv, trans, goodDelta)
				v1 := w.getVouchers(p)
				w.psOffer(p, func(picks []int) psDealPlan { return w.planBountyClaim(p, weekly, reward, picks) })
				if p.psPending != nil && p.psPending.deal != nil {
					t.Fatal("完成后不该再有预览")
				}
				if w.getVouchers(p) != v1 || p.pets.Pets[2] == nil {
					t.Fatal("完成后不能重复领")
				}
				// 主表那一行变成已完成
				w.openBountyMain(p, nil)
				row := 1
				if weekly {
					row = 2
				}
				if got := bountyRowText(w, p, row); !strings.Contains(got, "已完成") {
					t.Errorf("主表应显示已完成：%q", got)
				}
			})
		}
	}
}

// 合格的有两只时先挑；只剩出战 / 骑乘中的合格宠要提示先换下来；一只都没有说明条件。
func TestBountyPickAndBusyMessages(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := enterPlayer(t, w, db, "bpick", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		day := bountyFindDay(t, w, Era40, false, bountyKindPet)
		bountyClock(w, day)
		o := w.bountyOrder(p, day, false)
		a := bountyTestPet(t, w, p, o.Species, 121, 0, gradeUpper)
		b := bountyTestPet(t, w, p, o.Species, 130, 0, gradeUpper)
		p.pets.Pets = [PetSlots]*Pet{a, b, nil, nil, nil}
		p.pets.Battle, p.pets.Ride = -1, -1
		w.psOffer(p, func(picks []int) psDealPlan { return w.planBountyClaim(p, false, 1, picks) })
		if p.window == nil || p.window.seq != psSeqDealPick {
			t.Fatalf("两只合格应先挑：%+v", p.window)
		}
		psTestPick(t, w, p, 2)
		if pv := psTestPreview(p); !strings.Contains(pv, "交出：#2") {
			t.Fatalf("挑了 #2 应预览交出 #2：%q", pv)
		}
		psTestAnswer(t, w, p, BtnNo) // 取消不扣
		if p.pets.Pets[0] != a || p.pets.Pets[1] != b {
			t.Fatal("取消不该交宠物")
		}
		// 两只都在出战 / 骑乘中：提示先换下来
		p.pets.Battle, p.pets.Ride = 0, 1
		cl.take()
		w.bountyPick(p, nil, false)
		said := false
		for _, m := range cl.take() {
			if s := fmt.Sprintf("%+v", m); strings.Contains(s, "出战") && strings.Contains(s, "先换下来") {
				said = true
			}
		}
		if !said || p.window != nil && p.window.seq == psSeqBountyReward {
			t.Error("只剩出战、骑乘中的合格宠：要提示先换下来，不进奖励选择")
		}
		// 一只合格的都没有
		p.pets.Pets = [PetSlots]*Pet{nil, nil, nil, nil, nil}
		p.pets.Battle, p.pets.Ride = -1, -1
		cl.take()
		w.bountyPick(p, nil, false)
		said = false
		for _, m := range cl.take() {
			if s := fmt.Sprintf("%+v", m); strings.Contains(s, "需要随身带着") && strings.Contains(s, "Lv120") {
				said = true
			}
		}
		if !said {
			t.Error("没有合格宠物时要写条件")
		}
	})
}

// 讨伐：打赢才算（输、逃都不算也不扣）；赢了领奖三选一，不给石币；领完不能重复。
func TestBountyFightWinOnlyAndClaim(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	for _, weekly := range []bool{false, true} {
		c, cl := enterPlayer(t, w, db, fmt.Sprintf("bfight%v", weekly), 100000, 140)
		id := int(c.ID)
		w.Do(func() {
			p := w.players[id]
			w.setEra(p, Era40)
			day := bountyFindDay(t, w, Era40, weekly, bountyKindFight)
			bountyClock(w, day)
			o := w.bountyOrder(p, day, weekly)
			want := 500
			if weekly {
				want = 3000
			}
			// 还没打赢就领：不行
			w.psOffer(p, func(picks []int) psDealPlan { return w.planBountyClaim(p, weekly, 1, picks) })
			if p.psPending != nil && p.psPending.deal != nil {
				t.Fatal("没打赢不能领奖")
			}
			// 输 / 逃：不记赢、不扣东西
			g0, v0 := p.char.Gold, w.getVouchers(p)
			for _, res := range []string{"lose", "escape"} {
				w.bountyFightEnd(p, weekly, day, "测试头目", res)
				if w.loadPetEco(p).Bty.won(weekly, day) {
					t.Fatalf("%s 不该算打赢", res)
				}
			}
			if p.char.Gold != g0 || w.getVouchers(p) != v0 {
				t.Fatal("输了不扣东西")
			}
			// 赢：记下已击败（主表显示待领奖）
			cl.take()
			w.bountyFightEnd(p, weekly, day, "测试头目", "win")
			if !w.loadPetEco(p).Bty.won(weekly, day) || w.loadPetEco(p).Bty.done(weekly, day) {
				t.Fatal("赢了应记已击败、还没领")
			}
			// 打赢那一刻不弹任何窗口（客户端还在播最后一回合）：只有一句提示，要再找悬赏官对话才选奖励
			if p.window != nil || p.psPending != nil {
				t.Errorf("打赢后不该直接开领奖窗：window %+v pending %+v", p.window, p.psPending)
			}
			told := false
			for _, m := range cl.take() {
				switch v := m.(type) {
				case *proto.ShopWindow, *proto.NpcWindow:
					t.Errorf("打赢后不该送窗口：%+v", v)
				case *proto.ChatMsg:
					if strings.Contains(v.Text, "再找悬赏官对话领奖") {
						told = true
					}
				}
			}
			if !told {
				t.Error("打赢后应提示再找悬赏官对话领奖")
			}
			w.openBountyMain(p, nil)
			row := 1
			if weekly {
				row = 2
			}
			if got := bountyRowText(w, p, row); !strings.Contains(got, "待领奖") {
				t.Errorf("主表应显示待领奖：%q", got)
			}
			// 领奖：选声望
			f0 := p.char.Fame / 100
			w.psOffer(p, func(picks []int) psDealPlan { return w.planBountyClaim(p, weekly, 3, picks) })
			pv := psTestPreview(p)
			if !strings.Contains(pv, fmt.Sprintf("声望%d", want)) || strings.Contains(pv, "石币") || strings.Contains(pv, "交出：#") {
				t.Errorf("讨伐领奖预览不对：%q", pv)
			}
			psTestAnswer(t, w, p, BtnYes)
			if p.char.Fame/100 != f0+want || p.char.Gold != g0 || w.getVouchers(p) != v0 {
				t.Errorf("应只加声望 %d：声望 %d→%d 石币 %d→%d 点券 %d→%d", want, f0, p.char.Fame/100, g0, p.char.Gold, v0, w.getVouchers(p))
			}
			// 不能重复领、不能再挑战
			w.psOffer(p, func(picks []int) psDealPlan { return w.planBountyClaim(p, weekly, 1, picks) })
			if p.psPending != nil && p.psPending.deal != nil {
				t.Fatal("完成后不能重复领")
			}
			cl.take()
			w.bountyPick(p, nil, weekly)
			if p.fight != nil {
				t.Fatal("完成后不该再开战")
			}
			_ = o
		})
	}
}

// 讨伐开战：真的开得了战（敌人数值、k 表、不逃跑等见 psbounty_k_test.go）。
func TestBountyFightStartsBattle(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "bfightgo", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		day := bountyFindDay(t, w, Era40, false, bountyKindFight)
		bountyClock(w, day)
		w.bountyPick(p, nil, false)
		if p.fight == nil {
			t.Fatal("接受讨伐单应直接开战")
		}
	})
}

// ---------------- 喊话 ----------------

func TestBountyShout(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := enterPlayer(t, w, db, "bshout", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		day := bountyFindDay(t, w, Era40, false, bountyKindPet) // 每日交宠
		bountyClock(w, day)
		od, ow := w.bountyOrder(p, day, false), w.bountyOrder(p, day, true)
		text := w.bountyShoutText(p, day)
		for _, want := range []string{"【悬赏】", "今日", "本周", "渔村羽毛店旁的石墙边", "500", fmt.Sprint(ow.Reward), "三选一"} {
			if !strings.Contains(text, want) {
				t.Errorf("喊话缺「%s」：%q", want, text)
			}
		}
		if od.Kind == bountyKindPet && !strings.Contains(text, w.bountyPetName(od.Species)) {
			t.Errorf("喊话要用宠物正式名字：%q", text)
		}
		if ow.Kind == bountyKindPet && !strings.Contains(text, w.bountyPetName(ow.Species)) {
			t.Errorf("喊话要用宠物正式名字：%q", text)
		}
		// 完成的那一单不再喊；两单都完成就不喊
		d := w.loadPetEco(p)
		d.Bty.setDone(false, day)
		w.savePetEco(p, d)
		if t1 := w.bountyShoutText(p, day); strings.Contains(t1, "今日") || !strings.Contains(t1, "本周") {
			t.Errorf("今日完成后只该喊本周：%q", t1)
		}
		d = w.loadPetEco(p)
		d.Bty.setDone(true, day)
		w.savePetEco(p, d)
		if t2 := w.bountyShoutText(p, day); t2 != "" {
			t.Errorf("两单都完成了就不喊：%q", t2)
		}
		d = w.loadPetEco(p)
		d.Bty = psBountyRec{}
		w.savePetEco(p, d)

		// 公共频道（world）、只发真人；间隔没到不喊、到了喊
		clone := &entity{id: 987654, kind: "player", isClone: true, client: &fakeClient{}, char: p.char}
		w.players[clone.id] = clone
		defer delete(w.players, clone.id)
		cl.take()
		now := day
		w.now = func() time.Time { return now }
		w.bountyShoutAt = time.Time{}
		w.tickBountyShout() // 第一次只记时间
		if len(cl.take()) != 0 {
			t.Fatal("第一次呼叫不该喊")
		}
		now = now.Add(bountyShoutEvery - time.Second)
		w.tickBountyShout()
		if len(cl.take()) != 0 {
			t.Fatal("间隔没到不该喊")
		}
		now = now.Add(2 * time.Second)
		w.tickBountyShout()
		var got *proto.ChatMsg
		for _, m := range cl.take() {
			if cm, ok := m.(*proto.ChatMsg); ok {
				got = cm
			}
		}
		if got == nil || got.Channel != "world" || !strings.Contains(got.Text, "【悬赏】") {
			t.Fatalf("到时间应在公共频道喊：%+v", got)
		}
		if len(clone.client.(*fakeClient).take()) != 0 {
			t.Error("分身不该收到喊话")
		}
	})
	if bountyShoutEvery != 10*time.Minute {
		t.Errorf("正式的喊话间隔是 10 分钟：%v", bountyShoutEvery)
	}
}

// ---------------- 旧存档 ----------------

func TestBountyOldKVLoads(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "boldkv", 100000, 140)
	id := int(c.ID)
	old := `{"gene":321,"bounty":{"date":"2026-11-26","era":1,"orders":[{"id":1,"title":"旧单","species":[91],"minLv":60,"minGrow":4.6,"rv":240,"rg":40000,"rge":25,"done":true}]}}`
	if err := db.PutKV(context.Background(), fmt.Sprintf("ps_peteco:%d", id), old); err != nil {
		t.Fatal(err)
	}
	w.Do(func() {
		p := w.players[id]
		d := w.loadPetEco(p)
		if d.GeneEssence != 321 {
			t.Fatalf("旧档读进来精华不变：%d", d.GeneEssence)
		}
		if d.Bty != (psBountyRec{}) {
			t.Fatalf("旧的每天 3 单不该变成新的完成记录：%+v", d.Bty)
		}
		day := bountyFindDay(t, w, Era25, false, bountyKindFight)
		bountyClock(w, day)
		w.openBountyMain(p, nil) // 不出错
		w.savePetEco(p, d)
	})
	raw, _ := db.GetKV(context.Background(), fmt.Sprintf("ps_peteco:%d", id))
	if strings.Contains(raw, "bounty") {
		t.Errorf("存档后旧的 bounty 状态应消失：%s", raw)
	}
}

// ---------------- 悬赏官与精华回收所 NPC ----------------

func TestBountyOfficerNPC(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	var officer, eco *entity
	w.Do(func() {
		for _, e := range w.floors[bountyOfficerFloor] {
			if e.npc != nil && e.npc.Function == "PSBounty" {
				officer = e
			}
		}
		for _, e := range w.floors[psHallFloor] {
			if e.npc != nil && e.npc.Function == "PSPetEco" {
				eco = e
			}
		}
	})
	if officer == nil || officer.name != "悬赏官" || officer.floor != 2000 {
		t.Fatalf("渔村户外（2000）应有悬赏官：%+v", officer)
	}
	if officer.sprite != bountyOfficerSpr || officer.x != 68 || officer.y != 64 || officer.dir != 3 {
		t.Errorf("悬赏官应站在羽毛店旁石墙西侧的 (68,64)、朝向 3：%+v", officer)
	}
	f := g.Floors[2000]
	if !g.Tiles.Walkable(f, officer.x, officer.y) {
		t.Error("悬赏官站的格子要是能走的地面")
	}
	// 不和别的 NPC 叠在一起；卖羽毛的巫女（67,62）在他的附近
	for _, n := range g.NPCs[2000] {
		if n.X == officer.x && n.Y == officer.y {
			t.Errorf("和 %s 叠在一起", n.Name)
		}
	}
	feather := false
	for _, n := range g.NPCs[2000] {
		if n.Name == "巫女" && n.X == 67 && n.Y == 62 {
			feather = max(abs(officer.x-n.X), abs(officer.y-n.Y)) <= 3
		}
	}
	if !feather {
		t.Error("悬赏官应在卖羽毛的巫女（67,62）附近")
	}
	if want := "羽毛店"; !strings.Contains(bountyOfficerWhere, want) {
		t.Errorf("找人的说法要写新位置：%s", bountyOfficerWhere)
	}
	t.Logf("悬赏官：楼层 %d (%d,%d) 面向 %d，站的是「%s」", officer.floor, officer.x, officer.y, officer.dir, f.Name)
	// 任何纪元都在（没有纪元门槛）
	if _, locked := psNPCMinEra["PSBounty"]; locked {
		t.Error("悬赏官任何纪元都在")
	}
	// 点悬赏官：两行（今日、本周）
	c, cl := enterPlayer(t, w, db, "bofficer", 100000, 50)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.placeOnFloor(p, 2000, 69, 64, 6)
		cl.take()
		w.psTalk(p, officer)
		sw := psLastShop(cl)
		if p.window == nil || p.window.seq != psSeqBountyMain || p.window.kind != "shop" || sw == nil || !sw.Plain || !sw.SellOnly {
			t.Fatalf("应开悬赏官（原版道具店样式、第一层只有「离开」）：%+v / %+v", p.window, sw)
		}
		if len(sw.Items) != 2 || !strings.HasPrefix(sw.Items[0].Name, "今日") || !strings.HasPrefix(sw.Items[1].Name, "本周") {
			t.Errorf("今日与本周各一行：%+v", sw.Items)
		}
		for _, it := range sw.Items {
			if strings.Contains(it.Name+it.UnitText+it.PriceText+it.Info, "石币") || it.UnitText != "奖励" && it.UnitText != "待领奖" || it.Image != 0 {
				t.Errorf("悬赏不给石币、单位栏写奖励、不放图：%+v", it)
			}
		}
	})
	// 宠物经济中心改成精华回收所：直接开回收所，没有只有一项的选单、也没有悬赏入口
	if eco == nil || eco.name != "精华回收所" {
		t.Fatalf("宠物经济中心应改名精华回收所：%+v", eco)
	}
	w.Do(func() {
		p := w.players[id]
		w.psTalk(p, eco)
		if p.window == nil || p.window.seq != psSeqGeneExtract {
			t.Fatalf("点精华回收所应直接开回收所：%+v", p.window)
		}
		if p.window.buttons&BtnPrev != 0 {
			t.Error("回收所没有上一层可返回")
		}
		for _, r := range p.window.shop {
			if strings.Contains(r.name, "悬赏") || strings.Contains(r.info, "悬赏") {
				t.Errorf("回收所里不该有悬赏：%+v", r)
			}
		}
	})
}
