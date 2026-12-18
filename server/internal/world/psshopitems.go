package world

import (
	"fmt"
	"strings"
)

// psshopitems.go：24H 大厅商店的单机自加道具（2026-11-27 大厅重整）。
//
//  1. 四档 1 小时智慧果（1.5 / 2 / 3 / 5 倍）：初级军需官的声望智慧果四档。原版 1.5 倍（20577）、2 倍（20579）、5 倍（24144）
//     都有 1 小时的道具，但名字是「智慧之果1」「智慧之果2」……（5 倍与 1.5 倍还同名），看不出倍数，原版道具又不能改名，
//     所以四档都另登记一件自加道具，名字写清楚倍数与时长（「5倍智慧果(1小时)」）；3 倍原版只有 6 小时的 24148，
//     照它登记 1 小时的版本（参数「增200分60」）。
//  2. 点券宠物蛋：高级点券商城的年兽（六种）、四圣兽、魔兽改成只卖蛋（价格与原来单只相同：点券 + 原有的石币手续费）。
//     蛋放在背包，双击打开：宠物栏满时不能开、不消耗；打开后在那颗蛋的宠物里等机率随机一只，
//     照官方规则生成（createAuthenticPet，Lv1，high=false 不偏极品），和原来直接买到的那只规格完全一样。
//     蛋不能卖店（shop.go shopSell）；交易照点券买的其他东西（智慧果礼包等）一样可以。
//     魔兽之蛋属于 5.0 以后：5.0 前照样摆在商城里但锁住（买不了），打开时只开得出打开的人当前纪元已开放的那几只。
//
// 单机自加道具号段：29901-29903 新手装与礼包外壳、29920-29922 遇敌石、29923 经验之壶、29924-29927 四档智慧果、29930 起是这里的。
const (
	psFruit3x1h      = 29924 // 3 倍智慧果（1 小时）
	psFruit3x1hBase  = 24148 // 照「双倍智慧之果」（增200分360）登记
	psFruit15x1h     = 29925 // 1.5 倍智慧果（1 小时），照原版 20577（增50分60）
	psFruit2x1h      = 29926 // 2 倍智慧果（1 小时），照原版 20579（增100分60）
	psFruit5x1h      = 29927 // 5 倍智慧果（1 小时），照原版 24144（增400分60）
	psPetEggBaseItem = 1482  // 蛋的外观借原版「飞龙蛋」的图
	psPetEggUseFunc  = "ITEM_PSPetEgg"
)

// psEggPet 蛋里可能开出的一只。MinEra：打开的人要到这个纪元才开得出它（只有魔兽之蛋各只不同）。
type psEggPet struct {
	EID    int
	Name   string
	MinEra int
}

// psPetEggDef 一种蛋：卖的条件（纪元、人物转数等级）与价钱都照原来直接卖单只的那一档。
type psPetEggDef struct {
	ItemID   int
	Name     string
	MinEra   int
	Ver      string
	CostV    int
	ReqTrans int
	ReqLv    int
	Pets     []psEggPet
}

// 六大年兽之蛋：每种一颗蛋，打开后在该年兽的四种颜色里等机率随机一只；纪元门槛照各年兽原来的。
var psZodiacEggs = []psPetEggDef{
	{29930, "马年兽之蛋", Era25, "2.5", 1500, 0, 0, []psEggPet{{1794, "葛雷基欧", Era25}, {1795, "葛雷洛比", Era25}, {1796, "葛雷吉鲁", Era25}, {1797, "葛雷马恩", Era25}}},
	{29931, "羊年兽之蛋", Era50, "5.0", 1500, 0, 0, []psEggPet{{2072, "查洛奇斯", Era50}, {2073, "查洛可利", Era50}, {2074, "查洛毕尔", Era50}, {2075, "查洛比克", Era50}}},
	{29932, "猴年兽之蛋", Era70, "7.0", 1500, 0, 0, []psEggPet{{2486, "奇朋菲德", Era70}, {2487, "奇朋亚斯", Era70}, {2488, "奇朋德美", Era70}, {2489, "奇朋洛依", Era70}}},
	{29933, "鸡年兽之蛋", Era70, "7.5", 1500, 0, 0, []psEggPet{{2597, "波奇肯", Era70}, {2598, "瓦奇肯", Era70}, {2599, "弗奇肯", Era70}, {2600, "欧奇肯", Era70}}},
	{29934, "狗年兽之蛋", Era80, "8.0", 1500, 0, 0, []psEggPet{{2731, "布鲁多基", Era80}, {2732, "哈斯多基", Era80}, {2733, "毕格多基", Era80}, {2734, "普德多基", Era80}}},
	{29935, "猪年兽之蛋", Era80, "8.0", 1500, 0, 0, []psEggPet{{2810, "乌萨高登", Era80}, {2809, "乌图高登", Era80}, {2808, "乌米高登", Era80}, {2807, "乌多高登", Era80}}},
}

// 四圣兽之蛋：版本改成 4.0（2026-11-27 用户定）：已晋级 3.0–4.0 纪元、人物 5 转 Lv140 就能买，四只等机率。
// （四圣兽的骑乘证规则不动，仍是 8.0 通关后。）
var psSacredEgg = psPetEggDef{29936, "四圣兽之蛋", Era40, "4.0", 3000, 5, 140,
	[]psEggPet{{1610, "佩露夏", Era40}, {1845, "凯恩", Era40}, {2258, "菲奇亚", Era40}, {2474, "美拉", Era40}}}

// 魔兽之蛋：5.0 起才出现；五只原本分属 5.0 / 6.0 / 7.0（第五只雷帝斯洛是无属性魔兽，用户说保留），只开得出当前纪元已开放的。
var psMagicEgg = psPetEggDef{29937, "魔兽之蛋", Era50, "5.0", 2000, 0, 0,
	[]psEggPet{{1979, "赫拉克勒斯", Era50}, {1980, "翟贝里恩", Era50}, {2057, "洛奇斯德", Era60}, {2058, "缪那", Era60}, {2080, "雷帝斯洛", Era70}}}

// psAllPetEggs 全部的蛋（登记道具、双击打开时查）。
func psAllPetEggs() []psPetEggDef {
	return append(append([]psPetEggDef(nil), psZodiacEggs...), psSacredEgg, psMagicEgg)
}

func psPetEggByItem(id int) (psPetEggDef, bool) {
	for _, d := range psAllPetEggs() {
		if d.ItemID == id {
			return d, true
		}
	}
	return psPetEggDef{}, false
}

// isPSPetEgg 是不是点券宠物蛋（不能卖店）。
func isPSPetEgg(it *Item) bool {
	if it == nil {
		return false
	}
	_, ok := psPetEggByItem(it.ID)
	return ok
}

// psFruitDefs 四档 1 小时智慧果的登记表：自加道具号、照哪件原版道具复制、名字（写清楚倍数与时长）、增加的百分比。
var psFruitDefs = []struct {
	ID, Base, Power int
	Name            string
}{
	{psFruit15x1h, 20577, 50, "1.5倍智慧果(1小时)"},
	{psFruit2x1h, 20579, 100, "2倍智慧果(1小时)"},
	{psFruit3x1h, psFruit3x1hBase, 200, "3倍智慧果(1小时)"},
	{psFruit5x1h, 24144, 400, "5倍智慧果(1小时)"},
}

// registerPSShopItems 登记四档 1 小时智慧果与点券宠物蛋的道具定义（照原版道具复制、改名改说明）。
func (w *World) registerPSShopItems() {
	if w.game == nil || w.game.Items == nil {
		return
	}
	for _, f := range psFruitDefs {
		if base := w.game.Items[f.Base]; base != nil && w.game.Items[f.ID] == nil {
			cp := *base
			cp.ID = f.ID
			cp.Name, cp.SecretName = f.Name, f.Name
			cp.Argument = fmt.Sprintf("增%d分60", f.Power) // ITEM_Addexp：学习经验的能力 +N%、60 分钟
			cp.Memo = fmt.Sprintf("使用后获得经验值上升%d%%（%s倍），使用时间1小时", f.Power, strings.TrimSuffix(fmt.Sprintf("%.1f", float64(100+f.Power)/100), ".0"))
			w.game.Items[f.ID] = &cp
		}
	}
	base := w.game.Items[psPetEggBaseItem]
	if base == nil {
		return
	}
	for _, d := range psAllPetEggs() {
		if w.game.Items[d.ItemID] != nil {
			continue
		}
		cp := *base
		cp.ID = d.ItemID
		cp.Name, cp.SecretName = d.Name, d.Name
		names := make([]string, 0, len(d.Pets))
		for _, pt := range d.Pets {
			names = append(names, pt.Name)
		}
		cp.Memo = fmt.Sprintf("双击打开，在%s里随机得到一只（要空一格宠物栏）。不能卖店。", strings.Join(names, "、"))
		cp.UseFunc = psPetEggUseFunc // 只要不是空的，客户端就让它双击使用；实际处理在 ItemUse 一开头（tryOpenPetEgg）
		cp.Target = 0
		cp.Field = 2 // 只在地图上用
		cp.MaxPile = 1
		cp.Cost = 0
		cp.VanishDrop, cp.DropAtLogout = false, false
		cp.CanPetMail = true // 能放寄放处
		cp.CanMergeFrom, cp.CanMergeTo = false, false
		cp.Ings = nil
		w.game.Items[d.ItemID] = &cp
	}
}

// ---------------- 买蛋（高级点券商城，先预览再确认） ----------------

func (w *World) handleZodiacEggPick(p *entity, idx int) {
	if idx < 1 || idx > len(psZodiacEggs) {
		return
	}
	w.psBuyPetEgg(p, psZodiacEggs[idx-1])
}

// psBuyPetEgg 买一颗蛋：纪元、人物转数等级不够就说明；够了先预览（花多少、得到哪颗蛋、可能开出什么）再确认。
func (w *World) psBuyPetEgg(p *entity, d psPetEggDef) {
	if w.getEra(p) < d.MinEra {
		w.sysMsg(p, fmt.Sprintf("【版本门禁】「%s」%s！", d.Name, eraGateText(d.MinEra)), colorRed)
		return
	}
	w.psOffer(p, func([]int) psDealPlan { return w.planBuyPetEgg(p, d) })
}

func (w *World) planBuyPetEgg(p *entity, d psPetEggDef) psDealPlan {
	if w.getEra(p) < d.MinEra {
		return psDealFail(w, p, fmt.Sprintf("【版本门禁】「%s」%s！", d.Name, eraGateText(d.MinEra)))
	}
	if d.ReqTrans > 0 && (p.char.Trans < d.ReqTrans || p.char.Level < d.ReqLv) {
		return psDealFail(w, p, fmt.Sprintf("购买【%s】需要人物达到 %d转 Lv.%d 以上（当前 %d转 Lv.%d）！",
			d.Name, d.ReqTrans, d.ReqLv, p.char.Trans, p.char.Level))
	}
	def := w.game.Items[d.ItemID]
	if def == nil {
		return psDealFail(w, p, "该宠物蛋暂不可用。")
	}
	cost := psCost{Voucher: d.CostV, Items: 1}
	if msg := w.psPayProblem(p, cost, fmt.Sprintf("购买【%s】", d.Name)); msg != "" {
		return psDealFail(w, p, msg)
	}
	return psDealPlan{Deal: &psDeal{Key: "petegg", Title: fmt.Sprintf("【点券兑换】%s", d.Name), Ask: fmt.Sprintf("确定要买「%s」吗？", d.Name), Pay: cost,
		Get:   []string{d.Name + "×1（放进背包）"},
		Notes: w.petEggNotes(p, d),
		Exec: func() {
			it := w.newItem(def)
			if w.addItem(p.inv, it) < 0 {
				w.sysMsg(p, "道具栏已满，请先留出 1 格空位！", colorRed)
				return
			}
			fee := w.psPay(p, cost)
			w.sysMsg(p, fmt.Sprintf("【官方兑换成功】消耗 %d 点券 + %d 石币手续费，获得【%s】（余 %d 券）。双击打开，要空一格宠物栏。",
				d.CostV, fee, d.Name, w.getVouchers(p)), colorYellow)
		}}}
}

// petEggNotes 预览里写蛋会开出什么（随机、等机率）；魔兽之蛋写清楚现在开得出哪几只。
func (w *World) petEggNotes(p *entity, d psPetEggDef) []string {
	era := w.getEra(p)
	var can, later []string
	for _, pt := range d.Pets {
		if era >= pt.MinEra {
			can = append(can, pt.Name)
		} else if !eraBeyondCap(pt.MinEra) { // 超过封顶的不提
			later = append(later, fmt.Sprintf("%s(%s)", pt.Name, eraVer(pt.MinEra)))
		}
	}
	notes := []string{fmt.Sprintf("打开后等机率随机：%s", strings.Join(can, "、")), "Lv1，成长照官方随机；要空一格宠物栏才能开"}
	if len(later) > 0 {
		notes = append(notes, "还没开放："+strings.Join(later, "、"))
	}
	return notes
}

// ---------------- 打开蛋（背包双击） ----------------

// tryOpenPetEgg 双击点券宠物蛋：宠物栏满、纪元不够开不出任何一只时不消耗并说明；否则等机率随机一只，照官方规则生成。
func (w *World) tryOpenPetEgg(e *entity, slot int) bool {
	it := e.inv[slot]
	if it == nil {
		return false
	}
	d, ok := psPetEggByItem(it.ID)
	if !ok {
		return false
	}
	if !w.PrivateServer || w.game.Battle == nil {
		w.sysMsg(e, "什麽也没有发生。", colorWhite)
		return true
	}
	if e.pets.free() < 0 {
		w.sysMsg(e, fmt.Sprintf("【%s】宠物栏满了，请先空出 1 格再打开（蛋没有用掉）。", d.Name), colorRed)
		return true
	}
	era := w.eraStored(e) // 已经在背包里的蛋照旧能开（封顶前买的），按存档纪元算
	var pool []psEggPet
	for _, pt := range d.Pets {
		if era >= pt.MinEra {
			pool = append(pool, pt)
		}
	}
	if len(pool) == 0 {
		w.sysMsg(e, fmt.Sprintf("【%s】现在孵不出来（蛋没有用掉）。", d.Name), colorRed)
		return true
	}
	pick := pool[w.rnd.IntN(len(pool))]
	pet := w.createAuthenticPet(pick.EID, e.char.ID, false) // 严格纯官方随机（不偏极品）
	if pet == nil {
		w.sysMsg(e, "这颗蛋的宠物模板暂不可用（蛋没有用掉）。", colorRed)
		return true
	}
	w.useUp(e, slot)
	sl := w.addPet(e, pet)
	w.recordPokedex(e, pet)
	w.petsChanged(e)
	w.itemsChanged(e)
	w.sysMsg(e, fmt.Sprintf("【%s】蛋壳裂开了！孵出【%s】（Lv1，纯官方随机，第 %d 格）！",
		d.Name, pick.Name, sl+1), colorYellow)
	return true
}
