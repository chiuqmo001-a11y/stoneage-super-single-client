package world

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"sa/server/internal/data"
)

// 单机模拟玩家生态：
//   1. 个人银行命令 /ps_bank deposit|withdraw|info（供 ASSA 脚本 bank 指令防石币爆上限）
//   2. （原「渔村模拟玩家摆摊街区」2026-11-28 已改成拍卖行，见 auction.go；渔村与练级点走动的模拟玩家、模拟队伍在 simparty.go）
//   3. PK 竞技场（渔村医院 2005）5~20 名随机模拟 PK 玩家（按版本 2.5→8.0 与 5 大 PK 流派动态配置 1v1 单挑与 5v5 家族团战，胜获 DP+点券+连胜统计）

const (
	psPKFloor = 2005 // 渔村医院：PK 相关（家族踢馆除外）都在这里

	psSeqPKChallenge = 9291
	psSeqPKRef       = 9292
	psSeqPKRank      = 9293 // 模拟全服 PK 榜（只看）

	simPKIDBase = npcIDBase + 930000
	simPKRefID  = npcIDBase + 939999
)

// ---------------- 1. 个人银行命令（供 ASSA 脚本 bank 指令使用） ----------------

func (w *World) getBankGold(e *entity) int {
	val, err := w.db.GetKV(context.Background(), fmt.Sprintf("ps_bank:%d", e.char.ID))
	if err != nil || val == "" {
		return 0
	}
	n, _ := strconv.Atoi(val)
	return max(0, n)
}

func (w *World) handleBankCmd(e *entity, args []string) {
	act := "info"
	if len(args) >= 1 {
		act = strings.ToLower(args[0])
	}
	amt := 100000
	if len(args) >= 2 {
		n, err := strconv.Atoi(args[1])
		if err != nil || n <= 0 {
			w.sysMsg(e, "【个人银行】请输入大于 0 的整数金额，例如：/ps_bank deposit 100000", colorRed)
			return
		}
		amt = n
	}
	// 存取都交给随身银行（psBankMove，ESC 随身银行同一套）；这里只把数额夹到做得到的范围（脚本常用固定数额）
	bal := w.getBankGold(e)
	var msg string
	var ok bool
	switch act {
	case "deposit", "save", "存":
		if amt = min(amt, e.char.Gold); amt <= 0 {
			w.sysMsg(e, "【个人银行】身上没有可存入的石币。", colorRed)
			return
		}
		msg, ok = w.psBankMove(e, false, amt)

	case "withdraw", "get", "取":
		if amt = min(amt, bal); amt <= 0 {
			w.sysMsg(e, "【个人银行】银行余额不足。", colorRed)
			return
		}
		if room := maxGold(e.char.Trans) - e.char.Gold; room <= 0 {
			w.sysMsg(e, "【个人银行】身上石币已满，无法取出！", colorRed)
			return
		} else {
			amt = min(amt, room)
		}
		msg, ok = w.psBankMove(e, false, -amt)

	default:
		w.sysMsg(e, fmt.Sprintf("【个人银行】当前存款：%d 石币（不设上限），身上：%d 石币。用法：/ps_bank deposit|withdraw <数额>", bal, e.char.Gold), colorYellow)
		return
	}
	if !ok {
		w.sysMsg(e, "【个人银行】"+msg, colorRed)
		return
	}
	w.saveProgress(e)
}

// ---------------- 3. 专属 PK 竞技场（渔村医院 2005）：5~20 名随机模拟 PK 玩家 ----------------

type simPKProfile struct {
	ID        int
	Name      string
	Sprite    int
	Archetype string // "cc" 敏精控场 | "dps" 暴力攻人 | "healer" 血敏医生 | "bal" 全能战神
	Is5v5     bool   // true = 5人满编家族战队，false = 1v1单挑
	PowerTier int    // 0=普通 1=高手 2=传奇大佬
}

type simPKArenaState struct {
	duelists map[int]*simPKProfile
	entities []*entity
	refNPC   *entity
	gen      int
}

type pkRecord struct {
	Wins   int    `json:"w"`
	Losses int    `json:"l"`
	Streak int    `json:"s"`
	Best   int    `json:"b"`
	Honor  int    `json:"h"`            // 独立 PK 荣誉积分（仅 PK 胜利产出，不与升级白送的 DP 混用）
	Day    string `json:"d,omitempty"`  // 计「今日胜场」的日期（本地时间 2006-01-02）
	DayWin int    `json:"dw,omitempty"` // 今日胜场：只有前 psPKDailyVoucherWins 胜给点券
}

// psPKDailyVoucherWins 模拟 PK 每天只有前几胜给点券，之后只给石币和荣誉（点券主要来自 1% 战斗彩蛋）。
const psPKDailyVoucherWins = 5

// pkDailyVoucherGain 记一场胜利并回传这一胜实际给的点券：每天（本地日期）前 psPKDailyVoucherWins 胜给 vGain，之后给 0。
func pkDailyVoucherGain(rec *pkRecord, now time.Time, vGain int) int {
	if today := now.Format("2006-01-02"); rec.Day != today {
		rec.Day, rec.DayWin = today, 0
	}
	rec.DayWin++
	if rec.DayWin > psPKDailyVoucherWins {
		return 0
	}
	return vGain
}

func (w *World) loadPKRecord(e *entity) pkRecord {
	var r pkRecord
	if val, err := w.db.GetKV(context.Background(), fmt.Sprintf("ps_pkstat:%d", e.char.ID)); err == nil && val != "" {
		_ = json.Unmarshal([]byte(val), &r)
	}
	return r
}

func (w *World) savePKRecord(e *entity, r pkRecord) {
	b, _ := json.Marshal(r)
	_ = w.db.PutKV(context.Background(), fmt.Sprintf("ps_pkstat:%d", e.char.ID), string(b))
}

var simPKNames = []string{
	"战神阿龙", "敏人小雪", "大斧狂人", "全敏医生", "暴龙骑士",
	"合击教父", "控场鬼才", "五开家族长", "单挑不服来", "石器老炮",
	"渔村霸王", "萨村第一敏", "卡村铁壁", "加加毒王", "精灵王传人",
	"红暴收藏家", "机暴狂魔", "四圣兽使者", "PK连胜王", "尼斯独行侠",
}

func pkArchetypeLabel(a string) string {
	switch a {
	case "cc":
		return "敏精控场"
	case "dps":
		return "暴力攻人"
	case "healer":
		return "血敏医生"
	default:
		return "全能战神"
	}
}

func (w *World) initSimPKArena() {
	if w.game.Battle == nil || w.game.Floors[psPKFloor] == nil {
		return
	}
	fo := w.game.Floors[psPKFloor]
	// 渔村医院(2005, 30x30，西侧 (0,15) 是门)：北半边是护士、药师、医生，PK 裁判站在南半边入口处
	rx, ry, ok := w.nearestWalkable(fo, 9, 20)
	if !ok {
		rx, ry, _ = w.nearestWalkable(fo, fo.W/2, fo.H/2)
	}
	ref := &entity{
		id:     simPKRefID,
		kind:   "npc",
		name:   "PK竞技裁判",
		sprite: 16025,
		floor:  psPKFloor,
		x:      rx,
		y:      ry,
		dir:    0,
		npc:    &data.NPC{Name: "PK竞技裁判", Floor: psPKFloor, X: rx, Y: ry, Dir: 0, Sprite: 16025, Function: "PSPKRef"},
	}
	w.addToFloor(ref)
	w.simPK.refNPC = ref
	w.refreshSimPKArena(0)
}

// pkArenaSpots 渔村医院(2005)南半边 20 个站位（避开北边的护士、药师、医生与东侧的美容师）
var pkArenaSpots = [][2]int{
	{5, 23}, {9, 23}, {13, 23}, {17, 23}, {21, 23},
	{7, 25}, {11, 25}, {15, 25}, {19, 25}, {23, 25},
	{5, 27}, {9, 27}, {13, 27}, {17, 27}, {21, 27},
	{7, 28}, {11, 28}, {15, 28}, {19, 28}, {24, 22},
}

// refreshSimPKArena 在渔村医院（2005）随机生成 5~20 名模拟 PK 玩家（流派/1v1/5v5随机组合）。
func (w *World) refreshSimPKArena(wantCount int) int {
	fo := w.game.Floors[psPKFloor]
	if fo == nil {
		return 0
	}
	for _, old := range w.simPK.entities {
		w.removeFromFloor(old)
	}
	w.simPK.gen = (w.simPK.gen + 1) % 300
	w.simPK.duelists = map[int]*simPKProfile{}
	w.simPK.entities = nil

	cnt := wantCount
	if cnt < 5 || cnt > 20 {
		cnt = 5 + rand.IntN(16) // 严格在 5~20 人之间随机！
	}
	perm := rand.Perm(len(simPKNames))
	spotPerm := rand.Perm(len(pkArenaSpots))
	archs := []string{"cc", "dps", "healer", "bal"}
	used := map[[2]int]bool{}
	if w.simPK.refNPC != nil {
		used[[2]int{w.simPK.refNPC.x, w.simPK.refNPC.y}] = true
	}

	for i := 0; i < cnt; i++ {
		name := simPKNames[perm[i%len(simPKNames)]]
		arch := archs[i%len(archs)]
		is5v5 := i%4 == 3 // 约 25% 为 5v5 家族战队，75% 为 1v1 单挑高手
		tier := i % 3     // 普通 / 高手 / 传奇
		sprite := 100000 + (i%12)*20 + rand.IntN(5)

		sp := pkArenaSpots[spotPerm[i%len(pkArenaSpots)]]
		wx, wy, ok := w.nearestWalkable(fo, sp[0], sp[1])
		if !ok {
			continue
		}
		for try := 0; try < 12 && used[[2]int{wx, wy}]; try++ {
			nx, ny, ok2 := w.nearestWalkable(fo, sp[0]+rand.IntN(3)-1, sp[1]+rand.IntN(3)-1)
			if ok2 {
				wx, wy = nx, ny
			}
		}
		used[[2]int{wx, wy}] = true

		id := simPKIDBase + w.simPK.gen*24 + i + 1
		prof := &simPKProfile{
			ID:        id,
			Name:      name,
			Sprite:    sprite,
			Archetype: arch,
			Is5v5:     is5v5,
			PowerTier: tier,
		}
		w.simPK.duelists[id] = prof
		tag := "[1v1]"
		if is5v5 {
			tag = "[5v5]"
		}
		disp := name + tag
		dir := rand.IntN(8)
		e := &entity{
			id:        id,
			kind:      "npc",
			name:      disp,
			sprite:    sprite,
			floor:     psPKFloor,
			x:         wx,
			y:         wy,
			dir:       dir,
			npc:       &data.NPC{Name: disp, Floor: psPKFloor, X: wx, Y: wy, Dir: dir, Sprite: sprite, Function: "PSPKDuelist"},
			dispTrans: randDispTrans(),
		}
		w.addToFloor(e)
		w.announce(e)
		w.simPK.entities = append(w.simPK.entities, e)
	}
	return len(w.simPK.entities)
}

// pkEraPool 严格按当前版本纪元与流派返回对应的 PK 宠物池与基准等级（绝不跨版本出怪！）。
func pkEraPool(era int, arch string) (baseLv int, petEIDs []int) {
	stage := min(Era80, max(Era25, era))
	switch stage {
	case Era25:
		baseLv = 50
		switch arch {
		case "cc":
			return baseLv, []int{307, 310, 54, 55} // 绿虎/金虎/人龙
		case "healer":
			return baseLv, []int{38, 330, 333, 56} // 石龟/红蓝雷
		default:
			return baseLv, []int{55, 57, 352, 351} // 红蓝人龙/暴龙
		}
	case Era30:
		baseLv = 76
		return baseLv, []int{352, 351, 1794, 1795, 1796, 1797}
	case Era40:
		baseLv = 94
		return baseLv, []int{353, 1645, 351, 1796, 352}
	case Era50:
		baseLv = 108
		return baseLv, []int{1946, 1947, 2455, 2456, 1975}
	case Era60:
		baseLv = 118
		return baseLv, []int{2138, 1979, 1980, 2057, 2058, 2080}
	case Era70:
		baseLv = 128
		return baseLv, []int{2449, 2451, 2452, 2453, 2454, 2074}
	default: // 8.0
		baseLv = 136
		return baseLv, []int{1845, 1610, 2258, 2474, 2516, 1946}
	}
}

// psPKDuelistTalk 模拟 PK 玩家的窗口见 pswin2_pk.go。

// fullHealPartyWithClones 一键恢复玩家、全部宠物以及 5 人分身队所有分身与分身宠的血气。
func (w *World) fullHealPartyWithClones(p *entity) {
	w.fullHeal(p)
	if p.isLeader() {
		for i := 1; i < partyMax; i++ {
			if m := p.party.slots[i]; m != nil && m.isClone && m.cloneOwner == p.id {
				w.fullHeal(m)
				w.partyUpdate(m)
			}
		}
	}
	w.sendStatus(p)
	w.petsChanged(p)
}

// pkVsStrength 按当前纪元与对手档位计算真人式 PK 对手的强度系数（严守 4.0 满点 1.00 = 625 点，绝不超模）。
func pkVsStrength(era, tier int) float64 {
	stage := min(Era40, max(Era25, era))
	t := max(0, min(2, tier))
	switch stage {
	case Era25:
		return [3]float64{0.58, 0.66, 0.74}[t]
	case Era30:
		return [3]float64{0.78, 0.88, 0.96}[t]
	default: // Era40：全员 5 转 140 真实点数（普通 575 / 高手 600 / 传奇 625）
		return [3]float64{0.92, 0.96, 1.00}[t]
	}
}

func pkVsPetAndGear(era, tier int) (petTrans, petGrade, gearTier int) {
	stage := min(Era40, max(Era25, era))
	t := max(0, min(2, tier))
	switch stage {
	case Era25: // 2.5：0 转普通/上等宠 + 2.5 合法常规装（严禁越级 Lv20 斧与同类饰品冲突）
		return 0, [3]int{vsGradeNormal, vsGradeNormal, vsGradeUpper}[t], vsGearEra25
	case Era30:
		if t == 0 {
			return 0, vsGradeNormal, vsGearAdv
		}
		return 1, vsGradeNormal + (t - 1), vsGearAdv + (t - 1)
	default: // Era40：全员 1 转 140 宠（普通 / 上等 / 极品）+ 4.0 合法装备精炼（+0 / +3 / +5）
		return 1, [3]int{vsGradeNormal, vsGradeUpper, vsGradeTop}[t], [3]int{vsGearAdv, vsGearElite, vsGearMax}[t]
	}
}

func pkVsBrain(era, tier int) vsBrain {
	t := max(0, min(2, tier))
	switch t {
	case 0:
		return vsBrain{PetSkill: true, Swap: true, Detour: true}
	case 1:
		return vsBrain{PetSkill: true, Swap: true, Guard: true, Element: era >= Era30, Detour: true}
	default:
		return vsBrainAll()
	}
}

func pkArchetypeSpec(arch string) (role, profile string) {
	switch arch {
	case "cc":
		return cloneRoleControl, "高敏控场·毒雾"
	case "dps":
		return cloneRoleDPS, "低敏攻击·重击"
	case "healer":
		return cloneRoleHealer, "高敏医生·守"
	default:
		return cloneRoleDPS, "高敏攻击"
	}
}

// pkVsTeam 为 PK 竞技场的模拟对手构造标准真人式队伍（后排站人物 10..14、前排站战宠 15..19，带装备/骑宠/备用宠/精灵 AI）。
func pkVsTeam(era int, prof *simPKProfile) vsTeamDef {
	stage := min(Era40, max(Era25, era))
	_, petPool := pkEraPool(stage, prof.Archetype)
	if len(petPool) == 0 {
		petPool = []int{352, 351}
	}
	strength := pkVsStrength(stage, prof.PowerTier)
	brain := pkVsBrain(stage, prof.PowerTier)
	petTrans, petGrade, gearTier := pkVsPetAndGear(stage, prof.PowerTier)

	pickPet := func(idx int) int {
		return petPool[idx%len(petPool)]
	}
	pickRide := func(idx int) int {
		if stage >= Era40 && prof.PowerTier >= 2 {
			rides := []int{1610, 353, 352, 351, 341}
			return rides[idx%len(rides)]
		}
		if stage >= Era30 && prof.PowerTier >= 1 {
			rides := []int{352, 351, 341, 310, 309}
			return rides[idx%len(rides)]
		}
		return 0 // 同色老虎
	}

	leadRole, leadProfile := pkArchetypeSpec(prof.Archetype)
	if !prof.Is5v5 {
		m := vsMemberDef{
			Name:    prof.Name,
			Role:    leadRole,
			Profile: leadProfile,
			Pet:     pickPet(0),
			Spare:   pickPet(1),
			Ride:    pickRide(0),
		}
		if prof.PowerTier >= 2 && stage >= Era30 {
			m.Deco2 = 1269
		}
		return vsTeamDef{
			Name:      prof.Name + "(1v1)",
			Strength:  strength,
			CanEscape: true,
			Brain:     brain,
			PetTrans:  petTrans,
			PetGrade:  petGrade,
			GearTier:  gearTier,
			Members:   []vsMemberDef{m},
		}
	}

	// 5v5 家族团战：普通档为单奶强攻阵（1控3攻1奶，节奏明快），高手/传奇档为双奶战术阵（1控2攻2奶）
	type slotSpec struct {
		suffix  string
		role    string
		profile string
	}
	specs := [5]slotSpec{
		{"", leadRole, leadProfile},
		{"·控场", cloneRoleControl, "高敏控场·毒雾"},
		{"·强攻", cloneRoleDPS, "高敏攻击"},
		{"·守医", cloneRoleHealer, "高敏医生·守"},
		{"·光医", cloneRoleHealer, "低敏医生·光"},
	}
	if prof.PowerTier == 0 {
		specs[4] = slotSpec{"·重击", cloneRoleDPS, "低敏攻击·重击"}
	}
	switch leadRole {
	case cloneRoleControl:
		specs[1] = slotSpec{"·重击", cloneRoleDPS, "低敏攻击·重击"}
	case cloneRoleHealer:
		specs[3] = slotSpec{"·重击", cloneRoleDPS, "低敏攻击·重击"}
	}

	// 高阶 5v5 传奇队在 4.0 下混入招牌顶级宠（均 ≤4.0 合法）
	if stage >= Era40 && prof.PowerTier >= 2 {
		petPool = []int{353, 1946, 1645, 1926, 1610}
	}
	members := make([]vsMemberDef, 5)
	for i, sp := range specs {
		nm := prof.Name + sp.suffix
		m := vsMemberDef{
			Name:    nm,
			Role:    sp.role,
			Profile: sp.profile,
			Pet:     pickPet(i),
			Spare:   pickPet(i + 2),
			Ride:    pickRide(i),
		}
		if i == 4 && prof.PowerTier >= 1 {
			m.Deco1 = 2902
			if stage >= Era40 && prof.PowerTier >= 2 {
				m.Deco2 = 10343
			} else {
				m.Deco2 = 1269
			}
		} else if i == 1 && prof.PowerTier >= 2 {
			m.Deco2 = 1269
		}
		members[i] = m
	}
	return vsTeamDef{
		Name:      prof.Name + "(5v5)",
		Strength:  strength,
		CanEscape: true,
		Brain:     brain,
		PetTrans:  petTrans,
		PetGrade:  petGrade,
		GearTier:  gearTier,
		Members:   members,
	}
}

// wildDuelVsTeam 为野外偶遇模拟玩家构造 1v1 真人式切磋队伍（后排人物 10、前排战宠 15）。
func wildDuelVsTeam(era int, npcName string) vsTeamDef {
	stage := min(Era40, max(Era25, era))
	_, pool := pkEraPool(stage, "bal")
	if len(pool) == 0 {
		pool = []int{352, 351}
	}
	strength := 0.56
	petTrans, petGrade, gearTier := 0, vsGradeNormal, vsGearEra25
	switch stage {
	case Era30:
		strength = 0.76
		petGrade, gearTier = vsGradeNormal, vsGearAdv
	case Era40:
		strength = 0.92
		petTrans, petGrade, gearTier = 1, vsGradeNormal, vsGearAdv
	}
	name := npcName
	if name == "" {
		name = "偶遇侠客"
	}
	return vsTeamDef{
		Name:      name + "(切磋)",
		Strength:  strength,
		CanEscape: true,
		Brain:     vsBrain{PetSkill: true, Swap: true, Guard: stage >= Era30, Detour: true},
		PetTrans:  petTrans,
		PetGrade:  petGrade,
		GearTier:  gearTier,
		Members: []vsMemberDef{{
			Name:    name,
			Role:    cloneRoleDPS,
			Profile: "高敏攻击",
			Pet:     pool[0],
			Spare:   pool[1%len(pool)],
			Ride:    0,
		}},
	}
}

// psPKDuelistFight 向这位模拟 PK 玩家发起切磋（确认窗按「是」之后）。
func (w *World) psPKDuelistFight(p, n *entity) {
	prof := w.simPK.duelists[n.id]
	if prof == nil {
		return
	}
	if p.fight != nil || p.watch != nil {
		w.sysMsg(p, "已在战斗中！", colorRed)
		return
	}
	if p.isFollower() {
		w.sysMsg(p, "请由队长发起 PK 切磋。", colorRed)
		return
	}
	era := w.getEra(p)
	team := pkVsTeam(era, prof)
	teamCnt := len(team.Members)
	modeTag := "1v1单挑"
	if prof.Is5v5 {
		modeTag = "5v5家族团战"
	}
	ok := w.startBattleVsTeam(p, team, func(result string, members []*entity) {
		if w.players[p.id] != p {
			return
		}
		if result == "abort" {
			w.fullHealPartyWithClones(p)
			w.sysMsg(p, fmt.Sprintf("【PK切磋中断】与 %s 的切磋意外中断，不计胜负并已恢复全队状态。", prof.Name), colorYellow)
			return
		}
		rec := w.loadPKRecord(p)
		if result == "win" {
			rec.Wins++
			rec.Streak++
			if rec.Streak > rec.Best {
				rec.Best = rec.Streak
			}
			honorGain := (20 + era*10 + prof.PowerTier*10) * teamCnt
			if teamCnt == 5 {
				honorGain = honorGain / 2 // 5v5 奖励约 2.5 倍
			}
			vGain := pkWinVoucher(era, prof.PowerTier, prof.Is5v5) // 点券压缩 10 倍（psvoucher.go）
			vGain = pkDailyVoucherGain(&rec, time.Now(), vGain)
			gGain := honorGain * 200
			rec.Honor += honorGain
			w.savePKRecord(p, rec)
			p.char.Gold = min(maxGold(p.char.Trans), p.char.Gold+gGain)
			totV := w.getVouchers(p)
			if vGain > 0 {
				totV = w.addVouchers(p, vGain)
			}
			w.itemsChanged(p)
			// 友谊切磋结束自动回满全队（含分身）状态，方便连续挑战下一位！
			w.fullHealPartyWithClones(p)
			w.saveProgress(p)
			vText := fmt.Sprintf("+%d 点券（共%d，今日第 %d/%d 胜）", vGain, totV, rec.DayWin, psPKDailyVoucherWins)
			if vGain == 0 {
				vText = fmt.Sprintf("今日已过 %d 胜不再给点券", psPKDailyVoucherWins)
			}
			w.sysMsg(p, fmt.Sprintf("【PK切磋胜利】击败 %s！获 +%d PK荣誉（共%d）、+%d 石币、%s｜当前 %d 连胜（总 %d胜%d负）！",
				prof.Name, honorGain, rec.Honor, gGain, vText, rec.Streak, rec.Wins, rec.Losses), colorYellow)
		} else {
			rec.Losses++
			rec.Streak = 0
			w.savePKRecord(p, rec)
			// 友谊切磋失败不扣经验、原地满血恢复全队（含分身），方便调整阵容再战
			w.fullHealPartyWithClones(p)
			w.sysMsg(p, fmt.Sprintf("【PK切磋惜败】不敌 %s（%s），友谊切磋无损耗并已恢复全队状态，调好阵容再来一局！", prof.Name, pkArchetypeLabel(prof.Archetype)), colorRed)
		}
	})
	if !ok {
		w.sysMsg(p, "【PK切磋】开战失败，请检查队伍状态后再试。", colorRed)
		return
	}
	w.sysMsg(p, fmt.Sprintf("【PK切磋开始】向 %s（%s·%s·强度 %.2f）发起 %s！",
		prof.Name, pkArchetypeLabel(prof.Archetype), getEraDef(era).Ver, team.Strength, modeTag), colorYellow)
}

// PK 竞技裁判的窗口见 pswin2_pk.go。
