package world

import "strings"

// 2.5 精灵王任务（jobdaily 31）的阶段指引：前半段黑蛙王与玛蕾菲雅、宠物转生、天空之岛四守护、封印迷宫四种原石 / 宝石。
// 做完（ENDEV=72）后：还没晋级就提示去找版本纪元导师开启 3.0-4.0（不会自动晋级）；晋级了回空字串，任务日志用原本的提示。
func init() {
	questStageGuides[31] = func(w *World, e *entity) string {
		if e.eventDone(72) {
			if w.eraGoalReady(e) {
				return guideStage("精灵王任务已完成，具备晋级资格", "到"+eraMentorWhere+"对话，开启 "+eraShortLabel(Era40)+" 新纪元（伊甸大陆与地城、水城、火城、风城的地图、任务、商店一起开放）。")
			}
			return ""
		}
		return w.kingQuestHint(e)
	}
}

func (w *World) kingQuestHint(e *entity) string {
	switch {
	case !e.eventDone(4):
		return "当前阶段：准备前置。下一步：先完成成人礼。"
	case !e.eventDone(69) || !e.eventDone(70):
		return "当前阶段：黑蛙王与玛蕾菲雅。下一步：完成前半段并向新藏的祖母领取玛蕾菲雅。"
	case e.eventDone(71):
		for i, guard := range []string{"地守护雅尔丝", "水守护瓦琦儿", "火守护费尔叶", "风守护威恩德"} {
			if !w.hasItem(e, 19641+i) {
				return "当前阶段：天空之岛的四守护。下一步：挑战" + guard + "，胜利后对话领取魔法戒指。离岛后可从奇努伊地下水池返回。"
			}
		}
		return "当前阶段：四枚魔法戒指已齐。下一步：到暗之界找柯黑穆肯进入虚空之界，再运行寻路。"
	case e.eventNow(72):
		return "当前阶段：已登上天空之岛。下一步：再和地精灵玛蕾菲雅对话，领取羽毛。"
	case !e.eventNow(71):
		return "当前阶段：准备宠物转生。下一步：用「MM记忆」把玛蕾菲雅养到79级，再带她到漆黑洞窟找精灵王为宠物转生。"
	}
	if e.eventDone(123) || w.hasItem(e, 1292) {
		return "当前阶段：真·灵力铠已制成。下一步：穿上真·灵力铠，在封印之间挑战黑暗精灵王。离开后可从奇努伊地下水池返回。"
	}
	first, kind, trade := 19633, "原石", "四色原石"
	if w.hasItem(e, 19645) {
		first, kind, trade = 19637, "宝石", "真·灵力铠"
	}
	var missing []string
	for i, element := range []string{"地", "水", "火", "风"} {
		if !w.hasItem(e, first+i) {
			missing = append(missing, element)
		}
	}
	if len(missing) == 0 {
		return "当前阶段：四种" + kind + "已齐。下一步：回封印之间找海精灵玛丽娜丝换" + trade + "。"
	}
	if len(missing) == 4 && first == 19633 {
		return "当前阶段：封印迷宫与四种原石。下一步：若在迷宫外，到奇努伊地下水池说「地为界水为凭火为引风为信」。到了封印之间，找海精灵玛丽娜丝，然后按地、水、火、风顺序收集原石。"
	}
	return "当前阶段：收集" + kind + "。下一步：到封印迷宫的材料区补齐" + strings.Join(missing, "、") + "属性的" + kind + "，再找海精灵玛丽娜丝。"
}
