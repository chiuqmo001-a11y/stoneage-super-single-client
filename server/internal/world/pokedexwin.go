package world

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 宠物图鉴窗口（ESC 系统菜单 → 宠物图鉴 → /pokedexwin）：只显示，不改图鉴的收录规则与加成（era.go：KV ps_pokedex:<角色>、
// pokedexBonusPct 最高 15%）。老的 /pokedex（聊天栏一行文字）与 /pokedex_sync（ASSA 抓宠雷达）都保留。
//   NpcWindow kind "psdex"（npc 0，回传只有关窗）：客户端 dexwindow.ts 画成和「任务一览」同一种风格的窗口。
// 「共几种」的名册（pokedexCatalog）读现成的资料，不编：
//   · 野外：遇敌区（encount.txt）里能捕捉（enemy PetFlag != 0）的宠物，纪元 = 能遇到它的楼层里最早开放的那个（floorRequiredEra），
//     楼层名就是「在哪能得到」；
//   · 兑换：高级点券商城（表 A）各表里的宠物（tableAUtilityPets 等），纪元 = 表里写的 MinEra。
//   图鉴里已经收录、却不在这份名册里的（任务宠、融合宠、GM 给的…）另列在「其他来源」，算进「共」里，所以已收录一定 ≤ 共。
// 还没开放纪元的宠物只送数量（lock 行），不送名字。系别分组在客户端（和 ASSA 抓宠雷达同一个 petFamilyOf，依原版相簿 PetAlbumTbl）。
// 文字格式（每行一栏，栏位用 | 分开，dexwindow.ts 的 parseDex）：
//
//	head|已收录|共|目前加成%|下一档需要种数|下一档加成%|当前纪元版本
//	lock|没开放的种数|最早开放的版本
//	row|模板编号|名字|1已收录/0未收录|收录时的名字|地,水,火,风|开放版本|来源(w野外 x兑换 o其他)|在哪能得到|贴图编号（模板的战斗形象，0 = 资料里没有）

const psSeqPokedexWin = 9463

// dexSpecies 是名册里的一种宠物。
type dexSpecies struct {
	TempNo   int
	Name     string
	Era      int
	Wild     []string // 能抓到它的楼层名（去重、保持出现顺序）
	Exchange string   // 兑换处（空 = 不能兑换）
	Aliases  []int    // 并进这一行的其他模板编号（同名同数值的复制模板；玩家收录了其中任何一个都算这一行已收录）
}

// psBreedingJungleFloor 饲养丛林（地图 7025）：上游数据里的「虚拟包」全宠 Lv1 图，单机玩家进不去，不算任何宠物的取得途径
// （不进名册、不决定版本）。
const psBreedingJungleFloor = 7025

// dexMergedInto 是名册里「并成一行」的模板：键 = 被并掉的模板编号，值 = 留下的那一个（用户 2026-11-28 定）。
//   - 乌力斯坦、布比、卡梅兰恩、里斯基、多利诺布斯、龟之盾、沙瓦列：各有两个模板、名字与四维完全一样，留正版；
//   - 克克洛斯：只留正版 292，558 / 590 是弱化的复制品；
//   - 朵巴奈特：只留点券商城兑换的 979，野外的 811 改完四维后和它一样。
var dexMergedInto = map[int]int{
	586: 3, 587: 11, 588: 53, 589: 104, 559: 211, 560: 51, 795: 911,
	558: 292, 590: 292,
	811: 979,
}

// dexCanon 是图鉴收录的「算哪一行」：被并掉的模板算到留下的那个模板上，其余就是它自己。
func dexCanon(temp int) int {
	if c, ok := dexMergedInto[temp]; ok {
		return c
	}
	return temp
}

// dexHas 查这一行有没有收录（本号或并进来的任何一个编号收录了都算），回收录时的名字。
func dexHas(got map[int]string, sp *dexSpecies) (string, bool) {
	if name, ok := got[sp.TempNo]; ok {
		return name, true
	}
	for _, a := range sp.Aliases {
		if name, ok := got[a]; ok {
			return name, true
		}
	}
	return "", false
}

// dexCount 是图鉴「已收录几种」：并成一行的只算一种（图鉴加成门槛、窗口的「已收录」都用它）；旧存档里记着、
// 已不在名册里的模板照旧各算一种，不会丢。
func dexCount(got map[int]string) int {
	seen := make(map[int]bool, len(got))
	for temp := range got {
		seen[dexCanon(temp)] = true
	}
	return len(seen)
}

// pokedexCatalog 汇总图鉴的名册（见文件开头的说明）。
func (w *World) pokedexCatalog() []*dexSpecies {
	bd := w.game.Battle
	if bd == nil {
		return nil
	}
	byTemp := map[int]*dexSpecies{}
	get := func(temp int) *dexSpecies {
		sp := byTemp[temp]
		if sp == nil {
			if tmp := bd.Temps[temp]; tmp != nil {
				sp = &dexSpecies{TempNo: temp, Name: tmp.Name, Era: EraCleared + 1}
				byTemp[temp] = sp
			}
		}
		return sp
	}
	for i := range bd.Areas {
		a := &bd.Areas[i]
		if a.ProbMax <= 0 || a.Floor == psBreedingJungleFloor { // 饲养丛林不算取得途径
			continue
		}
		floorEra := floorRequiredEra(a.Floor)
		fname := "" // 资料里没有名字的楼层只记纪元、不写进「在哪能得到」（不编地名）
		if fl := w.game.Floors[a.Floor]; fl != nil {
			fname = fl.Name
		}
		for _, gid := range a.Groups {
			g := bd.Groups[gid]
			if g == nil {
				continue
			}
			for _, eid := range g.Enemies {
				en := bd.Enemies[eid]
				if en == nil || en.PetFlag == 0 {
					continue
				}
				sp := get(en.TempNo)
				if sp == nil {
					continue
				}
				// 版本 = 真的抓得到的纪元：楼层的纪元与捕捉门槛（petRequiredEra）取晚的
				sp.Era = min(sp.Era, normEra(max(floorEra, petRequiredEra(en.TempNo))))
				if fname != "" && !containsStr(sp.Wild, fname) {
					sp.Wild = append(sp.Wild, fname)
				}
			}
		}
	}
	exch := func(eid, era int, where string) {
		en := bd.Enemies[eid]
		if en == nil {
			return
		}
		if sp := get(en.TempNo); sp != nil {
			sp.Era = min(sp.Era, normEra(era))
			if sp.Exchange == "" {
				sp.Exchange = where
			}
		}
	}
	const shop = "高级点券商城"
	for _, tbl := range [][]tableADirectPet{tableAUtilityPets, tableADinoMech} {
		for _, it := range tbl {
			exch(it.EID, it.MinEra, shop)
		}
	}
	// 年兽、四圣兽、魔兽 2026-11-27 改成只卖蛋（psshopitems.go）：开得出的纪元 = 蛋的纪元与那一只自己的纪元取晚的
	for _, egg := range psAllPetEggs() {
		for _, p := range egg.Pets {
			exch(p.EID, max(egg.MinEra, p.MinEra), shop+"（"+egg.Name+"）")
		}
	}
	for _, rc := range tableA2DRecipes {
		exch(rc.EID, Era40, shop+"（人龙觉醒）")
	}
	for temp, era := range dexGiftTemps { // 任务 / 人物转生送的（dexspot.go）
		if sp := get(temp); sp != nil {
			sp.Era = min(sp.Era, normEra(era))
		}
	}
	for temp, canon := range dexMergedInto { // 并行：被并掉的编号记到留下的那一行上，自己不单独列
		if sp, ok := byTemp[canon]; ok {
			sp.Aliases = append(sp.Aliases, temp)
		}
	}
	for _, sp := range byTemp {
		sort.Ints(sp.Aliases)
	}
	out := make([]*dexSpecies, 0, len(byTemp))
	for _, sp := range byTemp {
		if canon, merged := dexMergedInto[sp.TempNo]; merged && byTemp[canon] != nil {
			continue
		}
		// 禁止捕捉的私服魔改宠（isPurgedPrivatePetTemp）又没有兑换来源：抓不到也买不到，不进名册（用户 2026-11-28：代蒙四只移出）
		if isPurgedPrivatePetTemp(sp.TempNo) && sp.Exchange == "" {
			continue
		}
		if sp.Era > EraCleared { // 只在名册里查到、没有任何来源开放纪元（不应该出现）：略过
			continue
		}
		out = append(out, sp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TempNo < out[j].TempNo })
	return out
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// dexWhere 是「在哪能得到」：野外楼层最多列 3 个（后面写「等 N 处」），兑换处另写；都没有就空着，不编。
func dexWhere(sp *dexSpecies) string {
	var parts []string
	if n := len(sp.Wild); n > 0 {
		list := sp.Wild
		if n > 3 {
			list = list[:3]
		}
		s := "野外：" + strings.Join(list, "、")
		if n > 3 {
			s += fmt.Sprintf(" 等 %d 处", n)
		}
		parts = append(parts, s)
	}
	if sp.Exchange != "" {
		parts = append(parts, "兑换："+sp.Exchange)
	}
	return strings.Join(parts, "　")
}

// pokedexWinText 是送给客户端的窗口文字。
func (w *World) pokedexWinText(e *entity) string {
	got := w.loadPokedex(e)
	era := w.getEra(e)
	catalog := w.pokedexCatalog()
	n := dexCount(got)
	pct := w.pokedexBonusPct(e)
	need, nextPct := pokedexNextTier(n)
	if n >= 120 {
		need, nextPct = 0, 0 // 已满档
	}
	var rows []string
	inCat := map[int]bool{}
	open, locked, lockedEra := 0, 0, 0
	for _, sp := range catalog {
		inCat[sp.TempNo] = true
		for _, a := range sp.Aliases {
			inCat[a] = true
		}
		name, has := dexHas(got, sp)
		if sp.Era > era && !has { // 还没开放的纪元：只数个数，不送名字
			if eraBeyondCap(sp.Era) {
				continue // 要 5.0 以后才有的宠物：连个数都不算，图鉴里当它不存在（玩家已经收录的照旧列出）
			}
			locked++
			if lockedEra == 0 || sp.Era < lockedEra {
				lockedEra = sp.Era
			}
			continue
		}
		open++
		src := "o"
		switch {
		case len(sp.Wild) > 0:
			src = "w"
		case sp.Exchange != "":
			src = "x"
		}
		rows = append(rows, w.dexRow(sp.TempNo, sp.Name, has, name, min(sp.Era, era), src, dexWhere(sp)))
	}
	extra := make([]int, 0)
	for temp := range got {
		if !inCat[temp] {
			extra = append(extra, temp)
		}
	}
	sort.Ints(extra)
	for _, temp := range extra { // 图鉴里有、名册里没有（任务宠、融合宠…）
		name := got[temp]
		if tmp := w.game.Battle.Temps[temp]; tmp != nil && tmp.Name != "" {
			name = tmp.Name
		}
		open++
		rows = append(rows, w.dexRow(temp, name, true, got[temp], era, "o", ""))
	}
	lockVer := ""
	if locked > 0 {
		lockVer = eraVer(max(lockedEra, nextEra(era)))
	}
	lines := []string{
		fmt.Sprintf("head|%d|%d|%d|%d|%d|%s", n, open, pct, need, nextPct, eraVer(era)),
		fmt.Sprintf("lock|%d|%s", locked, lockVer),
	}
	return strings.Join(append(lines, rows...), "\n")
}

func (w *World) dexRow(temp int, name string, has bool, gotName string, era int, src, where string) string {
	attr := "0,0,0,0"
	sprite := 0
	if tmp := w.game.Battle.Temps[temp]; tmp != nil {
		attr = fmt.Sprintf("%d,%d,%d,%d", tmp.Attr[0], tmp.Attr[1], tmp.Attr[2], tmp.Attr[3])
		sprite = tmp.Image
	}
	if !has {
		gotName = ""
	}
	return strings.Join([]string{"row", fmt.Sprint(temp), psField(name), fmt.Sprint(b2i(has)), psField(gotName), attr, eraVer(era), src, psField(where), fmt.Sprint(sprite)}, "|")
}

// dexGrowth 是一种宠物的成长范围（每级 攻+防+敏 的合计，×100 的整数；和宠物页的成长率同一个换算，但这里是「这种宠物」的种类资料，不是个体的，也不分档）：
// 照官方生成规则从模板算——档次 = ENEMY_getRank（模板四维之和）、每级倍率取 CHAR_PetLevelUp 的 RankRandTbl 中间值、
// 每级随机分到的 10 点平均每项 2.5、成长率 = 模板 ±2（RAND(0,4)-2，每项独立）。
// 最低 = 四项都 -2，最高 = 四项都 +2，平均 = 模板原值（±2 左右对称、公式是线性的，所以期望值正好等于模板）。
// 这是升到很高等级时「平均每级」的成长，不是单级的随机波动，也不含装备与图鉴加成。
func dexGrowth(t *data.EnemyTemp) (lo, avg, hi int) {
	rank := data.EnemyRank(t)
	f := float64(rankRand[rank][0]+rankRand[rank][1]) / 2 * 0.01
	at := func(off int) int {
		var v [4]float64 // 体、腕、耐、敏
		for k := range v {
			v[k] = (float64(t.Base[k]+off) + 2.5) * f
		}
		vit, str, tgh, dex := v[0], v[1], v[2], v[3]
		atk := str + tgh*0.1 + vit*0.1 + dex*0.05
		def := tgh + str*0.1 + vit*0.1 + dex*0.05
		return int(math.Round(atk + def + dex)) // 敏 = 敏捷本身
	}
	return at(-2), at(0), at(2)
}

// petDexRows 是 ASSA「宠物百科」的名册（/petdex → proto.PetDex）：和 ESC 宠物图鉴同一份名册（pokedexCatalog + 已收录的其他来源），
// 但没开放纪元的也列出来（locked，客户端带锁显示）。行格式：
//
//	（末尾两栏 2026-11-30 加：去哪抓的一句话｜1 能按「传送」/0 不能，见 dexspot.go）
//	模板编号|名字|版本|地,水,火,风|成长最低|成长平均|成长最高|1已收录/0未收录|1没开放/0已开放|来源(w野外 x兑换 o其他，和 pokedexWinText 同一个判法)|贴图编号（模板的战斗形象）
func (w *World) petDexRows(e *entity) (rows []string, got int) {
	bd := w.game.Battle
	if bd == nil {
		return nil, 0
	}
	have := w.loadPokedex(e)
	era := w.getEra(e)
	row := func(temp int, name string, ver int, has, locked bool, src, where string, warp bool) {
		tmp := bd.Temps[temp]
		if tmp == nil {
			return
		}
		if locked { // 没开放纪元的不透露去哪抓、也不给传送
			where, warp = "", false
		}
		lo, avg, hi := dexGrowth(tmp)
		rows = append(rows, strings.Join([]string{
			fmt.Sprint(temp), psField(name), eraVer(ver),
			fmt.Sprintf("%d,%d,%d,%d", tmp.Attr[0], tmp.Attr[1], tmp.Attr[2], tmp.Attr[3]),
			fmt.Sprint(lo), fmt.Sprint(avg), fmt.Sprint(hi), fmt.Sprint(b2i(has)), fmt.Sprint(b2i(locked)), src, fmt.Sprint(tmp.Image),
			psField(where), fmt.Sprint(b2i(warp)),
		}, "|"))
	}
	inCat := map[int]bool{}
	for _, sp := range w.pokedexCatalog() {
		inCat[sp.TempNo] = true
		for _, a := range sp.Aliases {
			inCat[a] = true
		}
		_, has := dexHas(have, sp)
		src := "o"
		switch {
		case len(sp.Wild) > 0:
			src = "w"
		case sp.Exchange != "":
			src = "x"
		}
		if sp.Era > era && !has && eraBeyondCap(sp.Era) {
			continue // 5.0 以后才有的宠物：宠物百科不列（已收录的照旧列出）
		}
		where, warp := w.dexCatchInfo(sp)
		row(sp.TempNo, sp.Name, sp.Era, has, sp.Era > era && !has, src, where, warp)
	}
	extra := make([]int, 0)
	for temp := range have {
		if !inCat[temp] {
			extra = append(extra, temp)
		}
	}
	sort.Ints(extra)
	for _, temp := range extra { // 已收录、名册里没有（任务宠、融合宠…）：和 ESC 图鉴一样列在其他来源
		name := have[temp]
		if tmp := bd.Temps[temp]; tmp != nil && tmp.Name != "" {
			name = tmp.Name
		}
		row(temp, name, era, true, false, "o", dexNotes[temp], false)
	}
	return rows, dexCount(have)
}

// handlePokedexWinCmd 处理 /pokedexwin（ESC 菜单「宠物图鉴」）与 /petdex（ASSA 宠物百科的资料）。回 true 表示这条指令是它的。
func (w *World) handlePokedexWinCmd(e *entity, text string) bool {
	f := strings.Fields(strings.TrimSpace(text))
	if len(f) == 0 || (f[0] != "/pokedexwin" && f[0] != "/petdex") {
		return false
	}
	if !w.PrivateServer || e.client == nil || e.isClone {
		return true
	}
	if f[0] == "/petdex" { // 只读：不开窗口、不改图鉴
		rows, got := w.petDexRows(e)
		e.client.Send(&proto.PetDex{Era: w.getEra(e), Got: got, Pct: w.pokedexBonusPct(e), Rows: rows})
		return true
	}
	if e.fight != nil || e.watch != nil || e.trade != nil || e.stall != nil {
		w.sysMsg(e, "【宠物图鉴】当前状态无法打开。", colorRed)
		return true
	}
	w.psStorageWin(e, "psdex", psSeqPokedexWin, BtnCancel, w.pokedexWinText(e))
	return true
}
