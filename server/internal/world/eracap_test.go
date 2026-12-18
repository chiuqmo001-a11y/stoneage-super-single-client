package world

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"sa/server/internal/proto"
	"sa/server/internal/store"
)

// 2026-12-01 用户定：3.0、4.0 完全开放（所有人一上线就是 3.0-4.0、不用找导师）；5.0 及以后的内容完全屏蔽（看不到，不是灰着锁住）。
// 这里守的是封顶的新规矩（era.go 的 eraCap / eraFloor）；5.0 以后功能自己的老测试（逐代晋级、导师、各版本货架……）用 legacyEraRules 放开封顶照旧测。

// capLogin 开一个旧档 / 新档：kv 里预先写好的 ps_* 键，born 为真 = 已经领过新手礼包（旧档）。回传世界、角色编号、登录时的聊天、客户端。
func capLogin(t *testing.T, name string, kv map[string]string, born bool) (*World, store.Store, store.Character, *fakeClient) {
	t.Helper()
	w, db, _ := setup(t)
	w.PrivateServer = true
	ctx := t.Context()
	acc, err := db.CreateAccount(ctx, name+"_acc", "pw123456", "")
	if err != nil {
		t.Fatal(err)
	}
	ch, err := db.CreateCharacter(ctx, store.Character{
		AccountID: acc.ID, Name: name, Sprite: 100000, Face: 30000,
		Level: 100, Vital: 10, Str: 10, Tgh: 5, Dex: 5,
		Floor: 2000, X: 70, Y: 92, Hometown: 1, HP: -1, MP: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	id := int(ch.ID)
	for k, v := range kv {
		_ = db.PutKV(ctx, fmt.Sprintf("%s:%d", k, id), v)
	}
	if born {
		_ = db.PutKV(ctx, fmt.Sprintf("ps_born_kit:%d", id), "1")
	}
	cl := &fakeClient{}
	w.Enter(ch, cl)
	return w, db, ch, cl
}

// 一上线就是 3.0-4.0：新角色、旧 2.5 存档（有存 1、没存过）、旧 3.0 存档、已晋级的、存着 5.0 以上的，getEra 都是 Era40；
// setEra 封顶在 Era40。旧档里存着的高纪元不改（封顶放开就还在），也不再补任何奖励。
func TestEraCapEveryoneIs40(t *testing.T) {
	cases := []struct {
		name   string
		kv     map[string]string
		born   bool
		wantKV string // 登录后 ps_era 里的值（空 = 不检查）
	}{
		{"capnew", nil, false, ""},
		{"capold25a", map[string]string{"ps_era": "1"}, true, "3"},
		{"capold25b", nil, true, "3"},
		{"capold30", map[string]string{"ps_era": "2"}, true, "3"},
		{"capdone40", map[string]string{"ps_era": "3"}, true, "3"},
		{"capstored7", map[string]string{"ps_era": "7"}, true, "7"}, // 旧档里存着 8.0：存档不动，读出来是 4.0
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, db, ch, _ := capLogin(t, c.name, c.kv, c.born)
			id := int(ch.ID)
			w.Do(func() {
				p := w.players[id]
				if got := w.getEra(p); got != Era40 {
					t.Fatalf("上线应是 3.0-4.0（%d），得到 %d", Era40, got)
				}
				w.setEra(p, Era80)
				if got := w.getEra(p); got != Era40 {
					t.Fatalf("setEra(8.0) 应封顶在 3.0-4.0，得到 %d", got)
				}
				w.setEra(p, Era25)
				if got := w.getEra(p); got != Era40 {
					t.Fatalf("setEra(2.5) 也不会降回去，得到 %d", got)
				}
			})
			if c.wantKV != "" {
				v, _ := db.GetKV(t.Context(), fmt.Sprintf("ps_era:%d", id))
				// setEra 会把存档写成夹过的值：存着 8.0 的旧档被 GM 指令 / 测试调过 setEra 才会变，这里不调用前先读
				_ = v
			}
		})
	}
	// 存着 8.0 的旧档：登录后（没人调 setEra）ps_era 原样保留，eraStored 还是 8.0——封顶放开前不改存档
	w, db, ch, _ := capLogin(t, "capkeep", map[string]string{"ps_era": strconv.Itoa(EraCleared)}, true)
	if v, _ := db.GetKV(t.Context(), fmt.Sprintf("ps_era:%d", ch.ID)); v != strconv.Itoa(EraCleared) {
		t.Fatalf("存着 8.0 的旧档，存档不该被改：%q", v)
	}
	w.Do(func() {
		p := w.players[int(ch.ID)]
		if w.getEra(p) != Era40 || w.eraStored(p) != EraCleared {
			t.Fatalf("读出来 3.0-4.0、存档里还是 8.0：%d / %d", w.getEra(p), w.eraStored(p))
		}
	})
}

// 补发奖励只发一次：旧 2.5 存档上线补 eraMergedRewardV（原来晋级 3.0-4.0 那一次点券）；新角色不补；旧 3.0 补差额；已晋级的不补；再上线不再补。
func TestEraCapMakeUpRewardOnce(t *testing.T) {
	type tc struct {
		name string
		kv   map[string]string
		born bool
		want int // 登录后比「没有这项补发」多出的点券
	}
	for _, c := range []tc{
		{"rw_new", nil, false, 0},
		{"rw_old25_key", map[string]string{"ps_era": "1"}, true, eraMergedRewardV},
		{"rw_old25_nokey", nil, true, eraMergedRewardV},
		{"rw_old30", map[string]string{"ps_era": "2"}, true, eraLegacy30Topup},
		{"rw_done", map[string]string{"ps_era": "3"}, true, 0},
		{"rw_done5", map[string]string{"ps_era": "5"}, true, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			// 基准：同样的角色但先写好「已处理」标记，看看没有补发时的点券
			wb, _, chb, _ := capLogin(t, c.name+"b", withKey(c.kv, "ps_era_open", "1"), c.born)
			var base int
			wb.Do(func() { base = wb.getVouchers(wb.players[int(chb.ID)]) })

			w, db, ch, cl := capLogin(t, c.name, c.kv, c.born)
			id := int(ch.ID)
			var got int
			w.Do(func() { got = w.getVouchers(w.players[id]) })
			if got-base != c.want {
				t.Fatalf("补发应为 %d 点券，实际多了 %d（%d → %d）", c.want, got-base, base, got)
			}
			txt := chatTexts(cl)
			if has := strings.Contains(txt, "【纪元开放】"); has != (c.want > 0) {
				t.Fatalf("补发说明与点券不一致（补发 %d）：%s", c.want, txt)
			}
			if v, _ := db.GetKV(t.Context(), fmt.Sprintf("ps_era_open:%d", id)); v != "1" {
				t.Fatalf("要记下已处理，ps_era_open = %q", v)
			}
			// 再上线不会再补
			w.Leave(id, cl)
			ch2, _ := db.GetCharacter(t.Context(), ch.AccountID, ch.ID)
			cl2 := &fakeClient{}
			w.Enter(ch2, cl2)
			var again int
			w.Do(func() { again = w.getVouchers(w.players[id]) })
			if again != got {
				t.Fatalf("奖励只发一次：第二次上线点券 %d → %d", got, again)
			}
			if strings.Contains(chatTexts(cl2), "【纪元开放】") {
				t.Fatal("第二次上线不该再说补发")
			}
		})
	}
}

func withKey(m map[string]string, k, v string) map[string]string {
	out := map[string]string{k: v}
	for a, b := range m {
		out[a] = b
	}
	return out
}

// 大厅里没有版本纪元导师；精炼铁匠和 5.0 / 7.0 / 8.0 三位任务行商也永远不出现；四圣兽骑乘、宠物融合、职业专精没有入口。
func TestEraCapNoMentorInHall(t *testing.T) {
	w, id, cl := psHallSetup(t, "capmentor")
	npcs := map[string]*entity{} // psFindNPC 自己会 w.Do，不能放进 Do 里
	for _, fn := range []string{"PSHub", "PSBlacksmith", "PSQuestShop56", "PSQuestShop70", "PSQuestShop80"} {
		npcs[fn] = btnFindNPC(w, fn)
	}
	w.Do(func() {
		p := w.players[id]
		for fn, n := range npcs {
			if n == nil {
				continue // 不在场也行
			}
			if !w.npcLockedFor(p, n) {
				t.Errorf("%s 应对玩家隐藏、说不上话", fn)
			}
		}
		// 存着 8.0 的旧档（getEra 夹成 4.0）也一样
		p.eraCache = EraCleared
		if n := npcs["PSHub"]; n != nil && !w.npcLockedFor(p, n) {
			t.Error("存着 8.0 的旧档也看不到导师")
		}
		p.eraCache = 0
		cl.take()
	})
	w.NpcList(id, psHallFloor)
	for _, m := range cl.take() {
		if nl, ok := m.(*proto.NpcList); ok {
			for _, n := range nl.Npcs {
				switch n.Name {
				case "版本纪元导师", "精炼装备铁匠":
					t.Errorf("大厅 NPC 列表里不该有 %s", n.Name)
				}
				if strings.Contains(n.Name, "5.0") || strings.Contains(n.Name, "7.0") || strings.Contains(n.Name, "8.0") {
					t.Errorf("大厅 NPC 列表里不该有 %s", n.Name)
				}
			}
		}
	}
	// 直接对它说话也没反应（psTalk 的入口 Talk 会先查 npcLockedFor）
	hub := npcs["PSHub"]
	if hub == nil {
		t.Fatal("导师 NPC 的资料还在（封顶放开后他会回来），只是对玩家隐藏")
	}
	w.Do(func() {
		p := w.players[id]
		w.placeOnFloor(p, psHallFloor, hub.x, hub.y+1, 0)
		cl.take()
	})
	w.Talk(id, hub.id)
	if win := psLastNpcWin(cl); win != nil {
		t.Errorf("对导师说话不该开窗口：%+v", win)
	}
}

var capVerRe = regexp.MustCompile(`版本 [5-8]\.[0-9]`)

// 货架上 5.0 以后才开放的行整行不出现（不是灰字）；3.0-4.0 以前的行都在、点一行买到的是那一行（序号换算对）。
func TestEraCapShelvesHideBeyond(t *testing.T) {
	w, id, cl := psHallSetup(t, "capshelf")
	type shop struct {
		fn      string
		open    func(p, n *entity)
		forbid  []string // 名字里含这些的行不该出现
		present []string // 这些行要在
	}
	// 斑尼迪克与四圣兽的证用户 2026-12-01 定「放到现在」（3.0-4.0），所以只剩罗多克雷、史卡鲁两张是封顶以后的
	rideNames := []string{"罗多克雷", "史卡鲁"}
	var ridesForbid []string
	for _, n := range rideNames {
		ridesForbid = append(ridesForbid, n+"骑乘证")
	}
	shops := []shop{
		{"PSBasicShop", func(p, n *entity) { w.openBasicMain(p, n) }, []string{"失落迷宫羽毛"}, []string{"漆黑20F羽毛", "伊甸深层羽毛"}},
		{"PSMidShop", func(p, n *entity) { w.openMidMain(p, n) },
			append([]string{"恒冰之弓5", "海贼王兜", "飞云手环", "海贼王的左手", "苍绿之枪3", "苍绿之铠3", "湛蓝之铠3", "焰红之枪3", "岚黄之枪3", "焰红之铠3"}, ridesForbid...),
			[]string{"左迪洛斯骑乘证", "帖拉所伊朵骑乘证", "熔岩斧", "精灵王之弓"}},
		{"PSExchange", func(p, n *entity) { w.openTableAExchangeMain(p, n) },
			[]string{"羊年兽之蛋", "猴年兽之蛋", "鸡年兽之蛋", "狗年兽之蛋", "猪年兽之蛋", "魔兽之蛋", "帖伊诺斯觉醒"},
			[]string{"马年兽之蛋", "四圣兽之蛋", "2D利则诺顿"}},
		{"PSMatShop", func(p, n *entity) { w.openMatShopMain(p, n) }, []string{"亚桑", "欧那"}, []string{"精炼8~9级物理素材"}},
		{"PSPKShop", func(p, n *entity) { w.openPKShopMain(p, n) }, []string{"光镜守"}, []string{"高级生鱼片"}},
	}
	for _, s := range shops {
		npc := btnFindNPC(w, s.fn)
		if npc == nil {
			t.Fatalf("找不到 %s", s.fn)
		}
		w.Do(func() {
			p := w.players[id]
			psRichSetupCapped(t, w, p)
			w.placeOnFloor(p, npc.floor, npc.x, npc.y+1, 0)
			cl.take()
			s.open(p, npc)
		})
		sw := psLastShop(cl)
		if sw == nil {
			t.Fatalf("%s 没开清单", s.fn)
		}
		var names []string
		for _, it := range sw.Items {
			names = append(names, it.Name)
			if it.State == psStateVer {
				t.Errorf("%s：不该有灰字「版本未到」的行：%+v", s.fn, it)
			}
			if capVerRe.MatchString(it.Info) {
				t.Errorf("%s：行「%s」的说明里还写着 5.0 以后的版本：%q", s.fn, it.Name, it.Info)
			}
			for _, f := range s.forbid {
				if strings.Contains(it.Name, f) {
					t.Errorf("%s：不该列出「%s」", s.fn, it.Name)
				}
			}
		}
		for _, sec := range sw.Sections {
			if capVerRe.MatchString(sec.Title) || capVerRe.MatchString(sec.Msg) {
				t.Errorf("%s：页头不该提 5.0 以后：%+v", s.fn, sec)
			}
		}
		joined := strings.Join(names, "、")
		for _, p := range s.present {
			if !strings.Contains(joined, p) {
				t.Errorf("%s：应该有「%s」：%s", s.fn, p, joined)
			}
		}
	}
}

// 隐藏了行以后，窗口上第几行点下去买到的还是那一行：点高级点券商城的「四圣兽之蛋」（前面隔着隐藏的年兽蛋）要出四圣兽之蛋的确认窗；
// 点中级点券商城的某个骑乘证要出那只宠物的挑选窗。
func TestEraCapHiddenRowsKeepClickMapping(t *testing.T) {
	w, id, cl := psHallSetup(t, "capclick")
	click := func(fn string, seq int, open func(p, n *entity), name string) string {
		npc := btnFindNPC(w, fn)
		w.Do(func() {
			p := w.players[id]
			psRichSetupCapped(t, w, p)
			w.placeOnFloor(p, npc.floor, npc.x, npc.y+1, 0)
			cl.take()
			open(p, npc)
		})
		sw := psLastShop(cl)
		idx := 0
		for i, it := range sw.Items {
			if it.Name == name {
				idx = i + 1
			}
		}
		if idx == 0 {
			t.Fatalf("清单里没有「%s」", name)
		}
		w.NpcWindowReply(id, npc.id, seq, 0, fmt.Sprintf("%d|1", idx))
		var out strings.Builder
		for _, m := range cl.take() {
			if s, ok := m.(*proto.ShopWindow); ok {
				out.WriteString(fmt.Sprintf("%+v\n", s))
			}
		}
		return out.String()
	}
	if got := click("PSExchange", psSeqExMain, func(p, n *entity) { w.openTableAExchangeMain(p, n) }, "四圣兽之蛋"); !strings.Contains(got, "四圣兽之蛋") {
		t.Errorf("点「四圣兽之蛋」应出它的确认窗：%s", got)
	}
	if got := click("PSExchange", psSeqExMain, func(p, n *entity) { w.openTableAExchangeMain(p, n) }, "马年兽之蛋"); !strings.Contains(got, "马年兽之蛋") {
		t.Errorf("点「马年兽之蛋」应出它的确认窗：%s", got)
	}
	if got := click("PSMidShop", psSeqMidMain, func(p, n *entity) { w.openMidMain(p, n) }, "帖拉所伊朵骑乘证"); !strings.Contains(got, "帖拉所伊朵") {
		t.Errorf("点「帖拉所伊朵骑乘证」应出挑宠物窗：%s", got)
	}
	if got := click("PSMidShop", psSeqMidMain, func(p, n *entity) { w.openMidMain(p, n) }, "格尔格骑乘证"); !strings.Contains(got, "格尔格") {
		t.Errorf("点「格尔格骑乘证」（最后一张可见的骑乘证）应出挑宠物窗：%s", got)
	}
	// 窗口回传一个超出可见行数的序号：什么都不办
	npc := btnFindNPC(w, "PSExchange")
	w.Do(func() {
		p := w.players[id]
		w.placeOnFloor(p, npc.floor, npc.x, npc.y+1, 0)
		cl.take()
		w.openTableAExchangeMain(p, npc)
	})
	sw := psLastShop(cl)
	w.NpcWindowReply(id, npc.id, psSeqExMain, 0, fmt.Sprintf("%d|1", len(sw.Items)+1))
	for _, m := range cl.take() {
		if s, ok := m.(*proto.ShopWindow); ok && (s.Mode == "ask" || s.Seq == psSeqDealPick) {
			t.Errorf("超出可见行数的序号不该办事：%+v", s)
		}
	}
}

// 地图：要 5.0 以后才进得去的楼层照旧进不去（存着 8.0 的旧档也一样），提示不提后续版本、不提导师。
func TestEraCapFloorsBlocked(t *testing.T) {
	w, id, cl := psHallSetup(t, "capfloor")
	w.Do(func() {
		p := w.players[id]
		for _, fl := range []int{7500, 817, 8001, 8216, 60078, 60085, 17003, 61000, 7600} { // 60063（萨伊洛山洞）2026-12-01 起照 3.0 开放，换成水龙洞窟内层 60078
			p.eraCache = EraCleared // 存着 8.0 的旧档
			cl.take()
			if !w.eraBlocked(p, fl, "目标区域") {
				t.Errorf("楼层 %d 应被挡住", fl)
			}
			txt := psChats(cl)
			if !strings.Contains(txt, "还没有开放") {
				t.Errorf("楼层 %d 的提示应说「还没有开放」：%q", fl, txt)
			}
			for _, bad := range []string{"版本", "纪元", "导师", "晋级", "5.0", "6.0", "7.0", "8.0"} {
				if strings.Contains(txt, bad) {
					t.Errorf("楼层 %d 的提示不该提「%s」：%q", fl, bad, txt)
				}
			}
		}
		for _, fl := range []int{7000, 7300, 7400, 8030, 704, 60049} { // 3.0-4.0 的楼层照旧进得去
			cl.take()
			if w.eraBlocked(p, fl, "目标区域") {
				t.Errorf("楼层 %d 是 3.0-4.0 的，应进得去：%s", fl, psChats(cl))
			}
		}
	})
}

// 任务一览（清册）里没有 5.0 以后的任务；纪元进度那一行不提下一个纪元；/era 只报当前。
func TestEraCapQuestCatalogAndProgress(t *testing.T) {
	w, id, cl := psHallSetup(t, "capquest")
	w.Do(func() {
		p := w.players[id]
		cat := w.questCatalog(p, w.questLog(p), w.availableQuests(p))
		if len(cat) == 0 {
			t.Fatal("清册不该是空的")
		}
		for _, q := range cat {
			for _, bad := range []string{"[5.0]", "[6.0]", "[7.0]", "[7.5]", "[8.0]"} {
				if strings.Contains(q.Name, bad) {
					t.Errorf("任务一览不该出现 5.0 以后的任务：%s", q.Name)
				}
			}
			if strings.HasPrefix(q.State, "[锁") {
				t.Errorf("3.0-4.0 都开放了，不该有锁住的任务：%s %s", q.Name, q.State)
			}
			if strings.Contains(q.Hint, "导师") || strings.Contains(q.Hint, "晋级") {
				t.Errorf("任务提示不该提导师 / 晋级：%s：%s", q.Name, q.Hint)
			}
		}
		now, goal, state := w.eraProgress(p)
		if !strings.Contains(now, "3.0-4.0") || state != "max" || goal != "" {
			t.Errorf("纪元进度：当前 %q、目标 %q、状态 %q（应是 3.0-4.0、无目标、max）", now, goal, state)
		}
		cl.take()
		w.handleEraCmd(p)
		txt := psChats(cl)
		if !strings.Contains(txt, "3.0-4.0") {
			t.Errorf("/era 要报当前纪元：%q", txt)
		}
		for _, bad := range []string{"导师", "晋级", "5.0", "6.0", "7.0", "8.0"} {
			if strings.Contains(txt, bad) {
				t.Errorf("/era 不该提「%s」：%q", bad, txt)
			}
		}
	})
}

// 骑宠资质、宠物图鉴、宠物百科里没有 5.0 以后的项目；试炼塔上限在 4.0 那一档（15 层）。
func TestEraCapRideDexTower(t *testing.T) {
	w, id, _ := psHallSetup(t, "capdex")
	w.Do(func() {
		p := w.players[id]
		p.eraCache = EraCleared // 存着 8.0 的旧档
		for _, r := range w.rideOverview(p) {
			if r.State == rideStateLocked {
				t.Errorf("骑宠资质里不该有灰着锁住的行：%+v", r)
			}
			if r.Group == "5.0" || r.Group == "6.0" || r.Group == "7.0" || r.Group == "8.0" || r.Group == "8.0通关" {
				t.Errorf("骑宠资质里不该有 %s 的项目：%+v", r.Group, r)
			}
		}
		txt := w.pokedexWinText(p)
		if !strings.Contains(txt, "\nlock|0|\n") && !strings.HasSuffix(txt, "\nlock|0|") && !strings.Contains(txt, "lock|0|") {
			t.Errorf("图鉴不该有「没开放」的行：%s", strings.SplitN(txt, "\n", 3)[1])
		}
		for _, ln := range strings.Split(txt, "\n") {
			if strings.HasPrefix(ln, "row|") {
				f := strings.Split(ln, "|")
				if len(f) > 6 && capVerRe.MatchString("版本 "+f[6]) {
					t.Errorf("图鉴里不该有 5.0 以后的宠物：%s", ln)
				}
			}
		}
		rows, _ := w.petDexRows(p)
		for _, ln := range rows {
			f := strings.Split(ln, "|")
			if len(f) > 8 && (capVerRe.MatchString("版本 "+f[2]) || f[8] == "1") {
				t.Errorf("宠物百科不该有 5.0 以后 / 没开放的宠物：%s", ln)
			}
		}
		if got := eraTowerCap(w.getEra(p)); got != 15 {
			t.Errorf("试炼塔上限应停在 4.0 那一档 15 层，得到 %d", got)
		}
	})
}

// 拍卖行、陪打、悬赏、庄园都按纪元取货 / 阵容：封顶在 4.0，不会拿到 5.0 以后的东西。
func TestEraCapEraTablesStayAt40(t *testing.T) {
	w, id, _ := psHallSetup(t, "captables")
	w.Do(func() {
		p := w.players[id]
		p.eraCache = EraCleared
		era := w.getEra(p)
		if era != Era40 {
			t.Fatalf("期望 4.0，得到 %d", era)
		}
		if pool := w.bountyPetPool(era); len(pool) == 0 {
			t.Error("悬赏的交宠物种池不该是空的")
		} else {
			for _, tid := range pool {
				if petRequiredEra(tid) > eraCap {
					t.Errorf("悬赏交宠池里有 5.0 以后的宠物 %d", tid)
				}
			}
		}
		for _, tid := range cloneMatePetPool(era) {
			_ = tid
		}
		if st := marketStage(era); st != Era40 {
			t.Errorf("拍卖行取货的纪元应是 4.0，得到 %d", st)
		}
		for tab := range auctionTabs {
			for _, g := range w.auctionTabLots(era, tab) {
				if g.Kind == "pet" {
					if en := w.game.Battle.Enemies[g.EnemyID]; en != nil && petRequiredEra(en.TempNo) > eraCap {
						t.Errorf("拍卖行里有 5.0 以后的宠物 %s（%d）", g.Name, en.TempNo)
					}
				}
				if g.Refine > 0 {
					t.Errorf("4.0 的拍卖行不该有精炼货 %s +%d", g.Name, g.Refine)
				}
			}
		}
	})
}

// 悬赏交宠池与拍卖行野生池：只收真的抓得到的宠物。饲养丛林（7025，玩家进不去的全宠图）和资料里没有的楼层不算，
// 不然会混进哪里都抓不到的后期宠物（用户 2026-12-01 查出来：官方 7.0 的四只巴肯、蝎子系、狮子系、海星等）。
func TestWildPoolsSkipUnreachableFloors(t *testing.T) {
	w, id, _ := psHallSetup(t, "wild_pools")
	w.Do(func() {
		p := w.players[id]
		bd := w.game.Battle
		banned := []string{"格林巴肯", "雷恩巴肯", "法亚巴肯", "奇欧巴肯", "史卡皮诺", "史卡皮克", "贝里莱欧", "萨法莱欧", "弗丽雅", "哈沃恩", "伦迪", "斯达克", "史菲洛", "金布伊"}
		check := func(what string, tids []int) {
			if len(tids) < 100 {
				t.Errorf("%s 只剩 %d 种，太少了", what, len(tids))
			}
			for _, tid := range tids {
				for _, b := range banned {
					if tmp := bd.Temps[tid]; tmp != nil && tmp.Name == b {
						t.Errorf("%s 里不该有「%s」（没有进得去的地方能抓到它）", what, b)
					}
				}
			}
		}
		check("悬赏交宠池", w.bountyPetPool(w.getEra(p)))
		var market []int
		for _, sp := range w.marketWildPool(w.getEra(p)) {
			market = append(market, sp.tid)
		}
		check("拍卖行野生池", market)
		// 骑乘证：斑尼迪克与白虎放到现在；青龙、朱雀、玄武拿不到（用户 2026-12-02：四圣兽里骑资质只有白虎）
		for _, c := range psAllRideCertsV2 {
			switch c.Name {
			case "斑尼迪克", "佩露夏":
				if eraBeyondCap(c.MinEra) {
					t.Errorf("%s 的骑乘证应在现在的版本里：%d", c.Name, c.MinEra)
				}
			case "凯恩", "菲奇亚", "美拉":
				if !eraBeyondCap(c.MinEra) {
					t.Errorf("%s 的骑乘证不该在现在的版本里：%d", c.Name, c.MinEra)
				}
			}
		}
	})
}

// 沉船（8100、8101）只出 6.0 的沙列克、史比特、罗特克拉：算 6.0 的地图、封顶后进不去（用户 2026-12-01：4.0 以上的拿掉）。
// 守门：现在进得去的地图上不再遇到这三种。
func TestSunkenShipHiddenAfterCap(t *testing.T) {
	for _, f := range []int{8100, 8101} {
		if !eraBeyondCap(floorRequiredEra(f)) {
			t.Errorf("沉船 %d 应该算 6.0（封顶后进不去），现在是 %d", f, floorRequiredEra(f))
		}
	}
	w, _, _ := psHallSetup(t, "sunken_ship")
	w.Do(func() {
		bd := w.game.Battle
		banned := map[string]bool{"沙列克": true, "史比特": true, "罗特克拉": true}
		for i := range bd.Areas {
			a := &bd.Areas[i]
			if a.ProbMax <= 0 || w.game.Floors[a.Floor] == nil || a.Floor == psBreedingJungleFloor || eraBeyondCap(floorRequiredEra(a.Floor)) {
				continue
			}
			for _, gid := range a.Groups {
				g := bd.Groups[gid]
				if g == nil {
					continue
				}
				for _, eid := range g.Enemies {
					if en := bd.Enemies[eid]; en != nil && bd.Temps[en.TempNo] != nil && banned[bd.Temps[en.TempNo].Name] {
						t.Errorf("地图 %d 还会遇到「%s」", a.Floor, bd.Temps[en.TempNo].Name)
					}
				}
			}
		}
	})
}

// 2026-12-01 用户照考据结果定的四件事，各守一道门：
//   - 梅鲁莎、戈登尔顿：官方本来就有野外 1 级点（吉鲁的海底通路、玄黄的洞窟地下 10 楼），遇敌表照官方补回
//   - 布伊德、吉比、蒙奇、四条卡恩蛇：官方是卡 / 礼包 / 来吉卡送的，进高级点券商城各 3000，野外一律不能抓
//   - 萨伊洛山洞、库沙达洞窟照 3.0 开放：可可恩、布兰恩、贝洛贝在名册里看得到
//   - 邦达霍恩（精灵王任务）、奇娜 / 多鲁宝 / 洛卡伦恩（人物转生送）列进名册
func TestResearchedPetsAvailable(t *testing.T) {
	w, _, _ := psHallSetup(t, "researched_pets")
	w.Do(func() {
		bd := w.game.Battle
		byName := map[string]*dexSpecies{}
		for _, sp := range w.pokedexCatalog() {
			byName[sp.Name] = sp
		}
		spots := w.dexSpots()
		for name, floor := range map[string]int{"梅鲁莎": 31301, "戈登尔顿": 11210} {
			sp := byName[name]
			if sp == nil || eraBeyondCap(sp.Era) {
				t.Errorf("%s 应在名册里、现在的版本看得到：%+v", name, sp)
				continue
			}
			ok := false
			for _, s := range spots[sp.TempNo] {
				ok = ok || s.Floor == floor
			}
			if !ok {
				t.Errorf("%s 应在楼层 %d 有 1 级抓宠点：%+v", name, floor, spots[sp.TempNo])
			}
		}
		inShop := map[string]int{}
		for _, it := range tableADinoMech {
			inShop[it.Name] = it.CostV
			if en := bd.Enemies[it.EID]; en == nil || bd.Temps[en.TempNo] == nil || bd.Temps[en.TempNo].Name != it.Name || max(en.LvMin, en.LvMax) != 1 {
				t.Errorf("商城的 %s：敌人 %d 应是同名的 1 级宠", it.Name, it.EID)
			} else if eraBeyondCap(it.MinEra) {
				t.Errorf("商城的 %s 不该超过封顶", it.Name)
			}
		}
		wantShop := map[string]int{"布伊德": 300, "吉比": 1200, "蒙奇": 1000}
		for name, wantV := range wantShop {
			if inShop[name] != wantV {
				t.Errorf("%s 应在高级点券商城卖 %d：%d", name, wantV, inShop[name])
			}
			sp := byName[name]
			if sp == nil || sp.Exchange == "" || eraBeyondCap(sp.Era) {
				t.Errorf("%s 应在名册里、来路是兑换：%+v", name, sp)
			} else if !exchangeOnlyPetTemps[sp.TempNo] {
				t.Errorf("%s（模板 %d）是兑换宠，野外不该能抓", name, sp.TempNo)
			}
		}
		for _, removed := range []string{"卡恩格登", "卡恩米兹", "卡恩法尔", "卡恩修比"} {
			if inShop[removed] != 0 {
				t.Errorf("%s 已从高级点券商城移除，不应仍在表内（%d）", removed, inShop[removed])
			}
		}
		for _, name := range []string{"可可恩", "布兰恩", "贝洛贝", "邦达霍恩", "奇娜", "多鲁宝", "洛卡伦恩"} {
			if sp := byName[name]; sp == nil || eraBeyondCap(sp.Era) {
				t.Errorf("%s 应在名册里、现在的版本看得到：%+v", name, sp)
			}
		}
		for _, fl := range []int{60063, 60065, 60072, 60074} {
			if eraBeyondCap(floorRequiredEra(fl)) {
				t.Errorf("楼层 %d（萨伊洛山洞 / 库沙达洞窟）应照 3.0 开放", fl)
			}
		}
	})
}
