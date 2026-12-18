package world

import (
	"fmt"

	"sa/server/internal/data"
)

// 经验之壶（单机自加道具，24H 大厅初级军需官用 100 声望买，一个人只能有一件）：
//   - 存：只在人物已经满级（MaxLevel）时，把本来只会堆在 c.Exp 里没用的那份人物经验存进壶里（fight.go gainExp → expPotDeposit）。
//     存的是实际会加到人物身上的数（已乘过经验倍率、智慧果、庄园加成）。没满级不存；分身、宠物、模拟族人的经验不存；
//     壶要在道具栏里（不在寄放处）才存；存满（容量 = 1 级升到 MaxLevel 的总经验，由经验表算出）就不再存，多出的照旧堆在 c.Exp。
//   - 用：存满才能用；对自己或自己的任何一只宠物，把对方从目前等级往上升，需要多少扣多少，最多到等级上限，
//     壶里不够就全给；剩下的留着下次再用；归零时壶消失。用过一次以后不再存入。升级走原来逐级的路径，只是不给声望。
//   - 状态存在道具实例里：Item.Uses = 壶里的量，Item.Used > 0 = 已经用过（不再存入），Item.Memo = 背包里显示的说明。
//     旧存档没有这件道具，读进来不受影响。
const (
	expPotItemID = 29923 // 单机自加道具号段（29901-29903 新手装与礼包外壳、29920-29922 遇敌石）
	expPotName   = "经验之壶"
	expPotArg    = "EXPPOT"
	expPotBase   = 2463 // 借「哈恩的壶」的图（23010）做外壳
)

// registerExpPotDef 登记经验之壶的道具定义：Target=1（客户端弹出「选对象」窗口，选自己或宠物）、只能一件一格、
// 能放寄放处（poolable 要 CanPetMail）、丢在地上不消失。
func (w *World) registerExpPotDef() {
	base := w.game.Items[expPotBase]
	if base == nil || w.game.Items[expPotItemID] != nil {
		return
	}
	cp := *base
	cp.ID = expPotItemID
	cp.Name, cp.SecretName = expPotName, expPotName
	cp.Memo = "人物满级后多出的经验存进壶里。存满才能用，可对自己或宠物使用，用多少扣多少。"
	cp.UseFunc = "ITEM_ExpPot" // 只要不是空的，客户端就让它双击使用；实际处理在 ItemUse 一开头（tryUseExpPot）
	cp.Target = 1
	cp.Field = 2 // 只在地图上用
	cp.MaxPile = 1
	cp.Cost = 0
	cp.VanishDrop, cp.DropAtLogout = false, false
	cp.CanPetMail = true // 寄放处只收「能宠物邮寄」的
	cp.CanMergeFrom, cp.CanMergeTo = false, false
	cp.Ings = nil
	w.game.Items[expPotItemID] = &cp
}

func isExpPotItem(it *Item) bool { return it != nil && it.ID == expPotItemID }

// expPotCapacity 是壶的容量：人物从 1 级升到 MaxLevel 所需的经验总和（经验表算出来的，不写死）。
func (w *World) expPotCapacity() int {
	total := 0
	for lv := 1; lv < MaxLevel; lv++ {
		if n := w.game.Battle.NextLevelExp(lv); n > 0 {
			total += n
		}
	}
	return total
}

// expToLevel 是从 level 级、本级已有 exp 经验升到 maxLv 级还要多少经验（够不够都不扣）。
func (w *World) expToLevel(level, exp, maxLv int) int {
	need := 0
	for lv := level; lv < maxLv; lv++ {
		n := w.game.Battle.NextLevelExp(lv)
		if n < 0 {
			break
		}
		need += n
	}
	return max(0, need-exp)
}

// expPotPct 是 amount 占容量的百分比，向下取到小数一位（没满时绝不显示成 100.0%）。
func expPotPct(amount, capacity int) string {
	if capacity <= 0 || amount <= 0 {
		return "0.0%"
	}
	if amount*1000/capacity == 0 {
		return "不足0.1%"
	}
	return fmt.Sprintf("%.1f%%", float64(amount*1000/capacity)/10)
}

// expPotMemo 是背包里看到的说明：没存满 / 存满 / 用过之后剩多少。
func expPotMemo(stored, capacity int, opened bool) string {
	switch {
	case opened:
		return fmt.Sprintf("剩余 %s，可再对人物或宠物使用", expPotPct(stored, capacity))
	case stored >= capacity:
		return "已存满，可使用"
	}
	return fmt.Sprintf("已存 %s，存满才能使用", expPotPct(stored, capacity))
}

// newExpPotItem 产生一个空壶。
func (w *World) newExpPotItem() *Item {
	def := w.game.Items[expPotItemID]
	if def == nil {
		return nil
	}
	it := w.newItem(def)
	it.Arg = expPotArg
	it.Memo = expPotMemo(0, w.expPotCapacity(), false)
	return it
}

// hasExpPot：道具栏或寄放处里有没有经验之壶（不论存了多少、用了多少）。只能有一件就是看这个。
func (w *World) hasExpPot(p *entity) bool {
	for i := data.EquipSlots; i < data.ItemSlots; i++ {
		if isExpPotItem(p.inv[i]) {
			return true
		}
	}
	for _, it := range w.poolItems(p) {
		if isExpPotItem(it) {
			return true
		}
	}
	return false
}

// expPotDeposit 把 exp（已经是实际会加到人物身上的数）存进道具栏里没用过、没满的经验之壶，回传存进去多少；
// 没有壶 / 壶用过 / 壶满了回 0（呼叫的人照旧把经验堆在 c.Exp）。只在人物已满级时呼叫（gainExp）。
func (w *World) expPotDeposit(e *entity, exp int) int {
	if !w.PrivateServer || e == nil || e.isClone || exp <= 0 {
		return 0
	}
	capacity := w.expPotCapacity()
	for i := data.EquipSlots; i < data.ItemSlots; i++ {
		it := e.inv[i]
		if !isExpPotItem(it) || it.Used > 0 || it.Uses >= capacity {
			continue
		}
		put := min(exp, capacity-it.Uses)
		it.Uses += put
		it.Memo = expPotMemo(it.Uses, capacity, false)
		e.char.Items = e.inv.String()
		w.sendInventory(e)
		if it.Uses >= capacity {
			w.sysMsg(e, "【"+expPotName+"】已经存满，可以使用了！", colorYellow)
		}
		return put
	}
	return 0
}

// expAmount 把经验写成好读的数字。
func expAmount(n int) string {
	switch {
	case n >= 100000000:
		return fmt.Sprintf("%.2f亿", float64(n)/100000000)
	case n >= 10000:
		return fmt.Sprintf("%.1f万", float64(n)/10000)
	}
	return fmt.Sprint(n)
}

// tryUseExpPot 是 ItemUse 里经验之壶的处理（target：0 自己、1..PetSlots 第几只宠物）。不是壶回 false。
func (w *World) tryUseExpPot(e *entity, slot, target int) bool {
	it := e.inv[slot]
	if !isExpPotItem(it) {
		return false
	}
	capacity := w.expPotCapacity()
	if it.Used == 0 && it.Uses < capacity {
		w.sysMsg(e, fmt.Sprintf("【%s】目前只存了 %s，存满才能使用。", expPotName, expPotPct(it.Uses, capacity)), colorYellow)
		return true
	}
	var (
		name        string
		level, maxL int
		need        int
	)
	pet := (*Pet)(nil)
	switch {
	case target == 0:
		name, level, maxL = e.char.Name, e.char.Level, MaxLevel
		need = w.expToLevel(level, e.char.Exp, maxL)
	case target >= 1 && target <= PetSlots:
		if pet = e.pets.Pets[target-1]; pet == nil {
			return true
		}
		name, level, maxL = pet.displayName(), pet.Level, petMaxLevel(pet)
		need = w.expToLevel(level, pet.Exp, maxL)
	default:
		w.sysMsg(e, "【"+expPotName+"】只能对自己或自己的宠物使用。", colorYellow)
		return true
	}
	if level >= maxL || need <= 0 {
		w.sysMsg(e, fmt.Sprintf("【%s】%s 已经是最高等级了，用不了。", expPotName, name), colorYellow)
		return true
	}
	grant := min(it.Uses, need)
	ups := 0
	if pet != nil {
		ups = w.petGainExpFame(e, pet, grant, false)
	} else {
		ups = w.gainExpFame(e, grant, false)
	}
	now := e.char.Level
	if pet != nil {
		now = pet.Level
	}
	it.Uses -= grant
	it.Used = 1
	left := ""
	if it.Uses <= 0 {
		e.inv[slot] = nil
		left = "壶里的经验用完了，" + expPotName + "消失了"
	} else {
		it.Memo = expPotMemo(it.Uses, capacity, true)
		left = "壶里还剩 " + expPotPct(it.Uses, capacity)
	}
	if pet != nil {
		w.petsChanged(e)
	}
	w.itemsChanged(e)
	w.sysMsg(e, fmt.Sprintf("【%s】%s 从 Lv.%d 升到 Lv.%d（升了 %d 级，用掉 %s 经验），%s。",
		expPotName, name, level, now, ups, expAmount(grant), left), colorYellow)
	return true
}
