package world

import (
	"testing"

	"sa/server/internal/proto"
)

// 手动指挥的队友打谁由玩家定：先替队友下了指令、本体后下攻击，本体的目标不会把队友的目标改掉（集火只在自动时带着队友）；
// 自动让路的回合照自动一样跟着本体集火。
func TestSquadFocusFireOnlyWhenNotManual(t *testing.T) {
	w, e, room, cl := squadSetup(t, true)
	slots := squadSlots(w, e)
	squadCommandAll(w, e, slots, "attack", 17)
	ownerCommands(w, e, "attack", 19)
	if n := turnOf(w, room); n != 1 {
		t.Fatalf("应已结算：%d", n)
	}
	msgs := cl.take()
	for _, s := range slots {
		if tg, ok := actedOn(msgs, s); !ok || tg[0] != 17 {
			t.Fatalf("手动队友 %d 该打自己选的 17，不被本体的 19 改掉：%v %v", s, tg, ok)
		}
	}
	// 让路的回合：队友由 AI 补，本体打 15，输出队友跟着打 15
	w.BattleSquadMode(e.id, false, true)
	ownerCommands(w, e, "attack", 15)
	if n := turnOf(w, room); n != 2 {
		t.Fatalf("应已结算：%d", n)
	}
	msgs = cl.take()
	for _, s := range slots {
		if tg, ok := actedOn(msgs, s); !ok || tg[0] != 15 {
			t.Fatalf("让路的回合队友 %d 应集火本体的 15：%v %v", s, tg, ok)
		}
	}
	w.Do(func() { w.abandonBattle(e) })
}

// 队友资料什么时候送：开战时、点开关时各一次；手动时每回合再送（宠物与气在变）；全自动时每回合不送，默认战斗不多占流量。
func TestSquadInfoPerTurnOnlyWhenManual(t *testing.T) {
	w, e, room, cl := squadSetup(t, false)
	ownerCommands(w, e, "guard", -1)
	if n := turnOf(w, room); n != 1 {
		t.Fatalf("自动时下完本体就结算：%d", n)
	}
	if _, ok := find[*proto.BattleSquad](cl.take()); ok {
		t.Fatalf("全自动时每回合不该再送队友资料")
	}
	w.BattleSquadMode(e.id, true, false)
	if sq, ok := find[*proto.BattleSquad](cl.take()); !ok || !sq.Manual {
		t.Fatalf("点开关后应回送带新开关的资料")
	}
	ownerCommands(w, e, "guard", -1)
	squadCommandAll(w, e, squadSlots(w, e), "guard", -1)
	if n := turnOf(w, room); n != 2 {
		t.Fatalf("手动下完应结算：%d", n)
	}
	if _, ok := find[*proto.BattleSquad](cl.take()); !ok {
		t.Fatalf("手动时每回合重送队友资料")
	}
	w.Do(func() { w.abandonBattle(e) })
}
