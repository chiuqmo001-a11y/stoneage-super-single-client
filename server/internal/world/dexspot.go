package world

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"sa/server/internal/data"
)

// dexspot.go：宠物百科的「去哪抓」与抓宠传送（用户 2026-11-30 定：以后抓宠一律从百科里那只宠物的按钮传送，ESC 的「名宠直达」删掉）。
//
// 1 级抓宠点从遇敌资料算（和名册 pokedexCatalog 同一份资料）：遇敌区生效（ZOrder != 0、机率 > 0）、楼层有地图、
// 敌人能捕捉、等级下限是 1；饲养丛林（7025）不算。要带着某件道具才遇得到的（队伍的 AppearItem）照样算，说明里写出道具名。
//
// 能不能直接送（dexWarpFloors）：
//   - 现成的快捷传送白名单（qwarpAllowedFloor：村庄、大地图、洞口等）；
//   - 从大地图靠地图传送点一路走得到的楼层（不用过守人、不用做任务就走得进去的普通洞窟）；
//   - 琉璃、碧青、深红、玄黄、漆黑五个洞窟的各层：照洞口守人的资格查（qwarpCaveGates），够资格才送。
//   其余（天空之岛、蛙洞（精灵王任务前半段，就算走得到也不送）、采石场上层、水苍洞窟、追猎者试练洞窟这类要过任务或没有入口的）只写地点，不给传送。
// 纪元没到的照 eraBlocked 挡。

// dexSpot 是一种宠物的一个 1 级抓宠点。
type dexSpot struct {
	Floor, X, Y int  // 遇敌区的中心
	LvMax       int  // 等级上限（下限是 1；1 = 一定是 1 级）
	Item        int  // 要带着才遇得到的道具（0 = 不用）
	Era         int  // 楼层与捕捉门槛取晚的那个纪元
	Warp        bool // 能直接送
}

// dexNotes 是野外抓不到 1 级、另有来路的宠物（模板编号 → 百科里写的一句）。
var dexNotes = map[int]string{
	2:   "1 级：任务行商免费领（第六转要用）。野外 20～30 级在海底通路地下２楼。",
	112: "1 级：任务行商免费领（第六转要用）。野外 20～30 级在海底通路地下２楼。",
	102: "1 级：任务行商免费领（第六转要用）。野外 20～30 级在海底通路地下２楼。",
	34:  "1 级：任务行商免费领（第六转要用）。野外 20～30 级在海底通路地下２楼。",
	97:  "1 级：追猎者试练洞窟，做追猎者就职任务时才进得去。",
	12:  "任务奖励：猜谜三兄弟。",
	171: "任务奖励：卡坦的愿望。",
	173: "任务奖励：恐龙博士。",
	312: "任务奖励：黄金羚羊之谜。",
	315: "任务奖励：精灵王。",
	232: "人物转生时精灵王送。",
	244: "人物转生时精灵王送。",
	272: "人物转生时精灵王送。",
}

// dexGiftTemps 是野外不出、商城不卖，但游戏里确实拿得到的宠物（任务或人物转生送的）：照常列进名册，来路写在 dexNotes。
// 邦达霍恩是精灵王任务的奖品；奇娜、多鲁宝、洛卡伦恩是 1～4 转人物转生时精灵王送的（另一只乌力斯坦野外本来就有）。
var dexGiftTemps = map[int]int{315: Era25, 232: Era25, 244: Era25, 272: Era25}

// dexNoWarpFloors 是不给传送的楼层（就算上面的规则算出来走得到）：新手岛没有入口，试练洞窟照官方要做就职任务。
var dexNoWarpFloors = map[int]bool{816: true, 8220: true}

// dexCaveGateFloor 是这一层属于哪个有守人的洞窟（回洞里第一层的楼层号，qwarpCaveGates 的键；不属于回 0）。
func dexCaveGateFloor(fl int) int {
	for _, first := range []int{11201, 21001, 21201, 30001, 32001} {
		if fl >= first && fl < first+99 {
			return first
		}
	}
	return 0
}

// dexWarpFloors 算出能直接送的楼层（见文件开头）。结果不变，World 上缓存一份。
func (w *World) dexWarpFloors() map[int]bool {
	if w.dexWarpCache != nil {
		return w.dexWarpCache
	}
	ok := map[int]bool{}
	// 从四座大岛、伊甸各区与四大村出发，沿地图传送点（mapwarp.txt 与无条件的传送 NPC）能走到的楼层
	queue := []int{100, 200, 300, 400, 500, 700, 701, 702, 703, 704, 705, 706, 707, 708, 1000, 2000, 3000, 4000}
	for _, f := range queue {
		ok[f] = true
	}
	for len(queue) > 0 {
		f := queue[0]
		queue = queue[1:]
		for _, wp := range w.game.Warps[f] {
			if wp.Free != "" { // 带条件的传送（FREEMORE）：不算走得到
				continue
			}
			if t := wp.ToFloor; !ok[t] && w.game.Floors[t] != nil {
				ok[t] = true
				queue = append(queue, t)
			}
		}
	}
	for f := range ok { // 蛙洞一带（306xx）是精灵王任务前半段的地方，洞口要过卡卡金宝那一关：走得到也不直接送
		if f > 30600 && f < 30700 {
			delete(ok, f)
		}
	}
	for f := range w.game.Floors {
		if qwarpAllowedFloor(f) || dexCaveGateFloor(f) != 0 {
			ok[f] = true
		}
	}
	for f := range dexNoWarpFloors {
		delete(ok, f)
	}
	w.dexWarpCache = ok
	return ok
}

// dexSpots 是所有宠物的 1 级抓宠点（模板编号 → 抓宠点；并掉的模板记在留下的那个上）。能送的排前面，其次白名单里的大地图，再按楼层号。
func (w *World) dexSpots() map[int][]dexSpot {
	if w.dexSpotCache != nil {
		return w.dexSpotCache
	}
	out := map[int][]dexSpot{}
	bd := w.game.Battle
	if bd == nil {
		return out
	}
	warpOK := w.dexWarpFloors()
	seen := map[[2]int]int{} // (模板, 楼层) → out 里的下标 + 1
	for i := range bd.Areas {
		a := &bd.Areas[i]
		if a.ProbMax <= 0 || a.ZOrder == 0 || a.Floor == psBreedingJungleFloor || w.game.Floors[a.Floor] == nil {
			continue
		}
		for _, gid := range a.Groups {
			g := bd.Groups[gid]
			if g == nil {
				continue
			}
			for _, eid := range g.Enemies {
				en := bd.Enemies[eid]
				if en == nil || en.PetFlag == 0 || min(en.LvMin, en.LvMax) > 1 || isPurgedPrivatePetTemp(en.TempNo) {
					continue
				}
				temp := dexCanon(en.TempNo)
				sp := dexSpot{Floor: a.Floor, X: (a.X1 + a.X2) / 2, Y: (a.Y1 + a.Y2) / 2, LvMax: max(en.LvMin, en.LvMax, 1),
					Era: normEra(max(floorRequiredEra(a.Floor), petRequiredEra(en.TempNo))), Warp: warpOK[a.Floor]}
				if g.AppearItem > 0 {
					sp.Item = g.AppearItem
				}
				key := [2]int{temp, a.Floor}
				if k := seen[key]; k > 0 { // 同一层只留一处：不用带道具的优先
					if old := &out[temp][k-1]; old.Item != 0 && sp.Item == 0 {
						*old = sp
					}
					continue
				}
				out[temp] = append(out[temp], sp)
				seen[key] = len(out[temp])
			}
		}
	}
	for temp := range out {
		list := out[temp]
		sort.SliceStable(list, func(i, j int) bool {
			a, b := list[i], list[j]
			if a.Warp != b.Warp {
				return a.Warp
			}
			if qa, qb := qwarpAllowedFloor(a.Floor), qwarpAllowedFloor(b.Floor); qa != qb {
				return qa
			}
			if (a.Item == 0) != (b.Item == 0) {
				return a.Item == 0
			}
			return a.Floor < b.Floor
		})
	}
	w.dexSpotCache = out
	return out
}

// dexSpotText 把一处抓宠点写成「萨伊那斯 (83,637)」这样的字；等级不一定是 1、要带道具的在后面注明。
func (w *World) dexSpotText(sp dexSpot) string {
	s := fmt.Sprintf("%s (%d,%d)", w.game.Floors[sp.Floor].Name, sp.X, sp.Y)
	var notes []string
	if sp.LvMax > 1 {
		notes = append(notes, fmt.Sprintf("1～%d 级", sp.LvMax))
	}
	if sp.Item > 0 {
		if def := w.game.Items[sp.Item]; def != nil {
			notes = append(notes, "要带"+def.Name)
		}
	}
	if len(notes) > 0 {
		s += "（" + strings.Join(notes, "，") + "）"
	}
	return s
}

// dexCatchInfo 是百科里一种宠物的「去哪抓」一句，和能不能按传送（有能送的 1 级抓宠点）。
// 有 1 级抓宠点：写头两处（后面「等 N 处」）；没有：写 dexNotes 里的来路，再没有就写名册原来的「在哪能得到」（不是 1 级的野外、兑换处）。
func (w *World) dexCatchInfo(sp *dexSpecies) (text string, warp bool) {
	if note := dexNotes[sp.TempNo]; note != "" { // 另有来路的（长老宠、试练洞窟、任务奖励）：只写那一句，不给传送
		return note, false
	}
	spots := w.dexSpots()[sp.TempNo]
	if len(spots) == 0 {
		return dexWhere(sp), false
	}
	show := spots
	if len(show) > 2 {
		show = show[:2]
	}
	parts := make([]string, 0, len(show))
	for _, s := range show {
		parts = append(parts, w.dexSpotText(s))
	}
	text = "1 级：" + strings.Join(parts, "；")
	if len(spots) > 2 {
		text += fmt.Sprintf(" 等 %d 处", len(spots))
	}
	if !spots[0].Warp {
		text += "。要自己走进去"
	}
	return text, spots[0].Warp
}

// handleDexWarp 处理 /dexwarp <模板编号>：送到那种宠物的 1 级抓宠点（能送的第一处）。
func (w *World) handleDexWarp(e *entity, f []string) {
	say := func(format string, a ...any) { w.sysMsg(e, "【抓宠传送】"+fmt.Sprintf(format, a...), colorRed) }
	switch {
	case !w.PrivateServer || e.isClone:
		return
	case e.fight != nil || e.watch != nil:
		say("战斗中无法传送！")
		return
	case e.isFollower():
		say("队员无法单独传送，请先脱离队伍或由队长操作。")
		return
	case len(f) < 2:
		return
	}
	temp, err := strconv.Atoi(f[1])
	tmp := (*data.EnemyTemp)(nil)
	if w.game.Battle != nil {
		tmp = w.game.Battle.Temps[temp]
	}
	if err != nil || tmp == nil {
		say("没有这种宠物。")
		return
	}
	spots := w.dexSpots()[dexCanon(temp)]
	if dexNotes[dexCanon(temp)] != "" {
		spots = nil
	}
	if len(spots) == 0 {
		say("%s没有 1 级的野外抓宠点。", tmp.Name)
		return
	}
	sp := spots[0]
	fo := w.game.Floors[sp.Floor]
	if !sp.Warp {
		say("%s在%s，那里不能直接送，要自己走进去。", tmp.Name, fo.Name)
		return
	}
	if w.eraBlocked(e, sp.Floor, fo.Name+" ") {
		return
	}
	if gate := dexCaveGateFloor(sp.Floor); gate != 0 {
		if msg := w.qwarpCaveGateMsg(e, gate); msg != "" { // 洞里各层都照洞口守人的资格
			w.sysMsg(e, msg, colorRed)
			return
		}
	}
	wx, wy, ok := w.nearestWalkable(fo, sp.X, sp.Y)
	if !ok {
		say("%s (%d,%d) 附近没有可站立的位置。", fo.Name, sp.X, sp.Y)
		return
	}
	w.placeOnFloor(e, sp.Floor, wx, wy, e.dir)
	msg := fmt.Sprintf("【抓宠传送】已到 %s (%d,%d)，这一带遇得到 1 级的%s。", fo.Name, wx, wy, tmp.Name)
	if sp.Item > 0 {
		if def := w.game.Items[sp.Item]; def != nil {
			msg += "要带着" + def.Name + "才遇得到。"
		}
	}
	w.sysMsg(e, msg, colorYellow)
}
