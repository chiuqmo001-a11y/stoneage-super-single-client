package world

import (
	"strconv"
	"strings"
	"sync"

	"sa/server/internal/data"
)

// 一次性修补：exEndFlags 曾经把交任务时的「清掉进行中」改成「切换」（2026-11-27 已修正，见 exchangeman.go）。
// 那段期间，不先接就直接交的任务（ACCEPT 段的 EVENT 不要求 NOWEV=自己、EndSetFlg 却含自己）会同时留下
// 「已完成」和「进行中」，任务日志就一直挂着「进行中」。上线时把这些任务的「进行中」清掉。
// 只碰会被那个 bug 弄乱的编号，其他「已完成又进行中」的组合（原版资料本来就可能这样）不动。

var (
	stuckAcceptOnce sync.Once
	stuckAcceptEvs  map[int]bool
)

// stuckAcceptEvents 从 NPC 资料找出「交任务不要求先接、交完设自己为已完成」的事件编号。
func stuckAcceptEvents(g *data.Game) map[int]bool {
	stuckAcceptOnce.Do(func() {
		stuckAcceptEvs = map[int]bool{}
		for _, list := range g.NPCs {
			for _, n := range list {
				if !strings.Contains(n.Arg, "EventEnd") {
					continue
				}
				for _, b := range strings.Split(n.Arg, "EventEnd") {
					if t, _ := data.ArgField(b, "TYPE"); t != "ACCEPT" {
						continue
					}
					no, ok := data.ArgField(b, "EventNo")
					ev := data.Atoi(no)
					if !ok || ev <= 0 {
						continue
					}
					end, ok := data.ArgField(b, "EndSetFlg")
					if !ok {
						continue
					}
					self := false
					for _, f := range strings.Split(end, ",") {
						if data.Atoi(f) == ev {
							self = true
						}
					}
					cond, _ := data.ArgField(b, "EVENT")
					if self && !strings.Contains(cond, "NOWEV="+strconv.Itoa(ev)) {
						stuckAcceptEvs[ev] = true
					}
				}
			}
		}
	})
	return stuckAcceptEvs
}

// fixStuckAcceptEvents 上线时清掉上面那些事件「已完成又进行中」里的「进行中」；回传清了几个。
func (w *World) fixStuckAcceptEvents(e *entity) int {
	n := 0
	for ev := range stuckAcceptEvents(w.game) {
		if e.eventDone(ev) && e.eventNow(ev) {
			e.clearEventNow(ev)
			n++
		}
	}
	return n
}
