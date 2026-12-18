package world

import (
	"fmt"
	"regexp"
	"strings"
)

// psmodern.go：单机 NPC 窗口的几个小工具。
//
// 2026-11-28：所有单机 NPC 的窗口都统一成原版道具店样式（psshopwin.go 的清单、psplainask.go 的确认窗 / 说明窗 / 挑宠物清单），
// 原来借 NpcWindow 的 kind 与 text 送的「表格窗 pstable」「交易窗 psdeal」（客户端 psmodern.ts）没有任何窗口在用了，连同它们的
// 文字格式、回传处理、客户端画窗口与行动脚本引擎里驱动它们的分支一起删掉。

// psEssenceMMEnemy MM 精华专柜给的玛蕾菲雅（敌人编号）
const psEssenceMMEnemy = 1479

func psComma(n int) string {
	s := fmt.Sprint(n)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		return "-" + s
	}
	return s
}

// enemySprite 敌人编号对应的宠物图（动画编号），没有就 0。
func (w *World) enemySprite(eid int) int {
	if w.game.Battle == nil {
		return 0
	}
	if en := w.game.Battle.Enemies[eid]; en != nil {
		if t := w.game.Battle.Temps[en.TempNo]; t != nil {
			return t.Image
		}
	}
	return 0
}

var psParenRe = regexp.MustCompile(`[（(][^）)]*[）)]`)

// psSplitNote 名称里写在括号里的补充说明挪出来：「灵力铠(防+48灵力)」→ 名称「灵力铠」、说明「防+48灵力」（说明放表下面的说明行）。
func psSplitNote(label string) (name, note string) {
	m := psParenRe.FindString(label)
	if m == "" {
		return label, ""
	}
	return strings.TrimSpace(strings.Replace(label, m, "", 1)), strings.Trim(m, "()（）")
}
