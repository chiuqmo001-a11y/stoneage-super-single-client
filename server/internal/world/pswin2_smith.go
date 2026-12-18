package world

// pswin2_smith.go：精炼装备铁匠（5.0 起才出现）名下三层的登记（2026-11-28 用户定：窗口要改就全改，统一成原版道具店样式，第二批；做法见 psshopwin.go 开头）。
//   第一层 精炼装备铁匠（openBlacksmithHub，era.go）：版本装备精炼 / 宠物装备工坊，点一行进下一层；
//   版本装备精炼 →「你的装备」清单（openRefinePicker，era.go）→ 确认窗 → 成交；
//   宠物装备工坊（openHubPetEquip，endgame.go）：名称｜点券｜价钱 → 确认窗 → 成交。
// 价钱、成功率、上限、成交结果与以前完全一致（planRefine / planHubPetEquip 一个没动）。

func init() {
	if psShopTbls == nil {
		panic("pswin2 的登记要排在 psshopwin.go 的 init 之后（文件名要排在它后面）")
	}
	psShopTbls[psSeqBlacksmith] = psShopTbl{
		buyN: func(w *World, p, n *entity, i int) {
			switch i {
			case 1:
				w.openRefinePicker(p, n)
			case 2:
				w.openHubPetEquip(p, n)
			}
		},
		reopen: func(w *World, p, n *entity) { w.openBlacksmithHub(p, n) },
	}
	psShopTbls[psSeqRefinePick] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.handleRefinePick(p, n, i) },
		reopen: func(w *World, p, n *entity) { w.openRefinePicker(p, n) },
		back:   func(w *World, p, n *entity) { w.openBlacksmithHub(p, n) },
	}
	psShopTbls[psSeqHubPetEq] = psShopTbl{
		buy:    func(w *World, p *entity, i int) { w.handleHubPetEquip(p, i) },
		reopen: func(w *World, p, n *entity) { w.openHubPetEquip(p, n) },
		back:   func(w *World, p, n *entity) { w.openBlacksmithHub(p, n) },
	}
}
