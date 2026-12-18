package world

import "sa/server/internal/proto"

// rewardMsg 是战斗奖励提示（点券彩蛋）：走聊天讯息的 "reward" 频道，客户端按 ESC「战斗奖励」开关决定显示与否
// （开着才显示，关着什么都不显示）。不加协议字段，只是 ChatMsg.Channel 多一种值；没有发言者，显示方式同系统文字。
func (w *World) rewardMsg(p *entity, text string, color int) {
	p.client.Send(&proto.ChatMsg{Channel: "reward", Text: text, Color: color})
}
