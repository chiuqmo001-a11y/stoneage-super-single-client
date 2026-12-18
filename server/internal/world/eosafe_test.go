package world

import (
	"strings"
	"testing"
	"time"
)

// 外挂的「危险时停止遇敌」开关（/eo safe 0|1，2026-11-29 用户要能取消自动停遇敌）：
// 默认开着——耐久力低于 20% 时服务端自动关原地遇敌并说一声；关掉之后不再自动关，照常开下一场。指令本身不改变原地遇敌是开是关。
func TestEoSafeSwitch(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := enterPlayer(t, w, db, "eosafe", 100000, 140)
	id := int(c.ID)
	prep := func() {
		w.Do(func() {
			e := w.players[id]
			w.placeOnFloor(e, 100, 620, 460, 0) // 遇敌区
			e.stay = true
			e.lastBattleEnd = time.Now().Add(-time.Minute)
			e.stayHoldUntil = time.Time{}
			e.visualHold = false
			maxHP, _ := w.maxHPMP(e)
			e.char.HP = max(1, maxHP/10) // 一成血
			cl.take()
		})
	}
	// 默认：自动关
	prep()
	w.Do(func() {
		e := w.players[id]
		if e.staySafeOff {
			t.Fatal("预设应开着保护")
		}
		w.tickStayEncount()
		if e.stay || e.fight != nil {
			t.Errorf("耐久力低于 20%% 应自动关原地遇敌、不开战：stay=%v fight=%v", e.stay, e.fight != nil)
		}
	})
	if txt := fmtMsgs(cl.take()); !strings.Contains(txt, "耐久力低于 20%") {
		t.Errorf("应说明为什么停：%s", txt)
	}
	// 关掉保护：不自动关
	prep()
	w.Chat(id, "near", "/eo safe 0", 0, 0)
	w.Do(func() {
		e := w.players[id]
		if !e.staySafeOff || !e.stay {
			t.Fatalf("/eo safe 0 应关掉保护、不动原地遇敌的开关：safeOff=%v stay=%v", e.staySafeOff, e.stay)
		}
		w.tickStayEncount()
		if !e.stay {
			t.Error("保护关掉后，耐久力低也不该自动关原地遇敌")
		}
		if e.fight != nil { // 这一下可能真的遇到敌人开战了：结束掉，免得影响后面
			w.endBattle(e.fight.room, 0)
		}
	})
	if txt := fmtMsgs(cl.take()); strings.Contains(txt, "耐久力低于 20%") {
		t.Errorf("保护关掉后不该再说自动停止：%s", txt)
	}
	// 再打开：恢复自动关
	prep()
	w.Chat(id, "near", "/eo safe 1", 0, 0)
	w.Do(func() {
		e := w.players[id]
		if e.staySafeOff || !e.stay {
			t.Fatalf("/eo safe 1 应恢复保护、不动原地遇敌的开关：safeOff=%v stay=%v", e.staySafeOff, e.stay)
		}
		w.tickStayEncount()
		if e.stay {
			t.Error("保护恢复后，耐久力低应自动关原地遇敌")
		}
	})
}
