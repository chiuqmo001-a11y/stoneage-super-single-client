package world

import "fmt"

// 纪元进度（ESC「任务一览」顶上那一行）：当前纪元、晋级下一纪元的条件、现在具备了没有。
// 条件的文字与判断都是 /era（handleEraCmd）、版本纪元导师（startEraBossChallenge）用的同一批资料：
// getEraDef 的终章任务 GoalEv / 终章 Boss 的转数与等级，eraGoalReady 判断终章任务做完了没有；客户端只管显示，不另算。
// 回传的三个字串放在 proto.QuestLog 里（EraNow / EraGoal / EraState）：
//
//	EraState "ready" 已具备晋级条件、"todo" 还没有、"max" 已全版本通关（没有下一纪元）
func (w *World) eraProgress(e *entity) (now, goal, state string) {
	era := w.getEra(e)
	def := getEraDef(era)
	now = eraShortLabel(era)
	if eraBeyondCap(nextEra(era)) { // 已经是开放的最高版本：没有下一个纪元，不提后面的版本
		return now, "", "max"
	}
	if era >= EraCleared {
		return now, "已全版本通关", "max"
	}
	next := eraShortLabel(nextEra(era))
	if def.GoalEv > 0 { // 2.5：完成终章任务（精灵王），再到版本纪元导师对话才晋级
		state = "todo"
		if w.eraGoalReady(e) {
			state = "ready"
		}
		return now, fmt.Sprintf("晋级 %s：完成终章「%s」，再找渔村 24H 大厅的版本纪元导师", next, def.GoalName), state
	}
	state = "todo" // 3.0-4.0 以后：人物够转数与等级，到版本纪元导师处击败终章 Boss
	if e.char.Trans > def.NeedTrans || (e.char.Trans == def.NeedTrans && e.char.Level >= def.NeedLv) {
		state = "ready"
	}
	return now, fmt.Sprintf("晋级 %s：人物 %d 转 %d 级，找版本纪元导师击败【%s】(Lv%d)", next, def.NeedTrans, def.NeedLv, def.BossName, def.BossLv), state
}
