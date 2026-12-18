package world

import (
	"fmt"
	"sort"
	"strings"

	"sa/server/internal/data"
)

// 骑宠资质一览（ESC 系统菜单 → 骑宠资质 → /rideinfo）：只看不改的窗口，回答「我现在能骑什么、哪些能取得但还没取得」。
//   NpcWindow kind "psride"（npc 0，回传只有关窗）：客户端 ridewindow.ts 画成一张表，每行一种可骑的宠物。
//   判定不在客户端另抄一份：「可骑」就是 mountSprite（PetRide 与宠物窗口 rideable 用的同一个函数）算出骑得上；
//   证书骑宠的取得条件、纪元门槛读 pseconomy_v2.go 的骑证表 psAllRideCertsV2（交 1 只 1 转 Lv.140 本体，0 点券 0 精华）。
//   这里不改任何骑乘规则：老虎严格按人物色系、雷龙按人物形象一对一、其余都要证书，不做全宠骑乘。
// 文字格式（每行一栏，栏位用 | 分开，ridewindow.ts 的 parseRide）：
//
//	foot|取得地点说明
//	row|分组|宠物名|状态|说明|持有
//
// 状态 ok 可骑 / need 未取得 / locked 未开放（这个人物形象骑不了的一律不列）；持有 "" 没有 / have 宠物栏里有 / ride 正在骑 / pool 只在宠物寄放处。

const psSeqRideInfo = 9462

const (
	rideStateOK     = "ok"
	rideStateNeed   = "need"
	rideStateLocked = "locked"

	rideGroupBorn = "出生自带"
	rideHeldHave  = "have"
	rideHeldRide  = "ride"
	rideHeldPool  = "pool"

	rideCertWhere = "渔村24H大厅的「中级点券商城」"
)

// rideInfoRow 是资质表的一行。
type rideInfoRow struct {
	Group, Name, State, Note, Held string
}

// tigerColors 对应 familyridefunction.lua CommonPetList 的顺序（红虎、绿虎、金虎、黄虎）。
var tigerColors = []string{"红虎", "绿虎", "金虎", "黄虎"}

// rideCertSprite 是骑证表某一项的宠物原形象（算「现在骑不骑得上」要把宠物形象交给 mountSprite），查不到回 0。
func rideCertSprite(g *data.Game, r psRideCertV2Def) int {
	switch r.Bit {
	case rideBitQinglong:
		return spriteQinglong
	case rideBitZhuque:
		return spriteZhuque
	case rideBitXuanwu:
		return spriteXuanwu
	}
	if r.Bit >= 0 && r.Bit < len(g.Ride.PetList) && g.Ride.PetList[r.Bit] > 0 { // petlist 的证书骑宠，下标就是证书位元
		return g.Ride.PetList[r.Bit]
	}
	if i := r.Bit - 8; i >= 0 && i < len(g.Ride.ManorPets) { // 庄园骑宠（蓝暴、红暴 petlist 里是 -1）：证书位元 = 8 + 庄园表下标（ManorLicence）
		return g.Ride.ManorPets[i]
	}
	return 0
}

// rideEraTag 是骑证表一项在分组栏上的标签。
func rideEraTag(minEra int) string {
	switch minEra {
	case Era25:
		return "2.5"
	case Era30, Era40:
		return "3.0-4.0"
	case Era50:
		return "5.0"
	case Era60:
		return "6.0"
	case Era70:
		return "7.0"
	case Era80:
		return "8.0"
	}
	return "8.0通关"
}

// rideHeld 是有没有这种宠物（原形象或模板编号对上）：正在骑的那只 = 骑乘中，宠物栏里有 = 有，只在宠物寄放处 = 寄放中。
func (w *World) rideHeld(e *entity, sprite, tempNo int) string {
	match := func(p *Pet) bool { return p != nil && (p.Sprite == sprite || (tempNo > 0 && p.TempNo == tempNo)) }
	held := ""
	for slot, p := range e.pets.Pets {
		if !match(p) {
			continue
		}
		if slot == e.pets.Ride {
			return rideHeldRide
		}
		held = rideHeldHave
	}
	if held == "" {
		for _, p := range w.poolPets(e) {
			if match(p) {
				return rideHeldPool
			}
		}
	}
	return held
}

// rideOverview 算出这个人物的骑宠资质表：先出生自带的老虎与雷龙，再是骑证表（照纪元排）。
func (w *World) rideOverview(e *entity) []rideInfoRow {
	rd := w.game.Ride
	if rd == nil || e.pets == nil {
		return nil
	}
	var rows []rideInfoRow

	// 出生自带：四色老虎（严格色系）
	for i, s := range rd.CommonPets {
		name := rd.PetName(s)
		if name == "" {
			name = fmt.Sprint(s)
		}
		color := ""
		if i < len(tigerColors) {
			color = tigerColors[i]
		}
		r := rideInfoRow{Group: rideGroupBorn, Name: name, Held: w.rideHeld(e, s, 0)}
		if w.mountSprite(e, s) == 0 {
			continue // 别的色系的老虎：这个人物骑不了，不列
		}
		r.State, r.Note = rideStateOK, color
		rows = append(rows, r)
	}
	// 出生自带：雷龙（人物原形象与雷龙一对一，每个人物只配其中一种）
	var raptors []int
	seen := map[int]bool{}
	for _, c := range rd.Common1 {
		if len(c) >= 3 && !seen[c[2]] {
			seen[c[2]] = true
			raptors = append(raptors, c[2])
		}
	}
	sort.Ints(raptors)
	for _, s := range raptors {
		name := rd.PetName(s)
		if name == "" {
			name = fmt.Sprint(s)
		}
		r := rideInfoRow{Group: rideGroupBorn, Name: name, Held: w.rideHeld(e, s, 0)}
		if w.mountSprite(e, s) == 0 {
			continue // 别人的雷龙：这个人物骑不了，不列
		}
		r.State, r.Note = rideStateOK, "雷龙"
		rows = append(rows, r)
	}

	// 证书骑宠：骑证表（交 1 只 1 转 Lv.140 本体换证）
	era := w.getEra(e)
	for _, c := range psAllRideCertsV2 {
		r := rideInfoRow{Group: rideEraTag(c.MinEra), Name: c.Name}
		sprite := rideCertSprite(w.game, c)
		r.Held = w.rideHeld(e, sprite, c.ReqTempNo)
		has := e.pets.Licence[0]&(1<<c.Bit) != 0
		switch {
		case sprite != 0 && w.mountSprite(e, sprite) != 0:
			r.State, r.Note = rideStateOK, "已取得骑乘证"
		case era < c.MinEra && eraBeyondCap(c.MinEra):
			continue // 要 5.0 以后才开放的：不列（不是灰着写「X.0 纪元开放」）
		case era < c.MinEra:
			r.State = rideStateLocked
			if c.MinEra >= EraCleared {
				r.Note = "通关 8.0 后开放"
			} else {
				r.Note = eraVer(c.MinEra) + " 纪元开放"
			}
		case !has:
			r.State = rideStateNeed
			r.Note = "交1转Lv140本体"
			if c.ReqTrans > 0 {
				r.Note = fmt.Sprintf("人物%d转，交1转Lv140本体", c.ReqTrans)
			}
		default: // 有证书但这个人物形象没有对应的骑乘形象：骑不了，不列
			continue
		}
		rows = append(rows, r)
	}
	return rows
}

// rideInfoText 是送给客户端的窗口文字。
func (w *World) rideInfoText(e *entity) string {
	lines := []string{"foot|取得：" + rideCertWhere + "→全版本骑乘证（交1只1转Lv140本体）"}
	for _, r := range w.rideOverview(e) {
		lines = append(lines, strings.Join([]string{"row", psField(r.Group), psField(r.Name), r.State, psField(r.Note), r.Held}, "|"))
	}
	return strings.Join(lines, "\n")
}

// handleRideInfoCmd 处理 /rideinfo（ESC 菜单「骑宠资质」）。回 true 表示这条指令是它的。
func (w *World) handleRideInfoCmd(e *entity, text string) bool {
	f := strings.Fields(strings.TrimSpace(text))
	if len(f) == 0 || (f[0] != "/rideinfo" && f[0] != "/ps_ride") {
		return false
	}
	if !w.PrivateServer || e.client == nil || e.isClone {
		return true
	}
	if e.fight != nil || e.watch != nil || e.trade != nil || e.stall != nil {
		w.sysMsg(e, "【骑宠资质】当前状态无法打开。", colorRed)
		return true
	}
	w.psStorageWin(e, "psride", psSeqRideInfo, BtnCancel, w.rideInfoText(e))
	return true
}
