package world

import (
	"testing"

	"sa/server/internal/proto"
)

// 3.0 伊甸的战斗 NPC（资料缺 .template，data/npc.go 补上 NPCEnemy）：照参数开打，打赢照 warpfl 传送。
func TestEden30NpcEnemies(t *testing.T) {
	cases := []struct {
		name, arg string
		prep      func(p *entity)
		lv        int
		floor     int
	}{
		// 金飞：PC团老大（event81_3f.arg，没有 NEWEVENT 条件）→ 5580 (58,20)
		{"PC团老大", "event81_3f.arg", func(p *entity) { p.setEventNow(81) }, 80, 5580},
		// 神秘老人：幻影之界五楼的黑暗精灵王（ENDEV 69..72 + NOWEV 84）→ 60034
		{"黑暗精灵王", "saveking2pk.arg", func(p *entity) {
			for _, ev := range []int{69, 70, 71, 72} {
				p.setEventDone(ev)
			}
			p.setEventNow(84)
		}, 100, 60034},
		// 水怪：克拉肯（item:2414 要带着；LV>90 & ENDEV=81 & NOWEV=88）→ 60213
		{"水怪克拉肯", "ev88_02.arg", func(p *entity) { p.setEventDone(81); p.setEventNow(88) }, 95, 60213},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, db, _ := setup(t)
			n := findNPC(t, w, "NPCEnemy", c.arg)
			ch, cl := besideNPC(t, w, db, "eden_"+c.arg[:4], n)
			id := int(ch.ID)
			w.Do(func() {
				p := w.players[id]
				p.char.Level = c.lv
				c.prep(p)
				if c.arg == "ev88_02.arg" {
					w.addItem(p.inv, w.newItem(w.game.Items[2414]))
				}
			})
			talkYes(t, w, id, cl, n)
			msgs := npcEnemyWin(t, w, id, cl)
			if ef, ok := find[*proto.EnterFloor](msgs); !ok || ef.Floor != c.floor {
				t.Fatalf("%s 打赢应传送到 %d：%+v", c.name, c.floor, ef)
			}
		})
	}
}

// 水怪：副园长巴克（kraken88_08，NEWWARPMAN 的 TALKEVENT3）按"是"后要给小水怪（AddPet:1802）、开事件 89（Event_Now:89）
func TestKrakenBuckGivesBabyKraken(t *testing.T) {
	w, db, _ := setup(t)
	n := findNPC(t, w, "WarpMan", "kraken88_08")
	ch, cl := besideNPC(t, w, db, "eden_buck", n)
	id := int(ch.ID)
	w.Do(func() {
		p := w.players[id]
		p.char.Level = 95
		p.setEventDone(81)
		p.setEventNow(88)
	})
	w.Talk(id, n.id)
	win, ok := find[*proto.NpcWindow](cl.take())
	if !ok || win.Seq != seqNewWarpMan {
		t.Fatalf("应跳出给小水怪的窗口：%+v", win)
	}
	w.NpcWindowReply(id, n.id, win.Seq, BtnYes, "")
	cl.take()
	w.Do(func() {
		p := w.players[id]
		if !p.eventNow(89) {
			t.Errorf("应开事件 89（进行中）")
		}
		got := false
		for _, pt := range p.pets.Pets {
			if pt != nil && pt.TempNo == 908 && !pt.EventPet {
				got = true
			}
		}
		if !got {
			t.Errorf("应拿到小水怪（模板 908、一般宠物）")
		}
	})
}
