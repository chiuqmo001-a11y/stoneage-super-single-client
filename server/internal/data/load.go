package data

import (
	"fmt"
	"path/filepath"
)

// Hometown 是新角色的出生点：四个村庄长老的位置（gmsv/char/char_data.c elders[]）。
type Hometown struct{ Floor, X, Y int }

var Hometowns = []Hometown{{1006, 15, 22}, {2006, 20, 16}, {3006, 21, 16}, {4006, 14, 20}}

// PlayerSprites 是可选的玩家形象（char_data.c CHAR_playerImageNumber，不含 _MO_IMAGE_EXTENSION 扩展）。
var PlayerSprites = func() []int {
	var s []int
	for k := 0; k < 12; k++ {
		for j := 0; j < 4; j++ {
			s = append(s, 100000+20*k+5*j)
		}
	}
	return s
}()

// Game 汇总 M1 需要的原版数据。
type Game struct {
	Floors   map[int]*Floor
	Tiles    TileSet
	Warps    map[int]map[[2]int]Warp // 楼层 → (x,y) → 传送点
	NPCs     map[int][]NPC           // 楼层 → 可显示的 NPC
	Battle   *BattleData             // 遇敌、敌人、经验表、战斗背景
	Items    map[int]*ItemDef        // itemset6.txt
	Atoms    map[string]bool         // 素材的名字（itematom.txt，ITEM_initItemAtom；不在表里的成分合成时略过）
	Elders   map[int]Hometown        // 长老编号 → 记录点位置（elders[] 与记录点 NPC 的 Born）
	Quiz     []Question              // 猜谜题库（question.txt）
	Quests   []JobDaily              // 任务日志的行（jobdaily.txt，CHAR_JobDaily）
	Ride     *Ride                   // 骑宠形象对照（ride/familyridefunction.lua）
	PetTalk  map[int]string          // 跟宠物说话（npc/pettalk，_PET_TALK）：宠物模板编号 → 对话内容
	Warnings []string
}

// Load 读取 gmsv 的 data 目录。
func Load(dataDir string) (*Game, error) {
	g := &Game{Warps: map[int]map[[2]int]Warp{}, NPCs: map[int][]NPC{}}
	var err error
	if g.Floors, g.Warnings, err = LoadFloors(filepath.Join(dataDir, "map")); err != nil {
		return nil, fmt.Errorf("读取地图：%w", err)
	}
	if g.Tiles, err = LoadMapSet(filepath.Join(dataDir, "map", "mapset.txt")); err != nil {
		return nil, fmt.Errorf("读取 mapset.txt：%w", err)
	}
	warps, err := LoadMapWarps(filepath.Join(dataDir, "map", "mapwarp.txt"))
	if err != nil {
		return nil, fmt.Errorf("读取 mapwarp.txt：%w", err)
	}
	if g.Battle, err = LoadBattle(dataDir); err != nil {
		return nil, fmt.Errorf("读取战斗数据：%w", err)
	}
	if g.Items, err = LoadItems(dataDir); err != nil {
		return nil, fmt.Errorf("读取道具：%w", err)
	}
	// 自製年獸測試蛋：只註冊在測試分支，不修改原始 itemset6.txt。
	registerYearBeastTestEggs(g)
	registerSalinthesMechanicalThunderDragon(g)
	if g.Atoms, err = LoadAtoms(dataDir); err != nil {
		return nil, fmt.Errorf("读取素材：%w", err)
	}
	npcs, npcWarns, err := loadNPCs(filepath.Join(dataDir, "npc"))
	if err != nil {
		return nil, fmt.Errorf("读取 NPC：%w", err)
	}
	// 读不到的资料档不中断开机，但都记进 Warnings（不然任务 NPC 莫名不说话、宠物不会骑也查不出来）
	warn := func(what string, err error) {
		if err != nil {
			g.Warnings = append(g.Warnings, what+"："+err.Error())
		}
	}
	g.Warnings = append(g.Warnings, g.Battle.Warnings...)
	g.Warnings = append(g.Warnings, npcWarns...)
	g.Elders = loadElders(npcs)
	g.Quiz, err = loadQuizFile(dataDir)
	warn("读不到猜谜题库 question.txt", err)
	g.Quests, err = loadJobDailyFile(dataDir)
	warn("读不到任务日志 jobdaily", err)
	g.Ride, err = LoadRide(dataDir)
	warn("读不到骑宠对照 ride/familyridefunction.lua，骑不了任何宠物", err)
	var talkWarns []string
	g.PetTalk, talkWarns = LoadPetTalk(filepath.Join(dataDir, "npc"))
	g.Warnings = append(g.Warnings, talkWarns...)
	for _, w := range append(warps, NPCWarps(npcs)...) {
		if g.Floors[w.Floor] == nil || g.Floors[w.ToFloor] == nil {
			continue // 原版里有指向不存在楼层的传送点
		}
		if g.Warps[w.Floor] == nil {
			g.Warps[w.Floor] = map[[2]int]Warp{}
		}
		g.Warps[w.Floor][[2]int{w.X, w.Y}] = w
	}
	hp, err := loadHitPoints(filepath.Join(dataDir, "map", "hitpoints.txt"))
	warn("读不到 map/hitpoints.txt，大物件只挡锚点一格", err)
	if hp != nil {
		for id, f := range g.Floors {
			f.Hit = buildHitMask(f, hp, g.Warps[id])
		}
	}
	for _, n := range npcs {
		// M1 只做静态显示：有形象、不是传送点、所在楼层存在
		if n.Sprite > 0 && n.Type != "npcgen_warp" && g.Floors[n.Floor] != nil {
			g.NPCs[n.Floor] = append(g.NPCs[n.Floor], n)
		}
	}
	return g, nil
}

// WarpAt 返回 (x,y) 上的传送点。
func (g *Game) WarpAt(floor, x, y int) (Warp, bool) {
	w, ok := g.Warps[floor][[2]int{x, y}]
	return w, ok
}

// registerYearBeastTestEggs 註冊固定對應單一寵物的測試蛋。
// 使用 ITEM_MysteriousGift 既有流程，成功後加入寵物欄並消耗一顆蛋。
func registerYearBeastTestEggs(g *Game) {
	if g == nil || g.Items == nil || g.Battle == nil {
		return
	}
	eggs := []struct {
		id      int
		name    string
		memo    string
		enemyID int
	}{
		{990001, "自製馬年獸蛋（測試）", "測試道具：使用後獲得馬年獸。", 1794},
		{990002, "自製羊年獸蛋（測試）", "測試道具：使用後獲得羊年獸。", 2072},
		{990003, "自製鼠年獸蛋（測試）", "測試道具：使用後獲得鼠年獸。", 2827},
	}
	// 使用原版「狼族解封包」（ITEM_MysteriousGift）的禮物外觀。
	// 原版 itemset6：道具 ID 30299、Image ID 24309；避免再沿用飛龍蛋圖示。
	const giftEggImage = 24309
	for _, egg := range eggs {
		if g.Battle.Enemies[egg.enemyID] == nil {
			g.Warnings = append(g.Warnings, fmt.Sprintf("年獸測試蛋 %d 未註冊：找不到敵人編號 %d", egg.id, egg.enemyID))
			continue
		}
		if _, exists := g.Items[egg.id]; exists {
			g.Warnings = append(g.Warnings, fmt.Sprintf("年獸測試蛋 %d 未註冊：道具編號已存在", egg.id))
			continue
		}
		g.Items[egg.id] = &ItemDef{
			ID: egg.id, Name: egg.name, SecretName: egg.name, Memo: egg.memo,
			Argument: fmt.Sprintf("1|%d", egg.enemyID), UseFunc: "ITEM_MysteriousGift",
			Image: giftEggImage, Type: ItemOther, Field: 0, Target: 0, MaxPile: 20,
		}
	}
}


// registerSalinthesMechanicalThunderDragon 註冊全新機械雷龍與專屬測試蛋。
// 使用獨立動畫 106194，不借用既有寵物外觀；蛋沿用原版 ITEM_MysteriousGift 取得流程。
func registerSalinthesMechanicalThunderDragon(g *Game) {
	if g == nil || g.Items == nil || g.Battle == nil {
		return
	}
	const (
		tempNo = 990004
		enemyID = 990004
		eggID = 990004
		spriteID = 106194
	)
	if g.Battle.Temps[tempNo] != nil || g.Battle.Enemies[enemyID] != nil || g.Items[eggID] != nil {
		g.Warnings = append(g.Warnings, "薩林帖斯－機械雷龍未註冊：990004 編號已有使用")
		return
	}
	g.Battle.Temps[tempNo] = &EnemyTemp{
		TempNo: tempNo, Name: "薩林帖斯－機械雷龍",
		InitNum: 25, LvUpPoint: 4,
		Base: [4]int{36, 27, 32, 8},
		Get: 300, ModAI: 1, Slot: 5,
		Attr: [4]int{10, 10, 30, 50},
		Skills: [7]int{-1, -1, -1, -1, -1, -1, -1},
		Image: spriteID, Size: 1,
	}
	g.Battle.Enemies[enemyID] = &Enemy{
		ID: enemyID, TempNo: tempNo, Name: "薩林帖斯－機械雷龍",
		Tactics: "at:10;1;1|gu:1|es:1",
		LvMin: 1, LvMax: 1, CreateMax: 1, CreateMin: 1,
		Exp: -1, Style: 0, PetFlag: 1,
	}
	g.Items[eggID] = &ItemDef{
		ID: eggID, Name: "薩林帖斯－機械雷龍蛋", SecretName: "薩林帖斯－機械雷龍蛋",
		Memo: "專屬測試蛋：使用後獲得薩林帖斯－機械雷龍。",
		Argument: "1|990004", UseFunc: "ITEM_MysteriousGift",
		Image: 24309, Type: ItemOther, Field: 0, Target: 0, MaxPile: 1,
	}
}
