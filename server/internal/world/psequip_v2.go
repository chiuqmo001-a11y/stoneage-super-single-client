package world

import (
	"fmt"
	"slices"
	"strings"
)

// psequip_v2.go 实现已定稿的「装备四大块」：
// 1. 合成素材 NPC（PSMatShop）：12 种物理素材 + 11 系精灵素材（1~10级基础/精炼 + 11~15级奇亚/莫旱/蒙哲/亚桑/欧那），全石币，分版本解锁，支持 5 连大礼包。
// 2. PK 专用道具 NPC（PSPKShop）：光/镜/守、地水火风加强/极光反转/彩虹/调和、异常爪/净化兜、B2/B3/B4，全石币，分版本解锁。
// 3. 四阶任务神装点券店（T1 50~80券 / T2 120~200券 / T3 500~750券 / T4 900~1200券，分版本解锁 + 统一石币手续费，已彻底删除原 4 件过渡滋润铠）。
// 4. 新手大礼包升级：角色色系匹配官方 Lv.1 老虎 + 随机五色人龙 + 新手猛毒枪(克隆 261) + 新手滋润铠(克隆 1036，免气滋润 Lv3) + 2万石币 + 100点券。

const (
	psSeqMatMain = 9380 // 合成素材 NPC 主菜单（物理 vs 精灵）
	psSeqMatPick = 9382 // 选具体素材购买（单件或 5 连大礼包）
	psSeqPKMain  = 9383 // PK 专用道具 NPC：分页的道具店清单（分类并成分页）
	psSeqQEqTier = 9385 // 已不用：四阶任务神装并进中级点券商城（psSeqMidMain）的分页清单（2026-11-28），编号留着免得撞号
)

// ---------------- 1. 合成素材 NPC（全石币 · 物理 + 11系精灵 · 分版本解锁 · 支持 5 连包） ----------------

type psMatOffer struct {
	ItemID int
	Label  string
	Price  int // 单价（5连包为 Price*5）
}

type psMatGroup struct {
	MinEra int
	Ver    string
	Title  string
	Items  []psMatOffer
}

var psPhysMatGroups = []psMatGroup{
	{
		Era25, "2.5", "[2.5]精炼8~9级物理素材",
		[]psMatOffer{
			{24643, "精炼之石8×5包 (2.5万石)", 5000},
			{24652, "精炼之木8×5包 (2.5万石)", 5000},
			{24661, "精炼之骨8×5包 (2.5万石)", 5000},
			{24670, "精炼之牙8×5包 (2.5万石)", 5000},
			{24679, "精炼之皮8×5包 (2.5万石)", 5000},
			{24644, "精炼之石9×5包 (4万石)", 8000},
			{24653, "精炼之木9×5包 (4万石)", 8000},
			{24671, "精炼之牙9×5包 (4万石)", 8000},
			{24680, "精炼之皮9×5包 (4万石)", 8000},
		},
	},
	{
		Era25, "2.5", "[2.5]10级经典物理素材",
		[]psMatOffer{
			{11809, "发红光的石(10)×5包 5万石", 10000},
			{11819, "神木(10)×5包 5万石", 10000},
			{11829, "龙骨化石(10)×5包 5万石", 10000},
			{11839, "太阳之牙(10)×5包 5万石", 10000},
			{11849, "耐用的皮(10)×5包 5万石", 10000},
			{11859, "龙之爪(10)×5包 5万石", 10000},
			{11869, "天空三连贝(10)×5包 5万石", 10000},
			{11879, "千年龟壳(10)×5包 5万石", 10000},
			{11889, "切不断的绳(10)×5包 5万石", 10000},
			{11899, "千年花(10)×5包 5万石", 10000},
			{11909, "创造的黏土(10)×5包 5万石", 10000},
			{11919, "龙之鳞(10)×5包 5万石", 10000},
			{11929, "世界树的叶(10)×5包 5万石", 10000},
			{12009, "最上级水晶(10)×5包 5万石", 10000},
		},
	},
	{
		Era40, "4.0", "[4.0+]11级高阶物理素材",
		[]psMatOffer{
			{13074, "有光晕红石(11)×5包 7.5万石", 15000},
			{13075, "特选神木(11)×5包 7.5万石", 15000},
			{13076, "稀少龙骨(11)×5包 7.5万石", 15000},
			{13077, "光之牙(11)×5包 7.5万石", 15000},
			{13078, "最好的皮(11)×5包 7.5万石", 15000},
			{13079, "最强之爪(11)×5包 7.5万石", 15000},
			{13080, "神秘三连贝(11)×5包 7.5万石", 15000},
			{13081, "未知的壳(11)×5包 7.5万石", 15000},
			{13082, "最坚实的绳(11)×5包 7.5万石", 15000},
			{13083, "不知名的花(11)×5包 7.5万石", 15000},
			{13084, "梦幻黏土(11)×5包 7.5万石", 15000},
			{13085, "圣兽之鳞(11)×5包 7.5万石", 15000},
			{13086, "梦之树叶(11)×5包 7.5万石", 15000},
			{13087, "梦幻水晶(11)×5包 7.5万石", 15000},
		},
	},
	{
		Era40, "4.0", "[4.0+]11-13级奇亚莫旱蒙哲",
		[]psMatOffer{
			{20948, "奇亚之石(11)×5包 7.5万石", 15000},
			{20961, "奇亚之木(11)×5包 7.5万石", 15000},
			{20973, "奇亚之皮(11)×5包 7.5万石", 15000},
			{21583, "奇亚之牙(11)×5包 7.5万石", 15000},
			{20949, "莫旱之石(12)×5包 10万石", 20000},
			{20962, "莫旱之木(12)×5包 10万石", 20000},
			{20974, "莫旱之皮(12)×5包 10万石", 20000},
			{20957, "蒙哲之石(13)×5包 15万石", 30000},
			{20963, "蒙哲之木(13)×5包 15万石", 30000},
			{20975, "蒙哲之皮(13)×5包 15万石", 30000},
			{21585, "蒙哲之牙(13)×5包 15万石", 30000},
			{21011, "蒙哲之丝(13)×5包 15万石", 30000},
		},
	},
	{
		Era60, "6.0~8.0", "[6.0+]14-15级亚桑/欧那",
		[]psMatOffer{
			{20958, "亚桑之石(14)×5包 25万石", 50000},
			{20964, "亚桑之木(14)×5包 25万石", 50000},
			{20976, "亚桑之皮(14)×5包 25万石", 50000},
			{21586, "亚桑之牙(14)×5包 25万石", 50000},
			{20959, "欧那之石(15)×5包 40万石", 80000},
			{20965, "欧那之木(15)×5包 40万石", 80000},
			{20971, "欧那之骨(15)×5包 40万石", 80000},
			{20977, "欧那之皮(15)×5包 40万石", 80000},
			{21587, "欧那之牙(15)×5包 40万石", 80000},
			{21013, "欧那之丝(15)×5包 40万石", 80000},
			{21073, "欧那水晶(15)×5包 40万石", 80000},
			{21025, "欧那之鳞(15)×5包 40万石", 80000},
		},
	},
}

var psSpiritMatGroups = []psMatGroup{
	{
		Era25, "2.5", "[2.5]10级11系精灵素材",
		[]psMatOffer{
			{11989, "灵草(回复10)×5包 5万石", 10000},
			{11999, "反魂草(复活10)×5包 5万石", 10000},
			{11939, "强力鸟衣草(毒10)×5包 4万石", 8000},
			{11979, "幸福草(眠10)×5包 4万石", 8000},
			{11949, "石化草(石10)×5包 4万石", 8000},
			{11959, "忘忧草(乱10)×5包 4万石", 8000},
			{11969, "酒仙草(醉10)×5包 4万石", 8000},
			{12019, "星之砂(地10)×5包 4万石", 8000},
			{12029, "奇迹水滴(水10)×5包 4万石", 8000},
			{12039, "火焰草(火10)×5包 4万石", 8000},
			{12049, "朵拉羽毛(风10)×5包 4万石", 8000},
		},
	},
	{
		Era40, "4.0", "[4.0+]11级11系精灵素材",
		[]psMatOffer{
			{21668, "磷暄草(回复11)×5包 8万石", 16000},
			{21667, "拾酱草(复活11)×5包 8万石", 16000},
			{22156, "深核草(毒11)×5包 6.5万石", 13000},
			{22160, "梦萝草(眠11)×5包 6.5万石", 13000},
			{22157, "灰纳草(石11)×5包 6.5万石", 13000},
			{22158, "芸酢草(乱11)×5包 6.5万石", 13000},
			{22159, "浊渍草(醉11)×5包 6.5万石", 13000},
			{22161, "月之砂(地11)×5包 6.5万石", 13000},
			{22162, "圣洁之水(水11)×5包 6.5万石", 13000},
			{22163, "炙烈草(火11)×5包 6.5万石", 13000},
			{22164, "塔斯羽毛(风11)×5包 6.5万石", 13000},
		},
	},
	{
		Era40, "4.0", "[4.0+]13级蒙哲11系精灵",
		[]psMatOffer{
			{21059, "蒙哲复原素(回复)×5包 15万石", 30000},
			{21065, "蒙哲密药(复活)×5包 15万石", 30000},
			{21029, "蒙哲毒素(猛毒)×5包 12.5万石", 25000},
			{21053, "蒙哲安眠药(昏睡)×5包 12.5万石", 25000},
			{21035, "蒙哲石化粉(石化)×5包 12.5万石", 25000},
			{21041, "蒙哲混乱素(混乱)×5包 12.5万石", 25000},
			{21047, "蒙哲酒醉粉(酒醉)×5包 12.5万石", 25000},
			{21077, "蒙哲之砂(地精灵)×5包 12.5万石", 25000},
			{21083, "蒙哲之泉(水精灵)×5包 12.5万石", 25000},
			{21089, "蒙哲火炎粉(火精灵)×5包 12.5万石", 25000},
			{21095, "蒙哲羽毛粉(风精灵)×5包 12.5万石", 25000},
		},
	},
	{
		Era60, "6.0~8.0", "[6.0+]15级欧那顶级精灵",
		[]psMatOffer{
			{21061, "欧那复原素(回复)×5包 40万石", 80000},
			{21067, "欧那密药(复活)×5包 40万石", 80000},
			{21031, "欧那毒素(猛毒)×5包 35万石", 70000},
			{21055, "欧那安眠药(昏睡)×5包 35万石", 70000},
			{21037, "欧那石化粉(石化)×5包 35万石", 70000},
			{21043, "欧那混乱素(混乱)×5包 35万石", 70000},
			{21049, "欧那酒醉粉(酒醉)×5包 35万石", 70000},
			{21079, "欧那之砂(地精灵)×5包 35万石", 70000},
			{21085, "欧那之泉(水精灵)×5包 35万石", 70000},
			{21091, "欧那火炎粉(火精灵)×5包 35万石", 70000},
			{21097, "欧那羽毛粉(风精灵)×5包 35万石", 70000},
		},
	},
}

// allMatGroups 合成素材行商的分组清单：按版本从早到晚排（2026-11-27 用户点名），同版本里物理在前、精灵在后，各组内维持原顺序。
func allMatGroups() []psMatGroup {
	out := make([]psMatGroup, 0, len(psPhysMatGroups)+len(psSpiritMatGroups))
	out = append(out, psPhysMatGroups...)
	out = append(out, psSpiritMatGroups...)
	slices.SortStableFunc(out, func(a, b psMatGroup) int { return a.MinEra - b.MinEra })
	return out
}

// openMatShopMain 合成素材行商第一层：原版道具店样式的分类清单，一行一个分组，按版本从早到晚排；点一组进去才是那一组的清单（openMatShopGroupShop）。
func (w *World) openMatShopMain(p, n *entity) {
	w.psPlainSend(p, n, psSeqMatMain, n.name, "合成素材的各个分组，点一组进去挑。\n每包 5 个，礼盒装。", w.matShopMainRows(p), nil)
}

func (w *World) openMatShopGroupShop(p, n *entity, gidx int) {
	grps := allMatGroups()
	if gidx < 0 || gidx >= len(grps) {
		return
	}
	grp := grps[gidx]
	if w.getEra(p) < grp.MinEra {
		w.sysMsg(p, fmt.Sprintf("【合成素材行商】「%s」%s！", grp.Title, eraUnlockText(grp.MinEra)), colorRed)
		return
	}
	p.boxPage = gidx
	rows := make([]psShopRow, 0, len(grp.Items))
	for _, it := range grp.Items {
		rows = append(rows, psShopRow{name: psBareName(it.Label), itemID: packGiftShellID, price: it.Price * 5,
			info: psInfo(w.psVerLine(p, grp.MinEra), w.psMatMemo(it.ItemID), psMatLevel(it.Label))})
	}
	gname := strings.TrimSpace(psVerTagRe.ReplaceAllString(grp.Title, ""))
	w.psShopTableSend(p, n, psSeqMatPick, n.name+"："+gname, fmt.Sprintf("身上 %s 石币", psComma(p.char.Gold)), "每包 5 个，礼盒装。选一样，按「确定」。", rows)
}

// psMatLevel 名字括号里只写数字的是素材等级（「奇亚之石(11)」）：挪进说明区写成「等级 11」；写效果的括号（「灵草(回复10)」）道具原说明里已经有了。
func psMatLevel(label string) string {
	note := psNoteOf(label)
	if note == "" || strings.Trim(note, "0123456789") != "" {
		return ""
	}
	return "等级 " + note
}

// psMatMemo 素材的道具原说明（连续空格收成一个）。
func (w *World) psMatMemo(id int) string {
	if def := w.game.Items[id]; def != nil {
		return psSquash(def.Memo)
	}
	return ""
}

func (w *World) handleMatShopMain(p, n *entity, button, idx int) {
	grps := allMatGroups()
	if idx < 1 || idx > len(grps) {
		return
	}
	w.openMatShopGroupShop(p, n, idx-1)
}

func (w *World) handleMatShopPick(p *entity, idx int) {
	grps := allMatGroups()
	gid := p.boxPage
	if gid < 0 || gid >= len(grps) {
		return
	}
	grp := grps[gid]
	if w.getEra(p) < grp.MinEra || idx < 1 || idx > len(grp.Items) {
		return
	}
	of := grp.Items[idx-1]
	packPrice := of.Price * 5
	cost := psCost{Gold: packPrice}
	if !w.psCheckPay(p, cost, fmt.Sprintf("购买「%s」", of.Label)) {
		return
	}
	ids := []int{of.ItemID, of.ItemID, of.ItemID, of.ItemID, of.ItemID}
	pack := w.makePackItem(of.Label, ids, false)
	if pack == nil {
		w.sysMsg(p, "该素材模板暂不可用。", colorRed)
		return
	}
	if w.addItem(p.inv, pack) < 0 {
		w.sysMsg(p, "道具栏已满，请先留 1 格空位！", colorRed)
		return
	}
	w.psPay(p, cost)
	w.sysMsg(p, fmt.Sprintf("【合成素材】花费 %d 石币购得【%s】（留足 4 格空位双击拆包）！", packPrice, of.Label), colorYellow)
}

// ---------------- 2. PK 专用道具 NPC（1 位 NPC · 全石币 · 分版本解锁） ----------------

type psPKCategory struct {
	MinEra int
	Ver    string
	Title  string
	Items  []psItemOffer
}

var psPKCatalog = []psPKCategory{
	{
		Era25, "2.5", "[2.5]日常/PK高级补血补气",
		[]psItemOffer{
			{12807, "高级生鱼片(全体回250) 3000石", 3000},
			{12808, "豪华船生鱼片(全体回500) 8000石", 8000},
			{12659, "梦幻的汤(全体回500) 8000石", 8000},
			{2400, "阿布的水(回100气) 2000石", 2000},
			{12804, "鱼贝三大汤(100气300耐) 5000石", 5000},
			{20206, "全快蛋糕(100气3000耐) 1.5万石", 15000},
		},
	},
	{
		Era25, "2.5", "[2.5]光/镜/守护身符 Lv1~3",
		[]psItemOffer{
			{1455, "阿西美拉护身符1(光1) 5000石", 5000},
			{1457, "阿西美拉护身符3(光3) 2万石", 20000},
			{1460, "美丽尼亚护身符1(镜1) 5000石", 5000},
			{1462, "美丽尼亚护身符3(镜3) 2万石", 20000},
			{1465, "威鲁护身符1(守1) 5000石", 5000},
			{1467, "威鲁护身符3(守3) 2万石", 20000},
		},
	},
	{
		Era25, "2.5", "[2.5]属性加强/反转/调和 Lv3",
		[]psItemOffer{
			{1264, "阿萨Lv3鸣子(地加强) 2万石", 20000},
			{1265, "阿昆尼斯Lv3鸣子(水加强) 2万石", 20000},
			{1266, "芙雷美雅Lv3鸣子(火加强) 2万石", 20000},
			{1267, "温蒂妮Lv3鸣子(风加强) 2万石", 20000},
			{10331, "极光乐器3(属性反转) 2.5万石", 25000},
			{1269, "阿鲁帖拉鸣子(彩虹) 2万石", 20000},
			{1268, "哈梅拉斯鸣子(调和) 2万石", 20000},
		},
	},
	{
		Era25, "2.5", "[2.5]异常爪/净化兜/B2双抗",
		[]psItemOffer{
			{301, "贝诺美斯Lv1爪(猛毒) 1万石", 10000},
			{315, "特洛金Lv1爪(昏睡) 1万石", 10000},
			{312, "威金娜斯Lv1爪(石化) 1万石", 10000},
			{303, "迪所斯Lv1爪(混乱) 1万石", 10000},
			{801, "美鲁菲Lv1兜(净化) 1万石", 10000},
			{11125, "合成首饰B2(毒+睡抗) 1.5万石", 15000},
			{11129, "合成首饰B2(睡+石抗) 1.5万石", 15000},
		},
	},
	{
		Era30, "3.0/4.0", "[3.0+]Lv4光镜守/属性乐器/B3双抗",
		[]psItemOffer{
			{1458, "阿西美拉护身符4(光4) 4万石", 40000},
			{1463, "美丽尼亚护身符4(镜4) 4万石", 40000},
			{1468, "威鲁护身符4(守4) 4万石", 40000},
			{1271, "阿萨Lv4竖琴(地4) 4.5万石", 45000},
			{1272, "阿昆尼斯Lv4竖琴(水4) 4.5万石", 45000},
			{1273, "芙雷美雅Lv4竖琴(火4) 4.5万石", 45000},
			{1274, "温蒂妮Lv4竖琴(风4) 4.5万石", 45000},
			{10343, "极光乐器4(属性反转4) 4.5万石", 45000},
			{18306, "合成首饰B3(毒+睡抗) 5万石", 50000},
			{18307, "合成首饰B3(毒+石抗) 5万石", 50000},
			{18309, "合成首饰B3(毒+混抗) 5万石", 50000},
		},
	},
	{
		Era60, "6.0~8.0", "[6.0+]Lv5满级光镜守/乐器/B4双抗",
		[]psItemOffer{
			{1459, "阿西美拉护身符5(光5) 8万石", 80000},
			{1464, "美丽尼亚护身符5(镜5) 8万石", 80000},
			{1469, "威鲁护身符5(守5) 8万石", 80000},
			{1278, "阿萨Lv5金币(地5) 8万石", 80000},
			{1279, "阿昆尼斯Lv5金币(水5) 8万石", 80000},
			{1280, "芙雷美雅Lv5金币(火5) 8万石", 80000},
			{1281, "温蒂妮Lv5金币(风5) 8万石", 80000},
			{1282, "哈梅拉斯金币(调和5) 8万石", 80000},
			{1283, "阿鲁帖拉金币(彩虹5) 8万石", 80000},
			{1333, "水之首饰B4(毒+石双抗) 10万石", 100000},
			{18356, "合成首饰B4(毒+睡双抗) 10万石", 100000},
			{18358, "合成首饰B4(毒+醉双抗) 10万石", 100000},
		},
	},
}

// pkShopSecs PK 专用军需官的清单：六类货各占一页（或两页），版本没到的类照样摆出来、灰掉写「版本未到」（不再有单独的分类那一层）。
func (w *World) pkShopSecs(p, n *entity) []psShopSec {
	secs := make([]psShopSec, 0, len(psPKCatalog))
	for _, c := range psPKCatalog {
		name, ver, _ := psShopRowName(c.Title)
		locked := w.getEra(p) < c.MinEra
		rows := make([]psShopRow, 0, len(c.Items))
		for _, it := range c.Items {
			r := psShopRow{name: psBareName(it.Label), itemID: it.ItemID, price: it.Price, sealed: locked, hide: eraBeyondCap(c.MinEra)}
			r.info = psInfo(append([]string{w.psVerLine(p, c.MinEra)}, w.psItemData(it.ItemID)...)...)
			rows = append(rows, r)
		}
		secs = append(secs, psShopSec{title: n.name + "：" + name, msg: fmt.Sprintf("%s 版本起卖，石币购买。", ver), rows: rows,
			buy: func(w *World, p *entity, i int) {
				if w.getEra(p) < c.MinEra {
					w.sysMsg(p, fmt.Sprintf("【PK专用军需】「%s」%s！", c.Title, eraUnlockText(c.MinEra)), colorRed)
					return
				}
				w.psBuyItemGold(p, c.Items, i)
			}})
	}
	return secs
}

// openPKShopMain PK 专用军需官：进门直接是原版道具店样式的清单，各类货用翻页分开。
func (w *World) openPKShopMain(p, n *entity) {
	w.psPlainMulti(p, n, psSeqPKMain, n.name, w.pkShopSecs(p, n))
}

// ---------------- 3. 四阶任务神装点券店（T1 50~80 / T2 120~200 / T3 500~750 / T4 900~1200，已删过渡滋润铠） ----------------

type psQuestEqOffer struct {
	ItemID int
	MinEra int
	Ver    string
	Label  string
	PriceV int
}

type psQuestEqTier struct {
	Title string
	Items []psQuestEqOffer
}

// 各梯队里的商品按版本从早到晚排（2026-11-27 用户定，同版本维持原顺序）；卖店的序号照排好的这份。
func init() {
	for i := range psQuestEquipTiers {
		slices.SortStableFunc(psQuestEquipTiers[i].Items, func(a, b psQuestEqOffer) int { return a.MinEra - b.MinEra })
	}
}

var psQuestEquipTiers = []psQuestEqTier{
	{
		"T1 常见装 (50~80券)",
		[]psQuestEqOffer{
			{18537, Era25, "2.5", "[2.5]萨姆吉尔的首饰(复活光) 50券", 50},
			{18548, Era25, "2.5", "[2.5]太阳神首饰LV3(防异常) 50券", 50},
			{20128, Era25, "2.5", "[2.5]月亮首饰LV3(不遇敌) 80券", 80},
			{19719, Era30, "3.0", "[3.0]里拉拉铠(敏+10恩惠4) 80券", 80},
		},
	},
	{
		"T2 进阶装 (120~200券)",
		[]psQuestEqOffer{
			{2765, Era25, "2.5", "[2.5]月光的手镯(复活守护) 120券", 120},
			{2775, Era25, "2.5", "[2.5]精灵王之弓(5-6连滋润3) 50券", 50},
			{20272, Era40, "4.0", "[4.0]铜铠3(防+80伤-80) 150券", 150},
			{20275, Era40, "4.0", "[4.0]铜兜3(防+40伤-40) 150券", 150},
			{20281, Era40, "4.0", "[4.0]铁棍3(攻+80伤+80) 150券", 150},
			{1695, Era40, "4.0", "[4.0]卡坦的旋风(毒雾Lv5) 150券", 150},
			{2444, Era40, "4.0", "[4.0]特级柯尔克石(石抗+15) 150券", 150},
			{21344, Era50, "5.0", "[5.0]恒冰之弓5(4-7连毒雾6) 200券", 200},
		},
	},
	{
		"T3 名装·每转限1次 (500~750券)",
		[]psQuestEqOffer{
			{19646, Era25, "2.5", "[2.5]灵力铠(防+48灵力) 500券", 500},
			{1337, Era25, "2.5", "[2.5]英雄手环(攻敏+37复活光) 550券", 550},
			{20149, Era30, "3.0", "[3.0]战士枪(攻+64) 500券", 500},
			{20150, Era30, "3.0", "[3.0]战士铠(防+52) 500券", 500},
			{20142, Era30, "3.0", "[3.0]力之手环(攻防+37) 550券", 550},
			{20145, Era30, "3.0", "[3.0]心之手环(防敏+37) 550券", 550},
			{20184, Era40, "4.0", "[4.0]亚伊欧之铠(高魔抗) 550券", 550},
			{20147, Era30, "3.0", "[3.0]双头叉(攻+75滋润Lv5) 750券", 750},
			{20175, Era40, "4.0", "[4.0]熔岩斧(攻+81恩惠Lv5) 750券", 750},
			{1714, Era60, "6.0", "[6.0]海贼王兜(净化Lv2) 550券", 550},
			{22899, Era60, "6.0", "[6.0]飞云手环(守护精灵) 650券", 650},
		},
	},
	{
		"T4 顶级装 (900~1200券)",
		[]psQuestEqOffer{
			{1292, Era25, "2.5", "[2.5]真·灵力铠(全属+20) 900券", 900},
			{1448, Era60, "6.0", "[6.0]海贼王的左手(×5治愈5) 1000券", 1000},
			{1942, Era70, "7.0", "[7.0]苍绿之枪3(攻100防45伤130) 950券", 950},
			{1945, Era70, "7.0", "[7.0]苍绿之铠3(防125伤-110) 1000券", 1000},
			{1950, Era70, "7.0", "[7.0]湛蓝之铠3(防80血135伤-110) 1050券", 1050},
			{1952, Era70, "7.0", "[7.0]焰红之枪3(攻145伤130) 1150券", 1150},
			{1957, Era70, "7.0", "[7.0]岚黄之枪3(攻100敏25伤130) 1150券", 1150},
			{1955, Era70, "7.0", "[7.0]焰红之铠3(攻45防80伤-110) 1200券", 1200},
		},
	},
}

// questEquipSecs 任务神装专柜的清单：T1～T4 四个梯队各占一页（或两页），版本没到的件灰掉写「版本未到」（不再有单独的选梯队那一层）。
// 价钱是点券，另收石币手续费（价钱栏已把手续费算进石币）。
func (w *World) questEquipSecs(p, n *entity) []psShopSec {
	secs := make([]psShopSec, 0, len(psQuestEquipTiers))
	for ti, tier := range psQuestEquipTiers {
		rows := make([]psShopRow, 0, len(tier.Items))
		for _, it := range tier.Items {
			rows = append(rows, psShopRow{name: psBareName(it.Label), itemID: it.ItemID, price: it.PriceV, cur: "券", sealed: w.getEra(p) < it.MinEra, hide: eraBeyondCap(it.MinEra),
				info: psInfo(append([]string{w.psVerLine(p, it.MinEra)}, w.psItemData(it.ItemID)...)...)})
		}
		tname, _, _ := strings.Cut(tier.Title, " (")
		secs = append(secs, psShopSec{title: n.name + "：" + tname, msg: "点券买，另收石币手续费。", rows: rows,
			buy: func(w *World, p *entity, i int) { w.handleQuestEquipBuy(p, ti, i) }})
	}
	return secs
}

func (w *World) handleQuestEquipBuy(p *entity, ti, idx int) {
	if ti < 0 || ti >= len(psQuestEquipTiers) {
		return
	}
	tier := psQuestEquipTiers[ti]
	if idx < 1 || idx > len(tier.Items) {
		return
	}
	of := tier.Items[idx-1]
	if w.getEra(p) < of.MinEra {
		w.sysMsg(p, fmt.Sprintf("【版本门禁】「%s」%s！", of.Label, eraGateText(of.MinEra)), colorRed)
		return
	}
	cost := psCost{Voucher: of.PriceV}
	if !w.psCheckPay(p, cost, fmt.Sprintf("购买「%s」", psRowName(of.Label))) {
		return
	}
	def := w.game.Items[of.ItemID]
	if def == nil {
		w.sysMsg(p, "该任务神装模板暂不可用。", colorRed)
		return
	}
	if w.addItem(p.inv, w.newItem(def)) < 0 {
		w.sysMsg(p, "道具栏已满！", colorRed)
		return
	}
	fee := w.psPay(p, cost)
	w.sysMsg(p, fmt.Sprintf("【任务神装购得】消耗 %d 点券 + %d 石币手续费，获得【%s】（余 %d 券）！", of.PriceV, fee, def.Name, w.getVouchers(p)), colorYellow)
}

// ---------------- 4. 新手大礼包（角色匹配官方老虎 + 对应配色1代人龙 + 零等级要求新手装备） ----------------

const (
	starterSpearItemID = 29901 // 新手猛毒枪（克隆自 Lv4 贝诺美斯枪，Level=0 无等级门槛）
	starterArmorItemID = 29902 // 新手滋润铠（克隆自 Lv4 铠甲，Level=0 无等级门槛 + 0MP 免气滋润 Lv3）
	packGiftShellID    = 29903 // 通用大礼包外壳（采用精美礼盒图标 24309，绝不再复用智慧果图标）
)

// registerStarterItemDefs 在服务端内存道具表中注册新手两件套与礼盒外壳道具资料。
func (w *World) registerStarterItemDefs() {
	if w.game == nil || w.game.Items == nil {
		return
	}
	if base := w.game.Items[261]; base != nil {
		cp := *base
		cp.ID = starterSpearItemID
		cp.Name = "新手猛毒枪"
		cp.SecretName = "新手猛毒枪"
		cp.Level = 0 // 取消等级要求，Lv.1 立即可装备！
		cp.Memo = "新手道具·猛毒精灵Lv4(无等级限制)"
		w.game.Items[starterSpearItemID] = &cp
	}
	if base := w.game.Items[1036]; base != nil {
		cp := *base
		cp.ID = starterArmorItemID
		cp.Name = "新手滋润铠"
		cp.SecretName = "新手滋润铠"
		cp.Level = 0 // 取消等级要求，Lv.1 立即可装备！
		cp.MagicID = 12
		cp.MagicMP = 0 // 免气滋润精灵 Lv3 (MagicID=12, 单人回复 260)
		cp.Memo = "新手道具·免气滋润精灵Lv3(无等级限制)"
		w.game.Items[starterArmorItemID] = &cp
	}
	if base := w.game.Items[20577]; base != nil {
		cp := *base
		cp.ID = packGiftShellID
		cp.Name = "精美大礼包"
		cp.SecretName = "精美大礼包"
		cp.Image = 24309 // 原版精美礼盒图标（烟火礼盒）
		cp.Level = 0
		cp.Memo = "双击拆开领取全部礼包内容"
		w.game.Items[packGiftShellID] = &cp
	}
}

// starterMatchingTigerAndRenlong 按角色形象精确匹配官方可骑老虎，并从五色 1 代人龙中随机配发 1 只战宠。
// 老虎对应（严格对齐 familyridefunction.lua 的四色老虎）：
//   - 绿虎(191 贝鲁卡) / 黄虎(192 贝鲁伊卡) / 红虎(193 格鲁西斯) / 金虎(194 金格萨贝鲁)
//
// 人龙随机池（五色 1 代经典人龙，与角色配色无关）：
//   - 绿 利则诺顿(54)、蓝 扬奇洛斯(55)、灰 邦浦洛斯(56)、红 邦奇诺(57)、黄 布鲁顿(481)
func (w *World) starterMatchingTigerAndRenlong(charSprite int) (tigerEID int, tigerName string, dragonEID int, dragonName string) {
	renlongPool := []struct {
		eid  int
		name string
	}{
		{54, "利则诺顿"},
		{55, "扬奇洛斯"},
		{56, "邦浦洛斯"},
		{57, "邦奇诺"},
		{481, "布鲁顿"},
	}
	picked := renlongPool[w.rnd.IntN(len(renlongPool))]
	cands := []struct {
		tEID, tTemp int
		tName       string
	}{
		{309, 193, "格鲁西斯"},
		{307, 191, "贝鲁卡"},
		{310, 194, "金格萨贝鲁"},
		{308, 192, "贝鲁伊卡"},
	}
	if w.game.Ride != nil && w.game.Battle != nil {
		for _, c := range cands {
			if tmp := w.game.Battle.Temps[c.tTemp]; tmp != nil {
				if w.game.Ride.Sprite(charSprite, charSprite, tmp.Image, 0) != 0 {
					return c.tEID, c.tName, picked.eid, picked.name
				}
			}
		}
	}
	return 307, "贝鲁卡", picked.eid, picked.name
}

// makeStarterLv4Equip 构建专属新手两件套（29901 新手猛毒枪 + 29902 新手滋润铠，Level=0 Lv.1 立即可穿）。
func (w *World) makeStarterLv4Equip() (spear *Item, armor *Item) {
	w.registerStarterItemDefs()
	if def := w.game.Items[starterSpearItemID]; def != nil {
		spear = w.newItem(def)
	}
	if def := w.game.Items[starterArmorItemID]; def != nil {
		armor = w.newItem(def)
		armor.Magic = &[2]int{12, 0} // 滋润的精灵 Lv3，0 MP 消耗！
	}
	return spear, armor
}
