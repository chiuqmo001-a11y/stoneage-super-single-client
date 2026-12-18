package world

import (
	"math/rand/v2"
	"slices"
	"time"

	"sa/server/internal/data"
)

// 假扮玩家的模拟队伍（2026-11-27 用户定：「核心挂机地点随机多布置一些模拟的队伍假扮玩家，渔村也是」）。
// 2026-11-28 晚用户要「模拟人数扩大到 10 倍」，定的做法是铺开而不是原地堆：落点从 23 处加到 75 处（各村庄、庄园门口、
// 快捷传送里其余的练级点与抓宠点、几个洞口），每处的组数约 3 倍，活动范围从落点周围 6~7 格放大到 20 格，全服上限 80 → 800，名字池 50 → 300。
// 量过：模拟玩家几乎不占资源（一次时钟几微秒、每秒不到 1 KB），限制只在站位与名字。
//
//   - 练级 / 抓宠点（ESC 快捷传送的「分级练级」「名宠直达」落点，simPartySpots）每处 6~12 组，村庄每条街 2~5 组；
//     每组 1~5 人排成队伍（队长头上有队长标记，队员隔一格跟着队长走，站着时也彼此隔一格），形象、骑宠、名字、家族名、等级各不相同，等级贴近练级点怪物的等级；
//   - 在落点周围一片可走的格子里慢慢走动或站着；不挡传送点、NPC 面前的格子（simPartyBlocked）；真人走路只看地形，不会被模拟玩家堵住；
//   - 互动沿用野外偶遇模拟玩家（PSWildPlayer：寒暄 / 切磋，奖励与冷却照 psevents.go 的现有规则，不新增奖励来源）；
//   - 只在内存里，不写存档、不进战斗、不抢怪、不占遇敌；全服同时最多 simPartyMaxEntities 个实体；
//     只有真人在那一带才生成，真人走开或离开那张地图就收掉；每组存活 8~16 分钟，到期换一批新的；
//   - 纪元门禁：落点所在楼层要在附近真人的纪元里开放（floorRequiredEra）才生成。

const (
	simPartyIDBase      = npcIDBase + 960000
	simPartyMaxEntities = 800              // 全服同时存在的模拟队伍实体上限
	simPartyNear        = 70               // 真人离落点多少格以内才生成 / 保留
	simPartyLifeMin     = 8 * time.Minute  // 一组最短存活
	simPartyLifeSpan    = 8 * time.Minute  // 再加 0~8 分钟随机
	simPartyCheckEvery  = 3 * time.Second  // 生成 / 回收检查间隔
	simPartyChatEvery   = 40 * time.Second // 全服每隔多久让一位队长冒一句话
)

type simPartySpot struct {
	name        string
	floor, x, y int
	lvLo, lvHi  int
	radius      int // 走动范围（以落点为中心的切比雪夫半径）
	minG, maxG  int // 同时存在的组数
	maxSize     int // 一组最多几人（村里的街道可以放小一点的队）
	village     bool
}

// 落点与等级照 client/src/quickwarp.ts（分级练级、名宠直达、村庄传送）；等级是该点怪物的等级（抓宠点的怪 Lv1，模拟玩家取练宠的中等级）。
// 前 23 处是 2026-11-27 的原班（顺序不要动，测试按下标取），后面是 2026-11-28 铺开时加的。
var simPartySpots = []simPartySpot{
	{"萨伊那斯新手区", 100, 470, 340, 3, 8, 20, 6, 12, 5, false},
	{"柯奥山小洞窟1F", 11001, 23, 30, 10, 15, 20, 6, 12, 5, false},
	{"阿布洞窟B1", 10001, 21, 21, 20, 24, 20, 6, 12, 5, false},
	{"阿布洞窟B6", 10006, 25, 50, 28, 32, 20, 6, 12, 5, false},
	{"奇努伊海主人区", 31401, 48, 30, 38, 42, 20, 6, 12, 5, false},
	{"吉鲁北玛摩那斯区", 300, 134, 50, 48, 52, 20, 6, 12, 5, false},
	{"吉鲁采石场1F", 31901, 35, 35, 55, 59, 20, 6, 12, 5, false},
	{"五兄弟的山寨", 31701, 29, 49, 50, 56, 20, 6, 12, 5, false},
	{"琉璃13F利则诺顿", 21013, 20, 21, 62, 68, 20, 6, 12, 5, false},
	{"吉鲁西玛恩摩洛斯", 300, 104, 234, 82, 86, 20, 6, 12, 5, false},
	{"50年前布洛多斯", 500, 255, 300, 80, 92, 20, 6, 12, 5, false},
	{"水龙洞窟蓝龟", 60009, 40, 100, 80, 97, 20, 6, 12, 5, false},
	{"50年前布林帖斯", 500, 213, 342, 120, 140, 20, 6, 12, 5, false},
	// 抓宠点（名宠直达里常去的几处）
	{"贝鲁卡抓宠点", 200, 452, 631, 25, 60, 20, 6, 9, 4, false},
	{"贝鲁伊卡抓宠点", 200, 354, 704, 25, 60, 20, 6, 9, 4, false},
	{"格鲁西斯抓宠点", 300, 234, 361, 25, 60, 20, 6, 9, 4, false},
	{"邦恩多斯抓宠点", 500, 532, 500, 40, 80, 20, 6, 9, 4, false},
	{"莱姆洛斯抓宠点", 702, 141, 50, 45, 90, 20, 6, 9, 4, false},
	// 渔村户外（2000）：医院广场一带与几条街道
	{"渔村医院广场", 2000, 64, 89, 8, 120, 9, 3, 5, 3, true},
	{"渔村中央街", 2000, 78, 86, 8, 120, 9, 3, 5, 3, true},
	{"渔村北街", 2000, 70, 70, 8, 120, 9, 2, 3, 3, true},
	{"渔村南街", 2000, 82, 98, 8, 120, 9, 2, 3, 3, true},
	{"渔村西街", 2000, 60, 100, 8, 120, 9, 2, 3, 3, true},

	// ---- 2026-11-28 铺开 ----
	// 其余村庄与城镇（落点是快捷传送的进村点）
	{"萨姆吉尔村", 1000, 94, 101, 5, 120, 12, 4, 7, 3, true},
	{"加加村", 3000, 96, 99, 20, 120, 12, 4, 7, 3, true},
	{"卡鲁它那村", 4000, 68, 57, 25, 120, 12, 3, 6, 3, true},
	{"福尔德村", 5000, 47, 55, 40, 120, 12, 3, 6, 3, true},
	{"奇努伊村", 6000, 40, 79, 50, 120, 12, 3, 6, 3, true},
	{"柯奥村", 1100, 50, 93, 8, 60, 12, 3, 5, 3, true},
	{"柯尔克村", 1200, 63, 48, 15, 60, 12, 3, 5, 3, true},
	{"霍特尔村", 1300, 29, 25, 15, 60, 12, 2, 4, 3, true},
	{"卡坦村", 1400, 76, 106, 12, 60, 12, 3, 5, 3, true},
	{"塔姆塔姆村", 3100, 83, 72, 25, 80, 12, 2, 4, 3, true},
	{"多多村", 3200, 49, 60, 30, 80, 12, 2, 4, 3, true},
	{"乌鲁力村", 3300, 69, 51, 35, 90, 12, 3, 5, 3, true},
	{"奇喀喀村", 3400, 65, 50, 35, 90, 12, 2, 4, 3, true},
	{"达那村", 5100, 36, 30, 50, 100, 12, 2, 4, 3, true},
	{"伊甸园", 7000, 147, 154, 80, 140, 14, 4, 8, 3, true},
	{"尼克斯水城", 7200, 104, 28, 90, 140, 12, 3, 6, 3, true},
	{"弗烈顿火城", 7300, 39, 48, 100, 140, 12, 3, 6, 3, true},
	{"亚伊欧风城", 7400, 68, 70, 100, 140, 12, 3, 6, 3, true},
	{"蒙达村", 7350, 65, 71, 100, 140, 12, 2, 4, 3, true},
	{"凯菈村", 7402, 100, 75, 100, 140, 12, 2, 4, 3, true},
	// 四座庄园门口
	{"萨姆吉尔庄园门口", 100, 606, 563, 80, 140, 14, 3, 6, 5, false},
	{"玛丽娜丝庄园门口", 100, 73, 587, 80, 140, 14, 3, 6, 5, false},
	{"加加庄园门口", 200, 496, 354, 80, 140, 14, 3, 6, 5, false},
	{"卡鲁它那庄园门口", 200, 275, 532, 80, 140, 14, 3, 6, 5, false},
	// 其余练级点
	{"拉多拉的回廊", 20301, 18, 10, 35, 40, 20, 6, 12, 5, false},
	{"碧青的洞窟B1", 21201, 59, 56, 45, 50, 20, 6, 12, 5, false},
	{"森林洞窟山顶", 20105, 28, 34, 50, 55, 20, 6, 12, 5, false},
	{"岩石高原北洞窟", 30703, 14, 47, 65, 70, 20, 6, 12, 5, false},
	{"没落的矿坑1F", 31201, 23, 42, 70, 75, 20, 6, 12, 5, false},
	{"拉多拉大洞窟", 20701, 25, 25, 40, 60, 20, 6, 10, 5, false},
	{"火山洞窟1F", 60338, 25, 25, 100, 130, 20, 6, 10, 5, false},
	// 四大洞窟的洞口（漆黑洞口紧挨着「吉鲁西玛恩摩洛斯」，不另放）
	{"玄黄洞窟洞口", 100, 278, 326, 65, 80, 16, 4, 8, 5, false},
	{"碧青洞窟洞口", 200, 73, 697, 60, 80, 16, 4, 8, 5, false},
	{"琉璃洞窟洞口", 200, 358, 672, 60, 80, 16, 4, 8, 5, false},
	{"深红洞窟洞口", 30502, 44, 41, 60, 80, 16, 4, 8, 5, false},
	// 其余抓宠点
	{"扬奇洛斯抓宠点", 300, 509, 93, 25, 70, 20, 6, 9, 4, false},
	{"邦奇诺抓宠点", 300, 443, 113, 25, 70, 20, 6, 9, 4, false},
	{"拉奇鲁哥抓宠点", 300, 457, 524, 25, 70, 20, 6, 9, 4, false},
	{"奥卡洛斯抓宠点", 31806, 37, 37, 30, 70, 20, 5, 8, 4, false},
	{"布洛多斯抓宠点", 5507, 44, 23, 30, 70, 20, 5, 8, 4, false},
	{"布林帖斯抓宠点", 32018, 29, 29, 80, 120, 20, 5, 8, 4, false},
	{"布拉奇多斯抓宠点", 400, 74, 74, 25, 70, 20, 6, 9, 4, false},
	{"卡梅兰恩抓宠点", 11003, 21, 21, 15, 50, 20, 5, 8, 4, false},
	{"卡达鲁卡斯抓宠点", 10601, 24, 24, 20, 60, 20, 5, 8, 4, false},
	{"格尔格抓宠点", 31204, 30, 28, 40, 80, 20, 5, 8, 4, false},
	{"玛斯贝卡抓宠点", 7402, 19, 119, 90, 130, 20, 6, 9, 4, false},
	{"朱利洛斯抓宠点", 704, 162, 352, 90, 130, 20, 6, 9, 4, false},
	{"立杜鲁斯抓宠点", 704, 246, 274, 90, 130, 20, 6, 9, 4, false},
	{"史卡鲁抓宠点", 817, 334, 230, 100, 140, 20, 6, 9, 4, false},
	{"罗多克雷抓宠点", 817, 327, 30, 100, 140, 20, 6, 9, 4, false},
	{"特利斯克抓宠点", 817, 377, 207, 100, 140, 20, 6, 9, 4, false},
	{"奇格拉抓宠点", 817, 213, 387, 100, 140, 20, 6, 9, 4, false},
}

// 模拟玩家的名字与家族名（正式名字，不用宠物俗称、不用网络用语）。300 个名字、40 个家族名；同一张地图上同时在场的模拟玩家不重名（spawnSimParty）。
var simPartyNames = []string{
	"晨风", "阿岩", "小满", "石头仔", "山月", "海生", "云舒", "阿木", "青禾", "大壮",
	"鹿鸣", "追风", "落霞", "星河", "沐阳", "阿泰", "灵犀", "北辰", "江潮", "溪午",
	"野火", "归雁", "长河", "松涛", "朝露", "秋实", "岚山", "洛川", "怀瑾", "子墨",
	"小鱼干", "远航", "玉衡", "清欢", "闻笛", "半夏", "烟雨", "无忧", "孤帆", "拾光",
	"阿肯", "达古", "萨满", "琪琪", "米娅", "波波", "托托", "安安", "乐乐", "果果",
	"初晴", "晚舟", "临川", "听雨", "望舒", "青岚", "白露", "寒江", "暮雪", "春山",
	"秋水", "夏木", "冬阳", "云起", "风眠", "月白", "霜降", "谷雨", "惊蛰", "小寒",
	"长安", "平川", "远山", "近水", "南乔", "北溟", "东篱", "西洲", "中流", "上弦",
	"阿诺", "阿鲁", "阿图", "阿卡", "阿莫", "阿朗", "阿吉", "阿福", "阿宝", "阿远",
	"小岩", "小川", "小野", "小禾", "小舟", "小满月", "小石匠", "小猎人", "小渔夫", "小铁匠",
	"石匠老周", "渔夫阿海", "猎人阿山", "樵夫阿林", "牧人阿原", "铁匠阿火", "药师阿苓", "行商阿贵", "船夫阿潮", "向导阿路",
	"岩松", "岩溪", "岩烽", "山岚", "山栖", "山遥", "山隐", "山行", "山青", "山也",
	"海潮", "海岳", "海宁", "海屿", "海遥", "海客", "海若", "海晏", "海棠", "海桐",
	"云帆", "云川", "云深", "云归", "云栖", "云岫", "云开", "云止", "云水", "云客",
	"星野", "星垂", "星回", "星阑", "星移", "星沉", "星桥", "星槎", "星罗", "星汉",
	"风起", "风徐", "风禾", "风吟", "风渡", "风来", "风止", "风絮", "风信", "风亭",
	"月明", "月出", "月落", "月华", "月见", "月浅", "月沉", "月半", "月下", "月满",
	"雨歇", "雨霁", "雨眠", "雨桐", "雨泽", "雨萌", "雨航", "雨辰", "雨墨", "雨帆",
	"知秋", "知夏", "知白", "知行", "知远", "知微", "知许", "知鱼", "知归", "知乐",
	"念安", "念初", "念慈", "念北", "念真", "念之", "念远", "念青", "念乔", "念川",
	"景行", "景明", "景和", "景云", "景川", "景澄", "景曜", "景初", "景略", "景辰",
	"承安", "承泽", "承远", "承宇", "承平", "承影", "承渊", "承志", "承曦", "承望",
	"若水", "若谷", "若愚", "若溪", "若木", "若离", "若初", "若宁", "若云", "若尘",
	"以宁", "以沫", "以南", "以安", "以恒", "以晴", "以默", "以舟", "以诺", "以棠",
	"一苇", "一川", "一诺", "一鸣", "一叶", "一帆", "一粟", "一墨", "一澄", "一禾",
	"三七", "百川", "千山", "万里", "九歌", "七弦", "五岳", "四时", "两仪", "十方",
	"老石头", "大山", "大河", "大树", "大海", "大牛", "大石", "阿土", "阿水", "阿火",
	"巴图", "乌兰", "苏和", "塔拉", "朝鲁", "哈森", "那仁", "格根", "额尔敦", "宝音",
	"卡洛", "米洛", "罗兰", "尤里", "伊凡", "安东", "维克", "萨沙", "莉娅", "妮可",
	"艾拉", "莫娜", "露西", "蒂娜", "索菲", "艾米", "贝拉", "朵拉", "伊芙", "珊娜",
}

var simPartyFamilies = []string{
	"晨曦之翼", "石器之友", "猎龙团", "海风小队", "无名氏", "星辰会", "朝阳家族", "山岳同盟",
	"渔村联盟", "流浪者", "蓝海骑士团", "暮光之城", "极速车队", "守望者", "拓荒队", "金色麦田",
	"北岛猎人会", "南岛商队", "吉鲁开拓团", "萨村自卫队", "加加勇士团", "卡鲁它那船队", "奇努伊潜水队", "福尔德守备队",
	"伊甸远征军", "火城铁匠会", "风城旅团", "水城歌队", "岩石高原", "琉璃之心", "碧青之森", "深红之焰",
	"玄黄之土", "漆黑之夜", "白狼之牙", "青龙之鳞", "长风商会", "听潮阁", "观星社", "同舟会",
}

var simPartyLines = []string{
	"这里的怪经验还不错。", "差个补血的，有人吗？", "刚才那场有点险。", "补给带够了没？",
	"慢慢来，不急。", "这一带人挺多的。", "我再打几场就回村。", "今天运气一般。",
	"组队练级最开心了。", "前面那队打得真快。", "等我队友补个血。", "好久没来这里了。",
}

var simPartyVillageLines = []string{
	"拍卖行又换新货了。", "去看看拍卖行吧。", "今天村里人真多。", "我在等队友一起出发。",
	"听说有人在卖练好的宠物。", "先补给，再去练级。", "有人要组队吗？", "村长今天心情不错。",
}

// simParty 一组模拟玩家。
type simParty struct {
	id         int
	spot       int // simPartySpots 的下标
	members    []*entity
	mode       int // 0 站着聊天 1 走动
	target     [2]int
	hasTarget  bool
	nextMove   time.Time
	pauseUntil time.Time
	dieAt      time.Time
	lines      []string
}

// simPartyFollow 队员 m 跟着排在前面的 q，保持隔一格（两人的格距正好 2）。
func (w *World) simPartyFollow(p *simParty, sp *simPartySpot, m, q *entity) {
	near := func(x, y int) int { // 这一格离最近的队友有几格
		best := 99
		for _, o := range p.members {
			if o != m {
				best = min(best, max(abs(o.x-x), abs(o.y-y)))
			}
		}
		return best
	}
	dist := max(abs(q.x-m.x), abs(q.y-m.y))
	bx, by, found := 0, 0, false
	switch {
	case dist > 2: // 落后了：朝前面那位走一步（正对着走不通就试两侧）
		d0 := moveDir(sign(q.x-m.x), sign(q.y-m.y))
		for _, k := range []int{0, 1, -1} {
			d := (d0 + k + 8) % 8
			x, y := m.x+MOVE[d][0], m.y+MOVE[d][1]
			if w.simPartyOK(sp.floor, x, y, sp, p) && !p.mateAt(x, y, m) && near(x, y) >= 2 {
				bx, by, found = x, y, true
				break
			}
		}
		if !found && dist > 6 && w.simPartyOK(sp.floor, q.x-sign(q.x-m.x)*2, q.y-sign(q.y-m.y)*2, sp, p) && !p.mateAt(q.x-sign(q.x-m.x)*2, q.y-sign(q.y-m.y)*2, m) {
			bx, by, found = q.x-sign(q.x-m.x)*2, q.y-sign(q.y-m.y)*2, true // 被地形卡住、落得太远：直接跟到他身后隔一格的地方
		}
	case near(m.x, m.y) < 2: // 贴到队友身边了（队长折回来、拐弯）：往离大家远一点的格子让一步
		cur := near(m.x, m.y)
		for d := 0; d < 8; d++ {
			x, y := m.x+MOVE[d][0], m.y+MOVE[d][1]
			if n := near(x, y); n > cur && max(abs(q.x-x), abs(q.y-y)) <= 3 && w.simPartyOK(sp.floor, x, y, sp, p) && !p.mateAt(x, y, m) {
				bx, by, cur, found = x, y, n, true
			}
		}
	}
	if !found {
		return
	}
	m.dir = moveDir(sign(bx-m.x), sign(by-m.y))
	m.x, m.y = bx, by
	w.broadcastMove(m)
}

// mateAt 这一格上有没有同队的别人（不让两个队员站到同一格）。
func (p *simParty) mateAt(x, y int, self *entity) bool {
	for _, m := range p.members {
		if m != self && m.x == x && m.y == y {
			return true
		}
	}
	return false
}

type simPartyState struct {
	parties    []*simParty
	byEntity   map[int]*simParty
	seq        int
	nextCheck  time.Time
	nextChat   time.Time
	lastNear   map[int]time.Time // 落点 → 最近一次有真人在附近
	spotTarget map[int]int       // 落点 → 这一轮要放几组
	entities   int
}

// simPartyOf 这个实体是不是模拟队伍的成员。
func (w *World) simPartyOf(id int) *simParty {
	if w.simParties.byEntity == nil {
		return nil
	}
	return w.simParties.byEntity[id]
}

// simPartyBlocked 这一格不能放 / 不能走进去：传送点与它旁边一圈、别的 NPC 面前一圈、别的实体正站着的格子。
func (w *World) simPartyBlocked(floor, x, y int, self *simParty) bool {
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			if _, ok := w.game.Warps[floor][[2]int{x + dx, y + dy}]; ok {
				return true
			}
		}
	}
	for _, o := range w.floors[floor] {
		if o.kind != "npc" {
			continue
		}
		if sp := w.simPartyOf(o.id); sp != nil {
			if sp != self && o.x == x && o.y == y {
				return true
			}
			continue
		}
		if abs(o.x-x) <= 1 && abs(o.y-y) <= 1 {
			return true
		}
	}
	return false
}

func (w *World) simPartyOK(floor, x, y int, sp *simPartySpot, self *simParty) bool {
	fo := w.game.Floors[floor]
	return fo != nil && abs(x-sp.x) <= sp.radius && abs(y-sp.y) <= sp.radius &&
		w.game.Tiles.Walkable(fo, x, y) && !w.simPartyBlocked(floor, x, y, self)
}

// simPartyRealNear 落点附近有没有真人（战斗中的也算），回传最近一位的纪元是否够。
func (w *World) simPartyRealNear(sp *simPartySpot) (near bool, eraOK bool) {
	for _, p := range w.floors[sp.floor] {
		if p.kind != "player" || p.isClone || p.client == nil {
			continue
		}
		if abs(p.x-sp.x) <= simPartyNear && abs(p.y-sp.y) <= simPartyNear {
			near = true
			if w.getEra(p) >= floorRequiredEra(sp.floor) {
				eraOK = true
			}
		}
	}
	return
}

// simPartyLook 抽一个人物形象（12 种人物 × 4 色）与能骑的老虎 / 雷龙（Ride.Sprite 验证，色系匹配），复用陪打队友的做法（cloneparty.go）。
// usedBody：同一组里已经用过的人物种类。回传 (头上的形象, 人物原形象)；不骑就两者相同。
func (w *World) simPartyLook(usedBody map[int]bool, dragonUsed *bool) (shown, body int) {
	var bodies []int
	for k := 0; k < 12; k++ {
		if !usedBody[k] {
			bodies = append(bodies, k)
		}
	}
	if len(bodies) == 0 {
		for k := 0; k < 12; k++ {
			bodies = append(bodies, k)
		}
	}
	k := bodies[w.rnd.IntN(len(bodies))]
	usedBody[k] = true
	c := w.rnd.IntN(4)
	body = 100000 + 20*k + 5*c
	shown = body
	if w.rnd.IntN(100) < 55 && w.game.Ride != nil { // 一半多的人骑着老虎或雷龙
		var rides []int
		for _, eid := range cloneMateTigers {
			rides = append(rides, eid)
		}
		if !*dragonUsed {
			rides = append(rides, cloneMateDragons...)
		}
		w.rnd.Shuffle(len(rides), func(i, j int) { rides[i], rides[j] = rides[j], rides[i] })
		for _, eid := range rides {
			if !w.cloneMateCanRide(body, eid) {
				continue
			}
			tp := w.game.Battle.Temps[w.game.Battle.Enemies[eid].TempNo]
			if s := w.game.Ride.Sprite(body, body, tp.Image, 0); s != 0 {
				shown = s
				if slices.Contains(cloneMateDragons, eid) {
					*dragonUsed = true
				}
				break
			}
		}
	}
	return
}

// spawnSimParty 在落点 sp 周围放一组新的模拟玩家；放不下（找不到可站的格子、实体数到上限）回 false。
func (w *World) spawnSimParty(si int, now time.Time) bool {
	sp := &simPartySpots[si]
	st := &w.simParties
	fo := w.game.Floors[sp.floor]
	if fo == nil || w.game.Battle == nil {
		return false
	}
	size := 1 + w.rnd.IntN(sp.maxSize)
	if sp.village && w.rnd.IntN(100) < 40 {
		size = 1 // 村里有一部分是单人
	}
	if st.entities+size > simPartyMaxEntities {
		return false
	}
	// 队长的位置：落点附近随机可站的格子
	var lx, ly int
	found := false
	for try := 0; try < 40; try++ {
		x, y := sp.x+w.rnd.IntN(2*sp.radius+1)-sp.radius, sp.y+w.rnd.IntN(2*sp.radius+1)-sp.radius
		if w.simPartyOK(sp.floor, x, y, sp, nil) {
			lx, ly, found = x, y, true
			break
		}
	}
	if !found {
		return false
	}
	party := &simParty{id: st.seq, spot: si, dieAt: now.Add(simPartyLifeMin + time.Duration(w.rnd.Int64N(int64(simPartyLifeSpan)))),
		nextMove: now.Add(time.Duration(500+w.rnd.IntN(2500)) * time.Millisecond)}
	if sp.village {
		party.lines = simPartyVillageLines
	} else {
		party.lines = simPartyLines
	}
	if w.rnd.IntN(100) < 60 {
		party.mode = 1 // 走动；其余站着
	}
	usedBody := map[int]bool{}
	dragonUsed := false
	famName := simPartyFamilies[w.rnd.IntN(len(simPartyFamilies))]
	// 同一张地图上已经在场的模拟玩家用过的名字不再用（以前只管同一组；人多了以后一屏会看到同名的）
	usedName := map[string]bool{}
	for _, q := range st.parties {
		if simPartySpots[q.spot].floor == sp.floor {
			for _, m := range q.members {
				usedName[m.name] = true
			}
		}
	}
	baseLv := sp.lvLo + w.rnd.IntN(sp.lvHi-sp.lvLo+1)
	// 队员站在队长周围、彼此隔一格的格子上（2026-11-28 用户定：肩并肩站时头上的家族名和名字糊在一起）
	slots := [][2]int{{lx, ly}}
	for _, d := range [][2]int{{-2, 0}, {-4, 0}, {-2, -2}, {0, -2}, {-2, 2}, {0, 2}, {-4, -2}, {-4, 2}, {2, 0}, {2, 2}, {2, -2}, {-6, 0}, {0, -4}, {0, 4}} {
		if len(slots) >= size {
			break
		}
		x, y := lx+d[0], ly+d[1]
		if w.simPartyOK(sp.floor, x, y, sp, party) {
			dup := false
			for _, s := range slots {
				dup = dup || s == [2]int{x, y}
			}
			if !dup {
				slots = append(slots, [2]int{x, y})
			}
		}
	}
	for i := range slots {
		shown, _ := w.simPartyLook(usedBody, &dragonUsed)
		var name string
		for try := 0; try < 60; try++ {
			name = simPartyNames[w.rnd.IntN(len(simPartyNames))]
			if !usedName[name] {
				break
			}
		}
		usedName[name] = true
		lv := max(1, baseLv+w.rnd.IntN(5)-2)
		st.seq++
		id := simPartyIDBase + st.seq
		e := &entity{
			id: id, kind: "npc", name: name, sprite: shown, floor: sp.floor, x: slots[i][0], y: slots[i][1], dir: w.rnd.IntN(8),
			level: lv, simLeader: i == 0 && len(slots) > 1, dispTrans: randDispTrans(),
			npc: &data.NPC{Name: name, Floor: sp.floor, X: slots[i][0], Y: slots[i][1], Sprite: shown, Function: "PSWildPlayer"},
		}
		e.fm.Name = famName
		w.addToFloor(e)
		w.announce(e)
		party.members = append(party.members, e)
		if st.byEntity == nil {
			st.byEntity = map[int]*simParty{}
		}
		st.byEntity[id] = party
		st.entities++
	}
	st.parties = append(st.parties, party)
	return true
}

// removeSimParty 收掉一组（通知附近的真人它们消失了）。
func (w *World) removeSimParty(p *simParty) {
	for _, e := range p.members {
		w.removeFromFloor(e)
		delete(w.simParties.byEntity, e.id)
		w.simParties.entities--
	}
	for i, q := range w.simParties.parties {
		if q == p {
			w.simParties.parties = append(w.simParties.parties[:i], w.simParties.parties[i+1:]...)
			break
		}
	}
}

// stepSimParty 让一组往前走一步：队长朝目标格走一格（不出范围、不走进不可走 / 被挡的格子），队员隔一格跟着（simPartyFollow）。
func (w *World) stepSimParty(p *simParty, now time.Time) {
	sp := &simPartySpots[p.spot]
	lead := p.members[0]
	if p.mode == 0 { // 站着聊天：偶尔转个方向
		if w.rnd.IntN(4) == 0 {
			for _, m := range p.members {
				m.dir = w.rnd.IntN(8)
				w.broadcastMove(m)
			}
		}
		p.nextMove = now.Add(time.Duration(2500+w.rnd.IntN(3500)) * time.Millisecond)
		return
	}
	if !p.hasTarget || (lead.x == p.target[0] && lead.y == p.target[1]) {
		if p.hasTarget { // 走到了：歇一会再选下一个目标
			p.hasTarget = false
			p.nextMove = now.Add(time.Duration(2000+w.rnd.IntN(6000)) * time.Millisecond)
			return
		}
		for try := 0; try < 12; try++ {
			x, y := sp.x+w.rnd.IntN(2*sp.radius+1)-sp.radius, sp.y+w.rnd.IntN(2*sp.radius+1)-sp.radius
			if w.simPartyOK(sp.floor, x, y, sp, p) {
				p.target, p.hasTarget = [2]int{x, y}, true
				break
			}
		}
		if !p.hasTarget {
			p.nextMove = now.Add(3 * time.Second)
			return
		}
	}
	// 朝目标走一格：先试直走的方向，再试它两侧的方向
	dx, dy := sign(p.target[0]-lead.x), sign(p.target[1]-lead.y)
	d0 := moveDir(dx, dy)
	moved := false
	for _, k := range []int{0, 1, -1, 2, -2} {
		d := (d0 + k + 8) % 8
		nx, ny := lead.x+MOVE[d][0], lead.y+MOVE[d][1]
		if !w.simPartyOK(sp.floor, nx, ny, sp, p) || p.mateAt(nx, ny, lead) {
			continue
		}
		// 队员跟着，前后隔一格：每位队员看排在自己前面的那一位——离得超过两格就朝他走一步，贴到身边了就往外让一步，正好隔一格就不动
		lead.x, lead.y, lead.dir = nx, ny, d
		w.broadcastMove(lead)
		for i, m := range p.members[1:] {
			w.simPartyFollow(p, sp, m, p.members[i])
		}
		moved = true
		break
	}
	if !moved {
		p.hasTarget = false // 被挡住了：换个目标
		p.nextMove = now.Add(2 * time.Second)
		return
	}
	p.nextMove = now.Add(time.Duration(900+w.rnd.IntN(900)) * time.Millisecond) // 一步约 1~1.8 秒：慢慢走
}

// tickSimParties 由巴士时钟（每 0.3 秒）驱动：走动；每 simPartyCheckEvery 检查一次生成 / 回收；偶尔冒一句话。
func (w *World) tickSimParties() {
	if !w.PrivateServer || w.game.Battle == nil {
		return
	}
	st := &w.simParties
	now := w.now()
	for _, p := range st.parties {
		if len(p.members) > 0 && !now.Before(p.nextMove) {
			w.stepSimParty(p, now)
		}
	}
	if now.Before(st.nextCheck) {
		return
	}
	st.nextCheck = now.Add(simPartyCheckEvery)
	if st.lastNear == nil {
		st.lastNear, st.spotTarget = map[int]time.Time{}, map[int]int{}
	}
	count := map[int]int{}
	for _, p := range append([]*simParty(nil), st.parties...) {
		sp := &simPartySpots[p.spot]
		near, _ := w.simPartyRealNear(sp)
		if near {
			st.lastNear[p.spot] = now
		}
		if now.After(p.dieAt) || now.Sub(st.lastNear[p.spot]) > time.Minute { // 到期换批新的，或真人走开一分钟了
			w.removeSimParty(p)
			continue
		}
		count[p.spot]++
	}
	for si := range simPartySpots {
		sp := &simPartySpots[si]
		near, eraOK := w.simPartyRealNear(sp)
		if !near || !eraOK {
			continue
		}
		st.lastNear[si] = now
		if _, ok := st.spotTarget[si]; !ok || count[si] == 0 {
			st.spotTarget[si] = sp.minG + w.rnd.IntN(sp.maxG-sp.minG+1)
		}
		if count[si] < st.spotTarget[si] && w.spawnSimParty(si, now) { // 一次检查只补一组，错开出现
			count[si]++
		}
	}
	// 偶尔让一位队长在附近真人头顶冒一句话
	if len(st.parties) > 0 && !now.Before(st.nextChat) {
		st.nextChat = now.Add(simPartyChatEvery)
		p := st.parties[w.rnd.IntN(len(st.parties))]
		if len(p.members) > 0 {
			w.broadcastNpcSpeech(p.members[0], p.lines[w.rnd.IntN(len(p.lines))])
		}
	}
}

// simPartyLine 点到模拟队伍成员时他说的话（psWildTalk 用）。
func (w *World) simPartyLine(n *entity) (string, bool) {
	if p := w.simPartyOf(n.id); p != nil {
		return p.lines[rand.IntN(len(p.lines))], true
	}
	return "", false
}
