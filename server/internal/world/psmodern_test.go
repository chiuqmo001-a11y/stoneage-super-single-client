package world

import (
	"sa/server/internal/proto"
)

// psmodern_test.go：找 NPC、取最后一个 NPC 窗口的小工具（别的测试共用）。

func psFindNPC(w *World, fn string) *entity {
	var n *entity
	w.Do(func() {
		for _, o := range w.floors[psHallFloor] {
			if o.npc != nil && o.npc.Function == fn {
				n = o
			}
		}
	})
	return n
}

func lastWin(cl *fakeClient) *proto.NpcWindow {
	var last *proto.NpcWindow
	for _, m := range cl.take() {
		if nw, ok := m.(*proto.NpcWindow); ok {
			last = nw
		}
	}
	return last
}
