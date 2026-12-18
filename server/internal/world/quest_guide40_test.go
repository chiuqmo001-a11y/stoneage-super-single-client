package world

import (
	"strings"
	"testing"
)

// 4.0 任务阶段指引（quest_guide40.go）：设不同的旗标、道具、宠物、楼层，确认指引落在对的阶段。

// g40Ent 做一个只有旗标、道具、宠物、楼层的玩家；flags 是 "e98"（做完）、"n98"（进行中）。
func g40Ent(floor int, flags []string, items []int, pets ...*Pet) *entity {
	e := &entity{inv: &inventory{}, pets: &petBag{Battle: -1, Ride: -1}, floor: floor}
	for _, f := range flags {
		n := 0
		for _, c := range f[1:] {
			n = n*10 + int(c-'0')
		}
		if f[0] == 'e' {
			e.setEventDone(n)
		} else {
			e.setEventNow(n)
		}
	}
	for i, id := range items {
		e.inv[9+i] = &Item{ID: id}
	}
	for i, p := range pets {
		e.pets.Pets[i] = p
	}
	return e
}

type g40Case struct {
	name  string
	floor int
	flags []string
	items []int
	pets  []*Pet
	want  []string // 指引要含的字
	not   []string // 指引不该含的字
}

func runG40(t *testing.T, id int, cases []g40Case) {
	t.Helper()
	w := &World{}
	g := questStageGuides[id]
	if g == nil {
		t.Fatalf("任务 %d 没有登记阶段指引", id)
	}
	for _, c := range cases {
		got := g(w, g40Ent(c.floor, c.flags, c.items, c.pets...))
		if !strings.HasPrefix(got, "当前阶段：") || !strings.Contains(got, "。下一步：") {
			t.Errorf("任务 %d「%s」格式不对：%s", id, c.name, got)
		}
		for _, s := range c.want {
			if !strings.Contains(got, s) {
				t.Errorf("任务 %d「%s」应含「%s」：%s", id, c.name, s, got)
			}
		}
		for _, s := range c.not {
			if strings.Contains(got, s) {
				t.Errorf("任务 %d「%s」不该含「%s」：%s", id, c.name, s, got)
			}
		}
	}
}

func TestQuestGuide40Registered(t *testing.T) {
	for _, id := range []int{39, 40, 41, 42, 43, 44, 45, 46, 77} {
		if questStageGuides[id] == nil {
			t.Errorf("4.0 任务 %d 没有登记阶段指引", id)
		}
	}
}

func TestQuestGuideKuga(t *testing.T) {
	runG40(t, 39, []g40Case{
		{name: "未接", want: []string{"还没接", "神秘老人任务", "古瓜 (14,6)"}},
		{name: "收素材，缺三样", flags: []string{"n98"}, items: []int{12201, 12144}, want: []string{"收集素材", "还缺：毛蟹、深海鱼、新鲜的贝。"}},
		{name: "素材齐", flags: []string{"n98"}, items: []int{12201, 12144, 12069, 12064, 12196}, want: []string{"已备齐", "古瓜 (14,6)"}},
		{name: "素材交了", flags: []string{"e98"}, want: []string{"汉斯 (34,16)", "1 级古瓜"}},
		{name: "领了古瓜", flags: []string{"e98", "e103", "n103"}, pets: []*Pet{{TempNo: 913, Level: 1}}, want: []string{"伊吉欧"}, not: []string{"宠物店"}},
		{name: "古瓜不在身上", flags: []string{"e98", "e103"}, want: []string{"宠物店"}},
		{name: "第一次比武输了", flags: []string{"e98", "e103", "n99"}, pets: []*Pet{{TempNo: 913, Level: 5}}, want: []string{"加加村 112,80", "连胜一百位", "欧司马 (28,26)"}, not: []string{"宠物店"}},
		{name: "过了百人道场", floor: 3008, flags: []string{"e98", "e103", "n99"}, pets: []*Pet{{TempNo: 913, Level: 5}}, want: []string{"师傅的房间", "欧司马 (28,26)"}, not: []string{"连胜一百位"}},
		{name: "比武输了古瓜不在身上", flags: []string{"e98", "e103", "n99"}, want: []string{"欧司马", "宠物店"}},
		{name: "古瓜交给欧司马", flags: []string{"e98", "e103", "e99"}, want: []string{"欧司马带古瓜去特训", "姆罗伊", "100 级古瓜", "卡鲁它那", "入场卷 C"}},
		{name: "爬猜谜塔中", floor: 845, flags: []string{"e98", "e103", "e99"}, want: []string{"在爬猜谜三兄弟的家", "参加票", "姆罗伊 (23,14)"}},
		{name: "到了猜谜塔 12 楼", floor: 850, flags: []string{"e98", "e103", "e99"}, want: []string{"12 楼", "姆罗伊 (23,14)"}, not: []string{"入场卷"}},
		{name: "100 级古瓜", flags: []string{"e98", "e103", "e99", "n100"}, pets: []*Pet{{TempNo: 914, Level: 100}}, want: []string{"雅修 (25,45)", "尼斯特产", "伊吉欧第二次比武"}, not: []string{"宠物店"}},
		{name: "买到尼斯特产", flags: []string{"e98", "e103", "e99", "e100"}, items: []int{20167}, pets: []*Pet{{TempNo: 914, Level: 100}}, want: []string{"买到了尼斯特产", "伊吉欧第二次比武"}, not: []string{"再买一包", "宠物店"}},
		{name: "尼斯特产下线丢了", flags: []string{"e98", "e103", "e99", "e100"}, pets: []*Pet{{TempNo: 914, Level: 100}}, want: []string{"不在身上了", "雅修 (25,45) 再买一包"}, not: []string{"当前阶段：买到了"}},
		{name: "找英嘉", flags: []string{"e98", "e103", "n99", "n100", "n101"}, pets: []*Pet{{TempNo: 914, Level: 100}}, want: []string{"席巴恩 (33,5)", "英嘉 (12,11)"}},
		{name: "贫民洞窟", floor: 7135, flags: []string{"e98", "e103", "n101"}, want: []string{"席思 (9,7)"}},
		{name: "英嘉的房间", floor: 7133, flags: []string{"e98", "e103", "n101"}, want: []string{"和英嘉 (12,11) 对话"}},
		{name: "拿到千年枪铠", flags: []string{"e98", "e103", "e101"}, items: []int{20168}, pets: []*Pet{{TempNo: 914, Level: 100}}, want: []string{"交给汉斯", "卡尔夫"}, not: []string{"再拿一件"}},
		{name: "千年枪铠下线丢了", flags: []string{"e98", "e103", "e101"}, pets: []*Pet{{TempNo: 914, Level: 100}}, want: []string{"不在身上了", "再拿一件", "不用再打席思"}, not: []string{"当前阶段：英嘉交给你"}},
		{name: "千年枪铠丢了人在英嘉房间", floor: 7133, flags: []string{"e98", "e103", "e101"}, pets: []*Pet{{TempNo: 914, Level: 100}}, want: []string{"找英嘉 (12,11) 再拿一件"}, not: []string{"席巴恩"}},
		{name: "找英嘉时组队提醒", flags: []string{"e98", "e103", "n101"}, pets: []*Pet{{TempNo: 914, Level: 100}}, want: []string{"组队时他不放行"}, not: []string{"宠物店"}},
		{name: "找英嘉古瓜不在", flags: []string{"e98", "e103", "n101"}, want: []string{"席巴恩不放行", "宠物店"}},
		{name: "交了枪铠", flags: []string{"e101", "e102"}, want: []string{"地魔法戒指3", "英嘉 (12,11)"}},
		{name: "拿到戒指", flags: []string{"e102", "e104"}, items: []int{20169}, want: []string{"战士铠", "战士枪"}},
		{name: "完成", flags: []string{"e104", "e105"}, items: []int{20169}, want: []string{"已完成"}, not: []string{"补领"}},
		{name: "完成但戒指丢了", flags: []string{"e104", "e105"}, want: []string{"已完成", "补领"}},
	})
}

func TestQuestGuideFireOffer(t *testing.T) {
	runG40(t, 40, []g40Case{
		{name: "未接", want: []string{"还没接", "德夫 (13,10)"}},
		{name: "接了没火把", flags: []string{"n110"}, want: []string{"拉法特 (22,21)", "圣火火把"}},
		{name: "有火把缺肉", flags: []string{"n110"}, items: []int{20173, 20202}, want: []string{"火山洞窟", "还缺：火山瑞德宝的肉、火山耶普鲁的肉、火山贝洛波波的肉"}},
		{name: "火把熄灭", flags: []string{"n110"}, items: []int{20174, 20202}, want: []string{"熄灭", "拉法特"}},
		{name: "四种肉齐", flags: []string{"n110"}, items: []int{20173, 20201, 20202, 20203, 20204}, want: []string{"已备齐", "德夫 (13,10)", "熔岩斧"}},
		{name: "完成", flags: []string{"e110"}, want: []string{"已完成", "火灵勇士任务"}},
	})
}

func TestQuestGuideFireWarrior(t *testing.T) {
	runG40(t, 41, []g40Case{
		{name: "未接", flags: []string{"e110"}, want: []string{"还没接", "辛克莱尔 (16,8)", "南边出口 (18,44)"}},
		{name: "接了在别处", flags: []string{"e110", "n111"}, want: []string{"传送点 (11,8)", "第二十层", "赫肯豪"}},
		{name: "道场第五层", floor: 60321, flags: []string{"e110", "n111"}, want: []string{"第5层", "勇士队"}},
		{name: "第二十层", floor: 60336, flags: []string{"e110", "n111"}, want: []string{"第二十层（最后一队）", "第二十队勇士 (10,11)"}, not: []string{"第20层"}},
		{name: "第二十一层", floor: 60342, flags: []string{"e110", "n111"}, want: []string{"赫肯豪 (11,11)", "忠诚之心", "门 (18,9)"}},
		{name: "完成没戒指", flags: []string{"e110", "e111"}, items: []int{20176}, want: []string{"已完成", "沙拉曼达 (29,15)", "火魔法戒指3"}},
		{name: "完成有戒指", flags: []string{"e110", "e111"}, items: []int{20176, 20177}, want: []string{"已完成", "火城黑虎任务"}, not: []string{"柯亚"}},
	})
}

func TestQuestGuideKaro(t *testing.T) {
	runG40(t, 42, []g40Case{
		{name: "未接", want: []string{"还没接", "葳娜 (15,15)", "缎带", "快捷传送「蒙达村」", "(33,25)", "(82,364)"}},
		{name: "查拉放进葳娜房间", floor: 60305, items: []int{20178}, want: []string{"葳娜的房间", "葳娜 (15,15)"}, not: []string{"查拉 (6,24) 对话"}},
		{name: "有缎带", items: []int{20178}, want: []string{"带着缎带", "查拉 (6,24)"}, not: []string{"晚上"}},
		{name: "接了", flags: []string{"n112"}, want: []string{"萨登 (22,21)", "精神结晶"}},
		{name: "精神结界", floor: 60307, flags: []string{"n112"}, want: []string{"卡罗 (15,16)", "(15,14)"}},
		{name: "精神结界已领结晶", floor: 60307, flags: []string{"n112"}, items: []int{20179}, want: []string{"已领到精神结晶", "(15,14)"}, not: []string{"对话领精神结晶"}},
		{name: "十二年前结晶丢了", floor: 7351, flags: []string{"n112"}, want: []string{"精神结晶不见了", "重新和萨登"}, not: []string{"神圣毛宝"}},
		{name: "十二年前", floor: 7351, flags: []string{"n112"}, items: []int{20179}, want: []string{"葳娜 (39,46)", "神圣毛宝"}},
		{name: "有片段1", floor: 60309, flags: []string{"n112"}, items: []int{20179, 20192}, want: []string{"第二层（第一层 0,23 下去）打神圣戈登尔顿", "咒语片段1这只头目"}},
		{name: "有片段1到3", flags: []string{"n112"}, items: []int{20179, 20192, 20193, 20194}, want: []string{"第四层（第三层 40,5 下去）打神圣斑尼迪克"}},
		{name: "四段齐", flags: []string{"n112"}, items: []int{20179, 20192, 20193, 20194, 20195}, want: []string{"四个咒语片段已齐", "葳娜 (40,44)"}},
		{name: "咒语合成", flags: []string{"n112"}, items: []int{20179, 20196}, want: []string{"驱魔咒语", "萨登 (22,21)", "卡罗 (21,22)", "不要下线"}},
		{name: "咒语合成、结晶用掉了", floor: 7352, flags: []string{"n112"}, items: []int{20196}, want: []string{"已经回到现实", "(86,36)", "被吓跑"}, not: []string{"双击精神结晶"}},
		{name: "带咒语进了工作室", floor: 60312, flags: []string{"n112"}, items: []int{20196}, want: []string{"萨登 (22,21)", "神圣驱魔咒语"}, not: []string{"双击精神结晶"}},
		{name: "萨登被赶跑", floor: 60343, flags: []string{"n112"}, want: []string{"萨登被赶跑", "卡罗 (21,22)", "先别离开"}, not: []string{"精神结界"}},
		{name: "完成", flags: []string{"e112"}, want: []string{"已完成", "风城小猪任务"}},
	})
}

func TestQuestGuideWindPig(t *testing.T) {
	runG40(t, 43, []g40Case{
		{name: "未接", flags: []string{"e112"}, want: []string{"还没接", "欧弟 (18,11)"}},
		{name: "接了没贝壳", flags: []string{"e112", "n113"}, want: []string{"伊塔 (22,21)", "肯尔", "没有不可思议的贝壳"}},
		{name: "接了有贝壳", flags: []string{"e112", "n113"}, items: []int{2414}, want: []string{"变成小猪"}, not: []string{"没有不可思议的贝壳"}},
		{name: "小猪森林", floor: 7452, flags: []string{"e112", "n113"}, items: []int{2414}, want: []string{"比丝 (29,46)"}},
		{name: "比丝答应", floor: 7452, flags: []string{"e112", "n113", "n121"}, items: []int{2414}, want: []string{"莱多 (30,46)", "50 级莱比"}},
		{name: "莱比 55 级", flags: []string{"e112", "n113", "e121"}, pets: []*Pet{{TempNo: 966, Level: 55}}, want: []string{"现在 55 级", "60 级"}},
		{name: "莱比 60 级", flags: []string{"e112", "n113", "e121"}, pets: []*Pet{{TempNo: 966, Level: 60}}, want: []string{"欧弟 (18,11)", "乌力莱德", "不要设出战"}},
		{name: "莱比不在身上", flags: []string{"e112", "n113", "e121"}, want: []string{"宠物店"}},
		{name: "完成", flags: []string{"e112", "e113", "e121"}, want: []string{"已完成", "风城王子任务"}, not: []string{"小猪模样"}},
		{name: "接了要去蒙达山", flags: []string{"e112", "n113"}, items: []int{2414}, want: []string{"(82,364)"}, not: []string{"(389,49)"}},
		{name: "四个都做完", flags: []string{"e112", "e113", "e114", "e115", "e116"}, want: []string{"都做完了"}, not: []string{"风城王子任务，"}},
	})
	// 交完莱比还是小猪模样：提醒回伊塔那里变回来
	d := g40Ent(0, []string{"e112", "e113", "e121"}, nil)
	d.sprite = 100821
	if got := guideWindPig(&World{}, d); !strings.Contains(got, "变回原形") {
		t.Errorf("做完还是小猪时应提醒变回原形：%s", got)
	}
	// 伊塔变成小猪之后（形象 100821）：不再叫人去找伊塔
	e := g40Ent(0, []string{"e112", "n113"}, []int{2414})
	e.sprite = 100821
	if got := guideWindPig(&World{}, e); !strings.Contains(got, "已把你变成小猪") || strings.Contains(got, "找伊塔") {
		t.Errorf("变成小猪后的指引不对：%s", got)
	}
}

func TestQuestGuideWindPrince(t *testing.T) {
	base := []string{"e112", "e113", "n114"}
	runG40(t, 44, []g40Case{
		{name: "未接", flags: []string{"e112", "e113"}, want: []string{"还没接", "布得耳斯 (27,10)"}},
		{name: "拿委托书", flags: base, items: []int{20200}, want: []string{"布列克"}},
		{name: "布列克的信", flags: base, items: []int{20573}, want: []string{"比吉斯 (24,14)"}},
		{name: "比吉斯的信", flags: base, items: []int{20574}, want: []string{"裘恩斯 (16,14)"}},
		{name: "裘恩斯的信", flags: base, items: []int{20575}, want: []string{"比凯", "福列克斯 (7,2)"}},
		{name: "王子的房间", floor: 7020, flags: base, want: []string{"开战"}},
		{name: "打赢回王宫", floor: 7411, flags: base, want: []string{"福列克斯 (24,8)", "先别离开"}},
		{name: "完成", flags: []string{"e112", "e113", "e114"}, items: []int{20184}, want: []string{"已完成", "弗斯温蒂"}},
		{name: "打赢后离开王宫", floor: 7401, flags: base, want: []string{"布列克", "打赢后先离开了王宫"}},
		{name: "王子做完林务也做完", flags: []string{"e112", "e113", "e114", "e115"}, want: []string{"水城顽皮公主"}, not: []string{"弗斯温蒂"}},
	})
}

func TestQuestGuideLumber(t *testing.T) {
	base := []string{"e112", "e113", "e114", "n115"}
	runG40(t, 45, []g40Case{
		{name: "未接", flags: []string{"e112", "e113", "e114"}, want: []string{"还没接", "弗斯温蒂"}},
		{name: "接了", flags: base, want: []string{"(334,182)", "布鲁斯壮 (10,8)", "(389,49)"}},
		{name: "打赢工头", floor: 7453, flags: base, want: []string{"领伐木命令书"}},
		{name: "命令书", flags: base, items: []int{20214}, want: []string{"林务局", "柯比罗尔 (16,3)"}},
		{name: "打赢局长", floor: 7015, flags: base, items: []int{20214}, want: []string{"打赢了林务局长", "悔过书"}},
		{name: "进了林务局", floor: 7024, flags: base, items: []int{20214}, want: []string{"进了林务局", "柯比罗尔 (16,3)", "进门后再叫"}},
		{name: "悔过书", flags: base, items: []int{20198}, want: []string{"(46,71)", "风魔法戒指3"}},
		{name: "完成有戒指", flags: []string{"e112", "e113", "e114", "e115"}, items: []int{20185}, want: []string{"已完成", "顽皮公主"}},
		{name: "完成没戒指", flags: []string{"e112", "e113", "e114", "e115"}, want: []string{"已完成", "补领"}},
	})
}

func TestQuestGuidePrincess(t *testing.T) {
	runG40(t, 46, []g40Case{
		{name: "未接", flags: []string{"e112"}, want: []string{"还没接", "娜丽斯 (45,18)"}},
		{name: "女王委托", flags: []string{"e112", "n124"}, want: []string{"多莉 (24,5)"}},
		{name: "奶妈去说服", flags: []string{"e112", "n124", "n116"}, want: []string{"再和奶妈", "1 级公主"}},
		{name: "公主 20 级", flags: []string{"e112", "e124", "n116"}, pets: []*Pet{{TempNo: 946, Level: 20}}, want: []string{"现在 20 级", "50 级"}},
		{name: "公主 50 级", flags: []string{"e112", "e124", "n116"}, pets: []*Pet{{TempNo: 946, Level: 50}}, want: []string{"吉德 (23,23)", "不要设出战"}},
		{name: "公主不在身上", flags: []string{"e112", "e124", "n116"}, want: []string{"宠物店"}},
		{name: "完成没戒指", flags: []string{"e112", "e124", "e116"}, want: []string{"已完成", "阿葵丽雅 (13,11)"}},
		{name: "完成有戒指", flags: []string{"e112", "e124", "e116"}, items: []int{20180}, want: []string{"已完成", "风城小猪任务"}},
		{name: "全做完", flags: []string{"e112", "e113", "e114", "e115", "e124", "e116"}, items: []int{20180}, want: []string{"都做完了"}},
		{name: "公主 50 级要去蒙达山", flags: []string{"e112", "e124", "n116"}, pets: []*Pet{{TempNo: 946, Level: 50}}, want: []string{"(82,364)"}},
	})
}

// questLog 用阶段指引当提示：火神祭进行中时日志里的提示就是指引。
func TestQuestGuide40InLog(t *testing.T) {
	w, _, _ := setup(t)
	e := g40Ent(7300, []string{"n110"}, []int{20173})
	var hint string
	for _, q := range w.questLog(e) {
		if q.ID == 40 {
			hint = q.Hint
		}
	}
	if !strings.Contains(hint, "火山洞窟") {
		t.Fatalf("任务日志的火神祭提示应是阶段指引，拿到：%q", hint)
	}
}

// 风城小猪：莱多给莱比时就立 ENDEV=121，还没交莱比给欧弟（NOWEV=113）任务日志仍要是「进行中」，交完（ENDEV=113）才「已完成」。
// 原版 jobdaily 第 43 条看 121，会提早显示已完成、让王子任务的指引脚本误判前置（2026-11-27 g40b 实测）。
func TestQuestLogWindPigState(t *testing.T) {
	w, _, _ := setup(t)
	state := func(e *entity) string {
		for _, q := range w.questLog(e) {
			if q.ID == 43 {
				return q.State
			}
		}
		return ""
	}
	if got := state(g40Ent(0, []string{"e112", "n113", "e121"}, nil)); got != "进行中" {
		t.Errorf("拿到莱比、还没交给欧弟应是进行中，拿到 %q", got)
	}
	if got := state(g40Ent(0, []string{"e112", "e113", "e121"}, nil)); got != "已完成" {
		t.Errorf("交了莱比应是已完成，拿到 %q", got)
	}
}
