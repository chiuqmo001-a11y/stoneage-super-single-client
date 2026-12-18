package world

// pswin3_reg.go：第三批（悬赏官、版本纪元导师、家族庄园总管、拍卖行）登记成原版道具店样式的清单（《原版样式窗口做法》第四节）。
// 文件名排在 psshopwin.go 之后，init 才会在它建好 psShopTbls 之后跑（测试 TestWin3WindowsRegistered 会核对）。
//   buyN 里的序号是清单上的第几项（从 1 起）；reopen 是「成交 / 取消 / 做不了」之后把这张清单重开；back 是窗口底部的「返回」，nil = 第一层、只有「离开」。

func init() {
	for _, seq := range []int{psSeqBountyMain, psSeqBountyReward, psSeqBountyRewardW, psSeqEraMain, psSeqEraFusion2, psSeqEraJob,
		psSeqGuildMain, psSeqManorList, psSeqManorNisi, psSeqManorEden, psSeqManorDefend, psSeqManorPrep, psSeqClanRoster, psSeqHubMile, psSeqAuction} {
		psPlainShops[seq] = struct {
			msg  string
			only func(n *entity) bool
		}{} // 标题与说明行都在各自的开窗函数里
	}
	// 悬赏官：主表（今日、本周）→ 领奖清单（三选一）
	psShopTbls[psSeqBountyMain] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.bountyMainClick(p, n, i) },
		reopen: func(w *World, p, n *entity) { w.openBountyMain(p, n) },
	}
	psShopTbls[psSeqBountyReward] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.bountyRewardClick(p, false, i) },
		reopen: func(w *World, p, n *entity) { w.openBountyReward(p, n, false) },
		back:   func(w *World, p, n *entity) { w.openBountyMain(p, n) },
	}
	psShopTbls[psSeqBountyRewardW] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.bountyRewardClick(p, true, i) },
		reopen: func(w *World, p, n *entity) { w.openBountyReward(p, n, true) },
		back:   func(w *World, p, n *entity) { w.openBountyMain(p, n) },
	}
	// 版本纪元导师：主表 → 融合蛋清单 / 职业清单（宠物融合的客宠与确认是「你的宠物」清单与确认窗）；四圣兽骑乘是骑乘资格清单（pspointshop.go）
	psShopTbls[psSeqEraMain] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.eraHubClick(p, n, i) },
		reopen: func(w *World, p, n *entity) { w.openEraHub(p, n) },
	}
	psShopTbls[psSeqEraFusion2] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.fusionEggClick(p, n, i) },
		reopen: func(w *World, p, n *entity) { w.reopenFusionEgg(p, n) },
		back:   func(w *World, p, n *entity) { w.openEraHub(p, n) },
	}
	psShopTbls[psSeqEraJob] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.eraJobClick(p, n, i) },
		reopen: func(w *World, p, n *entity) { w.openEraJob(p, n) },
		back:   func(w *World, p, n *entity) { w.openEraHub(p, n) },
	}
	// 家族庄园总管：主表 → 九大庄园总览 → 尼斯四座 / 伊甸五座 / 本周防守战书 → 战前备战；模拟战队、里程碑
	psShopTbls[psSeqGuildMain] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.guildHubClick(p, n, i) },
		reopen: func(w *World, p, n *entity) { w.openGuildHub(p, n) },
	}
	psShopTbls[psSeqManorList] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.handleManorSelect(p, n, i) },
		reopen: func(w *World, p, n *entity) { w.openManorMenu(p, n) },
		back:   func(w *World, p, n *entity) { w.openGuildHub(p, n) },
	}
	psShopTbls[psSeqManorNisi] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.handleManorRegionSelect(p, n, false, i) },
		reopen: func(w *World, p, n *entity) { w.openManorRegionMenu(p, n, false) },
		back:   func(w *World, p, n *entity) { w.openManorMenu(p, n) },
	}
	psShopTbls[psSeqManorEden] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.handleManorRegionSelect(p, n, true, i) },
		reopen: func(w *World, p, n *entity) { w.openManorRegionMenu(p, n, true) },
		back:   func(w *World, p, n *entity) { w.openManorMenu(p, n) },
	}
	psShopTbls[psSeqManorDefend] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.handleManorDefendSelect(p, n, i) },
		reopen: func(w *World, p, n *entity) { w.openManorDefendList(p, n) },
		back:   func(w *World, p, n *entity) { w.openManorMenu(p, n) },
	}
	psShopTbls[psSeqManorPrep] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.handleManorPrepSelect(p, n, i) },
		reopen: func(w *World, p, n *entity) { w.reopenManorPrep(p, n) },
		back:   func(w *World, p, n *entity) { w.backFromManorPrep(p, n) },
	}
	psShopTbls[psSeqClanRoster] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.handleClanRosterSelect(p, n, i) },
		reopen: func(w *World, p, n *entity) { w.openClanRosterMenu(p, n) },
		back:   func(w *World, p, n *entity) { w.openGuildHub(p, n) },
	}
	psShopTbls[psSeqHubMile] = psShopTbl{
		buyN:   func(w *World, p, n *entity, i int) { w.handleHubMilestone(p, i) },
		reopen: func(w *World, p, n *entity) { w.openHubMilestones(p, n) },
		back:   func(w *World, p, n *entity) { w.openGuildHub(p, n) },
	}
	// 拍卖行（随身窗口）：宠物、装备、素材三节分页
	psShopTbls[psSeqAuction] = psShopTbl{
		secs:   func(w *World, p, n *entity) []psShopSec { return w.auctionSecs(p) },
		reopen: func(w *World, p, n *entity) { w.sendAuction(p) },
	}
}
