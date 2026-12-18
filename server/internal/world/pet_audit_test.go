package world

import (
	"strings"
	"testing"

	"sa/server/internal/battle"
)

func TestPetAuditOfficialRules(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, g := setup(t)

	// 1. Novice Tigers (161..164) must be completely removed, and EID 2481..2484 must point to original Tigers (191..194)
	for tid := 161; tid <= 164; tid++ {
		if g.Battle.Temps[tid] != nil {
			t.Fatalf("novice tiger TempNo %d should be removed", tid)
		}
	}
	for i, eid := range []int{2481, 2482, 2483, 2484} {
		en := g.Battle.Enemies[eid]
		if en == nil || en.TempNo != 191+i {
			t.Fatalf("EID %d expected original tiger TempNo %d, got %+v", eid, 191+i, en)
		}
	}

	// 2. Restored official stats (no more inflated 137~149 totals on sacred beasts / horse zodiacs)
	statExpect := map[int][2]int{
		777:  {117, 117}, // 白虎 佩露夏
		// 马年兽 2026-11-28 按正服 0 转实测（We Love SA，每只约 29 条）的三围与血成长再下调；
		// 减哪一项照属性来：地留耐、水留体、火留腕、风留速（用户定的原则）。四维 24/37/30/24、27/39/25/23、24/45/23/23、23/38/24/31。
		901:  {115, 115}, // 地马年
		902:  {114, 114}, // 水马年
		903:  {115, 115}, // 火马年
		904:  {116, 116}, // 风马年
		918:  {118, 118}, // 青龙 凯恩（2026-11-28 照官方改成 23/37/12/46，原断言 121）
		933:  {122, 122}, // 朱雀 菲奇亚
		1140: {122, 122}, // 玄武 美拉
	}
	for tid, rng := range statExpect {
		tmp := g.Battle.Temps[tid]
		if tmp == nil {
			t.Fatalf("missing official template %d", tid)
		}
		tot := tmp.Base[0] + tmp.Base[1] + tmp.Base[2] + tmp.Base[3]
		if tot < rng[0] || tot > rng[1] {
			t.Fatalf("TempNo %d (%s) total base=%d outside official range %v", tid, tmp.Name, tot, rng)
		}
	}

	// 3. Restored missing official pets & renamed 艾比斯 / 2D 五色人龙
	for tid, wantName := range map[int]string{
		995: "艾比斯", 955: "史凯勒顿", 1450: "古斯特", 1451: "雷尔",
		1452: "艾斯卓恩", 1453: "绿三角龙", 1454: "红三角龙", 1397: "阔尔达",
		1282: "2D利则诺顿", 1283: "2D扬奇洛斯", 1284: "2D邦奇诺", 1285: "2D布鲁顿", 1286: "2D邦浦洛斯",
	} {
		tmp := g.Battle.Temps[tid]
		if tmp == nil || tmp.Name != wantName {
			t.Fatalf("TempNo %d expected %q, got %+v", tid, wantName, tmp)
		}
	}

	// 4. Official Tigers (including 橘虎 779 玛斯贝卡, 蓝水虎 776 普鲁夏, 黑虎 778 萨格鲁) all exist
	for _, tid := range []int{191, 192, 193, 194, 776, 777, 778, 779} {
		if g.Battle.Temps[tid] == nil {
			t.Fatalf("official tiger TempNo %d missing", tid)
		}
	}

	// 5. Capture authority + 3.0 2D Five-Color Humanoid Dragon Awakening Altar end-to-end
	c, _ := petOwner(t, w, db, "petauditor", 120, 100)
	cid := int(c.ID)
	w.Do(func() {
		p := w.players[cid]
		// Clear starter pets so slots are free
		p.pets.Pets = [5]*Pet{}
		p.pets.Battle, p.pets.Ride = -1, -1

		// Exchange-only pets must NEVER be catchable in battle
		for _, tid := range []int{777, 901, 918, 933, 1140, 1211, 1282, 304} {
			d := &battle.Fighter{Seed: &battle.PetSeed{TempNo: tid, Capture: true}}
			if w.canCapture(p, d) {
				t.Fatalf("exchange-only TempNo %d must not be catchable in battle", tid)
			}
		}

		// Quest guardian 695 only catchable on quest floor 32004..32012
		guard := &battle.Fighter{Seed: &battle.PetSeed{TempNo: 695, Capture: true}}
		p.floor = 2000
		if w.canCapture(p, guard) {
			t.Fatalf("fire guardian 695 must not be catchable outside quest floor")
		}
		p.floor = 32004
		if !w.canCapture(p, guard) {
			t.Fatalf("fire guardian 695 should be catchable on quest floor 32004")
		}

		// Verify Era-grouped Quest Catalog (#3)
		w.setEra(p, Era25)
		cat := w.questCatalog(p, w.questLog(p), w.availableQuests(p))
		if len(cat) < 70 {
			t.Fatalf("expected >=70 quests in era catalog, got %d", len(cat))
		}
		foundLocked30 := false
		for _, q := range cat {
			if q.ID == 32 && q.State == "[锁·需3.0]" {
				foundLocked30 = true
			}
		}
		if !foundLocked30 {
			t.Fatalf("expected Era 3.0 quest #32 to be marked [锁·需3.0] while in Era25")
		}

		// Verify the single pet warehouse (宠物寄放栏，原版宠物店与 ESC 随身寄放共用，单机版 60 格) & Gene Lab (#4)
		w.PrivateServer = true
		if got := w.poolLimit(p); got != psPetPoolMax {
			t.Fatalf("单机版宠物寄放栏容量应是 %d，实际 %d", psPetPoolMax, got)
		}
		w.PrivateServer = false
		if got := w.poolLimit(p); got != min(PoolPetMax, p.char.Trans*2+5) {
			t.Fatalf("上游（非单机）宠物寄放栏容量应照原版 转生×2+5，实际 %d", got)
		}
		testPet := w.createAuthenticPet(55, p.char.ID, false)
		p.pets.Pets[0] = testPet
		w.openPetEcoHub(p)
		// Lv.1 宠应被硬门槛 Lv120+ 拦截拒绝
		w.handlePetEcoPick(p, 1)
		eco := w.loadPetEco(p)
		if eco.GeneEssence != 0 || p.pets.Pets[0] == nil {
			t.Fatalf("lv1 pet should be rejected by Lv120+ recycle gate: gene=%d bag0=%v", eco.GeneEssence, p.pets.Pets[0])
		}
		// 升至 Lv.125 后：先预览「可换 N 精华」，按取消不销毁，按确定才回收
		p.pets.Pets[0].Level = 125
		wantGe, _, _ := w.calcPetRecycleEssence(p.pets.Pets[0])
		w.handlePetEcoPick(p, 1)
		if pv := psTestPreview(p); !strings.Contains(pv, "精华"+itoa(wantGe)) || !strings.Contains(pv, "无法撤回") {
			t.Fatalf("回收前应预览可换 %d 精华并写明无法撤回：%q", wantGe, pv)
		}
		psTestAnswer(t, w, p, BtnNo)
		if eco = w.loadPetEco(p); eco.GeneEssence != 0 || p.pets.Pets[0] == nil {
			t.Fatalf("预览按取消不该回收：gene=%d", eco.GeneEssence)
		}
		w.handlePetEcoPick(p, 1)
		psTestAnswer(t, w, p, BtnYes)
		eco = w.loadPetEco(p)
		if eco.GeneEssence != wantGe {
			t.Fatalf("回收得到的精华应与预览一致 %d，实际 %d", wantGe, eco.GeneEssence)
		}
		if eco.GeneEssence <= 0 || p.pets.Pets[0] != nil {
			t.Fatalf("lv125 pet recycle failed: gene=%d bag0=%v", eco.GeneEssence, p.pets.Pets[0])
		}

		// 3.0 2D Five-Color Humanoid Dragon Awakening Altar（红线 9：要献祭 Lv79 MM；实际走的 psExchange2DDragonV2）
		w.setEra(p, Era30)
		w.addVouchers(p, 2000)
		p.char.Gold = 500000

		d1 := w.createAuthenticPet(54, p.char.ID, true) // 利则诺顿 T:91
		d1.Trans = 1
		d1.Alloc = [4]int{32, 44, 26, 22} // 1-trans high-growth stats
		for d1.Level < 125 {
			w.petLevelUp(d1)
			d1.Level++
		}
		d2 := w.createAuthenticPet(54, p.char.ID, true)
		d2.Alloc = [4]int{29, 39, 23, 19}
		for d2.Level < 105 {
			w.petLevelUp(d2)
			d2.Level++
		}
		mm := &Pet{TempNo: 401, Name: "玛蕾菲雅", Level: 1, GetLevel: 1, Rank: 1, Alloc: [4]int{26, 26, 26, 26},
			Vital: 520, Str: 520, Tgh: 520, Dex: 520, Born: &[4]int{520, 520, 520, 520}}
		for mm.Level < 79 {
			w.petLevelUp(mm)
			mm.Level++
		}
		p.pets.Pets[0] = d1
		p.pets.Pets[1] = d2
		p.pets.Pets[2] = mm

		for d2.Level < tableA2DDragonLv { // V2：两只人龙都要 Lv120+
			w.petLevelUp(d2)
			d2.Level++
		}
		rc := tableA2DRecipes[0] // 利则诺顿 → 2D利则诺顿
		if rc.SrcTemp != 91 || rc.EID != 2689 {
			t.Fatalf("2D 配方第 1 项应是利则诺顿 → 2D利则诺顿：%+v", rc)
		}
		// 没带 MM：不能觉醒，什么都不扣
		p.pets.Pets[2] = nil
		v0 := w.getVouchers(p)
		w.psExchange2DDragonV2(p, rc)
		if p.pets.Pets[0] != d1 || p.pets.Pets[1] != d2 || w.getVouchers(p) != v0 || p.char.Gold != 500000 {
			t.Fatalf("没有 Lv79 MM 不应觉醒 2D 人龙：pets=%+v 券 %d→%d 石 %d", p.pets.Pets, v0, w.getVouchers(p), p.char.Gold)
		}
		// MM 在送信中也不能当祭品
		p.pets.Pets[2] = mm
		mm.Away = true
		w.psExchange2DDragonV2(p, rc)
		if p.pets.Pets[2] != mm || w.getVouchers(p) != v0 {
			t.Fatal("送信中的 MM 不应被献祭")
		}
		mm.Away = false
		// 出战宠永远不当祭品：主祭人龙在出战时要先换下来
		p.pets.Battle = 0
		w.psExchange2DDragonV2(p, rc)
		if p.pets.Pets[0] != d1 || w.getVouchers(p) != v0 || p.psPending != nil {
			t.Fatal("出战中的人龙不应被当成祭品")
		}
		p.pets.Battle = -1
		w.psExchange2DDragonV2(p, rc)
		psTestAnswer(t, w, p, BtnYes)
		var got *Pet
		sacrificed := true
		for _, pt := range p.pets.Pets {
			if pt != nil && pt.TempNo == 1282 {
				got = pt
			}
			if pt == d1 || pt == d2 || pt == mm {
				sacrificed = false
			}
		}
		if got == nil || !sacrificed {
			t.Fatalf("2D awakening failed (g1=%.2f g2=%.2f gmm=%.2f): pets=%+v",
				w.petGrowthSum(d1), w.petGrowthSum(d2), w.petGrowthSum(mm), p.pets.Pets)
		}
		if p.char.Gold != 500000-psFeeGold(tableA2DCostV, 0) || w.getVouchers(p) != v0-tableA2DCostV {
			t.Fatalf("expected %d vouchers + %d gold fee deducted, got 券 %d→%d 石 %d", tableA2DCostV, psFeeGold(tableA2DCostV, 0), v0, w.getVouchers(p), p.char.Gold)
		}
	})
}
