package world

import "strings"

// 任务的阶段指引（2.5 精灵王；3.0 / 4.0 用户 2026-11-27 决定不写行动脚本，只给「现在在哪个阶段、下一步做什么、怎么做」）。
// 每个任务（jobdaily 编号）登记一个函数，按任务旗标、身上道具 / 宠物、所在楼层回一句「当前阶段：…。下一步：…」（guideStage）。
// questLog 在任务出现在任务日志时用它当提示（hint）；客户端的指引脚本用 questhint 读出来。
// 各版本的指引分别写在 quest_guide25.go、quest_guide30.go、quest_guide40.go 的 init 里登记。
var questStageGuides = map[int]func(w *World, e *entity) string{}

// stageGuide 回这个任务的阶段指引；没登记或回空字串时用原本的提示。
func (w *World) stageGuide(id int, e *entity) string {
	if g := questStageGuides[id]; g != nil {
		return g(w, e)
	}
	return ""
}

// guideStage 是阶段指引统一的格式「当前阶段：……。下一步：……」。下一步里要玩家「说」暗语的（KeyWord），自动补一句怎么说。
func guideStage(stage, next string) string {
	switch {
	case strings.Contains(next, "里拉拉") && strings.Contains(next, "「啦啦」"):
		// 里拉拉不能点：点它（不说暗语）会 NpcWarp 跑掉，带着铲子 / 普通白萝卜还会被踩烂（event83_1a）
		next += "（「说」＝站在里拉拉面前（它面朝的那一边 1–2 格内），或站在它旁边朝它走一步让自己面向它，在聊天框打这句话；不要点它，点了它会跑掉）"
	case strings.Contains(next, "说「"):
		// 暗语（KeyWord）：要和 NPC 面对面或站在他旁边面向他，在聊天框打出来（exchangeTalk 的 faceToFace / inFront）
		next += "（「说」＝站在 NPC 旁边面向他（先点他对话一次就会转向），在聊天框打这句话）"
	}
	return "当前阶段：" + stage + "。下一步：" + next
}

// guidePet 回宠物栏（不含宠物店寄放）里这个模板编号、等级最高的那只；lv > 0 时只看刚好这个等级的。没有回 nil。
func guidePet(e *entity, temp, lv int) *Pet {
	if e == nil || e.pets == nil {
		return nil
	}
	var best *Pet
	for _, p := range e.pets.Pets {
		if p != nil && p.TempNo == temp && (lv <= 0 || p.Level == lv) && (best == nil || p.Level > best.Level) {
			best = p
		}
	}
	return best
}

// guideItem 是一个任务道具：编号与名字。
type guideItem struct {
	id   int
	name string
}

// guideMissing 列出 items 里身上（含装备栏）还没有的道具名。
func (w *World) guideMissing(e *entity, items []guideItem) []string {
	var out []string
	for _, it := range items {
		if !w.hasItem(e, it.id) {
			out = append(out, it.name)
		}
	}
	return out
}
