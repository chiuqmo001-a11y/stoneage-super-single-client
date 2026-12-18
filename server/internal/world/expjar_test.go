package world

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 经验之壶（expjar.go）：满级后存人物经验，存满才能对人或宠使用，用多少扣多少，用完消失；买一件、不能卖 / 交易 / 摆摊 / 丢。

// expPotWorld 开单机、登记经验之壶，进一个 level 级的角色，回传世界、角色 ID、客户端。
func expPotWorld(t *testing.T, name string, level int) (*World, int, *fakeClient) {
	t.Helper()
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.registerEncounterOnlyItems()
	c, cl := petOwner(t, w, db, name, level, 60)
	return w, int(c.ID), cl
}

// giveExpPot 在道具栏放一个壶（存量 stored，opened 为用过），回传格位。
func giveExpPot(t *testing.T, w *World, e *entity, stored int, opened bool) int {
	t.Helper()
	it := w.newExpPotItem()
	if it == nil {
		t.Fatal("经验之壶没登记")
	}
	it.Uses = stored
	if opened {
		it.Used = 1
	}
	it.Memo = expPotMemo(stored, w.expPotCapacity(), opened)
	slot := w.addItem(e.inv, it)
	if slot < 0 {
		t.Fatal("道具栏满了")
	}
	return slot
}

func TestExpPotDefAndCapacity(t *testing.T) {
	w, _, _ := expPotWorld(t, "potdef", 1)
	def := w.game.Items[expPotItemID]
	if def == nil || def.Name != expPotName || def.Target != 1 || def.MaxPile != 1 || def.UseFunc == "" || def.VanishDrop || !w.poolable(def) {
		t.Fatalf("道具定义不对：%+v", def)
	}
	want := 0
	for lv := 1; lv < MaxLevel; lv++ {
		want += w.game.Battle.NextLevelExp(lv)
	}
	if got := w.expPotCapacity(); got != want || got != 1224160000 {
		t.Errorf("容量 = %d，经验表求和 = %d（应为 1224160000）", got, want)
	}
	if !isQuestItem(expPotItemID) {
		t.Error("要带 flags 64，ASSA 自动清包才不会丢它")
	}
}

// 存入：没满级不存；满级存、存的数对；存满就停；用过不再存；不在道具栏（寄放处）不存；分身不存；宠物经验不存。
func TestExpPotDeposit(t *testing.T) {
	w, id, _ := expPotWorld(t, "potdep", 100)
	capacity := w.expPotCapacity()
	w.Do(func() {
		e := w.players[id]
		slot := giveExpPot(t, w, e, 0, false)
		pot := func() *Item { return e.inv[slot] }

		// 没满级：一点都不存，练级速度不变（经验照旧加在 c.Exp、该升就升）
		next := w.game.Battle.NextLevelExp(100)
		w.gainExp(e, next+123)
		if pot().Uses != 0 || e.char.Level != 101 || e.char.Exp != 123 {
			t.Fatalf("没满级不该存：壶 %d、Lv%d、Exp%d", pot().Uses, e.char.Level, e.char.Exp)
		}
		// 升到 139、一次吃进跨过满级的大额：跨级那一次还没满级，剩余照旧堆在 c.Exp（壶不存）
		e.char.Level, e.char.Exp = MaxLevel-1, 0
		w.gainExp(e, w.game.Battle.NextLevelExp(MaxLevel-1)+777)
		if e.char.Level != MaxLevel || pot().Uses != 0 || e.char.Exp != 777 {
			t.Fatalf("升到满级那一次不存：Lv%d 壶 %d Exp%d", e.char.Level, pot().Uses, e.char.Exp)
		}

		// 已满级：整份存进壶，c.Exp 不再长；存的数 = 传进来的数（已乘过倍率的最终值）
		e.char.Exp = 0
		if ups := w.gainExp(e, 5000); ups != 0 || pot().Uses != 5000 || e.char.Exp != 0 || e.char.Level != MaxLevel {
			t.Fatalf("满级应存 5000：壶 %d Exp%d 升 %d", pot().Uses, e.char.Exp, ups)
		}
		if !strings.Contains(pot().Memo, "已存") || !strings.Contains(pot().Memo, "不足0.1%") {
			t.Errorf("说明要显示存量：%q", pot().Memo)
		}

		// 分身：不存（本体的背包拷贝里也有壶），经验照旧堆在分身自己的 c.Exp
		e.isClone = true
		w.gainExp(e, 999)
		e.isClone = false
		if pot().Uses != 5000 || e.char.Exp != 999 {
			t.Errorf("分身不该存：壶 %d Exp%d", pot().Uses, e.char.Exp)
		}
		e.char.Exp = 0

		// 存满就停：多出的照现在的方式堆在 c.Exp
		pot().Uses = capacity - 100
		w.gainExp(e, 1000)
		if pot().Uses != capacity || e.char.Exp != 900 || pot().Memo != "已存满，可使用" {
			t.Errorf("存满：壶 %d（容量 %d）Exp%d 说明 %q", pot().Uses, capacity, e.char.Exp, pot().Memo)
		}
		w.gainExp(e, 50)
		if pot().Uses != capacity || e.char.Exp != 950 {
			t.Errorf("满了不再存：壶 %d Exp%d", pot().Uses, e.char.Exp)
		}

		// 用过的壶不再存
		pot().Uses, pot().Used = 1000, 1
		e.char.Exp = 0
		w.gainExp(e, 300)
		if pot().Uses != 1000 || e.char.Exp != 300 {
			t.Errorf("用过一次就不再存：壶 %d Exp%d", pot().Uses, e.char.Exp)
		}

		// 放在寄放处（不在道具栏）：不存
		setPoolItems(w, e, []*Item{pot()})
		e.inv[slot] = nil
		w.gainExp(e, 300)
		if w.poolItems(e)[0].Uses != 1000 {
			t.Errorf("寄放处里的壶不该存")
		}
	})
}

// 宠物的经验（petGainExp）不会存进壶。
func TestExpPotIgnoresPetExp(t *testing.T) {
	w, id, _ := expPotWorld(t, "potpetexp", MaxLevel)
	slot := givePet(t, w, id, petEnemy(t, w.game, 1), 20)
	w.Do(func() {
		e := w.players[id]
		ps := giveExpPot(t, w, e, 0, false)
		w.petGainExp(e, e.pets.Pets[slot], 100000)
		if e.inv[ps].Uses != 0 {
			t.Errorf("宠物经验不存：壶 %d", e.inv[ps].Uses)
		}
	})
}

// 没存满不能用：提示存了多少（百分比），不消耗、不升级。
func TestExpPotNotFullCannotUse(t *testing.T) {
	w, id, cl := expPotWorld(t, "potnotfull", 1)
	w.Do(func() {
		e := w.players[id]
		slot := giveExpPot(t, w, e, w.expPotCapacity()/4, false)
		cl.take()
		w.tryUseExpPot(e, slot, 0)
		if e.inv[slot] == nil || e.inv[slot].Uses != w.expPotCapacity()/4 || e.char.Level != 1 || e.char.Exp != 0 {
			t.Fatal("没存满不该消耗 / 升级")
		}
		if txt := chatTexts(cl); !strings.Contains(txt, "25.0%") || !strings.Contains(txt, "存满才能使用") {
			t.Errorf("要提示存了 25.0%%：%q", txt)
		}
	})
}

// 对人物使用：从 1 级升到 140 正好用掉全部（壶消失）；能力点照给、不给声望；
// 量不够升满：全给、剩下 0 就消失；够有剩：剩下的留着。
func TestExpPotUseOnPlayer(t *testing.T) {
	w, id, _ := expPotWorld(t, "potuseme", 1)
	capacity := w.expPotCapacity()
	w.Do(func() {
		e := w.players[id]
		fame, mom := e.char.Fame, e.fmc.Momentum
		slot := giveExpPot(t, w, e, capacity, false)
		w.tryUseExpPot(e, slot, 0)
		if e.char.Level != MaxLevel || e.char.Exp != 0 || e.inv[slot] != nil {
			t.Fatalf("1→140 应正好用完：Lv%d Exp%d 壶 %v", e.char.Level, e.char.Exp, e.inv[slot])
		}
		if e.char.Points != (MaxLevel-1)*w.Rules.LevelUpPoints {
			t.Errorf("升级的能力点照给：%d", e.char.Points)
		}
		if e.char.Fame != fame || e.fmc.Momentum != mom {
			t.Errorf("用壶升级不给声望：%d → %d", fame, e.char.Fame)
		}
		// 对照：正常 gainExp 升级给声望
		e.char.Level, e.char.Exp = 1, 0
		w.gainExp(e, capacity)
		if e.char.Fame <= fame {
			t.Error("对照组：正常升级应该给声望")
		}
		// 转生后 1 级、本级已有一点经验：量不够就全给
		e.char.Level, e.char.Exp, e.char.Points = 1, 10, 0
		stored := 3*w.game.Battle.NextLevelExp(1) + 555
		wantLv, wantExp := 1, 10+stored
		for wantExp >= w.game.Battle.NextLevelExp(wantLv) {
			wantExp -= w.game.Battle.NextLevelExp(wantLv)
			wantLv++
		}
		slot = giveExpPot(t, w, e, stored, true)
		w.tryUseExpPot(e, slot, 0)
		if e.char.Level != wantLv || e.char.Exp != wantExp || e.inv[slot] != nil || e.char.Points != (wantLv-1)*w.Rules.LevelUpPoints || wantLv >= MaxLevel {
			t.Errorf("量不够升满应全给：Lv%d（应 %d）Exp%d（应 %d）壶 %v 点 %d", e.char.Level, wantLv, e.char.Exp, wantExp, e.inv[slot], e.char.Points)
		}
		// 100 级用：需要多少扣多少，壶里还剩，说明改成剩余
		e.char.Level, e.char.Exp = 100, 0
		need := w.expToLevel(100, 0, MaxLevel)
		slot = giveExpPot(t, w, e, capacity, false)
		w.tryUseExpPot(e, slot, 0)
		if e.char.Level != MaxLevel || e.inv[slot] == nil || e.inv[slot].Uses != capacity-need || e.inv[slot].Used == 0 {
			t.Fatalf("按需扣：壶应剩 %d，实际 %+v", capacity-need, e.inv[slot])
		}
		if m := e.inv[slot].Memo; !strings.Contains(m, "剩余") {
			t.Errorf("用过后说明显示剩余量：%q", m)
		}
		// 满级的人物再用：用不了、不消耗
		before := e.inv[slot].Uses
		w.tryUseExpPot(e, slot, 0)
		if e.inv[slot] == nil || e.inv[slot].Uses != before {
			t.Error("满级目标不该消耗")
		}
		// 用过的壶：满级后多出来的经验不再存
		w.gainExp(e, 4321)
		if e.inv[slot].Uses != before {
			t.Error("用过的壶不再存")
		}
	})
}

// 对宠物使用：逐级走官方升级（成长、忠诚度照 petLevelUp），不给声望 / 饲育声望；留下的量可再对别的宠物用；LimitLevel 的只升到限。
func TestExpPotUseOnPet(t *testing.T) {
	w, id, cl := expPotWorld(t, "potusepet", MaxLevel)
	s0 := givePet(t, w, id, petEnemy(t, w.game, 1), 1)
	s1 := givePet(t, w, id, petEnemy(t, w.game, 1), 1)
	s2 := givePet(t, w, id, petEnemy(t, w.game, 1), 1)
	capacity := w.expPotCapacity()
	w.Do(func() {
		e := w.players[id]
		fame, mom := e.char.Fame, e.fmc.Momentum
		p0 := e.pets.Pets[s0]
		p0.Exp = 0
		hp0, ai0 := p0.Vital, p0.VariableAI
		slot := giveExpPot(t, w, e, capacity+5000, true) // 用过的壶，量比容量多一点
		cl.take()
		w.tryUseExpPot(e, slot, s0+1)
		if p0.Level != MaxLevel || p0.Exp != 0 {
			t.Fatalf("宠物应升到 %d：Lv%d Exp%d", MaxLevel, p0.Level, p0.Exp)
		}
		if p0.Vital <= hp0 || p0.VariableAI == ai0 {
			t.Errorf("逐级升级要长成长、忠诚度：体 %d→%d AI %d→%d", hp0, p0.Vital, ai0, p0.VariableAI)
		}
		if e.char.Fame != fame || e.fmc.Momentum != mom {
			t.Errorf("用壶升宠物不给声望：%d → %d", fame, e.char.Fame)
		}
		if e.inv[slot] == nil || e.inv[slot].Uses != 5000 {
			t.Fatalf("剩下 5000 留着：%+v", e.inv[slot])
		}
		if _, ok := find[*proto.Pets](cl.take()); !ok {
			t.Error("要重送宠物栏")
		}
		// 再对另一只用，量不够升满（宠物 Lv1）：全给，壶消失
		p1 := e.pets.Pets[s1]
		p1.Exp = 0
		w.tryUseExpPot(e, slot, s1+1)
		next := w.game.Battle.NextLevelExp
		lv, left := 1, 5000
		for left >= next(lv) {
			left -= next(lv)
			lv++
		}
		if p1.Level != lv || p1.Exp != left || e.inv[slot] != nil {
			t.Errorf("量不够应全给：Lv%d（应 %d）Exp%d（应 %d）壶 %v", p1.Level, lv, p1.Exp, left, e.inv[slot])
		}
		// 有等级上限的宠物（玛蕾菲雅 79 级之类）：只吃到上限所需，剩下的留在壶里
		p2 := e.pets.Pets[s2]
		p2.LimitLevel, p2.Exp = 10, 0
		slot = giveExpPot(t, w, e, 99999999, true)
		w.tryUseExpPot(e, slot, s2+1)
		need := w.expToLevel(1, 0, 10)
		if p2.Level != 10 || e.inv[slot] == nil || e.inv[slot].Uses != 99999999-need {
			t.Errorf("上限 10 级：Lv%d 壶 %+v（应剩 %d）", p2.Level, e.inv[slot], 99999999-need)
		}
		// 已经到上限的宠物：用不了、不消耗
		before := e.inv[slot].Uses
		w.tryUseExpPot(e, slot, s2+1)
		if e.inv[slot].Uses != before {
			t.Error("到上限的宠物不该消耗")
		}
		// 空栏位、队友格：不消耗
		w.tryUseExpPot(e, slot, 5)
		w.tryUseExpPot(e, slot, 6)
		if e.inv[slot].Uses != before {
			t.Error("没有宠物 / 队友格不该消耗")
		}
	})
}

// 对照：同样一笔经验，正常 petGainExp 升级会给声望；用壶不给（上一个测试已断言没给）。
func TestPetGainExpStillGivesFame(t *testing.T) {
	w, id, _ := expPotWorld(t, "potpetfame", 10)
	slot := givePet(t, w, id, petEnemy(t, w.game, 1), 110)
	w.Do(func() {
		e := w.players[id]
		fame := e.char.Fame
		w.petGainExp(e, e.pets.Pets[slot], w.game.Battle.NextLevelExp(110)+1)
		if e.char.Fame <= fame {
			t.Error("正常宠物升级应该给声望（没被改坏）")
		}
	})
}

// 初级军需官：声望 100 买到、一个人只能有一件（道具栏、寄放处都算）、声望不够 / 道具栏满买不到；任务行商的清单里不再有壶。
func TestExpPotMerchant(t *testing.T) {
	w, id, cl := expPotWorld(t, "potbuy", 10)
	// 任务行商（七位）的清单里一件壶都没有
	for _, m := range psQuestMerchants {
		for _, of := range m.Offers {
			for _, it := range of.Items {
				if it == expPotItemID {
					t.Errorf("任务行商 %s 不该再卖经验之壶（已搬到初级军需官）", m.Name)
				}
			}
		}
	}
	// 初级军需官的清单：有且只有一页「经验之壶」一行，100 声望、不收石币、一人一件（个数窗最多 1）
	basic := psFindNPC(w, "PSBasicShop") // 自己里面有 w.Do，不能放进别的 w.Do 里
	w.Do(func() {
		secs := w.basicShopSecs(w.players[id], basic)
		found := 0
		for _, sec := range secs {
			for _, r := range sec.rows {
				if r.itemID != expPotItemID {
					continue
				}
				found++
				if len(sec.rows) != 1 || r.fame != 100 || r.price != 0 || r.cur != "" || r.max != 1 || r.name != expPotName {
					t.Errorf("经验之壶应单独一页一行、100 声望、不收石币、最多买 1 个：%+v", r)
				}
				width := 0
				for _, c := range r.name {
					width++
					if c > 0x7f {
						width++
					}
				}
				if width > 34 {
					t.Errorf("菜单名过长（超过 17 个全角字）：%q", r.name)
				}
				if !strings.Contains(r.info, "存") || strings.Contains(r.info, "任务行商") {
					t.Errorf("说明用道具本身的说明：%q", r.info)
				}
			}
		}
		if found != 1 {
			t.Fatalf("初级军需官清单里应有 1 行经验之壶，实际 %d", found)
		}
	})
	count := func(e *entity) int {
		n := 0
		for i := data.EquipSlots; i < data.ItemSlots; i++ {
			if isExpPotItem(e.inv[i]) {
				n++
			}
		}
		return n
	}
	w.Do(func() {
		e := w.players[id]
		w.earnFame(e, 99*100) // 99 声望：不够
		w.handleExpPotBuy(e, 1)
		if count(e) != 0 {
			t.Fatal("声望不够不该买到")
		}
		w.earnFame(e, 300*100)
		fame := e.char.Fame
		w.handleExpPotBuy(e, 1)
		if count(e) != 1 || e.char.Fame != fame-100*100 {
			t.Fatalf("应买到 1 个、扣 100 声望：%d 个，声望 %d → %d", count(e), fame, e.char.Fame)
		}
		var pot *Item
		for _, it := range e.inv {
			if isExpPotItem(it) {
				pot = it
			}
		}
		if pot.Uses != 0 || pot.Used != 0 || pot.Arg != expPotArg || !strings.Contains(pot.Memo, "已存 0.0%") {
			t.Errorf("买到的是空壶：%+v", pot)
		}
		// 再买一次被拒、不扣声望
		fame = e.char.Fame
		cl.take()
		w.handleExpPotBuy(e, 1)
		if count(e) != 1 || e.char.Fame != fame || !strings.Contains(chatTexts(cl), "只能有一件") {
			t.Errorf("第二次要被拒并说明：%d 个 声望 %d→%d %q", count(e), fame, e.char.Fame, chatTexts(cl))
		}
		// 放进寄放处也算有（不论存了多少、用了多少）
		for i := range e.inv {
			if isExpPotItem(e.inv[i]) {
				e.inv[i].Used = 1
				setPoolItems(w, e, []*Item{e.inv[i]})
				e.inv[i] = nil
			}
		}
		w.handleExpPotBuy(e, 1)
		if count(e) != 0 || e.char.Fame != fame {
			t.Error("寄放处里有一件时不能再买")
		}
		// 取回之后一样只有一件
		if !w.drawItem(e, 0) || count(e) != 1 {
			t.Error("寄放处里的壶要能取回")
		}
	})
}

// 保护：不能卖店、交易、摆摊、丢弃、被偷；ASSA 的任务道具旗标（flags 64）。
func TestExpPotProtected(t *testing.T) {
	w, id, cl := expPotWorld(t, "potprot", 10)
	_, ok := w.game.Items[expPotItemID]
	if !ok {
		t.Fatal("没登记")
	}
	w.Do(func() {
		e := w.players[id]
		slot := giveExpPot(t, w, e, 12345, false)
		if x := invItem(slot, e.inv[slot], w.game.Items[expPotItemID]); x.Flags&itemFlagQuest == 0 || x.Target != 1 || !x.Usable || !strings.Contains(x.Memo, "已存") {
			t.Errorf("背包里要带任务旗标、选对象、能双击、说明显示存量：%+v", x)
		}
		// 卖店
		if w.shopSell(e, nil, strconv.Itoa(slot)) || e.inv[slot] == nil {
			t.Error("不能卖店")
		}
		// 交易
		if w.tradePut(&tradeSide{e: e}, &tradeSide{e: e}, "item", slot, 0) {
			t.Error("不能交易")
		}
		// 摆摊
		w.vendorSet(e, "测试", []int{0}, []int{slot}, []int{100})
		if e.stall != nil {
			t.Error("不能摆摊")
		}
		// 丢弃
		w.dropItem(e, slot)
		if e.inv[slot] == nil || e.inv[slot].Uses != 12345 {
			t.Error("不能丢")
		}
		if !strings.Contains(chatTexts(cl), "不能丢弃") {
			t.Error("要说明不能丢")
		}
		// 偷窃：道具栏只有壶时什么也偷不到
		for i := data.EquipSlots; i < data.ItemSlots; i++ {
			if i != slot {
				e.inv[i] = nil
			}
		}
		w.stolen(e, "item")
		if e.inv[slot] == nil {
			t.Error("偷不走")
		}
	})
}

// 寄放处能放：存量、用过的标记都跟着道具走；存档重读（序列化）后还在。
func TestExpPotPersistence(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.registerEncounterOnlyItems()
	c, cl := petOwner(t, w, db, "potsave", MaxLevel, 60)
	id := int(c.ID)
	var slot int
	w.Do(func() {
		e := w.players[id]
		slot = giveExpPot(t, w, e, 0, false)
		w.gainExp(e, 123456789)
		if e.inv[slot].Uses != 123456789 {
			t.Fatalf("存入失败：%d", e.inv[slot].Uses)
		}
		// 寄放处：能放、取回后存量还在
		n := &entity{npc: &data.NPC{Arg: ""}}
		if !w.poolItem(e, n, slot) || e.inv[slot] != nil {
			t.Fatal("经验之壶要能放进寄放处")
		}
		if !w.drawItem(e, 0) || e.inv[slot] == nil || e.inv[slot].Uses != 123456789 {
			t.Fatal("取回后存量要还在")
		}
		e.inv[slot].Used = 1
		e.inv[slot].Memo = expPotMemo(e.inv[slot].Uses, w.expPotCapacity(), true)
		e.char.Items = e.inv.String()
	})
	w.Leave(id, cl)
	flushSaves(w)
	saved, err := db.GetCharacter(context.Background(), c.AccountID, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	inv := parseInventory(saved.Items)
	pot := inv[slot]
	if pot == nil || pot.ID != expPotItemID || pot.Uses != 123456789 || pot.Used != 1 || pot.Arg != expPotArg || !strings.Contains(pot.Memo, "剩余") {
		t.Fatalf("重读后壶应还在、存量与已用标记不变：%+v", pot)
	}
	// 重读后继续用
	cl2 := &fakeClient{}
	w.Enter(saved, cl2)
	w.Do(func() {
		e := w.players[id]
		e.char.Level, e.char.Exp = 100, 0
		w.tryUseExpPot(e, slot, 0)
		if e.char.Level <= 100 || e.inv[slot] != nil { // 123456789 不够升满，全给，壶用完消失
			t.Errorf("重读后应能继续用：Lv%d 壶 %v", e.char.Level, e.inv[slot])
		}
	})
}

// 旧存档（背包里没有壶）读进来不出错，gainExp 满级照旧堆在 c.Exp。
func TestExpPotAbsentIsHarmless(t *testing.T) {
	w, id, _ := expPotWorld(t, "potnone", MaxLevel)
	w.Do(func() {
		e := w.players[id]
		w.gainExp(e, 1000)
		if e.char.Exp != 1000 {
			t.Errorf("没有壶时满级经验照旧堆在 c.Exp：%d", e.char.Exp)
		}
	})
}
