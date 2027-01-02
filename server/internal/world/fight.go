package world

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
)

const (
	// EncounterDivisor：每走一步 rand()%120 < 当前遇敌值 就遇敌（char_walk.c）。
	// setup.cf 的 ENEMYACTION=10 会把它放大 10 倍（_ENEMY_ACTION），那是那台私服调低遇敌率的设定，这里用原版的 120。
	EncounterDivisor = 120
	// TurnTime 是每回合选指令的时间。原版客户端 BATTLE_CNT_DOWN_TIME 是 30 秒；
	// 用户 2026-12-02 定「所有战斗改为 99 秒，不管手动自动」（打怪、头目、切磋、决斗都是这一个数）。
	TurnTime = 99 * time.Second
	// MaxLevel 是 setup.cf 的 MAXLEVEL。
	MaxLevel = 140
	// LevelUpPoints：每升一级得到的点数（battle.c：没有 _SKILLUPPOINT_CF 时为 3）。
	LevelUpPoints = 3
	// minDefQuick 是装备加减后防御力与敏捷的下限（item.c ITEM_equipEffect：max(-100, work)；攻击力是 max(0, work)）。
	minDefQuick = -100
	// CharmPerLevel：升级时魅力增加（CH_FIX_PLAYERLEVELUP），上限 100。

	CharmPerLevel = 2
)

// battleRoom 是一场战斗（BattleArray）：一起打的玩家（组队时最多 5 人，站 0..4，各自的宠物站 +5）共用一个 battle.Battle。
type battleRoom struct {
	b       *battle.Battle
	members []*entity // 还在这场战斗里的玩家（第一个是队长）
	turn    int
	timer   *time.Timer
	started time.Time
	// autoTurns：本方真人都倒下后替分身自动推进过几回合（上限 cloneAutoTurnLimit）
	autoTurns int
	// lastFocus 是主号最近一次攻击指令的目标（敌方位置，0 = 还没有）；mpRefills 是分身这场补过几次气（头目战上限 5，cloneai.go）
	lastFocus, mpRefills int
	// lastFocus1 / mpRefills1 是 1 边的同一份记忆：决斗里站在 1 边的陪打队友、对手队伍（vsteam.go）按自己的边算（cloneai.go）
	lastFocus1, mpRefills1 int
	// lastEvents 是上一回合结算出的事件数：让路（squad.go）补完队友后走自动推进，按演出时间隔开（armCloneAutoTurn）
	lastEvents int
	// npc 是开这场战斗的 NPC（BattleArray.createindex，遇敌为 nil）；onEnd 在结果送出之后以队长的 "win" / "lose" / "escape" 调用
	// （原版 BattleArray.WinFunc 只在打赢时由 BATTLE_Finish 调用，见 startBattleWith）。
	npc   *entity
	onEnd func(result string, members []*entity) // members 是打完时还在场的玩家（队长在前）
	no    int                                    // 战斗编号（地图上的战斗记号）
	help  bool                                   // 我方开着求救（BSIDE_FLG_HELP_OK），别人可以加入
	field int                                    // 战斗背景（加入的人用同一张）
	// pvp 是玩家对玩家（BATTLE_TYPE_P_vs_P，duel.go）；charaLost：已经有玩家倒下（BATTLE_FLG_CHARALOST，之后逃跑就要扣 DP）
	pvp, charaLost bool
	// vsTeam 是「对手队伍」战斗（vsteam.go startBattleVsTeam）：1 边是电脑控制的真人式队伍。不是 pvp：没有 DP、捐献、经验与掉落，能复活人物，
	// 有 onEnd；noEscape 为真时我方不能逃跑（调用方定，默认不能）。所有 pvp 分支怎么处理见 vsteam.go 文件头的清单
	vsTeam, noEscape bool
	// vsBrain 是对手队伍两边各自的「脑子」设定（vsteam.go vsBrain，零值 = 默认行为）：1 边是 startBattleVsTeam 的 team.Brain，0 边永远是零值
	// （陪打队友不变）；只有模拟器的 vsBoth 战斗里两边都有。vsBoth：模拟器（测试代码）才会开，两边都是电脑队伍、没有真人（vsbrain_test.go），
	// 集火、收尾等照「1 边是对手」的规矩办。vsMem 是对手脑子要用的场面记忆（vsbrain.go）。
	vsBrain        [2]vsBrain
	vsBoth         bool
	clanWatch      bool // 九大庄园先锋赛：玩家派 5 名模拟族人代打并实时观战（离开观战时快进结算）
	fastForwarding bool // 观战离开后同步快进中：不挂回合计时器
	vsMem          *vsMemory
	ended          bool      // 对手队伍战斗已经收过场（onEnd 调过 / 整场中止）：不会再收第二次、onEnd 恰好一次
	watchers       []*entity // 观战的人（watch.go）：收 BattleStart / BattleTurn / BattleJoin / BattleEnd，不在场上
}

// focusGet 是 side 这一边的「主号」最近一次攻击的目标（对面的位置），-1 = 还没有。
// 0 边记在 lastFocus（0 = 没有，和以前一样）；1 边记在 lastFocus1（存的是位置 + 1，0 = 没有，因为 1 边的目标可以是 0 号位）。
func (r *battleRoom) focusGet(side int) int {
	if side == 0 {
		if r.lastFocus >= battle.SideOffset && r.lastFocus < 2*battle.SideOffset {
			return r.lastFocus
		}
		return -1
	}
	if r.lastFocus1 > 0 {
		return r.lastFocus1 - 1
	}
	return -1
}

// focusSet 记下 side 这一边的主号这次打的目标（slot 是对面的位置）。
func (r *battleRoom) focusSet(side, slot int) {
	if side == 0 {
		r.lastFocus = slot
	} else {
		r.lastFocus1 = slot + 1
	}
}

// refillCount 是 side 这一边这场战斗已经补过几次气（分身占一回合回气，cloneai.go refillCmd）。
func (r *battleRoom) refillCount(side int) *int {
	if side == 0 {
		return &r.mpRefills
	}
	return &r.mpRefills1
}

// member 是站在 slot（或它的宠物位置 slot+5）的玩家。
func (r *battleRoom) member(slot int) *entity {
	for _, m := range r.members {
		if m.fight != nil && (m.fight.slot == slot || m.fight.slot+5 == slot) {
			return m
		}
	}
	return nil
}

// fight 是一个玩家在一场战斗里的部分。
type fight struct {
	room *battleRoom
	b    *battle.Battle // = room.b
	slot int            // 玩家在战斗中的位置
	cmd  *battle.Command
	// pet 是出战的宠物在宠物栏的格位（-1 没带），站在 slot+5；petCmd 是它这回合的指令
	pet    int
	petCmd *battle.Command
	swapTo int // 这回合要叫出的宠物格位（换宠物的指令）
	// petUsed：这场战斗里出过场的宠物栏格位（开场出战的、换上来的）。陪打分身挑备用宠时跳过出过场的（cloneai.go cloneSpareSlot）
	petUsed [PetSlots]bool
	// petFlown：本场战斗里被打飞退场的宠物栏格位，禁止手控重新换上场，sendBattleSquad 上报为 0 血
	petFlown [PetSlots]bool
	// itemsDirty：装备在战斗中坏掉或损坏等级变了，回合结束时重发道具栏
	itemsDirty bool
	petsDirty  bool // 宠物身上的道具磨损了（_TAKE_ITEMDAMAGE_FOR_PET）
	// itemFrom 是这回合的道具指令扣谁的道具栏：手动指挥的陪打队友用道具，指的是本体的道具栏、用掉的是本体的那一件
	// （用户 2026-12-02 定，squad.go）；nil 就是自己的（默认）
	itemFrom *entity
	// turnManual：本回合开始时该玩家的陪打队友是否处于手动模式（自动→手动本回合不变、下一回合生效；手动→自动立即清掉）
	turnManual bool
	// squadYield：这回合本体请求「其余交给 AI」（自动战斗 / 快速战斗 / 行动脚本让路，squad.go）：他的陪打队友这回合不算手动，照 AI 打；结算后复位
	squadYield bool
	dp         int  // PvP 这场的 DP 增减（CHAR_WORKGETEXP）
	dead       bool // PvP 倒下时算过 DP 了（CHAR_ISDIE）
}

// rollEncounter 在走完一步后判定是否遇敌（char_walk.c CHAR_walk_check 的遇敌部分）：
// 遇敌值在区域的 [下限, 上限] 之间，每步 rand()%120 < 遇敌值 就遇敌并把遇敌值重置为下限，否则 +1。
func (w *World) rollEncounter(e *entity) {
	bd := w.game.Battle
	if bd == nil || e.fight != nil {
		return
	}
	a := bd.AreaAt(e.floor, e.x, e.y)
	if w.npcEnemyBump(e) { // 走到战斗 NPC 身上：不算遇敌，改由它开打（EVENY_npcEncount）
		return
	}
	if a == nil {
		return
	}
	// 驱魔中、装着太阳神的首饰在它管的楼层不遇敌（CHAR_walk：noen > 0 时整段跳过，遇敌值也不加）；8252 / 8253 / 8254 / 8256 号地图例外（noenemy.go）
	if w.encounterBlocked(e) {
		return
	}
	e.cep = max(a.ProbMin, min(a.ProbMax, e.cep))
	if float64(w.rnd.IntN(EncounterDivisor)) < float64(e.cep)*w.Rules.EncounterRate { // 遇敌率倍率（rules.encounterRate）
		if !w.randEnemyPass(e) { // 月亮首饰 / 星星之守护：这次不遇敌，遇敌值不变
			return
		}
		e.cep = a.ProbMin
		w.startBattle(e, a)
	} else if e.cep < a.ProbMax {
		e.cep++
	}
}

// startBattle 按遇敌区域生成敌人并开打（BATTLE_CreateVsEnemy）。
func (w *World) startBattle(e *entity, a *data.EncountArea) {
	specs := battle.PickEnemies(w.game.Battle, a, w.rnd, func(id int) bool { return w.hasEncounterItem(e, id) }) // 遇敌石也算（encounteritems.go）
	if len(specs) == 0 {
		return
	}
	enemies := make([]*battle.Fighter, len(specs))
	for i, s := range specs {
		s.DropRate = w.Rules.DropRate
		enemies[i] = battle.NewEnemy(s, battle.EnemySlot(i), w.game.Battle.Skills, w.rnd)
	}
	w.startBattleWith(e, enemies, nil, nil)
}

// startBattleWith 是 BATTLE_CreateVsEnemy 共用的部分：e 对已经产生好、排好位置的 enemies 开打。
// npc、onEnd 见 fight；有 onEnd 的战斗不判定偷袭（BATTLE_SurpriseCheck：WinFunc 不为 NULL 时返回 0）。
func (w *World) startBattleWith(e *entity, enemies []*battle.Fighter, npc *entity, onEnd func(result string, members []*entity)) {
	w.startBattleWithAllies(e, nil, enemies, npc, onEnd)
}

// startBattleWithAllies 与 startBattleWith 相同，额外允许传入临时助战队友（如庄园踢馆/守馆的模拟家族成员），自动填入空余槽位。
func (w *World) startBattleWithAllies(e *entity, extraAllies []*entity, enemies []*battle.Fighter, npc *entity, onEnd func(result string, members []*entity)) {
	b := battle.New(w.rnd)
	b.GuardScale, b.NoEnemyGuard = w.Rules.EnemyGuardRate, w.Rules.EnemyGuardRate <= 0
	w.battleSeq++
	room := &battleRoom{b: b, started: w.now(), npc: npc, onEnd: onEnd, no: w.battleSeq}
	allies := w.battleMembers(e)
	for _, ea := range extraAllies {
		if len(allies) >= partyMax {
			break
		}
		if ea != nil && ea.fight == nil {
			allies = append(allies, ea)
		}
	}
	for i, m := range allies { // 队长在 0，队员与家族助战依序 1..4（BATTLE_CreateVsEnemy 的 BATTLE_PartyNewEntry）
		w.joinRoom(room, m, i)
	}
	// 单机陪打分身：本体逃跑成功时同一瞬间一起离场（battle.EscapeWith），不留在场上继续打、也不再挨打
	for _, m := range room.members {
		if m.isClone {
			continue
		}
		for _, cl := range room.members {
			if cl.isClone && cl.cloneOwner == m.id {
				if b.EscapeWith == nil {
					b.EscapeWith = map[int][]int{}
				}
				b.EscapeWith[m.fight.slot] = append(b.EscapeWith[m.fight.slot], cl.fight.slot)
			}
		}
	}
	for _, f := range enemies {
		b.Add(f)
	}
	b.CanCapture = func(a, d *battle.Fighter) bool { m := room.member(a.Slot); return m != nil && w.canCapture(m, d) }
	b.NoAbduct = npc != nil || onEnd != nil         // BATTLE_Abduct：有 WinFunc 的战斗带不走人
	b.OnHit = func(a, d *battle.Fighter, dmg int) { // 装备磨损（crush.go）：打人的与挨打的各自的装备
		for _, m := range room.members {
			if m.fight != nil {
				w.battleCrush(m, m.fight, a, d, dmg)
			}
		}
	}
	b.OnTooth = func(a, d *battle.Fighter) {
		if m := room.member(d.Slot); m != nil && d.Slot == m.fight.slot {
			w.battleTooth(m, m.fight)
		}
	}
	w.wireStealMoney(room, b)
	b.AttMagics, b.Magics = w.game.Battle.AttMagics, w.game.Battle.Magics
	// 熟练度等讯息原版用 CHAR_talkToCli 送给施法者 / 受害者，宠物没有连线所以只有玩家自己看得到
	b.Notice = func(slot int, text string) {
		if m := room.member(slot); m != nil && slot == m.fight.slot {
			w.sysMsg(m, text, colorRed)
		}
	}
	surprise := 0 // 1 偷袭成功（敌人第一回合不动），2 被偷袭（自己第一回合不动）
	if onEnd == nil {
		surprise = b.Surprise(e.char.Luck)
	}
	field := w.battleField(e)
	room.field = field
	for _, m := range room.members {
		w.sendBattleStart(m, field, surprise)
		w.sendBattleSquad(m) // 带着陪打队友进战斗：把手动指挥要用的队友资料与开关送给本体（squad.go）
		w.broadcastMark(m)   // CHAR_sendBattleEffect(ON)
	}
	if surprise == 2 {
		w.resolveTurn(room) // 被偷袭：第一回合不能下指令，直接结算
		return
	}
	w.armTurnTimer(room, 0)
	w.submitCloneCommands(room, 0)
}

// joinRoom 让 m 站到位置 slot（宠物在 slot+5）。
func (w *World) joinRoom(room *battleRoom, m *entity, slot int) {
	if m.isClone && m.cloneMate != nil { // 陪打队友每场开打前对齐本体的等级、点数、装备与宠物等级（cloneparty.go）
		if w.cloneAlign(w.players[m.cloneOwner], m) {
			w.partyUpdate(m)
		}
	}
	w.cancelTrade(m)
	m.clearAction()
	b := room.b
	p := w.playerFighter(m, slot)
	b.Add(p)
	pet := -1
	if i := m.pets.Battle; i >= 0 && m.pets.Pets[i] != nil && m.pets.Pets[i].HP > 0 {
		pet = i
		b.Add(w.petFighter(m, i, slot+5))
	}
	m.fight = &fight{room: room, b: b, slot: slot, pet: pet, turnManual: w.squadManual(m)}
	if pet >= 0 {
		m.fight.petUsed[pet] = true
	}
	room.members = append(room.members, m)
}

// sendBattleStart 送 m 这场战斗的全部人（BATTLE_CharSendOne 的 B| 字串开头）。
func (w *World) sendBattleStart(m *entity, field, surprise int) {
	b := m.fight.b
	msg := &proto.BattleStart{Field: field, MySlot: m.fight.slot, TurnTime: int(w.Rules.TurnTime / time.Millisecond), Surprise: surprise, Pvp: m.fight.room.pvp || m.fight.room.vsTeam, // 对手队伍也送 true（客户端据此不走快速战斗、不显示求救；vsteam.go 文件头）
		Event: m.fight.room.npc != nil, // eventEnemyFlag：NPC 开的战斗（客户端放头目的战斗音乐）
		Speed: w.battleSpeedPct()}
	for _, f := range b.F {
		if f != nil {
			msg.Fighters = append(msg.Fighters, w.fighterInfo(m.fight.room, f))
		}
	}
	m.client.Send(msg)
}

// fighterInfo 是一个战斗者在 B| 字串里的资料。
func (w *World) fighterInfo(room *battleRoom, f *battle.Fighter) proto.BattleFighter {
	bf := proto.BattleFighter{Slot: f.Slot, Name: f.Name, Sprite: f.Sprite,
		Level: f.Level, HP: f.HP, MaxHp: f.MaxHP, Mp: f.MP, MaxMp: f.MaxMP}
	if r := f.Ride; r != nil {
		// 落马后换回拿武器的形象（BATTLE_changeRideImage）
		bf.RideName, bf.RideLevel, bf.RideHp, bf.RideMaxHp = r.Name, r.Level, r.HP, r.MaxHP
		if o := room.member(f.Slot); o != nil {
			bf.FallSprite = w.weaponSprite(o)
		}
	}
	return bf
}

// battleField 是 BATTLE_getBattleFieldNo：脚下地块在 battlemap.txt 里对应的三个背景随机取一个。
func (w *World) battleField(e *entity) int {
	f := w.game.Floors[e.floor]
	if f == nil || !f.In(e.x, e.y) {
		return 0
	}
	m := w.game.Battle.BattleMap[int(f.Tiles[e.y*f.W+e.x])]
	return m[w.rnd.IntN(3)]
}

// otherPowerMax 是额外伤害、减伤合计的上下限（原版 ITEM_equipEffect 的 itemEffect 表：min −100、max 100）。
// 所以说明写「伤+170」的武器，实际按 100 算。
const otherPowerMax = 100

// workStats 是角色的工作值（CHAR_complianceParameter）：基本状态换算（点数是原版内部值 /100）再加上装备（ITEM_equipEffect）。
// equipDefMagicOn 关掉就不算装备的魔法抗性 / 魔法闪避（只给模拟器做对照用，正式运行恒为 true）。
var equipDefMagicOn = true

type workStats struct {
	Atk, Def, Quick, MaxHP, MaxMP, Charm, Luck, Avoid, Critical int
	WeaponCrit                                                  int // 武器本身的会心值（原版 ITEM_CRITICAL，只读武器栏）
	// 装备的附加数值（ITEM_equipEffect：身上各件相加；额外伤害、减伤合计限制在 −100..100，其余三项不设限）
	OtherDmg, OtherDef, Sequence, HitRight, NeglectGuard int
	Attr                                                 [4]int
	Resist                                               [6]int
	ResEquip                                             [4]int // 装备的魔法抗性（EA/WA/FI/WI:n，_EQUIT_DEFMAGIC）
	QuiMagic                                             int    // 装备的魔法闪避（QU:n）
}

func (w *World) stats(e *entity) workStats {
	c := e.char
	d := battle.Derive(float64(c.Vital*100), float64(c.Str*100), float64(c.Tgh*100), float64(c.Dex*100))
	s := workStats{Atk: d.Atk, Def: d.Def, Quick: d.Quick, MaxHP: d.HP, MaxMP: 100, Charm: c.Charm, Luck: max(1, e.char.Luck),
		Attr: [4]int{c.Earth * 10, c.Water * 10, c.Fire * 10, c.Wind * 10}}
	if e.inv == nil {
		return s
	}
	mods, attr := w.equipMods(e.inv[:data.EquipSlots], [5]int{d.Atk, d.Def, d.Quick, d.HP, 100})
	// ITEM_equipEffect：攻击力最少 0，防御力与敏捷最少 -100（会是负数，状态窗口照样显示负数）
	s.Atk = max(0, s.Atk+mods[data.ModAtk])
	s.Def = max(minDefQuick, s.Def+mods[data.ModDef])
	s.Quick = max(minDefQuick, s.Quick+mods[data.ModQuick])

	s.MaxHP = max(1, s.MaxHP+mods[data.ModHP])
	s.MaxMP = max(0, min(1000, s.MaxMP+mods[data.ModMP]))
	s.Luck = max(1, min(5, s.Luck+mods[data.ModLuck]))
	s.Charm = max(0, min(100, s.Charm+mods[data.ModCharm]))
	s.Avoid = mods[data.ModAvoid]
	// 会心（用户 2026-11-30 定：恢复官方逻辑）：原版 BATTLE_CriticalCheckPlayer 只读武器栏那一件的 ITEM_CRITICAL，而且打五折、
	// 跟着敏捷那一项一起乘敏捷比（battle.criticalPer 的 WeaponCrit）；别的装备写的会心值不算。
	// s.Critical 只留本游戏自己加的部分（装备词条、职业专精、庄园与称号光环），照旧直接加百分点。
	itemCrit := 0
	for slot, it := range e.inv[:data.EquipSlots] {
		if it == nil {
			continue
		}
		if def := w.game.Items[it.ID]; def == nil || def.NeedProfession > 0 {
			continue
		}
		itemCrit += it.Mods[data.ModCritical]
		if slot == data.SlotArm {
			s.WeaponCrit = it.Mods[data.ModCritical]
		}
		def := w.game.Items[it.ID]
		s.OtherDmg += def.OtherDamage
		s.OtherDef += def.OtherDefence
		s.Sequence += def.Sequence
		s.HitRight += def.HitRight
		s.NeglectGuard += def.NeglectGuard
	}
	s.OtherDmg = max(-otherPowerMax, min(otherPowerMax, s.OtherDmg))
	s.OtherDef = max(-otherPowerMax, min(otherPowerMax, s.OtherDef))
	s.Critical = mods[data.ModCritical] - itemCrit
	for _, it := range e.inv[:data.EquipSlots] {
		if it == nil {
			continue
		}
		def := w.game.Items[it.ID]
		if def == nil || def.NeedProfession > 0 {
			continue
		}
		hasInstRes := it.Resist != [6]int{}
		for i := 0; i < 6; i++ {
			if hasInstRes {
				s.Resist[i] += it.Resist[i]
			} else {
				s.Resist[i] += def.Resist[i][0]
			}
		}
	}
	for _, it := range e.inv[:data.EquipSlots] { // ITEM_MagicEquitWear：装备参数 EA / WA / FI / WI / QU（-100..100）逐件相加
		if it == nil {
			continue
		}
		def := w.game.Items[it.ID]
		if !equipDefMagicOn || def == nil || def.NeedProfession > 0 || def.Argument == "" {
			continue
		}
		for i, k := range []string{"EA", "WA", "FI", "WI", "QU"} {
			if v, ok := data.ArgField(def.Argument, k); ok {
				if n := data.Atoi(v); n >= -100 && n <= 100 {
					if i < 4 {
						s.ResEquip[i] += n
					} else {
						s.QuiMagic += n
					}
				}
			}
		}
	}
	s.Attr = equipAttr(s.Attr, attr)
	// 宠物图鉴永久温和反哺（+2% ~ +15%）与 7.0 职业专精徽章
	if pct := w.pokedexBonusPct(e); pct > 0 {
		s.MaxHP += s.MaxHP * pct / 100
		s.Atk += s.Atk * pct / 100
		if s.Def > 0 {
			s.Def += s.Def * pct / 100
		}
		if s.Quick > 0 {
			s.Quick += s.Quick * pct / 100
		}
	}
	// 职业专精独立于版本纪元开放；只在单机私服启用，不会放开其他 5.0+ 内容。
	if w.PrivateServer && e != nil && !e.isClone {
		switch w.getJobSpec(e) {
		case "wolf":
			s.Atk += s.Atk * 8 / 100
			s.Critical += 5
		case "hunter":
			if s.Quick > 0 {
				s.Quick += s.Quick * 8 / 100
			}
			s.Avoid += 5
		case "mage":
			s.MaxHP += s.MaxHP * 8 / 100
			if s.Def > 0 {
				s.Def += s.Def * 8 / 100
			}
			s.MaxMP = min(1000, s.MaxMP+50)
		}
	}
	// 四大庄园占领专属光环 + 庄园科技 + PK 荣誉称号光环（5 人分身家族队共享！），两者合计每项封顶 +10%
	mb := w.getManorBonuses(e)
	tb := w.manorTitleBonus(e, mb)
	if tb.atk > 0 {
		s.Atk += s.Atk * tb.atk / 100
	}
	if tb.def > 0 && s.Def > 0 {
		s.Def += s.Def * tb.def / 100
	}
	if tb.quick > 0 && s.Quick > 0 {
		s.Quick += s.Quick * tb.quick / 100
	}
	if tb.hp > 0 {
		s.MaxHP += s.MaxHP * tb.hp / 100
	}
	s.Critical += tb.crit
	s.Avoid += tb.avoid
	if mb.CapturePct > 0 {
		s.Charm = min(100, s.Charm+mb.CapturePct/2)
	}
	return s
}

// ManorTitleCap 是庄园占领光环与 PK 荣誉称号加成合计的上限：每项属性最多 +15%
// （会心、回避是机率点数，同样最多 +15）。九大庄园全占翻倍后单项可达 +12%，放宽至 15 确保完整生效。图鉴另计，最多 15%（pokedexBonusPct）。
const ManorTitleCap = 15

// manorTitle 是庄园 + PK 称号合计后（已封顶）的加成，人物与出战宠物共用。
type manorTitle struct{ atk, def, quick, hp, crit, avoid int }

func (w *World) manorTitleBonus(e *entity, mb manorBonuses) manorTitle {
	pa, pd, pq, ph, pc, pav := w.pkTitleBonuses(e)
	c := func(v int) int { return max(0, min(ManorTitleCap, v)) }
	return manorTitle{atk: c(mb.AtkPct + pa), def: c(mb.DefPct + pd), quick: c(mb.QuickPct + pq), hp: c(mb.HPPct + ph),
		crit: c(mb.Crit + pc), avoid: c(mb.Avoid + pav)}
}

func (w *World) maxHPMP(e *entity) (int, int) {
	s := w.stats(e)
	return s.MaxHP, s.MaxMP
}

// playerFighter 把角色换算成战斗数值。
func (w *World) playerFighter(e *entity, slot int) *battle.Fighter {
	c := e.char
	s := w.stats(e)
	hp := c.HP
	if hp < 0 || hp > s.MaxHP {
		hp = s.MaxHP
	}
	f := &battle.Fighter{Slot: slot, Name: c.Name, Sprite: e.sprite, Level: c.Level, HP: hp, MaxHP: s.MaxHP,
		MP: min(c.MP, s.MaxMP), MaxMP: s.MaxMP, Atk: s.Atk, Def: s.Def, Quick: s.Quick, Avoid: s.Avoid, Critical: s.Critical, WeaponCrit: s.WeaponCrit, OtherDmg: s.OtherDmg, OtherDef: s.OtherDef, Sequence: s.Sequence, HitRight: s.HitRight, NeglectGuard: s.NeglectGuard, Charm: s.Charm,
		Base: [4]float64{float64(c.Vital * 100), float64(c.Str * 100), float64(c.Tgh * 100), float64(c.Dex * 100)},
		Attr: s.Attr, Luck: s.Luck, Player: true, CharID: int(c.ID), Weapon: -1}
	f.ResEquip, f.QuiMagic = s.ResEquip, s.QuiMagic
	for i := 0; i < 6; i++ {
		f.Resist[i+1] = s.Resist[i]
	}
	if wp := w.weapon(e.inv); wp != nil {
		f.Weapon, f.AttackMin, f.AttackMax = wp.Type, wp.AttackMin, wp.AttackMax
	}
	f.Ride = w.mount(e)
	f.Pig, f.BaseSprite = e.char.Pig, w.weaponSprite(e) // 乌力化（item2.go）、变回自己用的形象
	if f.Pig > 0 {
		f.Ride = nil // 乌力不能骑宠
	}
	if e.magic == nil {
		e.magic = &battle.MagicSkill{}
	}
	f.Mag = e.magic
	return f
}

// armTurnTimer：玩家迟迟不下指令时按"无行动"结算。时限 = 客户端播放上一回合动画的时间 + TurnTime（默认 99 秒）+ 余量。
func (w *World) armTurnTimer(room *battleRoom, events int) {
	d := w.Rules.TurnTime + time.Duration(events)*1500*time.Millisecond + 5*time.Second
	w.armRoomTimer(room, d, func() { w.turnTimeout(room) })
}

// turnTimeout 是回合时间到了（计时器回调；测试直接调用）：不管有没有下完都结算。
func (w *World) turnTimeout(room *battleRoom) {
	// 手动指挥的陪打队友到时间还没下指令：由 AI 补上再结算，不是「无行动」（用户 2026-12-02 定）；本体自己照旧按超时处理。
	// 先补再看 60 分钟总时限：battleTimeout 会把没下指令的成员请出战斗，不能把手动队友当成没指令踢掉
	w.fillManualClones(room)
	if w.now().Sub(room.started) > BattleTimeLimit {
		w.battleTimeout(room)
	}
	if len(room.members) > 0 {
		w.resolveTurn(room)
	}
}

// armRoomTimer 换掉这场战斗的回合计时器：d 之后回到世界协程执行 f（期间已结算过这一回合或没人了就不执行）。
func (w *World) armRoomTimer(room *battleRoom, d time.Duration, f func()) {
	if room.timer != nil {
		room.timer.Stop()
	}
	if room.fastForwarding {
		return
	}
	turn := room.turn
	room.timer = time.AfterFunc(d, func() {
		w.Do(func() {
			if room.turn != turn || len(room.members) == 0 {
				return
			}
			f()
		})
	})
}

// cloneAutoTurnLimit：本方真人（与宠物）都倒下、只剩分身在打时，一场最多替他自动推进几回合。
// 到了就照战斗时限（battleTimeout）的方式结束：没下指令的真人离场，他的分身与族人助战一起退场。
const cloneAutoTurnLimit = 100

// cloneAutoTurnDelay 是自动推进的间隔：等客户端照战速播完上一回合的演出再结算下一回合
// （实测战速 5、每回合 2 个事件约 2 秒播完：每个事件约 2.5 秒 ÷ 战速，再加 1 秒），至少 1.5 秒、最多 15 秒。
func cloneAutoTurnDelay(events, speedPct int) time.Duration {
	if speedPct <= 0 {
		speedPct = 100
	}
	d := time.Duration(events)*2500*time.Millisecond*100/time.Duration(speedPct) + time.Second
	return min(15*time.Second, max(1500*time.Millisecond, d))
}

// armCloneAutoTurn：真人都不用下指令了，用计时器隔一段演出时间再结算，不在同一次处理里连打（2026-11-27 修）。
func (w *World) armCloneAutoTurn(room *battleRoom, events int) {
	w.armRoomTimer(room, cloneAutoTurnDelay(events, w.battleSpeedPct()), func() { w.cloneAutoTurn(room) })
}

// cloneAutoTurn 是自动推进的一回合（计时器回调；测试直接调用）。
func (w *World) cloneAutoTurn(room *battleRoom) {
	room.autoTurns++
	if room.clanWatch {
		if room.autoTurns > clanWatchMaxTurns || w.now().Sub(room.started) > BattleTimeLimit {
			w.finishClanWatchRoom(room)
			return
		}
		w.tryResolve(room)
		return
	}
	if room.autoTurns > cloneAutoTurnLimit || w.now().Sub(room.started) > BattleTimeLimit {
		w.battleTimeout(room)
		if len(room.members) > 0 {
			w.resolveTurn(room)
		}
		return
	}
	w.tryResolve(room)
}

// BattleTimeLimit 是 BATTLE_TIME_LIMIT：一场战斗开打 60 分钟后，还没下指令的玩家被请出战斗。
const BattleTimeLimit = 60 * time.Minute

// battleTimeout 是 BATTLE_TimeOutCheck：时间到了还在等指令（BATTLE_CHARMODE_C_WAIT）的玩家离开战斗（BATTLE_Exit）、拆队，
// 说"时间到，结束战斗。"；他的人与宠物当作离场，其他人继续。
func (w *World) battleTimeout(room *battleRoom) {
	var aborted []*entity
	for _, m := range append([]*entity(nil), room.members...) {
		ft := m.fight
		if ft == nil || ft.cmd != nil || m.vsFoe {
			continue
		}
		aborted = append(aborted, m)
		w.sysMsg(m, "时间到，结束战斗。", colorYellow)
		room.removeMember(m)
		ft.b.F[ft.slot].Escaped = true
		if pf := ft.b.F[ft.slot+5]; pf != nil {
			pf.Escaped = true
		}
		w.endMember(m, -1)
		w.withdrawClones(room, m) // 他的分身与族人助战不留在场上替他打
	}
	w.vsDissolveIfEmpty(room, aborted) // 对手队伍：我方没人了，对手一起退场，onEnd "abort"
	if len(room.members) == 0 {
		if room.timer != nil {
			room.timer.Stop()
		}
		w.endWatchers(room)
	}
}

// wireStealMoney 接上捐献（PETSKILL_StealMoney / BATTLE_StealMoney）的石币结算：得手当场把石币加给宠物的主人
// （CHAR_getMaxHaveGold 为止），对玩家时从对方身上扣。陪打分身的宠物要到的石币交给本体（分身不存档，给它等于丢掉）。
// 石币显示在战斗结束 endMember 的 sendStatus 一起更新。
func (w *World) wireStealMoney(room *battleRoom, b *battle.Battle) {
	owner := func(a *battle.Fighter) *entity {
		m := room.member(a.Slot)
		if m == nil || a.Slot != m.fight.slot+5 {
			return nil
		}
		if m.isClone {
			if o := w.players[m.cloneOwner]; o != nil {
				return o
			}
		}
		return m
	}
	b.GoldFull = func(a *battle.Fighter) bool {
		o := owner(a)
		return o == nil || o.char.Gold >= maxGold(o.char.Trans)
	}
	b.OnStealMoney = func(a, d *battle.Fighter, gold, pct int) int {
		o := owner(a)
		if o == nil {
			return 0
		}
		var victim *entity
		if d.Player {
			if victim = room.member(d.Slot); victim == nil || d.Slot != victim.fight.slot {
				return 0
			}
			gold = victim.char.Gold * pct / 100
		}
		gold = min(gold, maxGold(o.char.Trans)-o.char.Gold)
		if gold <= 0 {
			return 0
		}
		if victim != nil {
			victim.char.Gold -= gold
			w.sysMsg(victim, victim.char.Name+"被偷了一些石币。", colorWhite)
		}
		o.char.Gold += gold
		return gold
	}
}

// flownHome 是 BATTLE_UltimateExtra 里玩家被击飞的后续：传回记录点（CHAR_LASTTALKELDER）、拆队（CHAR_DischargePartyNoMsg）。
// 魅力与宠物忠诚度的惩罚在 afterTurn 里按事件扣。
// 单机陪打分身队比照逃跑（endMember 的 onlyClonesInParty）：
//   - 分身被击飞：只离开这场战斗，战后留在队里（endMember 已把分身回满），不拆队、不送记录点；
//   - 本体被击飞而队里只有自己的分身：队伍保留，分身跟着本体一起回记录点（placeOnFloor 的队长传送）。
//
// 调用时同房间的分身必须都已 endMember（fight == nil），否则跟不过去——resolveTurn / endBattle 都在退场结算完后才调用。
func (w *World) flownHome(e *entity) {
	if e.isClone {
		if owner := w.players[e.cloneOwner]; owner != nil {
			w.sendCloneStatusMsg(owner)
		}
		return
	}
	if !w.onlyClonesInParty(e) {
		w.leaveParty(e, false)
	}
	h := w.elderPos(e)
	w.placeOnFloor(e, h.Floor, h.X, h.Y, e.dir)
	w.sysMsg(e, "你被击飞了，回到了记录点。", colorYellow)
	w.save(e)
}

// BattleCommand 收下玩家这回合的指令，人和宠物的指令都到了（或宠物不在场）就结算。kind 为 item 时 item 是道具栏的格位。
// 人物倒下后不再收任何指令（用户定，2026-11-30）：没组队的这一回合演完就战败结束；组队的留在场上，
// 他的宠物每回合自己随机行动（fallenpet.go），所以 tryResolve 不会等一个不会来的指令。
func (w *World) BattleCommand(charID int, kind string, target, item int) {
	w.Do(func() {
		e := w.players[charID]
		if e != nil && e.watch != nil { // 观战者只有"离开"
			if kind == "leave" {
				w.stopWatch(e, true)
			}
			return
		}
		if e == nil || e.fight == nil || e.fight.cmd != nil || !e.fight.b.F[e.fight.slot].Alive() {
			return
		}
		c, _ := w.buildBattleCmd(e, e, kind, target, item, false)
		e.fight.cmd = &c
		if c.Kind == battle.UseItem {
			w.voidItemClaims(e.fight.room, e, c.ItemSlot) // 本体选的优先：队友先占了最后一件的，指令作废回到待选
		}
		w.syncCloneFocusTarget(e.fight.room, e, c)
		w.tryResolve(e.fight.room)
	})
}

// buildBattleCmd 把一条 lssproto_B 的指令（kind / target / item）校验并换成 battle.Command，e 是下指令的人物
// （本体自己，或手动指挥的陪打队友）。道具指令里的格位看 src 的道具栏：本体自己是 e，手动指挥的队友是本体
// （用户 2026-12-02 定：队友背包是空的，用的是本体道具栏里的东西，目标合法性按队友的站位算）。
// squad 为真时是替队友下的：逃跑、捕获不给（ok 为 false），别的校验与本体完全一样。回传 (指令, 能不能收)。
func (w *World) buildBattleCmd(e, src *entity, kind string, target, item int, squad bool) (battle.Command, bool) {
	c := battle.Command{Kind: battle.Kind(kind), Target: target}
	switch c.Kind {
	case battle.Escape:
		if squad {
			return battle.Command{}, false // 逃跑、捕获不给陪打队友（用户 2026-12-02 定；队友跟着本体一起逃，battle.EscapeWith）
		}
		// battle_command.c _NOT_ESCAPE：NOTESCAPE 的楼层逃不掉，改成防御
		if slices.Contains(w.Rules.NoEscapeFloors, e.floor) {
			w.sysMsg(e, "大魔王使出定身法，定定定定定定把你定在战斗里。", colorYellow)
			c.Kind = battle.Guard
		} else if rm := e.fight.room; rm.vsTeam && rm.noEscape {
			w.sysMsg(e, "这场战斗不能逃跑。", colorYellow) // 对手队伍（vsteam.go）：调用方没开逃跑
			c.Kind = battle.Guard
		} else if w.PrivateServer && e.floor == psPKFloor {
			// 模拟 PK 搬进渔村医院后，照原来 PK 场（NOTESCAPE 142）的规矩：PK 中不能逃跑
			w.sysMsg(e, "PK 对战中不能逃跑。", colorYellow)
			c.Kind = battle.Guard
		}
	case battle.Capture:
		if squad {
			return battle.Command{}, false
		}
	case battle.Attack, battle.Guard, battle.None:

	case battle.UseItem:
		// lssproto_B 的 "I|格位|目标"：目标要合道具的种类（ITEM_isTargetValid）；地图专用的道具由客户端挡（原版服务端不查）
		var def *data.ItemDef
		if item >= data.EquipSlots && item < data.ItemSlots && src.inv[item] != nil {
			def = w.game.Items[src.inv[item].ID]
		}
		if def == nil || def.UseFunc == "" || def.Field == 2 || !itemTargetValid(def, target, e.fight.slot) {
			c = battle.Command{Kind: battle.None}
			break
		}
		if squad && w.itemOverClaimed(e.fight.room, src, item, e) { // 队友后选、最后一件已被占：拒收并说一句（本体选的永远优先，不在这里查）
			w.sysMsg(src, "【手动指挥】这件道具已被别人选了，换一件吧。", colorYellow)
			return battle.Command{}, false
		}
		c.ItemFunc, c.ItemArg, c.ItemName, c.ItemSlot = def.UseFunc, def.Argument, def.Name, item
		if def.MagicID >= 0 {
			c.ItemMagic = w.game.Battle.Magics[def.MagicID]
		}
		if def.UseFunc == "ITEM_useMagic" {
			// ITEM_useMagic_Battle → MAGIC_DirectUse(…, 0)：咒术是参数的编号，MP 照头上装备的 magicusemp（没戴东西就施不出来）
			c.ItemMagic, c.MP = w.game.Battle.Magics[data.Atoi(def.Argument)], 0
			if head := e.inv[data.SlotHead]; head == nil || w.game.Items[head.ID] == nil {
				c.ItemMagic = nil
			} else {
				c.MP = w.magicMP(e, c.ItemMagic, w.game.Items[head.ID].MagicMP)
			}
		}
	case battle.PetSwap:
		// lssproto_B 的 "S|n"：-1 收回，其余叫出第 n 格（骑着的不行，原版改为收回）；倒下的叫不出来（BATTLE_PetDefaultEntry）
		c.Target = -1
		e.fight.swapTo = -1
		if item >= 0 && item < PetSlots && item != e.pets.Ride && e.pets.Pets[item] != nil {
			e.fight.swapTo = item
			if !e.fight.petFlown[item] && e.pets.Pets[item].HP > 0 {
				c.Swap = w.petFighter(e, item, e.fight.slot+5)
			}
		}
	case battle.Magic:
		// lssproto_B 的 "J|装备位|目标"：装备着的道具上的咒术（MAGIC_GetArrayNo），目标要合咒术的种类（MAGIC_isTargetValid）
		slot, spellID := item, -1
		if item >= 1000000 { packed := item - 1000000; slot, spellID = packed/10000, packed%10000 }
		var m *data.Magic
		var mp int
		if spellID >= 0 { m, mp = w.equipMagicID(e, slot, spellID) } else { m, mp = w.equipMagic(e, slot) }
		if m == nil || m.Field == 2 || !magicTargetValid(m, target) {
			c = battle.Command{Kind: battle.None}
			break
		}
		c.Magic, c.MP = m, mp
		if strings.Contains(m.Option, "SKILL") {
			c = w.attSkill(e, m, mp, target) // _ITEM_ATTSKILLMAGIC：装备的咒术其实是宠物技能
		}
	default:
		c = battle.Command{Kind: battle.None}
	}
	return c, true
}

// BattlePetCommand 收下宠物这回合的指令：用第 skill 格的技能（lssproto_B 的 "W|技能|目标"），-1 为什么也不做。
// 只能用战斗中可用的技能（PETSKILL_FIELD_ALL / BATTLE）。
func (w *World) BattlePetCommand(charID, skill, target int) {
	w.Do(func() {
		e := w.players[charID]
		if e == nil || e.fight == nil || e.fight.petCmd != nil {
			return
		}
		ft := e.fight
		pf := ft.b.F[ft.slot+5]
		if ft.pet < 0 || !pf.Alive() || !ft.b.F[ft.slot].Alive() {
			return // 人物已倒下/不在场时宠物不受控制（fallenpet.go），不收玩家的指令
		}
		c := petCommandFor(pf, skill, target)
		ft.petCmd = &c
		w.tryResolve(ft.room)
	})
}

// petCommandFor 是宠物指令的校验（本体与手动指挥的陪打队友共用）：用第 skill 格的技能，不合格的当作什么也不做。
func petCommandFor(pf *battle.Fighter, skill, target int) battle.Command {
	c := battle.Command{Kind: battle.None}
	if skill >= 0 && skill < len(pf.Skills) {
		if s := pf.Skills[skill]; s != nil && (s.Field == 0 || s.Field == 1) {
			c = battle.Command{Kind: battle.Attack, Target: target, Skill: s}
		}
	}
	return c
}

// tryResolve：这场战斗里每个玩家还在场上的人与宠物都下了指令就结算（BATTLE_ActionSelectCheck）。
func (w *World) tryResolve(room *battleRoom) {
	for _, m := range room.members {
		ft := m.fight
		if ft.b.F[ft.slot].Alive() && ft.cmd == nil {
			return
		}
		if pf := ft.b.F[ft.slot+5]; ft.pet >= 0 && pf.Alive() && ft.petCmd == nil {
			return
		}
	}
	w.resolveTurn(room)
}

func (w *World) resolveTurn(room *battleRoom) {
	cmds := map[int]battle.Command{}
	for _, m := range room.members {
		ft := m.fight
		if ft.cmd != nil {
			cmds[ft.slot] = *ft.cmd
		}
		if ft.petCmd != nil {
			cmds[ft.slot+5] = *ft.petCmd
		}
	}
	// 主人已被击飞退场（不在 room.members 中）或已倒下但宠仍存活：兜底让无主活宠随机自主行动，不受控也不发呆。
	for side := 0; side < 2; side++ {
		for off := 0; off < 5; off++ {
			hs := side*battle.SideOffset + off
			ps := hs + 5
			pf := room.b.F[ps]
			if pf == nil || !pf.Pet || !pf.Alive() {
				continue
			}
			if hf := room.b.F[hs]; hf == nil || !hf.Alive() {
				if _, has := cmds[ps]; !has {
					cmds[ps] = w.randomPetCommand(room.b, pf)
				}
			}
		}
	}
	ev := room.b.Resolve(cmds)
	if room.vsTeam {
		room.memory().observe(ev) // 对手脑子的场面记忆：上回合谁挨了打、谁在防御（vsbrain.go）
	}
	for _, m := range room.members {
		w.afterMemberTurn(m, ev)
	}
	room.turn++
	msg := &proto.BattleTurn{Turn: room.turn, Events: make([]proto.BattleEvent, 0, len(ev))}
	for _, x := range ev {
		msg.Events = append(msg.Events, proto.BattleEvent{Actor: x.Actor, Kind: string(x.Kind), Target: x.Target,
			Result: string(x.Result), Damage: x.Damage, HP: x.HP, Dead: x.Dead, OK: x.OK, Skill: x.Skill,
			Status: x.Status, Guardian: x.Guardian, Combo: x.Combo, ActorHp: x.ActorHP, MpDamage: x.MPDamage, Guarded: x.Guarded,
			PetDamage: x.PetDamage, RideHp: x.RideHP, Fall: x.Fall, Effect: x.Effect, ActorMp: x.ActorMP, Shoot: x.Shoot, Fly: x.Fly,
			Icon: x.Icon, Stat: x.Stat, StatVal: x.StatVal,
			Name: x.Name, Sprite: x.Sprite, Level: x.Level, MaxHp: x.MaxHP, Att: x.Att, Coop: x.Coop})
	}
	for _, m := range room.members {
		m.client.Send(msg)
	}
	w.sendWatchers(room, msg)
	if room.pvp {
		w.duelDeaths(room) // BATTLE_AddDuelPoint
	}
	if over, win := room.b.Over(); over {
		w.endBattle(room, win)
		return
	}
	// 逃走的人马上离开战斗（BATTLE_Exit），其他人继续打；被击飞的人也离开（BATTLE_UltimateExtra），传回记录点。
	// 先统一收集退场集合（含本体退场连带撤出的所有分身），再逐一结算，杜绝先清空 cl.fight 后外层解引用 panic！
	type exitEntry struct {
		m           *entity
		escaped     bool
		flown       bool
		cloneFollow bool
	}
	exitSet := map[*entity]bool{}
	var exits []exitEntry
	for _, m := range room.members {
		if m.fight == nil {
			continue
		}
		p := room.b.F[m.fight.slot]
		if !p.Escaped && !p.Flown {
			continue
		}
		if !exitSet[m] {
			exitSet[m] = true
			exits = append(exits, exitEntry{m: m, escaped: p.Escaped, flown: p.Flown})
		}
		// 若本体逃走或被击飞，同房间的分身一并撤出战斗，避免只剩分身卡住房间或本体继续观战
		if !m.isClone {
			for _, cl := range room.members {
				if cl.isClone && cl.cloneOwner == m.id && cl.fight != nil && !exitSet[cl] {
					exitSet[cl] = true
					exits = append(exits, exitEntry{m: cl, escaped: true, cloneFollow: true})
				}
			}
		}
	}
	var flown []*entity
	for _, ex := range exits {
		if ex.m.fight == nil {
			continue
		}
		if ex.cloneFollow {
			ex.m.fight.b.F[ex.m.fight.slot].Escaped = true
		}
		if room.pvp && ex.escaped && !ex.cloneFollow {
			w.duelEscape(room, ex.m)
		}
		room.removeMember(ex.m)
		w.endMember(ex.m, -1)
		if ex.flown {
			flown = append(flown, ex.m)
		}
	}
	// 被击飞的最后再送回记录点：本体带着分身队时，分身要先离开战斗才跟得过去
	for _, m := range flown {
		w.flownHome(m)
	}
	for _, ex := range exits {
		if ex.escaped && !ex.flown && !ex.cloneFollow {
			w.disbandClonesAfterEscape(ex.m)
		}
	}
	if room.vsTeam && !vsHasOurs(room) {
		// 对手队伍：我方的人都离场了（本体被击飞 / 逃跑成功，带着队友一起走）而 battle.Over 没判结束（队友的宠物还站着）：
		// 这场到此为止，对手一起清场，onEnd 恰好一次（击飞 = lose，逃跑 = escape）
		res := "lose"
		var outs []*entity
		for _, ex := range exits {
			if ex.m.vsFoe {
				continue
			}
			outs = append(outs, ex.m)
			if !ex.m.isClone && !ex.cloneFollow && !ex.flown && ex.escaped {
				res = "escape"
			}
		}
		w.vsFinish(room, res, outs)
	}
	if len(room.members) == 0 {
		if room.timer != nil {
			room.timer.Stop()
		}
		w.endWatchers(room) // 全跑光了：观战的人也回地图
		return
	}
	for _, m := range room.members {
		if w.squadManual(m) {
			w.sendBattleSquad(m) // 手动指挥时队友的宠物、气每回合都会变：重送一次资料（全自动时不送，开战与点开关时才送，不多占默认战斗的流量）
		}
	}
	room.lastEvents = len(ev)
	w.armTurnTimer(room, len(ev))
	w.submitCloneCommands(room, len(ev))
}

// noPenalty：这场战斗没有倒下 / 被击飞的魅力、忠诚度惩罚（原版只有 P_vs_E 有）：决斗、对手队伍（vsteam.go）。
func (r *battleRoom) noPenalty() bool { return r.pvp || r.vsTeam }

// removeMember 把 m 从这场战斗的玩家里拿掉（它的 fight 不动）。
func (r *battleRoom) removeMember(m *entity) {
	for i, x := range r.members {
		if x == m {
			r.members = append(r.members[:i:i], r.members[i+1:]...)
			return
		}
	}
}

// afterMemberTurn 是一回合结算后 m 自己的部分：宠物栏、装备磨损、道具消耗。
func (w *World) afterMemberTurn(e *entity, ev []battle.Event) {
	ft := e.fight
	w.afterTurn(e, ev)
	if ft.itemsDirty {
		ft.itemsDirty = false
		e.char.Items = e.inv.String()
		w.sendInventory(e)
	}
	if ft.petsDirty {
		ft.petsDirty = false
		e.char.Pets = e.pets.String()
		w.sendPets(e)
	}
	// 道具在实际用出去时才消耗（行动前倒下就没用掉；没有效果的道具大多也照样用掉，见 battle/item.go）
	if ft.cmd != nil && ft.cmd.Kind == battle.UseItem {
		src := e // 手动指挥的陪打队友用的是本体道具栏里的那一件（fight.itemFrom，用户 2026-12-02 定）
		if ft.itemFrom != nil && ft.itemFrom.inv != nil {
			src = ft.itemFrom
		}
		for _, x := range ev {
			if x.Actor == ft.slot && x.Consume {
				if it := src.inv[ft.cmd.ItemSlot]; it != nil {
					if def := w.game.Items[it.ID]; def != nil && def.UseFunc == "ITEM_useMagic" && def.Uses-it.Used > 0 {
						it.Used++ // 有次数（damagebreak）的施法道具先扣次数
					} else if it.Pile = it.count() - 1; it.Pile <= 0 || x.ConsumeAll {
						src.inv[ft.cmd.ItemSlot] = nil
					}
					src.char.Items = src.inv.String()
					w.sendInventory(src)
				}
				break
			}
		}
	}
	ft.cmd, ft.petCmd, ft.itemFrom, ft.squadYield = nil, nil, nil, false
	ft.turnManual = w.squadManual(e)
}

// endBattle 结算这场战斗的每个玩家，最后以队长的结果调用 onEnd。
func (w *World) endBattle(room *battleRoom, win int) {
	if room.timer != nil {
		room.timer.Stop()
	}
	if room.vsTeam {
		if room.ended {
			return
		}
		room.ended = true
	}
	result := ""
	members := append([]*entity(nil), room.members...)
	var flown, escaped []*entity
	first := true
	for _, m := range members {
		if m.fight != nil && m.fight.b.F[m.fight.slot].Flown {
			flown = append(flown, m)
		} else if m.fight != nil && m.fight.b.F[m.fight.slot].Escaped && !m.isClone {
			escaped = append(escaped, m)
		}
		r := w.endMember(m, win)
		if first && !m.vsFoe { // 队长（我方第一个）的结果就是整场的结果；对手队伍的对手排在后面，不算
			result, first = r, false
		}
	}
	if room.vsBoth {
		switch win {
		case 0:
			result = "win"
		case 1:
			result = "lose"
		default:
			result = "abort"
		}
	} else if room.vsTeam && first { // 我方一个人都不在了（不该发生；兜底）：算中断，onEnd 照样恰好一次
		result = "abort"
	}
	if room.vsTeam { // onEnd 的 members 只给我方（对手实体到这里就清掉了：fight 已是 nil，没有任何表留着它们）
		members = slices.DeleteFunc(members, func(m *entity) bool { return m.vsFoe })
	}
	// 整场一起结束时被击飞的人也要传回记录点（BATTLE_UltimateExtra）；等全员结算完再送，分身才跟得上本体
	for _, m := range flown {
		w.flownHome(m)
	}
	for _, m := range escaped {
		w.disbandClonesAfterEscape(m)
	}
	room.members = nil
	w.endWatchers(room)
	if room.onEnd != nil && result != "" {
		room.onEnd(result, members)
	}
}

// disbandClonesAfterEscape：分身队（本体 + 分身）遇敌逃跑成功后自动解散、收回分身（用户定，2026-11-26）。
// 真人队友的队伍照原版在 endMember 里由队长逃走解散。要在这场的退场结算全部跑完后才调用：分身那时都已离开战斗。
// 本体被击飞时只剩分身不拆队的规则不在这里（走 flownHome）。
func (w *World) disbandClonesAfterEscape(e *entity) {
	if e == nil || e.isClone || e.fight != nil || !w.onlyClonesInParty(e) {
		return
	}
	if n := w.clearClones(e); n > 0 {
		w.sysMsg(e, fmt.Sprintf("【分身队伍】逃跑成功，分身队已解散，收回 %d 名分身。", n), colorYellow)
	}
}

// endMember 结算一个玩家：赢了按打倒的敌人给经验（battle.c 的经验分配 + CHAR_LevelUpCheck），倒下的人 HP 回到 1。回传结果。
func (w *World) endMember(e *entity, win int) string {
	ft := e.fight
	e.fight = nil
	w.flushTrash(e) // 战斗中外挂要销毁的肉、杂物（/trash）：先腾出格子，这一场的掉落才放得进来
	p := ft.b.F[ft.slot]
	res := &proto.BattleEnd{Result: "lose"}
	switch {
	case p.Escaped:
		res.Result = "escape"
	case win == ft.slot/battle.SideOffset:
		res.Result = "win"
	}
	pvp := ft.room.pvp
	noReward := pvp || ft.room.vsTeam // 没有经验、掉落、倒下的惩罚（对手队伍的奖励归调用方，vsteam.go）；DP 与决斗收尾只有 pvp
	c := &e.char
	c.HP, c.MP = p.HP, p.MP
	c.Items = e.inv.String() // 战斗中的耐久磨损
	e.lastBattleEnd = w.now()
	if e.visualHold {
		e.stayHoldUntil = e.lastBattleEnd.Add(15 * time.Second)
	}
	if p.HP <= 0 {
		c.HP = 1 // 原版：战斗结束时倒下的角色复活为 HP 1
		if !e.staySafeOff {
			e.stay = false // 战败自动关闭原地遇敌，防止残血连环暴毙（外挂把「危险时停止遇敌」关掉的不关）
		}
	}
	res.Pets = []proto.PetResult{}
	if res.Result == "win" && !noReward {
		if !e.isClone {
			// 战斗结束时还活着的才拿得到经验（三份怎么算见 battleExp）
			charExp, petExp, rideExp := w.battleExp(e, ft)
			if p.HP > 0 {
				res.Exp = charExp
				res.LevelUp = w.gainExp(e, res.Exp)
				res.Items = w.giveDrops(e, ft.b)
				w.awardBattleVouchers(e, ft)
			}
			res.Pets = w.petResult(e, ft, petExp)
			if p.HP > 0 {
				res.Pets = append(res.Pets, w.rideResult(e, ft, rideExp)...)
			}
		} else if p.HP > 0 && e.cloneMate == nil {
			// 庄园助战的模拟族人：在这场战斗中真实获得经验、自动按本体倾向加点与升级宠物（陪打队友不在这里长，改由下面的 cloneAlign 对齐本体）
			charExp, petExp, rideExp := w.battleExp(e, ft)
			ups := w.gainExp(e, charExp)
			if e.char.Points > 0 {
				w.cloneAutoAllocatePoints(e)
			}
			w.petResult(e, ft, petExp)
			w.rideResult(e, ft, rideExp)
			e.level = e.char.Level
			if ups > 0 {
				w.partyUpdate(e)
				w.refreshCloneAppearance(e)
			}
		}
	}
	w.settleRide(e, ft)
	if p.HP <= 0 && !noReward && !p.Flown && !e.isClone { // 被击飞的走 UltimateExtra 那一套（afterTurn），不再算普通倒下
		// BATTLE_NormalDeadExtra（只有 P_vs_E）：玩家倒下魅力 CH_FIX_PLAYERDEAD（10 级以下减半）
		div := 1
		if c.Level <= 10 {
			div = 2
		}
		c.Charm = max(0, min(100, c.Charm+battle.CHFixPlayerDead/div))
	}
	w.settlePet(e, ft)
	if e.isClone {
		// 陪打队友战后对齐本体（本体在同一场先结算，升了级这里就跟上；宠物按逐级记录对齐，不重抽成长）
		if e.cloneMate != nil && w.cloneAlign(w.players[e.cloneOwner], e) {
			w.partyUpdate(e)
			w.refreshCloneAppearance(e)
		}
		w.fullHeal(e) // 分身战后自动满血满蓝（含出战宠），单机五开挂机无需逐个喂肉
	}
	c.Magic = magicString(e.magic)
	if p.Pig > 0 && c.Pig != p.Pig { // 战斗中变成乌力（PETSKILL_BecomePig）：出来还是乌力，变身取消
		c.Pig, e.metamo = p.Pig, nil
		w.updateSprite(e)
	}
	res.Level = c.Level
	e.client.Send(res)
	w.stayStopCheck(e)
	if pvp {
		w.duelResult(e, ft)
		if p.HP <= 0 || p.Escaped {
			w.warLose(e) // 家族对战：出局（CheckLeavePK 送出场）
		}
	}
	w.sendStatus(e)
	if !e.vsFoe {
		w.broadcastMark(e) // CHAR_sendBattleEffect(OFF)（对手不在地图上，没有人要通知）
	}
	// 逃走：CHAR_DischargePartyNoMsg（队长逃走就解散）。分身队（本体 + 分身）也要解散，但要等分身都结算完再拆，
	// 由 disbandClonesAfterEscape 在这场的退场结算全部跑完后处理（这里先拆会把还在结算的分身提前移出地图）
	if p.Escaped && !e.isClone && !w.onlyClonesInParty(e) {
		w.leaveParty(e, false)
	}
	if ft.pet >= 0 || p.Ride != nil {
		e.char.Pets = e.pets.String()
		w.sendPets(e)
	}
	w.saveProgress(e)
	return res.Result
}

// battleExp 是这场的三份经验：人物、出战宠物、骑宠（都乘上了经验倍率 rules.expRate）。
//
// 原版 BATTLE_AddExp（rules.shareExp: false）：各拿自己打倒的敌人，按各自与敌人的等级差折算（KillExp）；
// 骑宠是人物骑着时打倒的（含合击），按骑宠的等级折算后每只 × 0.6（取整）；
// 人物、出战宠物、骑宠三份最后都乘智慧之果（宠物用主人的，BATTLE_GetExp）。
//
// 经验共享（额外新功能，预设）：人物、出战宠物（含中途收回的那只打倒的）、骑宠打倒的敌人全部加起来，
// 按战斗结束时还在场的三者里最低的等级折算、乘智慧之果，三者都拿这么多（不是平分）。
func (w *World) battleExp(e *entity, ft *fight) (char, pet, ride int) {
	f := ft.b.F[ft.slot]
	var rp *Pet
	if f.Ride != nil && !f.Ride.Fell && e.pets.Ride >= 0 {
		rp = e.pets.Pets[e.pets.Ride]
	}
	// 判定击杀者是否属于 e 本人、e 的宠物，或同队的本体/分身（及其宠物）
	ownerID := e.id
	if e.isClone && e.cloneOwner > 0 {
		ownerID = e.cloneOwner
	}
	isTeamMember := func(m *entity) bool {
		if m == nil {
			return false
		}
		if m.id == ownerID {
			return true
		}
		return m.isClone && m.cloneOwner == ownerID
	}
	ownedKill := func(x *battle.Fighter) bool {
		if x.KilledBySlot(ft.slot) || x.KilledBySlot(ft.slot+5) {
			return true
		}
		if km := ft.room.member(x.KilledBy); isTeamMember(km) {
			return true
		}
		if x.CoopKillers != 0 {
			for slot := 0; slot < battle.SideOffset; slot++ {
				if x.CoopKillers&(1<<uint(slot)) != 0 {
					if km := ft.room.member(slot); isTeamMember(km) {
						return true
					}
				}
			}
		}
		return false
	}
	if w.Rules.ShareExp {
		level := e.char.Level
		if pf := ft.b.F[ft.slot+5]; ft.pet >= 0 && pf != nil && pf.Alive() {
			level = min(level, pf.Level)
		}
		if rp != nil {
			level = min(level, rp.Level)
		}
		total := 0
		for _, x := range ft.b.F {
			if x != nil && x.Enemy() && x.HP <= 0 && ownedKill(x) {
				total += battle.KillExp(x.Exp, level, x.Level)
			}
		}
		n := e.addExp.boost(w.Rules.scaleExp(total))
		if expPct := w.getManorBonuses(e).ExpPct; expPct > 0 {
			n += n * expPct / 100
		}
		return n, n, n
	}
	for _, x := range ft.b.F {
		if x != nil && x.Enemy() && x.HP <= 0 && x.KilledBySlot(ft.slot) {
			char += battle.KillExp(x.Exp, e.char.Level, x.Level)
			if rp != nil && x.KilledRideBy(ft.slot) {
				ride += int(float64(battle.KillExp(x.Exp, rp.Level, x.Level)) * 0.6)
			}
		}
	}
	// 智慧之果三份都乘：原版 BATTLE_GetExp 对宠物（出战宠和骑宠都是 CHAR_TYPEPET）用主人的 CHAR_WORKITEM_ADDEXP。
	// 以前骑宠漏乘，主人吃了 +100% 智慧之果时骑宠只剩人物的 0.6 ÷ 2 = 0.3 倍。
	cExp, pExp, rExp := e.addExp.boost(w.Rules.scaleExp(char)), e.addExp.boost(w.Rules.scaleExp(w.petKillExp(ft))), e.addExp.boost(w.Rules.scaleExp(ride))
	if expPct := w.getManorBonuses(e).ExpPct; expPct > 0 {
		cExp += cExp * expPct / 100
		pExp += pExp * expPct / 100
		rExp += rExp * expPct / 100
	}
	return cExp, pExp, rExp
}

// gainExp 加经验并检查升级，返回升了几级（CHAR_LevelUpCheck）：

// 每升一级 +3 点、魅力 +2（上限 100）、DP +（新等级 × 10）。
// gainExp 是 CHAR_LevelUpCheck + CHAR_HandleExp（_NEWOPEN_MAXEXP）：经验按级累计，够了就扣掉这一级所需、升一级，
// 每升一级送一次声望（levelUpFame，人物与宠物共用一张表）。回传升了几级。
func (w *World) gainExp(e *entity, exp int) int {
	if e.char.Level >= MaxLevel && !e.isClone {
		exp -= w.expPotDeposit(e, exp) // 已满级：这份经验本来只会堆在 c.Exp 里，有经验之壶的先存进壶（expjar.go）
	}
	return w.gainExpFame(e, exp, true)
}

// gainExpFame 同 gainExp 的升级部分；rewardFame 为 false 时升级不送声望（经验之壶升级用）。
func (w *World) gainExpFame(e *entity, exp int, rewardFame bool) int {
	c := &e.char
	c.Exp += exp
	ups, fame := 0, 0
	for c.Level < MaxLevel {
		next := w.game.Battle.NextLevelExp(c.Level)
		if next < 0 || c.Exp < next {
			break
		}
		c.Exp -= next
		fame += levelUpFame(c.Level + 1)
		c.DP += (c.Level + 1) * 10
		c.Level++
		ups++
	}
	c.Points += ups * w.Rules.LevelUpPoints
	c.Charm = min(100, c.Charm+ups*CharmPerLevel)
	if rewardFame && fame > 0 {
		w.earnFame(e, fame)
	}
	return ups
}

// StatUp 分配一点升级点数（原版 lssproto_SKUP：0 体力、1 腕力、2 耐力、3 敏捷）。
func (w *World) StatUp(charID, stat int) {
	w.Do(func() {
		e := w.players[charID]
		if e == nil || e.char.Points <= 0 || stat < 0 || stat > 3 {
			return
		}
		c := &e.char
		full := c.HP < 0
		*[]*int{&c.Vital, &c.Str, &c.Tgh, &c.Dex}[stat]++
		c.Points--
		if full {
			c.HP = -1
		}
		w.sendStatus(e)
		w.saveProgress(e)
	})
}

// giveDrops 是战利品分配（battle.c）：打倒的敌人身上的道具，每人最多拿 3 件，满 3 件后新道具一半机率随机换掉一件；
// 道具栏满了就拿不到。回传拿到的道具名。
func (w *World) giveDrops(e *entity, b *battle.Battle) []string {
	era := w.getEra(e)
	var got []int
	for _, f := range b.F {
		if f == nil || f.Player || f.HP > 0 {
			continue
		}
		for _, id := range f.Drops {
			if era < Era50 {
				if d := w.game.Items[id]; d != nil && ((d.ID >= 1546 && d.ID <= 1586) || d.ID == 1622 || strings.Contains(d.Memo, "宠物蛋") || strings.Contains(d.Memo, "融合") || strings.Contains(d.UseFunc, "Fusion")) {
					continue // 5.0 之前版本禁止掉落融合宠蛋药剂与水青芽等融合材料（不误伤 1612-1617 乌力斯坦肉等经典掉落）
				}
			}
			if len(got) < 3 {
				got = append(got, id)
			} else if w.rnd.IntN(2) == 1 {
				got[w.rnd.IntN(3)] = id
			}
		}
	}
	names := []string{}
	changed := false
	for _, id := range got {
		def := w.game.Items[id]
		if def == nil {
			continue
		}
		if w.addItem(e.inv, w.newItem(def)) < 0 {
			w.itemMsg(e, "道具栏已满，"+def.Name+"没能拿到。")
			continue
		}
		names = append(names, def.Name)
		changed = true
	}
	if changed {
		e.char.Items = e.inv.String()
		w.sendInventory(e)
	}
	return names
}

// statusOf 生成状态窗口数据（原版 menu.cpp 状态窗口显示的 pc.* 字段）。
// 四属性在存储里是建角点数 0..10，原版 pc.earth 等是 0..100，这里乘 10。HP 为 -1 时表示满。
func (w *World) statusOf(e *entity) *proto.Status {
	c := e.char
	s := w.stats(e)
	hp := c.HP
	if hp < 0 || hp > s.MaxHP {
		hp = s.MaxHP
	}
	next := 0
	if w.game.Battle != nil {
		next = max(0, w.game.Battle.NextLevelExp(c.Level))
	}
	return &proto.Status{Name: c.Name, Face: c.Face, Level: c.Level, Exp: c.Exp, NextExp: next,
		HP: hp, MaxHp: s.MaxHP, Mp: min(c.MP, s.MaxMP), MaxMp: s.MaxMP, Atk: s.Atk, Def: s.Def, Agi: s.Quick,
		Charm: s.Charm, DP: c.DP, Vital: c.Vital, Str: c.Str, Tgh: c.Tgh, Dex: c.Dex,
		Attrs: s.Attr[:], Hometown: c.Hometown, Trans: c.Trans,
		Points: c.Points, Fame: c.Fame / 100, Vouchers: w.getVouchers(e), Essence: w.getEssence(e)}
}

// saveProgress 在后台保存等级与各项数值。
func (w *World) saveProgress(e *entity) {
	if e == nil || e.isClone {
		return
	}
	c := e.char
	w.enqueue("prog:"+strconv.FormatInt(c.ID, 10), func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := w.db.SaveProgress(ctx, c); err != nil {
			w.log.Error("保存数值失败", "char", c.ID, "err", err)
		}
	})
}

// abandonBattle：战斗中下线，自己的部分作废（保留当前 HP，倒下的按 1），在场上的人与宠物当作离开；
// 没有别人了就整场作废，否则等其他人的指令。
func (w *World) abandonBattle(e *entity) {
	w.stopWatch(e, false) // 观战中下线
	ft := e.fight
	if ft == nil {
		return
	}
	room := ft.room
	if room.pvp {
		// CHAR_logout：决斗中下线 = BATTLE_EscapeDpSend（扣 DP 的 2 成给对方还站着的人平分），DP 马上记上
		w.duelEscape(room, e)
		e.char.DP = max(0, min(maxDuelPoint, e.char.DP+ft.dp))
	}
	room.removeMember(e)
	p := ft.b.F[ft.slot]
	p.Escaped = true

	if pf := ft.b.F[ft.slot+5]; pf != nil {
		pf.Escaped = true
	}
	e.char.HP, e.char.MP = max(1, p.HP), p.MP
	e.char.Magic = magicString(e.magic)
	w.settleRide(e, ft)
	if pf := ft.b.F[ft.slot+5]; ft.pet >= 0 && pf != nil && e.pets.Pets[ft.pet] != nil {
		e.pets.Pets[ft.pet].HP = max(1, pf.HP)
		e.char.Pets = e.pets.String()
	}
	e.fight = nil
	w.saveProgress(e)
	// 他带进来的分身与庄园族人助战一起退场：不留 AI 替已下线的人打完、照常结算奖励（整场作废，2026-11-27 修）
	w.withdrawClones(room, e)
	w.vsDissolveIfEmpty(room, []*entity{e}) // 对手队伍：我方没人了，对手一起退场，onEnd "abort"
	switch {
	case len(room.members) == 0:
		if room.timer != nil {
			room.timer.Stop()
		}
		w.endWatchers(room)
	default:
		w.tryResolve(room)
	}
}

// withdrawClones 让 owner 的分身与族人助战（cloneOwner == owner）当作逃走、离开这场战斗（不触发 onEnd）。
func (w *World) withdrawClones(room *battleRoom, owner *entity) {
	if owner == nil || owner.isClone {
		return
	}
	for _, cl := range append([]*entity(nil), room.members...) {
		if !cl.isClone || cl.cloneOwner != owner.id || cl.fight == nil {
			continue
		}
		ft := cl.fight
		ft.b.F[ft.slot].Escaped = true
		if pf := ft.b.F[ft.slot+5]; pf != nil {
			pf.Escaped = true
		}
		room.removeMember(cl)
		w.endMember(cl, -1)
	}
}

// statusOfFor 测试用：在世界协程里取一份状态。
func (w *World) statusOfFor(charID int) (st *proto.Status) {
	w.Do(func() {
		if e := w.players[charID]; e != nil {
			st = w.statusOf(e)
		}
	})
	return
}
