package world

import (
	"strings"
	"testing"
)

// 3.0 七个任务的阶段指引（quest_guide30.go）：设不同的旗标、道具、宠物、楼层，看指引说的阶段对不对。

type guide30Char struct {
	t    *testing.T
	w    *World
	p    *entity
	slot int
}

func newGuide30Char(t *testing.T, w *World, level int) *guide30Char {
	p := &entity{inv: &inventory{}, pets: &petBag{}}
	p.char.Level = level
	return &guide30Char{t: t, w: w, p: p, slot: 9}
}

func (c *guide30Char) done(evs ...int) *guide30Char {
	for _, ev := range evs {
		c.p.setEventDone(ev)
	}
	return c
}

func (c *guide30Char) now(evs ...int) *guide30Char {
	for _, ev := range evs {
		c.p.setEventNow(ev)
	}
	return c
}

func (c *guide30Char) clearNow(evs ...int) *guide30Char {
	for _, ev := range evs {
		c.p.clearEventNow(ev)
	}
	return c
}

func (c *guide30Char) item(ids ...int) *guide30Char {
	for _, id := range ids {
		c.p.inv[c.slot] = &Item{ID: id}
		c.slot++
	}
	return c
}

func (c *guide30Char) drop(id int) *guide30Char {
	for i, it := range c.p.inv {
		if it != nil && it.ID == id {
			c.p.inv[i] = nil
		}
	}
	return c
}

func (c *guide30Char) pet(temp, lv int) *guide30Char {
	for i, p := range c.p.pets.Pets {
		if p == nil {
			c.p.pets.Pets[i] = &Pet{TempNo: temp, Level: lv}
			return c
		}
	}
	c.t.Fatal("宠物栏满了")
	return c
}

func (c *guide30Char) at(floor int) *guide30Char { c.p.floor = floor; return c }

// expect：任务 id 的指引要是「当前阶段：…。下一步：…」，而且含有每个关键字。
func (c *guide30Char) expect(id int, wants ...string) {
	c.t.Helper()
	got := c.w.stageGuide(id, c.p)
	if !strings.HasPrefix(got, "当前阶段：") || !strings.Contains(got, "。下一步：") {
		c.t.Fatalf("任务 %d 的指引格式不对：%q", id, got)
	}
	for _, want := range wants {
		if !strings.Contains(got, want) {
			c.t.Fatalf("任务 %d 的指引 %q 应包含 %q", id, got, want)
		}
	}
}

func TestGuide30Registered(t *testing.T) {
	for id := 32; id <= 38; id++ {
		if questStageGuides[id] == nil {
			t.Errorf("任务 %d 没有登记阶段指引", id)
		}
	}
}

// 任务日志里的提示就是阶段指引（questLog 用 stageGuide 盖掉原本的 NPC 提示）。
func TestGuide30InQuestLog(t *testing.T) {
	w, _, _ := setup(t)
	c := newGuide30Char(t, w, 100).now(81)
	for _, q := range w.questLog(c.p) {
		if q.ID == 32 {
			if !strings.Contains(q.Hint, "PC团") {
				t.Fatalf("金飞任务进行中的提示应是阶段指引：%q", q.Hint)
			}
			return
		}
	}
	t.Fatal("NOWEV=81 时任务日志应列出金飞任务")
}

func TestGuide30Jinfei(t *testing.T) {
	w, _, _ := setup(t)
	c := newGuide30Char(t, w, 100)
	c.expect(32, "还没接金飞任务", "3.0任务行商", "推荐函")
	c.item(19696).expect(32, "拿到打工少年的推荐函", "霍特雷敦")
	c.drop(19696).item(19697).expect(32, "拿到捕捉飞龙证明书", "加宝格恩", "门的洞窟", "分级练级 → 吉鲁北玛摩那斯区", "(134,50)", "(122,170)", "(55,43)")
	c.pet(273, 30).expect(32, "飞龙都有了", "交给霍特雷敦")
	c.drop(19697).now(81).expect(32, "布兰恩002被 PC团盗贼抢走", "水坝遗迹")
	c.at(5572).expect(32, "水坝遗迹里")
	c.at(5576).expect(32, "金刚阵")
	c.p.x = 33
	c.expect(32, "第三层", "随机")
	c.p.x = 24
	c.expect(32, "第一层", "(24,86)")
	c.at(5582).expect(32, "已闯过金刚阵", "PC团老大")
	c.at(5580).expect(32, "已打赢 PC团老大", "悔过书")
	c.at(5540).item(19698).expect(32, "已拿到 PC团老大悔过书", "飞龙研究报告")
	c.clearNow(81).done(81).item(19699).expect(32, "报告还没交", "布鲁斯", "20 万石币")
	c.drop(19699).drop(19698).expect(32, "金飞任务已完成", "动物园")
}

func TestGuide30Zoo(t *testing.T) {
	w, _, _ := setup(t)
	c := newGuide30Char(t, w, 100)
	c.expect(33, "还没接动物园任务", "先做完金飞任务")
	c.done(81).expect(33, "还没接动物园任务", "沙利斯园长")
	c.now(82).expect(33, "还缺拉斯基、1 级雷尔胖、1 级波波顿", "接救拉斯基", "不可思议的贝壳")
	c.expect(33, "里拉拉现在在伊甸园 (81,69)") // 里拉拉出生在伊甸园 (81,69)，指引直接说它现在在哪
	c.now(83).expect(33, "说「铲子」", "园丁现在在伊甸园 (171,72)")
	c.item(19701).expect(33, "白萝卜上挖一颗")
	c.item(19702).expect(33, "不合格", "丢掉")
	c.drop(19702).item(19703).expect(33, "柯奥产的红萝卜", "地方特产品贩卖员")
	c.item(12093).expect(33, "换上等白萝卜")
	c.drop(19703).drop(12093).item(19704).expect(33, "先把伯特的铲子丢掉", "踩烂", "还要 7 次") // 带着铲子找里拉拉会被踩烂（实测）
	c.drop(19701).expect(33, "还要 7 次", "不要点它")
	if strings.Contains(w.stageGuide(33, c.p), "丢掉") {
		t.Fatal("身上没有会被踩烂的东西就不该叫人丢")
	}
	c.drop(19704).item(19709).expect(33, "还要 2 次")
	c.drop(19709).item(19711).expect(33, "格尔希洛B", "项圈")
	c.item(19716).expect(33, "带项圈找里拉拉")
	c.drop(19711).drop(19716).item(19712).expect(33, "再找里拉拉说一次")
	c.drop(19712).item(19713).expect(33, "不良少年C", "黑色的服")
	c.item(19717).expect(33, "带黑色的服找里拉拉")
	c.drop(19713).drop(19717).item(19714).expect(33, "伊甸地下通道", "少年 (21,10)", "席格")
	c.at(60042).expect(33, "打不良少年A", "黑色的旗")
	c.item(19718).expect(33, "第五层找席格")
	c.at(60045).expect(33, "再和席格 (8,7) 对话")
	c.clearNow(83).done(83).pet(854, 1).at(7000).expect(33, "还缺1 级雷尔胖、1 级波波顿", "已有拉斯基", "雷尔胖")
	c.pet(905, 5).expect(33, "还缺1 级雷尔胖", "草食性饲料一号") // 不是 1 级的不算
	c.pet(905, 1).expect(33, "还缺1 级波波顿", "肉食性饲料二号")
	c.pet(786, 1).expect(33, "三只动物都找齐了", "交差前先带着拉斯基找里拉拉", "沙利斯园长")
	c.drop(19714).item(19715).expect(33, "三只动物都找齐了", "沙利斯园长")
	c.clearNow(82).done(82).expect(33, "动物园任务已完成", "里拉拉铠")
	c.drop(19715).expect(33, "动物园任务已完成", "神秘老人")
}

func TestGuide30Elder(t *testing.T) {
	w, _, _ := setup(t)
	c := newGuide30Char(t, w, 100).done(81)
	c.expect(34, "先做完精灵王任务")
	c.done(71, 72).expect(34, "先做完动物园任务")
	c.done(82, 83).expect(34, "还没接神秘老人任务", "(105,96)")
	c.now(84).expect(34, "神秘老人请你找他失踪的主人", "园长通行证", "塔斯夫", "伊甸园区")
	c.pet(810, 50).expect(34, "抓到塔斯夫", "找宠物的小孩", "不要改名")
	c.item(19727).expect(34, "拿到园长通行证", "守门人")
	c.at(60012).expect(34, "在幻影之界找奇特的石头", "(13,3)")
	c.item(19726).at(60016).expect(34, "拿到奇特的石头", "退回第二层", "石柱 (7,4)")
	c.at(7000).expect(34, "拿到奇特的石头", "回幻影之界第一层")
	c.at(60016)
	c.at(60011).expect(34, "石柱 (7,4)")
	c.drop(19726).at(60032).expect(34, "幻影之界第四层", "(20,5)")
	c.at(60033).expect(34, "挑战黑暗精灵王", "集火", "/clone preset boss")
	c.at(60034).expect(34, "已打赢黑暗精灵王", "先走开一步", "小精灵")
	c.clearNow(84).done(84).item(19731).at(7000).expect(34, "神秘老人任务完成", "神秘老人", "地或水魔法戒指")
	c.item(19729).expect(34, "神秘老人任务已完成", "流浪铸造师", "(147,153)")
	c.done(85).expect(34, "神秘老人任务已完成", "小小战士大大志向")
}

func TestGuide30Smith(t *testing.T) {
	w, _, _ := setup(t)
	c := newGuide30Char(t, w, 100)
	c.expect(35, "还不能做", "神秘老人")
	c.now(84).item(19726).expect(35, "现在不收石头")
	c.clearNow(84).done(84).expect(35, "拿到奇特的石头", "(147,153)")
	c.drop(19726).expect(35, "神秘老人任务已完成", "(6,6)")
	// 石头被拿走一次就 NpcWarp 到下一间（saveking5 的第一个点是 60029 (4,17)：第一层 (13,3) → 第二层 (21,11)）
	var stone *entity
	for _, o := range w.floors[60016] {
		if o.npc != nil && o.name == "奇特的石头" {
			stone = o
		}
	}
	if stone == nil {
		t.Fatal("60016 应该有奇特的石头")
	}
	w.exMoveNpc(nil, stone, 60029, 4, 17)
	c.expect(35, "神秘老人任务已完成", "走 (13,3) 到第二层", "再走 (21,11)", "奇特的石头在 (4,17)")
	c.done(85).expect(35, "流浪铸造师已完成")
}

func TestGuide30Salt(t *testing.T) {
	w, _, _ := setup(t)
	c := newGuide30Char(t, w, 90)
	c.expect(36, "等级不够", "91 级")
	c.p.char.Level = 95
	c.expect(36, "还没接盐矿任务", "先做完金飞任务")
	c.done(81).expect(36, "还没接盐矿任务", "盐商比兹")
	c.now(86).expect(36, "沙尔特请你先找盐商", "(61,60)")
	c.clearNow(86).done(86).expect(36, "已接下盐商比兹的委托", "沙尔特 (14,12)")
	c.now(87).expect(36, "心脏不好", "咍罗山的医生")
	c.item(2401).expect(36, "拿到哈罗的香草", "采盐证")
	c.drop(2401).clearNow(87).done(87).item(20122).expect(36, "盐矿任务已完成", "守卫杭得", "别把采盐证交给比兹")
	c.drop(20122).expect(36, "盐矿任务已完成", "重领")
}

func TestGuide30Kraken(t *testing.T) {
	w, _, _ := setup(t)
	c := newGuide30Char(t, w, 95)
	c.expect(37, "先做完金飞任务")
	c.done(81).expect(37, "还没接水怪任务", "邬莉叶")
	// 第二条路（先找巴克）
	c.now(88).expect(37, "副园长巴克", "先下水路的话会被克拉肯拉去打一场", "不可思议的贝壳")
	c.item(2414)
	if strings.Contains(w.stageGuide(37, c.p), "免费领") {
		t.Fatal("身上有贝壳就不该再提醒去领")
	}
	c.at(60211).expect(37, "动物园仓库", "开战")
	c.at(60212).expect(37, "已打赢副园长巴克")
	c.now(89).expect(37, "不在身上")
	c.pet(908, 1).at(7200).expect(37, "带着小水怪", "莫拉司", "卡麦叶", "B7 (55,16)", "尤里蛙", "分身队")
	c.at(60203).expect(37, "第 3 层", "B3 (42,24) → B4", "尤里蛙")
	if strings.Contains(w.stageGuide(37, c.p), "B2 (42,3)") {
		t.Fatal("在第 3 层就不该再列前面的出口")
	}
	c.at(60213).expect(37, "到了克拉肯面前", "(18,11)")
	c.clearNow(89).done(89).expect(37, "小水怪已还给克拉肯", "双头叉")
	c.clearNow(88).done(88).expect(37, "身上没有双头叉", "邬莉叶")
	c.item(20147).expect(37, "水怪任务已完成", "喀尔斯")

	// 第一条路（先下水路：没带小水怪到 B7 会送进 60208 被克拉肯拉去打）
	d := newGuide30Char(t, w, 95).done(81).now(88).item(2414)
	d.at(60204).expect(37, "没带小水怪就下了地下水路", "第 4 层", "副园长巴克")
	d.at(60208).expect(37, "克拉肯的巢穴", "开打")
	d.at(60213).expect(37, "打赢了克拉肯", "被抓走")
	d.clearNow(88).done(88).at(7200).expect(37, "克拉肯说它的孩子被抓走了", "副园长巴克")
	d.at(60209).expect(37, "动物园仓库")
	d.at(60210).expect(37, "已打赢副园长巴克")
	d.now(89).pet(908, 1).expect(37, "带着小水怪")
	d.clearNow(89).done(89).expect(37, "身上没有双头叉", "邬莉叶")
}

func TestGuide30LoveHeart(t *testing.T) {
	w, _, _ := setup(t)
	c := newGuide30Char(t, w, 99).done(81)
	c.expect(38, "等级不够", "100 级")
	c.p.char.Level = 105
	c.expect(38, "还没接水城爱情故事", "喀尔斯")
	c.now(92).expect(38, "说「喀尔斯」")
	c.item(20134).expect(38, "拿到莉娜编的花圈", "说「莉娜」")
	c.drop(20134).clearNow(92).done(92).expect(38, "要选线", "二选一", "心之手环", "力之手环")
	c.now(94).expect(38, "心之手环线", "说「卡蜜儿」", "制作元件表")
	c.now(95).item(20135).expect(38, "还缺千年花、草的蔓、柔软的黏土、圣兽之鳞", "合成素材行商")
	c.item(11899, 11881, 11903).expect(38, "还缺圣兽之鳞", "3.0任务行商")
	c.item(13085).expect(38, "材料齐了", "莉娜")
	c.clearNow(95).done(95).expect(38, "不在身上")
	c.item(20136).expect(38, "花贝项链做好了", "麦特家")
	c.now(96).expect(38, "读过麦特家地上的信", "卡蜜儿")
	c.clearNow(96).done(96).item(20143).expect(38, "卡蜜儿收下了项链", "交给喀尔斯")
	c.drop(20143).clearNow(94).done(94).item(20144).expect(38, "喀尔斯写了信给莉娜")
	c.drop(20144).now(97).item(20146).expect(38, "莉娜回信了", "心之手环")
	c.clearNow(97).done(97).expect(38, "心之手环线）已完成")
}

func TestGuide30LovePower(t *testing.T) {
	w, _, _ := setup(t)
	c := newGuide30Char(t, w, 105).done(81, 92)
	c.now(93).expect(38, "力之手环线", "说「花贝项炼」")
	c.item(20135).expect(38, "拿到花贝项链制作元件表", "找喀尔斯做花贝项链")
	c.item(20136).expect(38, "花贝项链做好了", "麦特", "说「卡蜜儿」")
	c.now(90).expect(38, "麦特请喀尔斯写信")
	c.clearNow(93).done(93).item(20137).expect(38, "喀尔斯写好了信", "卡蜜儿")
	c.drop(20136).drop(20137).done(90).item(20138).expect(38, "卡蜜儿回信了", "心之贝壳和力之砂")
	c.drop(20138).item(20139, 20140).expect(38, "拿到心之贝壳和力之砂", "真心项链")
	c.drop(20139).drop(20140).now(91).item(20141).expect(38, "真心项链交给", "麦特")
	c.clearNow(91).done(91).drop(20141).expect(38, "麦特收下了真心项链", "力之手环")
	c.done(107).expect(38, "力之手环线）已完成")
}

// 指引看道具、宠物、楼层：这些变了（旗标没变）任务日志签名也要变，sendInventory / sendPets / placeOnFloor 才会重送。
func TestGuide30SigFollowsHint(t *testing.T) {
	w, _, _ := setup(t)
	c := newGuide30Char(t, w, 100).now(81)
	base := questSig(w.questLog(c.p))
	c.at(5582)
	floor := questSig(w.questLog(c.p))
	if floor == base {
		t.Fatal("换楼层后金飞任务的指引变了，签名也应变")
	}
	c.item(19698)
	if questSig(w.questLog(c.p)) == floor {
		t.Fatal("拿到悔过书后指引变了，签名也应变")
	}
	z := newGuide30Char(t, w, 100).done(81).now(82)
	before := questSig(w.questLog(z.p))
	z.pet(905, 1)
	if questSig(w.questLog(z.p)) == before {
		t.Fatal("抓到 1 级雷尔胖后动物园任务的指引变了，签名也应变")
	}
}

// C6：金飞指引里加宝格恩的走法（g30GaboRoute，2026-11-27 沙盒实走过）照资料核对：快捷传送点放行、每段路照着走得到、
// 洞口与下楼的传送点在说的位置、地下 1、2 楼都会遇到加宝格恩。
func TestGuide30GaboRoute(t *testing.T) {
	_, _, g := setup(t)
	if !qwarpAllowedFloor(300) {
		t.Fatal("吉鲁岛 300 应在快捷传送白名单")
	}
	type pt struct{ x, y int }
	reach := func(fl int, from, to pt) bool {
		f := g.Floors[fl]
		seen := map[pt]bool{from: true}
		q := []pt{from}
		for len(q) > 0 {
			c := q[0]
			q = q[1:]
			if c == to {
				return true
			}
			for d := 0; d < 8; d++ {
				n := pt{c.x + MOVE[d][0], c.y + MOVE[d][1]}
				if seen[n] || !g.Tiles.Walkable(f, n.x, n.y) {
					continue
				}
				seen[n] = true
				if _, warp := g.WarpAt(fl, n.x, n.y); warp && n != to {
					continue // 不穿过别的传送点
				}
				q = append(q, n)
			}
		}
		return false
	}
	legs := []struct {
		fl     int
		points []pt
	}{
		{300, []pt{{105, 139}, {102, 148}, {110, 156}, {114, 164}, {120, 170}, {122, 170}}},
		{30701, []pt{{14, 6}, {7, 15}, {13, 23}, {28, 23}, {44, 38}, {55, 43}}},
	}
	for _, l := range legs {
		for i := 1; i < len(l.points); i++ {
			if !reach(l.fl, l.points[i-1], l.points[i]) {
				t.Errorf("楼层 %d：%v 走不到 %v", l.fl, l.points[i-1], l.points[i])
			}
		}
	}
	if wp, ok := g.WarpAt(300, 122, 170); !ok || wp.ToFloor != 30701 || wp.ToX != 14 || wp.ToY != 6 {
		t.Errorf("吉鲁岛 (122,170) 应是门的洞窟入口（30701 (14,6)）：%+v %v", wp, ok)
	}
	if wp, ok := g.WarpAt(30701, 55, 43); !ok || wp.ToFloor != 30702 {
		t.Errorf("地下 1 楼 (55,43) 应下到地下 2 楼 30702：%+v %v", wp, ok)
	}
	for _, fl := range []int{30701, 30702} {
		found := false
		for _, a := range g.Battle.Areas {
			if a.Floor != fl {
				continue
			}
			for _, gid := range a.Groups {
				if gr := g.Battle.Groups[gid]; gr != nil {
					for _, eid := range gr.Enemies {
						if en := g.Battle.Enemies[eid]; en != nil && g.Battle.Temps[en.TempNo] != nil && strings.Contains(g.Battle.Temps[en.TempNo].Name, "加宝格恩") {
							found = true
						}
					}
				}
			}
		}
		if !found {
			t.Errorf("楼层 %d 应遇得到加宝格恩", fl)
		}
	}
}
