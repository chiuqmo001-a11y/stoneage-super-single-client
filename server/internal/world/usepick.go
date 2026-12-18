package world

import (
	"fmt"
	"strings"

	"sa/server/internal/data"
)

// 平时「选给谁用」（2026-11-28 用户：双击玛蕾菲雅的项链弹出的「请选择对象」名单有人物、队友、ＭＰ / ＨＰ，对项链没有意义，也不合弹框设计规则；
// 又补一句：用滋润精灵补血时弹出的选择框依然是老框架）。
//
// 地图上对人物、宠物、队友用的道具（肉、补血药、项链、项圈、宠技罐头……）和精灵（滋润的精灵、变幻的精灵），选对象一律用这一张窗口：
// 一张和「你的宠物」同一种样式的原版道具店清单（psPlainSend），标题是正在用的道具或精灵的名字，页头一行「要对谁使用？」
// （只能对宠物用的道具写「要给哪一只宠物用？」，也只列宠物）。每个对象一行：名字、等级；补血的右边一栏写「血 当前/上限」，
// 补气的写「气 当前/上限」，与血气无关的这一栏空着；这件东西这个对象用不了的灰字，说明区写原因，能用的写一句原说明。
// 道具点一行就用，用完关窗；精灵点一行放一次，窗口不关，血 / 气数字跟着更新，气不够了那几行变灰；「离开」、Esc 关。
// 原来切到左上角状态窗口的「请选择对象」名单整个不用了（战斗中的选目标不走这里）。
//
// 客户端双击要选对象的道具（Target%100 == 1）、点对别人用的精灵（MagicTarget 其他人）时，送 ItemUse / MagicUse(格位, itemTargetAskPick)，
// 服务端开这张清单（对象、灰字的原因、右边写血还是气都由服务端按使用函数定，客户端不用分辨这件东西能对谁用，协议不用改）；
// 点了对象后走和直接用同一条路（itemUse / magicUse），各种检查与说明照旧。外挂的自动补血、行动脚本的 heal / useitem
// 直接送「格位 + 对象」的指令，不经过这里。

const (
	// itemTargetAskPick 是 ItemUse / MagicUse 的特殊对象：「要选对象，请开挑对象的清单」，只对要选对象的道具 / 精灵有效。
	itemTargetAskPick = -1
	// psSeqUseItem、psSeqUseMagic 是挑对象清单的窗口编号（随身窗口，npc = 0）：道具、精灵。
	psSeqUseItem  = 9464
	psSeqUseMagic = 9465
)

// isPetOnlyItem 这件道具是不是只能对宠物用：按服务端的使用函数判断（itemuse.go），对人物自己用没有任何作用的才算。
// 只看客户端会弹「选对象」的（对象是「自己或宠物」，Target%100 == 1）、能在地图上用的：
//
//	ITEM_petFollow          溜宠（宠物项圈、玛蕾菲雅喜欢的项链……）：对自己用什么都不做
//	ITEM_useSkillCanned     宠技罐头、魔法书：对自己用说「仅限宠物使用」
//	ITEM_useOtherEditBase   灵石项链：对自己用白白用掉
//	ITEM_changePetOwner     宠物魔术笔：对自己用说「只能用在宠物身上」
//	ITEM_useRecovery        只写了「忠」的（忠诚之心、叛逆之心、宠物食品……）：对人物什么都不加；写了体 / 气 / 魅 / 全的人物也能用，不算
//
// 其余（回复的肉、变身镜、经验之壶……）人物也用得上；战斗专用的、地图上不起作用的（useStatusChange 等）与服务端没做的（useFusionEditBase）也不算。
func isPetOnlyItem(def *data.ItemDef) bool {
	if def == nil || def.Target%100 != 1 || def.UseFunc == "" || def.Type != data.ItemOther && def.Type != data.ItemDish {
		return false
	}
	switch def.UseFunc {
	case "ITEM_petFollow", "ITEM_useSkillCanned", "ITEM_useOtherEditBase", "ITEM_changePetOwner":
		return true
	case "ITEM_useRecovery":
		arg := def.Argument
		if !strings.Contains(arg, "忠") {
			return false
		}
		for _, k := range []string{"体", "气", "魅", "全", "解猪"} {
			if strings.Contains(arg, k) {
				return false
			}
		}
		return true
	}
	return false
}

// petItemTitle 清单的标题：道具名。资料里叫「项链」的那条是任务里玛蕾菲雅喜欢的项链，清单上用正式叫法（道具本身的名字不改）。
func petItemTitle(def *data.ItemDef) string {
	if def.ID == psMareNecklaceItem {
		return "玛蕾菲雅喜欢的项链"
	}
	return def.Name
}

// 对象的种类：人物自己、宠物、队友
const (
	useSelf = iota
	usePet
	useMate
)

// useSubject 是一次「选给谁用」要问的事：用的是什么（标题、页头、原说明）、能用在哪几种对象上、右边一栏写什么，
// 以及某个对象用不了的原因（why 回 state 与 why，能用回两个空串；slot 是宠物格位 / 队伍格位，宠物才有 pt，队友才有 who）。
type useSubject struct {
	title, head, memo string
	self, pets, party bool   // 列哪几种对象
	show              string // 右边一栏：「血」「气」，空 = 这一栏空着
	why               func(kind, slot int, pt *Pet, who *entity) (state, why string)
}

// useRow 是清单的一行：对象的编号（ItemUse / MagicUse 的 target：0 自己、1..5 第几只宠物、6.. 队友的队伍格位）与这一行的样子。
type useRow struct {
	target int
	row    psShopRow
}

// useRows 照 s 列出能选的对象：先人物，再宠物栏里每一只，再队友。
func (w *World) useRows(e *entity, s useSubject) []useRow {
	var out []useRow
	add := func(target int, name, who string, hp, maxHP, mp, maxMP int, hasMP bool, state, why string) {
		info := who
		switch {
		case why != "":
			info += "\n" + why
		case s.memo != "":
			info += "\n" + s.memo
		}
		r := psShopRow{name: name, act: psActDeal, sealed: why != "", state: state, info: info}
		switch {
		case s.show == "血":
			r.unitTxt, r.priceTxt = "血", fmt.Sprintf("%d/%d", hp, maxHP)
		case s.show == "气" && hasMP:
			r.unitTxt, r.priceTxt = "气", fmt.Sprintf("%d/%d", mp, maxMP)
		default:
			r.blank = true
		}
		out = append(out, useRow{target, r})
	}
	person := func(target int, who *entity, kind int, label string) {
		c := &who.char
		maxHP, maxMP := w.maxHPMP(who)
		hp := c.HP
		if hp < 0 {
			hp = maxHP // -1 是满血
		}
		state, why := s.why(kind, target, nil, who)
		add(target, fmt.Sprintf("%s Lv%d", c.Name, c.Level), fmt.Sprintf("%s　Lv%d", label, c.Level), hp, maxHP, c.MP, maxMP, true, state, why)
	}
	if s.self {
		person(0, e, useSelf, "人物")
	}
	if s.pets {
		for slot, pt := range e.pets.Pets {
			if pt == nil {
				continue
			}
			state, why := s.why(usePet, slot, pt, nil)
			add(slot+1, fmt.Sprintf("#%d %s Lv%d", slot+1, pt.displayName(), pt.Level), fmt.Sprintf("第 %d 格　Lv%d", slot+1, pt.Level),
				pt.HP, w.petMaxHP(pt), 0, 0, false, state, why)
		}
	}
	if s.party {
		for i := 0; i < partyMax; i++ {
			if who := w.partyAt(e, i); who != nil && who != e {
				person(6+i, who, useMate, "队友")
			}
		}
	}
	return out
}

// sendUsePick 送清单：rows 是 useRows 的结果，win 记下要用的东西（格位与编号）与每一行对应的对象。
func (w *World) sendUsePick(e *entity, seq int, s useSubject, slot, id int, rows []useRow) {
	prs := make([]psShopRow, len(rows))
	targets := make([]int, len(rows))
	for i, r := range rows {
		prs[i], targets[i] = r.row, r.target
	}
	w.psPlainSend(e, nil, seq, s.title, s.head, prs, nil)
	win := e.window
	win.slot, win.event, win.ids = slot, id, targets
}

// ---------------- 道具 ----------------

// petItemReason 溜宠的道具这只宠物用不了的原因：先查已经有一只放在外面，再按 usePetFollow 与 dropPetFollow 的顺序查等级、家族守护兽、骑乘中。
func (w *World) petItemReason(e *entity, def *data.ItemDef, slot int, pt *Pet) (state, why string) {
	if w.followPetOf(e) != nil {
		return "已放出", "已经有一只宠物放在外面跟着了，要先右键点它收回。"
	}
	if limit := petFollowMaxLevel(def); pt.Level > limit {
		return "等级太高", fmt.Sprintf("这件道具最高只带得动 %d 级的宠物，这只是 %d 级。", limit, pt.Level)
	}
	switch {
	case pt.Guard:
		return "守护兽", "家族守护兽不能放出来。"
	case e.pets.Ride == slot:
		return "骑乘中", "骑乘中的宠物不能放出来，请先下骑。"
	}
	return "", ""
}

// itemSubject 这件要选对象的道具的问法：能用在谁身上照使用函数（itemuse.go）——队友只有回复品（ITEM_useRecovery）能用，只能对宠物用的不列人物；
// 用不了的原因只列服务端现有规则里「用了什么也不会发生」的：溜宠的限制、回复品对宠物没有作用（只补气 / 魅力）、队友正在战斗。
func (w *World) itemSubject(e *entity, def *data.ItemDef) useSubject {
	petOnly := isPetOnlyItem(def)
	s := useSubject{title: petItemTitle(def), head: "要对谁使用？", memo: psSquash(def.Memo), self: !petOnly, pets: true,
		party: def.UseFunc == "ITEM_useRecovery" && !petOnly}
	if petOnly {
		s.head = "要给哪一只宠物用？"
	}
	arg := def.Argument
	recovery := def.UseFunc == "ITEM_useRecovery"
	hpOn := recovery && (strings.Contains(arg, "体") || strings.Contains(arg, "全"))
	if hpOn {
		s.show = "血"
	} else if recovery && strings.Contains(arg, "气") {
		s.show = "气"
	}
	// 回复品对宠物有作用的只有体 / 全（血）与忠（忠诚度）；只补气、魅力、解除乌力化的宠物吃了什么也不会发生（useRecoveryField）
	petUseless := recovery && !hpOn && !(strings.Contains(arg, "忠") && !strings.Contains(arg, "解猪"))
	s.why = func(kind, slot int, pt *Pet, who *entity) (string, string) {
		switch kind {
		case usePet:
			if def.UseFunc == "ITEM_petFollow" {
				return w.petItemReason(e, def, slot, pt)
			}
			if petUseless {
				return "没作用", "这件东西只对人物有用，给宠物用什么也不会发生。"
			}
		case useMate:
			if who.fight != nil {
				return "战斗中", "队友正在战斗中，现在用不了。"
			}
		}
		return "", ""
	}
	return s
}

// openItemPick 双击要选对象的道具（ItemUse 的对象是 itemTargetAskPick）：开挑对象的清单。
// 没有对象可选（只能对宠物用的道具而宠物栏是空的）不开空清单，聊天栏说一句「身上没有宠物」。
func (w *World) openItemPick(e *entity, slot int, def *data.ItemDef) {
	s := w.itemSubject(e, def)
	rows := w.useRows(e, s)
	if len(rows) == 0 { // 只能对宠物用的道具，宠物栏是空的
		w.sysMsg(e, "身上没有宠物", colorYellow)
		return
	}
	w.sendUsePick(e, psSeqUseItem, s, slot, def.ID, rows)
}

// useItemPickReply 道具清单的回传：「第几行|1」点了一个就用（和直接对那个对象用同一条路，各种检查与说明照旧）；「0」或没有这一行是离开。
// 灰字的行客户端点不了，绕过窗口送来的也一样走 itemUse，由使用函数自己说用不了的原因。用完窗口就关了。
func (w *World) useItemPickReply(e *entity, win *npcWindow, raw string) {
	target, ok := usePickTarget(win, raw)
	if !ok {
		return
	}
	if it := e.inv[win.slot]; it == nil || it.ID != win.event { // 开了清单之后那一格的道具变了：不办
		return
	}
	w.itemUse(e, win.slot, target)
}

// usePickTarget 回传「第几行|1」对应的对象编号。
func usePickTarget(win *npcWindow, raw string) (int, bool) {
	a, _, ok := strings.Cut(raw, "|")
	i := data.Atoi(a)
	if !ok || i < 1 || i > len(win.ids) {
		return 0, false
	}
	return win.ids[i-1], true
}

// ---------------- 精灵 ----------------

// magicSubject 这个要选对象的精灵的问法：滋润的精灵（MAGIC_OtherRecovery）自己、宠物、队友都行，右边写血；
// 变幻的精灵（MAGIC_Metamo）只有自己或宠物，右边空着；治愈的精灵（MAGIC_Recovery）只回复自己（客户端本来就不问）。
// 气不够放这个精灵：所有行灰字；队友正在战斗：那一行灰字。
func (w *World) magicSubject(e *entity, m *data.Magic, mp int) useSubject {
	s := useSubject{title: m.Name, head: "要对谁使用？", memo: psSquash(m.Comment), self: true}
	switch m.Func {
	case "MAGIC_OtherRecovery":
		s.pets, s.party, s.show = true, true, "血"
	case "MAGIC_Metamo":
		s.pets = true
	default:
		s.show = "血"
	}
	s.why = func(kind, slot int, pt *Pet, who *entity) (string, string) {
		if e.char.MP < mp {
			return "气不够", fmt.Sprintf("气不够：这个精灵要 %d 点气，现在只有 %d 点。", mp, e.char.MP)
		}
		if kind == useMate && who.fight != nil {
			return "战斗中", "队友正在战斗中，现在用不了。"
		}
		return "", ""
	}
	return s
}

// openMagicPick 点对别人用的精灵（MagicUse 的对象是 itemTargetAskPick）：开挑对象的清单；每放一次重开一次（血 / 气数字更新、气不够的行变灰）。
func (w *World) openMagicPick(e *entity, slot int, m *data.Magic, mp int) {
	s := w.magicSubject(e, m, mp)
	w.sendUsePick(e, psSeqUseMagic, s, slot, m.ID, w.useRows(e, s))
}

// useMagicPickReply 精灵清单的回传：点一个放一次（走 magicUse，气够不够、对象对不对照旧），然后把清单重开。
func (w *World) useMagicPickReply(e *entity, win *npcWindow, raw string) {
	target, ok := usePickTarget(win, raw)
	if !ok {
		return
	}
	m, mp := w.equipMagic(e, win.slot)
	if m == nil || m.ID != win.event || e.busy() { // 开了清单之后装备换了 / 进了战斗：不办
		return
	}
	w.magicUse(e, win.slot, target)
	if e.window == nil && !e.busy() {
		w.openMagicPick(e, win.slot, m, mp)
	}
}
