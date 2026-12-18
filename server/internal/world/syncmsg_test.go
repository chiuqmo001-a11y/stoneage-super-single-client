package world

import (
	"strings"
	"testing"

	"sa/server/internal/proto"
	"sa/server/internal/store"
)

// 资料同步走正式讯息（proto/messages.json），不再把「【状态总览同步|…】」这类文字塞进聊天栏给客户端解析（2026-11-27）。
func TestSyncMessagesNotChatText(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.Rules.ExpRate = 20
	w.Rules.BattleSpeed = 5
	c, cl := enterPlayer(t, w, db, "sync_msg", 100000, 50)
	id := int(c.ID)
	w.Do(func() {})
	login := cl.take()

	// 上线：StatusSync（携带上限、纪元）与 EraSync；横幅照样给玩家看，但不带 |ERA=…| 标签
	ov, ok := find[*proto.StatusSync](login)
	if !ok {
		t.Fatal("上线应送 StatusSync")
	}
	if ov.MaxGold != maxGold(0) || ov.ExpX10 != 200 || ov.BspeedX10 != 50 || ov.Era < 1 || ov.EraName == "" {
		t.Errorf("StatusSync 栏位不对：%+v", ov)
	}
	era, ok := find[*proto.EraSync](login)
	if !ok || era.Era != ov.Era {
		t.Errorf("上线应送 EraSync（纪元 %d）：%+v", ov.Era, era)
	}
	text := fmtMsgs(login)
	if !strings.Contains(text, "【当前纪元:") || !strings.Contains(text, "石器时代我的家，大家都要爱护她！") {
		t.Errorf("纪元横幅是给玩家看的，要留着：%s", text)
	}
	for _, tag := range []string{"ERA=", "DEX=", "MAXGOLD", "状态总览同步", "图鉴同步"} {
		if strings.Contains(text, tag) {
			t.Errorf("聊天文字里不该再有同步标签 %q：%s", tag, text)
		}
	}

	// /pokedex_sync：PokedexSync，编号排好序
	w.Do(func() {
		p := w.players[id]
		dex := w.loadPokedex(p)
		clear(dex)
		dex[300], dex[12] = "甲", "乙"
		w.savePokedex(p)
	})
	cl.take()
	w.Chat(id, "near", "/pokedex_sync", 0, 0)
	msgs := cl.take()
	pd, ok := find[*proto.PokedexSync](msgs)
	if !ok || len(pd.IDs) != 2 || pd.IDs[0] != 12 || pd.IDs[1] != 300 || pd.Era != ov.Era {
		t.Errorf("PokedexSync 不对：%+v", pd)
	}
	if s := fmtMsgs(msgs); s != "" {
		t.Errorf("/pokedex_sync 不该再送聊天文字：%s", s)
	}

	// 原地遇敌开关：StayEncount（客户端不再比对「恶魔宝石模式已开启」等句子）
	stay := func(cmd string) (bool, bool) {
		cl.take()
		w.Chat(id, "near", cmd, 0, 0)
		m, ok := find[*proto.StayEncount](cl.take())
		return m != nil && m.On, ok
	}
	w.Do(func() { w.placeOnFloor(w.players[id], psHallFloor, 13, 25, 0) })
	if on, ok := stay("/eo on"); !ok || on {
		t.Errorf("室内不是遇敌区域，/eo on 应回 StayEncount{false}（收到 %v %v）", ok, on)
	}
	w.Do(func() { w.placeOnFloor(w.players[id], 100, 620, 460, 0) })
	if on, ok := stay("/eo on"); !ok || !on {
		t.Errorf("遇敌区域 /eo on 应回 StayEncount{true}（收到 %v %v）", ok, on)
	}
	if on, ok := stay("/eo off"); !ok || on {
		t.Errorf("/eo off 应回 StayEncount{false}（收到 %v %v）", ok, on)
	}
}

// 培育大师主选单每页最多 6 项（红线 8），宠物图鉴改从 ESC 菜单 / /pokedex 看。
func TestPetTrainMenuAtMostSix(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	c, cl := enterPlayer(t, w, db, "train_menu", 100000, 50)
	id := int(c.ID)
	var n *entity
	for _, e := range w.floors[psHallFloor] {
		if e.npc != nil && e.npc.Function == "PSPetTrain" {
			n = e
		}
	}
	if n == nil {
		t.Fatal("大厅里没有宠物培育大师")
	}
	w.Do(func() { w.placeOnFloor(w.players[id], psHallFloor, n.x, n.y+1, 0) })
	cl.take()
	w.Talk(id, n.id)
	win, ok := find[*proto.ShopWindow](cl.take())
	if !ok {
		t.Fatal("培育大师没有开窗口")
	}
	if len(win.Items) < 1 || len(win.Items) > PetSlots { // 第一层是「你的宠物」清单：一只宠物一行，最多宠物栏那么多行
		t.Errorf("培育大师第一层是你的宠物，要 1..%d 行，现在 %d 行：%+v", PetSlots, len(win.Items), win.Items)
	}
	for _, it := range win.Items {
		if strings.Contains(it.Name, "宠物图鉴") || strings.Contains(it.Info, "宠物图鉴") {
			t.Errorf("宠物图鉴已移出培育大师：%+v", it)
		}
	}
}

// 宠物邮件已删：旧存档里还在外面的邮件宠物上线时收回，带着的道具回道具栏；名片匣栏位原样保留不动。
func TestLegacyAwayPetReturnsOnLogin(t *testing.T) {
	w, db, g := setup(t)
	c0, _ := petOwner(t, w, db, "away_src", 10, 60)
	slot := givePet(t, w, int(c0.ID), petEnemy(t, g, 1), 5)
	var pets string
	w.Do(func() {
		p := w.players[int(c0.ID)]
		pt := p.pets.Pets[slot]
		pt.Away = true
		pt.MailItem = &Item{ID: 1, Pile: 1}
		pets = p.pets.String()
	})
	acc, _ := db.CreateAccount(t.Context(), "away_dst", "pw", "")
	ch, err := db.CreateCharacter(t.Context(), store.Character{AccountID: acc.ID, Name: "away_dst", Sprite: 100000, Level: 10,
		Floor: 1000, X: 47, Y: 82, Pets: pets, AddressBook: `[{"id":1,"name":"旧名片"}]`})
	if err != nil {
		t.Fatal(err)
	}
	cl := &fakeClient{}
	w.Enter(ch, cl)
	w.Do(func() {
		e := w.players[int(ch.ID)]
		pt := e.pets.Pets[slot]
		if pt == nil || pt.Away || pt.MailItem != nil {
			t.Fatalf("旧档的邮件宠物上线应收回：%+v", pt)
		}
		found := false
		for _, it := range e.inv {
			if it != nil && it.ID == 1 {
				found = true
			}
		}
		if !found {
			t.Error("邮件宠物带着的道具应回到道具栏")
		}
		if e.char.AddressBook != `[{"id":1,"name":"旧名片"}]` {
			t.Errorf("名片匣栏位应原样保留：%q", e.char.AddressBook)
		}
	})
	for _, m := range cl.take() {
		if pl, ok := m.(*proto.Pets); ok {
			for _, p := range pl.Pets {
				if p.State == "mail" {
					t.Errorf("宠物状态不该再有 mail：%+v", p)
				}
			}
		}
	}
}
