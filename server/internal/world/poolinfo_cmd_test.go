package world

import (
	"fmt"
	"strings"
	"testing"

	"sa/server/internal/proto"
)

// 四大洞窟连做（行动脚本）用到的两件事：
//  1. /poolinfo [暗号]：随身寄放存了多少，回一行系统讯息（脚本的 poolinfo 读），暗号原样带回；
//  2. /itemstore、/itemfetch 认得名字里有空格的道具：「风的锁 [风]」被聊天栏按空白拆成两段，
//     以前接回来变成「风的锁[风]」，和道具名对不上，存取都静默落空。
func TestPoolInfoCmd(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := petOwner(t, w, db, "poolinfo_cmd", 100, 60)
	id := int(c.ID)
	said := func() string {
		var out []string
		for _, m := range cl.take() {
			if cm, ok := m.(*proto.ChatMsg); ok {
				out = append(out, cm.Text)
			}
		}
		return strings.Join(out, "|")
	}
	var stone *Item
	w.Do(func() { stone = w.newItem(w.game.Items[19626]) })
	w.Do(func() {
		p := w.players[id]
		setPoolPets(w, p, nil)
		setPoolItems(w, p, nil)
		cl.take()
		if !w.handleCloneAndWarpCmd(p, "/poolinfo 7") {
			t.Fatal("/poolinfo 应当被当成指令吃掉")
		}
		want := fmt.Sprintf("【随身寄放】道具寄放 0/%d 件，宠物寄放 0/%d 只。（#7）", maxPoolItems, w.poolLimit(p))
		if got := said(); got != want {
			t.Errorf("空寄放：%q，应是 %q", got, want)
		}
		for range 4 {
			setPoolItems(w, p, append(w.poolItems(p), stone))
		}
		w.handleCloneAndWarpCmd(p, "/poolinfo 8x") // 暗号不是数字：不带暗号
		want = fmt.Sprintf("【随身寄放】道具寄放 4/%d 件，宠物寄放 0/%d 只。", maxPoolItems, w.poolLimit(p))
		if got := said(); got != want {
			t.Errorf("存了 4 件、乱写的暗号不带回：%q，应是 %q", got, want)
		}
		w.PrivateServer = false
		w.handleCloneAndWarpCmd(p, "/poolinfo 9")
		if got := said(); got != "" {
			t.Errorf("非单机版不回话：%q", got)
		}
		w.PrivateServer = true
	})
}

func TestItemStoreNameWithSpace(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := petOwner(t, w, db, "itemstore_space", 100, 60)
	id := int(c.ID)
	// 四大洞窟的四样奖励：风的锁的名字里有空格（gamedata itemset6：「风的锁 [风]」）
	names := map[int]string{2701: "大地的羁绊[地]", 2707: "火的羽毛饰品[火]", 2735: "风的锁 [风]", 2770: "水的戒指[水]"}
	for itemID, name := range names {
		if got := w.game.Items[itemID].Name; got != name {
			t.Fatalf("道具 %d 的名字是 %q，应是 %q（资料变了，脚本里写的名字要跟着改）", itemID, got, name)
		}
		giveItem(w, id, itemID)
	}
	inBag := func(p *entity, name string) int {
		n := 0
		for i := 9; i < len(p.inv); i++ {
			if p.inv[i] != nil && w.itemName(p.inv[i]) == name {
				n++
			}
		}
		return n
	}
	inPool := func(p *entity, name string) int {
		n := 0
		for _, it := range w.poolItems(p) {
			if w.itemName(it) == name {
				n++
			}
		}
		return n
	}
	w.Do(func() {
		p := w.players[id]
		p.char.Gold = 1000
		setPoolItems(w, p, nil)
		for _, name := range names {
			w.handleCloneAndWarpCmd(p, "/itemstore "+name)
		}
		for itemID, name := range names {
			if inBag(p, name) != 0 || inPool(p, name) != 1 {
				t.Errorf("%d %q 应存进寄放：背包 %d、寄放 %d", itemID, name, inBag(p, name), inPool(p, name))
			}
		}
		if p.char.Gold != 1000-4*psStorageItemFee {
			t.Errorf("四件各 %d 石币：石币 %d", psStorageItemFee, p.char.Gold)
		}
		// 取回：名字带空格、后面还有件数
		w.handleCloneAndWarpCmd(p, "/itemfetch 风的锁 [风] 1")
		if inBag(p, "风的锁 [风]") != 1 || inPool(p, "风的锁 [风]") != 0 || w.poolItemCount(p) != 3 {
			t.Errorf("「风的锁 [风] 1」应取回 1 件：背包 %d、寄放共 %d 件", inBag(p, "风的锁 [风]"), w.poolItemCount(p))
		}
		w.handleCloneAndWarpCmd(p, "/itemfetch 大地的羁绊[地]")
		if inBag(p, "大地的羁绊[地]") != 1 || w.poolItemCount(p) != 2 {
			t.Errorf("不写件数：取回全部同名的：背包 %d、寄放共 %d 件", inBag(p, "大地的羁绊[地]"), w.poolItemCount(p))
		}
		// 名字只对一半的不算（不是包含比对）
		w.handleCloneAndWarpCmd(p, "/itemstore 风的锁")
		if inBag(p, "风的锁 [风]") != 1 {
			t.Error("「风的锁」不是整个名字，不该存")
		}
	})
}
