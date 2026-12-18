package world

import (
	"regexp"
	"strings"
	"sync/atomic"

	"sa/server/internal/data"
)

// 任务道具：NPC 任务数据里提到的道具（交换条件 ITEM=/ITEM!=、GetItem、DelItem、GetRandItem、NotDel，
// 战斗 NPC 的 item:），扣掉道具店有卖的那些（回复药、肉之类，买得到就当一般道具）。
// 道具栏送给客户端时在 flags 加上 itemFlagQuest，ASSA 的战后自动吃、丢肉、自动清包都会跳过它们，
// 免得把要交给 NPC 的东西吃掉或丢掉。
const itemFlagQuest = 64

// itemFlagNoDrop 是 ASSA 道具栏的「不能丢」（客户端的丢弃钮看这一位，不看 itemFlagQuest）：
// 任务道具（flags 64）里「丢了还能自己再弄到」的不挡：① 野外遇敌反复打得到的（天空的三连贝这类合成素材）、
// ② 料理成品（道具资料「能做出来」且是料理类，丢了再做一份就有）。
// 只能由 NPC 给、或只在任务专属战斗里掉的，丢了可能卡任务，才标这一位。经验之壶（存着整个人的经验）也标。
const itemFlagNoDrop = 128

var questItems atomic.Pointer[map[int]bool]
var reobtainItems atomic.Pointer[map[int]bool]

var (
	questCondRe  = regexp.MustCompile(`ITEM\s*(?:!=|<=|>=|=|<|>)\s*(\d+)`)
	questFieldRe = regexp.MustCompile(`(?:GetItem|DelItem|GetRandItem|NotDel)\s*:\s*([0-9][0-9*,\-\s]*)`)
	questEnemyRe = regexp.MustCompile(`\bitem:\s*(\d+)`)
)

// buildQuestItems 从全部 NPC 的参数算出任务道具。
func buildQuestItems(game *data.Game) map[int]bool {
	refs := map[int]bool{}
	sold := map[int]bool{}
	add := func(id int) {
		if id > 0 && game.Items[id] != nil {
			refs[id] = true
		}
	}
	for _, list := range game.NPCs {
		for i := range list {
			n := &list[i]
			arg := n.Arg
			if arg == "" {
				continue
			}
			if n.Function == "ItemShop" {
				goods, _ := data.ArgField(arg, "ItemList")
				for _, s := range strings.Split(goods, ",") {
					if lo, hi, ok := idRange(strings.TrimSpace(s)); ok {
						for id := lo; id <= hi && hi-lo < 5000; id++ {
							sold[id] = true
						}
					}
				}
				continue
			}
			for _, m := range questCondRe.FindAllStringSubmatch(arg, -1) {
				add(data.Atoi(m[1]))
			}
			for _, m := range questEnemyRe.FindAllStringSubmatch(arg, -1) {
				add(data.Atoi(m[1]))
			}
			for _, m := range questFieldRe.FindAllStringSubmatch(arg, -1) {
				for _, part := range strings.Split(m[1], ",") {
					id, _, _ := strings.Cut(strings.TrimSpace(part), "*") // "2446*10" 是 10 个 2446
					if lo, hi, ok := idRange(strings.TrimSpace(id)); ok && hi-lo < 50 {
						for x := lo; x <= hi; x++ {
							add(x)
						}
					}
				}
			}
		}
	}
	for id := range sold {
		delete(refs, id)
	}
	// 「某某的肉」是满地都是的战斗掉落，有 NPC 收肉也不当任务道具，不然 ASSA 丢肉就失灵、背包又塞满
	// 例外：火神祭（jobdaily 40）的四种火山怪的肉（20201..20204）只在带着圣火火把时才打得到、德夫要一次交齐，
	// 又是能吃的回复道具（体125），不当任务道具的话 ASSA 战后自动吃肉、补血会把它们吃掉（g40a 2026-11-27 实测：
	// 打齐四种后拉斯基、耶普鲁的肉被吃掉，得重打），所以留着任务道具的标记。
	for id := range refs {
		if strings.HasSuffix(game.Items[id].Name, "的肉") && !(id >= 20201 && id <= 20204) {
			delete(refs, id)
		}
	}
	// 用户 2026-11-26 决定：「特沙金竿」(2570)「卡库尔竿」(2571) 只是钓竿专家做别种钓竿的材料（nevent01_2），
	// 打曼模竿的地方会一直掉、塞满背包，不当任务道具，让 ASSA 的丢弃 / 清包规则和脚本可以处理
	delete(refs, 2570)
	delete(refs, 2571)
	return refs
}

// buildReobtainItems 算出「丢了能自己再弄到」的道具，即使被 NPC 拿来当交换条件也不算「不能丢」：
// ① 野外遇敌打得到的：encount.txt 里生效的区域（ZOrder>0）→ 队伍（group，要带着某件道具才出现的不算）→
// 敌人（enemy）掉落表里机率大于 0 的道具；② 料理成品：道具资料是料理类（ItemDish）且「能做出来」（CANMERGETO）。
func buildReobtainItems(game *data.Game) map[int]bool {
	out := map[int]bool{}
	for id, d := range game.Items {
		if d.Type == data.ItemDish && d.CanMergeTo {
			out[id] = true
		}
	}
	bd := game.Battle
	if bd == nil {
		return out
	}
	for i := range bd.Areas {
		a := &bd.Areas[i]
		if a.ZOrder <= 0 || a.ProbMax <= 0 {
			continue
		}
		for _, gid := range a.Groups {
			g := bd.Groups[gid]
			if g == nil || g.AppearItem > 0 { // 要带着道具才出现的队伍（火神祭的火山怪之类）不算野外
				continue
			}
			for _, eid := range g.Enemies {
				en := bd.Enemies[eid]
				if en == nil {
					continue
				}
				for k, id := range en.Items {
					if id > 0 && en.ItemProbs[k] > 0 {
						out[id] = true
					}
				}
			}
		}
	}
	return out
}

// isNoDropItem 回报这件道具在 ASSA 道具栏里是不是不能丢：任务道具扣掉野外打得到的；经验之壶一律不能丢。
func isNoDropItem(id int) bool {
	if id == expPotItemID {
		return true
	}
	if !isQuestItem(id) {
		return false
	}
	m := reobtainItems.Load()
	return m == nil || !(*m)[id]
}

// isQuestItem 回报这件道具是不是任务道具（世界还没建好时一律不是）。
func isQuestItem(id int) bool {
	if id == expPotItemID { // 经验之壶（expjar.go）：ASSA 自动清包、丢肉都不碰
		return true
	}
	m := questItems.Load()
	return m != nil && (*m)[id]
}
