package world

import (
	"strings"
	"testing"
)

// D4（2026-11-27）：原版资料的台词笔误修正。
//   - 裘恩斯（eden3/prince/jones）「身上有裘恩斯信」那段条件原写 ITEM=20574（比吉斯的信，被前一段 ACCEPT 先吃掉，永远到不了），
//     改成 20575（裘恩斯的信）：换到信之后再对话听得到「伊甸在那里」的提示。
//   - 比丝、莱多（eden3/pig/bess、raido）「得莱比后对话」条件 ENDEV=121NOWEV=113 少了 &（atoi 只读到 121，等于没检查 NOWEV=113），
//     补上之后只在任务进行中带着莱比时才说，任务做完就回一般台词。
func TestNpcTypoFixesD4(t *testing.T) {
	w, db, g := setup(t)

	jones := findNPC(t, w, "ExChangeMan", "eden3/prince/jones")
	c, cl := besideNPC(t, w, db, "jones", jones)
	id := int(c.ID)
	exChar(w, id, func(p *entity) {
		p.char.Level = 100
		for _, ev := range []int{4, 81, 112, 113} {
			p.setEventDone(ev)
		}
		p.setEventNow(114)
	})
	giveItem(w, id, 20575)
	if win, msgs := exTalk(w, cl, id, jones); win == nil || !strings.Contains(win.Text, "伊甸在那里") {
		t.Fatalf("带着裘恩斯的信再找裘恩斯，应说王子在伊甸：%+v / %s", win, fmtMsgs(msgs))
	}

	var raby *Pet
	for _, en := range g.Battle.Enemies {
		if en.TempNo == 966 {
			w.Do(func() { raby = w.petFromEnemy(en) })
			break
		}
	}
	if raby == nil {
		t.Skip("没有莱比（模板 966）")
	}
	for _, file := range []string{"eden3/pig/bess", "eden3/pig/raido"} {
		n := findNPC(t, w, "ExChangeMan", file)
		name := strings.ReplaceAll(file, "/", "_")
		c, cl := besideNPC(t, w, db, name, n)
		id := int(c.ID)
		pet := *raby
		pet.Owner = c.ID
		exChar(w, id, func(p *entity) {
			p.char.Level = 100
			for _, ev := range []int{4, 81, 112, 121} {
				p.setEventDone(ev)
			}
			p.setEventNow(113)
			w.addPet(p, &pet)
		})
		giveItem(w, id, 2414)
		if win, msgs := exTalk(w, cl, id, n); win == nil || !strings.Contains(win.Text, "莱比") {
			t.Fatalf("%s：任务进行中带着莱比应说得莱比后的话：%+v / %s", file, win, fmtMsgs(msgs))
		}
		exChar(w, id, func(p *entity) {
			p.clearEventNow(113)
			p.setEventDone(113)
		})
		if win, _ := exTalk(w, cl, id, n); win != nil && strings.Contains(win.Text, "要常回来看我们") {
			t.Fatalf("%s：任务做完（NOWEV=113 没了）不该再说得莱比后的话：%+v", file, win)
		}
	}
}
