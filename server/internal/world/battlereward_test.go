package world

import (
	"strings"
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/proto"
)

// 战斗奖励（2026-11-27 用户定）：石币静默入账，不再有「战斗赏金」提示；点券彩蛋走 "reward" 频道，
// 由客户端 ESC「战斗奖励」开关决定显不显示，不会混在一般聊天讯息里。
func TestBattleRewardNoGoldMsgAndEggOnRewardChannel(t *testing.T) {
	w, db, _ := setup(t)
	c, cl := enterPlayer(t, w, db, "rewardmsg", 100000, 30)
	id := int(c.ID)
	cl.take()
	eggs, goldBefore, goldAfter := 0, 0, 0
	w.Do(func() {
		e := w.players[id]
		goldBefore = e.char.Gold
		b := &battle.Battle{}
		b.F[10] = &battle.Fighter{Level: 50, HP: 0}
		for i := 0; i < 3000; i++ {
			e.char.Gold = goldBefore
			w.awardBattleEconomy(e, &fight{b: b})
		}
		goldAfter = e.char.Gold
	})
	for _, m := range cl.take() {
		cm, ok := m.(*proto.ChatMsg)
		if !ok {
			continue
		}
		if strings.Contains(cm.Text, "战斗赏金") {
			t.Fatalf("不该再有战斗赏金提示：%q", cm.Text)
		}
		if strings.Contains(cm.Text, "惊喜掉落") {
			if cm.Channel != "reward" {
				t.Fatalf("点券彩蛋应走 reward 频道，实际 %q", cm.Channel)
			}
			eggs++
		}
	}
	if goldAfter <= goldBefore {
		t.Errorf("石币应照常入账（静默）：%d → %d", goldBefore, goldAfter)
	}
	if eggs == 0 {
		t.Error("3000 场应至少出一次 1%% 点券彩蛋")
	}
}
