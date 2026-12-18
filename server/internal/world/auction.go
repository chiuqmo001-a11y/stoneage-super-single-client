package world

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 拍卖行（2026-11-28 由「渔村模拟摆摊街」改成：用户定「摆摊彻底去掉，加入拍卖行，内容和摆摊一致，只是形式变了；一口价，不做竞价」）：
//
//   - 货品、数量、刷新、标价全部沿用原来摆摊的那一套：每次刷新 6~9 位卖家（refreshAuction），每位卖家有自己的主题（auctionPersonas），
//     货品按访问玩家的纪元生成并缓存；各卖家的货合成一张清单（auctionLots），宠物与装备 / 素材分页签；
//   - 宠物：品相好的 1 级宠 / 练到一半的宠物 / 练满或一转之后的宠物，物种限定在玩家当前纪元「野外抓得到 1 级」的池里，
//     宠物照官方规则生成（成长是 ±2 的正常随机，品相好的是从正常生成里挑出来的，不加料）；
//     点券专卖的宠物（年兽、四圣兽、魔兽、表 A 的经典骑宠等）、极品档、一转之后的宠物都是稀客（见 market*Pct 常数）；
//   - 装备 / 素材 / 道具：当前纪元中高阶的合成装备（5.0 起带精炼等级）、合成用的高等素材（成分 8 级以上）、打怪才掉的稀有素材、料理；
//   - 货币：只收点券 / 精华 / 声望之一（价格公式见 auction_price.go），另收石币手续费，成交走 psOffer 预览确认（psDeal）；
//   - 不卖：任务宠、终极主线关键品（玛蕾菲雅灵石、精灵王戒指、魔界之门碎片）、恶魔宝石、任务道具、声望商品（智慧果、忠诚药、经验之壶）、超过玩家纪元的东西；
//   - 购买不设额外条件（比如商城四圣兽之蛋要 5 转 140），只看纪元。
//   - 买来的宠物和自己的宠物完全一样；记录的「得到时等级」照成交时的实际等级。
//   - 没有任何实体放在地图上：渔村户外不再有摊主、木牌；入口是左上角菜单的「拍卖」（客户端送 /ps_auction），战斗中不能开。

// 稀客的出现机率（集中在这里调）。
const (
	marketVoucherPetPct = 10 // 每次刷新：整张清单出现点券专卖宠物（只有 1 只）的百分比
	marketTopGradePct   = 1  // 每只普通宠物是极品档的百分比
	marketTransPetPct   = 5  // 「练满转生宠」卖家每个位置是一转之后宠物的百分比
	marketPetsPerStall  = 4  // 宠物卖家的货位数（4~5，由 rnd 决定）
)

// 点券专卖宠物里的权重：四圣兽最稀，年兽、魔兽、2D 人龙居中，表 A 的经典骑宠最常见。
const (
	marketWSacred = 1
	marketWZodiac = 3
	marketWMagic  = 2
	marketW2D     = 2
	marketWTableA = 4
)

type auctionGoods struct {
	Kind      string // "item" | "pet"
	ItemID    int
	Refine    int
	EnemyID   int
	Name      string
	Seller    string // 卖家名字（sellerGoodsForEra 生成时填）
	Currency  string // marketCurVoucher / marketCurEssence / marketCurFame
	Price     int
	Stock     int
	PetSample *Pet   // 预先生成好的样本宠物：详情预览、成交都用它
	Grade     string // 宠物评级，定价与造货用（垃圾 / 次品 / 普通 / 上等 / 极品 / 超极品；1 级用预期档位，玩家看到的是「—」）
	Formula   string // 定价算式（测试与回报用）
}

type auctionSeller struct {
	ID         int
	Name       string
	Specialty  string                 // "mat" | "equip" | "supply" | "rare" | "pet"
	PetKind    string                 // 宠物卖家的子类："fresh" 品相 1 级 | "mid" 练到一半 | "grand" 练满 / 转生
	GoodsByEra map[int][]auctionGoods // 按访问玩家版本缓存货架，避免剧透高版本宠物 / 装备
}

type auctionState struct {
	sellers         []*auctionSeller
	refreshed       time.Time
	gen             int
	voucherVendorID int // 这次刷新里挂出点券专卖宠物的卖家（0 = 没有）
}

type auctionPersona struct {
	name      string
	specialty string
	petKind   string
}

// 卖家的名字沿用原来的摊主（「老兵军需摊」「PK道具摊主」去掉了「摊」字）。
var auctionPersonas = []auctionPersona{
	{"渔村素材商", "mat", ""},
	{"暴龙大叔", "pet", "fresh"},
	{"萨村铁匠铺", "equip", ""},
	{"渔村小厨娘", "supply", ""},
	{"珍宝收藏家", "rare", ""},
	{"人龙研究所", "pet", "mid"},
	{"精灵素材贩", "mat", ""},
	{"老兵军需处", "equip", ""},
	{"资深饲育员", "pet", "grand"},
	{"PK道具商", "equip", ""},
}

func (w *World) initAuction() {
	if w.game.Battle == nil {
		return
	}
	w.refreshAuction(0)
}

// refreshAuction 重新抽 6~9 位卖家（wantCount ≥ 5 时照数目），每 30 分钟自动或用 /ps_auction refresh 手动刷新；货品在玩家第一次打开时按纪元生成。
func (w *World) refreshAuction(wantCount int) int {
	nextGen := (w.auction.gen + 1) % 500
	w.auction = auctionState{refreshed: time.Now(), gen: nextGen}
	cnt := wantCount
	if cnt > len(auctionPersonas) {
		cnt = len(auctionPersonas) // 要得比卖家还多：全部卖家都上，不再退回随机
	} else if cnt < 5 {
		cnt = 6 + rand.IntN(4) // 默认（游戏里都传 0）6~9 位卖家
	}
	perm := rand.Perm(len(auctionPersonas))
	var petSellerIDs []int
	for i := 0; i < cnt; i++ {
		ps := auctionPersonas[perm[i]]
		sd := &auctionSeller{ID: i + 1, Name: ps.name, Specialty: ps.specialty, PetKind: ps.petKind, GoodsByEra: map[int][]auctionGoods{}}
		w.auction.sellers = append(w.auction.sellers, sd)
		if ps.specialty == "pet" {
			petSellerIDs = append(petSellerIDs, sd.ID)
		}
	}
	// 点券专卖宠物是稀客：整张清单每次刷新有 marketVoucherPetPct% 的机率在某位宠物卖家处挂出 1 只
	if len(petSellerIDs) > 0 && rand.IntN(100) < marketVoucherPetPct {
		w.auction.voucherVendorID = petSellerIDs[rand.IntN(len(petSellerIDs))]
	}
	return len(w.auction.sellers)
}

// ---------------- 货品池（按纪元缓存） ----------------

type marketSpecies struct {
	tid, eid, tier, limit int
}

type marketVoucherPet struct {
	eid, baseV, minEra, weight int
}

type auctionCache struct {
	wild   map[int][]marketSpecies
	equip  map[int][]int
	mats   map[int][]int
	matLv  map[int]int   // 合成素材 → 素材等级（照合成素材行商的分组，见 marketMatIDs）
	rare   map[int][]int // 打怪才掉的稀有素材
	dishes []int
	vpets  []marketVoucherPet
}

func (w *World) mcache() *auctionCache {
	if w.marketCache == nil {
		w.marketCache = &auctionCache{wild: map[int][]marketSpecies{}, equip: map[int][]int{}, mats: map[int][]int{}, matLv: map[int]int{}, rare: map[int][]int{}}
	}
	return w.marketCache
}

func marketStage(era int) int { return normEra(min(Era80, max(Era25, era))) }

// marketWildOK 野外抓得到的宠物：不是兑换限定、任务限定（特定楼层 / 要带道具）、私服屏蔽的，也不是玛蕾菲雅。
func marketWildOK(tid int) bool {
	if isPurgedPrivatePetTemp(tid) || exchangeOnlyPetTemps[tid] || tid == transPetRebel || tid == transPetRebl2 {
		return false
	}
	if _, ok := questCaptureFloors[tid]; ok {
		return false
	}
	if _, ok := captureNeeds[tid]; ok {
		return false
	}
	return true
}

// marketWildPool 这个纪元野外抓得到 1 级的宠物物种（含代表的敌人编号），由小到大。
func (w *World) marketWildPool(stage int) []marketSpecies {
	mc := w.mcache()
	if pool, ok := mc.wild[stage]; ok {
		return pool
	}
	bd := w.game.Battle
	first := map[int]marketSpecies{}
	firstEra := map[int]int{}
	for i := range bd.Areas {
		a := &bd.Areas[i]
		if a.ProbMax <= 0 || a.Floor == psBreedingJungleFloor || w.game.Floors[a.Floor] == nil { // 同悬赏的交宠池：进不去的全宠图、不存在的楼层不算
			continue
		}
		floorEra := normEra(floorRequiredEra(a.Floor))
		for _, gid := range a.Groups {
			g := bd.Groups[gid]
			if g == nil {
				continue
			}
			for _, eid := range g.Enemies {
				en := bd.Enemies[eid]
				if en == nil || en.PetFlag == 0 || en.LvMin > 1 || !marketWildOK(en.TempNo) {
					continue
				}
				tmp := bd.Temps[en.TempNo]
				if tmp == nil || tmp.Name == "" {
					continue
				}
				e := max(floorEra, normEra(petRequiredEra(en.TempNo)))
				if cur, ok := firstEra[en.TempNo]; !ok || e < cur {
					firstEra[en.TempNo] = e
					tier, _, _ := w.petRarityTier(en.TempNo)
					first[en.TempNo] = marketSpecies{tid: en.TempNo, eid: eid, tier: tier, limit: tmp.LimitLevel}
				}
			}
		}
	}
	var pool []marketSpecies
	for tid, sp := range first {
		if firstEra[tid] <= stage {
			pool = append(pool, sp)
		}
	}
	slices.SortFunc(pool, func(a, b marketSpecies) int { return a.tid - b.tid })
	mc.wild[stage] = pool
	return pool
}

// marketSpeciesWeight 稀有抓宠点才有的（T2 / T3）出现得少：T1 权重 10、T2 3、T3 1。
func marketSpeciesWeight(tier int) int {
	switch {
	case tier >= 3:
		return 1
	case tier == 2:
		return 3
	}
	return 10
}

// marketPickSpecies 照权重挑一个物种；minLimit > 0 时只挑等级上限够的。
func (w *World) marketPickSpecies(stage, minLimit int) (marketSpecies, bool) {
	var cands []marketSpecies
	total := 0
	for _, sp := range w.marketWildPool(stage) {
		if minLimit > 0 && sp.limit != 0 && sp.limit < minLimit {
			continue
		}
		cands = append(cands, sp)
		total += marketSpeciesWeight(sp.tier)
	}
	if total == 0 {
		return marketSpecies{}, false
	}
	r := w.rnd.IntN(total)
	for _, sp := range cands {
		r -= marketSpeciesWeight(sp.tier)
		if r < 0 {
			return sp, true
		}
	}
	return cands[0], true
}

// marketVoucherPets 点券专卖的宠物（高级点券商城：年兽蛋 1500、四圣兽之蛋 3000、魔兽之蛋 2000、表 A 经典骑宠与暴龙机械系、2D 人龙）。
// 任务宠（火城黑虎任务的萨格鲁 1611）不收。
func (w *World) marketVoucherPets() []marketVoucherPet {
	mc := w.mcache()
	if mc.vpets != nil {
		return mc.vpets
	}
	seen := map[int]bool{}
	add := func(eid, baseV, minEra, weight int) {
		if seen[eid] || w.game.Battle.Enemies[eid] == nil {
			return
		}
		seen[eid] = true
		mc.vpets = append(mc.vpets, marketVoucherPet{eid, baseV, minEra, weight})
	}
	for _, it := range tableAUtilityPets {
		if it.EID != 1611 {
			add(it.EID, it.CostV, it.MinEra, marketWTableA)
		}
	}
	for _, it := range tableADinoMech {
		add(it.EID, it.CostV, it.MinEra, marketWTableA)
	}
	for _, d := range psZodiacEggs {
		for _, pp := range d.Pets {
			add(pp.EID, d.CostV, pp.MinEra, marketWZodiac)
		}
	}
	for _, pp := range psSacredEgg.Pets {
		add(pp.EID, psSacredEgg.CostV, pp.MinEra, marketWSacred)
	}
	for _, pp := range psMagicEgg.Pets {
		add(pp.EID, psMagicEgg.CostV, pp.MinEra, marketWMagic)
	}
	for _, r := range tableA2DRecipes {
		add(r.EID, 1500, Era30, marketW2D)
	}
	return mc.vpets
}

// ---------------- 宠物生成 ----------------

// marketGradeOf 这只宠物上架、定价用的档位名（petgrade.go 的新评级）：2 级以上用玩家看得到的评级；
// 1 级还没有评级（玩家看到「—」），定价照它的 1 级四围估（petLv1Grade，只用玩家看得到的数；用户 2026-11-29 定），
// 不用玩家看不到的成长属性，免得价钱透露好坏；没有资料时算普通。
func (w *World) marketGradeOf(pt *Pet) string {
	if g, ok := w.petGrade(pt); ok {
		return petGradeName(g)
	}
	if g, ok := w.petLv1Grade(pt); ok {
		return petGradeName(g)
	}
	return "普通"
}

// marketGradeShown 是清单上给玩家看的评级：1 级、玛蕾菲雅没有评级，写「—」。
func (w *World) marketGradeShown(pt *Pet) string {
	return w.petGradeText(pt)
}

type marketGradeW struct {
	grade string
	w     int
}

// 各卖家的品相分布（2026-11-28 用户定：好的略少、越好越难出；评级改成六档后，原来的「极品」= 极品档，
// 即极品或超极品，造货时两种都算，见 marketGradeMatch）。
var (
	marketGradesFresh = []marketGradeW{{"垃圾", 8}, {"次品", 27}, {"普通", 50}, {"上等", 100 - 8 - 27 - 50 - marketTopGradePct}, {"极品", marketTopGradePct}} // 8/27/50/14/1
	marketGradesMid   = []marketGradeW{{"垃圾", 5}, {"次品", 25}, {"普通", 52}, {"上等", 100 - 5 - 25 - 52 - marketTopGradePct}, {"极品", marketTopGradePct}} // 5/25/52/17/1
	marketGradesVouch = []marketGradeW{{"垃圾", 8}, {"次品", 25}, {"普通", 50}, {"上等", 15}, {"极品", 2}}
)

// marketGradeMatch 造货时抽到的档位合不合要的：要「极品」就是极品档（极品或超极品都行），别的档要一模一样。
func marketGradeMatch(want, got string) bool {
	if want == "极品" {
		return got == "极品" || got == "超极品"
	}
	return want == got
}

func (w *World) marketRollGrade(tbl []marketGradeW) string {
	r := w.rnd.IntN(100)
	for _, g := range tbl {
		r -= g.w
		if r < 0 {
			return g.grade
		}
	}
	return "普通"
}

// marketLevelTo 把宠物逐级练到 lv（官方 CHAR_PetLevelUp）；「得到时等级」与 Born 记成现在的值（拍卖行卖出的宠物照成交时的实际等级写）。
func (w *World) marketLevelTo(pet *Pet, lv int) {
	lv = max(1, min(lv, petMaxLevel(pet)))
	for pet.Level < lv {
		pet.Level++
		w.petLevelUp(pet)
		pet.addVariableAI(battle.AIFixPetLevelUp)
	}
	pet.Exp = 0
	if pet.Lv1 == nil && pet.GetLevel == 1 && pet.Born != nil {
		lv1 := *pet.Born // 卖家养上来的：1 级时的数留着，算成长率用
		pet.Lv1 = &lv1
	}
	pet.GetLevel = pet.Level
	pet.GradeMark = 0 // 得到时等级 = 现在的等级，评级重新按现在的数记
	pet.Born = &[4]int{pet.Vital, pet.Str, pet.Tgh, pet.Dex}
	pet.HP = w.petMaxHP(pet)
}

// marketMMAllocs 造一转货时随机用的玛蕾菲雅（用户 2026-11-29 定：随机就行，买的人只看转后的成长或转后 1 级的四围）：
// 专柜卖的两种——普通（合计 150）和满石（四项各 50）——各一半机会。
var marketMMAllocs = [][4]int{{38, 38, 37, 37}, {50, 50, 50, 50}}

// marketMakePetTries 是「指定品相反复抽到中为止」的次数上限（只数先看预期档位这一关）。0 转宠物里最难抽的超极品约 2%、极品档 10%，
// 1000 次抽不中的机率可以忽略；练到指定等级后还要看玩家看得到的评级对不对（marketMakePetLevelTries 次），低等级的评级波动大，多抽几次。
const marketMakePetTries = 1000
const marketMakePetLevelTries = 200

// marketMakePet 照官方规则生成一只宠物：先用正常的 Lv.1 生成（±2 随机）反复抽，挑出练满后预期档位合要求的（不加料；
// 要的是 1 级货时改看照 1 级四围估的档位）；
// trans = 1 时先练到 100~140 级再走一次官方转生（NPC_PetTransManStatus / GetNewPet），档位看转生后的成长；
// 最后练到 level，2 级以上时玩家看得到的评级也要合要求（不合就重抽，次数用尽用最后一只）。
func (w *World) marketMakePet(eid int, wantGrade string, level, trans int) *Pet {
	en := w.game.Battle.Enemies[eid]
	if en == nil {
		return nil
	}
	temp := w.game.Battle.Temps[en.TempNo]
	if temp == nil {
		return nil
	}
	var pet *Pet
	attempt := 0
	for try := 0; try < marketMakePetTries; try++ {
		pet = w.createAuthenticPet(eid, 0, false)
		if pet == nil {
			return nil
		}
		if trans > 0 {
			// 一转：先抽一只 0 转宠（品相不限）练到 100~140，转生后再看
			hi := min(140, petMaxLevel(pet))
			w.marketLevelTo(pet, 100+w.rnd.IntN(max(1, hi-99)))
			work := petTransWork(marketMMAllocs[w.rnd.IntN(len(marketMMAllocs))], pet.Alloc, pet.Level, pet.Rank, 0)
			w.petReborn(&entity{}, pet, temp, work)
		}
		if level < 2 {
			// 1 级的货：没有评级，照 1 级四围估的档位（定价用的那个）合要求就行
			if marketGradeMatch(wantGrade, w.marketGradeOf(pet)) {
				break
			}
			continue
		}
		if g, ok := w.petPotentialGrade(pet); !ok || !marketGradeMatch(wantGrade, petGradeName(g)) {
			continue
		}
		// 预期档位合了：练到 level，再看玩家看得到的评级（低等级时波动大，合不上就整只重抽）
		w.marketLevelTo(pet, level)
		if marketGradeMatch(wantGrade, w.marketGradeOf(pet)) {
			return w.marketFinishPet(pet)
		}
		if attempt++; attempt >= marketMakePetLevelTries {
			return w.marketFinishPet(pet)
		}
	}
	w.marketLevelTo(pet, level)
	return w.marketFinishPet(pet)
}

func (w *World) marketFinishPet(pet *Pet) *Pet {
	pet.Owner = 0
	return pet
}

// petGoods 把样本宠物包成一件拍卖商品并定价（cur / 点券基础价由呼叫方给）。
func (w *World) marketPetGoods(pet *Pet, eid int, voucherBase int) auctionGoods {
	grade := w.marketGradeOf(pet)
	g := auctionGoods{Kind: "pet", EnemyID: eid, Name: pet.Name, Stock: 1, PetSample: pet, Grade: grade}
	if voucherBase > 0 {
		g.Currency = marketCurVoucher
		g.Price, g.Formula = marketVoucherPetPrice(voucherBase, grade, pet.Level, pet.Trans)
	} else {
		g.Currency = marketCurEssence
		g.Price, g.Formula = w.marketEssencePetPrice(pet, grade)
	}
	return g
}

// marketVoucherPetGoods 抽一只点券专卖宠物上架。
func (w *World) marketVoucherPetGoods(stage int) (auctionGoods, bool) {
	var cands []marketVoucherPet
	total := 0
	for _, vp := range w.marketVoucherPets() {
		if stage >= vp.minEra {
			cands = append(cands, vp)
			total += vp.weight
		}
	}
	if total == 0 {
		return auctionGoods{}, false
	}
	r := w.rnd.IntN(total)
	pick := cands[0]
	for _, vp := range cands {
		r -= vp.weight
		if r < 0 {
			pick = vp
			break
		}
	}
	level := 1
	if w.rnd.IntN(100) < 15 { // 少数是练过的
		level = 30 + w.rnd.IntN(91)
	}
	pet := w.marketMakePet(pick.eid, w.marketRollGrade(marketGradesVouch), level, 0)
	if pet == nil {
		return auctionGoods{}, false
	}
	return w.marketPetGoods(pet, pick.eid, pick.baseV), true
}

// marketPetStall 宠物卖家的货。
func (w *World) marketPetStall(vd *auctionSeller, stage int) []auctionGoods {
	var out []auctionGoods
	n := marketPetsPerStall + w.rnd.IntN(2)
	for i := 0; i < n; i++ {
		var level, trans int
		var grades []marketGradeW
		minLimit := 0
		switch vd.PetKind {
		case "mid":
			level, grades, minLimit = 20+w.rnd.IntN(91), marketGradesMid, 0 // 20~110 级
			minLimit = level
		case "grand":
			grades = marketGradesMid
			if w.rnd.IntN(100) < marketTransPetPct {
				trans, level, minLimit = 1, 1+w.rnd.IntN(90), 120
			} else {
				level, minLimit = 120+w.rnd.IntN(21), 120 // 120~140 级（练满）
			}
		default: // fresh：品相好的 1 级宠
			level, grades = 1, marketGradesFresh
		}
		sp, ok := w.marketPickSpecies(stage, minLimit)
		if !ok {
			continue
		}
		if vd.PetKind == "grand" && trans == 0 {
			level = min(level, petMaxLevel(&Pet{LimitLevel: sp.limit}))
		}
		pet := w.marketMakePet(sp.eid, w.marketRollGrade(grades), level, trans)
		if pet == nil {
			continue
		}
		out = append(out, w.marketPetGoods(pet, sp.eid, 0))
	}
	if vd.ID != 0 && vd.ID == w.auction.voucherVendorID {
		if g, ok := w.marketVoucherPetGoods(stage); ok {
			if len(out) >= 5 { // 一个卖家最多 5 件，最后一格让给这只稀客
				out[len(out)-1] = g
			} else {
				out = append(out, g)
			}
		}
	}
	return out
}

// ---------------- 道具货品池 ----------------

// marketBannedItem 拍卖行绝不卖的东西：终极主线关键品、恶魔宝石、声望商品、没有价值的任务品。
func marketBannedItem(def *data.ItemDef) bool {
	if def == nil || def.Cost <= 0 {
		return true
	}
	for _, k := range []string{"灵石", "魔界之门", "恶魔宝石", "经验之壶", "智慧之", "智慧果", "忠诚", "精灵王"} {
		if strings.Contains(def.Name, k) {
			return true
		}
	}
	return false
}

// 合成装备的等级窗口（装备 Level）：2.5 最高做到 10 级素材（Lv60），3.0-4.0 到 13 级（Lv75），6.0 起 15 级（Lv85）。
func marketEquipWindow(stage int) (lo, hi int) {
	switch {
	case stage >= Era60:
		return 75, 85
	case stage >= Era50:
		return 65, 75
	case stage >= Era40:
		return 60, 75
	}
	return 40, 60
}

func (w *World) marketEquipIDs(stage int) []int {
	mc := w.mcache()
	if ids, ok := mc.equip[stage]; ok {
		return ids
	}
	lo, hi := marketEquipWindow(stage)
	var ids []int
	for id, d := range w.game.Items {
		if !d.CanMergeTo || data.EquipSlot(d.Type) < 0 || !strings.HasPrefix(d.Name, "合成") || d.Level < lo || d.Level > hi || marketBannedItem(d) {
			continue
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	mc.equip[stage] = ids
	return ids
}

// marketMatLevelRe 取素材标签里的等级：「精炼之石8×5包」→ 8，「发红光的石(10)×5包」→ 10，「灵草(回复10)×5包」→ 10。
var marketMatLevelRe = regexp.MustCompile(`(\d+)\)?×`)

// marketGroupLevelRe 取分组标题里的等级：「[2.5]精炼8~9级物理素材」「[4.0+]13级蒙哲11系精灵」。
var marketGroupLevelRe = regexp.MustCompile(`(\d+)(?:[~-](\d+))?级`)

// marketMatLevel 素材等级：先看素材行商标签里写的，没写（例如「蒙哲复原素(回复)」）就用分组标题的等级。
func marketMatLevel(g psMatGroup, o psMatOffer) int {
	if m := marketMatLevelRe.FindStringSubmatch(o.Label); m != nil {
		if lv, _ := strconv.Atoi(m[1]); lv >= 5 {
			return lv
		}
	}
	if m := marketGroupLevelRe.FindStringSubmatch(g.Title); m != nil {
		lv, _ := strconv.Atoi(m[1])
		if m[2] != "" {
			lv, _ = strconv.Atoi(m[2])
		}
		return lv
	}
	return 0
}

func (w *World) marketMatIDs(stage int) []int {
	mc := w.mcache()
	if ids, ok := mc.mats[stage]; ok {
		return ids
	}
	var ids []int
	seen := map[int]bool{}
	for _, g := range allMatGroups() {
		if g.MinEra > stage {
			continue
		}
		for _, o := range g.Items {
			d := w.game.Items[o.ItemID]
			lv := marketMatLevel(g, o)
			if d != nil && !seen[o.ItemID] && lv >= 8 && !marketBannedItem(d) {
				seen[o.ItemID] = true
				mc.matLv[o.ItemID] = lv
				ids = append(ids, o.ItemID)
			}
		}
	}
	slices.Sort(ids)
	mc.mats[stage] = ids
	return ids
}

// marketRareIDs 打怪才掉的稀有素材（掉率千分之十以内、有原价、当前纪元已开放的遇敌区）与料理。
func (w *World) marketRareIDs(stage int) []int {
	mc := w.mcache()
	if ids, ok := mc.rare[stage]; ok {
		return ids
	}
	bd := w.game.Battle
	seen := map[int]bool{}
	var ids []int
	for i := range bd.Areas {
		a := &bd.Areas[i]
		if a.ProbMax <= 0 || a.Floor == psBreedingJungleFloor || w.game.Floors[a.Floor] == nil || normEra(floorRequiredEra(a.Floor)) > stage {
			continue
		}
		for _, gid := range a.Groups {
			g := bd.Groups[gid]
			if g == nil {
				continue
			}
			for _, eid := range g.Enemies {
				en := bd.Enemies[eid]
				if en == nil {
					continue
				}
				for k, id := range en.Items {
					pr := en.ItemProbs[k]
					d := w.game.Items[id]
					if id <= 0 || pr <= 0 || pr > 10 || seen[id] || d == nil || d.Type != data.ItemOther || d.Cost < 3000 || !d.CanMergeFrom || marketBannedItem(d) {
						continue
					}
					seen[id] = true
					ids = append(ids, id)
				}
			}
		}
	}
	slices.Sort(ids)
	mc.rare[stage] = ids
	return ids
}

func (w *World) marketDishIDs() []int {
	mc := w.mcache()
	if mc.dishes == nil {
		mc.dishes = []int{}
		for id, d := range w.game.Items {
			if d.Type == data.ItemDish && d.CanMergeTo && d.Cost >= 5000 && !marketBannedItem(d) {
				mc.dishes = append(mc.dishes, id)
			}
		}
		slices.Sort(mc.dishes)
	}
	return mc.dishes
}

func pickID(rnd *rand.Rand, ids []int) (int, bool) {
	if len(ids) == 0 {
		return 0, false
	}
	return ids[rnd.IntN(len(ids))], true
}

func (w *World) marketEquipGoods(stage int) (auctionGoods, bool) {
	ids := w.marketEquipIDs(stage)
	id, ok := pickID(w.rnd, ids)
	if !ok {
		return auctionGoods{}, false
	}
	if id2, _ := pickID(w.rnd, ids); w.game.Items[id2].Cost > w.game.Items[id].Cost { // 抽两次取原价高的：偏向好货
		id = id2
	}
	def := w.game.Items[id]
	refine := 0
	if stage >= Era50 && w.rnd.IntN(100) < 40 { // 纪元已开放精炼才出带精炼等级的装备
		refine = 2 + w.rnd.IntN(max(1, min(eraRefineCap(stage), 8)-2))
	}
	price, formula := marketEquipPrice(def.Level, refine)
	name := def.Name
	if refine > 0 {
		name = fmt.Sprintf("%s+%d", def.Name, refine)
	}
	return auctionGoods{Kind: "item", ItemID: id, Refine: refine, Name: name, Currency: marketCurFame, Price: price, Stock: 1 + w.rnd.IntN(2), Formula: formula}, true
}

func (w *World) marketMatGoods(stage int) (auctionGoods, bool) {
	id, ok := pickID(w.rnd, w.marketMatIDs(stage))
	if !ok {
		return auctionGoods{}, false
	}
	def := w.game.Items[id]
	price, formula := marketMatPrice(w.mcache().matLv[id])
	return auctionGoods{Kind: "item", ItemID: id, Name: def.Name, Currency: marketCurFame, Price: price, Stock: 2 + w.rnd.IntN(3), Formula: formula}, true
}

func (w *World) marketRareGoods(stage int, dish bool) (auctionGoods, bool) {
	ids := w.marketRareIDs(stage)
	if dish {
		ids = w.marketDishIDs()
	}
	id, ok := pickID(w.rnd, ids)
	if !ok {
		return auctionGoods{}, false
	}
	def := w.game.Items[id]
	cur, price, formula := marketRarePrice(def.Cost, dish)
	return auctionGoods{Kind: "item", ItemID: id, Name: def.Name, Currency: cur, Price: price, Stock: 1 + w.rnd.IntN(3), Formula: formula}, true
}

// marketItemStall 非宠物卖家的货（5 格，同一道具不重复上架）。
func (w *World) marketItemStall(vd *auctionSeller, stage int) []auctionGoods {
	var plan []func() (auctionGoods, bool)
	equip := func() (auctionGoods, bool) { return w.marketEquipGoods(stage) }
	mat := func() (auctionGoods, bool) { return w.marketMatGoods(stage) }
	rare := func() (auctionGoods, bool) { return w.marketRareGoods(stage, false) }
	dish := func() (auctionGoods, bool) { return w.marketRareGoods(stage, true) }
	switch vd.Specialty {
	case "mat":
		plan = []func() (auctionGoods, bool){mat, mat, mat, rare, rare}
	case "equip":
		plan = []func() (auctionGoods, bool){equip, equip, equip, equip, equip}
	case "supply":
		plan = []func() (auctionGoods, bool){dish, dish, dish, rare, rare}
	default: // rare
		plan = []func() (auctionGoods, bool){rare, rare, rare, equip, equip}
	}
	var out []auctionGoods
	seen := map[string]bool{}
	for _, f := range plan {
		for try := 0; try < 6; try++ {
			g, ok := f()
			if !ok {
				break
			}
			key := fmt.Sprintf("%d|%d", g.ItemID, g.Refine)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, g)
			break
		}
	}
	return out
}

func (w *World) sellerGoodsForEra(vd *auctionSeller, era int) []auctionGoods {
	stage := marketStage(era)
	if list, ok := vd.GoodsByEra[stage]; ok {
		return list
	}
	var out []auctionGoods
	if vd.Specialty == "pet" {
		out = w.marketPetStall(vd, stage)
	} else {
		out = w.marketItemStall(vd, stage)
	}
	for i := range out {
		out[i].Seller = vd.Name
	}
	vd.GoodsByEra[stage] = out
	return out
}

// ---------------- 清单、详情、成交 ----------------

// psSeqAuction 拍卖行的窗口（随身窗口，npc = 0；原版道具店样式的分页清单，pswin3_auction.go）。
const psSeqAuction = 9390

// 页签：宠物 / 装备 / 素材（素材含合成素材、打怪才掉的稀有素材、料理）。
var auctionTabs = []string{"宠物", "装备", "素材"}

func (w *World) auctionTabOf(g *auctionGoods) int {
	if g.Kind == "pet" {
		return 0
	}
	if def := w.game.Items[g.ItemID]; def != nil && data.EquipSlot(def.Type) >= 0 {
		return 1
	}
	return 2
}

// auctionLots 是这位玩家（按他的纪元）现在看得到的整张清单：各卖家的货照卖家顺序排，卖完的不列。
func (w *World) auctionLots(era int) []*auctionGoods {
	var out []*auctionGoods
	for _, sd := range w.auction.sellers {
		goods := w.sellerGoodsForEra(sd, era)
		for i := range goods {
			if goods[i].Stock > 0 {
				out = append(out, &goods[i])
			}
		}
	}
	return out
}

// auctionTabLots 清单里某个页签的那些货。
func (w *World) auctionTabLots(era, tab int) []*auctionGoods {
	var out []*auctionGoods
	for _, g := range w.auctionLots(era) {
		if w.auctionTabOf(g) == tab {
			out = append(out, g)
		}
	}
	return out
}

// auctionHas 这件货还在清单里（刷新过就不在了）。
func (w *World) auctionHas(era int, g *auctionGoods) bool {
	return slices.Contains(w.auctionLots(era), g)
}

// auctionPrice 是这项货品要付的数目：庄园折扣只用在声望标价的货品上（精华 / 点券标价的价格是「买进 → 回收」不赚的底线，不打折）。
func (w *World) auctionPrice(p *entity, g *auctionGoods) int {
	if g.Currency == marketCurFame {
		if discPct := min(35, w.getManorBonuses(p).MarketDisc); discPct > 0 {
			return max(1, g.Price*(100-discPct)/100)
		}
	}
	return g.Price
}

// openAuction 打开拍卖行（左上角菜单的「拍卖」、/ps_auction）：不用走到任何 NPC 面前，战斗中不能开。
// 距上次刷新超过 30 分钟就先换一批新货（和原来摆摊的自动刷新一样）。
func (w *World) openAuction(p *entity) {
	if !w.PrivateServer {
		return
	}
	if p.fight != nil || p.watch != nil {
		w.sysMsg(p, "【拍卖行】战斗中不能使用。", colorRed)
		return
	}
	if time.Since(w.auction.refreshed) > 30*time.Minute {
		w.refreshAuction(0)
		w.sysMsg(p, "【拍卖行】刚换了一批货。", colorYellow)
	}
	w.sendAuction(p)
}

// planAuctionBuy 一口价购买一件的预览与成交（预览与成交共用）：商品只收点券 / 精华 / 声望之一，另收石币手续费（auctionFee，单列并计入合计）。
func (w *World) planAuctionBuy(p *entity, g *auctionGoods) psDealPlan {
	if !w.auctionHas(w.getEra(p), g) || g.Stock <= 0 {
		return psDealFail(w, p, "【拍卖行】这件已经卖掉了，请重新挑选。")
	}
	var cost psCost
	price := w.auctionPrice(p, g)
	switch g.Currency {
	case marketCurVoucher:
		cost.Voucher = price
	case marketCurEssence:
		cost.Essence = price
	default:
		cost.Fame = price
	}
	var gets []string
	var getPets []psDealGetPet
	if g.Kind == "pet" {
		cost.Pets = 1
		pt := g.PetSample
		trans := ""
		if pt.Trans > 0 {
			trans = fmt.Sprintf("%d转", pt.Trans)
		}
		getPets = append(getPets, psDealGetPet{Sprite: pt.Sprite, Name: pt.Name,
			Info: fmt.Sprintf("%sLv%d 成长率%s 评级%s", trans, pt.Level, w.petRateText(pt), w.marketGradeShown(pt))})
	} else {
		cost.Items = 1
		gets = append(gets, g.Name)
	}
	// 用户 2026-11-27：商品不以石币标价，但每笔另收石币手续费（至少 1 万）；预览单独一行写出并计入合计，石币不够就不能成交
	cost.FeeGold = auctionFee(cost.Voucher, cost.Essence, cost.Fame)
	if msg := w.psPayProblem(p, cost, "购买"); msg != "" {
		return psDealFail(w, p, "【拍卖行】"+msg)
	}
	notes := []string{"购买不另设条件，只看版本"}
	if g.Kind == "pet" { // 这句只对宠物有意义；买装备、素材时不写（2026-11-28 实机冒烟发现素材预览也带着它）
		notes = append([]string{"买来的宠物和自己的一样"}, notes...)
	}
	return psDealPlan{Deal: &psDeal{Key: "auction", Title: fmt.Sprintf("【拍卖行】向%s购买", g.Seller), Ask: fmt.Sprintf("确定要买「%s」吗？", g.Name), Pay: cost,
		Get: gets, GetPets: getPets,
		Notes: notes,
		Exec: func() {
			if g.Stock <= 0 || !w.auctionHas(w.getEra(p), g) {
				w.sysMsg(p, fmt.Sprintf("「%s」已经卖掉了。", g.Name), colorYellow)
				return
			}
			if msg := w.psPayProblem(p, cost, "购买"); msg != "" {
				w.sysMsg(p, "【拍卖行】"+msg, colorRed)
				return
			}
			var buyMsg string
			switch g.Kind {
			case "item":
				def := w.game.Items[g.ItemID]
				if def == nil {
					w.sysMsg(p, fmt.Sprintf("「%s」道具资料异常，未能成交。", g.Name), colorRed)
					return
				}
				it := w.newItem(def)
				it.Refine = g.Refine
				if w.addItem(p.inv, it) < 0 {
					w.sysMsg(p, "道具栏已满。", colorRed)
					return
				}
				buyMsg = fmt.Sprintf("在拍卖行向%s买了%s。", g.Seller, g.Name)
			case "pet":
				if g.PetSample == nil {
					w.sysMsg(p, fmt.Sprintf("「%s」宠物资料异常，未能成交。", g.Name), colorRed)
					return
				}
				cp := *g.PetSample
				cp.Owner = p.char.ID
				if g.PetSample.Born != nil {
					b := *g.PetSample.Born
					cp.Born = &b
				}
				if g.PetSample.Lv1 != nil {
					lv1 := *g.PetSample.Lv1
					cp.Lv1 = &lv1
				}
				cp.GetLevel = cp.Level // 得到时等级 = 成交时的实际等级
				if w.addPet(p, &cp) < 0 {
					w.sysMsg(p, "宠物栏已满。", colorRed)
					return
				}
				buyMsg = fmt.Sprintf("在拍卖行向%s买了%s（Lv%d，评级%s）。", g.Seller, cp.Name, cp.Level, w.marketGradeShown(&cp))
			default:
				return
			}
			w.psPay(p, cost)
			g.Stock--
			w.sysMsg(p, buyMsg, colorYellow)
			w.petsChanged(p)
			w.itemsChanged(p)
			w.sendStatus(p)
			w.saveProgress(p)
		}}}
}

// samplePetInfo 是还没买下的样本宠物给买方看的资料（名字、等级、转生、四项能力、属性）。
func (w *World) samplePetInfo(viewer *entity, pt *Pet) proto.PetInfo {
	d, _ := w.petDerive(pt)
	return proto.PetInfo{Name: pt.Name, FreeName: pt.FreeName, Sprite: pt.Sprite, Level: pt.Level, HP: d.HP, MaxHp: d.HP,
		Atk: d.Atk, Def: d.Def, Agi: d.Quick, Loyalty: 100, Attrs: pt.Attr[:], Trans: pt.Trans, MaxSkill: pt.Slot,
		Skills: []proto.PetSkill{}, Ext: w.petExt(pt)}
}
