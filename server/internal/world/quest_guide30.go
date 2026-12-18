package world

import (
	"fmt"
	"slices"
	"strings"
)

// 3.0 伊甸大陆七个任务的阶段指引（quest_guide.go 的 questStageGuides；用户 2026-11-27：只给指引，不写行动脚本）。
// 阶段按原版资料判断（gamedata/npc/add80/eden1、eden2 的 .create / .arg；item/itemset6.txt 的道具名），
// 坐标、门口照 reports/marathon_tools/drafts 里实跑过的路线：
//   32 金飞任务       event 81：init/eden81_*（霍特雷敦、助手、PC团老大、布鲁斯）
//   33 动物园任务     event 82 / 83：zoo1（园长、饲料筒）、zoo2（里拉拉、园丁、少年、席格）
//   34 神秘老人任务   event 84：saveking*（神秘老人、找宠物的小孩、守门人、石柱、奇特的石头、黑暗精灵王）
//   35 流浪铸造师     event 85：saveking/saveking
//   36 盐矿任务       event 86 / 87：salt/salt86_*
//   37 水怪任务       event 88 / 89：kraken/*
//   38 水城爱情故事   A 心之手环 92→94→95→96→97；B 力之手环 92→93→90→91→107（二选一）：love/*
// 回传格式统一用 guideStage「当前阶段：……。下一步：……」（quest_guide.go）。

func init() {
	questStageGuides[32] = guide30Jinfei
	questStageGuides[33] = guide30Zoo
	questStageGuides[34] = guide30Elder
	questStageGuides[35] = guide30Smith
	questStageGuides[36] = guide30Salt
	questStageGuides[37] = guide30Kraken
	questStageGuides[38] = guide30Love
	questStageGuides[76] = guide30Leo // 单机补的「捉迷藏的里奥」（jobdaily_h5 第 76 条）
}

// g30Boss：头目战前的准备（用户 2026-11-27 定的头目战统一原则：补满血 → 骑上骑宠 → 叫分身凑 5 人 → 头目配置、集火 → 开打）
const g30Boss = "打之前补满人宠的血、骑上骑宠，叫 5 人分身队并设成头目配置（/clone preset boss、/clone focus on）"

func g30In(fl, a, b int) bool { return fl >= a && fl <= b }

// ---------------- 32 金飞任务 ----------------

const g30HotAssist = "到波拉岛 (501,647) 找霍特雷敦助手进训练师的住所（ESC 快捷传送到爱丽考古队驻地，出门往东南走）"

// g30GaboRoute：门的洞窟入口吉鲁岛 (122,170) 所在的吉鲁岛北半部和村子不相连，最近的快捷传送点是分级练级的吉鲁北玛摩那斯区 (134,50)
// （124 步；名宠直达的玛恩摩洛斯 (105,139) 那项 2026-11-27 拿掉了，换成五兄弟的山寨）。2026-11-27 S1 在沙盒实走过 (105,139) → (120,170) → 入口 (122,170) 进 30701 (14,6)；
// (134,50) 起的路线用服务端地图资料 BFS 算出（途经点 (149,64)、(154,79)、(149,94)、(142,109)、(148,124)、(133,139)、(118,153)、(117,168)）；地下 1 楼 → (7,15) → (13,23) → (28,23) → (44,38) → (55,43) 下 30702。
const g30GaboRoute = "走法：ESC 快捷传送「分级练级 → 吉鲁北玛摩那斯区」到吉鲁岛 (134,50)，一路往南走约 124 步，经 (149,64)、(154,79)、(149,94)、(142,109)、(148,124)、(133,139)、(118,153)、(117,168) 走到 (120,170)，" +
	"东边 (122,170) 就是洞口；地下 1 楼从 (14,6) 往南到 (13,23) 再往东南走，(55,43) 下地下 2 楼"

const g30ToEden = "去伊甸：训练师的住所里的霍特雷敦助手 (32,18) 送你到伊尼机场，和飞龙航空说话（旅费 1 万石币），或用 ESC 快捷传送到伊甸园"

func guide30Jinfei(w *World, e *entity) string {
	switch {
	case e.eventDone(81):
		if w.hasItem(e, 19699) {
			return guideStage("金飞任务已完成，飞龙研究报告还没交",
				"带飞龙研究报告和 PC团老大悔过书，到伊甸园 (112,62) 进伊甸训练所找飞龙总教练布鲁斯 (14,4)，领 20 万石币。"+g30ToEden+"。")
		}
		return guideStage("金飞任务已完成",
			"接动物园任务：伊甸园 (31,95) 进动物园找沙利斯园长（盐矿、水怪、水城爱情故事也可以接了）。"+g30ToEden+"。")
	case e.eventNow(81):
		switch {
		case w.hasItem(e, 19698):
			return guideStage("已拿到 PC团老大悔过书", g30HotAssist+"，把悔过书交给霍特雷敦 (30,24) 换飞龙研究报告。")
		case e.floor == 5580:
			return guideStage("已打赢 PC团老大", "在这里再和 PC团老大 (58,19) 对话，拿悔过书（背包留 1 格）。")
		case e.floor == 5582:
			return guideStage("已闯过金刚阵", "走到 (58,19) 挑战 PC团老大（"+g30Boss+"），打赢后再和他对话拿悔过书。")
		case e.floor == 5576:
			// 金刚阵三列盗贼：第一层 x=25、第二层 x=29、第三层 x=33（event81_6f/7f/8f.arg）；打赢后 WARP 在几个点里随机挑，
			// 可能留在同一层、退回前一层或进下一层，第三层赢了才有一定机会送进 5582（PC团老大）
			layer := "第一层"
			switch {
			case e.x >= 31:
				layer = "第三层"
			case e.x >= 27:
				layer = "第二层"
			}
			return guideStage("波拉山谷的 PC团盗贼金刚阵（你站在"+layer+"前面）",
				"和面前那一列的 PC团盗贼对话开打（第一层是 x=25 那一列、第二层 x=29、第三层 x=33；刚进山谷先走到 (24,86)）。"+
					"打赢后会被随机传到同一层、前一层或下一层的盗贼面前（队伍会拆开，分身要重叫），照站的位置继续打；"+
					"第三层打赢才有机会被送进 PC团老大那里，多打几场就会进去。")
		case g30In(e.floor, 5570, 5575):
			return guideStage("水坝遗迹里", "沿洞窟往前走（南方洞窟 → 地下一楼 → 地下二楼 → 洞窟底层 → 北方洞窟地下二楼 → 地下一楼），出口是波拉山谷的金刚阵。")
		}
		return guideStage("飞龙已交给霍特雷敦，他的布兰恩002被 PC团盗贼抢走了",
			"从波拉岛 (599,469) 进水坝遗迹，一路走到波拉山谷，闯 PC团盗贼金刚阵（三层），再打 PC团老大拿悔过书。")
	}
	switch {
	case w.hasItem(e, 19697):
		for _, t := range []int{271, 272, 273, 274} {
			if guidePet(e, t, 0) != nil {
				return guideStage("捕捉飞龙证明书和飞龙都有了", g30HotAssist+"，把证明书和飞龙交给霍特雷敦 (30,24)，接下任务（飞龙不要设成出战或骑乘）。")
			}
		}
		return guideStage("拿到捕捉飞龙证明书",
			"抓帖拉格恩、洛卡伦恩、加宝格恩、朵拉比斯其中一只（等级不限）：帖拉格恩和加宝格恩在吉鲁岛门的洞窟（吉鲁岛 (122,170) 入口）地下 1 楼、地下 2 楼。"+
				g30GaboRoute+"。抓到后"+g30HotAssist+"。")
	case w.hasItem(e, 19696):
		return guideStage("拿到打工少年的推荐函", g30HotAssist+"，把推荐函交给霍特雷敦 (30,24)，换捕捉飞龙证明书。")
	}
	return guideStage("还没接金飞任务", "到 24H 大厅（玛丽娜丝的便利商店）找 3.0任务行商 (18,33)，用 10 声望买打工少年的推荐函。")
}

// ---------------- 33 动物园任务 ----------------

const g30Shell = "身上要一直带着不可思议的贝壳（24H 大厅 1.82-2.0任务行商免费领）"

// 伊甸地下通道往下一层的出口（mapwarp：60041→60042→60043→60044）
const g30Passage = "第二层 (48,34) → 第三层 (32,49) → 第四层 (35,34) → 第五层"

// g30LasiStep：救拉斯基（event 83）这条支线的下一步；做完回空字串。
// g30LalaStomp：身上带着这些去找里拉拉（点它或说「啦啦」都算），它会把铲子和所有白萝卜一起踩烂（event83_1a 前两段，不用暗语）。
var g30LalaStomp = []guideItem{{19701, "伯特的铲子"}, {19702, "挖到的白萝卜"}, {19703, "挖到的白萝卜"}, {12090, "红萝卜"}, {12091, "红萝卜"}, {12092, "红萝卜"}, {12093, "柯奥产的红萝卜"}}

// g30LalaSafe：要去找里拉拉之前，身上还有会被踩烂的东西就先提醒丢掉。
func g30LalaSafe(w *World, e *entity, next string) string {
	var bad []string
	for _, x := range g30LalaStomp {
		if w.hasItem(e, x.id) && !slices.Contains(bad, x.name) {
			bad = append(bad, x.name)
		}
	}
	if len(bad) == 0 {
		return next
	}
	return "先把" + strings.Join(bad, "、") + "丢掉（带着它们找里拉拉，会被它连白萝卜一起踩烂、从借铲子重来），再" + next
}

func g30LasiStep(w *World, e *entity) string {
	if guidePet(e, 854, 0) != nil {
		return ""
	}
	if e.eventDone(83) {
		return "拉斯基已经救出来了，但不在身上：把动物园养的拉斯基从宠物店领回来带着。"
	}
	if !e.eventNow(83) {
		return "找白兔里拉拉接救拉斯基的委托（每次对话后它会换位置，可能跑进伊甸园的几间屋子）；" + g30Shell + "。"
	}
	switch {
	case w.hasItem(e, 19714):
		switch {
		case e.floor == 60045:
			return "在这里再和席格 (8,7) 对话，领动物园养的拉斯基（宠物栏空 1 格）。"
		case e.floor == 60044 || w.hasItem(e, 19718):
			return "到伊甸地下通道第五层找席格 (8,7) 开战（要带黑色的旗；席格带 9 个手下，" + g30Boss + "；打不过就先把人物练强或换好装备），打赢后在第五层再和他对话领拉斯基。"
		case g30In(e.floor, 60041, 60043):
			return "在伊甸地下通道 2–4 层遇敌打不良少年A，拿黑色的旗（不良少年 Lv70–80 却有近 2000 血、会魔法，建议叫 5 人分身队；人物要活着打完那场才拿得到掉落，不一定每场都掉），" +
				"再往第五层找席格：" + g30Passage + "。"
		}
		return "从伊甸园 (21,63) 进伊甸地下通道，找少年 (21,10) 送你到第二层；在 2–4 层打不良少年A拿黑色的旗，再到第五层找席格 (8,7) 开战（" + g30Passage + "）。"
	case w.hasItem(e, 19713):
		if w.hasItem(e, 19717) {
			return g30LalaSafe(w, e, "带黑色的服找里拉拉，说「啦啦」。")
		}
		return "到伊甸园 (98–118,140–149) 一带遇敌，打不良少年C拿黑色的服（这里的敌人 Lv70–90、打得很痛，建议叫 5 人分身队，不一定每场都掉）。"
	case w.hasItem(e, 19712):
		return g30LalaSafe(w, e, "再找里拉拉说一次「啦啦」。")
	case w.hasItem(e, 19711):
		if w.hasItem(e, 19716) {
			return g30LalaSafe(w, e, "带项圈找里拉拉，说「啦啦」。")
		}
		return "到伊甸园西南林务处一带 (18–32,150–164) 遇敌，打凶悍的格尔希洛B拿项圈（Lv80–90、打得很痛，独自去实测被打到剩 1 血，建议叫 5 人分身队；林务处里面走不进去，站在 (22,160) 一带就行）。"
	}
	for id := 19710; id >= 19704; id-- {
		if w.hasItem(e, id) {
			return g30LalaSafe(w, e, fmt.Sprintf("拿着园丁给的白萝卜找里拉拉说「啦啦」，还要 %d 次（它每次对话后会换位置）。", 19711-id))
		}
	}
	switch {
	case w.hasItem(e, 19703):
		if w.hasItem(e, 12093) {
			return "带好的白萝卜和柯奥产的红萝卜找园丁说「啦啦」，换上等白萝卜。"
		}
		return "挖到的是好白萝卜（园丁看了会说等级不错，但那只小怪物看不上）：到 24H 大厅的地方特产品贩卖员 (27,37) 选「买」柯奥产的红萝卜，再和白萝卜一起拿给园丁说「啦啦」。"
	case w.hasItem(e, 19702):
		return "这颗白萝卜不合格：把它丢掉，再到田园 (175–179,73–75) 重挖一颗（不要拿去给里拉拉，会连铲子、红萝卜一起被收走）。"
	case w.hasItem(e, 19701):
		return "用伯特的铲子到伊甸园田园 (175–179,73–75) 的白萝卜上挖一颗（和白萝卜对话），挖到好的才往下做。"
	}
	return "找园丁说「铲子」，借伯特的铲子。"
}

// g30LalaFloors：里拉拉会被 NpcWarp 送去的楼层（zoo2/event83_1a 的 NpcWarp：伊甸园和园里的几间屋子）。
var g30LalaFloors = []int{7000, 7010, 7011, 7012, 7013, 7016, 7017, 7018}

// g30LalaAt：里拉拉现在在哪（园丁也会 NpcWarp：说完「啦啦」会跑到伊甸园 (134,90)、(184,107)、(146,143)、(186,57)）（它每说一次「啦啦」就 NpcWarp 换个地方，伊甸园有 22 个点，全靠自己找太折腾）。
// 在屋子里的话，顺便说伊甸园哪个门进得去。
func (w *World) g30LalaAt(who string) string {
	for _, fl := range g30LalaFloors {
		for _, o := range w.floors[fl] {
			if o == nil || o.npc == nil || o.name != who || o.hidden() {
				continue
			}
			if fl == 7000 {
				return fmt.Sprintf("（%s现在在伊甸园 (%d,%d)）", who, o.x, o.y)
			}
			name := fmt.Sprint(fl)
			if f := w.game.Floors[fl]; f != nil && f.Name != "" {
				name = f.Name
			}
			door := ""
			for pt, wp := range w.game.Warps[7000] {
				if wp.ToFloor == fl {
					door = fmt.Sprintf("伊甸园 (%d,%d) 进门，", pt[0], pt[1])
					break
				}
			}
			return fmt.Sprintf("（%s现在在「%s」里：%s屋里 (%d,%d)）", who, name, door, o.x, o.y)
		}
	}
	return ""
}

func guide30Zoo(w *World, e *entity) string {
	s := guide30ZooText(w, e)
	if strings.Contains(s, "找里拉拉") || strings.Contains(s, "找白兔里拉拉") {
		s += w.g30LalaAt("里拉拉")
	}
	if strings.Contains(s, "园丁说「") || strings.Contains(s, "拿给园丁") {
		s += w.g30LalaAt("园丁")
	}
	return s
}

func guide30ZooText(w *World, e *entity) string {
	switch {
	case e.eventDone(82):
		if w.hasItem(e, 19715) && !w.hasItem(e, 19719) {
			return guideStage("动物园任务已完成", "带着不可思议的贝壳和白萝卜找里拉拉说「啦啦」，领里拉拉铠；之后可接神秘老人任务（伊甸园 (105,96)）。")
		}
		return guideStage("动物园任务已完成", "神秘老人任务：伊甸园 (105,96) 找神秘老人（要精灵王任务全部做完）；盐矿、水怪、水城爱情故事也可以做。")
	case !e.eventNow(82):
		if !e.eventDone(81) {
			return guideStage("还没接动物园任务", "先做完金飞任务，再到伊甸园 (31,95) 进动物园找沙利斯园长 (30,9)。")
		}
		return guideStage("还没接动物园任务", "伊甸园 (31,95) 进动物园，找沙利斯园长 (30,9) 接任务。")
	}
	leier, bobo := guidePet(e, 905, 1) != nil, guidePet(e, 786, 1) != nil
	lasi := g30LasiStep(w, e)
	var have, miss []string
	for _, x := range []struct {
		ok   bool
		name string
	}{{lasi == "", "拉斯基"}, {leier, "1 级雷尔胖"}, {bobo, "1 级波波顿"}} {
		if x.ok {
			have = append(have, x.name)
		} else {
			miss = append(miss, x.name)
		}
	}
	if len(miss) == 0 {
		next := "带三只回动物园找沙利斯园长 (30,9) 交差，领布伊胖（宠物栏留 1 格，三只不要设成出战或骑乘）。"
		if w.hasItem(e, 19714) {
			next = "交差前先带着拉斯基找里拉拉说「啦啦」，把白萝卜换成最后一颗（交差后才换得到里拉拉铠；身上不要带野生拉斯基，会被收走重来）；然后" + next
		}
		return guideStage("三只动物都找齐了", next)
	}
	stage := "动物园任务进行中，还缺" + strings.Join(miss, "、")
	if len(have) > 0 {
		stage += "（已有" + strings.Join(have, "、") + "）"
	}
	switch {
	case lasi != "":
		return guideStage(stage, "救拉斯基："+lasi)
	case !leier:
		return guideStage(stage, "在动物园的饲料筒 (43,7) 拿草食性饲料一号，到伊甸园东北山崖 (119–132,57–82) 遇敌抓 1 级雷尔胖（站 (120,60) 一带；身上要带着这份饲料雷尔胖才会出现）（或找布伊太郎 (20,47) 拿雷尔胖专用饲料，到南边沙地 (72–94,167–186) 抓）。")
	}
	next := "在动物园的饲料筒 (44,8) 拿肉食性饲料二号，到伊甸园东南水边 (162–184,170–183) 遇敌抓 1 级波波顿（站 (165,172) 一带；水边的波波顿等级 1–70 随机，要 1 级的才算，多遇几次）。"
	if w.hasItem(e, 19720) || w.hasItem(e, 19721) {
		next = "先把草食性饲料丢掉（带着它水边会多出别的动物，波波顿更难遇到），再" + next
	}
	return guideStage(stage, next)
}

// ---------------- 34 神秘老人任务、35 流浪铸造师 ----------------

// 奇特的石头（saveking5）每被拿走一次就 NpcWarp 到第三层的另一间（16 间轮流），所以路线要看它现在在哪一间：
// 第一层 60011 → 第二层 60012..60015（四个出口）→ 第三层 60016..60031（每间第二层再四个出口）。
func (w *World) g30StoneWhere() string {
	for fl := 60016; fl <= 60031; fl++ {
		for _, o := range w.floors[fl] {
			if o == nil || o.npc == nil || o.name != "奇特的石头" || o.hidden() {
				continue
			}
			for mid := 60012; mid <= 60015; mid++ {
				var in, out [2]int
				okIn, okOut := false, false
				for pt, wp := range w.game.Warps[60011] {
					if wp.ToFloor == mid {
						in, okIn = pt, true
					}
				}
				for pt, wp := range w.game.Warps[mid] {
					if wp.ToFloor == fl {
						out, okOut = pt, true
					}
				}
				if okIn && okOut {
					return fmt.Sprintf("第一层走 (%d,%d) 到第二层，再走 (%d,%d) 进第三层那一间，奇特的石头在 (%d,%d)", in[0], in[1], out[0], out[1], o.x, o.y)
				}
			}
		}
	}
	// 找不到（资料没载入）时用开局的位置
	return "第一层走 (0,12) 到第二层，再走 (13,3) 进第三层那一间，奇特的石头在 (6,6)"
}

func (w *World) g30StoneRoute() string {
	return "从伊甸园 (181,52) 守门人进幻影之界第一层，" + w.g30StoneWhere()
}

func guide30Elder(w *World, e *entity) string {
	switch {
	case e.eventDone(84):
		if !w.hasItem(e, 19729) && !w.hasItem(e, 19730) {
			return guideStage("已打倒黑暗精灵王（神秘老人任务完成）", "回伊甸园 (105,96) 找神秘老人，领地或水魔法戒指 Lv2。之后可做流浪铸造师："+w.g30StoneRoute()+"，拿去交给伊甸园 (147,153) 的流浪铸造师。")
		}
		if !e.eventDone(85) {
			return guideStage("神秘老人任务已完成", "流浪铸造师："+w.g30StoneRoute()+"（石头每被拿走一次就换一间，照这里说的走），拿去交给伊甸园 (147,153) 的流浪铸造师换加工投掷石。")
		}
		return guideStage("神秘老人任务已完成（流浪铸造师也做完了）", "地城的小小战士大大志向（101 级以上，塔耳塔战士团餐厅找古瓜）也可以接了；4.0 的火城、风城任务也能做。")
	case !e.eventNow(84):
		switch {
		case !e.eventDone(71) || !e.eventDone(72):
			return guideStage("还没接神秘老人任务", "先做完精灵王任务。")
		case !e.eventDone(82) || !e.eventDone(83):
			return guideStage("还没接神秘老人任务", "先做完动物园任务（含救出拉斯基）。")
		}
		return guideStage("还没接神秘老人任务", "到伊甸园 (105,96) 找神秘老人接任务。")
	}
	switch {
	case e.floor == 60034:
		return guideStage("已打赢黑暗精灵王", "你被送到精灵王那一格上，先走开一步，再和黑暗精灵王 (17,12) 对话，领火或风魔法戒指 Lv2（任务完成），再找小精灵 (14,10) 回伊甸园。")
	case e.floor == 60033:
		return guideStage("幻影之界第五层", "走到 (17,12) 挑战黑暗精灵王（Lv120、7000 血、每回合全体魔法，带 9 个手下；"+g30Boss+"，一定要集火打精灵王本人，不然会被慢慢磨死）。")
	case e.floor == 60032:
		return guideStage("幻影之界第四层", "从 (20,5) 上第五层，挑战黑暗精灵王。")
	case w.hasItem(e, 19726):
		if e.floor == 60011 {
			return guideStage("拿到奇特的石头", "和第一层的石柱 (7,4) 对话，传到第四层。")
		}
		if g30In(e.floor, 60012, 60031) {
			return guideStage("拿到奇特的石头", "从每间进来的那个口（(12,15)）退回第二层、再退回第一层，和石柱 (7,4) 对话传到第四层。")
		}
		return guideStage("拿到奇特的石头", "回幻影之界第一层（伊甸园 (181,52) 守门人），和石柱 (7,4) 对话传到第四层。")
	case g30In(e.floor, 60011, 60031):
		return guideStage("在幻影之界找奇特的石头", w.g30StoneWhere()+"；第三层其他 15 间都是空的（走错了从进来的那个口回去）。")
	case w.hasItem(e, 19727):
		return guideStage("拿到园长通行证", "到伊甸园 (181,52) 找守门人进幻影之界（要先解散队伍，一个人进），"+w.g30StoneWhere()+"，和它对话拾起来。")
	case guidePet(e, 810, 0) != nil:
		return guideStage("抓到塔斯夫", "交给找宠物的小孩（伊甸园 (115,157)；对话后会换位置，也可能在 (101,70)、(160,112)、(44,117)、(23,96)），换园长通行证。宠物名字要是「塔斯夫」，不要改名。")
	}
	return guideStage("神秘老人请你找他失踪的主人（黑暗精灵王）", "主人在伊甸园 (181,52) 守门人后面的幻影之界，要园长通行证才进得去：出伊甸园西门 (9,120) 或南门 (95,189) 到伊甸园区，遇敌抓一只塔斯夫（等级不限），交给找宠物的小孩（伊甸园 (115,157)）换通行证。")
}

func guide30Smith(w *World, e *entity) string {
	switch {
	case e.eventDone(85):
		return guideStage("流浪铸造师已完成（拿到加工投掷石）", "地城的小小战士大大志向（塔耳塔战士团餐厅找古瓜）、4.0 的火城与风城任务都可以做。")
	case e.eventNow(84):
		return guideStage("神秘老人任务进行中，流浪铸造师现在不收石头", "先打倒黑暗精灵王、做完神秘老人任务，再拿一颗奇特的石头给他。")
	case !e.eventDone(84):
		return guideStage("还不能做", "先做完神秘老人任务，铸造师才收奇特的石头。")
	case w.hasItem(e, 19726):
		return guideStage("拿到奇特的石头", "交给伊甸园 (147,153) 的流浪铸造师，换加工投掷石。")
	}
	return guideStage("神秘老人任务已完成", w.g30StoneRoute()+"（石头每被拿走一次就换一间，照这里说的走），拿去交给伊甸园 (147,153) 的流浪铸造师。")
}

// ---------------- 36 盐矿任务 ----------------

const g30Salt = "塔耳塔地城入口 (14,1) → 中央区 (12,1) → 北方通道 (0,7) 进盐矿管理处，找沙尔特 (14,12)"

func guide30Salt(w *World, e *entity) string {
	switch {
	case e.eventDone(87):
		if w.hasItem(e, 20122) {
			return guideStage("盐矿任务已完成",
				"可拿采盐证找盐矿管理处的守卫杭得 (24,4) 进塔耳塔盐矿打岩盐，卖给伊甸园民房（门口 (61,60)）里的伙计 (12,4)；别把采盐证交给比兹（他会收走）。")
		}
		return guideStage("盐矿任务已完成", "采盐证不见了：再到加鲁卡森林洞窟山顶找咍罗山的医生 (16,20) 拿哈罗的香草，交给沙尔特重领。")
	case e.char.Level <= 90:
		return guideStage("等级不够", "盐矿任务要人物 91 级以上。")
	case !e.eventDone(81):
		return guideStage("还没接盐矿任务", "先做完金飞任务。")
	case e.eventNow(87):
		if w.hasItem(e, 2401) {
			return guideStage("拿到哈罗的香草", "带回去交给沙尔特："+g30Salt+"，换采盐证。")
		}
		return guideStage("沙尔特说他心脏不好", "到加鲁卡的森林洞窟（ESC 快捷传送到塔姆塔姆村，从村子东边 (85,77) 出去，往西南走到 (452,162) 的洞口；半路 (470,127) 另有一个洞口别踩进去），1 楼 → 4 楼 → 山顶，找咍罗山的医生 (16,20) 拿哈罗的香草（背包留 1 格）。")
	case e.eventDone(86):
		return guideStage("已接下盐商比兹的委托", g30Salt+"，和他聊聊。")
	case e.eventNow(86):
		return guideStage("沙尔特请你先找盐商", "到伊甸园 (61,60) 进民房找盐商比兹 (9,8)，接下委托。")
	}
	return guideStage("还没接盐矿任务", "到伊甸园 (61,60) 进民房找盐商比兹 (9,8) 接任务。")
}

// ---------------- 37 水怪任务 ----------------

// 地下水路 60201..60207 每层往下一层的出口（kraken 路线实走过）；B7 (55,16) 是 nwp88_01：带着小水怪或已经找过克拉肯的送到 60213，
// 接了任务还没找过克拉肯的送到 60208（克拉肯会直接开打）。
var g30SewerExits = [...]string{"B1 (27,46)", "B2 (42,3)", "B3 (42,24)", "B4 (42,45)", "B5 (56,46)", "B6 (56,8)", "B7 (55,16)"}

const g30SewerFoe = "水路一路遇敌 Lv80–100，建议先叫 5 人分身队"

// g30Sewer：怎么从水城或水路里走到 B7 的出口。
func g30Sewer(e *entity) string {
	if g30In(e.floor, 60201, 60207) {
		i := e.floor - 60201
		return "你在地下水路第 " + fmt.Sprint(i+1) + " 层，往 " + strings.Join(g30SewerExits[i:], " → ") + " 走（" + g30SewerFoe + "）"
	}
	return "找尼克斯水城 (97,26) 的近卫队员卡麦叶下地下水路：" + strings.Join(g30SewerExits[:], " → ") + "（" + g30SewerFoe + "）"
}

func guide30Kraken(w *World, e *entity) string {
	shell := ""
	if !w.hasItem(e, 2414) {
		shell = g30Shell + "，克拉肯才听得懂你说话。"
	}
	switch {
	case e.eventDone(89):
		if e.eventNow(88) {
			return guideStage("小水怪已还给克拉肯", "回尼克斯水城找近卫长邬莉叶 (104,27) 回报，领双头叉。")
		}
		if !w.hasItem(e, 20147) && !e.eventDone(300) {
			// kraken88_01 补的那段：ENDEV=88、ENDEV=89 身上没有双头叉、还没领过（事件 300），邬莉叶给一把（先打克拉肯那条路线也是这样拿）
			return guideStage("水怪任务已完成（身上没有双头叉）", "到尼克斯水城 (104,27) 找近卫长邬莉叶领双头叉；之后可接水城爱情故事：尼克斯水城 (55,51) 找喀尔斯（要 100 级）。")
		}
		return guideStage("水怪任务已完成", "接水城爱情故事：尼克斯水城 (55,51) 找喀尔斯（要 100 级）。")
	case e.char.Level <= 90:
		return guideStage("等级不够", "水怪任务要人物 91 级以上。")
	case !e.eventDone(81):
		return guideStage("还没接水怪任务", "先做完金飞任务。")
	case !e.eventNow(88) && !e.eventDone(88):
		return guideStage("还没接水怪任务", "到尼克斯水城 (104,27) 找近卫长邬莉叶接任务。")
	}
	// 小水怪（莫拉司，模板 908）在身上：送还克拉肯
	if e.eventNow(89) {
		if guidePet(e, 908, 0) == nil {
			return guideStage("巴克已交出小水怪，但它不在身上", "把小水怪（莫拉司）从宠物店领回来带在身上。")
		}
		if e.floor == 60213 {
			return guideStage("带着小水怪到了克拉肯面前", "和水怪克拉肯 (18,11) 对话交还小水怪，领尤里蛙。"+shell)
		}
		return guideStage("带着小水怪（宠物栏里叫「莫拉司」）", g30Sewer(e)+"，B7 出口会直接送到克拉肯面前，和水怪克拉肯 (18,11) 对话交还小水怪，领尤里蛙。"+shell)
	}
	// 先下水路找过克拉肯（ENDEV=88）的那条路
	if e.eventDone(88) {
		switch e.floor {
		case 60210:
			return guideStage("已打赢副园长巴克", "在这里再和巴克对话领小水怪（宠物栏空 1 格）。")
		case 60209:
			return guideStage("动物园仓库", "和副园长巴克 (7,11) 开战（头目 Lv100 加跟班；"+g30Boss+"）。")
		}
		return guideStage("克拉肯说它的孩子被抓走了", "到伊甸园 (31,95) 进动物园，找副园长巴克 (41,4)，他会带你进仓库；打赢后再和他对话要回小水怪（宠物栏空 1 格），再带回水路还给克拉肯。")
	}
	switch e.floor {
	case 60212:
		return guideStage("已打赢副园长巴克", "在这里再和巴克对话领小水怪（宠物栏空 1 格）。")
	case 60211:
		return guideStage("动物园仓库", "和副园长巴克 (7,11) 开战（头目 Lv100 加跟班；"+g30Boss+"）。")
	case 60208:
		return guideStage("没带小水怪就来到克拉肯的巢穴", "和水怪克拉肯 (18,11) 对话会直接开打（克拉肯 Lv100 加 8 只跟班，建议 5 人分身队）；打赢会被送到它旁边，带着不可思议的贝壳再和它说话，问出孩子被抓走的事。"+shell)
	case 60213:
		return guideStage("打赢了克拉肯", "带着不可思议的贝壳和水怪克拉肯 (18,11) 对话，问出孩子被抓走的事。"+shell)
	}
	if g30In(e.floor, 60201, 60207) {
		return guideStage("没带小水怪就下了地下水路", "比较省事的走法是先回伊甸园 (31,95) 进动物园找副园长巴克 (41,4) 要回小水怪再来；"+
			"要继续往下走也行："+g30Sewer(e)+"，B7 出口会送到克拉肯面前，克拉肯会直接开打。"+shell)
	}
	return guideStage("邬莉叶请你调查克拉肯", "先到伊甸园 (31,95) 进动物园找副园长巴克 (41,4)，他会带你进仓库；打赢后再和他对话要回小水怪（宠物栏空 1 格），再下地下水路还给克拉肯。"+
		"（先下水路的话会被克拉肯拉去打一场，之后还是要回来找巴克。）"+shell)
}

// ---------------- 38 水城爱情故事 A / B ----------------

const g30Mats = "材料：千年花（24H 大厅合成素材行商 (23,24) 的「[2.5]10级经典物理素材」，5 个一包 5 万石，双击拆开要留 5 格）、草的蔓与柔软的黏土（萨姆吉尔村 (106,91) 或卡鲁它那村 (40,73) 的便利商店，卖牙、皮的素材店 (27,24)，选「买」）、圣兽之鳞（24H 大厅 3.0任务行商 (18,33) 5 声望）"

// g30Mats4：花贝项链的四样材料。
var g30Mats4 = []guideItem{{11899, "千年花"}, {11881, "草的蔓"}, {11903, "柔软的黏土"}, {13085, "圣兽之鳞"}}

func g30MatsStep(w *World, e *entity, who string) string {
	if miss := w.guideMissing(e, g30Mats4); len(miss) > 0 {
		each := "（1 个）"
		if len(miss) > 1 {
			each = "（各 1 个）"
		}
		return "收集花贝项链材料，还缺" + strings.Join(miss, "、") + each + "。" + g30Mats + "。备齐后带着元件表找" + who + "做花贝项链。"
	}
	return "材料齐了，带着元件表找" + who + "对话，做花贝项链。"
}

const (
	g30Kurs  = "喀尔斯（尼克斯水城 (55,51)）"
	g30Lina  = "莉娜（水城 (83,32)）"
	g30Matt  = "麦特（水城 (60,85) 进麦特家）"
	g30Carme = "卡蜜儿（水城西南 (16,104) 的空屋）"
)

func guide30Love(w *World, e *entity) string {
	switch {
	case e.eventDone(97):
		return guideStage("水城爱情故事（心之手环线）已完成", "3.0 的水城任务做完了；4.0 的水城顽皮公主（尼克斯王宫找女王娜丽斯，要先做完火城黑虎）也可以接。")
	case e.eventDone(107):
		return guideStage("水城爱情故事（力之手环线）已完成", "3.0 的水城任务做完了；4.0 的水城顽皮公主（尼克斯王宫找女王娜丽斯，要先做完火城黑虎）也可以接。")
	}
	aPath := e.eventNow(94) || e.eventNow(95) || e.eventNow(96) || e.eventNow(97) || e.eventDone(94) || e.eventDone(95) || e.eventDone(96)
	bPath := e.eventNow(93) || e.eventNow(90) || e.eventNow(91) || e.eventDone(93) || e.eventDone(90) || e.eventDone(91)
	const a, b = "心之手环线（A）", "力之手环线（B）"
	switch {
	case aPath:
		switch {
		case e.eventNow(97):
			if w.hasItem(e, 20146) {
				return guideStage(a+"：莉娜回信了", "把莉娜写的信交给"+g30Kurs+"，领心之手环（攻-37 防+37 敏+37 魅+8）。")
			}
			return guideStage(a+"：莉娜要回信", "找"+g30Lina+"再拿一封信，交给喀尔斯。")
		case e.eventDone(94) && e.eventDone(96):
			if w.hasItem(e, 20144) {
				return guideStage(a+"：喀尔斯写了信给莉娜", "把喀尔斯写的信交给"+g30Lina+"。")
			}
			return guideStage(a+"：喀尔斯要写信给莉娜", "找"+g30Kurs+"再拿那封信，交给莉娜。")
		case e.eventDone(96):
			if w.hasItem(e, 20143) {
				return guideStage(a+"：卡蜜儿收下了项链", "把卡蜜儿写的信交给"+g30Kurs+"。")
			}
			return guideStage(a+"：卡蜜儿收下了项链", "找"+g30Carme+"再拿她的信，交给喀尔斯。")
		case e.eventNow(96):
			return guideStage(a+"：读过麦特家地上的信", "带花贝项链去找"+g30Carme+"。")
		case e.eventDone(95):
			if !w.hasItem(e, 20136) {
				return guideStage(a+"：花贝项链做好了，但不在身上", "找"+g30Lina+"再要一条花贝项链。")
			}
			return guideStage(a+"：花贝项链做好了", "带着项链从水城 (60,85) 进麦特家（会进到另一间），和地上的信对话。")
		case e.eventNow(95):
			return guideStage(a+"：莉娜给了花贝项链制作元件表", g30MatsStep(w, e, "莉娜"))
		}
		return guideStage(a+"：麦特说出了卡蜜儿的事", "找"+g30Lina+"说「卡蜜儿」，拿花贝项链制作元件表。")
	case bPath:
		switch {
		case e.eventDone(91):
			return guideStage(b+"：麦特收下了真心项链", "找"+g30Carme+"领力之手环（攻+37 防+37 敏-37 魅+8）。")
		case e.eventNow(91):
			if w.hasItem(e, 20141) {
				return guideStage(b+"：卡蜜儿做好了真心项链", "把真心项链交给"+g30Matt+"。")
			}
			return guideStage(b+"：卡蜜儿做好了真心项链", "找"+g30Carme+"再要一条，交给麦特。")
		case e.eventDone(90):
			switch {
			case w.hasItem(e, 20138):
				return guideStage(b+"：卡蜜儿回信了", "把卡蜜儿写的信交给"+g30Kurs+"，换心之贝壳和力之砂。")
			case w.hasItem(e, 20139) && w.hasItem(e, 20140):
				return guideStage(b+"：拿到心之贝壳和力之砂", "带去找"+g30Carme+"，换真心项链。")
			}
			return guideStage(b+"：卡蜜儿回信了", "找"+g30Carme+"再拿她的信，交给喀尔斯。")
		case e.eventNow(90):
			if w.hasItem(e, 20137) {
				return guideStage(b+"：喀尔斯写好了信", "带花贝项链和喀尔斯写的信去找"+g30Carme+"。")
			}
			return guideStage(b+"：麦特请喀尔斯写信", "找"+g30Kurs+"拿给卡蜜儿的信。")
		case w.hasItem(e, 20136):
			return guideStage(b+"：花贝项链做好了", "带着项链找"+g30Matt+"，说「卡蜜儿」。")
		case w.hasItem(e, 20135):
			return guideStage(b+"：拿到花贝项链制作元件表", g30MatsStep(w, e, "喀尔斯"))
		}
		return guideStage(b+"：莉娜说出了卡蜜儿的事", "找"+g30Kurs+"说「花贝项炼」，拿花贝项链制作元件表。")
	case e.eventDone(92):
		return guideStage("莉娜和喀尔斯和好了，要选线（心之手环、力之手环二选一，选了一条另一条就做不了）",
			"要心之手环（攻-37 防+37 敏+37 魅+8）→ 找"+g30Matt+"说「卡蜜儿」；要力之手环（攻+37 防+37 敏-37 魅+8）→ 找"+g30Lina+"说「卡蜜儿」。")
	case e.eventNow(92):
		if w.hasItem(e, 20134) {
			return guideStage("拿到莉娜编的花圈", "带回去找"+g30Kurs+"，说「莉娜」。")
		}
		return guideStage("喀尔斯想知道莉娜的心意", "找"+g30Lina+"，说「喀尔斯」拿花圈。")
	case e.char.Level <= 99:
		return guideStage("等级不够", "水城爱情故事要人物 100 级以上。")
	case !e.eventDone(81):
		return guideStage("还没接水城爱情故事", "先做完金飞任务。")
	}
	return guideStage("还没接水城爱情故事", "到尼克斯水城 (55,51) 找喀尔斯接任务。")
}

// ---------------- 76 捉迷藏的里奥（单机补的，官方 3.0；NPC 与对话见 gamedata/npc/add80/eden1/leo/，考据见 reports/考据_里奥_2026-11-27.md） ----------------
//
// 没有任务旗标，进度记在身上的「里奥的愿藏娃娃」1/10～9/10（道具 2719～2727）：没有娃娃 = 还没开始（或刚领完奖，可以重来）。
// 里奥靠 NpcWarp 在 15 个点之间轮流换位置（全服共用；对话档里的表从第 2 点排到第 15 点、最后接第 1 点），指引读他实际站的位置。

const (
	g30LeoDoll1 = 2719 // 愿藏娃娃 1/10；n/10 是 2718+n，9/10 是 2727
	g30LeoDoll9 = 2727
)

// g30LeoSpot 是里奥的一个躲藏点：楼层、坐标、地名（地名照 17173 sa30_02 表格的备注）。
// 第 6、11 点的原坐标 (664,602)、(349,344) 在本专案地图上走不到：(349,344) 改用最近的可走格 (350,345)；
// (664,602) 一带是一块和外面不连通的树林死角（普通玩家走不进去，最近的 (665,602) 也是死角里的格子），第 6 点改到外面走得到的树林空地 (658,597)。
// 15 个点是否都「走得到、又能对话」由 quest_leo_reach_test.go 的 TestLeoSpotsReachable 逐点检查。
type g30LeoSpot struct {
	floor, x, y int
	where       string
}

// g30LeoSpots 第 1 点是里奥出生的位置；顺序就是 gamedata/npc/add80/eden1/leo/leo_talk 里 NpcWarp 的顺序（从第 2 点到第 15 点、最后回第 1 点）。
var g30LeoSpots = [15]g30LeoSpot{
	{100, 215, 92, "卡坦村外左方"},
	{100, 581, 333, "小猪岛入口前的树旁"},
	{1000, 126, 64, "萨姆吉尔村内酒保上方"},
	{100, 454, 121, "梦德洞窟附近、梦德守门者上方"},
	{100, 656, 629, "从萨村门口往下走、过了萨村庄园后的右方"},
	{100, 658, 597, "过了萨村庄园后的右方，再往北走一点（树林空地）"},
	{100, 536, 118, "霍尔特村的左方，顺着岩壁走"},
	{100, 117, 640, "玛丽娜丝渔村右方的出口"},
	{100, 562, 358, "小猪岛入口前的树旁，离第 2 点不远"},
	{1200, 35, 62, "柯尔克村里"},
	{100, 350, 345, "玄黄的那个小岛"},
	{100, 154, 384, "阿布洞前"},
	{100, 416, 475, "愿藏桥往下走不远处"},
	{100, 651, 687, "岬之家的后面"},
	{100, 167, 399, "阿布洞口前不远处"},
}

// g30LeoFloors：里奥会被 NpcWarp 送去的楼层。
var g30LeoFloors = []int{100, 1000, 1200}

// g30FloorName 是楼层名（读不到用编号）。
func (w *World) g30FloorName(fl int) string {
	if f := w.game.Floors[fl]; f != nil && f.Name != "" {
		return f.Name
	}
	return fmt.Sprint(fl)
}

// g30LeoAt：里奥现在在哪（地名 + 楼层名 + 坐标，第几个点）；找不到里奥（资料没载入）回空字串。
func (w *World) g30LeoAt() string {
	for _, fl := range g30LeoFloors {
		for _, o := range w.floors[fl] {
			if o == nil || o.npc == nil || o.name != "里奥" || o.hidden() {
				continue
			}
			for i, s := range g30LeoSpots {
				if s.floor == fl && s.x == o.x && s.y == o.y {
					return fmt.Sprintf("里奥现在躲在第 %d 个点：%s（%s (%d,%d)）。", i+1, s.where, w.g30FloorName(fl), o.x, o.y)
				}
			}
			return fmt.Sprintf("里奥现在在%s (%d,%d)。", w.g30FloorName(fl), o.x, o.y)
		}
	}
	return ""
}

// g30LeoRoute：15 个点的顺序（找不到里奥的位置时给玩家照着找）。
func (w *World) g30LeoRoute() string {
	parts := make([]string, len(g30LeoSpots))
	for i, s := range g30LeoSpots {
		parts[i] = fmt.Sprintf("%d %s (%d,%d)", i+1, s.where, s.x, s.y)
		if s.floor != 100 {
			parts[i] = fmt.Sprintf("%d %s（%s）(%d,%d)", i+1, s.where, w.g30FloorName(s.floor), s.x, s.y)
		}
	}
	return "里奥在北岛 15 个点轮流躲，第 1 点是卡坦村外左方 (215,92)，每次被找到就换去下一个点、走完 15 点回第 1 点，依序是：" + strings.Join(parts, "；") + "。"
}

// g30LeoWhere：里奥现在的位置；拿不到就说 15 个点的顺序。
func (w *World) g30LeoWhere() string {
	if at := w.g30LeoAt(); at != "" {
		return at
	}
	return w.g30LeoRoute()
}

const g30LeoPrize = "找满 10 次的奖励是一件随机素材（灵木的叶、强的绳、魔术笔(油性)、上等的黏土、出水草、追灯草、硬的壳、最坚实的绳其一）加一只随机 1 级宠物（石龟、卡拉宝斯、鲁尼帖斯、姆伊、卡克尔其一）"

func guide30Leo(w *World, e *entity) string {
	n := 0
	for id := g30LeoDoll9; id >= g30LeoDoll1; id-- {
		if w.hasItem(e, id) {
			n = id - g30LeoDoll1 + 1
			break
		}
	}
	// 里奥是 3.0 的 NPC：晋级 3.0–4.0 才看得到（world/npcera.go）
	if n == 0 && w.getEra(e) < Era40 {
		if w.eraGoalReady(e) {
			return guideStage("还不能找里奥", "你已具备晋级资格，到"+eraMentorWhere+"对话开启 3.0–4.0 纪元，里奥才会出现。")
		}
		return guideStage("还不能找里奥", "先完成精灵王任务（打败黑暗精灵王），再到"+eraMentorWhere+"晋级 3.0–4.0 纪元，里奥才会出现。")
	}
	where := w.g30LeoWhere()
	switch n {
	case 0:
		// 没有娃娃有两种情况：还没开始，或上一轮已经领过奖（不记旗标，分不出来，所以用两边都说得通的说法）
		return guideStage("身上没有愿藏娃娃（还没开始，或上一轮已经领过奖）",
			"到北岛找里奥，直接点他对话就会拿到「里奥的愿藏娃娃」1/10，背包要留 1 格。"+where+g30LeoPrize+"；拿完奖励后再找他会从 1/10 重新开始，可以重复做。")
	case 9:
		return guideStage("愿藏娃娃 9/10，再找到里奥一次就满 10 次了",
			"最后一次：宠物栏要留 1 格空位（放不下他不收娃娃、也不会换位置，空出来再来就行）。找他对话收走娃娃、领一件随机素材加一只随机 1 级宠物。"+where)
	}
	return guideStage(fmt.Sprintf("愿藏娃娃 %d/10（已经找到里奥 %d 次）", n, n),
		fmt.Sprintf("再找里奥对话，娃娃换成 %d/10，他随后会躲去下一个点。", n+1)+where+"找满 10 次有奖励（一件随机素材加一只随机 1 级宠物），领奖前宠物栏要留 1 格。")
}
