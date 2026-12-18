package world

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"

	"sa/server/internal/data"
	"sa/server/internal/store"
)

// psdeal_test.go：单机自加 NPC「先预览、再确认」的总测试（psconfirm.go）。
//
// TestPSDealExplorer 把每位单机 NPC（与随身的宠物经济、声望↔点券）的文字选单逐项点一遍（每一步都用一个全新的富有角色重走）：
//   - 点了之后什么都没出、只是换选单：不能少任何东西（石币、点券、精华、声望、PK 荣誉、庄园声望、宠物、道具）——
//     会消耗东西却没登记预览的操作，这里就会失败（例外只有派工单定的小额石币日常操作，见 psDealExempt）；
//   - 出了预览确认窗：预览本身不扣东西；按「取消」什么都没扣、回到上一层选单；
//     另开一个角色重走一次按「确定」：扣的与得到的和预览写的一样。
// 要交宠物而符合的有好几只时会先出挑祭品选单，这里选第一个再看预览。

// psDealExempt 是会花小额石币、但照派工单不加确认的选项（价钱写在选单那一行）：seq|回传的数据（原版道具店样式回传「第几项|个数」）。
var psDealExempt = map[string]string{
	fmt.Sprintf("%d|1|1", psSeqEraFusion2): "T35 喂融合蛋 5000 石",
	fmt.Sprintf("%d|1|2", psSeqEraFusion2): "T35 喂融合蛋 5000 石",
	fmt.Sprintf("%d|1|3", psSeqEraFusion2): "T35 喂融合蛋 5000 石",
	fmt.Sprintf("%d|1|4", psSeqEraFusion2): "T35 喂融合蛋 5000 石",
}

type psExStep struct {
	button int
	data   string
}

type psExRoot struct {
	name string
	npc  *entity // nil 表示随身窗口
	open func(w *World, p *entity)
}

// psSnap 是一个角色身上所有「会被花掉」的东西。
type psSnap struct {
	gold, v, e, fame, honor, rep int
	pets                         [PetSlots]*Pet
	petSig                       [PetSlots]string
	pool                         int
	items                        map[int]int
}

func psTakeSnap(w *World, p *entity) psSnap {
	s := psSnap{gold: p.char.Gold, v: w.getVouchers(p), e: w.loadPetEco(p).GeneEssence, fame: p.char.Fame / 100,
		honor: w.loadPKRecord(p).Honor, rep: w.loadManorState(p).Rep, pool: w.poolPetCount(p), items: map[int]int{}}
	for i, pt := range p.pets.Pets {
		s.pets[i] = pt
		if pt != nil {
			s.petSig[i] = fmt.Sprintf("%d|%d|%v|%v", pt.Level, pt.Trans, pt.Alloc, pt.Skills)
		}
	}
	for _, it := range p.inv {
		if it != nil {
			s.items[it.ID]++
		}
	}
	return s
}

// psLost 列出 after 比 before 少掉的东西（空的表示什么都没少）。
func psLost(before, after psSnap) []string {
	var out []string
	chk := func(name string, b, a int) {
		if a < b {
			out = append(out, fmt.Sprintf("%s %d→%d", name, b, a))
		}
	}
	chk("石币", before.gold, after.gold)
	chk("点券", before.v, after.v)
	chk("精华", before.e, after.e)
	chk("声望", before.fame, after.fame)
	chk("PK荣誉", before.honor, after.honor)
	chk("庄园声望", before.rep, after.rep)
	chk("寄放栏宠物", before.pool, after.pool)
	for i := range before.pets {
		if before.pets[i] == nil {
			continue
		}
		if after.pets[i] != before.pets[i] {
			out = append(out, fmt.Sprintf("第%d格宠物「%s」不见了", i+1, before.pets[i].displayName()))
		} else if after.petSig[i] != before.petSig[i] {
			out = append(out, fmt.Sprintf("第%d格宠物「%s」被改了 %s→%s", i+1, before.pets[i].displayName(), before.petSig[i], after.petSig[i]))
		}
	}
	for id, n := range before.items {
		if after.items[id] < n {
			out = append(out, fmt.Sprintf("道具%d %d→%d", id, n, after.items[id]))
		}
	}
	return out
}

// psRichSetup 把角色配成「什么都买得起、各种祭品都有」：5 转 Lv140、8.0 通关、石币 / 点券 / 精华 / 声望 / 荣誉 / 庄园声望充足，
// 宠物栏：#1 出战宠（扬奇洛斯 Lv125）、#2 1转140 左迪洛斯（骑乘证）、#3 1转140 2D 利则诺顿（帖伊诺斯）、#4 自己养的 Lv125 利则诺顿（回收）、#5 空着；
// 寄放栏 1 只；身上穿着、背包里各有一件新手猛毒枪（精炼）。
// 2026-12-01 开放封顶在 3.0-4.0 以后：这个配法测的是各版本货架 / 祭品的全套逻辑，所以先放开封顶（legacyEraRules）再配成 8.0 通关；
// 要在封顶下测的（eracap_test.go）用 psRichSetupCapped，纪元不动。
func psRichSetup(t testing.TB, w *World, p *entity) {
	t.Helper()
	legacyEraRules(t)
	w.setEra(p, EraCleared)
	psRichSetupCapped(t, w, p)
}

// psRichSetupCapped 同 psRichSetup，但不碰封顶、不设纪元（纪元是多少就是多少）。
func psRichSetupCapped(t testing.TB, w *World, p *entity) {
	t.Helper()
	p.char.Level, p.char.Trans = 140, 5
	p.char.Gold = 5_000_000
	p.char.Fame = 100_000 * 100
	w.addVouchers(p, 100_000-w.getVouchers(p))
	mk := func(eid, lv, trans int) *Pet {
		pt := w.createAuthenticPet(eid, p.char.ID, false)
		if pt == nil {
			t.Fatalf("没有敌人编号 %d", eid)
		}
		for pt.Level < lv {
			pt.Level++
			w.petLevelUp(pt)
		}
		pt.GetLevel, pt.Trans = 1, trans
		pt.HP = w.petMaxHP(pt)
		return pt
	}
	p.pets.Pets = [PetSlots]*Pet{mk(55, 125, 0), mk(351, 140, 1), mk(2689, 140, 1), mk(54, 125, 0), nil}
	p.pets.Battle, p.pets.Ride, p.pets.Standby = 0, -1, 0
	p.pets.Licence = [3]uint32{}
	setPoolPets(w, p, []*Pet{mk(54, 90, 0)})
	d := w.loadPetEco(p)
	d.GeneEssence = 100_000
	// 标价是估值的 10 倍、刚上架：模拟买家照标价买走的机率最低（8%），已经有人还价
	w.savePetEco(p, d)
	w.savePKRecord(p, pkRecord{Honor: 5000})
	st := w.loadManorState(p)
	curWeek := manorWeekID(w.now())
	for i := 0; i < 4; i++ {
		st.Manors[i].Owned = true
		st.Manors[i].SafeUntilWeek = curWeek + 2
	}
	st.PendingVouchers = 800
	st.PendingEssence = 800
	st.Rep = 5000
	w.saveManorState(p, st)
	if def := w.game.Items[29901]; def != nil {
		p.inv[0] = w.newItem(def)
		p.inv[data.EquipSlots] = w.newItem(def)
	}
	w.petsChanged(p)
	w.itemsChanged(p)
}

func psExploreRoots(w *World) []psExRoot {
	var roots []psExRoot
	seen := map[string]bool{}
	w.Do(func() {
		var fls []int
		for fl := range w.floors {
			fls = append(fls, fl)
		}
		sort.Ints(fls)
		for _, fl := range fls {
			var ids []int
			for id := range w.floors[fl] {
				ids = append(ids, id)
			}
			sort.Ints(ids)
			for _, id := range ids {
				o := w.floors[fl][id]
				if o.npc == nil || !strings.HasPrefix(o.npc.Function, "PS") || seen[o.npc.Function] {
					continue
				}
				seen[o.npc.Function] = true
				n := o
				roots = append(roots, psExRoot{name: n.npc.Name + "(" + n.npc.Function + ")", npc: n, open: func(w *World, p *entity) { w.psTalk(p, n) }})
			}
		}
	})
	roots = append(roots,
		psExRoot{name: "宠物经济中心(/ps_petbox)", open: func(w *World, p *entity) { w.openPetEcoHub(p) }},
		psExRoot{name: "声望↔点券(/fameex)", open: func(w *World, p *entity) { w.openFameVoucherExchange(p, nil) }},
		psExRoot{name: "拍卖行(/ps_auction)", open: func(w *World, p *entity) { w.openAuction(p) }},
	)
	return roots
}

type psExplorer struct {
	t     *testing.T
	w     *World
	db    store.Store
	count int
}

// fresh 开一个全新的富有角色，走到 root 打开它，再照 path 一步步回传；回传最后的角色 id（走不到就回 0）。
func (ex *psExplorer) fresh(root psExRoot, path []psExStep) int {
	ex.count++
	c, _ := enterPlayer(ex.t, ex.w, ex.db, fmt.Sprintf("psx%d", ex.count), 100000, 140)
	id := int(c.ID)
	ok := true
	ex.w.Do(func() {
		p := ex.w.players[id]
		psRichSetup(ex.t, ex.w, p)
		if tera := ex.w.createAuthenticPet(353, p.char.ID, false); tera != nil && root.npc != nil && root.npc.npc.Function == "PSPetTrain" { // 走培育大师时第 5 格放帖拉所伊朵：只有它能学限定 T 技，限定技才走得到
			p.pets.Pets[4] = tera
			ex.w.petsChanged(p)
		}
		if root.npc != nil {
			ex.w.placeOnFloor(p, root.npc.floor, root.npc.x, root.npc.y+1, 0)
		}
		root.open(ex.w, p)
		ok = p.window != nil
	})
	for _, st := range path {
		if !ok {
			return 0
		}
		ex.reply(id, st)
		ex.w.Do(func() { ok = ex.w.players[id].window != nil && ex.w.players[id].fight == nil })
	}
	if !ok {
		return 0
	}
	return id
}

func (ex *psExplorer) reply(id int, st psExStep) {
	var npc, seq int
	ex.w.Do(func() {
		if win := ex.w.players[id].window; win != nil {
			npc, seq = win.npc, win.seq
		}
	})
	ex.w.NpcWindowReply(id, npc, seq, st.button, st.data)
}

func (ex *psExplorer) window(id int) *npcWindow {
	var win *npcWindow
	ex.w.Do(func() {
		if p := ex.w.players[id]; p != nil && p.window != nil {
			c := *p.window
			win = &c
		}
	})
	return win
}

func (ex *psExplorer) snap(id int) psSnap {
	var s psSnap
	ex.w.Do(func() { s = psTakeSnap(ex.w, ex.w.players[id]) })
	return s
}

// psIsMenu 是可以逐项点的选单：原版文字选单，以及原版道具店样式的清单（kind "shop"）。
func psIsMenu(win *npcWindow) bool {
	return win != nil && (win.kind == "select" || win.kind == "shop" && len(win.shop) > 0)
}

// psWinKey 一份选单的「长相」（走过的不再走第二遍）：文字选单用文字，原版道具店样式用每一行的名称、锁、做法。
func psWinKey(win *npcWindow) string {
	if win.kind != "shop" {
		return win.text
	}
	var sb strings.Builder
	for _, r := range win.shop {
		fmt.Fprintf(&sb, "%s|%v|%s;", r.name, r.sealed, r.act)
	}
	return sb.String()
}

// psMenuCount 选单有几项可点。
func psMenuCount(win *npcWindow) int {
	if win.kind == "shop" {
		return len(win.shop)
	}
	return psSelectCount(win.text)
}

// psMenuActs 一份选单所有能点的：文字选单每一项；
// 原版道具店样式：每个没锁住的兑换 / 进下一层的行（回传「第几项|1」）——买道具的行（act 空）有自己的个数窗与确认，由 psplain_test 管，不在这里点。
func psMenuActs(win *npcWindow) []psExStep {
	var acts []psExStep
	if win.kind == "shop" {
		for i, r := range win.shop {
			if r.act != "" && !r.sealed {
				acts = append(acts, psExStep{0, itoa(i+1) + "|1"})
			}
		}
		return acts
	}
	for i := 1; i <= psMenuCount(win); i++ {
		acts = append(acts, psExStep{0, itoa(i)})
	}
	return acts
}

// psMenuTitle 选单的标题（报错用）。
func psMenuTitle(win *npcWindow) string {
	if win.kind == "shop" {
		return fmt.Sprintf("道具店样式窗口 %d", win.seq)
	}
	return strings.SplitN(win.text+"\n\n", "\n", 3)[1]
}

func psSelectCount(text string) int {
	lines := strings.Split(text, "\n")
	if len(lines) < 2 {
		return 0
	}
	start := data.Atoi(strings.TrimSpace(lines[0]))
	return max(0, len(lines)-1-start)
}

func TestPSDealExplorer(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	ex := &psExplorer{t: t, w: w, db: db}
	type node struct {
		root psExRoot
		path []psExStep
	}
	var queue []node
	for _, r := range psExploreRoots(w) {
		queue = append(queue, node{root: r})
	}
	visited := map[string]bool{}
	deals := map[string]string{} // 操作代号 → 第一次在哪里找到
	for len(queue) > 0 && ex.count < 5000 {
		nd := queue[0]
		queue = queue[1:]
		id := ex.fresh(nd.root, nd.path)
		if id == 0 {
			continue
		}
		win := ex.window(id)
		if !psIsMenu(win) {
			continue
		}
		key := fmt.Sprintf("%s|%d|%s", nd.root.name, win.seq, psWinKey(win))
		if visited[key] {
			continue
		}
		visited[key] = true
		acts := psMenuActs(win)
		if win.buttons&BtnNext != 0 {
			acts = append(acts, psExStep{BtnNext, ""})
		}
		for _, act := range acts {
			where := fmt.Sprintf("%s → %v → 选单%d「%s」第 %s 项(按钮%d)", nd.root.name, nd.path, win.seq, psMenuTitle(win), act.data, act.button)
			path := append(append([]psExStep(nil), nd.path...), act)
			id := ex.fresh(nd.root, nd.path)
			if id == 0 {
				continue
			}
			before := ex.snap(id)
			ex.reply(id, act)
			var fight bool
			w.Do(func() { fight = w.players[id].fight != nil })
			if fight {
				continue
			}
			after := ex.snap(id)
			got := ex.window(id)
			if got != nil && (got.seq == psSeqDealPick || got.seq == psSeqConfirmDeal) {
				ex.checkDeal(nd.root, nd.path, act, win, where, deals)
				continue
			}
			if lost := psLost(before, after); len(lost) > 0 {
				if why, ok := psDealExempt[fmt.Sprintf("%d|%s", win.seq, act.data)]; ok && act.button == 0 {
					t.Logf("例外（不加确认）：%s：%s，少了 %v", where, why, lost)
				} else {
					t.Errorf("没有预览确认就扣了东西：%s：%v", where, lost)
				}
			}
			if psIsMenu(got) {
				queue = append(queue, node{root: nd.root, path: path})
			}
		}
	}
	keys := make([]string, 0, len(deals))
	for k := range deals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t.Logf("登记过预览的操作 %-20s 首见于 %s", k, deals[k])
	}
	t.Logf("共走了 %d 个角色、%d 份选单、找到 %d 种要确认的操作", ex.count, len(visited), len(deals))
	// 盘点 C 清单里在选单上走得到的几项一定要找到（换了选单结构也不能漏）
	for _, must := range []string{"ridecert", "awakenMech", "reroll", "recycle", "pktitle", "pkegg",
		"resetstats", "refine", "fame2voucher", "voucher2fame", "tableA_pet", "essenceMM", "learnskill", "fusion",
		"petegg"} { // 2026-11-27：年兽 / 四圣兽 / 魔兽改卖蛋；2026-12-02：庄园科技升级取消改为占领即生效光环
		if _, ok := deals[must]; !ok {
			t.Errorf("总测试没有走到要确认的操作 %q", must)
		}
	}
	// 渔村收购行整个删掉（2026-11-27）：卖宠物、卖装备的操作不该再走得到
	for _, gone := range []string{"sellpet", "sellitem", "consign", "consign_accept", "ranch"} { // 寄售、牧场也删了
		if where, ok := deals[gone]; ok {
			t.Errorf("渔村收购行已删，不该还走得到 %q：%s", gone, where)
		}
	}
}

// checkDeal 走到预览：预览本身不扣东西；「取消」不扣、回到上一层；另开角色按「确定」，扣的、得到的与预览一致。
func (ex *psExplorer) checkDeal(root psExRoot, path []psExStep, act psExStep, from *npcWindow, where string, deals map[string]string) {
	t, w := ex.t, ex.w
	var from2 *npcWindow // 这个角色选那一项之前的窗口（每个角色的宠物成长、行情是随机的，文字要拿同一个角色的比）
	// reach 另开角色重走到预览（模拟买家已暂停，重走是确定的；挑祭品等走不到时最多再走 6 次）。
	reach := func() (int, psSnap, *psDeal, string) {
		for range 6 {
			id := ex.fresh(root, path)
			if id == 0 {
				continue
			}
			before := ex.snap(id)
			from2 = ex.window(id)
			ex.reply(id, act)
			for range 4 { // 挑祭品：选第一个
				win := ex.window(id)
				if win == nil || win.seq != psSeqDealPick {
					break
				}
				if win.kind == "shop" { // 原版道具店样式的「你的宠物」清单：不合格的灰掉；能选的至少两只才该叫玩家挑
					first, okRows := 0, 0
					for i, r := range win.shop {
						if !r.sealed {
							okRows++
							if first == 0 {
								first = i + 1
							}
						}
					}
					if okRows < 2 {
						t.Errorf("只有一只符合时不该叫玩家挑：%s", where)
					}
					ex.reply(id, psExStep{0, itoa(first) + "|1"})
					continue
				}
				if psMenuCount(win) < 2 {
					t.Errorf("只有一只符合时不该叫玩家挑：%s", where)
				}
				for _, ln := range strings.Split(win.text, "\n")[1:] {
					if win.kind == "select" && psMenuWidth(ln) > 17 {
						t.Errorf("挑祭品选单一行超过 17 全角字：%q", ln)
					}
				}
				ex.reply(id, psExStep{0, "1"})
			}
			var d *psDeal
			var text string
			w.Do(func() {
				if pd := w.players[id].psPending; pd != nil {
					d, text = pd.deal, pd.text
				}
			})
			if d != nil {
				return id, before, d, text
			}
		}
		t.Errorf("重走 6 次都走不到预览确认窗：%s", where)
		return 0, psSnap{}, nil, ""
	}

	id, before, d, text := reach()
	if d == nil {
		return
	}
	if _, ok := deals[d.Key]; !ok {
		deals[d.Key] = where
		t.Logf("预览 %s（%s）：\n%s", d.Key, where, text)
	}
	// 预览守显示上限：每页 ≤ 8 行、每行 ≤ 40 半角字
	w.Do(func() {
		for _, pg := range w.players[id].psPending.pages {
			lines := strings.Split(pg, "\n")
			if len(lines) > psDealPageLines {
				t.Errorf("预览一页超过 %d 行：%s\n%s", psDealPageLines, where, pg)
			}
			for _, ln := range lines {
				if gbkLen(ln) > psDealLineBytes {
					t.Errorf("预览一行超过 %d 半角字：%q", psDealLineBytes, ln)
				}
			}
		}
	})
	if !strings.Contains(text, "确定吗") {
		t.Errorf("预览最后要问确定吗：%s", text)
	}
	// 原版道具店样式的确认窗：第一句「确定要……吗？」、每行 ≤ 48 半角字、写了交出 / 得到 / 能不能撤回
	if fw := ex.window(id); fw != nil && fw.kind == "shop" && fw.seq == psSeqConfirmDeal {
		var ask string
		w.Do(func() { ask = w.psAskText(w.players[id], d) })
		if lines := strings.Split(ask, "\n"); !strings.HasPrefix(lines[0], "确定要") || !strings.HasSuffix(lines[0], "吗？") {
			t.Errorf("确认窗第一句要是「确定要……吗？」：%q", lines[0])
		}
		for _, ln := range strings.Split(ask, "\n") {
			if gbkLen(ln) > psAskLineBytes {
				t.Errorf("确认窗一行超过 %d 半角字：%q", psAskLineBytes, ln)
			}
		}
		if !strings.Contains(ask, "撤回") && d.AskLines == nil { // 不花东西的开战确认（PK 切磋、试炼塔）自己写后面几句，不谈撤回
			t.Errorf("确认窗要写能不能撤回：%q", ask)
		}
		if (len(d.Get) > 0 || len(d.GetPets) > 0 || d.GetV+d.GetE+d.GetFame+d.GetGold > 0) && !strings.Contains(ask, "得到") {
			t.Errorf("确认窗要写得到什么：%q", ask)
		}
		if (d.Pay.Voucher > 0 || d.Pay.Essence > 0) && !d.NoFee && !strings.Contains(ask, "手续费") {
			t.Errorf("确认窗要写另收的手续费：%q", ask)
		}
	}
	if lost := psLost(before, ex.snap(id)); len(lost) > 0 {
		t.Errorf("只是预览就扣了东西：%s：%v", where, lost)
	}
	// 取消：不扣、回到上一层（选那一项之前的窗口）
	for range 4 {
		win := ex.window(id)
		if win == nil || win.seq != psSeqConfirmDeal {
			break
		}
		if win.kind == "shop" {
			ex.reply(id, psExStep{0, "0"})
			continue
		}
		ex.reply(id, psExStep{BtnNo, ""})
	}
	if lost := psLost(before, ex.snap(id)); len(lost) > 0 {
		t.Errorf("预览按取消却扣了东西：%s：%v", where, lost)
	}
	if back := ex.window(id); back == nil || back.seq != from.seq || back.text != from2.text || back.npc != from2.npc || psWinKey(back) != psWinKey(from2) {
		t.Errorf("预览按取消应回到上一层选单（%d）：%s，实际 %+v", from.seq, where, back)
	}

	// 确定：扣的、得到的与预览一致
	id, before, d, _ = reach()
	if d == nil {
		return
	}
	var petsBefore [PetSlots]*Pet
	var lvBefore [PetSlots]int
	w.Do(func() {
		for i, pt := range w.players[id].pets.Pets {
			petsBefore[i] = pt
			if pt != nil {
				lvBefore[i] = pt.Level
			}
		}
	})
	for range 6 {
		win := ex.window(id)
		if win == nil || win.seq != psSeqConfirmDeal {
			break
		}
		if win.kind == "shop" {
			ex.reply(id, psExStep{0, "1"})
			continue
		}
		btn := BtnYes
		if win.buttons&BtnNext != 0 {
			btn = BtnNext
		}
		ex.reply(id, psExStep{btn, ""})
	}
	after := ex.snap(id)
	fee := d.fee()
	want := map[string][2]int{
		"点券":   {before.v - d.Pay.Voucher + d.GetV, after.v},
		"精华":   {before.e - d.Pay.Essence + d.GetE, after.e},
		"石币":   {before.gold - d.Pay.Gold - fee + d.GetGold, after.gold},
		"声望":   {before.fame - d.Pay.Fame + d.GetFame, after.fame},
		"PK荣誉": {before.honor - d.Honor, after.honor},
		"庄园声望": {before.rep - d.Rep, after.rep},
	}
	for name, v := range want {
		if v[0] != v[1] {
			t.Errorf("确定成交后%s和预览不符：%s：应为 %d，实际 %d", name, where, v[0], v[1])
		}
	}
	w.Do(func() {
		p := w.players[id]
		for _, sl := range d.Pets {
			old := petsBefore[sl]
			switch {
			case d.PetVerb == "回炉":
				if p.pets.Pets[sl] != old || old.Level != 1 || old.Trans != 0 {
					t.Errorf("回炉后第 %d 格应变回 0转 Lv1：%s", sl+1, where)
				}
			case slices.Contains(p.pets.Pets[:], old):
				t.Errorf("确定成交后第 %d 格的「%s」应已交出：%s", sl+1, old.displayName(), where)
			}
		}
		// 预览没列的宠物不能少（出战宠、骑宠更不能被当祭品）
		for i, old := range petsBefore {
			if old == nil || slices.Contains(d.Pets, i) {
				continue
			}
			if !slices.Contains(p.pets.Pets[:], old) {
				t.Errorf("预览没写的第 %d 格宠物「%s」不见了：%s", i+1, old.displayName(), where)
			}
		}
	})
}

// 挑祭品：多只符合时让玩家挑；出战、骑乘中的不在候选里；只剩出战（或骑乘）那只时拒绝并说明。
func TestPSDealSacrificePick(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := enterPlayer(t, w, db, "sacpick", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p)
		zd := func() *Pet {
			pt := w.createAuthenticPet(351, p.char.ID, false)
			pt.Level, pt.Trans, pt.GetLevel = 140, 1, 1
			return pt
		}
		a, b, cc := zd(), zd(), zd()
		p.pets.Pets = [PetSlots]*Pet{a, b, cc, nil, nil}
		p.pets.Battle, p.pets.Ride = 0, 1 // 第 1 只出战、第 2 只骑乘：只剩第 3 只能交
		r := psAllRideCertsV2[0]          // 左迪洛斯证
		w.psOffer(p, func(picks []int) psDealPlan { return w.planRideCert(p, r, picks) })
		if pv := psTestPreview(p); !strings.Contains(pv, "#3") || strings.Contains(pv, "#1") || strings.Contains(pv, "#2") {
			t.Fatalf("出战、骑乘的不在候选里，只有一只能交时直接预览那一只：%q（窗口 %+v）", pv, p.window)
		}
		psTestAnswer(t, w, p, BtnNo)

		// 两只能交：先挑
		p.pets.Ride = -1
		w.psOffer(p, func(picks []int) psDealPlan { return w.planRideCert(p, r, picks) })
		if p.window == nil || p.window.seq != psSeqDealPick || strings.Contains(p.window.text, "#1 ") || !strings.Contains(p.window.text, "#2 ") || !strings.Contains(p.window.text, "#3 ") {
			t.Fatalf("两只能交时应先让玩家挑（不含出战的 #1）：%+v", p.window)
		}
		psTestPick(t, w, p, 2) // 挑 #3
		if pv := psTestPreview(p); !strings.Contains(pv, "交出：#3") {
			t.Fatalf("挑了 #3 预览就要写 #3：%q", pv)
		}
		psTestAnswer(t, w, p, BtnYes)
		if p.pets.Pets[2] != nil || p.pets.Pets[0] != a || p.pets.Pets[1] != b || p.pets.Licence[0]&(1<<r.Bit) == 0 {
			t.Fatalf("应只交出挑的 #3 并学会骑乘证：%v", p.pets.Pets)
		}

		// 只剩出战那只：拒绝并说明
		p.pets.Licence[0] = 0
		p.pets.Pets = [PetSlots]*Pet{a, nil, nil, nil, nil}
		p.pets.Battle, p.pets.Ride = 0, -1
		cl.take()
		w.psOffer(p, func(picks []int) psDealPlan { return w.planRideCert(p, r, picks) })
		if p.psPending != nil || p.pets.Pets[0] != a {
			t.Fatal("只有出战宠符合时不该进预览，更不能交出")
		}
		said := false
		for _, m := range cl.take() {
			if s := fmt.Sprintf("%+v", m); strings.Contains(s, "出战") && strings.Contains(s, "先换下来") {
				said = true
			}
		}
		if !said {
			t.Error("只剩出战宠符合时要告诉玩家「正在出战 / 骑乘，先换下来」")
		}

		// 悬赏、帖伊诺斯也一样不挑出战宠
		p.pets.Pets = [PetSlots]*Pet{w.createAuthenticPet(2689, p.char.ID, false), nil, nil, nil, nil}
		p.pets.Pets[0].Level, p.pets.Pets[0].Trans = 140, 1
		p.pets.Battle = 0
		if r := w.planMechDragon(p, nil); r.Fail == nil {
			t.Fatal("出战中的 2D 人龙不应被当成帖伊诺斯的祭品")
		}
	})
}

// 预览与成交是同一份计算：预览之后、按确定之前钱变了，就不照旧的成交，改给新的预览。
func TestPSDealRecheckOnConfirm(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "recheck", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p)
		w.psResetCharStats(p)
		first := psTestPreview(p)
		p.char.Vital += 7 // 中途加了点：返还的潜能点变了
		psTestAnswer(t, w, p, BtnYes)
		if p.char.Vital == 0 {
			t.Fatal("内容变了不该照旧的预览成交")
		}
		if second := psTestPreview(p); second == "" || second == first {
			t.Fatalf("内容变了应给新的预览：%q", second)
		}
		psTestAnswer(t, w, p, BtnYes)
		if p.char.Vital != 0 {
			t.Fatal("看过新预览按确定应成交")
		}
	})
}

// TestHallNPCWindowsAllShopStyle 24H 大厅里所有单机自加 NPC（含各位任务行商，以及随身的精华回收所、声望↔点券、拍卖行）的每一层窗口
// 都只能是原版道具店样式的清单（kind "shop"，含挑宠物清单、确认窗、说明窗）：不准再送文字选单（select）、
// 已经删掉的表格窗（pstable）、交易预览窗（psdeal）、图形清单（pslist）或其他样式。
// 以后新增 NPC、新增子选单忘了用这种样式，这里就会失败。PK 场的 NPC 不在这里；原版 NPC 更不在。
func TestHallNPCWindowsAllShopStyle(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	ex := &psExplorer{t: t, w: w, db: db}
	hall := map[string]bool{}
	for _, d := range psHallNPCs() {
		hall[d.fn] = true
	}
	for _, qm := range psQuestMerchants {
		hall[qm.FnName] = true
	}
	type node struct {
		root psExRoot
		path []psExStep
	}
	var queue []node
	roots := 0
	for _, r := range psExploreRoots(w) {
		if r.npc == nil || hall[r.npc.npc.Function] {
			queue = append(queue, node{root: r})
			roots++
		}
	}
	// 大厅 11 位（含 5.0 以后才出现的铁匠）+ 7 位任务行商 + 随身的精华回收所、声望↔点券、拍卖行
	if want := len(psHallNPCs()) + len(psQuestMerchants) + 3; roots != want {
		t.Fatalf("应从 %d 个入口走起（大厅 NPC、任务行商、三个随身窗口），实际 %d 个", want, roots)
	}
	// 2026-11-28：psPlainShops 里登记的清单（买一件道具的窗口：任务行商、初级军需官、素材行商的清单、任务神装）是原版道具店窗口（kind="shop"），别的 NPC 不准用
	okKind := func(root psExRoot, win *npcWindow) bool {
		if win.kind == "shop" {
			if win.seq == psSeqDealPick || win.seq == psSeqConfirmDeal || win.seq == psSeqPlainNote { // 挑宠物清单、确认窗、说明窗（psplainask.go）
				return true
			}
			if fn, ok := pswin2Seqs[win.seq]; ok { // 第二批（pswin2_*.go）：培育大师、回收所、专柜、PK 场、试炼塔、铁匠，只准各自的 NPC 用
				return root.npc == nil && fn == "PSPetEco" || root.npc != nil && root.npc.npc.Function == fn
			}
			pc, ok := psPlainShops[win.seq]
			return ok && (root.npc != nil || win.seq == psSeqFameEx || win.seq == psSeqAuction) && (pc.only == nil || root.npc == nil || pc.only(root.npc)) // 随身的声望↔点券没有 NPC
		}
		return false // 表格窗（pstable）、交易预览窗（psdeal）已经整套删掉，不准再出现
	}
	visited := map[string]bool{}
	tables, windows := 0, 0
	for len(queue) > 0 && ex.count < 5000 {
		nd := queue[0]
		queue = queue[1:]
		id := ex.fresh(nd.root, nd.path)
		if id == 0 {
			continue
		}
		win := ex.window(id)
		if win == nil {
			continue
		}
		if !okKind(nd.root, win) {
			t.Errorf("%s → %v：窗口不是原版道具店样式：kind=%q seq=%d：%q", nd.root.name, nd.path, win.kind, win.seq, win.text)
		}
		if !psIsMenu(win) {
			continue
		}
		key := fmt.Sprintf("%s|%d|%s", nd.root.name, win.seq, psWinKey(win))
		if visited[key] {
			continue
		}
		visited[key] = true
		for _, act := range psMenuActs(win) {
			path := append(append([]psExStep(nil), nd.path...), act)
			id2 := ex.fresh(nd.root, nd.path)
			if id2 == 0 {
				continue
			}
			ex.reply(id2, act)
			got := ex.window(id2)
			if got == nil {
				continue
			}
			windows++
			if !okKind(nd.root, got) {
				t.Errorf("%s → %v 之后出现了原版道具店样式以外的窗口：kind=%q seq=%d：%q", nd.root.name, path, got.kind, got.seq, got.text)
			}
			if psIsMenu(got) {
				tables++
				queue = append(queue, node{root: nd.root, path: path})
			}
		}
	}
	t.Logf("共走了 %d 个入口、%d 张不同的清单、%d 次回传（%d 次出清单）", roots, len(visited), windows, tables)
	if len(visited) < 30 {
		t.Errorf("走到的清单太少（%d 张），入口可能没打开", len(visited))
	}
}
