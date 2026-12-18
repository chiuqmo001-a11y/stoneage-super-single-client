package world

import (
	"strings"
	"testing"

	"sa/server/internal/proto"
)

// lastInv 取最后一则 Inventory（客户端身上的石币只看它）。
func lastInv(msgs []proto.Message) (*proto.Inventory, bool) {
	var inv *proto.Inventory
	for _, m := range msgs {
		if v, ok := m.(*proto.Inventory); ok {
			inv = v
		}
	}
	return inv, inv != nil
}

// 用户回报：「显示有 100 万，存进家族银行 100 万后，还显示 100 万，这 100 万存不进去」。
// 原因：fmBank 存完只送 Status（不带石币），客户端的现金（Inventory）没更新还是 100 万；
// 再按一次存 100 万，服务端算出 现金-100万 < 0 静默 return，看起来就像「存不进去」。
func TestFamilyBankDepositResyncsGold(t *testing.T) {
	w, db, g := setup(t)
	cl, cll := petOwner(t, w, db, "存钱族长", 30, 60)
	l := int(cl.ID)
	givePet(t, w, l, petEnemy(t, g, 1), 5)
	w.Do(func() {
		w.players[l].char.Gold = 25000
		w.players[l].setEventDone(4)
	})
	w.Family(l, "A|存钱家族|0|0|主旨|0")
	cll.take()

	w.Do(func() { w.players[l].char.Gold = maxGold(0) })
	w.Family(l, "B|G|1000000")
	msgs := cll.take()
	if inv, ok := lastInv(msgs); !ok || inv.Gold != 0 {
		t.Fatalf("存款后应补送 Inventory 让客户端显示 0：%+v", inv)
	}
	if !strings.Contains(fmtMsgs(msgs), "存入1000000到家族银行个人帐户") {
		t.Errorf("应提示存入成功：%s", fmtMsgs(msgs))
	}
	// 客户端若还以为身上有 100 万再存一次：要给提示，不能静默
	w.Family(l, "B|G|1000000")
	msgs = cll.take()
	if !strings.Contains(fmtMsgs(msgs), "不够存入") {
		t.Errorf("现金不够应提示：%s", fmtMsgs(msgs))
	}
	if inv, ok := lastInv(msgs); !ok || inv.Gold != 0 {
		t.Errorf("被拒绝时也要补送 Inventory 校正显示：%+v", inv)
	}

	// 个人帐户不设上限（原版 1 亿）
	w.Do(func() {
		e := w.players[l]
		e.fmc.Bank = 150_000_000
		e.char.Gold = 1_000_000
	})
	w.Family(l, "B|G|1000000")
	w.Do(func() {
		if e := w.players[l]; e.fmc.Bank != 151_000_000 || e.char.Gold != 0 {
			t.Errorf("超过 1 亿仍应能存：存款 %d 现金 %d", e.fmc.Bank, e.char.Gold)
		}
	})
	cll.take()

	// 领出超过携带上限：拒绝并说明最多能领多少
	w.Do(func() { w.players[l].char.Gold = 600_000 })
	w.Family(l, "B|G|-500000")
	msgs = cll.take()
	if !strings.Contains(fmtMsgs(msgs), "最多只能领出400000") {
		t.Errorf("领出超过上限应提示：%s", fmtMsgs(msgs))
	}
	w.Do(func() {
		if e := w.players[l]; e.char.Gold != 600_000 || e.fmc.Bank != 151_000_000 {
			t.Errorf("被拒绝不应动钱：现金 %d 存款 %d", e.char.Gold, e.fmc.Bank)
		}
	})

	// 身上石币比上限还多（例如上限调低前的旧档）：存款照样能存
	w.Do(func() { w.players[l].char.Gold = 3_000_000 })
	w.Family(l, "B|G|100000")
	w.Do(func() {
		if e := w.players[l]; e.char.Gold != 2_900_000 {
			t.Errorf("超上限的旧档也要能存：现金 %d", e.char.Gold)
		}
	})
	cll.take()

	// 共同帐户：不设上限，族长可领，领出时一样看携带上限
	w.Do(func() {
		w.fam.list[1].Gold = 2_000_000_000
		w.players[l].char.Gold = 500_000
	})
	w.Family(l, "B|T|500000")
	msgs = cll.take()
	if inv, ok := lastInv(msgs); !ok || inv.Gold != 0 {
		t.Errorf("共同帐户存款后也应补送 Inventory：%+v", inv)
	}
	w.Do(func() {
		if got := w.fam.list[1].Gold; got != 2_000_500_000 {
			t.Errorf("共同帐户超过 10 亿仍应能存：%d", got)
		}
	})
	w.Family(l, "B|T|-2000000")
	if !strings.Contains(fmtMsgs(cll.take()), "最多只能领出1000000") {
		t.Error("共同帐户领出超过携带上限应提示")
	}
}

func TestMaxGoldByTrans(t *testing.T) {
	want := map[int]int{0: 1_000_000, 1: 2_000_000, 2: 3_000_000, 3: 4_000_000, 4: 5_000_000, 5: 10_000_000, 6: 10_000_000}
	for tr, v := range want {
		if got := maxGold(tr); got != v {
			t.Errorf("%d 转上限 %d，应为 %d", tr, got, v)
		}
	}
}
