package world

import (
	"context"
	"fmt"
	"strings"

	"sa/server/internal/data"
)

// 刷怪配置的「默认普通套」（用户 2026-12-02 批准；道具编号出自 reports/考据_刷怪默认普通套_2026-12-02.md，已和 itemset6.txt 逐个核对过名字与种类）：
// 刷怪配置下队友的装备有两种做法，玩家二选一（/clone gear copy|plain，ESC 复制建队的「装备」钮）：
//   - 抄本体（默认，现状）：抄本体身上穿的；
//   - 普通套：不抄本体，按本体等级分三档带商店货，不看道具的等级门槛（直接穿上），其余装备格留空，不给饰品。
//
// 普通套只影响刷怪配置的队友：头目战配置（档案装备）、照抄本人（一切照本体）下不生效；等级、转数、总点数、配点风格、战宠照旧。
// 另外普通套一律给骑宠：沿用 rollCloneMate 现有的挑法（这个人物形象合法能骑的、队内各不相同、优先同色老虎，
// 四种老虎被本体和前面的队友用完才给雷龙，雷龙全队最多一只；所以本体骑着老虎时第四个队友骑的是雷龙），本体骑着就用本体骑宠的等级，
// 没骑就用本体出战宠的等级，再没有就用本体人物等级；骑不上就不骑（cloneAlign）。
// 开关按角色存 KV（ps_clonegear:<角色ID> = "plain"；没有或空 = 抄本体），重登还在；/clone preset grind、解散分身都不动它。
// 奶妈照旧不补气（补血靠铠上的滋润精灵，用的是刷怪配置的 35% 线，见 cloneai.go）。

// clonePlainTier 是本体等级的三档：1–20、21–40、41 以上。
func clonePlainTier(level int) int {
	switch {
	case level <= 20:
		return 0
	case level <= 40:
		return 1
	}
	return 2
}

// 三档的道具编号（爪 / 斧 / 枪给输出，棍给奶妈与控场，铠、头盔人人一样，奶妈的铠换成带滋润精灵的）。
var (
	clonePlainWeapons = map[string][3]int{
		"claw":  {330, 360, 380},
		"axe":   {30, 70, 80},
		"spear": {230, 270, 270},
		"club":  {130, 170, 180},
	}
	// 输出按「队里第几个输出」轮流拿 爪 → 斧 → 枪，第四个回到爪
	clonePlainDPSOrder = []string{"claw", "axe", "spear"}
	clonePlainArmor    = [3]int{1030, 1060, 1060}
	clonePlainHealArm  = [3]int{1035, 1078, 1078}
	clonePlainHelmet   = [3]int{830, 860, 890}
)

// clonePlainOn：现在对 owner 的刷怪配置队友生效的是不是普通套（头目战配置、照抄本人时不生效）。
func (w *World) clonePlainOn(owner *entity) bool {
	return owner != nil && !owner.cloneBossMode && !owner.cloneMirror && w.clonePlainPref(owner)
}

func clonePlainKey(charID int64) string { return fmt.Sprintf("ps_clonegear:%d", charID) }

// clonePlainPref 是玩家选的开关（不看配置、照抄）：第一次用时从 KV 读，之后留在内存里。
func (w *World) clonePlainPref(owner *entity) bool {
	if owner.clonePlain == 0 {
		owner.clonePlain = 1
		if w.db != nil {
			raw, err := w.db.GetKV(context.Background(), clonePlainKey(owner.char.ID))
			if err != nil {
				owner.clonePlain = 0 // 读不出来：这次当抄本体，下次再试
				return false
			}
			if strings.TrimSpace(raw) == "plain" {
				owner.clonePlain = 2
			}
		}
	}
	return owner.clonePlain == 2
}

// clonePlainLoadout 把分身 cl 的装备换成普通套：inv 先清空，再放武器、铠、头盔（直接 newItem，不看等级门槛）。
func (w *World) clonePlainLoadout(owner, cl *entity, inv *inventory) {
	*inv = inventory{}
	tier := clonePlainTier(owner.char.Level)
	put := func(slot, id int) {
		if def := w.game.Items[id]; def != nil {
			inv[slot] = w.newItem(def)
		}
	}
	var weapon int
	armor := clonePlainArmor[tier]
	switch cl.cloneRole {
	case cloneRoleHealer:
		weapon, armor = clonePlainWeapons["club"][tier], clonePlainHealArm[tier]
	case cloneRoleControl:
		weapon = clonePlainWeapons["club"][tier]
	default:
		weapon = clonePlainWeapons[clonePlainDPSOrder[cloneRoleOrdinal(owner, cl)%len(clonePlainDPSOrder)]][tier]
	}
	put(data.SlotArm, weapon)
	put(data.SlotBody, armor)
	put(data.SlotHead, clonePlainHelmet[tier])
}

// cloneSetGear 处理 /clone gear [copy|plain]：不带参数就切换。存 KV，现有的队友马上按新装备对齐（战斗中的等战后）。
func (w *World) cloneSetGear(e *entity, args []string) {
	cur := w.clonePlainPref(e)
	want := !cur
	if len(args) >= 1 {
		switch strings.ToLower(args[0]) {
		case "plain", "普通", "普通套":
			want = true
		case "copy", "抄", "抄本体", "抄本":
			want = false
		default:
			w.sysMsg(e, "用法：/clone gear <copy|plain>（copy 抄本体，plain 普通套；不带参数就切换）", colorYellow)
			return
		}
	}
	e.clonePlain = 1
	val := ""
	state := "抄本体（刷怪配置的队友抄你身上穿的）"
	if want {
		e.clonePlain, val = 2, "plain"
		state = "普通套（刷怪配置的队友按你的等级带商店货）"
	}
	if w.db != nil {
		if err := w.db.PutKV(context.Background(), clonePlainKey(e.char.ID), val); err != nil {
			w.log.Error("分身装备开关存档失败", "char", e.char.ID, "err", err)
		}
	}
	w.sysMsg(e, "【分身战术】刷怪配置的队友装备："+state, colorYellow)
	if e.cloneBossMode || e.cloneMirror {
		w.sysMsg(e, "【分身战术】头目配置或照抄本人开着时这项不生效，切回刷怪配置并关掉照抄才用得上。", colorYellow)
	}
	w.alignCloneMates(e)
	w.sendCloneStatusMsg(e)
}
