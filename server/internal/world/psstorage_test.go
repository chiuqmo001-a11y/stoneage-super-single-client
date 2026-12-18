package world

import (
	"fmt"
	"strings"
	"testing"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 随身寄放与银行：入口用原版样式窗口；道具走原版寄放道具的店（ShopWindow pool / draw）；宠物走原版 petselect 与是 / 否；
// 随身银行与家族个人帐户不设上限，领出受身上携带上限限制，每个拒绝都有中文说明。
func TestPortableStorageWindows(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	c, cl := petOwner(t, w, db, "storage_tester", 30, 60)
	id := int(c.ID)
	givePet(t, w, id, petEnemy(t, g, 1), 5)
	givePet(t, w, id, petEnemy(t, g, 1), 8)

	var itemSlot int
	w.Do(func() {
		p := w.players[id]
		p.char.Gold = 1_000_000
		for iid, def := range w.game.Items {
			if w.poolable(def) {
				itemSlot = w.addItem(p.inv, &Item{ID: iid})
				break
			}
		}
		p.pets.Ride = 0 // 第 1 格当骑宠：不能寄放
	})
	cl.take()
	reply := func(seq, button int, raw string) []proto.Message {
		w.NpcWindowReply(id, 0, seq, button, raw)
		return cl.take()
	}
	win := func(msgs []proto.Message, kind string) *proto.NpcWindow {
		t.Helper()
		m, ok := find[*proto.NpcWindow](msgs)
		if !ok || m.Kind != kind {
			t.Fatalf("应送出 %s 窗口：%+v", kind, msgs)
		}
		return m
	}
	bodyPets := func() int {
		n := 0
		w.Do(func() { n = len(w.players[id].pets.Pets) - w.players[id].pets.freeCount() })
		return n
	}
	gold := func() int { v := 0; w.Do(func() { v = w.players[id].char.Gold }); return v }

	// 1) 入口：/storage 送原版样式的入口窗口，不再是文字选单
	w.Chat(id, "near", "/storage", 0, 3)
	hub := win(cl.take(), "psstorage")
	for _, want := range []string{"gold|1000000|", "item|0|100|50|", "pet|0|", "bank|0", "fmbank|0|0|"} {
		if !strings.Contains(hub.Text, want) {
			t.Errorf("入口缺 %q：%q", want, hub.Text)
		}
	}

	// 2) 道具寄放：原版寄放道具的店的清单，回传"格位 + 1"
	msgs := reply(psSeqStorageMain, 0, "item_pool")
	shop, ok := find[*proto.ShopWindow](msgs)
	if !ok || shop.Mode != "pool" || shop.ID != 0 || len(shop.Items) == 0 {
		t.Fatalf("应送原版寄放清单：%+v", msgs)
	}
	msgs = reply(psSeqStorageItemDep, 0, fmt.Sprint(itemSlot+1))
	if inv, ok := find[*proto.Inventory](msgs); !ok || inv.Gold != 1_000_000-psStorageItemFee {
		t.Errorf("寄放后要扣 %d 石币并补送 Inventory：%+v", psStorageItemFee, inv)
	}
	w.Do(func() {
		p := w.players[id]
		if p.inv[itemSlot] != nil || w.poolItemCount(p) != 1 {
			t.Errorf("道具应移进寄放栏")
		}
	})
	if s, ok := find[*proto.ShopWindow](msgs); !ok || s.Mode != "pool" {
		t.Errorf("寄放后应重送清单")
	}
	reply(psSeqStorageItemDep, 0, "0") // 回上一页 → 入口
	msgs = reply(psSeqStorageMain, 0, "item_draw")
	if s, ok := find[*proto.ShopWindow](msgs); !ok || s.Mode != "draw" || len(s.Items) != 1 {
		t.Fatalf("应送原版取回清单：%+v", msgs)
	}
	msgs = reply(psSeqStorageItemDraw, 0, "1")
	win(msgs, "psstorage") // 都取回了就回入口
	w.Do(func() {
		if p := w.players[id]; p.inv[itemSlot] == nil || w.poolItemCount(p) != 0 {
			t.Errorf("道具应取回背包")
		}
	})

	// 3) 宠物寄放：petselect → 骑乘中的拒绝（中文提示）→ 另一只是 / 否 → 寄放
	win(reply(psSeqStorageMain, 0, "pet_pool"), "petselect")
	note := win(reply(psSeqStoragePetDep, 0, "1"), "message")
	if !strings.Contains(note.Text, "骑乘中") {
		t.Errorf("骑乘中的宠物应说明不能寄放：%q", note.Text)
	}
	win(reply(psSeqStorageNote, BtnOK, ""), "petselect") // 确定后回到选宠物
	ask := win(reply(psSeqStoragePetDep, 0, "2"), "message")
	if ask.Buttons != BtnYesNo || !strings.Contains(ask.Text, "寄放价格") {
		t.Errorf("寄放前应问是 / 否并写出价格：%+v", ask)
	}
	before, petsBefore := gold(), bodyPets()
	reply(psSeqStoragePetDepAsk, BtnYes, "")
	w.Do(func() {
		p := w.players[id]
		if w.poolPetCount(p) != 1 || p.pets.Pets[1] != nil {
			t.Errorf("第 2 只应进寄放栏：pool=%d", w.poolPetCount(p))
		}
	})
	if got := before - gold(); got != 50+30*4 {
		t.Errorf("寄放费照原版 50 + 等级×4 = %d，实际扣 %d", 50+30*4, got)
	}

	// 4) 宠物领回：pspetdraw 清单 → 是 / 否 → 领回
	reply(psSeqStoragePetDep, BtnCancel, "0")
	list := win(reply(psSeqStorageMain, 0, "pet_draw"), "pspetdraw")
	if lines := strings.Split(list.Text, "\n"); len(lines) != 2 || !strings.Contains(lines[1], "|") {
		t.Errorf("领回清单格式不对：%q", list.Text)
	}
	win(reply(psSeqStoragePetDraw, 0, "1"), "message")
	win(reply(psSeqStoragePetDrawAsk, BtnYes, ""), "psstorage")
	w.Do(func() {
		if p := w.players[id]; w.poolPetCount(p) != 0 {
			t.Errorf("寄放栏应空了")
		}
	})
	if bodyPets() != petsBefore {
		t.Errorf("宠物应领回身上：%d 只，原本 %d 只", bodyPets(), petsBefore)
	}

	// 5) 随身银行：身上 100 万全存进去（用户反映的情形），再存要说身上没钱；超过 1 亿照样能存
	w.Do(func() { w.players[id].char.Gold = 1_000_000 })
	bank := win(reply(psSeqStorageMain, 0, "bank"), "psbank")
	if !strings.HasPrefix(bank.Text, "bank|1000000|0|1000000|") {
		t.Errorf("银行窗口栏位：%q", bank.Text)
	}
	msgs = reply(psSeqStorageBank, 0, "D|1000000")
	if inv, ok := find[*proto.Inventory](msgs); !ok || inv.Gold != 0 {
		t.Errorf("存入后要补送 Inventory 且身上为 0：%+v", inv)
	}
	if b := win(msgs, "psbank"); !strings.HasPrefix(b.Text, "bank|0|1000000|") || !strings.HasSuffix(b.Text, "|1") {
		t.Errorf("存入 100 万应成功：%q", b.Text)
	}
	if b := win(reply(psSeqStorageBank, 0, "D|1"), "psbank"); !strings.Contains(b.Text, "没有石币") || !strings.HasSuffix(b.Text, "|0") {
		t.Errorf("身上没钱再存应有中文提示：%q", b.Text)
	}
	if b := win(reply(psSeqStorageBank, 0, "D|0"), "psbank"); !strings.Contains(b.Text, "金额") {
		t.Errorf("金额 0 应提示输入金额：%q", b.Text)
	}
	if b := win(reply(psSeqStorageBank, 0, "D|abc"), "psbank"); !strings.Contains(b.Text, "正整数") {
		t.Errorf("金额不是数字应提示：%q", b.Text)
	}
	w.Do(func() { w.psBankSet(w.players[id], 300_000_000); w.players[id].char.Gold = 500_000 })
	reply(psSeqStorageBank, 0, "DA")
	w.Do(func() {
		if v := w.getBankGold(w.players[id]); v != 300_500_000 {
			t.Errorf("随身银行不设上限：应为 300500000，实际 %d", v)
		}
	})
	// 领出：超过携带上限要拒绝并说"这次最多只能领出 N"；全部领出领到上限
	if b := win(reply(psSeqStorageBank, 0, "W|2000000"), "psbank"); !strings.Contains(b.Text, fmt.Sprintf("这次最多只能领出 %d", maxGold(0))) {
		t.Errorf("超过携带上限应拒绝：%q", b.Text)
	}
	reply(psSeqStorageBank, 0, "WA")
	if gold() != maxGold(0) {
		t.Errorf("全部领出应领到携带上限 %d，实际 %d", maxGold(0), gold())
	}
	if b := win(reply(psSeqStorageBank, 0, "WA"), "psbank"); !strings.Contains(b.Text, "带满") {
		t.Errorf("身上满了再领应有提示：%q", b.Text)
	}
	win(reply(psSeqStorageBank, BtnPrev, ""), "psstorage")

	// 6) 家族银行：没有家族不能存入，也不能捐
	win(reply(psSeqStorageMain, 0, "fmbank"), "psbank")
	if b := win(reply(psSeqStorageFamilyBank, 0, "D|100"), "psbank"); !strings.Contains(b.Text, "没有加入任何家族") {
		t.Errorf("没有家族存入应拒绝：%q", b.Text)
	}
	if b := win(reply(psSeqStorageFamilyBank, 0, "T|100"), "psbank"); !strings.Contains(b.Text, "还没有加入任何家族") {
		t.Errorf("没有家族捐款应拒绝：%q", b.Text)
	}
	// 已离开家族但个人帐户还有钱：照原版可以领出；个人帐户也不设上限
	w.Do(func() { p := w.players[id]; p.fmc.Bank = 200_000_000; p.char.Gold = 0 })
	reply(psSeqStorageFamilyBank, 0, "W|1000")
	w.Do(func() {
		if p := w.players[id]; p.fmc.Bank != 200_000_000-1000 || p.char.Gold != 1000 {
			t.Errorf("家族个人帐户领出：bank=%d gold=%d", p.fmc.Bank, p.char.Gold)
		}
	})
	_ = data.EquipSlots
}

// 空的寄放栏、满的宠物栏等从入口进去时，用原版样式的提示窗口说明原因，"确定"后回入口。
func TestPortableStorageRefusals(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := petOwner(t, w, db, "storage_refuse", 1, 60)
	id := int(c.ID)
	cl.take()
	w.Do(func() {
		p := w.players[id]
		for i := range p.pets.Pets {
			p.pets.Pets[i] = nil
		}
		w.openPortableStorageMain(p)
	})
	cl.take()
	for _, tc := range []struct{ data, want string }{
		{"item_draw", "还没有道具"},
		{"pet_draw", "还没有宠物"},
		{"pet_pool", "没有宠物可以寄放"},
	} {
		w.NpcWindowReply(id, 0, psSeqStorageMain, 0, tc.data)
		m, ok := find[*proto.NpcWindow](cl.take())
		if !ok || m.Kind != "message" || !strings.Contains(m.Text, tc.want) {
			t.Errorf("%s 应提示 %q：%+v", tc.data, tc.want, m)
			continue
		}
		w.NpcWindowReply(id, 0, psSeqStorageNote, BtnOK, "")
		if m, ok := find[*proto.NpcWindow](cl.take()); !ok || m.Kind != "psstorage" {
			t.Errorf("确定后应回入口：%+v", m)
		}
	}
}
