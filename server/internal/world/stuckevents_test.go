package world

import (
	"sort"
	"testing"
)

// 旧档残留「已完成又进行中」：只清会被 exEndFlags 切换 bug 弄乱的事件（成人礼 4 在内），其他编号不动。
func TestFixStuckAcceptEvents(t *testing.T) {
	w, db, g := setup(t)
	evs := stuckAcceptEvents(g)
	if !evs[4] {
		t.Fatalf("成人礼（4）应在名单里")
	}
	var list []int
	for ev := range evs {
		list = append(list, ev)
	}
	sort.Ints(list)
	t.Logf("名单 %d 个：%v", len(list), list)
	other := -1
	for ev := 1; ev < 300; ev++ {
		if !evs[ev] {
			other = ev
			break
		}
	}
	ch, _ := enterPlayer(t, w, db, "stuckev", 100000, 10)
	id := int(ch.ID)
	exChar(w, id, func(p *entity) {
		p.setEventDone(4)
		p.setEventNow(4)
		p.setEventDone(other)
		p.setEventNow(other)
		if n := w.fixStuckAcceptEvents(p); n != 1 {
			t.Errorf("应清 1 个，实际 %d", n)
		}
		if p.eventNow(4) || !p.eventDone(4) {
			t.Error("成人礼应只剩已完成")
		}
		if !p.eventNow(other) || !p.eventDone(other) {
			t.Errorf("名单外的 %d 不该动", other)
		}
	})
}
