package world

// 遇敌专用的石头：英雄岛后传的 Lv120 宠物（奥卡洛斯 / 布林帖斯 / 加美）要身上带着岳 / 涛 / 岚之圣石才遇得到，
// 可是这三颗圣石是四圣石任务的任务道具（会被收走、也不能买）。用点券换了金虎之后没做四圣石的人就抓不到它们。
// 这里各复制一颗「岳之遇敌石」之类放在 1.82-2.0 任务行商用声望换：只有挑遇敌队伍（battle.PickEnemies 的 GROUP_APPEARBYITEMID）
// 时当成原本那颗，任务 NPC 认的是原本的道具编号，拿它交任务没有用。
// 复制品的名字不能包含原本的名字（岳之圣石 / 涛之圣石 / 岚之圣石）：内置脚本的 ifitem 是「名字包含」比对，
// 叫「涛之圣石(遇敌用)」会被四圣石脚本当成已经有涛之圣石而跳过米兰达那一段（2026-11-27 用户实测）。
var encounterOnlyItems = []struct {
	ID, Orig  int
	Name, Pet string
}{
	{29920, 18556, "岳之遇敌石", "奥卡洛斯"}, // → 奥卡洛斯 Lv120
	{29921, 18557, "涛之遇敌石", "布林帖斯"}, // → 布林帖斯 Lv120–140 随机（原资料固定 140，2026-11-27 改）
	{29922, 18559, "岚之遇敌石", "加美"},   // → 加美 Lv120
}

// registerEncounterOnlyItems 在道具表里登记这几件复制品（照原本那颗的图与资料，改名、改说明）；名字不含原名。
func (w *World) registerEncounterOnlyItems() {
	if w.game == nil || w.game.Items == nil {
		return
	}
	w.registerExpPotDef() // 经验之壶（expjar.go）也是单机自加道具，一起登记
	for _, e := range encounterOnlyItems {
		base := w.game.Items[e.Orig]
		if base == nil || w.game.Items[e.ID] != nil {
			continue
		}
		cp := *base
		cp.ID = e.ID
		cp.Name = e.Name
		cp.SecretName = cp.Name
		cp.Memo = "带在身上才遇得到英雄岛后传的" + e.Pet + "；只能用来遇敌，交任务不算。"
		w.game.Items[e.ID] = &cp
	}
}

// isEncounterOnlyItem 是不是遇敌石（复制品）。
func isEncounterOnlyItem(id int) bool {
	for _, e := range encounterOnlyItems {
		if e.ID == id {
			return true
		}
	}
	return false
}

// hasEncounterItem 是遇敌挑队伍时的"身上有没有这件道具"：遇敌石（复制品）也算原本那件。
func (w *World) hasEncounterItem(p *entity, id int) bool {
	if w.hasItem(p, id) {
		return true
	}
	for _, e := range encounterOnlyItems {
		if e.Orig == id && w.hasItem(p, e.ID) {
			return true
		}
	}
	return false
}
