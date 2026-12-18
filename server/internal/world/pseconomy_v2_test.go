package world

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"sa/server/internal/battle"
	"sa/server/internal/data"
)

// TestMilestone1EconomyAndGrowthRules 验证本次落地的全部定稿核心规则：
// 1. EnemyRank 补回 130 档线（0转人龙/白虎归位 1 档，不再被压成 0 档）
// 2. 79 满石 MM 175 档转生还原官服 1 转成长曲线
// 3. 声望 ↔ 点券双向 10% 税互换
// 4. 骑乘证终极铁律（交 1转140 对应本体，0精华0点券）
// 5. 宠物回收硬门槛 Lv120+ 与同转阶评定
// 6. 大礼包严格校验背包空位 + 精选深层羽毛到访解锁
func TestMilestone1EconomyAndGrowthRules(t *testing.T) {
	// 1. 原版 EnemyRank (100/95/90/85/80/0) 验证（130 线仅用于 petReborn，二者严格分离）
	renlong := &data.EnemyTemp{Base: [4]int{24, 39, 19, 20}} // 红人龙 tot=102 → 0档
	baihu := &data.EnemyTemp{Base: [4]int{27, 43, 19, 28}}   // 白虎 tot=117 → 0档
	weak92 := &data.EnemyTemp{Base: [4]int{22, 24, 19, 27}}  // 呼拔拔 tot=92 → 2档
	weak78 := &data.EnemyTemp{Base: [4]int{18, 20, 20, 20}}  // tot=78 → 5档
	if got := data.EnemyRank(renlong); got != 0 {
		t.Fatalf("0转原版红人龙(tot=102)应为0档，实际=%d", got)
	}
	if got := data.EnemyRank(baihu); got != 0 {
		t.Fatalf("0转原版白虎(tot=117)应为0档，实际=%d", got)
	}
	if got := data.EnemyRank(weak92); got != 2 {
		t.Fatalf("0转原版tot=92应为2档，实际=%d", got)
	}
	if got := data.EnemyRank(weak78); got != 5 {
		t.Fatalf("0转原版tot=78应为5档，实际=%d", got)
	}

	// 2. 原版满石 MM(150→+9) + Lv130 Rank0(+2) 1转验证
	ansRen := petTransAns(150, 102, 130, 0, 0)
	ansBaihu := petTransAns(150, 117, 130, 0, 0)
	if ansRen != 113 {
		t.Fatalf("原版满石MM(150)转1代红人龙(102,Lv130,R0)新总档应为113，实际=%d", ansRen)
	}
	if ansBaihu != 128 {
		t.Fatalf("原版满石MM(150)转白虎(117,Lv130,R0)新总档应为128，实际=%d", ansBaihu)
	}
	// 验证 101..200 级敌人经验不再为 0
	if exp120 := data.EnemyExp(&data.Enemy{Exp: -1}, renlong, 120); exp120 <= 0 {
		t.Fatalf("120级怪基础经验不应为0，实际=%d", exp120)
	}
	if exp140 := data.EnemyExp(&data.Enemy{Exp: -1}, renlong, 140); exp140 <= 0 {
		t.Fatalf("140级怪基础经验不应为0，实际=%d", exp140)
	}

	// 3. 统一石币手续费公式验证
	if got := psFeeGold(1500, 200); got != 250000 {
		t.Fatalf("1500券+200精华手续费应为250000石币，实际=%d", got)
	}

	// 4. 骑乘证全部 0 精华 0 点券且表 A 不含麒麟
	for _, z := range psZodiacEggs {
		for _, p := range z.Pets {
			if p.EID == 2596 {
				t.Fatal("表A年兽之蛋不应包含已删除的麒麟")
			}
		}
	}
	_, _, g := setup(t)
	// 骑乘证 17 行（2026-11-27 补 4.0 九大家族七种）：按版本排，逐行核对名字、位元、模板号、纪元，标签只用正式名字
	wantCerts := []struct {
		name          string
		bit, tmp, era int
	}{
		{"左迪洛斯", 8, 302, Era25}, {"巴朵兰恩", 9, 303, Era25},
		{"帖拉所伊朵", 0, 304, Era40}, {"玛恩摩洛斯", 1, 264, Era40}, {"朵拉比斯", 2, 274, Era40}, {"拉奇鲁哥", 3, 71, Era40},
		{"扬奇洛斯", 4, 92, Era40}, {"卡达鲁卡斯", 5, 81, Era40}, {"卡卡金宝", 6, 234, Era40}, {"格尔格", 7, 144, Era40},
		{"斑尼迪克", 13, 812, Era40},
		{"佩露夏", rideBitBaihu, 777, Era40},
		{"罗多克雷", 11, 1095, Era80}, {"史卡鲁", 10, 1110, Era80},
		// 用户 2026-12-02：四圣兽里骑资质只有白虎，青龙、朱雀、玄武的证回到 8.0 通关
		{"凯恩", rideBitQinglong, 918, EraCleared}, {"菲奇亚", rideBitZhuque, 933, EraCleared}, {"美拉", rideBitXuanwu, 1140, EraCleared},
	}
	if len(psAllRideCertsV2) != len(wantCerts) {
		t.Fatalf("全版本骑乘证应有 %d 行，实际=%d", len(wantCerts), len(psAllRideCertsV2))
	}
	for i, wc := range wantCerts {
		r := psAllRideCertsV2[i]
		if r.Name != wc.name || r.Bit != wc.bit || r.ReqTempNo != wc.tmp || r.MinEra != wc.era {
			t.Errorf("骑乘证第 %d 行应是 %+v，实际 %+v", i+1, wc, r)
		}
		if g.Battle.Temps[r.ReqTempNo] == nil || g.Battle.Temps[r.ReqTempNo].Name != r.Name {
			t.Errorf("骑乘证 %s 的模板号 %d 对不上资料", r.Name, r.ReqTempNo)
		}
		if r.Label != fmt.Sprintf("[%s]%s证(1转140)", r.Ver, r.Name) {
			t.Errorf("骑乘证标签格式不对：%q", r.Label)
		}
		if i > 0 && r.MinEra < psAllRideCertsV2[i-1].MinEra {
			t.Errorf("骑乘证应按版本从早到晚排：%s 在 %s 后面", r.Name, psAllRideCertsV2[i-1].Name)
		}
	}

	// 5. 宠物限定特技严格不包含村庄常规技（背水2/一击必杀等）
	for _, sk := range psEssenceSpecialSkills {
		if sk.SkillID == 40 || sk.SkillID == 51 || sk.SkillID == 11 || sk.SkillID == 20 || sk.SkillID == 150 {
			t.Fatalf("常规村庄技能(%d:%s)不应出现在宠物精华特技商店", sk.SkillID, sk.Label)
		}
	}

	// 6. 任务行商红线检查：严禁出现魔界之门碎片(20613)或玛蕾菲雅灵石(19672..19687)
	for _, m := range psQuestMerchants {
		for _, of := range m.Offers {
			for _, id := range of.Items {
				if id == 20613 || (id >= 19672 && id <= 19687) {
					t.Fatalf("任务行商 %s 违反终极主线红线，包含禁卖道具 ID=%d", m.Name, id)
				}
			}
		}
	}

	// 7. Milestone 2 验证：四阶任务神装定价（T1 50~80、T2 120~200、T3 500~750、T4 900~1200）
	//    （过渡滋润3/4铠的中级点券表 psMidEquips 已整张删除）
	if len(psQuestEquipTiers) != 4 {
		t.Fatalf("任务神装应分4阶，实际=%d", len(psQuestEquipTiers))
	}
	for _, it := range psQuestEquipTiers[0].Items {
		if it.PriceV < 50 || it.PriceV > 80 {
			t.Fatalf("T1 任务装 %s 定价应在 50..80 券，实际=%d", it.Label, it.PriceV)
		}
	}
	for _, it := range psQuestEquipTiers[1].Items {
		if it.ItemID == 2775 { // 精灵王之弓：用户定 50 券（2026-11-27），不受 T2 区间限制
			if it.PriceV != 50 || !strings.Contains(it.Label, "50券") {
				t.Fatalf("精灵王之弓应 50 券（价格与选单文字都是）：%+v", it)
			}
			continue
		}
		if it.PriceV < 120 || it.PriceV > 200 {
			t.Fatalf("T2 任务装 %s 定价应在 120..200 券，实际=%d", it.Label, it.PriceV)
		}
	}
	// 合成素材 5 档物理 + 4 档 10/11 级精灵，PK 专柜 6 档（含从初级军需官移过来的日常补给）
	if len(psPhysMatGroups) != 5 || len(psSpiritMatGroups) != 4 || len(psPKCatalog) != 6 {
		t.Fatalf("素材/PK 专柜配置异常: phys=%d spirit=%d pk=%d", len(psPhysMatGroups), len(psSpiritMatGroups), len(psPKCatalog))
	}

	// 8. Milestone 3 验证：ESC 四大类白名单、版本地图锁与表A低价骑宠/任务宠 + 四大魔兽(2000券)
	// 迷宫深层 Boss/顶层必须禁止 /qwarp 空降
	for _, blocked := range []int{32021, 30691, 30695, 11215, 21215, 21015, 30016, 31706} {
		if qwarpAllowedFloor(blocked) {
			t.Fatalf("迷宫深层楼层 %d 不应允许 /qwarp 直接空降", blocked)
		}
	}
	// 四大类白名单放行（含用户确认的 21013 绿人龙、32018 蓝雷、500 波拉岛水雷、4.0 抓金暴 60054）
	for _, allowed := range []int{2000, 1000, 3000, 4000, 5000, 31401, 5501, 500, 60054, 817, 11201, 32001, 21013, 32018, 31806} {
		if !qwarpAllowedFloor(allowed) {
			t.Fatalf("四大类标准传送楼层 %d 应在 /qwarp 白名单中", allowed)
		}
	}
	// 版本锁核验：2.5 水坝洞(5501)与50年前英雄岛(500)，3.0 伊甸(7000)，4.0 地雷龙(60050)/金暴(60054)，5.0 泪之海(817)，6.0+ 高难(60085)
	if floorRequiredEra(5501) != Era25 || floorRequiredEra(500) != Era25 || floorRequiredEra(7000) != Era30 || floorRequiredEra(60050) != Era40 || floorRequiredEra(60054) != Era40 || floorRequiredEra(817) != Era50 || floorRequiredEra(60085) != Era60 {
		t.Fatalf("版本地图门槛映射错误: 5501=%d 500=%d 7000=%d 60050=%d 60054=%d 817=%d 60085=%d",
			floorRequiredEra(5501), floorRequiredEra(500), floorRequiredEra(7000), floorRequiredEra(60050), floorRequiredEra(60054), floorRequiredEra(817), floorRequiredEra(60085))
	}
	// 表A低价实用/骑宠档（7只，200~400券）与四大魔兽(+无魔兽)殿堂（统一2000券）
	if len(tableAUtilityPets) != 7 {
		t.Fatalf("表A低价骑宠/任务宠应为7只，实际=%d", len(tableAUtilityPets))
	}
	for _, u := range tableAUtilityPets {
		if u.CostV < 200 || u.CostV > 400 {
			t.Fatalf("表A低价宠 %s 定价应在200..400券，实际=%d", u.Name, u.CostV)
		}
	}
	// 魔兽改卖「魔兽之蛋」：五只（地火水风 + 无属性的雷帝斯洛）随机，价格与原来单只相同 2000 券
	if len(psMagicEgg.Pets) != 5 || psMagicEgg.CostV != 2000 || psMagicEgg.MinEra != Era50 {
		t.Fatalf("魔兽之蛋应是 5.0 起、2000 券、五只随机：%+v", psMagicEgg)
	}
}

func TestAuditRound7Fixes(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()

	// 1. 渔村收购行整个删掉了（2026-11-27 用户定）：大厅、渔村都不该再有收购行，原来的 P0-01 收购套利检查跟着失效
	for fl, es := range w.floors {
		for _, e := range es {
			if e.npc != nil && (e.npc.Function == "PSMarketBuyer" || e.npc.Name == "渔村收购行") {
				t.Fatalf("渔村收购行应已删除，仍存在于 %d (%d,%d)", fl, e.x, e.y)
			}
		}
	}

	// 2. 大厅 PSRebirth 已彻底删除
	for _, e := range w.floors[psHallFloor] {
		if e.npc != nil && e.npc.Function == "PSRebirth" {
			t.Fatalf("大厅 PSRebirth NPC 应已删除，仍存在于 (%d,%d)", e.x, e.y)
		}
	}

	// 3. P2-01 & P2-02 & P2-10: 金雷落点可走、水人龙 744 压过 743
	if f500 := g.Floors[500]; f500 != nil && !g.Tiles.Walkable(f500, 532, 500) {
		t.Fatalf("P2-01: 500 (532,500) 应为可走格")
	}
	if a := g.Battle.AreaAt(704, 246, 274); a == nil || a.Index != 744 {
		t.Fatalf("P2-02: 704 (246,274) 应命中 744 水人龙区，实际=%v", a)
	}
	// 2026-11-28 用户改定：漆黑 19/20F 加回钻石帖拉所依朵组 1053（钻石矿的来源 A，见 diamondore_test.go），原来「不应包含」的断言作废
	for _, fl := range []int{32019, 32020} {
		if a := g.Battle.AreaAt(fl, 10, 10); a == nil || !slices.Contains(a.Groups, 1053) {
			t.Fatalf("漆黑楼层 %d 应包含钻石帖拉所依朵组 1053", fl)
		}
	}

	// 4. P2-09: GMSV 原版 200 级敌经验表 Lv.140=3444, Lv.200=6460
	zeroTemp := &data.EnemyTemp{Base: [4]int{25, 25, 25, 25}}
	eAuto := &data.Enemy{Exp: -1}
	if exp140 := data.EnemyExp(eAuto, zeroTemp, 140); exp140 < 3444 {
		t.Fatalf("P2-09: Lv140 敌经验应 >= 3444, 实际=%d", exp140)
	}
	if exp200 := data.EnemyExp(eAuto, zeroTemp, 200); exp200 < 6460 {
		t.Fatalf("P2-09: Lv200 敌经验应 >= 6460, 实际=%d", exp200)
	}

	// 5. P2-07: 5.0 融合形态表映射到真实存在的 enemybase1 模板与有效动画图号
	for _, tc := range [][3][4]int{
		{{90, 10, 0, 0}, {25, 40, 20, 25}, {0, 5, 0, 0}},
		{{0, 100, 0, 0}, {30, 42, 20, 22}, {2, 6, 0, 0}},
		{{0, 0, 0, 100}, {22, 35, 18, 42}, {0, 2, 0, 8}},
		{{0, 0, 80, 20}, {24, 24, 38, 16}, {0, 0, 8, 0}},
	} {
		tid := pickFusionFormTemp(tc[0], tc[1], tc[2])
		tmp := g.Battle.Temps[tid]
		if tmp == nil || tmp.Image <= 0 {
			t.Fatalf("P2-07: 融合形态模板 %d 不存在或无有效动画图号", tid)
		}
	}

	// 6. P1-09: 装备抗性/回避/会心正确传入 playerFighter；且 /fameex 可在野外打开随身窗口
	c, cl := enterPlayer(t, w, db, "audit7_tester", 50000, 1)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		if def := g.Items[1595]; def != nil { // 盗贼的石笛：睡眠、混乱耐性 +85
			p.inv[3] = w.newItem(def)
		}
		f := w.playerFighter(p, 0)
		if f.Resist[battle.StSleep] <= 0 && f.Resist[battle.StConfusion] <= 0 {
			t.Fatalf("P1-09: 装备抗性未传入 Fighter.Resist: %+v", f.Resist)
		}
		if !w.handleCloneAndWarpCmd(p, "/fameex") {
			t.Fatalf("/fameex 随身声望点券互换指令应生效")
		}
		if p.window == nil || p.window.seq != psSeqFameEx || p.window.npc != 0 {
			t.Fatalf("/fameex 应打开随身 psSeqFameEx 窗口，实际=%+v", p.window)
		}
	})
	_ = cl.take()

	// 7. Round 8 复审修复验证：
	// (a) 全部 9 张曾被空遇敌区遮蔽的 8.0 地图均命中有效遇敌组，同时村庄(2000/3000)与漆黑20F入口安全区保持无随机遇敌
	for _, pt := range [][3]int{
		{7463, 10, 10}, {8102, 10, 10}, {8105, 10, 10}, {8106, 10, 10}, {8108, 10, 10},
		{8113, 25, 25}, {60085, 10, 10}, {60086, 10, 10}, {60087, 10, 10},
	} {
		a := g.Battle.AreaAt(pt[0], pt[1], pt[2])
		if a == nil || len(a.Groups) == 0 {
			t.Fatalf("地图 %d (%d,%d) 仍被空遇敌区遮蔽: %+v", pt[0], pt[1], pt[2], a)
		}
	}
	for _, safePt := range [][3]int{{2000, 50, 50}, {3000, 50, 50}, {32020, 15, 3}} {
		if a := g.Battle.AreaAt(safePt[0], safePt[1], safePt[2]); a != nil && len(a.Groups) > 0 {
			t.Fatalf("村庄/安全区 %d (%d,%d) 不应出现随机遇敌: %+v", safePt[0], safePt[1], safePt[2], a)
		}
	}
	// (b) 精华专柜：单项满的不超过 40；「普通」是合计 150（38/38/37/37）；「满石」是四项各 50（用户 2026-11-29 加的真满石）
	w.Do(func() {
		p := w.players[id]
		p.char.Gold = 1_000_000
		d := w.loadPetEco(p)
		d.GeneEssence = 1000
		w.savePetEco(p, d)
		w.handleEssenceMMShop(p, 2) // 体满单项
		psTestAnswer(t, w, p, BtnYes)
		w.handleEssenceMMShop(p, 6) // 普通（合计 150）
		psTestAnswer(t, w, p, BtnYes)
		w.handleEssenceMMShop(p, 7) // 满石（四项各 50）
		psTestAnswer(t, w, p, BtnYes)
		// 价钱（用户 2026-11-30 定）：单项的四只各 50 精华，普通 100，满石 200
		for i := 1; i <= 4; i++ {
			if of := psEssenceMMOffers[i]; of.CostE != 50 || !strings.Contains(of.Name, "单项") {
				t.Fatalf("单项的四只各卖 50 精华：%+v", of)
			}
		}
		if of := psEssenceMMOffers[5]; of.CostE != 100 || of.Name != "Lv79普通玛蕾菲雅" {
			t.Fatalf("合计 150 的那只叫普通玛蕾菲雅、卖 100 精华：%+v", of)
		}
		if of := psEssenceMMOffers[6]; of.CostE != 200 || of.Name != "Lv79满石玛蕾菲雅" || of.Alloc != [4]int{50, 50, 50, 50} {
			t.Fatalf("真满石叫满石玛蕾菲雅、四项各 50、卖 200 精华：%+v", of)
		}
		var foundSingle, foundFull, foundMax bool
		for _, pt := range p.pets.Pets {
			if pt == nil || pt.TempNo != 718 {
				continue
			}
			if pt.Alloc == [4]int{50, 50, 50, 50} {
				foundMax = true
				continue
			}
			sum := pt.Alloc[0] + pt.Alloc[1] + pt.Alloc[2] + pt.Alloc[3]
			if sum > 150 {
				t.Fatalf("精华专柜 MM 总档不应超过原版 150 上限: %v (sum=%d)", pt.Alloc, sum)
			}
			for _, v := range pt.Alloc {
				if v > 40 {
					t.Fatalf("精华专柜 MM 单项不应超过原版 40 上限: %v", pt.Alloc)
				}
			}
			if pt.Alloc == [4]int{40, 25, 25, 25} {
				foundSingle = true
			}
			if pt.Alloc == [4]int{38, 38, 37, 37} {
				foundFull = true
			}
		}
		if !foundSingle || !foundFull || !foundMax {
			t.Fatalf("精华专柜 MM 未按口径发放: single=%v 普通=%v 满石=%v", foundSingle, foundFull, foundMax)
		}
	})
	// (c) 旧存档超 150 档 MM 的分母校验：rawTotal1=175 时 sum(work) 不可超过 ans
	rawTotal1 := 175
	ma := [4]int{44, 44, 44, 43}
	pa := [4]int{24, 39, 19, 20}
	total2 := 102
	ans := petTransAns(min(150, rawTotal1), total2, 130, 0, 0)
	denom := rawTotal1 + total2*4
	workSum := 0
	for i := 0; i < 4; i++ {
		workSum += ans * (ma[i] + pa[i]*4) / denom
	}
	if workSum > ans {
		t.Fatalf("超 150 档 MM 转生分母未对齐，workSum=%d > ans=%d", workSum, ans)
	}
	// (d) World.Do 在世界退出后立即返回不阻塞
	w2 := New(g, db, w.log, 99)
	ctx, cancel := context.WithCancel(context.Background())
	doneRun := make(chan struct{})
	go func() {
		defer close(doneRun)
		w2.Run(ctx)
	}()
	cancel()
	<-doneRun
	doneDo := make(chan struct{})
	go func() {
		defer close(doneDo)
		w2.Do(func() {})
	}()
	select {
	case <-doneDo:
	case <-time.After(2 * time.Second):
		t.Fatal("World.Do 在 Run 退出后发生阻塞")
	}
}

// TestEraLeakAndEconomyFixes1126 验证 2026-11-26 晚用户拍板的经济、商店、快捷传送修正（B1 B3 B7 B8 B9 B22 B35 B39 C4 C6–C12 A12）。
func TestEraLeakAndEconomyFixes1126(t *testing.T) {
	// C4 C6 A12：快捷传送白名单
	// 2026-11-26 深夜：练级点改成少而精、只到 3.0，703/708 伊甸野外与 4.0 以后的练级楼层拿掉
	for _, fl := range []int{5509, 7025, 60041, 60100, 703, 708, 60050, 60085, 60300} {
		if qwarpAllowedFloor(fl) {
			t.Fatalf("楼层 %d 不应在 /qwarp 白名单里", fl)
		}
	}
	for _, fl := range []int{5501, 702, 705, 60009} {
		if !qwarpAllowedFloor(fl) {
			t.Fatalf("楼层 %d 应在 /qwarp 白名单里", fl)
		}
	}

	// B35 C7：任务行商货品归位
	where := map[int]string{}
	for _, m := range psQuestMerchants {
		for _, of := range m.Offers {
			for _, id := range of.Items {
				where[id] = m.FnName
			}
		}
	}
	// 推荐函(19696) 是金飞任务开头的门票，原版没有 NPC 发：用户定在 3.0 行商卖
	for id, want := range map[int]string{18553: "PSQuestShop182", 18554: "PSQuestShop182", 2549: "PSQuestShop25", 1537: "PSQuestShop30", 19696: "PSQuestShop30"} {
		if where[id] != want {
			t.Fatalf("道具 %d 应在 %s，实际在 %q", id, want, where[id])
		}
	}
	// 20218 是 4.0 讦谯龙任务的「柯奥海底隧道通行指南」，行商不能卖（买了能跳过前两站）
	for _, id := range []int{2418, 19727, 20148, 20218} {
		if where[id] != "" {
			t.Fatalf("道具 %d 应已下架，仍在 %s", id, where[id])
		}
	}

	// C8 C12：4.0 的装备、宠物、11–13 级素材不在 3.0 档
	for _, u := range tableAUtilityPets {
		if (u.Name == "萨格鲁" || u.Name == "朵拉比斯" || u.Name == "卡卡金宝") && (u.MinEra != Era40 || u.Ver != "4.0") {
			t.Fatalf("%s 应是 Era40/[4.0]，实际 %d %s", u.Name, u.MinEra, u.Ver)
		}
	}
	era40Eq := map[int]bool{20272: true, 20275: true, 20281: true, 20184: true, 20175: true}
	for _, tier := range psQuestEquipTiers {
		for _, it := range tier.Items {
			if era40Eq[it.ItemID] && it.MinEra != Era40 {
				t.Fatalf("%s 应是 Era40，实际 %d", it.Label, it.MinEra)
			}
		}
	}
	for _, g := range allMatGroups() {
		if g.MinEra < Era40 {
			for _, it := range g.Items {
				if it.ItemID >= 13074 && it.ItemID <= 13087 || it.ItemID >= 20948 && it.ItemID <= 21100 || it.ItemID >= 21583 && it.ItemID <= 21668 || it.ItemID >= 22156 && it.ItemID <= 22164 {
					t.Fatalf("11–13 级素材 %s 不应在 Era%d 档", it.Label, g.MinEra)
				}
			}
		}
	}

	// B3 C10：机暴证 4.0 且要五转；红暴/蓝暴证 2.5；纪元说明和骑证表一致
	for _, r := range psAllRideCertsV2 {
		switch r.ReqTempNo {
		case 302, 303:
			if r.MinEra != Era25 || r.ReqTrans != 0 {
				t.Fatalf("%s 证应是 Era25、不要求转数：%+v", r.Name, r)
			}
		case 304:
			if r.MinEra != Era40 || r.ReqTrans != 5 {
				t.Fatalf("机暴证应是 Era40 且要五转：%+v", r)
			}
		}
	}
	if s := getEraDef(Era30).Summary + getEraDef(Era25).UnlockNote; strings.Contains(s, "暴龙") {
		t.Fatalf("3.0 的纪元说明不应再写暴龙骑乘证：%s", s)
	}
	if !strings.Contains(getEraDef(Era25).Summary, "左迪洛斯/巴朵兰恩") || !strings.Contains(getEraDef(Era40).Summary, "帖拉所伊朵需五转") {
		t.Fatalf("纪元说明没跟骑证表对上：2.5=%q 4.0=%q", getEraDef(Era25).Summary, getEraDef(Era40).Summary)
	}
	// 纪元说明只用宠物正式名字（不写机暴、红暴、蓝暴、金暴、机豹、MM 之类俗称）
	for _, d := range eraDefs {
		if d.Era > Era40 {
			continue
		}
		for _, nick := range []string{"机暴", "红暴", "蓝暴", "金暴", "机豹", "MM"} {
			if strings.Contains(d.Summary+d.UnlockNote, nick) {
				t.Errorf("纪元 %s 的说明还有俗称「%s」：%s", d.Ver, nick, d.Summary+d.UnlockNote)
			}
		}
	}

	// B22：四维写成「体 腕 耐 敏」
	if got := petAllocText([4]int{38, 38, 38, 36}); got != "体 38 腕 38 耐 38 敏 36" {
		t.Fatalf("petAllocText=%q", got)
	}

	// B39：试炼塔 1~5 层（2.5 阶段）等级 50~92 递进；「五开成军」不送装备
	if _, lv, _, _ := towerStageInfo(eraTowerCap(Era25)); lv < 85 || lv > 100 {
		t.Fatalf("2.5 上限层怪物应约 Lv85–100，实际 Lv%d", lv)
	}
	if _, lv, _, _ := towerStageInfo(1); lv != 50 {
		t.Fatalf("第 1 层应 Lv50，实际 Lv%d", lv)
	}
	for _, m := range psMilestones {
		if m.giveEq {
			t.Fatalf("里程碑 %s 不应再送宠物装备", m.label)
		}
	}

	// B9：模拟 PK 每天前 5 胜给券
	var rec pkRecord
	day1 := time.Date(2026, 11, 26, 10, 0, 0, 0, time.Local)
	for i := 1; i <= 7; i++ {
		got := pkDailyVoucherGain(&rec, day1, 10)
		if (i <= psPKDailyVoucherWins) != (got == 10) {
			t.Fatalf("第 %d 胜点券=%d，前 %d 胜才给", i, got, psPKDailyVoucherWins)
		}
	}
	if got := pkDailyVoucherGain(&rec, day1.Add(24*time.Hour), 10); got != 10 || rec.DayWin != 1 {
		t.Fatalf("隔天应重新计数：got=%d dayWin=%d", got, rec.DayWin)
	}

	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := enterPlayer(t, w, db, "eco1126", 100000, 80)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]

		// B9：野外切磋 30 分钟冷却
		if left := w.wildDuelCooldownLeft(p); left != 0 {
			t.Fatalf("还没切磋过，冷却应为 0，实际 %d", left)
		}
		w.markWildDuelWin(p)
		if left := w.wildDuelCooldownLeft(p); left < wildDuelCooldown-5 {
			t.Fatalf("刚切磋胜利，冷却应接近 30 分钟，实际 %d 秒", left)
		}

		// B1：8.0 前买不到宠物装备
		w.addVouchers(p, 1000)
		v0 := w.getVouchers(p)
		w.setEra(p, Era70)
		w.handleHubPetEquip(p, 1)
		if w.getVouchers(p) != v0 {
			t.Fatalf("7.0 不应买到宠物装备（点券 %d → %d）", v0, w.getVouchers(p))
		}
		w.setEra(p, Era25)

		// B7：野外直接抓到的高等级宠不能回收精华，自己养上来的可以
		wild := w.createAuthenticPet(352, p.char.ID, false)
		wild.Level, wild.GetLevel = 130, 120
		if ge, _, _ := w.calcPetRecycleEssence(wild); ge != 0 {
			t.Fatalf("抓到时已 Lv120 的宠不应回收出精华，实际 %d", ge)
		}
		raised := w.createAuthenticPet(352, p.char.ID, false)
		raised.Level, raised.GetLevel = 130, 1
		if ge, _, _ := w.calcPetRecycleEssence(raised); ge <= 0 {
			t.Fatal("自己养到 Lv130 的宠应能回收出精华")
		}
		slot := w.addPet(p, wild)
		p.pets.Battle = slot
		w.handlePetEcoPick(p, slices.Index(psTrainSlots(p), slot)+1) // 回收所清单一行一只宠物（出战的也列，灰字）
		if p.pets.Pets[slot] == nil {
			t.Fatal("野外抓的高等级宠不应被分解掉")
		}
		p.pets.Pets[slot] = nil
		p.pets.Battle = -1

		// B3：机暴证 4.0 前锁着，4.0 但没五转也学不到
		p.pets.Pets[1] = &Pet{Name: "帖拉所伊朵", TempNo: 304, Trans: 1, Level: 140}
		w.setEra(p, Era40)
		p.char.Trans = 1
		p.menuPage = 0
		w.handleRideCertV2(p, nil, 0, 3)
		if p.pets.Licence[0]&1 != 0 || p.pets.Pets[1] == nil {
			t.Fatal("一转人物不应学到机暴证")
		}
		p.char.Trans = 5
		w.handleRideCertV2(p, nil, 0, 3)
		psTestAnswer(t, w, p, BtnYes)
		if p.pets.Licence[0]&1 == 0 || p.pets.Pets[1] != nil {
			t.Fatal("五转、交 1转140 机暴后应学到机暴证")
		}
	})
	_ = cl.take()

}
