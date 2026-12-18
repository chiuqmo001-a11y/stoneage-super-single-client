package world

import (
	"strings"
	"testing"

	"sa/server/internal/proto"
)

// 任务总览里的「可重复」标记（QuestEntry.Repeat）与纪元进度（QuestLog.EraNow / EraGoal / EraState）都由服务端给，
// 客户端「任务一览」只管显示：里奥、讦谯龙可重复，别的不是；纪元进度和 /era 用同一套资料（终章任务 / 转数等级）。
func TestQuestLogRepeatAndEraProgress(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, _ := setup(t)
	c, cl := petOwner(t, w, db, "era_line", 20, 100)
	id := int(c.ID)
	w.PrivateServer = true
	ask := func() *proto.QuestLog {
		t.Helper()
		w.QuestReq(id)
		q, ok := find[*proto.QuestLog](cl.take())
		if !ok {
			t.Fatal("没收到任务日志")
		}
		return q
	}
	q := ask()
	repeat := map[int]bool{}
	for _, e := range q.Catalog {
		if e.Repeat {
			repeat[e.ID] = true
		}
	}
	if len(repeat) != 2 || !repeat[76] || !repeat[77] {
		t.Errorf("只有里奥（76）与讦谯龙（77）可重复：%v", repeat)
	}
	// 2.5：晋级条件是完成精灵王任务；没做完是 todo，做完（GM 设终章旗标）变 ready
	if q.EraNow != eraShortLabel(Era25) || q.EraState != "todo" || !strings.Contains(q.EraGoal, getEraDef(Era25).GoalName) {
		t.Errorf("2.5 纪元应是 todo、写出终章任务：%q %q %q", q.EraNow, q.EraGoal, q.EraState)
	}
	w.Do(func() { w.players[id].setEventDone(getEraDef(Era25).GoalEv) })
	if q = ask(); q.EraState != "ready" {
		t.Errorf("终章任务做完应是 ready：%q", q.EraState)
	}
	// 3.0-4.0 以后：看人物的转数与等级（和版本纪元导师一样的判断）
	w.Do(func() { w.setEra(w.players[id], Era40) })
	def := getEraDef(Era40)
	if q = ask(); q.EraNow != eraShortLabel(Era40) || q.EraState != "todo" || !strings.Contains(q.EraGoal, def.BossName) {
		t.Errorf("3.0-4.0 人物没到要求应是 todo、写出 Boss：%q %q %q", q.EraNow, q.EraGoal, q.EraState)
	}
	w.Do(func() { w.players[id].char.Trans, w.players[id].char.Level = def.NeedTrans, def.NeedLv })
	if q = ask(); q.EraState != "ready" {
		t.Errorf("转数等级够了应是 ready：%q", q.EraState)
	}
	w.Do(func() { w.setEra(w.players[id], EraCleared) })
	if q = ask(); q.EraState != "max" || q.EraGoal != "已全版本通关" {
		t.Errorf("通关后是 max：%q %q", q.EraGoal, q.EraState)
	}
}
