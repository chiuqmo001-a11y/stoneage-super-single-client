package world

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"sa/server/internal/data"
	"sa/server/internal/proto"
	"sa/server/internal/store"
)

// 「只能对宠物用」（isPetOnlyItem，挑对象清单只列宠物）只落在这类道具上：
// 按使用函数：溜宠、宠技罐头、灵石项链、宠物魔术笔，和只写了「忠」的回复品（忠诚之心、叛逆之心……）；
// 人物也用得上的（回血回气的肉、汤、魅力、变身镜、经验之壶……）与战斗专用的一个都不能算；协议（InvItem）不加任何标记。
func TestPetOnlyItems(t *testing.T) {
	if psSeqUseItem != 9464 || psSeqUseMagic != 9465 {
		t.Fatal("窗口编号要和客户端 shop.ts 的 USE_PICK_SEQ 一致（右键关窗靠它）")
	}
	_, _, g := setup(t)
	petOnly := map[string]bool{"ITEM_petFollow": true, "ITEM_useSkillCanned": true, "ITEM_useOtherEditBase": true, "ITEM_changePetOwner": true}
	counts := map[string]int{}
	for id, def := range g.Items {
		if invItem(0, &Item{ID: id}, def).Flags&^(1|2|4|8|16|32|64|128) != 0 {
			t.Errorf("%d %s：道具栏的 flags 不该多出新的位（只能对宠物用不靠协议标记）", id, def.Name)
		}
		if !isPetOnlyItem(def) {
			continue
		}
		counts[def.UseFunc]++
		if def.Target%100 != 1 || def.Type != data.ItemOther && def.Type != data.ItemDish {
			t.Errorf("%d %s：只能对宠物用的道具，对象应是「自己或宠物」（Target%%100 == 1），种类是一般 / 料理：target=%d type=%d", id, def.Name, def.Target, def.Type)
		}
		switch {
		case petOnly[def.UseFunc]:
		case def.UseFunc == "ITEM_useRecovery":
			if !strings.Contains(def.Argument, "忠") {
				t.Errorf("%d %s：回复品只有写了「忠」的才算只能对宠物用：%q", id, def.Name, def.Argument)
			}
			for _, k := range []string{"体", "气", "魅", "全", "解猪"} {
				if strings.Contains(def.Argument, k) {
					t.Errorf("%d %s：人物也用得上的（参数 %q 有「%s」）不能算", id, def.Name, def.Argument, k)
				}
			}
		default:
			t.Errorf("%d %s：%s 不是只能对宠物用的使用函数", id, def.Name, def.UseFunc)
		}
	}
	t.Logf("只能对宠物用的：%v", counts)

	for _, id := range []int{19011, 19012, 19013, 19014, 19537, 19624, 21581, // 宠物项圈、项链：溜宠
		20176, 1625, 1624, 1598, 1790, 2566, // 忠诚之心、叛逆之心、安抚之素、忠诚罐头、宠物的最爱
		1751, 18887, // 宠技罐头、魔法书
		19629, 19687, // 灵石项链
		20624, // 宠物魔术笔
	} {
		if def := g.Items[id]; def == nil {
			t.Errorf("资料里没有道具 %d", id)
		} else if !isPetOnlyItem(def) {
			t.Errorf("%d %s 应该是只能对宠物用的", id, def.Name)
		}
	}
	for _, id := range []int{1234, 1237, 1240, 12505, 12510, // 肉、气力肉、肉汤（人物与宠物都能吃）
		1233,               // 迷人香菇（魅力）
		1297, 19689, 32777, // 变身镜、变身衣（对自己用是变回来）
		29923,                   // 经验之壶（人物或宠物）
		1530, 2278, 12595, 2702, // 复活药、战斗专用的
		1546, // 白药粉（ITEM_useFusionEditBase：服务端没做，不动）
	} {
		if def := g.Items[id]; def == nil {
			t.Errorf("资料里没有道具 %d", id)
		} else if isPetOnlyItem(def) {
			t.Errorf("%d %s 人物也用得上（或不是地图上对宠物用的），不该算", id, def.Name)
		}
	}
	for _, f := range []string{"ITEM_petFollow", "ITEM_useSkillCanned", "ITEM_useOtherEditBase", "ITEM_changePetOwner", "ITEM_useRecovery"} {
		if counts[f] == 0 {
			t.Errorf("%s 一件都没算", f)
		}
	}
	if counts["ITEM_petFollow"] != 7 {
		t.Errorf("溜宠的道具应是 7 件（宠物项圈 4、蒂亚特耳饰、两条项链）：%d", counts["ITEM_petFollow"])
	}
}

// ---------------- 清单 ----------------

type petPickEnv struct {
	w     *World
	cl    *fakeClient
	id    int
	inv   int // 项链所在格
	mm    int // 玛蕾菲雅（Lv10）的格位
	old   int // 100 级的宠物
	rider int // 骑着的宠物
}

func petPickSetup(t *testing.T, name string) *petPickEnv {
	t.Helper()
	w, db, g := setup(t)
	if g.Items[19624] == nil {
		t.Skip("没有项链 19624")
	}
	h := data.Hometowns[0]
	c := newChar(t, db, name, h.Floor, h.X, h.Y)
	cl := &fakeClient{}
	w.Enter(c, cl)
	e := &petPickEnv{w: w, cl: cl, id: int(c.ID)}
	mm, old, rider := enemyPet(t, w, 1479, 10, c.ID), enemyPet(t, w, 1479, 100, c.ID), enemyPet(t, w, 1479, 20, c.ID) // enemyPet 自己 w.Do，不能放进 w.Do 里
	w.Do(func() {
		p := w.players[e.id]
		for i := range p.pets.Pets { // 清掉新手宠物，宠物栏自己排
			p.pets.Pets[i] = nil
		}
		p.pets.Battle, p.pets.Ride, p.pets.Standby = -1, -1, 0
		e.mm, e.old, e.rider = w.addPet(p, mm), w.addPet(p, old), w.addPet(p, rider)
		p.pets.Ride = e.rider
	})
	giveItem(w, e.id, 19624)
	e.inv = e.invSlot(19624)
	cl.take()
	return e
}

func (e *petPickEnv) invSlot(itemID int) int {
	slot := -1
	e.w.Do(func() {
		p := e.w.players[e.id]
		for i := data.EquipSlots; i < data.ItemSlots; i++ {
			if p.inv[i] != nil && p.inv[i].ID == itemID {
				slot = i
			}
		}
	})
	return slot
}

// ask 双击：客户端对「只能对宠物用」的道具送 ItemUse(格位, -1)，回传这次收到的清单（没有就是 nil）。
func (e *petPickEnv) ask(slot int) *proto.ShopWindow {
	e.w.ItemUse(e.id, slot, itemTargetAskPick)
	e.w.Do(func() {})
	sw, _ := find[*proto.ShopWindow](e.cl.take())
	return sw
}

// click 点清单的第 row 行（从 1 起），回传聊天栏收到的话。
func (e *petPickEnv) click(row int) []string {
	var seq int
	e.w.Do(func() {
		if win := e.w.players[e.id].window; win != nil {
			seq = win.seq
		}
	})
	e.w.NpcWindowReply(e.id, 0, seq, 0, fmt.Sprintf("%d|1", row))
	e.w.Do(func() {})
	var out []string
	for _, m := range e.cl.take() {
		if c, ok := m.(*proto.ChatMsg); ok {
			out = append(out, c.Text)
		}
	}
	return out
}

func TestPetItemPickWindow(t *testing.T) {
	e := petPickSetup(t, "pick_a")
	w := e.w
	sw := e.ask(e.inv)
	if sw == nil {
		t.Fatal("双击项链应开挑宠物的清单")
	}
	if sw.Seq != psSeqUseItem || !sw.Plain || sw.ID != 0 || !sw.SellOnly || sw.Mode != "buy" {
		t.Errorf("应是原版道具店样式、只有「离开」的随身清单：%+v", sw)
	}
	if sw.Title != "玛蕾菲雅喜欢的项链" || sw.Main != "要给哪一只宠物用？" {
		t.Errorf("标题是项链的正式叫法、页头一行问话：%q %q", sw.Title, sw.Main)
	}
	if len(sw.Purse) != 0 || len(sw.Sections) != 0 {
		t.Errorf("不放余额、不分页：%+v %+v", sw.Purse, sw.Sections)
	}
	if len(sw.Items) != 3 {
		t.Fatalf("宠物栏三只就三行（不列人物、队友）：%+v", sw.Items)
	}
	names := []string{"#%d 玛蕾菲雅 Lv10", "#%d 玛蕾菲雅 Lv100", "#%d 玛蕾菲雅 Lv20"}
	slots := []int{e.mm, e.old, e.rider}
	for i, it := range sw.Items {
		if it.Name != fmt.Sprintf(names[i], slots[i]+1) {
			t.Errorf("第 %d 行名称：%q", i+1, it.Name)
		}
		if !it.NoPrice || it.Act != psActDeal || len(it.Costs) != 0 || it.Image != 0 {
			t.Errorf("第 %d 行：没有价钱、没有图、点一下就办：%+v", i+1, it)
		}
	}
	if it := sw.Items[0]; it.Sealed || it.State != "" || !strings.Contains(it.Info, "第 1 格") {
		t.Errorf("玛蕾菲雅 Lv10 可以带：%+v", it)
	}
	if it := sw.Items[1]; !it.Sealed || it.State != "等级太高" || !strings.Contains(it.Info, "80 级") || !strings.Contains(it.Info, "100 级") {
		t.Errorf("Lv100 超过项链的 80 级：灰字、说明区写原因：%+v", it)
	}
	if it := sw.Items[2]; !it.Sealed || it.State != "骑乘中" || !strings.Contains(it.Info, "下骑") {
		t.Errorf("骑着的灰字、说明区写原因：%+v", it)
	}

	// 点玛蕾菲雅：放到地上跟着走，项链不用掉，窗口不再开
	if say := e.click(1); len(say) != 0 {
		t.Errorf("成功不该有话：%v", say)
	}
	var o *entity
	w.Do(func() {
		p := w.players[e.id]
		o = w.followPetOf(p)
		if o == nil || p.pets.Pets[e.mm] != nil || p.inv[e.inv] == nil || p.window != nil {
			t.Fatalf("应放出跟着走、离开宠物栏、项链不用掉、窗口关了：%v %v %v %v", o, p.pets.Pets[e.mm], p.inv[e.inv], p.window)
		}
	})

	// 再双击：已经有一只放在外面，每一行都灰字写原因
	sw = e.ask(e.inv)
	if sw == nil || len(sw.Items) != 2 {
		t.Fatalf("宠物栏剩两只：%+v", sw)
	}
	for _, it := range sw.Items {
		if !it.Sealed || it.State != "已放出" || !strings.Contains(it.Info, "收回") {
			t.Errorf("已经放出一只时全部灰字：%+v", it)
		}
	}
	// 右键点她收回（PickUp 面前那一格，同 TestPetFollow）
	dir := 0
	w.Do(func() { dir = w.players[e.id].dir })
	w.PickUp(e.id, dir)
	w.Do(func() {
		if w.followPetOf(w.players[e.id]) != nil || w.players[e.id].pets.Pets[e.mm] == nil {
			t.Error("右键应收回到原来的格")
		}
	})
	w.Do(func() { w.players[e.id].window = nil })

	// 家族守护兽：灰字
	w.Do(func() { w.players[e.id].pets.Pets[e.old].Level = 30; w.players[e.id].pets.Pets[e.old].Guard = true })
	e.cl.take()
	sw = e.ask(e.inv)
	if sw == nil || sw.Items[1].State != "守护兽" || !sw.Items[1].Sealed {
		t.Errorf("家族守护兽灰字：%+v", sw)
	}
}

// 没有宠物：不开空清单，聊天栏说一句。
func TestPetItemPickNoPet(t *testing.T) {
	e := petPickSetup(t, "pick_b")
	e.w.Do(func() {
		p := e.w.players[e.id]
		for i := range p.pets.Pets {
			p.pets.Pets[i] = nil
		}
		p.pets.Ride = -1
	})
	e.w.ItemUse(e.id, e.inv, itemTargetAskPick)
	e.w.Do(func() {})
	msgs := e.cl.take()
	if _, ok := find[*proto.ShopWindow](msgs); ok {
		t.Error("没有宠物不该开清单")
	}
	if m, ok := find[*proto.ChatMsg](msgs); !ok || m.Text != "身上没有宠物" {
		t.Errorf("聊天栏应说「身上没有宠物」：%+v", m)
	}
	e.w.Do(func() {
		if e.w.players[e.id].window != nil {
			t.Error("不该留着窗口")
		}
	})
}

// 请求清单只对「要选对象」的道具有效：对象是「自己」的、战斗专用的、空格都不开窗口，也不会被用掉；
// 绕过窗口的回传：行号不对、清单开了之后那一格换了道具，都不办。
func TestPetItemPickOnlyForPickItems(t *testing.T) {
	e := petPickSetup(t, "pick_c")
	g := e.w.game
	var selfItem, battleItem int
	for id, def := range g.Items {
		if def.UseFunc != "" && (def.Type == data.ItemOther || def.Type == data.ItemDish) {
			if def.Target%100 == 0 && def.Field != 1 && selfItem == 0 {
				selfItem = id
			}
			if def.Target%100 == 1 && def.Field == 1 && battleItem == 0 {
				battleItem = id
			}
		}
	}
	if selfItem == 0 || battleItem == 0 {
		t.Skip("找不到对自己用的 / 战斗专用的道具")
	}
	giveItem(e.w, e.id, selfItem)
	giveItem(e.w, e.id, battleItem)
	selfSlot, battleSlot := e.invSlot(selfItem), e.invSlot(battleItem)
	e.cl.take()
	for name, slot := range map[string]int{"对自己用的": selfSlot, "战斗专用的": battleSlot, "空格": e.inv + 7} {
		if sw := e.ask(slot); sw != nil {
			t.Errorf("%s不该开挑对象的清单：%+v", name, sw)
		}
	}
	e.w.Do(func() {
		if e.w.players[e.id].inv[selfSlot] == nil || e.w.players[e.id].inv[battleSlot] == nil {
			t.Error("请求清单不该把道具用掉")
		}
	})
	if sw := e.ask(e.inv); sw == nil {
		t.Fatal("项链应开清单")
	}
	e.w.Do(func() { e.w.players[e.id].inv[e.inv].ID = selfItem })
	if say := e.click(1); len(say) != 0 {
		t.Errorf("那一格的道具变了不该办：%v", say)
	}
	e.w.Do(func() {
		if e.w.followPetOf(e.w.players[e.id]) != nil {
			t.Error("不该放出宠物")
		}
	})
}

// 肉（人物、宠物、队友都能吃）：清单列人物、宠物栏每一只、队友，右边一栏写「血 当前/上限」；点一行就吃、窗口关掉。
func TestUsePickMeat(t *testing.T) {
	e := petPickSetup(t, "pick_m")
	w := e.w
	giveItem(w, e.id, 1237) // 大片的肉 体90
	meat := e.invSlot(1237)
	// 队友：另一个人进来，手工编成一队（队伍的组法由 party_test 管）
	acc, _ := w.db.CreateAccount(context.Background(), "pick_m2", "pw", "")
	cm, err := w.db.CreateCharacter(context.Background(), store.Character{AccountID: acc.ID, Name: "队友甲", Sprite: 100000, Level: 20, Floor: 1000, X: 47, Y: 83, Vital: 20, Str: 20, Tgh: 10, Dex: 10, Earth: 10})
	if err != nil {
		t.Fatal(err)
	}
	cm2 := &fakeClient{}
	w.Enter(cm, cm2)
	mate := int(cm.ID)
	w.Do(func() {
		a, b := w.players[e.id], w.players[mate]
		a.party = &party{}
		a.party.slots[0], a.party.slots[1] = a, b
		b.party = a.party
		a.char.HP = 5
		w.players[e.id].pets.Pets[e.old].HP = 7
	})
	e.cl.take()
	sw := e.ask(meat)
	if sw == nil {
		t.Fatal("肉应开挑对象的清单")
	}
	if sw.Title != "大片的肉" || sw.Main != "要对谁使用？" || !sw.Plain || !sw.SellOnly || sw.Seq != psSeqUseItem {
		t.Errorf("标题是道具名、页头问「要对谁使用？」：%+v", sw)
	}
	if len(sw.Items) != 5 { // 人物、三只宠物、一个队友
		t.Fatalf("人物 + 3 只宠物 + 1 个队友：%+v", sw.Items)
	}
	names := []string{"pick_m Lv1", "#%d 玛蕾菲雅 Lv10", "#%d 玛蕾菲雅 Lv100", "#%d 玛蕾菲雅 Lv20", "队友甲 Lv20"}
	for i, it := range sw.Items {
		if it.Sealed || it.Act != psActDeal || it.UnitText != "血" || it.PriceText == "" || it.NoPrice || len(it.Costs) != 0 {
			t.Errorf("第 %d 行应能点、右边写「血 当前/上限」：%+v", i+1, it)
		}
		if i >= 1 && i <= 3 {
			if want := fmt.Sprintf(names[i], []int{e.mm, e.old, e.rider}[i-1]+1); it.Name != want {
				t.Errorf("第 %d 行名称 %q 应是 %q", i+1, it.Name, want)
			}
		}
	}
	if sw.Items[0].PriceText[:2] != "5/" || sw.Items[2].PriceText[:2] != "7/" || sw.Items[4].Name != names[4] {
		t.Errorf("血量要是当前值：%q %q", sw.Items[0].PriceText, sw.Items[2].PriceText)
	}
	// 点 Lv100 那只（第 3 行）：吃了，肉少一个，窗口关了
	if say := e.click(3); len(say) == 0 || !strings.Contains(say[0], "耐久力") {
		t.Errorf("应说回复了多少：%v", say)
	}
	w.Do(func() {
		p := w.players[e.id]
		if p.inv[meat] != nil || p.window != nil || p.pets.Pets[e.old].HP <= 7 {
			t.Errorf("肉用掉、窗口关、宠物血增加：%v %v %d", p.inv[meat], p.window, p.pets.Pets[e.old].HP)
		}
	})

	// 队友正在战斗：那一行灰字（服务端的规则：队友在战斗中用不了）
	giveItem(w, e.id, 1237)
	meat = e.invSlot(1237)
	w.Do(func() { w.players[mate].fight = &fight{} })
	e.cl.take()
	sw = e.ask(meat)
	w.Do(func() { w.players[mate].fight = nil })
	if sw == nil || !sw.Items[4].Sealed || sw.Items[4].State != "战斗中" {
		t.Errorf("队友在战斗中灰字：%+v", sw)
	}
}

// 补气的道具右边写「气」；只补气 / 魅力的道具对宠物没有作用，宠物那几行灰字；回血以外与血气无关的道具这一栏空着。
func TestUsePickMpAndNoEffect(t *testing.T) {
	e := petPickSetup(t, "pick_q")
	giveItem(e.w, e.id, 1243) // 大片的气力肉 气25
	mpMeat := e.invSlot(1243)
	sw := e.ask(mpMeat)
	if sw == nil || len(sw.Items) != 4 {
		t.Fatalf("人物 + 三只宠物：%+v", sw)
	}
	if it := sw.Items[0]; it.Sealed || it.UnitText != "气" || !strings.HasPrefix(it.PriceText, "100/") && it.PriceText == "" {
		t.Errorf("补气的道具人物那一行写「气」：%+v", it)
	}
	for _, it := range sw.Items[1:] {
		if !it.Sealed || it.State != "没作用" || !it.NoPrice || it.UnitText != "" {
			t.Errorf("气力肉对宠物什么都不会发生，灰字、这一栏空着：%+v", it)
		}
	}
	// 与血气无关的（变身镜）：右边空着
	giveItem(e.w, e.id, 19689)
	mirror := e.invSlot(19689)
	e.cl.take()
	sw = e.ask(mirror)
	if sw == nil || sw.Items[0].UnitText != "" || !sw.Items[0].NoPrice {
		t.Errorf("变身镜与血气无关，右边那一栏空着：%+v", sw)
	}
}

// 滋润的精灵：对自己、宠物、队友都能放，右边写血；放一次窗口不关、血数字更新、气不够的行灰字；治愈 / 变幻的精灵的列法。
func TestUsePickMagic(t *testing.T) {
	w, db, g := setup(t)
	def, m := magicItem(t, g, "MAGIC_OtherRecovery")
	c, cl := petOwner(t, w, db, "pick_sp", 10, 60)
	id := int(c.ID)
	slot := givePet(t, w, id, petEnemy(t, g, 1), 5)
	es := equipMagicItem(w, id, def)
	w.Do(func() {
		e := w.players[id]
		e.char.MP = def.MagicMP * 2 // 够放两次
		e.pets.Pets[slot].HP = 1
		e.char.HP = 3
	})
	cl.take()
	ask := func() *proto.ShopWindow {
		w.MagicUse(id, es, itemTargetAskPick)
		w.Do(func() {})
		sw, _ := find[*proto.ShopWindow](cl.take())
		return sw
	}
	sw := ask()
	if sw == nil || sw.Seq != psSeqUseMagic || sw.Title != m.Name || sw.Main != "要对谁使用？" || !sw.Plain {
		t.Fatalf("滋润的精灵应开挑对象的清单：%+v", sw)
	}
	if len(sw.Items) < 2 || sw.Items[0].UnitText != "血" || !strings.HasPrefix(sw.Items[0].PriceText, "3/") || sw.Items[0].Sealed {
		t.Fatalf("人物一行写血 3/上限：%+v", sw.Items)
	}
	petRow := len(sw.Items) // 宠物是最后一行（没有队友）
	if !strings.HasPrefix(sw.Items[petRow-1].PriceText, "1/") {
		t.Errorf("宠物那行血 1/上限：%+v", sw.Items[petRow-1])
	}
	click := func(row int) {
		w.NpcWindowReply(id, 0, psSeqUseMagic, 0, fmt.Sprintf("%d|1", row))
		w.Do(func() {})
	}
	// 点宠物放一次：宠物血回复、气扣一份、窗口重开且数字更新
	click(petRow)
	sw2, ok := find[*proto.ShopWindow](cl.take())
	w.Do(func() {
		e := w.players[id]
		if e.char.MP != def.MagicMP || e.pets.Pets[slot].HP <= 1 {
			t.Errorf("扣一份气、宠物回血：mp=%d hp=%d", e.char.MP, e.pets.Pets[slot].HP)
		}
	})
	if !ok || sw2.Seq != psSeqUseMagic || strings.HasPrefix(sw2.Items[petRow-1].PriceText, "1/") || sw2.Items[0].Sealed {
		t.Fatalf("放了一次窗口不关、血数字更新、气还够不灰：%+v", sw2)
	}
	// 再放一次：气正好用完，窗口还在，所有行灰字写原因
	click(1)
	sw3, ok := find[*proto.ShopWindow](cl.take())
	if !ok {
		t.Fatal("气用完窗口也不关")
	}
	for i, it := range sw3.Items {
		if !it.Sealed || it.State != "气不够" || !strings.Contains(it.Info, "气不够") {
			t.Errorf("气不够：第 %d 行应灰字写原因：%+v", i+1, it)
		}
	}
	// 绕过窗口点灰字的行：服务端照旧不放（气不够不扣、不回血）
	w.Do(func() { w.players[id].char.HP = 3 })
	click(1)
	w.Do(func() {
		if w.players[id].char.HP != 3 || w.players[id].char.MP != 0 {
			t.Errorf("气不够不该放：hp=%d mp=%d", w.players[id].char.HP, w.players[id].char.MP)
		}
	})
	// 对自己的精灵、战斗专用的精灵：请求清单也不开
	cl.take() // 灰行点了之后清单重开过一次
	w.MagicUse(id, es+99, itemTargetAskPick)
	w.Do(func() {})
	if _, ok := find[*proto.ShopWindow](cl.take()); ok {
		t.Error("没有这个装备位不该开")
	}
}

// 变幻的精灵：只有人物与宠物（队友不列），右边这一栏空着。
func TestUsePickMetamoMagic(t *testing.T) {
	w, db, g := setup(t)
	def, _ := magicItem(t, g, "MAGIC_Metamo")
	c, cl := petOwner(t, w, db, "pick_mm", 10, 60)
	id := int(c.ID)
	givePet(t, w, id, petEnemy(t, g, 1), 5)
	es := equipMagicItem(w, id, def)
	w.Do(func() { w.players[id].char.MP = 100 })
	cl.take()
	w.MagicUse(id, es, itemTargetAskPick)
	w.Do(func() {})
	sw, ok := find[*proto.ShopWindow](cl.take())
	if !ok || len(sw.Items) < 2 {
		t.Fatalf("变幻的精灵应开清单：%+v", sw)
	}
	for i, it := range sw.Items {
		if !it.NoPrice || it.UnitText != "" || it.Sealed {
			t.Errorf("第 %d 行：右边空着、能点：%+v", i+1, it)
		}
	}
}

// 灰字的行（超过等级）：窗口点不了，绕过窗口送回传时走原来的使用函数，照旧说「道具的等级不足！」
func TestPetItemPickGreyRowStillGuarded(t *testing.T) {
	e := petPickSetup(t, "pick_d")
	if sw := e.ask(e.inv); sw == nil || !sw.Items[1].Sealed {
		t.Fatal("Lv100 应是灰字")
	}
	if say := e.click(2); len(say) != 1 || !strings.Contains(say[0], "等级不足") {
		t.Errorf("绕过窗口点灰字行应说道具的等级不足：%v", say)
	}
	if sw := e.ask(e.inv); sw == nil {
		t.Fatal("项链应开清单")
	}
	if say := e.click(3); len(say) == 0 || !strings.Contains(say[0], "骑乘中") { // 原来的做法：先说骑乘中的宠物无法跟随，再说宠物跟随失败
		t.Errorf("绕过窗口点骑着的那只应说骑乘中的宠物无法跟随：%v", say)
	}
}

// 其他只能对宠物用的道具走同一张清单：忠诚之心点一只就加忠诚（用掉一个），和直接对那只用一样。
func TestPetItemPickLoyaltyHeart(t *testing.T) {
	e := petPickSetup(t, "pick_e")
	if e.w.game.Items[20176] == nil {
		t.Skip("没有忠诚之心")
	}
	giveItem(e.w, e.id, 20176)
	heart := e.invSlot(20176)
	e.cl.take()
	sw := e.ask(heart)
	if sw == nil || sw.Title != "忠诚之心" || len(sw.Items) != 3 {
		t.Fatalf("忠诚之心应开同一张清单，标题是道具名：%+v", sw)
	}
	for i, it := range sw.Items {
		if it.Sealed || it.State != "" {
			t.Errorf("忠诚之心没有事先看得出的限制，第 %d 行不该灰：%+v", i+1, it)
		}
	}
	var before int
	e.w.Do(func() { p := e.w.players[e.id]; before = e.w.petLoyalty(p, p.pets.Pets[e.old]) })
	e.click(2)
	e.w.Do(func() {
		p := e.w.players[e.id]
		if p.inv[heart] != nil {
			t.Error("忠诚之心用一个就没了")
		}
		if after := e.w.petLoyalty(p, p.pets.Pets[e.old]); after <= before {
			t.Errorf("Lv100 那只的忠诚度应上升：%d → %d", before, after)
		}
	})
}
