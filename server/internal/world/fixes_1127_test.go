package world

import (
	"strings"
	"testing"
)

// 用户 2026-11-27 批准的四处修正：动物园 zoo2 条件、水怪双头叉放宽、水城爱情 A/B 任务日志互斥、圣兽之鳞 3.0 可买。
func TestFixes1127(t *testing.T) {
	w, db, g := setup(t)

	// 1. zoo2 不再要求 NOWEV=71（精灵王做完后是 ENDEV=71）
	for _, list := range g.NPCs {
		for _, n := range list {
			if strings.Contains(n.Source, "eden1/zoo2/") && strings.Contains(n.Arg, "NOWEV=71") {
				t.Errorf("zoo2 还有 NOWEV=71：%s %s", n.Name, n.Source)
			}
		}
	}

	// 2. 两件都做完（ENDEV 88、89）但没拿到双头叉的人，找邬莉叶能拿到
	npc := findNPC(t, w, "ExChangeMan", "ENDEV=88&ENDEV=89&ITEM!=20147")
	ch, cl := besideNPC(t, w, db, "kraken_spear", npc)
	id := int(ch.ID)
	exChar(w, id, func(p *entity) {
		p.char.Level = 100
		p.setEventDone(81)
		p.setEventDone(88)
		p.setEventDone(89)
	})
	if win, _ := exTalk(w, cl, id, npc); win != nil {
		exFinish(w, cl, id, npc, win)
	}
	exChar(w, id, func(p *entity) {
		if !w.hasItem(p, 20147) {
			t.Error("两件都做完、身上没有双头叉，邬莉叶应补给")
		}
		if !p.eventDone(300) {
			t.Error("补给后应记下事件 300（已领过）")
		}
		w.delItems(p, "20147") // 模拟丢掉 / 存银行
	})
	// 丢掉再问，不能再拿（g30 实测原本可以无限刷）
	if win, _ := exTalk(w, cl, id, npc); win != nil {
		exFinish(w, cl, id, npc, win)
	}
	exChar(w, id, func(p *entity) {
		if w.hasItem(p, 20147) {
			t.Error("双头叉只能补给一次")
		}
	})

	// 3. 水城爱情：B 线开始（NOWEV=93）时 A 行不显示「进行中」；A 线（NOWEV=94）时 B 行不显示
	exChar(w, id, func(p *entity) {
		p.setEventDone(92)
		p.setEventNow(93)
		for _, q := range w.questLog(p) {
			if q.Name == "水城爱情故事A" && strings.Contains(q.State, "进行中") {
				t.Error("走 B 线时 A 行不该显示进行中")
			}
		}
		p.clearEventNow(93)
		p.setEventNow(94)
		for _, q := range w.questLog(p) {
			if q.Name == "水城爱情故事B" && strings.Contains(q.State, "进行中") {
				t.Error("走 A 线时 B 行不该显示进行中")
			}
		}
	})

	// 4. 圣兽之鳞在 3.0 任务行商买得到
	found := false
	for _, m := range psQuestMerchants {
		if m.FnName != "PSQuestShop30" {
			continue
		}
		for _, o := range m.Offers {
			for _, it := range o.Items {
				if it == 13085 {
					found = true
				}
			}
		}
	}
	if !found {
		t.Error("3.0 任务行商应卖圣兽之鳞 13085")
	}
}
