package world

import "testing"

// 名字颜色用的转数（用户 2026-11-29）：陪打队友、模拟玩家各自随机 0~5 转，客户端照转生那张表上色；
// 只管显示，不改人物真正的转数（能力照旧）；「照抄本人」的分身照本体的转数。

func TestCloneMateDispTrans(t *testing.T) {
	w, _, _ := setup(t)
	id := mateHero(t, w, "disptr", 30, 25, 28)
	w.Do(func() {
		e := w.players[id]
		e.char.Trans = 2
		w.cloneAdd(e, partyMax-1)
		e.cloneBossMode = true // 头目战配置才是 5 转（名字颜色也是 5 转）；刷怪配置的颜色见 clonepreset_test.go
		w.alignCloneMates(e)
		for _, m := range mates(e) {
			mt := m.cloneMate
			if mt.trans < 1 || mt.trans > 6 {
				t.Fatalf("陪打队友的显示用转数应在 0~5 转（存成 1~6）：%d", mt.trans)
			}
			if got := m.info().Trans; got != cloneMateTrans {
				t.Fatalf("发给客户端的转数应是 5 转：%d", got)
			}
			if m.char.Trans != cloneMateTrans {
				t.Fatalf("队友真正的转数（算能力用）应是 5 转：%d", m.char.Trans)
			}
			// 对齐（升级、换装备后会再叫）不重抽
			old := mt.trans
			w.cloneAlign(e, m)
			if m.cloneMate.trans != old || m.dispTrans != cloneMateTrans+1 {
				t.Fatal("对齐不该重抽名字颜色")
			}
		}
		// 照抄本人：名字颜色照本体；关掉后回到队友原来的
		e.cloneMirror = true
		for _, m := range mates(e) {
			w.cloneAlign(e, m)
			if got := m.info().Trans; got != e.char.Trans {
				t.Fatalf("照抄本人时转数应照本体 %d：%d", e.char.Trans, got)
			}
		}
		e.cloneMirror = false
		for _, m := range mates(e) {
			w.cloneAlign(e, m)
			if got := m.info().Trans; got != cloneMateTrans {
				t.Fatalf("关掉照抄应回到陪打的 5 转：%d", got)
			}
		}
		// 真人玩家不受影响
		if got := e.info().Trans; got != 2 {
			t.Fatalf("玩家自己的转数照人物资料：%d", got)
		}
	})
}

func TestRandDispTransRange(t *testing.T) {
	seen := map[int]bool{}
	for i := 0; i < 2000; i++ {
		v := randDispTrans()
		if v < 1 || v > 6 {
			t.Fatalf("超出范围：%d", v)
		}
		seen[v] = true
	}
	if len(seen) != 6 {
		t.Fatalf("0~5 转六种都该抽得到：%v", seen)
	}
	// 没另设的 NPC 是 0 转（白色）；模拟玩家照 dispTrans
	n := &entity{kind: "npc"}
	if n.info().Trans != 0 {
		t.Fatal("普通 NPC 应是 0 转")
	}
	n.dispTrans = 4
	if n.info().Trans != 3 {
		t.Fatalf("模拟玩家照显示用转数：%d", n.info().Trans)
	}
}
