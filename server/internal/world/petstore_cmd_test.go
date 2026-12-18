package world

import (
	"strings"
	"testing"

	"sa/server/internal/proto"
)

// 行动脚本「一键喂满」用的寄放聊天指令：/petstore <栏位>、/petfetch <寄放序号>、/petpool [名字]（回 PetPool 清单）、/itemstore <道具名>、/itemfetch <道具名> [件数]。
// 和 ESC 随身寄放的宠物 / 道具寄放同一件事：寄放宠物收 50 + 人物等级 × 4 石币、道具每件 50 石币、领回都免费，检查（骑乘中、宠物栏满、钱不够、战斗中）照走。
func TestPetStoreFetchCmd(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := petOwner(t, w, db, "petstore_cmd", 100, 60)
	id := int(c.ID)
	mk := func(lv int, alloc [4]int) *Pet {
		pt := enemyPet(t, w, 1479, lv, c.ID)
		pt.Alloc = alloc
		return pt
	}
	petsIn := func(p *entity) int {
		n := 0
		for _, pt := range p.pets.Pets {
			if pt != nil {
				n++
			}
		}
		return n
	}
	var fillers []*Pet // enemyPet 自己会 w.Do，不能在 Do 里面叫：先备好
	for range 5 {
		fillers = append(fillers, mk(1, [4]int{25, 25, 25, 25}))
	}
	full, fresh, lv5 := mk(1, [4]int{50, 50, 50, 50}), mk(1, [4]int{30, 25, 25, 27}), mk(5, [4]int{30, 25, 25, 27})
	full.FreeName = "满石玛蕾菲雅"
	w.Do(func() {
		p := w.players[id]
		for i := range p.pets.Pets { // 新角色可能带着起始宠物：清空，免得格位对不上
			p.pets.Pets[i] = nil
		}
		setPoolPets(w, p, nil)
		p.pets.Battle, p.pets.Ride, p.pets.Standby = -1, -1, 0
		w.addPet(p, full)
		p.pets.Battle = 0 // 出战的也能寄放（窗口那条路一样），出战记号跟着清掉
		p.char.Gold = 100000
		gold0 := p.char.Gold
		cl.take()
		for _, cmd := range []string{"/petstore", "/petstore x", "/petstore 9", "/petstore 3", "/petfetch", "/petfetch x", "/petfetch 1", "/itemstore", "/itemfetch"} {
			if !w.handleCloneAndWarpCmd(p, cmd) {
				t.Errorf("%q 应当被当成指令吃掉", cmd)
			}
		}
		if p.pets.Pets[0] != full || w.poolPetCount(p) != 0 || p.char.Gold != gold0 {
			t.Fatalf("乱写的参数不该动宠物与钱 %v pool=%d gold %d→%d", p.pets.Pets[0] == full, w.poolPetCount(p), gold0, p.char.Gold)
		}
		w.handleCloneAndWarpCmd(p, "/petstore 1")
		if p.pets.Pets[0] != nil || p.pets.Battle != -1 || w.poolPetCount(p) != 1 || w.poolPets(p)[0] != full {
			t.Fatalf("应寄放第 1 格：pool=%d", w.poolPetCount(p))
		}
		if want := gold0 - (50 + p.char.Level*4); p.char.Gold != want {
			t.Errorf("寄放费 = 50 + 等级×4：石币 %d → %d，应是 %d", gold0, p.char.Gold, want)
		}
	})
	// 寄放栏里：养满的 Lv1、没满的 Lv1、Lv5 的。/petpool 列出来（序号从 1 起，带等级与成长率；写了关键字只列名字含它的）
	w.Do(func() {
		p := w.players[id]
		full.LimitLevel, fresh.LimitLevel, lv5.LimitLevel = 79, 10, 15 // 等级上限（恢复记忆的进度）要跟着清单一起回，脚本才知道她看过几处风景
		addPoolPets(w, p, fresh, lv5)
		cl.take()
		w.handleCloneAndWarpCmd(p, "/petpool 玛蕾菲雅")
		cl.take()
		w.handleCloneAndWarpCmd(p, "/petpool 满石")
		if pp, ok := find[*proto.PetPool](cl.take()); !ok || len(pp.Rows) != 1 || !strings.HasPrefix(pp.Rows[0], "1|") {
			t.Errorf("按自订的名字也能找：%+v", pp)
		}
		w.handleCloneAndWarpCmd(p, "/petpool 玛蕾菲雅")
		pp, ok := find[*proto.PetPool](cl.take())
		want := []string{"1|玛蕾菲雅|1|50|50|50|50|满石玛蕾菲雅|79", "2|玛蕾菲雅|1|30|25|25|27||10", "3|玛蕾菲雅|5|30|25|25|27||15"}
		if !ok || strings.Join(pp.Rows, ";") != strings.Join(want, ";") {
			t.Fatalf("/petpool 清单不对：%+v", pp)
		}
		w.handleCloneAndWarpCmd(p, "/petpool 不存在的名字")
		if pp, ok := find[*proto.PetPool](cl.take()); !ok || len(pp.Rows) != 0 {
			t.Errorf("名字对不上要回空清单（脚本才知道没有）：%+v", pp)
		}
		// 领回第 2 只（序号来自清单）：免费、宠物栏有空格；别的不动
		g0 := p.char.Gold
		w.handleCloneAndWarpCmd(p, "/petfetch 2")
		if petsIn(p) != 1 || p.pets.Pets[0] != fresh || w.poolPetCount(p) != 2 || w.poolPets(p)[0] != full || p.char.Gold != g0 {
			t.Fatalf("应免费领回第 2 只：身上 %d 只、寄放 %d 只、石币 %d→%d", petsIn(p), w.poolPetCount(p), g0, p.char.Gold)
		}
		w.handleCloneAndWarpCmd(p, "/petfetch 9")
		w.handleCloneAndWarpCmd(p, "/petfetch 0")
		if petsIn(p) != 1 || w.poolPetCount(p) != 2 {
			t.Error("没有那一只：不该动")
		}
		// 宠物栏满了：领不回、也不丢东西
		for _, f := range fillers[:4] {
			w.addPet(p, f)
		}
		before := w.poolPetCount(p)
		w.handleCloneAndWarpCmd(p, "/petfetch 1")
		if w.poolPetCount(p) != before || petsIn(p) != 5 {
			t.Error("宠物栏满了不该领回")
		}
		// 骑乘中、战斗中、钱不够：寄放都拒绝
		p.pets.Ride = 2
		w.handleCloneAndWarpCmd(p, "/petstore 3")
		if p.pets.Pets[2] == nil || w.poolPetCount(p) != before {
			t.Error("骑乘中的宠物不能寄放")
		}
		p.pets.Ride = -1
		p.fight = &fight{}
		w.handleCloneAndWarpCmd(p, "/petstore 3")
		if p.pets.Pets[2] == nil || w.poolPetCount(p) != before {
			t.Error("战斗中不能寄放")
		}
		p.fight = nil
		p.char.Gold = 10
		w.handleCloneAndWarpCmd(p, "/petstore 3")
		if p.pets.Pets[2] == nil || w.poolPetCount(p) != before {
			t.Error("钱不够寄放费不能寄放")
		}
	})
	// 不是单机版就不处理（指令照样被吃掉，不会当聊天说出去）
	w.Do(func() {
		p := w.players[id]
		w.PrivateServer = false
		p.char.Gold = 100000
		n := w.poolPetCount(p)
		cl.take()
		if !w.handleCloneAndWarpCmd(p, "/petstore 3") || !w.handleCloneAndWarpCmd(p, "/petpool") || w.poolPetCount(p) != n {
			t.Error("非单机版不该处理")
		}
		if _, ok := find[*proto.PetPool](cl.take()); ok {
			t.Error("非单机版不回清单")
		}
		w.PrivateServer = true
	})
}

// /itemstore <名字>、/itemfetch <名字> [件数]：灵石（任务道具类）也存取得了；每件寄放 50 石币、取回免费；先存的先取；道具栏满了、寄放栏满了、石币不够都停并说原因。
func TestItemStoreFetchCmd(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := petOwner(t, w, db, "itemstore_cmd", 100, 60)
	id := int(c.ID)
	for range 3 {
		giveItem(w, id, 19625) // 地灵石
	}
	giveItem(w, id, 19626) // 水灵石
	count := func(p *entity, name string) int {
		n := 0
		for i := 9; i < len(p.inv); i++ {
			if p.inv[i] != nil && w.itemName(p.inv[i]) == name {
				n++
			}
		}
		return n
	}
	var stone *Item
	w.Do(func() { stone = w.newItem(w.game.Items[19626]) })
	w.Do(func() {
		p := w.players[id]
		p.char.Gold = 10000
		w.handleCloneAndWarpCmd(p, "/itemstore 地灵")
		if count(p, "地灵石") != 3 || w.poolItemCount(p) != 0 {
			t.Fatal("名字要一模一样（「地灵」不是「地灵石」）：不该存")
		}
		w.handleCloneAndWarpCmd(p, "/itemstore 地灵石")
		pool := w.poolItems(p)
		if count(p, "地灵石") != 0 || count(p, "水灵石") != 1 || len(pool) != 3 || p.char.Gold != 10000-3*psStorageItemFee {
			t.Fatalf("同名的都存、别的不动、每件 %d 石币：背包地灵石 %d 水灵石 %d、寄放 %d 件、石币 %d", psStorageItemFee, count(p, "地灵石"), count(p, "水灵石"), len(pool), p.char.Gold)
		}
		w.handleCloneAndWarpCmd(p, "/itemfetch 地灵石 2")
		if count(p, "地灵石") != 2 || w.poolItemCount(p) != 1 || p.char.Gold != 10000-3*psStorageItemFee {
			t.Errorf("取回 2 件、免费：背包 %d、寄放 %d、石币 %d", count(p, "地灵石"), w.poolItemCount(p), p.char.Gold)
		}
		w.handleCloneAndWarpCmd(p, "/itemfetch 地灵石")
		if count(p, "地灵石") != 3 || w.poolItemCount(p) != 0 {
			t.Error("不写件数 = 全部取回")
		}
		w.handleCloneAndWarpCmd(p, "/itemfetch 地灵石")
		w.handleCloneAndWarpCmd(p, "/itemfetch 没有的东西 3")
		// 钱不够寄放费：停在那一件
		p.char.Gold = psStorageItemFee + 10
		w.handleCloneAndWarpCmd(p, "/itemstore 地灵石")
		if count(p, "地灵石") != 2 || w.poolItemCount(p) != 1 {
			t.Errorf("钱只够存 1 件：背包 %d、寄放 %d", count(p, "地灵石"), w.poolItemCount(p))
		}
		// 寄放栏满了：停
		p.char.Gold = 100000
		for w.poolItemCount(p) < maxPoolItems {
			setPoolItems(w, p, append(w.poolItems(p), stone))
		}
		w.handleCloneAndWarpCmd(p, "/itemstore 地灵石")
		if count(p, "地灵石") != 2 || w.poolItemCount(p) != maxPoolItems {
			t.Error("寄放栏满了不该存")
		}
		// 战斗中不处理；不是单机版不处理
		n := w.poolItemCount(p)
		p.fight = &fight{}
		w.handleCloneAndWarpCmd(p, "/itemfetch 水灵石 1")
		p.fight = nil
		w.PrivateServer = false
		w.handleCloneAndWarpCmd(p, "/itemfetch 水灵石 1")
		w.PrivateServer = true
		if w.poolItemCount(p) != n {
			t.Error("战斗中、非单机版不处理")
		}
	})
}
