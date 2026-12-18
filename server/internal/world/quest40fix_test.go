package world

import (
	"strings"
	"testing"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 4.0 任务卡关修正（2026-11-27）：
//  1. 地城古瓜（jobdaily 39）补原版缺的欧司马（ENDEV 99）、雅修（尼斯特产、ENDEV 100），add80/eden2/fight40.create；
//  2. 风城小猪（jobdaily 43）伊塔的 CHANGEBBI / MYBBI（npcs.go changeBBI），变成小猪后小猪肯尔认 BBI=100821 放行。

// exClickThrough 一路按下去（是 → 下一页 → OK），直到没有窗口；回传途中所有窗口的文字。
func exClickThrough(t *testing.T, w *World, cl *fakeClient, id int, n *entity, win *proto.NpcWindow) string {
	t.Helper()
	var sb strings.Builder
	for i := 0; win != nil && i < 12; i++ {
		sb.WriteString(win.Text)
		btn := BtnOK
		switch {
		case win.Buttons&BtnYes != 0:
			btn = BtnYes
		case win.Buttons&BtnNext != 0:
			btn = BtnNext
		case win.Buttons&BtnOK == 0:
			return sb.String()
		}
		if btn == BtnOK && win.Seq == seqExStart {
			w.NpcWindowReply(id, n.id, win.Seq, btn, "")
			cl.take()
			return sb.String()
		}
		win, _ = exReply(w, cl, id, n, win, btn)
	}
	return sb.String()
}

func kugaPets(w *World, id int) (baby, grown int) {
	exChar(w, id, func(e *entity) {
		for _, p := range e.pets.Pets {
			if p == nil {
				continue
			}
			switch {
			case p.TempNo == 913 && !p.EventPet:
				baby++
			case p.TempNo == 914 && p.EventPet:
				grown++
			}
		}
	})
	return
}

// 欧司马：在加加道场百人之后的大厅（3008），NOWEV 99 带着 1 级古瓜（汉斯给的，非任务宠）→ 交出古瓜、ENDEV 99；
// 接着姆罗伊（原有资料）就认 ENDEV=99 给 100 级古瓜（任务宠）、开 NOWEV 100。
func TestKugaOsma(t *testing.T) {
	w, db, g := setup(t)
	n := findNPC(t, w, "ExChangeMan", "fight-osma")
	if n.floor != 3008 || n.x != 28 || n.y != 26 {
		t.Fatalf("欧司马应在加加道场大厅 3008 (28,26)：%d (%d,%d)", n.floor, n.x, n.y)
	}
	if f := g.Floors[3008]; !g.Tiles.Walkable(f, n.x, n.y) {
		t.Error("欧司马站的格子应是地板")
	}
	if npcRequiredEra(n.npc) != Era40 {
		t.Errorf("欧司马应归 4.0 纪元：%s", n.npc.Source)
	}
	c, cl := besideNPC(t, w, db, "kuga_osma", n)
	id := int(c.ID)
	exChar(w, id, func(e *entity) {
		e.char.Level = 105
		e.setEventDone(98)
		e.setEventDone(103)
		e.setEventNow(99)
	})

	// 没带古瓜：说明，不给过
	win, _ := exTalk(w, cl, id, n)
	if win == nil || !strings.Contains(win.Text, "把他带来") {
		t.Fatalf("没带古瓜应叫人带来：%+v", win)
	}
	exReply(w, cl, id, n, win, BtnYes)
	var done bool
	exChar(w, id, func(e *entity) { done = e.eventDone(99) })
	if done {
		t.Fatal("没带古瓜不该过 99")
	}

	exChar(w, id, func(e *entity) { w.exGetPet(e, "1816", 1) }) // 汉斯给的 1 级古瓜（ACCEPT 的 GetPet，非任务宠）
	cl.take()
	if b, _ := kugaPets(w, id); b != 1 {
		t.Fatalf("应带着 1 级古瓜：%d", b)
	}
	win, _ = exTalk(w, cl, id, n)
	if win == nil || win.Seq != seqExAccMain || !strings.Contains(win.Text, "尼斯老头") {
		t.Fatalf("带着古瓜应显示 AcceptMsg：%+v", win)
	}
	text := exClickThrough(t, w, cl, id, n, win)
	if !strings.Contains(text, "姆罗伊") {
		t.Errorf("道谢应提到姆罗伊：%s", text)
	}
	var now bool
	exChar(w, id, func(e *entity) { done, now = e.eventDone(99), e.eventNow(99) })
	if b, _ := kugaPets(w, id); b != 0 || !done || now {
		t.Fatalf("应交出 1 级古瓜、99 做完：baby=%d done=%v now=%v", b, done, now)
	}

	// 姆罗伊（猜谜三兄弟的家 12 楼）：LV>100&ENDEV=99 的 REQUEST 给 100 级古瓜、开 100。
	// 原资料摆在 830（孤立的 12 楼复本，没有楼梯也没有传送员进得去），g40a 实测卡住后搬到卡鲁它那那座塔的 12 楼 850。
	m := findNPC(t, w, "ExChangeMan", "fight-muruei")
	if m.floor != 850 || m.x != 23 || m.y != 14 {
		t.Fatalf("姆罗伊应在卡鲁它那猜谜塔 12 楼 850 (23,14)：%d (%d,%d)", m.floor, m.x, m.y)
	}
	if f := g.Floors[850]; !g.Tiles.Walkable(f, m.x, m.y) && !g.Tiles.Walkable(f, m.x+1, m.y) {
		t.Error("姆罗伊旁边应站得到人")
	}
	w.Do(func() { w.placeOnFloor(w.players[id], m.floor, m.x+1, m.y, 2) })
	cl.take()
	win, _ = exTalk(w, cl, id, m)
	if win == nil || win.Seq != seqExReqMain {
		t.Fatalf("姆罗伊应给古瓜（REQUEST）：%+v", win)
	}
	exClickThrough(t, w, cl, id, m, win)
	exChar(w, id, func(e *entity) { now = e.eventNow(100) })
	if _, gr := kugaPets(w, id); gr != 1 || !now {
		t.Fatalf("姆罗伊应给 100 级古瓜、100 进行中：grown=%d now=%v", gr, now)
	}
}

// 雅修：渔村 24H 大厅（2009），NOWEV 100 花 10 万买尼斯特产（20167）、ENDEV 100；钱不够不卖；
// 特产下线会消失，ENDEV 100 之后身上没有可以再买（不再设旗标）；伊吉欧第二次比武（101）就认得到。
func TestKugaYashu(t *testing.T) {
	w, db, g := setup(t)
	if g.Items[20167] == nil {
		t.Skip("没有尼斯特产")
	}
	n := findNPC(t, w, "ExChangeMan", "fight-yashu")
	if n.floor != psHallFloor || n.x != 25 || n.y != 45 {
		t.Fatalf("雅修应在渔村 24H 大厅 2009 (25,45)：%d (%d,%d)", n.floor, n.x, n.y)
	}
	if f := g.Floors[n.floor]; !g.Tiles.Walkable(f, n.x, n.y) {
		t.Error("雅修站的格子应是地板")
	}
	w.Do(func() {
		for _, o := range w.floors[n.floor] {
			if o != n && o.x == n.x && o.y == n.y {
				t.Errorf("雅修和 %s 叠在同一格", o.name)
			}
		}
	})
	c, cl := besideNPC(t, w, db, "kuga_yashu", n)
	id := int(c.ID)

	// 一般人：只说一句 NomalMainMsg，不开窗口
	if win, _ := exTalk(w, cl, id, n); win != nil {
		t.Fatalf("没接任务不该卖：%+v", win)
	}

	exChar(w, id, func(e *entity) {
		e.char.Level = 105
		e.char.Gold = 50000
		e.setEventDone(99)
		e.setEventNow(100)
	})
	win, _ := exTalk(w, cl, id, n)
	if win == nil || win.Seq != seqExAccMain || !strings.Contains(win.Text, "  100000石币") {
		t.Fatalf("应显示要价 10 万的 AcceptMsg：%+v", win)
	}
	text := exClickThrough(t, w, cl, id, n, win)
	if !strings.Contains(text, "钱好像不够") || exCount(w, id, 20167) != 0 {
		t.Fatalf("钱不够应显示 StoneLessMsg、不给特产：%s", text)
	}

	exChar(w, id, func(e *entity) { e.char.Gold = 150000 })
	win, _ = exTalk(w, cl, id, n)
	exClickThrough(t, w, cl, id, n, win)
	var done, now bool
	var gold int
	exChar(w, id, func(e *entity) { done, now, gold = e.eventDone(100), e.eventNow(100), e.char.Gold })
	if exCount(w, id, 20167) != 1 || !done || now || gold != 50000 {
		t.Fatalf("应付 10 万拿到尼斯特产、100 做完：items=%d done=%v now=%v gold=%d", exCount(w, id, 20167), done, now, gold)
	}

	// 身上有特产：只提醒
	win, _ = exTalk(w, cl, id, n)
	if win == nil || win.Seq != seqExStart || !strings.Contains(win.Text, "已经交给你") {
		t.Fatalf("有特产时应只提醒：%+v", win)
	}
	exReply(w, cl, id, n, win, BtnYes)

	// 下线丢了：再买一包
	exChar(w, id, func(e *entity) {
		for i, it := range e.inv {
			if it != nil && it.ID == 20167 {
				e.inv[i] = nil
			}
		}
		e.char.Gold = 100000
	})
	win, _ = exTalk(w, cl, id, n)
	if win == nil || !strings.Contains(win.Text, "不见了") {
		t.Fatalf("特产丢了应能再买：%+v", win)
	}
	exClickThrough(t, w, cl, id, n, win)
	exChar(w, id, func(e *entity) { gold = e.char.Gold })
	if exCount(w, id, 20167) != 1 || gold != 0 {
		t.Fatalf("再买应付 10 万拿到特产：items=%d gold=%d", exCount(w, id, 20167), gold)
	}

	// 伊吉欧第二次比武（101 REQUEST：ITEM=20167&LV>100&EVPET>0-914&ENDEV=100）
	exChar(w, id, func(e *entity) { w.exGetPet(e, "1818", 0) }) // 姆罗伊给的 100 级古瓜（REQUEST 的 GetPet，任务宠）
	eg := findNPC(t, w, "ExChangeMan", "fight-eigior")
	w.Do(func() { w.placeOnFloor(w.players[id], eg.floor, eg.x+1, eg.y, 2) })
	cl.take()
	if win, _ := exTalk(w, cl, id, eg); win == nil || win.Seq != seqExReqMain || !strings.Contains(win.Text, "好久不见") {
		t.Fatalf("买到特产后伊吉欧应开第二次比武（101）：%+v", win)
	}
}

// 伊塔（eden3/karo/etar，NEWWARPMAN）：NOWEV 113 按"是"→ CHANGEBBI:100821 变小猪（骑着的先落马、通知看得到的人）；
// 小猪肯尔（eden3/pig/ken）认 BBI=100821 与不可思议的贝壳放行进小猪森林 7452；下线重上变回原形；
// 任务做完（ENDEV 113）再找伊塔是 MYBBI 变回原形；拿着弓变不了身。
func TestEtarChangeBBI(t *testing.T) {
	w, db, g := setup(t)
	etar := findNPC(t, w, "WarpMan", "eden3/karo/etar")
	ken := findNPC(t, w, "WarpMan", "eden3/pig/ken")
	c, cl := besideNPC(t, w, db, "pig_etar", etar)
	id := int(c.ID)
	exChar(w, id, func(e *entity) {
		e.char.Level = 95
		for _, ev := range []int{4, 81, 112} {
			e.setEventDone(ev)
		}
		e.setEventNow(113)
	})
	slot := givePet(t, w, id, petEnemy(t, g, 1), 5)
	var base int
	exChar(w, id, func(e *entity) {
		e.pets.Ride = slot // 骑着宠物（形象照骑乘算；骑不了的宠物就维持原图）
		w.updateSprite(e)
		base = w.weaponSprite(e)
	})
	cl.take()

	talkEtar := func() *proto.NpcWindow {
		t.Helper()
		w.Talk(id, etar.id)
		win, _ := find[*proto.NpcWindow](cl.take())
		return win
	}

	// 拿着弓：变不了
	var bow *data.ItemDef
	for _, d := range g.Items {
		if d.Type == data.ItemBow && (bow == nil || d.ID < bow.ID) {
			bow = d
		}
	}
	if bow != nil {
		exChar(w, id, func(e *entity) { e.inv[data.SlotArm] = w.newItem(bow) })
		win := talkEtar()
		if win == nil || win.Seq != seqNewWarpMan || !strings.Contains(win.Text, "变身的事就交给我") {
			t.Fatalf("应显示伊塔的变身窗口：%+v", win)
		}
		w.NpcWindowReply(id, etar.id, win.Seq, BtnYes, "")
		msgs := cl.take()
		var sprite int
		exChar(w, id, func(e *entity) { sprite = e.sprite })
		if sprite == 100821 {
			t.Fatal("拿着弓不该变身")
		}
		if m, ok := find[*proto.ChatMsg](msgs); !ok || !strings.Contains(m.Text, "远距离武器") {
			t.Errorf("应说明远距离武器无法变身：%+v", m)
		}
		exChar(w, id, func(e *entity) { e.inv[data.SlotArm] = nil; w.updateSprite(e) })
		cl.take()
	}

	win := talkEtar()
	if win == nil || win.Seq != seqNewWarpMan {
		t.Fatalf("应显示伊塔的变身窗口：%+v", win)
	}
	w.NpcWindowReply(id, etar.id, win.Seq, BtnYes, "")
	msgs := cl.take()
	var sprite, ride int
	exChar(w, id, func(e *entity) { sprite, ride = e.sprite, e.pets.Ride })
	if sprite != 100821 || ride != -1 {
		t.Fatalf("应变成小猪 100821、落马：sprite=%d ride=%d", sprite, ride)
	}
	if os, ok := find[*proto.ObjSprite](msgs); !ok || os.ID != id || os.Sprite != 100821 {
		t.Fatalf("应通知客户端新形象：%+v", os)
	}
	exChar(w, id, func(e *entity) { w.updateSprite(e) }) // 换装备等重算形象时仍维持小猪
	exChar(w, id, func(e *entity) { sprite = e.sprite })
	if sprite != 100821 {
		t.Fatalf("重算形象后仍应是小猪：%d", sprite)
	}
	// 变身后再找伊塔：TALKEVENT2（BBI=100821）
	if win := talkEtar(); win == nil || !strings.Contains(win.Text, "如果要变回原形") {
		t.Fatalf("变身后伊塔应说要变回再来找他：%+v", win)
	}

	// 小猪肯尔：BBI=100821 + 贝壳 → 小猪森林
	giveItem(w, id, 2414)
	w.Do(func() { w.placeOnFloor(w.players[id], ken.floor, ken.x+1, ken.y, 2) })
	cl.take()
	w.Talk(id, ken.id)
	kw, _ := find[*proto.NpcWindow](cl.take())
	if kw == nil || !strings.Contains(kw.Text, "我的兄弟") {
		t.Fatalf("小猪肯尔应认得小猪：%+v", kw)
	}
	w.NpcWindowReply(id, ken.id, kw.Seq, BtnYes, "")
	if ef, ok := find[*proto.EnterFloor](cl.take()); !ok || ef.Floor != 7452 {
		t.Fatalf("应进小猪森林 7452：%+v", ef)
	}
	exChar(w, id, func(e *entity) { sprite = e.sprite })
	if sprite != 100821 {
		t.Fatalf("换楼层后仍应是小猪：%d", sprite)
	}

	// 下线重上：变回原形
	w.Leave(id, cl)
	flushSaves(w)
	saved, _ := db.GetCharacter(t.Context(), c.AccountID, c.ID)
	if saved.Sprite == 100821 {
		t.Fatal("小猪形象不该存进存档")
	}
	cl = &fakeClient{}
	w.Enter(saved, cl)
	self, _ := find[*proto.Self](cl.take())
	if self == nil || self.Sprite == 100821 {
		t.Fatalf("下线重上应变回原形：%+v", self)
	}
	exChar(w, id, func(e *entity) { sprite = e.sprite })
	if sprite == 100821 {
		t.Fatal("重上后不该还是小猪")
	}

	// 任务做完：再变一次小猪（变身的事交给伊塔），再 MYBBI 变回原形
	exChar(w, id, func(e *entity) {
		e.npcBBI = 100821
		w.updateSprite(e)
		e.setEventDone(113)
		e.clearEventNow(113) // 欧弟收莱比时 EndSetFlg 会清掉进行中
		w.placeOnFloor(e, etar.floor, etar.x+1, etar.y, 2)
	})
	cl.take()
	win = talkEtar()
	if win == nil || !strings.Contains(win.Text, "变回原形了") {
		t.Fatalf("任务做完后伊塔应能变回原形：%+v", win)
	}
	w.NpcWindowReply(id, etar.id, win.Seq, BtnYes, "")
	msgs = cl.take()
	exChar(w, id, func(e *entity) { sprite = e.sprite })
	if sprite != base {
		t.Fatalf("MYBBI 应变回原本的形象 %d：%d", base, sprite)
	}
	if os, ok := find[*proto.ObjSprite](msgs); !ok || os.Sprite != base {
		t.Fatalf("变回原形应通知客户端：%+v", os)
	}
}
