package world

import "testing"

// 猜谜三兄弟：用户 2026-11-27 决定金布伊不用练到 77 级，1 级带着就能向伊那多换「猜谜大师入门证」(2753)。
func TestQuizKinbuiLevel1(t *testing.T) {
	w, db, g := setup(t)
	npc := findNPC(t, w, "ExChangeMan", "PET>0-12")
	char, cl := besideNPC(t, w, db, "quiz_lv1", npc)
	id := int(char.ID)
	exChar(w, id, func(p *entity) { p.setEventDone(44) })
	givePet(t, w, id, enemyOfTemp(t, g, 12), 1)
	win, _ := exTalk(w, cl, id, npc)
	if win != nil {
		exFinish(w, cl, id, npc, win)
	}
	exChar(w, id, func(p *entity) {
		if !w.hasItem(p, 2753) {
			t.Fatal("1 级金布伊应该就能换到猜谜大师入门证")
		}
	})
}
