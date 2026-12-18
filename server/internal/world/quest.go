package world

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 任务日志（gmsv char.c CHAR_JobDaily，_JOBDAILY；资料 data/jobdaily.txt）：
// 每一行 "编号|条件|任务名|状态"，条件的写法与 NPC 的事件条件相同（NOWEV= / ENDEV=，"," 或、"&" 且、"!=" 不等于），
// 成立的行就送给客户端（原版 lssproto_JOBDAILY_send 的 "编号|说明|状态|#" 串，客户端每页 10 项）。
// 原版只在客户端按"任务查询"时送一次；这里上线时送、任务旗标一变就重送（flushQuests），客户端拿它做追踪与提示。
// 另外给每项加一个原版没有的提示（QuestEntry.hint）：参数里带这个事件编号的任务交换 NPC 叫什么、在哪一层，
// 让玩家知道去找谁（原版的 jobdaily.txt 只有任务名）。2.5 精灵王与 3.0 / 4.0 的任务另有阶段指引（quest_guide*.go 的
// questStageGuides），有的话盖掉这个提示。

// questLog 是 CHAR_JobDaily：挑出条件成立的行。
func (w *World) questLog(e *entity) []proto.QuestEntry {
	out := []proto.QuestEntry{}
	hints := w.questHints()
	for _, j := range w.game.Quests {
		if !w.passCheck(e, j.Rule) {
			continue
		}
		hint := jobHint(j, hints)
		if j.Hint != "" {
			hint = w.questHintText(j.Hint)
		}
		if g := w.stageGuide(j.ID, e); g != "" { // 2.5 精灵王、3.0 / 4.0 阶段指引（quest_guide.go）
			hint = g
		}
		out = append(out, proto.QuestEntry{ID: j.ID, Name: j.Name, State: j.State, Hint: hint})
	}
	return out
}

// sendQuests 把任务日志送给客户端，并清掉"旗标改过"的记号；记下这份清单的签名（refreshQuests 比对用）。
func (w *World) sendQuests(e *entity) {
	e.questDirty = false
	w.notifyEraReady(e) // 完成本代终章任务只是具备晋级资格，提示去找版本纪元导师（era.go）；不自动晋级
	q := w.questLog(e)
	e.questSig = questSig(q)
	if e.client != nil {
		av := w.availableQuests(e)
		eraNow, eraGoal, eraState := w.eraProgress(e)
		e.client.Send(&proto.QuestLog{Quests: q, Available: av, Catalog: w.questCatalog(e, q, av), EraNow: eraNow, EraGoal: eraGoal, EraState: eraState})
	}
}

// questEraInfo 把 jobdaily.txt 的经典主 / 支线任务归到官方首发版本（任务总览的 [版本] 标签），并给出要推进到哪个纪元才解锁（[锁·需X]）。
// 标签照 17173 任务攻略总表（news.17173.com/z/stoneage/renwu/renwu.htm）的版本分组与各版本专题（用户 2026-11-27：
// 「所有任务要回归官方本身对应的版本号」）；和 ASSA「任务」页（client/src/scriptmeta.ts）一致。
// 纪元：3.0 与 4.0 合并成 Era40，所以 3.0、4.0 的任务都在完成 2.5 精灵王、找版本纪元导师晋级后解锁；7.5 没有独立纪元，跟着 7.0。
func questEraInfo(qid int) (reqEra int, verLabel string) {
	switch {
	case qid == 31: // 精灵王任务（2.5 精灵王传说）
		return Era25, "2.5"
	case qid == 29 || qid == 30: // 萨姆吉尔（英雄岛前传）、四圣石（英雄岛后传）：17173「石器时代2.0任务攻略」
		return Era25, "2.0"
	case qid >= 1 && qid <= 28:
		// 南岛 / 北岛 / 吉鲁岛 / 沙姆岛 / 转生四洞窟（17173 不标版本的老任务组）= 2.0 以前。成人礼、漆黑洞窟（人物转生）
		// 2001 年初就开放，不是 2.5（2.5 新增的是宠物转生）。猜谜三兄弟 17173 把「全解」放在 2.0 组、金布伊前段在南岛组，查无定论，维持 1.82。
		return Era25, "1.82"
	case qid >= 32 && qid <= 39: // 3.0：金飞、动物园、神秘老人、流浪铸造师、盐矿、水怪、水城爱情 A/B、小小战士大大志向（地城料理铁人）
		return Era40, "3.0"
	case qid == 76: // 3.0「捉迷藏的里奥」（单机补的，jobdaily_h5.txt；官方 3.0 的第 2 个任务，17173 sa30_02）。77 留给 4.0 讦谯龙
		return Era40, "3.0"
	case qid >= 40 && qid <= 46: // 4.0：火神祭、火灵勇士、火城黑虎、风城小猪、风城王子、贪婪的林务局长、水城顽皮公主
		return Era40, "4.0"
	case qid == 77: // 4.0：讦谯龙任务（蜥蜴任务，eden3/gan；jobdaily_h5.txt 补的，原版没有任务旗标，只能判断进行中）
		return Era40, "4.0"
	case qid == 47 || qid == 48: // 5.0：拯救布洛多多、海贼王的秘宝（add80/sa50）
		return Era50, "5.0"
	case qid >= 49 && qid <= 56: // 6.0：海贼王的遗迹、泪之石、沙漠之鹰、蛇之铠、爱的礼物、偷吃老鼠、小泽的爱情故事、吉岩枪
		return Era60, "6.0"
	case qid == 57 || qid == 58: // 7.0：海底深处的歌声（17173 7.0 组「海底的歌声」，资料 add80/sa70/sound）、恶霸任务（赶走恶霸，事件 145）
		return Era70, "7.0"
	case qid == 59: // 乌力王：查不到官方出处，维持 7.0
		return Era70, "7.0"
	case qid >= 60 && qid <= 62: // 7.5：地精灵、雷尔、玛蕾菲雅全新宠物力量之谜（宠物二转）
		return Era70, "7.5"
	default: // 63–69 8.0（塔蜜缇雅、慰灵碑、爱作画的少女、贝克、黄泉之路、审判、人龙进化）；70–75 活动 / 青蛙王子 / 打海豚维持 8.0
		return Era80, "8.0"
	}
}

// questRepeatable：可以重复做、没有「已完成」的任务（3.0 捉迷藏的里奥 76、4.0 讦谯龙 77，靠道具推进、没有事件旗标）。
// 任务一览照这个标「可重复」。
func questRepeatable(qid int) bool { return qid == 76 || qid == 77 }

// questCatalog 生成全部大版本任务的完整进度清册（每个任务标清 [已做] / [进行中] / [可做] / [差前置] / [锁·需X.0]）。
func (w *World) questCatalog(e *entity, active []proto.QuestEntry, avail []proto.QuestEntry) []proto.QuestEntry {
	// 同一个编号可能有两条线（38 水城爱情故事 A / B），按「编号 + 名字」分开
	type qkey struct {
		id   int
		name string
	}
	activeByID := map[qkey]proto.QuestEntry{}
	for _, a := range active {
		k := qkey{a.ID, a.Name}
		if _, ok := activeByID[k]; !ok || strings.Contains(a.State, "完成") || strings.Contains(a.State, "结束") {
			activeByID[k] = a
		}
	}
	availByName := map[string]proto.QuestEntry{}
	for _, a := range avail {
		if _, ok := availByName[a.Name]; !ok || a.State == "可接" {
			availByName[a.Name] = a
		}
	}
	hints := w.questHints()
	seen := map[qkey]bool{}
	curEra := w.getEra(e)
	var out []proto.QuestEntry
	for _, j := range w.game.Quests {
		k := qkey{j.ID, j.Name}
		if j.ID <= 0 || j.ID > 100 || seen[k] {
			continue
		}
		seen[k] = true
		reqEra, ver := questEraInfo(j.ID)
		if _, started := activeByID[k]; eraBeyondCap(reqEra) && !started {
			continue // 要 5.0 以后才开放的任务：任务一览里不出现（不是灰着写「锁·需 X.0」）；玩家自己已经做过 / 做着的照旧列出
		}
		state := "[可做]"
		hint := jobHint(j, hints)
		if a, ok := activeByID[k]; ok {
			if strings.Contains(a.State, "完成") || strings.Contains(a.State, "结束") {
				state = "[已做]"
			} else {
				state = "[进行中]"
			}
			if a.Hint != "" {
				hint = a.Hint
			}
		} else if curEra < reqEra {
			state = fmt.Sprintf("[锁·需%s]", ver)
			needMsg := fmt.Sprintf("需推进至 %s 版本纪元后开放", eraShortLabel(reqEra)) // 只有封顶以内的任务会走到这里（超过封顶的上面已经不列）
			if w.eraGoalReady(e) && reqEra <= nextEra(curEra) {
				needMsg = "你已具备晋级资格，去" + eraMentorWhere + "对话开启新纪元"
			}
			if hint != "" {
				hint += "　还差：" + needMsg
			} else {
				hint = "版本纪元导师　还差：" + needMsg
			}
		} else if av, ok := availByName[j.Name]; ok {
			if av.State == "未满足" {
				state = "[差前置]"
			} else {
				state = "[可做]"
			}
			if av.Hint != "" {
				hint = av.Hint
			}
		} else if j.ID == 77 && !e.eventDone(4) {
			// 讦谯龙任务没有 REQUEST 事件（EventNo 全是 -1，靠道具推进），availableQuests 列不到：
			// 霍奇斯要成人礼（ENDEV=4），没做完是差前置；提示走下面通用的阶段指引（还没接那段，写了前置）
			state = "[差前置]"
		}
		if hint == "" && (state == "[可做]" || state == "[差前置]") {
			// 没有任务交换 NPC 可指的任务（里奥靠道具记进度，没有事件旗标）：总览里直接给阶段指引
			if g := w.stageGuide(j.ID, e); g != "" {
				hint = g
			}
		}
		out = append(out, proto.QuestEntry{
			ID:     j.ID,
			Name:   fmt.Sprintf("[%s] %s", ver, j.Name),
			State:  state,
			Hint:   hint,
			Repeat: questRepeatable(j.ID),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		ei, vi := questEraInfo(out[i].ID)
		ej, vj := questEraInfo(out[j].ID)
		if ei != ej {
			return ei < ej
		}
		if vi != vj { // 同一纪元里按版本号（3.0 在 4.0 前；里奥编号 76 比 4.0 的 40–46 大，不能只看编号）
			fi, _ := strconv.ParseFloat(vi, 64)
			fj, _ := strconv.ParseFloat(vj, 64)
			if fi != fj {
				return fi < fj
			}
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// availableQuests 是可以接的任务（额外新功能，原版的任务查询只列接了的）：所有任务交换 NPC（ExChangeMan）的 REQUEST 段里，
// 事件还没做完、也还没接、不用说暗语（KeyWord）的。条件（EVENT=）现在就成立的是"可接"；不成立但差的都是做得到的事
// （先做完 / 先接别的任务、带道具或宠物、等级、转生、时段、记录点）的是"未满足"，提示后面接"还差：…"（questMissing）；
// 差的里有做不到的（已经做过的分支、等级太高、没开的系统）就不列。任务名用 jobdaily 里写了这个事件 NOWEV= 的那一行，
// 没有就叫"<NPC名>的委托"；提示是 NPC 名与楼层名；编号是事件编号。同一个事件只列一次（有好几段时取差最少的）。
// 排序：可接的在前（按编号），未满足的按差几样、再按编号。
func (w *World) availableQuests(e *entity) []proto.QuestEntry {
	type cand struct {
		entry proto.QuestEntry
		miss  int // 0 是可接
	}
	best := map[int]cand{}
	for fl, es := range w.floors {
		fname := ""
		if f := w.game.Floors[fl]; f != nil {
			fname = f.Name
		}
		for _, n := range es {
			if n.npc == nil || n.npc.Function != "ExChangeMan" || n.npc.Name == "" {
				continue
			}
			if _, locked := w.eraLocked(e, fl); locked || w.npcLockedFor(e, n) { // 还没到这一代的任务不列
				continue
			}
			for _, b := range strings.Split(n.npc.Arg, "EventEnd") {
				no, ok := data.ArgField(b, "EventNo")
				ev := data.Atoi(no)
				if !ok || ev <= 0 || e.eventDone(ev) || e.eventNow(ev) {
					continue
				}
				if c, seen := best[ev]; seen && c.miss == 0 {
					continue
				}
				if typ, _ := data.ArgField(b, "TYPE"); !strings.Contains(typ, "REQUEST") {
					continue
				}
				if _, kw := data.ArgField(b, "KeyWord"); kw {
					continue
				}
				name := w.questNameOf(ev)
				if name == "" {
					name = n.npc.Name + "的委托"
				}
				var missing []string
				if w.exEventCheck(e, b, n) < 0 {
					if missing = w.questMissing(e, b, n, name); len(missing) == 0 {
						continue // 做不到
					}
				}
				if c, seen := best[ev]; seen && c.miss <= len(missing) {
					continue
				}
				hint := n.npc.Name
				if fname != "" {
					hint += "（" + fname + "）"
				}
				state := "可接"
				if len(missing) > 0 {
					state = "未满足"
					hint += "　还差：" + strings.Join(missing, "；")
				}
				best[ev] = cand{proto.QuestEntry{ID: ev, Name: name, State: state, Hint: hint}, len(missing)}
			}
		}
	}
	list := make([]cand, 0, len(best))
	for _, c := range best {
		list = append(list, c)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].miss != list[j].miss {
			return list[i].miss < list[j].miss
		}
		return list[i].entry.ID < list[j].entry.ID
	})
	out := make([]proto.QuestEntry, len(list))
	for i, c := range list {
		out[i] = c.entry
	}
	return out
}

// questMissing：REQUEST 段的条件现在不成立时，各组（"," 分开）里取差最少、而且差的都做得到的那组，回传差的是什么；
// 每组都有做不到的就回传 nil。判断单项成不成立用 exBigSmall（与 NPC 本身一样）。
// 同一句只列一次；先完成 / 先接的任务和这个任务同名（同一个任务的前一段）时说"前一段"。
func (w *World) questMissing(e *entity, b string, n *entity, own string) []string {
	ev, _ := data.ArgField(b, "EVENT")
	name, need := exPetName(n, b)
	var best []string
	for _, g := range strings.Split(ev, ",") {
		var miss []string
		ok := true
		for _, c := range strings.Split(g, "&") {
			c = strings.TrimSpace(c)
			if c == "" || w.exBigSmall(e, c, name, need) {
				continue
			}
			m := w.questNeed(e, c, name)
			if m == "" {
				ok = false
				break
			}
			if rest, found := strings.CutPrefix(m, "先完成："); found && rest == own {
				m = "先完成前一段"
			} else if rest, found := strings.CutPrefix(m, "先接："); found && rest == own {
				m = "先接前一段"
			}
			if !slices.Contains(miss, m) {
				miss = append(miss, m)
			}
		}
		if ok && len(miss) > 0 && (best == nil || len(miss) < len(best)) {
			best = miss
		}
	}
	return best
}

// questNeed 把一项不成立的条件说成玩家看得懂的话；做不到的（已经做过的分支、等级 / 转生太高、身上要没有某个旗标、
// 这台服务端没有的系统）回传 ""。
func (w *World) questNeed(e *entity, c, petName string) string {
	if strings.Contains(c, "PET") {
		pc := parseExPet(c)
		pet := petName
		if t := w.game.Battle.Temps[pc.temp]; pet == "" && t != nil {
			pet = t.Name
		}
		if pet == "" {
			pet = "指定的宠物"
		}
		s := "带着宠物：" + pet
		if pc.flg == cmpGreater && pc.level > 0 {
			s += fmt.Sprintf("（%d 级以上）", pc.level+1)
		}
		if pc.count > 1 {
			s += fmt.Sprintf("×%d", pc.count)
		}
		return s
	}
	op := ""
	for _, o := range []string{"<", ">", "!=", "="} {
		if strings.Contains(c, o) {
			op = o
			break
		}
	}
	if op == "" {
		return ""
	}
	key, val, _ := strings.Cut(c, op)
	if key == "ITEM" && op == "=" && strings.Contains(val, "*") { // NPC_EventReduce
		id, k, _ := strings.Cut(val, "*")
		return fmt.Sprintf("带着：%s×%d", w.itemDefName(data.Atoi(id)), data.Atoi(k))
	}
	n := data.Atoi(val)
	switch key {
	case "ENDEV":
		if op == "!=" || !w.questSettable()[n] {
			return ""
		}
		return "先完成：" + w.questTitle(n)
	case "NOWEV":
		if op == "!=" || e.eventDone(n) || !w.questSettable()[n] {
			return ""
		}
		return "先接：" + w.questTitle(n)
	case "LV":
		switch {
		case op == ">" && e.char.Level <= n && n+1 <= MaxLevel:
			return fmt.Sprintf("等级 %d 以上", n+1)
		case op == "!=" && e.char.Level < n: // 原版 LV!=n 实际是等级正好 n
			return fmt.Sprintf("等级正好 %d", n)
		}
	case "TRANS":
		if op == ">" {
			return fmt.Sprintf("%d 转以上", n+1)
		}
		if op == "=" && e.char.Trans < n {
			return fmt.Sprintf("%d 转", n)
		}
	case "ITEM":
		switch op {
		case "=":
			return "带着：" + w.itemDefName(n)
		case "!=":
			return "身上不能有：" + w.itemDefName(n)
		}
	case "TIME":
		if op == "=" && n >= 0 && n < 4 {
			return "在" + [4]string{"夜里", "早上", "中午", "傍晚"}[n] + "去"
		}
	case "SP":
		if op != "!=" {
			return "先在" + w.savePointName(n) + "登记记录点"
		}
	}
	if strings.Contains(key, "reITEM") && op == ">" {
		return fmt.Sprintf("道具栏空出 %d 格以上", n+1)
	}
	return ""
}

// questTitle：事件编号的任务名（jobdaily 的 NOWEV= / ENDEV= 那一行；转生补的旗标说第几次转生），都没有就用"<NPC名>的委托"或"任务 n"。
func (w *World) questTitle(ev int) string {
	if i := slices.Index(transSetEnd, ev); i >= 0 {
		return fmt.Sprintf("第 %d 次转生", i+1)
	}
	if name := w.questNameOf(ev); name != "" {
		return name
	}
	key := fmt.Sprintf("ENDEV=%d", ev)
	for _, j := range w.game.Quests {
		for _, c := range strings.FieldsFunc(j.Rule, func(r rune) bool { return r == ',' || r == '&' }) {
			if strings.TrimSpace(c) == key {
				return j.Name
			}
		}
	}
	if h := w.questHints()[ev]; h != "" {
		first, _, _ := strings.Cut(h, "、")
		if who, _, ok := strings.Cut(first, "（"); ok {
			first = who
		}
		return first + "的委托"
	}
	return fmt.Sprintf("任务 %d", ev)
}

// questSettable：资料里有办法设起来的事件——任何 NPC 参数里的 EventNo / EndSetFlg / NowSetFlg，加上转生（transmigration.go）
// 与宠物转生（71）补的旗标。前置任务不在里面（例如要私服的任务、这台服务端没有 NPC 的任务）的就当做不到，不列。
func (w *World) questSettable() map[int]bool {
	if w.qsettable != nil {
		return w.qsettable
	}
	set := map[int]bool{71: true}
	for _, ev := range transSetEnd {
		set[ev] = true
	}
	for _, ev := range transSixEvents {
		set[ev] = true
	}
	for _, npcs := range w.game.NPCs {
		for _, n := range npcs {
			for _, seg := range strings.Split(n.Arg, "|") {
				for _, key := range []string{"EventNo", "EndSetFlg", "NowSetFlg"} {
					if v, ok := strings.CutPrefix(strings.TrimSpace(seg), key+":"); ok {
						for _, f := range strings.Split(v, ",") {
							if ev := data.Atoi(f); ev > 0 {
								set[ev] = true
							}
						}
					}
				}
			}
		}
	}
	w.qsettable = set
	return set
}

func (w *World) itemDefName(id int) string {
	if d := w.game.Items[id]; d != nil {
		return d.Name
	}
	return fmt.Sprintf("道具 %d", id)
}

// savePointName：记录点编号（ID）所在的楼层名。
func (w *World) savePointName(id int) string {
	for floor, npcs := range w.game.NPCs {
		for _, n := range npcs {
			if n.Function == "SavePoint" {
				if v, ok := data.ArgField(n.Arg, "ID"); ok && data.Atoi(v) == id {
					if f := w.game.Floors[floor]; f != nil && f.Name != "" {
						return f.Name
					}
				}
			}
		}
	}
	return fmt.Sprintf("第 %d 个村子", id)
}

// questNameOf：jobdaily 里条件写了 NOWEV=<事件> 的那一行的任务名。
func (w *World) questNameOf(ev int) string {
	key := fmt.Sprintf("NOWEV=%d", ev)
	for _, j := range w.game.Quests {
		for _, c := range strings.FieldsFunc(j.Rule, func(r rune) bool { return r == ',' || r == '&' }) {
			if strings.TrimSpace(c) == key {
				return j.Name
			}
		}
	}
	return ""
}

func questSig(q []proto.QuestEntry) string {
	var b strings.Builder
	for _, e := range q {
		fmt.Fprintf(&b, "%d|%s", e.ID, e.State)
		// 精灵王与 3.0 / 4.0 的阶段指引会随道具、宠物、楼层变：指引变了也要重送（quest_guide.go）
		if questStageGuides[e.ID] != nil {
			fmt.Fprintf(&b, "|%s", e.Hint)
		}
		b.WriteByte(';')
	}
	return b.String()
}

// refreshQuests：道具栏变了（用道具记进度的任务，如 JOT 的检查证明石）就重算，清单有变才送。sendInventory 调它。
func (w *World) refreshQuests(e *entity) {
	if e.client == nil || e.kind != "player" || e.isClone { // 分身（含族人助战）没有连线，不用算任务日志
		return
	}
	if e.questHold { // 任务交换 NPC 的对话处理中：道具变动先记下，对话结尾 flushQuests 再一起送（那时 NPC 已换完位置）
		e.questDirty = true
		return
	}
	if questSig(w.questLog(e)) != e.questSig {
		w.sendQuests(e)
	}
}

// holdQuests：任务交换 NPC 对话处理期间（exchangeTalk / exchangeReply）把任务日志的重送延到结尾。
// 对话里先发道具（道具栏变动当场 refreshQuests）、之后才 NpcWarp 换 NPC 位置，指引会提到 NPC 位置的任务（里奥）
// 当场送出去的是换位置之前的旧位置，客户端又只在任务第一次出现时印「接到任务」。回传的函数在结尾还原旧值并 flushQuests；
// 嵌套 / 重入时内层结束不解除（还原的是进来之前的值）。
func (w *World) holdQuests(e *entity) func() {
	old := e.questHold
	e.questHold = true
	return func() {
		e.questHold = old
		if !old {
			w.flushQuests(e)
		}
	}
}

// flushQuests：这次对话 / 指令里任务旗标改过了（setEventDone 等把 questDirty 记下）就重送任务日志。
// 任务交换 NPC 的入口（exchangeTalk / exchangeReply）与 GM 的 /event 用 defer 调它。
func (w *World) flushQuests(e *entity) {
	if e != nil && e.questDirty {
		w.sendQuests(e)
	}
}

// QuestReq：客户端打开任务窗口时要一次（原版 lssproto_JOBDAILY_recv）。
func (w *World) QuestReq(charID int) {
	w.Do(func() {
		if e := w.players[charID]; e != nil {
			w.sendQuests(e)
		}
	})
}

// questHintText：jobdaily_h5.txt 第 5 栏的提示："npc:名字" 换成 "名字（楼层名）"（同名的 NPC 都列，最多 3 个），其余原样。
func (w *World) questHintText(h string) string {
	name, ok := strings.CutPrefix(h, "npc:")
	if !ok {
		return h
	}
	var out []string
	for floor, npcs := range w.game.NPCs {
		for _, n := range npcs {
			if n.Name != name || len(out) >= 3 {
				continue
			}
			where := name
			if f := w.game.Floors[floor]; f != nil && f.Name != "" {
				where += "（" + f.Name + "）"
			}
			out = append(out, where)
		}
	}
	if len(out) == 0 {
		return name
	}
	return strings.Join(out, "、")
}

// jobEventRe 抓任务日志条件里「成立」的事件编号（NOWEV=n / ENDEV=n；"ENDEV!=n" 不算）。
var jobEventRe = regexp.MustCompile(`(?:NOWEV|ENDEV|EVNOW|EVEND)=(\d+)`)

// jobHint：任务日志这一行的提示。questHints 的键是事件编号，任务日志的编号（jobdaily 第一栏）是另一套
// （例如金飞任务是第 32 条、事件 81；事件 32 是梦幻洞窟），所以要从条件里取事件编号，取第一个有提示的。
func jobHint(j data.JobDaily, hints map[int]string) string {
	for _, m := range jobEventRe.FindAllStringSubmatch(j.Rule, -1) {
		if h := hints[data.Atoi(m[1])]; h != "" {
			return h
		}
	}
	return ""
}

// questHints：事件编号 → "NPC 名（楼层名）" 清单（最多 3 个）。看的是任务交换 NPC（ExChangeMan）参数里各段的 EventNo
// 与 EndSetFlg（这个 NPC 会把哪些事件设成做完）。算一次就记着。
func (w *World) questHints() map[int]string {
	if w.qhints != nil {
		return w.qhints
	}
	lists := map[int][]string{}
	seen := map[int]map[string]bool{}
	add := func(id int, where string) {
		if id <= 0 || where == "" {
			return
		}
		if seen[id] == nil {
			seen[id] = map[string]bool{}
		}
		if seen[id][where] || len(lists[id]) >= 3 {
			return
		}
		seen[id][where] = true
		lists[id] = append(lists[id], where)
	}
	for floor, npcs := range w.game.NPCs {
		fname := ""
		if f := w.game.Floors[floor]; f != nil {
			fname = f.Name
		}
		for _, n := range npcs {
			if n.Function != "ExChangeMan" || n.Name == "" {
				continue
			}
			where := n.Name
			if fname != "" {
				where += "（" + fname + "）"
			}
			for _, b := range strings.Split(n.Arg, "EventEnd") {
				if no, ok := data.ArgField(b, "EventNo"); ok && !strings.Contains(no, "-") {
					add(data.Atoi(no), where)
				}
				if s, ok := data.ArgField(b, "EndSetFlg"); ok {
					for _, f := range strings.Split(s, ",") {
						add(data.Atoi(f), where)
					}
				}
			}
		}
	}
	w.qhints = map[int]string{}
	for id, l := range lists {
		w.qhints[id] = strings.Join(l, "、")
	}
	return w.qhints
}
