package world

import (
	"strings"

	"sa/server/internal/data"
)

// npcEraByDir：NPC 资料（gamedata/npc 下 .create 的相对路径）属于哪一版，就要推进到那个纪元才看得到、说得上话。
// 原版高版本的 NPC 很多直接摆在老村子、老洞窟里（例如 7.0 的「莫非的弟子」在 2.5 的洞窟口、6.0 的长毛象快递在四个村子），
// 单机版本门禁要按纪元循序开放，所以一律按资料目录统一隐藏，不再一个一个按名字挡。
// 越具体的前缀放越前面。
var npcEraByDir = []struct {
	prefix string
	era    int
}{
	{"genout/newbie2.create", Era60},      // 6.0 新手村改版的长毛象快递（与 add80/sa60/newbie 同一批）
	{"add80/eden3/", Era40},               // 4.0 九大家族：林务局长、地精灵巨石像、顽皮公主、火灵勇士（3.0、4.0 合并成 Era40）
	{"add80/eden2/fight40.create", Era40}, // 单机补的地城古瓜任务（jobdaily 39，官方 3.0）收尾 NPC：加加道场的欧司马、渔村 24H 的雅修
	{"add80/eden1/leo/", Era40},           // 单机补的 3.0「捉迷藏的里奥」（jobdaily 76）：里奥晋级 3.0–4.0 后才出现
	{"eden3/", Era40},                     // 4.0：火城、风城的王子、公主、精工、提炼，加加村水井的霍奇斯
	{"add80/sa50/", Era50},
	{"add80/sa60/", Era60},
	{"add80/sa70/", Era70},
	{"add80/sa75/", Era70}, // 7.5 没有独立纪元，跟着 7.0
	{"add80/sa80/", Era80},
}

// npcRequiredEra 回传看到、使用这个 NPC 至少要的纪元；没有限制回 Era25。
func npcRequiredEra(n *data.NPC) int {
	if n == nil {
		return Era25
	}
	if era, ok := psNPCMinEra[n.Function]; ok { // 单机自加 NPC（privateserver.go），没有资料目录
		return era
	}
	src := n.Source
	for _, d := range npcEraByDir {
		if strings.HasPrefix(src, d.prefix) {
			return d.era
		}
	}
	return Era25
}

// npcLockedFor：单机版本门禁下，玩家（含分身的主人）纪元不够时，这个 NPC 对他隐藏、也不能对话。
func (w *World) npcLockedFor(p *entity, n *entity) bool {
	if !w.PrivateServer || p == nil || n == nil || n.npc == nil {
		return false
	}
	viewer := p
	if p.isClone { // 分身看不看得到无所谓（没有画面），按本体算
		if viewer = w.players[p.cloneOwner]; viewer == nil {
			return false
		}
	}
	if viewer.kind != "player" {
		return false
	}
	if n.npc.Function == "PSHub" { // 版本纪元导师：已经在封顶的纪元（没有下一代可晋级）就整位不出现、也不能对话（用户 2026-12-01 定：删掉纪元 NPC；封顶放开后他会回来）
		return eraBeyondCap(nextEra(w.getEra(viewer)))
	}
	return w.getEra(viewer) < npcRequiredEra(n.npc)
}
