package world

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"sa/server/internal/proto"
)

// doChecked 在世界协程里跑 f。f 里发现致命问题时调 fail 记下原因并 return；
// 回到测试协程后再 t.Fatal。不能直接在世界协程里 t.Fatalf：它会 runtime.Goexit，
// 结束的是世界协程而不是测试协程，之后的 w.Do / w.Chat 全都静默返回，
// 把真正的失败原因淹没在后面一连串「没收到消息」里。
func doChecked(t *testing.T, w *World, f func(fail func(format string, args ...any))) {
	t.Helper()
	var msg string
	w.Do(func() {
		f(func(format string, args ...any) {
			if msg == "" {
				msg = fmt.Sprintf(format, args...)
			}
		})
	})
	if msg != "" {
		t.Fatal(msg)
	}
}

func TestRound2PlaytestFixesE2E(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.Rules.ExpRate = 20
	w.Rules.WalkSpeed = 2.8
	w.Rules.BattleSpeed = 5
	w.initPrivateServerNPCs()

	ch, cl := enterPlayer(t, w, db, "测试族长", 100000, 50)
	id := int(ch.ID)
	defer w.Leave(id, cl)

	w.Do(func() {
		e := w.players[id]
		e.char.Vital, e.char.Str, e.char.Tgh, e.char.Dex = 40, 40, 30, 40
		e.char.Gold = 100000
		e.char.Fame = 60000 // 600 显示声望
	})

	// 1) 验证 #6：24H 商业大厅(2009) 18 位 NPC 全部造型各异（无雷同！）
	doChecked(t, w, func(fail func(string, ...any)) {
		sprites := map[int]string{}
		cnt := 0
		for _, o := range w.floors[psHallFloor] {
			if o.npc == nil || !strings.HasPrefix(o.npc.Function, "PS") {
				continue
			}
			cnt++
			if prev, dup := sprites[o.sprite]; dup {
				t.Errorf("24H商业大厅 NPC 外观雷同：%s 与 %s 共用图号 %d", prev, o.name, o.sprite)
			}
			sprites[o.sprite] = o.name
		}
		// 练级传送向导、尼斯事件使者已删除，PK 专用军需官搬去渔村医院：大厅剩 15 位
		if cnt < 15 {
			fail("24H商业大厅应有 15 位私服 NPC，实际 %d", cnt)
			return
		}
	})

	// 2) 验证 #6：宠物店第三行「卖掉宠物」与前两行完全一致的半角缩进对齐
	doChecked(t, w, func(fail func(string, ...any)) {
		e := w.players[id]
		var psNpc *entity
		for _, fl := range w.floors {
			for _, o := range fl {
				if o.npc != nil && o.npc.Function == "PetShop" && petShopPoolFlag(o) {
					psNpc = o
					break
				}
			}
			if psNpc != nil {
				break
			}
		}
		if psNpc != nil {
			cl.take()
			w.petShopWindow(e, psNpc, 0, -1, 0)
			var winText string
			for _, m := range cl.take() {
				if nw, ok := m.(*proto.NpcWindow); ok {
					winText = nw.Text
				}
			}
			if strings.Contains(winText, "　　　　　　《 卖掉宠物 》") {
				fail("宠物店卖掉宠物行仍残留全角空格导致不对齐：%q", winText)
				return
			}
			if !strings.Contains(winText, "            《 卖掉宠物 》") {
				fail("宠物店卖掉宠物行未与前两行半角空格对齐：%q", winText)
				return
			}
		}
	})

	// 3) 验证 #9：拍卖行的宠物名不被截断（葛雷基欧等 4 字宠名应完整展示）、有等级；道具有数量
	doChecked(t, w, func(fail func(string, ...any)) {
		e := w.players[id]
		w.refreshAuction(12)
		w.setEra(e, Era25)
		cl.take()
		w.openAuction(e)
		var sw *proto.ShopWindow
		for _, m := range cl.take() {
			if s, ok := m.(*proto.ShopWindow); ok && s.Seq == psSeqAuction {
				sw = s
			}
		}
		if sw == nil {
			fail("没有收到拍卖行清单")
			return
		}
		checked := 0
		for _, g := range w.auctionTabLots(Era25, 0) {
			want := fmt.Sprintf("%s Lv%d", g.PetSample.Name, g.PetSample.Level) // 名称栏：名字加等级（转生过的写「2转Lv140」）
			if g.PetSample.Trans > 0 {
				want = fmt.Sprintf("%s %d转Lv%d", g.PetSample.Name, g.PetSample.Trans, g.PetSample.Level)
			}
			found := false
			for _, it := range sw.Items {
				if it.Name == want {
					found = true
				}
			}
			if !found || g.PetSample.Level <= 0 {
				t.Errorf("拍卖行清单里找不到宠物 %q（含等级）", want)
			}
			checked++
		}
		if checked == 0 {
			fail("未检查到任何拍卖的宠物")
			return
		}
		w.sendAuction(e)
		for _, g := range w.auctionTabLots(Era25, 1) {
			if g.Stock <= 0 {
				t.Errorf("拍卖行道具 %s 没有数量", g.Name)
			}
		}
	})

	// 4) 验证 #1：模拟家族成员按声望动态加入 + 九大庄园 5v5 踢馆开战与族人先锋代打观战！
	doChecked(t, w, func(fail func(string, ...any)) {
		e := w.players[id]
		cnt, _ := w.syncSimClanMembers(e, false)
		if cnt < 5 {
			fail("600声望+50级族长应已吸引至少 5 名模拟家族成员，实际 %d", cnt)
			return
		}
		// 发起萨姆吉尔庄园第 1 场 5v5 踢馆（对手为 5 名真人式 AI）
		if !w.startManorPersonalBattle(e, 0) || e.fight == nil {
			fail("庄园 5v5 踢馆应成功开战")
			return
		}
		foes := 0
		for _, m := range e.fight.room.members {
			if m.vsFoe {
				foes++
			}
		}
		if foes != 5 {
			fail("庄园 5v5 对手应为 5 人阵，实际 %d 人", foes)
			return
		}
		w.abandonBattle(e)
	})

	// 5) 验证 #4：分身建队、定位改名与解散清理
	doChecked(t, w, func(fail func(string, ...any)) {
		e := w.players[id]
		w.cloneAdd(e, 4)
		if !e.isLeader() || len(w.battleMembers(e)) != 5 {
			fail("复制满编 5 人分身建队失败")
			return
		}
		cl.take()
		w.cloneSetRole(e, "1", "healer")
		if e.party.slots[1].cloneRole != cloneRoleHealer {
			fail("分身 1 定位切换失败")
			return
		}
		n := w.clearClones(e)
		if n != 4 || e.party != nil {
			fail("解散分身应清除全部 4 名分身并清空队伍，实际 n=%d party=%v", n, e.party)
			return
		}
	})

	// 6) 验证 #5：渔村 2000 的高版本 NPC「弗斯温蒂」(3.0) 与「风精灵」(7.5) 在 2.5 隐藏，升级纪元后显现
	doChecked(t, w, func(fail func(string, ...any)) {
		e := w.players[id]
		var windy, windBoss *entity
		for _, o := range w.floors[2000] {
			if o.npc != nil && o.name == "弗斯温蒂" {
				windy = o
			}
			if o.npc != nil && o.name == "风精灵" {
				windBoss = o
			}
		}
		if windy != nil {
			e.x, e.y = windy.x, windy.y
			w.setEra(e, Era25)
			if w.canSee(e, windy) {
				fail("2.5 纪元不应显示 4.0 伐木任务 NPC 弗斯温蒂")
				return
			}
			// 弗斯温蒂是「贪婪的林务局长」（jobdaily 45，add80/eden3/lumberjack）的 NPC，原版 4.0 内容（2026-11-26 按资料目录统一门禁）
			// 3.0、4.0 合并成一个纪元（2026-11-27）：旧的 3.0 纪元编号也当 3.0-4.0，看得到
			w.setEra(e, Era30)
			if !w.canSee(e, windy) {
				fail("3.0-4.0 纪元应显现弗斯温蒂")
				return
			}
			w.setEra(e, Era40)
			if !w.canSee(e, windy) {
				fail("3.0-4.0 纪元应显现弗斯温蒂")
				return
			}
		}
		if windBoss != nil {
			e.x, e.y = windBoss.x, windBoss.y
			w.setEra(e, Era25)
			if w.canSee(e, windBoss) {
				fail("2.5 纪元不应显示 7.5 雷尔任务 NPC 风精灵")
				return
			}
			w.setEra(e, Era70)
			if !w.canSee(e, windBoss) {
				fail("7.0+ 纪元应显现风精灵")
				return
			}
		}
		w.setEra(e, Era25)
	})

	// 7) 验证 #8：/ps_overview 回 proto.StatusSync（含石币、声望、点券、经验倍率 20.0），不再是聊天文字
	cl.take()
	w.Chat(id, "near", "/ps_overview", 0, 0)
	msgs := cl.take()
	ov, ok := find[*proto.StatusSync](msgs)
	if !ok {
		t.Fatalf("/ps_overview 未送出 StatusSync")
	}
	if ov.ExpX10 != 200 || ov.Fame != 600 {
		t.Fatalf("状态总览数据异常：%+v", ov)
	}
	if strings.Contains(fmtMsgs(msgs), "状态总览同步") {
		t.Fatalf("状态总览不应再用聊天文字送：%s", fmtMsgs(msgs))
	}

	// 8) 验证 #10：非快速战斗 /eo_hold 期间 tickStayEncount 绝不抢先开新战，/eo_resume 后才解除
	w.Do(func() {
		e := w.players[id]
		w.placeOnFloor(e, 100, 620, 460, 0)
		e.stay = true
		e.lastBattleEnd = time.Now().Add(-10 * time.Second)
		e.stayHoldUntil = w.now().Add(15 * time.Second)
		w.tickStayEncount()
		if e.fight != nil {
			t.Errorf("/eo_hold 期间不应触发新遇敌")
		}
		// 原版那套每 5 秒的原地遇敌（itemuse.go CHAR_BattleStayLoop）在单机版不能另外开战，否则上一场刚结束就被拉进下一场
		w.tickPlayers()
		if e.fight != nil {
			t.Errorf("单机版的原地遇敌只能由 tickStayEncount 开战（看 /eo_hold 与冷却），世界时钟那套不该开战")
		}
	})
	w.Chat(id, "near", "/eo_resume", 0, 0)
	w.Do(func() {
		e := w.players[id]
		// 回到地图：解除暂缓，只留下 1.5 秒左右的"回地图停留"，之后才照遇敌延迟开下一场
		if e.visualHold || e.stayHoldUntil.After(w.now().Add(visualReturnDwell+time.Second)) {
			t.Errorf("/eo_resume 应解除暂缓，只保留短暂的回地图停留：hold=%v until=%v", e.visualHold, e.stayHoldUntil)
		}
		w.tickStayEncount()
		if e.fight != nil {
			t.Errorf("刚回到地图的停留时间内不该马上开下一场")
		}
	})

	// 9) 验证 Round 3 #2/#4/#5：/ps_info 聊天栏信息展示 + 五色人龙随机池 + 长时视觉战斗 /eo_hold 保护
	cl.take()
	w.Chat(id, "near", "/ps_info", 0, 0)
	var infoLines []string
	for _, m := range cl.take() {
		if cm, ok := m.(*proto.ChatMsg); ok {
			infoLines = append(infoLines, cm.Text)
		}
	}
	joined := strings.Join(infoLines, "\n")
	if !strings.Contains(joined, "【状态信息】") || !strings.Contains(joined, "【当前倍率】") {
		t.Fatalf("/ps_info 未在聊天栏输出核心两段状态信息：%s", joined)
	}
	if strings.Contains(joined, "【进度与灵石】") || strings.Contains(joined, "模拟族人") {
		t.Fatalf("/ps_info 不应输出冗余虚拟灵石或未建族时的模拟族人：%s", joined)
	}

	seenColors := map[int]bool{}
	doChecked(t, w, func(fail func(string, ...any)) {
		for i := 0; i < 60; i++ {
			_, _, dEID, _ := w.starterMatchingTigerAndRenlong(100000)
			seenColors[dEID] = true
		}
		for _, eid := range []int{54, 55, 56, 57, 481} {
			if !seenColors[eid] {
				fail("五色 1 代人龙随机池缺少 EID=%d (seen=%v)", eid, seenColors)
				return
			}
		}
	})

	// 10) 验证 Round 4 #1/#2：战斗中 /eo off 立刻关闭 e.stay（最多打完当前一场即停）+ 分身默认目标严格按敌方前排从上到下(19→17→15→16→18→14→12→10→11→13)
	w.Do(func() {
		e := w.players[id]
		w.placeOnFloor(e, 100, 620, 460, 0)
		e.stay = true
		a := w.game.Battle.AreaAt(e.floor, e.x, e.y)
		if a != nil {
			w.startBattle(e, a)
		}
	})
	cl.take()
	w.Chat(id, "near", "/eo off", 0, 0)
	var eoOffMsgs []string
	for _, m := range cl.take() {
		if cm, ok := m.(*proto.ChatMsg); ok {
			eoOffMsgs = append(eoOffMsgs, cm.Text)
		}
	}
	doChecked(t, w, func(fail func(string, ...any)) {
		e := w.players[id]
		if e.stay {
			fail("战斗中发送 /eo off 后 e.stay 应立即为 false")
			return
		}
		if e.fight != nil {
			w.abandonBattle(e)
		}
	})
	if !strings.Contains(strings.Join(eoOffMsgs, "\n"), "本场战斗结束后将自动停止") {
		t.Fatalf("战斗中 /eo off 应提示本场结束后停止，实际：%v", eoOffMsgs)
	}

	// 11) 验证整合优化 #3/#4/#6：/eo 自定义遇敌延迟 + 24H 大厅 NPC 无重叠可交互 + 2.5 拍卖行绝对纯净无 3.0+ 串货
	w.Chat(id, "near", "/eo delay 750", 0, 0)
	doChecked(t, w, func(fail func(string, ...any)) {
		e := w.players[id]
		if e.stayDelay != 750*time.Millisecond {
			fail("/eo delay 750 应同步 e.stayDelay=750ms，实际 %v", e.stayDelay)
			return
		}
		// 24H 商业大厅(2009) 所有私服 NPC 均无坐标重叠且相邻 1 格内至少有 1 格可走
		hall := w.game.Floors[psHallFloor]
		seenPos := map[[2]int]string{}
		foundBlacksmith := false
		for _, ent := range w.floors[psHallFloor] {
			if ent == nil || ent.npc == nil || ent.id < npcIDBase+900000 {
				continue
			}
			pos := [2]int{ent.x, ent.y}
			if prev, dup := seenPos[pos]; dup {
				fail("24H 大厅 NPC 坐标重叠：(%d,%d) 同时有 %s 与 %s", ent.x, ent.y, prev, ent.name)
				return
			}
			seenPos[pos] = ent.name
			if ent.npc.Function == "PSBlacksmith" {
				foundBlacksmith = true
			}
			adjWalk := false
			for dx := -1; dx <= 1; dx++ {
				for dy := -1; dy <= 1; dy++ {
					if (dx != 0 || dy != 0) && w.game.Tiles.Walkable(hall, ent.x+dx, ent.y+dy) {
						adjWalk = true
					}
				}
			}
			if !adjWalk {
				fail("24H 大厅 NPC %s(%d,%d) 周围无可行走落脚点", ent.name, ent.x, ent.y)
				return
			}
		}
		if !foundBlacksmith {
			fail("24H 大厅应包含拆分后的独立「精炼装备铁匠」(PSBlacksmith)")
			return
		}
		// 2.5 版本拍卖行纯净性：绝不允许刷出白虎(1610)/四倍智慧果(24150)。
		// 马年兽(1794..1797)原本也在禁单里，但马年兽之蛋后来定在 2.5 就卖（psZodiacEggs，Era25），拍卖行按「只看纪元、珍贵宠很少出现」偶尔会上架，
		// 这条断言因此偶发失败（2026-11-28 查明），已从禁单拿掉。
		forbidden25Pets := map[int]bool{1610: true, 1845: true}
		for _, vd := range w.auction.sellers {
			for _, g := range w.sellerGoodsForEra(vd, Era25) {
				if g.Kind == "pet" && forbidden25Pets[g.EnemyID] {
					fail("2.5 拍卖行严禁串入 3.0+ 宠物：seller=%s eid=%d name=%s", vd.Name, g.EnemyID, g.Name)
					return
				}
				if g.Kind == "item" && g.ItemID == 24150 {
					fail("2.5 拍卖行严禁串入 3.0+ 四倍智慧果：seller=%s", vd.Name)
					return
				}
			}
		}
	})
}

// refreshAuction 的卖家数规则：
//   - 传 0（游戏里的调用点都传 0）或小于下限 5：随机 6~9 位卖家，行为不变；
//   - 传得比卖家角色数多：截到卖家数、全部卖家都上，不再退回随机 6~9
//     （以前 12 > 10 会退回随机，约 5.6% 的机率一个宠物卖家都抽不到，TestRound2PlaytestFixesE2E 因此偶尔失败）。
func TestRefreshAuctionCount(t *testing.T) {
	w, _, _ := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	maxCnt := len(auctionPersonas)

	var zeroCounts, oversize []int
	petStallsAlways := true
	w.Do(func() {
		for i := 0; i < 200; i++ {
			zeroCounts = append(zeroCounts, w.refreshAuction(0))
		}
		for _, want := range []int{maxCnt + 1, 12, 20, 1000} {
			for i := 0; i < 30; i++ {
				oversize = append(oversize, w.refreshAuction(want))
				pets := 0
				for _, vd := range w.auction.sellers {
					if vd.Specialty == "pet" {
						pets++
					}
				}
				if len(w.auction.sellers) != maxCnt || pets == 0 {
					petStallsAlways = false
				}
			}
		}
	})
	seen := map[int]bool{}
	for _, c := range zeroCounts {
		if c < 6 || c > 9 {
			t.Fatalf("refreshAuction(0) 应随机 6~9 位卖家，实际 %d", c)
		}
		seen[c] = true
	}
	if len(seen) < 3 {
		t.Fatalf("refreshAuction(0) 200 次卖家数应随机分布在 6~9，只见到 %v", seen)
	}
	for _, c := range oversize {
		if c != maxCnt {
			t.Fatalf("要求卖家数超过卖家角色数 %d 时应全部卖家都上，实际 %d 位", maxCnt, c)
		}
	}
	if !petStallsAlways {
		t.Fatalf("全部卖家都上时应一定有宠物卖家，且卖家数 == 角色数")
	}
}
