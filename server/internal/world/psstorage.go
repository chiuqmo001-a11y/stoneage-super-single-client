package world

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 随身寄放与银行（ESC 系统菜单 → /storage）。原本整套都是纯文字选单，现在改用原版样式的窗口：
//   入口       NpcWindow kind "psstorage"：客户端 pswindow.ts 画成原版九宫格窗口，四栏各带按钮
//   道具寄放   原版寄放道具的店（npc_poolitemshop.c / login.cpp serverWindowType7）：ShopWindow mode "pool" / "draw"
//              回传照原版：寄放是"格位 + 1"，取回是"第几件"，"0" 回入口。寄放每件 50 石币、取回免费，最多 maxPoolItems（100）件
//   宠物寄放   原版宠物店（npc_petshop.c）：寄放用 petselect 窗口（serverWindowType2）选宠物 → "寄放[名字] 寄放价格"是 / 否
//              领回用 kind "pspetdraw"（和 petselect 同一个版面，列寄放中的宠物）→ "领回[名字]"是 / 否
//              寄放费照原版 50 + 人物等级 × 4。单机版宠物仓库只有这一个（随身 60 格宠仓已并进来，原版宠物店看到同一批），
//              能寄放 psPetPoolMax（60）只，见 petshop.go poolLimit；家族守护兽也能存（记号跟着走，见 stash.go）
//   两种寄放都是同账号各角色共用的一份（stash.go）：甲角色存的，乙角色能取
//   随身银行   kind "psbank"：现金 / 存款、金额输入、存入 / 领出；存款存在 KV ps_bank:<角色>，**不设上限**
//   家族银行   kind "psbank"（mode fmbank）：原版家族银行的个人帐户（fmc.Bank，同样不设上限），另可捐给家族共同帐户
// 每一种拒绝都在窗口里用红字说明原因，同时写进聊天栏。

const (
	psSeqStorageMain       = 9450 // 9451、9454 是旧版文字选单用过的编号，已不用，留空免得和别的窗口撞号
	psSeqStorageItemDep    = 9452
	psSeqStorageItemDraw   = 9453
	psSeqStoragePetDep     = 9455
	psSeqStoragePetDraw    = 9456
	psSeqStorageBank       = 9457
	psSeqStorageFamilyBank = 9458
	psSeqStoragePetDepAsk  = 9459
	psSeqStoragePetDrawAsk = 9460
	psSeqStorageNote       = 9461

	psStorageItemFee = 50 // 随身寄放道具每件的手续费（取回免费）

)

// psStorageNote 窗口按"确定"之后回到哪里（npcWindow.event）
const (
	psBackMain = iota
	psBackPetDep
	psBackPetDraw
)

// psStorageWin 送一个没有 NPC 的窗口（npc 0，回传走 handlePortableStorageReply）。
func (w *World) psStorageWin(p *entity, kind string, seq, btns int, text string) {
	p.window = &npcWindow{npc: 0, seq: seq, kind: kind, buttons: btns, text: text}
	p.client.Send(&proto.NpcWindow{ID: 0, Kind: kind, Buttons: btns, Seq: seq, Text: text})
}

// ---------------- 入口 ----------------

// psFamilyLine 是入口与家族银行窗口要显示的家族资料：有没有家族、家族名、共同帐户。
func (w *World) psFamilyLine(p *entity) (in bool, name string, fmGold int) {
	defer w.famLock()()
	if fm, _, _ := w.fmOf(p); fm != nil {
		return true, fm.Name, fm.Gold
	}
	return false, "", 0
}

// openPortableStorageMain 送入口窗口。文字每行一栏，栏位用 | 分开（pswindow.ts 的 parseHub）：
//
//	gold|身上石币|身上上限
//	item|已寄放|上限|每件手续费|背包可寄放件数|背包空格
//	pet|已寄放|上限|寄放费|身上宠物数|身上空栏
//	bank|随身银行存款
//	fmbank|有没有家族(0/1)|家族个人帐户|家族名
func (w *World) openPortableStorageMain(p *entity) {
	canPool := 0
	for slot := data.EquipSlots; slot < data.ItemSlots; slot++ {
		if it := p.inv[slot]; it != nil && w.poolable(w.game.Items[it.ID]) {
			canPool++
		}
	}
	pets := 0
	for _, pt := range p.pets.Pets {
		if pt != nil {
			pets++
		}
	}
	in, fmName, _ := w.psFamilyLine(p)
	text := strings.Join([]string{
		fmt.Sprintf("gold|%d|%d", p.char.Gold, maxGold(p.char.Trans)),
		fmt.Sprintf("item|%d|%d|%d|%d|%d", w.poolItemCount(p), maxPoolItems, psStorageItemFee, canPool, w.freeBagSlots(p)),
		fmt.Sprintf("pet|%d|%d|%d|%d|%d", w.poolPetCount(p), w.poolLimit(p), petPoolCost(p), pets, p.pets.freeCount()),
		fmt.Sprintf("bank|%d", w.getBankGold(p)),
		fmt.Sprintf("fmbank|%d|%d|%s", b2i(in), p.fmc.Bank, psField(fmName)),
	}, "\n")
	w.psStorageWin(p, "psstorage", psSeqStorageMain, BtnCancel, text)
}

// psField 去掉会弄乱栏位的字元（| 与换行）。
func psField(s string) string {
	return strings.NewReplacer("|", "／", "\n", " ").Replace(s)
}

// psStorageWarn 往聊天栏说一句「【随身寄放】…」的红字（拒绝的原因；聊天指令与窗口回传共用）。
func (w *World) psStorageWarn(p *entity, text string) {
	w.sysMsg(p, "【随身寄放】"+text, colorRed)
}

// psStorageNotice 是原版样式的提示窗口（"确定"后回到 back 指的那一层），同时写进聊天栏。
func (w *World) psStorageNotice(p *entity, back int, text string) {
	w.psStorageWarn(p, strings.TrimSpace(strings.ReplaceAll(text, "\n", "")))
	w.psStorageWin(p, "message", psSeqStorageNote, BtnOK, "\n\n"+text)
	p.menuPage = back // 回传时 p.window 已清掉，要回哪一层记在 menuPage（同一时间只会开一个窗口）
}

// ---------------- 道具：原版寄放道具的店 ----------------

// openStorageItemList 是 poolList 的随身版：draw=false 列背包（寄放），true 列寄放中的道具（取回）。
func (w *World) openStorageItemList(p *entity, draw bool) {
	pool := w.poolItems(p)
	m := &proto.ShopWindow{ID: 0, Seq: psSeqStorageItemDep, Mode: "pool", Title: "随身寄放",
		Main:  fmt.Sprintf("要寄放什么呢？每件%d石币（已存%d/%d）", psStorageItemFee, len(pool), maxPoolItems),
		Full:  fmt.Sprintf("寄放栏满了（%d/%d），请先取回一些。", len(pool), maxPoolItems),
		Realy: "真的要寄放这个吗？", Rest: max(0, maxPoolItems-len(pool)),
		MaxGold: maxGold(p.char.Trans), Fame: p.char.Fame / 100}
	if draw {
		m.Seq, m.Mode = psSeqStorageItemDraw, "draw"
		m.Main = fmt.Sprintf("要取回什么呢？取回免费（已存%d/%d）", len(pool), maxPoolItems)
		m.Full, m.Rest = "道具栏满了，请先空出位置再取回。", w.freeBagSlots(p)
		m.Realy = "真的要取回这个吗？"
		for i, it := range pool {
			def := w.game.Items[it.ID]
			if def == nil {
				continue
			}
			name := w.itemName(it)
			m.Items = append(m.Items, proto.ShopItem{Name: name, Level: def.Level, Price: def.Cost, Image: def.Image,
				Info: def.Memo, Slot: i + 1, Pile: it.count(), Fame: -1})
		}
	} else {
		for i := data.EquipSlots; i < data.ItemSlots; i++ {
			it := p.inv[i]
			if it == nil {
				continue
			}
			def := w.game.Items[it.ID]
			if def == nil {
				continue
			}
			info, ok := def.Memo, w.poolable(def)
			if !ok {
				info = "（任务、登出消失或不能邮寄的道具不能寄放）" + info
			}
			m.Items = append(m.Items, proto.ShopItem{Name: w.itemName(it), Level: def.Level, Price: psStorageItemFee, Image: def.Image,
				Info: info, Sealed: !ok, Slot: i + 1, Pile: it.count(), Fame: -1})
		}
	}
	if m.Items == nil {
		m.Items = []proto.ShopItem{}
	}
	p.window = &npcWindow{npc: 0, seq: m.Seq, kind: "shop"}
	p.client.Send(m)
}

// psStoragePoolItem 寄放背包第 slot 格（绝对格位）的道具；不行就回中文原因。
func (w *World) psStoragePoolItem(p *entity, slot int) string {
	if slot < data.EquipSlots || slot >= data.ItemSlots || p.inv[slot] == nil {
		return "那一格已经没有道具了。"
	}
	if n := w.poolItemCount(p); n >= maxPoolItems {
		return fmt.Sprintf("寄放栏已经满了（%d / %d 件）。", n, maxPoolItems)
	}
	def := w.game.Items[p.inv[slot].ID]
	if !w.poolable(def) {
		return "任务道具、登出消失或不能邮寄的道具不能寄放。"
	}
	if p.char.Gold < psStorageItemFee {
		return fmt.Sprintf("寄放一件要 %d 石币，你身上的石币不够。", psStorageItemFee)
	}
	it, full := w.stashDepositItem(p, slot, psStorageItemFee)
	if it == nil {
		if full {
			return fmt.Sprintf("寄放栏已经满了（%d / %d 件）。", maxPoolItems, maxPoolItems)
		}
		return "寄放没有成功，请稍后再试。"
	}
	w.itemsChanged(p)
	w.sysMsg(p, fmt.Sprintf("【随身寄放】寄放了「%s」（付 %d 石币，寄放栏 %d / %d）。", w.itemName(it), psStorageItemFee, w.poolItemCount(p), maxPoolItems), colorYellow)
	return ""
}

// psStorageDrawItem 取回寄放中的第 k 件（从 0 起）。
func (w *World) psStorageDrawItem(p *entity, k int) string {
	if k < 0 || k >= w.poolItemCount(p) {
		return "寄放栏里已经没有这件道具了。"
	}
	if w.freeBagSlots(p) <= 0 {
		return "道具栏已经满了，请先空出位置再取回。"
	}
	it := w.stashDrawItem(p, k)
	if it == nil {
		return "取回没有成功，请稍后再试。"
	}
	w.itemsChanged(p)
	w.sysMsg(p, fmt.Sprintf("【随身寄放】取回了「%s」（寄放栏剩 %d / %d）。", w.itemName(it), w.poolItemCount(p), maxPoolItems), colorYellow)
	return ""
}

// ---------------- 宠物：原版宠物店 ----------------

// openStoragePetDeposit 是原版的"请选择宠物"窗口（petselect）。
func (w *World) openStoragePetDeposit(p *entity) {
	w.psStorageWin(p, "petselect", psSeqStoragePetDep, BtnCancel, "")
}

// psPetDepositRefuse 检查第 i 格的宠物能不能寄放；能就回空字串。
func (w *World) psPetDepositRefuse(p *entity, i int) string {
	pet := w.petAt(p, i)
	switch {
	case pet == nil:
		return "那一格没有宠物。"
	case w.poolFree(p) < 0:
		return fmt.Sprintf("宠物寄放栏已经满了（%d / %d 只）。\n请先领回几只。", w.poolPetCount(p), w.poolLimit(p))
	case p.pets.Ride == i:
		return "骑乘中的宠物无法寄放喔！"
	case pet.Away:
		return "送信中的宠物无法寄放喔！"
	case p.char.Gold < petPoolCost(p):
		return fmt.Sprintf("钱不够喔！寄放一只要 %d 石币。", petPoolCost(p))
	}
	return ""
}

// openStoragePetDraw 是寄放中的宠物清单（kind "pspetdraw"）：第一行"上限"，之后每只一行"名字|等级|MaxHP|转生"。
func (w *World) openStoragePetDraw(p *entity) {
	lines := []string{strconv.Itoa(w.poolLimit(p))}
	for _, pt := range w.poolPets(p) {
		if pt == nil {
			lines = append(lines, "？|0|0|0")
			continue
		}
		lines = append(lines, fmt.Sprintf("%s|%d|%d|%d", psField(pt.displayName()), pt.Level, w.petMaxHP(pt), pt.Trans))
	}
	w.psStorageWin(p, "pspetdraw", psSeqStoragePetDraw, BtnCancel, strings.Join(lines, "\n"))
}

// psDoPetDeposit 把第 i 格的宠物寄放（要先用 psPetDepositRefuse 检查过）：随身寄放的宠物窗口与聊天指令 /petstore 共用，扣的钱、搬的法子一样。
func (w *World) psDoPetDeposit(p *entity, i int) {
	pet := p.pets.Pets[i]
	cost := petPoolCost(p)
	if !w.stashDepositPet(p, i, cost) {
		w.psStorageWarn(p, "寄放没有成功，请稍后再试。")
		return
	}
	w.petsChanged(p)
	w.itemsChanged(p)
	w.sysMsg(p, fmt.Sprintf("【随身寄放】寄放了「%s」（付 %d 石币，寄放栏 %d / %d）。", pet.displayName(), cost, w.poolPetCount(p), w.poolLimit(p)), colorYellow)
}

// psDoPetDraw 领回寄放栏第 idx 只（idx 要在范围内、宠物栏要有空格，调用的人先查）：随身寄放的领回窗口与聊天指令 /petfetch 共用。
func (w *World) psDoPetDraw(p *entity, idx int) {
	pet, othersGuard := w.stashDrawPet(p, idx)
	if othersGuard {
		w.psStorageWarn(p, "这只是其他角色的家族守护兽，只能由那个角色领回。")
		return
	}
	if pet == nil {
		w.psStorageWarn(p, "领回没有成功，请稍后再试。")
		return
	}
	w.petsChanged(p)
	w.sysMsg(p, fmt.Sprintf("【随身寄放】领回了「%s」（寄放栏剩 %d / %d）。", pet.displayName(), w.poolPetCount(p), w.poolLimit(p)), colorYellow)
}

// handlePetStoreCmd 是聊天指令 /petstore <宠物栏第几格>：把那一只宠物放进寄放栏，和 ESC 随身寄放的「宠物寄放」同一件事（同样的检查、同样收石币）。
// 给行动脚本用（喂满的玛蕾菲雅换下来）；单机版才有，战斗、交易中不处理。
func (w *World) handlePetStoreCmd(p *entity, args []string) {
	if !w.PrivateServer {
		return
	}
	if p.busy() {
		w.psStorageWarn(p, "战斗、交易中不能寄放宠物。")
		return
	}
	n, err := strconv.Atoi(strings.Join(args, ""))
	if err != nil || n < 1 || n > PetSlots {
		w.sysMsg(p, "用法：/petstore <宠物栏第几格，1~5>", colorYellow)
		return
	}
	if why := w.psPetDepositRefuse(p, n-1); why != "" {
		w.psStorageWarn(p, why)
		return
	}
	w.psDoPetDeposit(p, n-1)
}

// handlePetFetchCmd 是聊天指令 /petfetch <寄放序号，从 1 起>：领回寄放栏里的那一只，和 ESC 随身寄放的「领回宠物」同一件事（领回免费；宠物栏要有空格）。
// 序号从 /petpool 回的清单里来。失败就说一声，什么都不动。
func (w *World) handlePetFetchCmd(p *entity, args []string) {
	if !w.PrivateServer {
		return
	}
	if p.busy() {
		w.psStorageWarn(p, "战斗、交易中不能领回宠物。")
		return
	}
	n, err := strconv.Atoi(strings.Join(args, ""))
	switch {
	case err != nil:
		w.sysMsg(p, "用法：/petfetch <寄放栏第几只，从 1 起>", colorYellow)
	case n < 1 || n > w.poolPetCount(p):
		w.psStorageWarn(p, "寄放栏里没有那一只。")
	case p.pets.free() < 0:
		w.psStorageWarn(p, "身上宠物栏满了，请先空出一格。")
	default:
		w.psDoPetDraw(p, n-1)
	}
}

// handlePetPoolCmd 是聊天指令 /petpool [名字关键字]：把寄放栏里的宠物（写了关键字就只列名字含关键字的）列给客户端（PetPool，行动脚本读）。
// 每行「序号|名字|等级|体|腕|耐|敏|自订的名字|等级上限」，序号是寄放栏里第几只（从 1 起，/petfetch 用），名字是原名（改过名的也是原名），后面四项是成长率，再后面是玩家改的名字（没改过是空的），
// 最后是等级上限（玛蕾菲雅「恢复记忆」的进度；0 = 不限）。
func (w *World) handlePetPoolCmd(p *entity, args []string) {
	if !w.PrivateServer {
		return
	}
	kw := strings.Join(args, "")
	rows := []string{}
	for i, pt := range w.poolPets(p) {
		if pt == nil || kw != "" && !strings.Contains(pt.Name, kw) && !strings.Contains(pt.displayName(), kw) {
			continue
		}
		rows = append(rows, fmt.Sprintf("%d|%s|%d|%d|%d|%d|%d|%s|%d", i+1, pt.Name, pt.Level, pt.Alloc[0], pt.Alloc[1], pt.Alloc[2], pt.Alloc[3], pt.FreeName, pt.LimitLevel))
	}
	p.client.Send(&proto.PetPool{Rows: rows})
}

// handleItemStoreCmd 是聊天指令 /itemstore <道具名>：把背包里所有同名的道具放进寄放（每件收寄放费，同 ESC 随身寄放的道具寄放，psStoragePoolItem），
// 放不进（寄放栏满、石币不够）就停在那一件、说原因。给行动脚本用（暂时用不上的灵石先收起来）。
func (w *World) handleItemStoreCmd(p *entity, args []string) {
	if !w.PrivateServer {
		return
	}
	name := strings.Join(args, "")
	if p.busy() || name == "" {
		return
	}
	for i := data.EquipSlots; i < data.ItemSlots; i++ {
		it := p.inv[i]
		if it == nil || !sameItemName(w.itemName(it), name) {
			continue
		}
		if why := w.psStoragePoolItem(p, i); why != "" {
			w.psStorageWarn(p, why)
			return
		}
	}
}

// handleItemFetchCmd 是聊天指令 /itemfetch <道具名> [件数]：从寄放里取回同名的道具（先存的先取，取回免费；不写件数 = 全部取回，道具栏满了就停）。
func (w *World) handleItemFetchCmd(p *entity, args []string) {
	if !w.PrivateServer || len(args) == 0 || p.busy() {
		return
	}
	nameArgs, want := splitNameCount(args)
	if want == 0 {
		want = 1 << 30
	}
	name := strings.Join(nameArgs, "")
	for want > 0 {
		k := -1
		for i, it := range w.poolItems(p) {
			if sameItemName(w.itemName(it), name) {
				k = i
				break
			}
		}
		if k < 0 {
			return
		}
		if why := w.psStorageDrawItem(p, k); why != "" {
			w.psStorageWarn(p, why)
			return
		}
		want--
	}
}

// splitNameCount 把「道具名 [件数]」的聊天参数拆开（/itemfetch、/eo stopitem 共用）：
// 至少两段、最后一段是正整数才算件数；名字里有空格的（「风的锁 [风]」）被聊天栏拆成几段，由调用的人接回来。没写件数回 0。
func splitNameCount(args []string) (nameArgs []string, n int) {
	if len(args) >= 2 {
		if v, err := strconv.Atoi(args[len(args)-1]); err == nil && v > 0 {
			return args[:len(args)-1], v
		}
	}
	return args, 0
}

// sameItemName 比对道具名，不看空格：聊天指令的参数被空白拆开再接回来，名字里带空格的（「风的锁 [风]」）才对得上。
func sameItemName(itemName, arg string) bool {
	return strings.ReplaceAll(itemName, " ", "") == strings.ReplaceAll(arg, " ", "")
}

// handlePoolInfoCmd 是聊天指令 /poolinfo [暗号]：把随身寄放现在存了多少说给客户端（一行系统讯息，行动脚本的 poolinfo 读）：
// 「【随身寄放】道具寄放 已存/上限 件，宠物寄放 已存/上限 只。（#暗号）」。暗号只能是数字，原样带回去，脚本靠它认得是这一次的回答、不是上一次的旧话。
func (w *World) handlePoolInfoCmd(p *entity, args []string) {
	if !w.PrivateServer {
		return
	}
	tag := ""
	if len(args) > 0 {
		if _, err := strconv.Atoi(args[0]); err == nil {
			tag = "（#" + args[0] + "）"
		}
	}
	w.sysMsg(p, fmt.Sprintf("【随身寄放】道具寄放 %d/%d 件，宠物寄放 %d/%d 只。%s",
		w.poolItemCount(p), maxPoolItems, w.poolPetCount(p), w.poolLimit(p), tag), colorYellow)
}

// ---------------- 银行：随身银行与家族个人帐户 ----------------

// psBankSet 写随身银行存款（不设上限）。
func (w *World) psBankSet(p *entity, v int) {
	_ = w.db.PutKV(context.Background(), fmt.Sprintf("ps_bank:%d", p.char.ID), strconv.Itoa(max(0, v)))
}

// openStorageBank / openStorageFamilyBank 送存取款窗口，note 是上一次操作的结果（ok=false 用红字）。
func (w *World) openStorageBank(p *entity) { w.sendStorageBank(p, false, "", true) }

func (w *World) openStorageFamilyBank(p *entity) { w.sendStorageBank(p, true, "", true) }

// sendStorageBank 的文字栏位（pswindow.ts 的 parseBank）：
//
//	模式(bank/fmbank)|身上石币|存款|身上上限|有没有家族|家族名|共同帐户|结果|结果是成功(1)还是拒绝(0)
func (w *World) sendStorageBank(p *entity, fam bool, note string, ok bool) {
	mode, seq, bank := "bank", psSeqStorageBank, w.getBankGold(p)
	if fam {
		mode, seq, bank = "fmbank", psSeqStorageFamilyBank, p.fmc.Bank
	}
	in, fmName, fmGold := w.psFamilyLine(p)
	text := fmt.Sprintf("%s|%d|%d|%d|%d|%s|%d|%s|%d", mode, p.char.Gold, bank, maxGold(p.char.Trans),
		b2i(in), psField(fmName), fmGold, psField(note), b2i(ok))
	w.psStorageWin(p, "psbank", seq, BtnPrev|BtnCancel, text)
}

// psBankMove 是存取款：amount > 0 存入、< 0 领出。回传结果文字与成不成功。
// 随身银行与家族个人帐户都不设上限；领出时身上的石币不能超过转生上限（maxGold）。
func (w *World) psBankMove(p *entity, fam bool, amount int) (string, bool) {
	bank := w.getBankGold(p)
	where := "随身银行"
	if fam {
		bank, where = p.fmc.Bank, "家族银行个人帐户"
		if amount > 0 {
			if in, _, _ := w.psFamilyLine(p); !in {
				return "你没有加入任何家族，家族银行只能领出存款。", false
			}
		}
	}
	switch {
	case amount == 0:
		return "请先输入要存入或领出的金额。", false
	case amount > 0 && p.char.Gold <= 0:
		return "你身上没有石币可以存入。", false
	case amount > 0 && amount > p.char.Gold:
		return fmt.Sprintf("你身上只有 %d 石币，不够存入 %d。", p.char.Gold, amount), false
	case amount < 0 && bank <= 0:
		return where + "里没有存款。", false
	case amount < 0 && -amount > bank:
		return fmt.Sprintf("%s只有 %d 石币，不够领出 %d。", where, bank, -amount), false
	}
	if amount < 0 {
		lim := maxGold(p.char.Trans)
		if room := lim - p.char.Gold; -amount > room {
			if room <= 0 {
				return fmt.Sprintf("身上最多只能带 %d 石币，已经带满了。", lim), false
			}
			return fmt.Sprintf("身上最多只能带 %d 石币，这次最多只能领出 %d。", lim, room), false
		}
	}
	nextBank := bank + amount
	nextChar := p.char
	nextChar.Gold -= amount
	nextChar.Items = p.inv.String()
	if fam {
		nextFmc := p.fmc
		nextFmc.Bank = nextBank
		nextChar.Family = nextFmc.String()
		if w.db != nil && !p.isClone {
			if err := w.db.SaveProgress(context.Background(), nextChar); err != nil {
				w.log.Error("家族个人银行存档失败", "char", p.char.ID, "err", err)
				return "存档写入失败，石币未变动，请稍后重试。", false
			}
		}
		p.fmc = nextFmc
		p.char = nextChar
	} else {
		if w.db != nil && !p.isClone {
			key := fmt.Sprintf("ps_bank:%d", p.char.ID)
			if err := w.db.SaveProgressAndKV(context.Background(), nextChar, map[string]string{key: strconv.Itoa(max(0, nextBank))}); err != nil {
				w.log.Error("随身银行原子存档失败", "char", p.char.ID, "err", err)
				return "存档写入失败，石币未变动，请稍后重试。", false
			}
		}
		p.char = nextChar
	}
	bank = nextBank
	w.itemsChanged(p)
	var msg string
	if amount > 0 {
		msg = fmt.Sprintf("存入 %d 石币，%s存款 %d。", amount, where, bank)
	} else {
		msg = fmt.Sprintf("领出 %d 石币，%s存款 %d。", -amount, where, bank)
	}
	w.sysMsg(p, "【"+where+"】"+msg, colorYellow)
	return msg, true
}

// psFamilyDonate 把身上的石币捐进家族共同帐户（原版家族银行 B|T 的存入，共同帐户不设上限）。
func (w *World) psFamilyDonate(p *entity, amount int) (string, bool) {
	unlock := w.famLock()
	fm, _, _ := w.fmOf(p)
	switch {
	case fm == nil:
		unlock()
		return "你还没有加入任何家族！", false
	case amount <= 0:
		unlock()
		return "请先输入要捐给家族的金额。", false
	case amount > p.char.Gold:
		unlock()
		return fmt.Sprintf("你身上只有 %d 石币，不够捐 %d。", p.char.Gold, amount), false
	}
	p.char.Gold -= amount
	fm.Gold += amount
	fmGold := fm.Gold
	w.fam.save(fm)
	unlock()
	w.itemsChanged(p)
	msg := fmt.Sprintf("捐了 %d 石币给家族，共同帐户 %d。", amount, fmGold)
	w.sysMsg(p, "【家族银行】"+msg, colorYellow)
	return msg, true
}

// planFamilyDonate 捐石币给家族共同帐户（不能取回）。
func (w *World) planFamilyDonate(p *entity, amount int) psDealPlan {
	in, fmName, _ := w.psFamilyLine(p)
	fail := func(msg string) psDealPlan {
		return psDealPlan{Fail: func() {
			w.sysMsg(p, "【家族银行】"+msg, colorRed)
			w.sendStorageBank(p, true, msg, false)
		}}
	}
	switch {
	case !in:
		return fail("你还没有加入任何家族！")
	case amount <= 0:
		return fail("请先输入要捐给家族的金额。")
	case amount > p.char.Gold:
		return fail(fmt.Sprintf("你身上只有 %d 石币，不够捐 %d。", p.char.Gold, amount))
	}
	return psDealPlan{Deal: &psDeal{Key: "fmdonate", Title: "【家族银行】捐给家族", Pay: psCost{Gold: amount},
		Get:   []string{fmt.Sprintf("家族「%s」共同帐户+%d", fmName, amount)},
		Notes: []string{"捐出的石币不能领回"},
		Exec: func() {
			msg, ok := w.psFamilyDonate(p, amount)
			if !ok {
				w.sysMsg(p, "【家族银行】"+msg, colorRed)
			}
			w.sendStorageBank(p, true, msg, ok)
		}}}
}

// psStorageBankReply 处理存取款窗口的回传："D|金额" 存、"W|金额" 领、"DA" 全存、"WA" 领到上限、"T|金额" 捐给家族。
func (w *World) psStorageBankReply(p *entity, fam bool, raw string) {
	op, arg, _ := strings.Cut(strings.TrimSpace(raw), "|")
	amt := 0
	if arg != "" {
		n, err := strconv.Atoi(strings.TrimSpace(arg))
		if err != nil || n < 0 {
			w.sysMsg(p, "【随身银行】金额只能填正整数。", colorRed)
			w.sendStorageBank(p, fam, "金额只能填正整数。", false)
			return
		}
		amt = n
	}
	bank := w.getBankGold(p)
	if fam {
		bank = p.fmc.Bank
	}
	var msg string
	var ok bool
	switch op {
	case "D":
		msg, ok = w.psBankMove(p, fam, amt)
	case "W":
		msg, ok = w.psBankMove(p, fam, -amt)
	case "DA":
		msg, ok = w.psBankMove(p, fam, p.char.Gold)
	case "WA":
		room := maxGold(p.char.Trans) - p.char.Gold
		switch {
		case bank <= 0:
			msg, ok = w.psBankMove(p, fam, -1) // 回"没有存款"
		case room <= 0:
			msg, ok = fmt.Sprintf("身上最多只能带 %d 石币，已经带满了。", maxGold(p.char.Trans)), false
		default:
			msg, ok = w.psBankMove(p, fam, -min(bank, room))
		}
	case "T":
		if !fam {
			msg, ok = "随身银行不能捐款，请到家族银行。", false
		} else {
			// 捐进家族共同帐户就拿不回来了：先预览再确认（取消回到家族银行窗口）
			w.psOffer(p, func([]int) psDealPlan { return w.planFamilyDonate(p, amt) })
			return
		}
	default:
		msg, ok = "看不懂的操作。", false
	}
	if !ok {
		where := "随身银行"
		if fam {
			where = "家族银行"
		}
		w.sysMsg(p, "【"+where+"】"+msg, colorRed)
	}
	w.sendStorageBank(p, fam, msg, ok)
}

// ---------------- 回传 ----------------

func (w *World) handlePortableStorageReply(p *entity, seq, button int, rawData string) bool {
	if seq < psSeqStorageMain || seq > psSeqStorageNote {
		return false
	}
	switch seq {
	case psSeqStorageMain:
		if button&BtnCancel != 0 {
			return true
		}
		switch strings.TrimSpace(rawData) {
		case "item_pool":
			if w.poolItemCount(p) >= maxPoolItems {
				w.psStorageNotice(p, psBackMain, fmt.Sprintf("寄放栏已经满了（%d / %d 件），\n请先取回一些。", maxPoolItems, maxPoolItems))
			} else {
				w.openStorageItemList(p, false)
			}
		case "item_draw":
			switch {
			case w.poolItemCount(p) == 0:
				w.psStorageNotice(p, psBackMain, "寄放栏里还没有道具。")
			case w.freeBagSlots(p) <= 0:
				w.psStorageNotice(p, psBackMain, "道具栏已经满了，请先空出位置再取回。")
			default:
				w.openStorageItemList(p, true)
			}
		case "pet_pool":
			switch {
			case w.poolFree(p) < 0:
				w.psStorageNotice(p, psBackMain, fmt.Sprintf("宠物寄放栏已经满了（%d / %d 只）。\n请先领回几只。", w.poolPetCount(p), w.poolLimit(p)))
			case p.pets.freeCount() == len(p.pets.Pets):
				w.psStorageNotice(p, psBackMain, "你身上没有宠物可以寄放。")
			default:
				w.openStoragePetDeposit(p)
			}
		case "pet_draw":
			switch {
			case w.poolPetCount(p) == 0:
				w.psStorageNotice(p, psBackMain, "宠物寄放栏里还没有宠物。")
			case p.pets.free() < 0:
				w.psStorageNotice(p, psBackMain, "你不是有很多宠物吗？\n身上宠物栏满了，请先空出一格。")
			default:
				w.openStoragePetDraw(p)
			}
		case "bank":
			w.openStorageBank(p)
		case "fmbank":
			w.openStorageFamilyBank(p)
		}
		return true

	case psSeqStorageItemDep, psSeqStorageItemDraw:
		k := data.Atoi(rawData)
		if k <= 0 { // 原版清单的"回上一页"回传 0
			w.openPortableStorageMain(p)
			return true
		}
		var why string
		if seq == psSeqStorageItemDep {
			why = w.psStoragePoolItem(p, k-1)
		} else {
			why = w.psStorageDrawItem(p, k-1)
		}
		if why != "" {
			w.psStorageWarn(p, why)
		}
		switch {
		case seq == psSeqStorageItemDraw && w.poolItemCount(p) == 0:
			w.openPortableStorageMain(p) // 都取回了
		default:
			w.openStorageItemList(p, seq == psSeqStorageItemDraw) // 清单上方的说明会换成满了的提示
		}
		return true

	case psSeqStoragePetDep:
		if button&BtnCancel != 0 || button < 0 {
			w.openPortableStorageMain(p)
			return true
		}
		i := data.Atoi(rawData) - 1
		if why := w.psPetDepositRefuse(p, i); why != "" {
			w.psStorageNotice(p, psBackPetDep, why)
			return true
		}
		pet := p.pets.Pets[i]
		w.psStorageWin(p, "message", psSeqStoragePetDepAsk, BtnYesNo,
			fmt.Sprintf("\n寄放[%s]\n\n    寄放价格            %d 石币\n\n    寄放栏 %d / %d 只", pet.displayName(), petPoolCost(p), w.poolPetCount(p), w.poolLimit(p)))
		p.menuPage = i
		return true

	case psSeqStoragePetDepAsk:
		if button&BtnYes == 0 {
			w.openStoragePetDeposit(p)
			return true
		}
		i := p.menuPage
		if why := w.psPetDepositRefuse(p, i); why != "" {
			w.psStorageNotice(p, psBackPetDep, why)
			return true
		}
		w.psDoPetDeposit(p, i)
		if w.poolFree(p) < 0 || p.pets.freeCount() == len(p.pets.Pets) {
			w.openPortableStorageMain(p)
		} else {
			w.openStoragePetDeposit(p)
		}
		return true

	case psSeqStoragePetDraw:
		if button&BtnCancel != 0 || button < 0 {
			w.openPortableStorageMain(p)
			return true
		}
		idx := data.Atoi(rawData) - 1
		pooled := w.poolPets(p)
		if idx < 0 || idx >= len(pooled) {
			w.psStorageNotice(p, psBackPetDraw, "寄放栏里已经没有这只宠物了。")
			return true
		}
		if p.pets.free() < 0 {
			w.psStorageNotice(p, psBackPetDraw, "你不是有很多宠物吗？\n身上宠物栏满了，请先空出一格。")
			return true
		}
		pet := pooled[idx]
		w.psStorageWin(p, "message", psSeqStoragePetDrawAsk, BtnYesNo,
			fmt.Sprintf("\n领回[%s]\n\n    Lv.%d  领回免费", pet.displayName(), pet.Level))
		p.menuPage = idx
		return true

	case psSeqStoragePetDrawAsk:
		if button&BtnYes == 0 {
			w.openStoragePetDraw(p)
			return true
		}
		idx := p.menuPage
		switch {
		case idx < 0 || idx >= w.poolPetCount(p):
			w.psStorageNotice(p, psBackPetDraw, "寄放栏里已经没有这只宠物了。")
			return true
		case p.pets.free() < 0:
			w.psStorageNotice(p, psBackPetDraw, "你不是有很多宠物吗？\n身上宠物栏满了，请先空出一格。")
			return true
		}
		w.psDoPetDraw(p, idx)
		if w.poolPetCount(p) == 0 || p.pets.free() < 0 {
			w.openPortableStorageMain(p)
		} else {
			w.openStoragePetDraw(p)
		}
		return true

	case psSeqStorageBank, psSeqStorageFamilyBank:
		switch {
		case button&BtnCancel != 0:
		case button&BtnPrev != 0:
			w.openPortableStorageMain(p)
		default:
			w.psStorageBankReply(p, seq == psSeqStorageFamilyBank, rawData)
		}
		return true

	case psSeqStorageNote:
		switch p.menuPage {
		case psBackPetDep:
			if w.poolFree(p) >= 0 && p.pets.freeCount() < len(p.pets.Pets) {
				w.openStoragePetDeposit(p)
				return true
			}
		case psBackPetDraw:
			if w.poolPetCount(p) > 0 {
				w.openStoragePetDraw(p)
				return true
			}
		}
		w.openPortableStorageMain(p)
		return true
	}
	return true
}
