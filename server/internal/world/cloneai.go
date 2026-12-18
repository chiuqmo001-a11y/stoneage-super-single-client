package world

import (
	"fmt"
	"strings"

	"sa/server/internal/battle"
	"sa/server/internal/data"
)

// 陪打分身（dps / healer / control）的出手决策（2026-11-30 陪打升级）。
// 在原来的分身 AI 上补了五处短板，都只动出手决策，不加按钮、不加指令，不碰伤害公式。
// 头目战打法只在「头目战配置」下生效（用户 2026-12-01 定）：看玩家选的预设（/clone preset boss，本体的 cloneBossMode），
// 不看这场战斗是谁开的——NPC 开的战斗，只要玩家选的是刷怪配置，照刷怪打法。
//  1. 奶妈抬血线：头目战配置下全队（人与宠）≥2 个血 < 80% 或任一个 < 65% 就优先放全体恢复精灵；
//     刷怪配置下本方任何一个人物、宠物、骑宠的血 < 35% 才补（骑宠有自己的血条，咒术回复按缺的比例分给人和骑宠，所以算进去）。
//  2. 战斗中补气（只在头目战配置）：奶妈 / 控场剩余气 < 35 且场上还有敌人时占一回合回气（等于喝一瓶阿布的水，回 100），
//     每场最多 5 次，每次从本体扣 100 石币（石币不够就不补）。刷怪配置不补气、不扣石币。
//  3. 集火记忆：主号下攻击指令时记下目标（battleRoom.lastFocus）；主号这回合放精灵 / 吃药 / 防御时，只要那个目标还活着，
//     输出分身和宠物继续打它。头目战配置开场（还没有记忆）默认锁敌方等级最高、血上限最高的那只，不机械取前排左上角；刷怪配置取前排从上到下第一个。
//  4. 净化与控场：队友（主号、奶妈优先）中了石化 / 催眠 / 混乱 / 麻痹，奶妈（与控场）用身上装备的 MAGIC_StatusRecovery 解；
//     控场挑还没中异常、抗性低的高威胁目标；场上已有一只宠物在忠犬护主就够了。
//  5. 双奶分工：队里第 1 个奶妈是快奶（配点血敏），第 2 个是慢奶（血防）；已有更快的奶妈这回合放了全体恢复，
//     另一个只在还有人 < 45% 时再补，否则去解控 / 补气 / 合击；头目战配置第一回合全队满血、自己是慢奶时，预先放一次全体恢复兜住精灵王的先手群法。
//  6. 换宠：出战宠被打飞（Fighter.Flown，复活不了）后，这个分身的人物在自己下一个能行动的回合换上备用宠（cloneSpareSlot）；
//     能复活的（倒下、没被打飞）照旧先由奶妈复活。照抄本人的分身没有备用宠，不换。
const (
	bossHealCount    = 2    // 头目战配置：全队 ≥ 这么多个单位血量低于 bossHealBelowAll 就优先放全体恢复
	bossHealBelowAll = 0.80 //
	bossHealBelowAny = 0.65 // 头目战配置：任一个单位低于它也放
	bossHealSecond   = 0.45 // 已有更快的奶妈放了全体恢复：另一个只在还有人低于它时再补
	fieldHealBelow   = 0.35 // 刷怪配置的奶妈抬血线（2026-12-01 用户定：人物、宠物、骑宠任何一个低于 35% 才补；原来是 0.55）
	cloneRefillBelow = 35   // 气低于它就回气（只在头目战配置）
	cloneRefillMax   = 5    // 每场补气次数上限（只在头目战配置）
	cloneRefillGold  = 100  // 每次从本体扣的石币（一瓶阿布的水）
)

// cloneHostileSideFix 为 false 时回到旧行为（只给模拟器对照用）。
var cloneHostileSideFix = true

// cloneHostileMagic：对敌人放的异常类咒术（控场用）。
func cloneHostileMagic(m *data.Magic) bool {
	switch m.Func {
	case "MAGIC_StatusChange", "MAGIC_OtherStatusChange", "MAGIC_Weaken", "MAGIC_Barrier", "MAGIC_Nocast":
		return true
	}
	return false
}

// cloneStatusChar：异常状态 → 净化精灵参数里的字。
var cloneStatusChar = map[int]string{battle.StPoison: "毒", battle.StParalysis: "麻", battle.StSleep: "眠", battle.StStone: "石", battle.StDrunk: "醉", battle.StConfusion: "乱"}

// cloneCureStatus 是分身会去解的异常（会让人动不了或乱打）。
func cloneCureStatus(st int) bool {
	return st == battle.StStone || st == battle.StSleep || st == battle.StConfusion || st == battle.StParalysis
}

// magicStatusIndex：控场 / 净化精灵参数里写的是哪种异常（battle.St*，没有写 0）。
func magicStatusIndex(opt string) int {
	best, at := 0, len(opt)+1
	for st, ch := range cloneStatusChar {
		if k := strings.Index(opt, ch); k >= 0 && k < at {
			best, at = st, k
		}
	}
	return best
}

// cloneRoleOrdinal：cl 是队里同定位的第几个分身（0 起；队伍位置靠前的在前）。奶妈 / 控场 / 输出各自数。
func cloneRoleOrdinal(owner, cl *entity) int {
	if owner == nil || owner.party == nil {
		return 0
	}
	n := 0
	for _, m := range owner.party.slots {
		if m == cl {
			return n
		}
		if m != nil && m.isClone && m.cloneOwner == owner.id && m.cloneRole == cl.cloneRole {
			n++
		}
	}
	return n
}

// cloneHealerStyleFor：奶妈的配点风格。第 1 个固定血敏（快奶），第 2 个固定血防（慢奶，卡在精灵王群法之后把血拉回来）。
func cloneHealerStyleFor(owner, cl *entity, trait int) cloneAllocStyle {
	s := cloneHealerStyles[cloneRoleOrdinal(owner, cl)%len(cloneHealerStyles)]
	t := max(0, trait) % 4
	s.w[0] += t
	s.w[2] -= t
	return s
}

// cloneBossOf：分身 m 现在是不是头目战配置——看它本体选的预设（cloneBossMode），不看这场战斗是谁开的。
// 对手队伍的成员（vsFoe，没有本体）一律当头目战配置。
func (w *World) cloneBossOf(m *entity) bool {
	if m.vsFoe {
		return true
	}
	o := w.players[m.cloneOwner]
	return o != nil && o.cloneBossMode
}

// cloneBossSide：这场战斗 side 这一边有没有头目战配置的分身（集火的默认目标是全队共用的，一个本体一份配置，通常就是那一个）。
// 站在 0 边、没有对手队伍的战斗里，和以前的「整场有没有」一样（陪打队友只会在 0 边）；决斗里 1 边的陪打队友按自己这一边算。
func (w *World) cloneBossSide(room *battleRoom, side int) bool {
	for _, m := range room.members {
		if m.isClone && m.fight != nil && m.fight.slot/battle.SideOffset == side && w.cloneBossOf(m) {
			return true
		}
	}
	return false
}

// foeOrder 是站在 side 这一边的人眼里，对面的视觉站位：对面前排（宠物）从上到下，再后排（人物）从上到下。
// 0 边的人看 1 边是 19,17,15,16,18,14,12,10,11,13（从来如此）；1 边的人看 0 边是 9,7,5,6,8,4,2,0,1,3。
func foeOrder(side int) [10]int {
	base := (1 - side) * battle.SideOffset
	var out [10]int
	for i, off := range [10]int{9, 7, 5, 6, 8, 4, 2, 0, 1, 3} {
		out[i] = base + off
	}
	return out
}

// cloneUnitRatio 是战斗者 f 的血量比例：人物、宠物是自己的血；withRide 时骑着宠物的人物再把骑宠的血条算进去（取低的那个）。
// 骑宠有自己的血条（battle.Mount 的 HP / MaxHP，挨打时与人分摊），咒术回复也是按人与骑宠各缺多少分着回（battle/ride.go heal），
// 所以对骑着的人放一次恢复，血回到骑宠身上也算数。骑宠落马（HP 0）后这场战斗里补不到了，不算。
func cloneUnitRatio(f *battle.Fighter, withRide bool) float64 {
	r := float64(f.HP) / float64(f.MaxHP)
	if withRide && f.Ride != nil && f.Ride.MaxHP > 0 && f.Ride.HP > 0 && !f.Ride.Fell {
		r = min(r, float64(f.Ride.HP)/float64(f.Ride.MaxHP))
	}
	return r
}

// cloneSpareSlot：分身 m 的出战宠被打飞（Fighter.Flown）后换上哪一只备用宠（宠物栏格位），-1 不换。
// 备用宠是宠物栏 0 格（自己的战宠）与 3 格（备用战宠），按这个顺序找第一只这场没出过场（petUsed）的；都没有就不换。
// 照抄本人的分身宠物栏是本体的复制品，没有备用宠（cloneMate.spares 为空），本体又把照抄开着时也不换。
func (w *World) cloneSpareSlot(m *entity, ft *fight, b *battle.Battle) int {
	if m.cloneMate == nil || ft.pet < 0 {
		return -1
	}
	if o := w.players[m.cloneOwner]; o != nil && o.cloneMirror {
		return -1
	}
	if old := b.F[ft.slot+5]; old == nil || !old.Flown {
		return -1
	}
	for _, s := range m.cloneMate.spares {
		if s < 0 || s >= PetSlots || ft.petUsed[s] {
			continue
		}
		if p := m.pets.Pets[s]; p != nil && p.HP > 0 {
			return s
		}
	}
	return -1
}

// cloneFocusTarget 是输出分身（与宠物）这回合默认打谁：这一边的「主号」上次攻击的目标还活着就继续打它；
// 否则头目战配置锁等级最高、血上限最高的那只，刷怪配置取前排从上到下第一个。enemies 是对面站着的人，side 是出手的这一边。
func (w *World) cloneFocusTarget(room *battleRoom, side int, enemies []int, boss bool) int {
	b := room.b
	if lf := room.focusGet(side); lf >= 0 {
		if f := b.F[lf]; f != nil && f.Alive() {
			return lf
		}
	}
	best := enemies[0]
	if boss {
		for _, s := range enemies {
			f, g := b.F[s], b.F[best]
			if f.Level > g.Level || f.Level == g.Level && f.MaxHP > g.MaxHP {
				best = s
			}
		}
	}
	return best
}

// cloneAwake：睡着的目标挨一下普通攻击就醒（BATTLE_DamageWakeUp），输出分身不去打它：先清别的，等它自己醒。
func cloneAwake(b *battle.Battle, target int, enemies []int) int {
	if f := b.F[target]; f == nil || f.Status() != battle.StSleep {
		return target
	}
	for _, s := range enemies {
		if b.F[s].Status() != battle.StSleep {
			return s
		}
	}
	return target
}

func optInt(opt, key string) int {
	i := strings.Index(opt, key)
	if i < 0 {
		return 0
	}
	n, sign := 0, 1
	for _, r := range strings.TrimLeft(opt[i+len(key):], " :") {
		if r == '-' {
			sign = -1
			continue
		}
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n * sign
}

// cloneStatusChance 是 battle.statusChance 的估计（异常精灵这一下的成功率，百分比）：麻痹 20 − 抗性；其余 成 + 等级差（±30）+ 运气 − 抗性 − 体力占比项，最多 80。
func cloneStatusChance(me, f *battle.Fighter, st, per int) float64 {
	res := 0
	if st > 0 && st < len(f.Resist) {
		res = max(0, f.Resist[st])
	}
	if st == battle.StParalysis {
		return max(0, float64(20-res))
	}
	sum := f.Base[0] + f.Base[1] + f.Base[2] + f.Base[3]
	vit := 0.0
	if sum > 0 {
		vit = f.Base[0] / sum / 0.25 * 10
	}
	lv := max(-30, min(30, float64(me.Level-f.Level)))
	return max(0, min(80, float64(per)+lv+float64(me.Luck)-float64(res)-vit))
}

// cloneControlPick：控场分身这回合放哪一个异常精灵、打谁。
// 头目战对主将（等级最高、血上限最高的那只）优先上毒，其次昏睡 / 石化等（成功率 × 持续回合最高的）；主将没有一种成得了（抗性太高，成功率 0）就不白放，改控小弟；
// 之后按「成功率 × 威胁」挑还没中异常的目标。
func (w *World) cloneControlPick(m *entity, me *battle.Fighter, b *battle.Battle, cands []int, boss bool) (*data.Magic, int, bool) {
	type sp struct {
		mag     *data.Magic
		st, per int
		turn    int
	}
	var sps []sp
	for eq := 0; eq < data.EquipSlots; eq++ {
		mag, mp := w.equipMagic(m, eq)
		if mag == nil || mag.Field == 2 || mp > me.MP || !cloneHostileMagic(mag) {
			continue
		}
		st := magicStatusIndex(mag.Option)
		if st == 0 {
			continue
		}
		sps = append(sps, sp{mag, st, optInt(mag.Option, "成"), max(1, optInt(mag.Option, "turn"))})
	}
	if len(sps) == 0 {
		return nil, 0, false
	}
	if boss {
		king := cands[0]
		for _, s := range cands {
			f, g := b.F[s], b.F[king]
			if f.Level > g.Level || f.Level == g.Level && f.MaxHP > g.MaxHP {
				king = s
			}
		}
		var bestSp *sp
		bestV := 0.0
		for i := range sps {
			ch := cloneStatusChance(me, b.F[king], sps[i].st, sps[i].per)
			v := ch * float64(sps[i].turn)
			if sps[i].st == battle.StPoison && ch > 0 {
				v += 1e6 // 毒优先
			}
			if ch > 0 && v > bestV {
				bestSp, bestV = &sps[i], v
			}
		}
		if bestSp != nil {
			return bestSp.mag, king, true
		}
	}
	var bm *data.Magic
	bt, bestScore := 0, 0.0
	for _, t := range cands {
		f := b.F[t]
		if boss && f.Level >= 120 && f.MaxHP > 5000 { // 主将上面试过了
			continue
		}
		threat := float64(f.Atk) + float64(f.MaxHP)*0.1
		for i := range sps {
			if sc := cloneStatusChance(me, f, sps[i].st, sps[i].per) * threat; sc > bestScore {
				bm, bt, bestScore = sps[i].mag, t, sc
			}
		}
	}
	return bm, bt, bm != nil
}

// submitCloneCommands 按每个分身的战术定位（dps/healer/control）自动填写人与宠物的指令。
// events 是上一回合的事件数（决定自动推进前要等多久的演出）。
//
// 手动指挥（用户 2026-12-02 定，squad.go）：本体开着「手动」时，陪打队友（和他的宠物）这里不填，等玩家下指令；
// 默认全自动，这里和以前一样。
func (w *World) submitCloneCommands(room *battleRoom, events int) {
	if room == nil || room.b == nil {
		return
	}
	w.submitFallenPetCommands(room) // 人物倒下的真人，宠物自己随机行动（fallenpet.go）；要在「真人还欠指令」的判断之前
	if !w.fillCloneCommands(room, false) {
		return
	}
	// 若本方所有真人玩家（含其出战宠）都已阵亡或无需下指令，自动推进回合；还在等玩家下指令的手动队友也算「还欠指令」
	if !w.realOwed(room) {
		w.armCloneAutoTurn(room, events)
	}
}

// realOwed：还有真人玩家（含其出战宠）、或手动指挥中的队友欠这一回合的指令。
func (w *World) realOwed(room *battleRoom) bool {
	b := room.b
	for _, m := range room.members {
		if m.fight == nil || m.isClone && !w.squadManualFor(room, m) {
			continue
		}
		ft := m.fight
		if b.F[ft.slot].Alive() && ft.cmd == nil {
			return true
		}
		if pf := b.F[ft.slot+5]; ft.pet >= 0 && pf != nil && pf.Alive() && ft.petCmd == nil {
			return true
		}
	}
	return false
}

// fillCloneCommands 替陪打分身填还没有的人与宠物指令；ignoreManual 为真时手动指挥的队友也由 AI 补
// （切成自动、到时间、自动战斗让路用）。回传 false 是场上已没有敌人，什么也没填。
func (w *World) fillCloneCommands(room *battleRoom, ignoreManual bool) bool {
	b := room.b
	// 每个成员按自己站的边算「我方」与「敌方」（2026-12-02：对手队伍与决斗里站 1 边的陪打队友也走这一套）。
	// foes[side] 是 side 这一边看到的对面还站着的人，按屏幕视觉站位排：对面前排从上到下 → 对面后排从上到下（0 边看 1 边：19,17,15,16,18,14,12,10,11,13）
	var foes [2][]int
	for side := 0; side < 2; side++ {
		for _, slot := range foeOrder(side) {
			if f := b.F[slot]; f != nil && f.Alive() {
				foes[side] = append(foes[side], slot)
			}
		}
	}
	side1AI := false // 1 边有没有电脑控制的成员（决斗里对方的陪打队友、对手队伍）
	for _, m := range room.members {
		if m.isClone && m.fight != nil && m.fight.slot/battle.SideOffset == 1 {
			side1AI = true
			break
		}
	}
	if len(foes[0]) == 0 && (!side1AI || len(foes[1]) == 0) {
		return false
	}
	// 这一边这回合集火打谁：同一边的输出共用一个（算一次）
	var focusMemo [2]int
	var focusDone [2]bool
	focusOf := func(side int) int {
		if !focusDone[side] {
			focusDone[side] = true
			var t int
			if w.vsFoeSide(room, side) {
				cands := foes[side]
				if room.vsBrain[side].Detour { // 会绕开光 / 镜的脑子：目标身上有光 / 镜的先不打（vsbrain_react.go）
					cands = vsAvoidShielded(b, cands)
				}
				t = w.vsFocusTarget(room, side, cands) // 对手队伍：没有本体可跟，按能打倒的 → 奶妈 → 血比例最低的人物挑（vsteam.go）
			} else {
				t = w.cloneFocusTarget(room, side, foes[side], w.cloneBossSide(room, side))
			}
			focusMemo[side] = cloneAwake(b, t, foes[side])
		}
		return focusMemo[side]
	}

	// pickHurtAlly：本方血量比例低于 threshold 的单位有几个、最低的是谁；withRide 时骑着的人物连骑宠的血一起算（cloneUnitRatio）
	pickHurtAlly := func(side int, threshold float64, withRide bool) (int, int) {
		best, bestRatio, hurtCnt := -1, threshold, 0
		for slot := side * battle.SideOffset; slot < (side+1)*battle.SideOffset; slot++ {
			f := b.F[slot]
			if f == nil || !f.Alive() || f.MaxHP <= 0 {
				continue
			}
			r := cloneUnitRatio(f, withRide)
			if r < threshold {
				hurtCnt++
				if r < bestRatio {
					bestRatio = r
					best = slot
				}
			}
		}
		return best, hurtCnt
	}
	// teamHurt：本方（人与宠）有几个单位血量低于 th、最低的比例是多少、是谁。
	teamHurt := func(side int, th float64) (cnt int, lowest float64, who int) {
		lowest, who = 1, -1
		for slot := side * battle.SideOffset; slot < (side+1)*battle.SideOffset; slot++ {
			f := b.F[slot]
			if f == nil || !f.Alive() || f.MaxHP <= 0 {
				continue
			}
			r := float64(f.HP) / float64(f.MaxHP)
			if r < th {
				cnt++
			}
			if r < lowest {
				lowest, who = r, slot
			}
		}
		return
	}

	pickDeadAlly := func(side int) int {
		for slot := side * battle.SideOffset; slot < (side+1)*battle.SideOffset; slot++ { // 从 0 开始扫：主号最优先
			f := b.F[slot]
			if f != nil && f.Player && !f.Alive() && !f.Escaped && !f.Flown {
				return slot
			}
		}
		// 人都站着：复活倒下的宠物，主号的宠物（位置 side×10+5）排在最前（宠物倒下以前没人管）
		for slot := side*battle.SideOffset + 5; slot < (side+1)*battle.SideOffset; slot++ {
			f := b.F[slot]
			if f != nil && f.Pet && !f.Alive() && !f.Escaped && !f.Flown {
				return slot
			}
		}
		return -1
	}

	tryEquipMagic := func(m *entity, me *battle.Fighter, match func(*data.Magic) bool, target int, preferGroup bool) (battle.Command, bool) {
		var fallback *battle.Command
		for eqSlot := 0; eqSlot < data.EquipSlots; eqSlot++ {
			mag, mp := w.equipMagic(m, eqSlot)
			if mag == nil || mag.Field == 2 || mp > me.MP || !match(mag) {
				continue
			}
			t := target
			isGroup := mag.Target == 2 || mag.Target == 3 || mag.Target == 8
			own, opp := 20+me.Side(), 21-me.Side() // 20 是 0..9 位置整边、21 是 10..19：我方全体与敌方全体按出手的这一边换
			if mag.Target == 8 && cloneHostileSideFix && cloneHostileMagic(mag) {
				t = opp // 「点哪边就是哪边全体」的异常精灵（石化的精灵 Lv5 等）：打敌方全体；以前一律当成我方全体，控场分身放在自己人身上、白白放空
			} else if mag.Target == 2 || mag.Target == 8 {
				t = own // 我方全体
			} else if mag.Target == 3 {
				t = opp // 敌方全体
			} else if mag.Target == 0 {
				t = me.Slot
			}
			if !magicTargetValid(mag, t) {
				continue
			}
			c := battle.Command{Kind: battle.Magic, Target: t, Magic: mag, MP: mp}
			if preferGroup && isGroup {
				return c, true
			}
			if !preferGroup && !isGroup {
				return c, true
			}
			if fallback == nil {
				cc := c
				fallback = &cc
			}
		}
		if fallback != nil {
			return *fallback, true
		}
		return battle.Command{}, false
	}
	isHeal := func(mg *data.Magic) bool { return mg.Func == "MAGIC_Recovery" || mg.Func == "MAGIC_OtherRecovery" }

	// 换宠：出战宠被打飞、还有备用宠，这回合人物的行动改成换宠（battle.PetSwap，同真人玩家换宠的 BattleCommand：收回倒下 / 飞走的、叫出备用宠，新宠这回合不行动）
	swapCmd := func(m *entity, ft *fight) (battle.Command, bool) {
		s := w.cloneSpareSlot(m, ft, b)
		if s < 0 && room.brainOf(m).Swap { // 对手脑子的主动换宠：宠物倒下（没被打飞）又没有奶妈能复活，也换（vsbrain_act.go）
			s = w.vsDeadSpare(room, m, ft, ft.slot/battle.SideOffset)
		}
		if s < 0 {
			return battle.Command{}, false
		}
		ft.swapTo = s
		return battle.Command{Kind: battle.PetSwap, Target: -1, Swap: w.petFighter(m, s, ft.slot+5)}, true
	}

	// 净化：本方有人中了要解的异常，主号最优先、其次奶妈，最后是别的；用身上装备的 MAGIC_StatusRecovery（参数的字对得上那种异常，或「全」）
	cureCmd := func(m *entity, me *battle.Fighter, side int, onlyKey bool) (battle.Command, bool) {
		var prio []int
		prio = append(prio, side*battle.SideOffset) // 主号
		for _, x := range room.members {
			if x.isClone && x.cloneRole == cloneRoleHealer && x.fight != nil && x.fight.slot/battle.SideOffset == side {
				prio = append(prio, x.fight.slot)
			}
		}
		if !onlyKey {
			for slot := side * battle.SideOffset; slot < (side+1)*battle.SideOffset; slot++ {
				prio = append(prio, slot)
			}
		}
		for _, slot := range prio {
			f := b.F[slot]
			if f == nil || !f.Alive() || !cloneCureStatus(f.Status()) {
				continue
			}
			ch := cloneStatusChar[f.Status()]
			if c, ok := tryEquipMagic(m, me, func(mg *data.Magic) bool {
				return mg.Func == "MAGIC_StatusRecovery" && (strings.Contains(mg.Option, ch) || strings.Contains(mg.Option, "全"))
			}, slot, false); ok {
				return c, true
			}
		}
		return battle.Command{}, false
	}

	// 补气：占一回合（等于喝一瓶阿布的水，回 100），只在头目战配置，每场每一边限 5 次，每次从本体扣 100 石币；刷怪配置不补气、不扣石币。
	// 对手队伍的成员没有本体：补气不扣任何人的钱，次数上限照旧（1 边自己数）
	refillCmd := func(m *entity, me *battle.Fighter) (battle.Command, bool) {
		cnt := room.refillCount(me.Side())
		if !w.cloneBossOf(m) || me.MP >= cloneRefillBelow || *cnt >= cloneRefillMax {
			return battle.Command{}, false
		}
		cmd := battle.Command{Kind: battle.UseItem, Target: me.Slot, ItemFunc: "ITEM_useRecovery", ItemArg: "气100", ItemName: "阿布的水", ItemSlot: data.EquipSlots}
		if m.vsFoe {
			*cnt++
			return cmd, true
		}
		owner := w.players[m.cloneOwner]
		if owner == nil || owner.char.Gold < cloneRefillGold {
			return battle.Command{}, false
		}
		owner.char.Gold -= cloneRefillGold
		*cnt++
		w.sendStatus(owner)
		w.sysMsg(owner, fmt.Sprintf("【分身补气】%s 的气只剩 %d，占一回合回气（相当于一瓶阿布的水），扣你 %d 石币（本场第 %d/%d 次）。", m.name, me.MP, cloneRefillGold, *cnt, cloneRefillMax), colorYellow)
		return cmd, true
	}

	// 双奶分工：这一边的队里第几个奶妈（按队伍位置）；healerN 是这一边有几个奶妈
	healerOrd := map[*entity]int{}
	var healerN [2]int
	for _, m := range room.members {
		if m.isClone && m.fight != nil && m.cloneRole == cloneRoleHealer {
			sd := m.fight.slot / battle.SideOffset
			healerOrd[m] = healerN[sd]
			healerN[sd]++
		}
	}
	var groupHealed [2]bool   // 这回合这一边已经有奶妈选了全体恢复
	var guardianTaken [2]bool // 这回合这一边已经有一只宠物选了忠犬护主
	if room.vsTeam {
		room.memory().newTurn(room.turn) // 对手脑子的「本回合」记录（换宠、上光镜守的限额），vsbrain.go
	}
	// 对手脑子的宠物技能打分要等所有人物的指令都定了才做（要看队友的控场咒术、有几个队友普攻同一个目标），先排队
	type petJob struct {
		m       *entity
		ft      *fight
		pf      *battle.Fighter
		side    int
		enemies []int
		focus   int
	}
	var petJobs []petJob

	for _, m := range room.members {
		if !m.isClone || m.fight == nil {
			continue
		}
		// 手动指挥的队友（用户 2026-12-02 定）：人物还站着就等玩家下指令，这里不替他和他的宠物填；
		// 人物倒下后没有指令选单，他的宠物照旧由这里出招（同本体倒下后的规矩，不让回合卡住）
		if !ignoreManual && w.squadManualFor(room, m) && !m.fight.humanFallen() {
			continue
		}
		ft := m.fight
		me := b.F[ft.slot]
		role := m.cloneRole
		if role == "" {
			role = cloneRoleDPS
		}
		side := ft.slot / battle.SideOffset
		enemies := foes[side]
		if len(enemies) == 0 {
			continue // 这一边的对面没人了（只会在两边都有电脑成员、一边刚赢的瞬间）
		}
		focusTarget := focusOf(side)
		boss := w.cloneBossOf(m) // 头目战配置：看本体选的预设（/clone preset boss），不看这场战斗是谁开的；对手队伍一律是
		brain := room.brainOf(m) // 对手队伍的脑子设定（零值 = 全关 = 下面的老办法一步不变）；陪打队友永远是零值
		if brain.Plain {         // 模拟器的纯普攻对照脑子：人和宠都只普攻集火
			w.vsPlainFill(room, ft, focusTarget)
			continue
		}

		// ---- 1. 分身人物行动 ----
		if me != nil && me.Alive() && ft.cmd == nil {
			if role != cloneRoleHealer { // 出战宠被打飞：输出 / 控场的人物下一个能行动的回合就换备用宠（奶妈排在复活、抬血、解控之后，见下）
				if c, ok := swapCmd(m, ft); ok {
					ft.cmd = &c
				}
			}
			switch {
			case ft.cmd != nil: // 已经决定换宠了
			case role == cloneRoleHealer:
				// 优先级：① 复活倒地队友（主号最优先）② 抬血 ③ 净化解控 ④ 出战宠被打飞就换备用宠 ⑤ 补气（头目战配置）⑥ 参与集火合击
				chosen := false
				if dead := pickDeadAlly(side); dead >= 0 {
					// 复活的血量够不够：宠物要能复活到至少 35% 血才值得占一回合（「复活守护 / 光精灵」只回 100，宠物马上又被打倒）
					need := 0
					if f := b.F[dead]; f != nil && f.Pet {
						need = f.MaxHP * 35 / 100
					}
					if c, ok := tryEquipMagic(m, me, func(mg *data.Magic) bool {
						return (mg.Func == "MAGIC_Ressurect" || mg.Func == "MAGIC_ResAndDef") && optInt(" "+mg.Option, " ") >= need
					}, dead, false); ok {
						ft.cmd = &c
						chosen = true
					}
				}
				if !chosen {
					if boss {
						n80, low, who := teamHurt(side, bossHealBelowAll)
						urgent := n80 >= bossHealCount || low < bossHealBelowAny
						if groupHealed[side] { // 更快的奶妈已经放了全体恢复
							urgent = low < bossHealSecond
						}
						opener := room.turn == 0 && healerOrd[m] >= 1 // 慢奶开场兜底：精灵王先手群法之后把血拉回来
						if who < 0 {
							who = side * battle.SideOffset
						}
						if urgent || opener {
							if c, ok := tryEquipMagic(m, me, isHeal, who, true); ok && (urgent || c.Target >= 20) {
								ft.cmd = &c
								chosen = true
								if c.Target >= 20 {
									groupHealed[side] = true
								}
							}
						}
					} else if hurt, cnt := pickHurtAlly(side, fieldHealBelow, true); hurt >= 0 { // 刷怪配置：人物、宠物、骑宠任何一个 < 35% 才补
						if c, ok := tryEquipMagic(m, me, isHeal, hurt, cnt >= 2); ok {
							ft.cmd = &c
							chosen = true
						}
					}
				}
				if !chosen {
					if c, ok := cureCmd(m, me, side, false); ok {
						ft.cmd = &c
						chosen = true
					}
				}
				if !chosen { // 奶妈的换宠：复活、抬血、解控都不用做的回合才换（能复活的先复活）
					if c, ok := swapCmd(m, ft); ok {
						ft.cmd = &c
						chosen = true
					}
				}
				if !chosen {
					if c, ok := refillCmd(m, me); ok {
						ft.cmd = &c
						chosen = true
					}
				}
				if !chosen && boss && room.turn == 0 && healerN[side] == 1 && !brain.Guard { // 脑子开了守镜光就由它挑对象；否则第一回合套己方队长（side * battle.SideOffset）
					// 只有一个奶妈：头目战第一回合照旧套光镜守（原版 magic.txt 中光之精灵/镜之精灵/守护精灵函数名统一为 MAGIC_MagicDef）
					if c, ok := tryEquipMagic(m, me, func(mg *data.Magic) bool {
						return mg.Func == "MAGIC_MagicDef"
					}, side*battle.SideOffset, false); ok {
						ft.cmd = &c
						chosen = true
					}
				}
				if !chosen && brain.acts() { // 对手脑子：主动换宠、守镜光、属性反转、属性精灵（vsbrain_act.go）
					if c, ok := w.vsAct(room, m, ft, side, role, brain, focusTarget, enemies); ok {
						ft.cmd = &c
						chosen = true
					}
				}
				if !chosen {
					c := battle.Command{Kind: battle.Attack, Target: focusTarget}
					ft.cmd = &c
				}

			case role == cloneRoleControl:
				// 控场：队友（主号、奶妈）被控时兼职解控；否则对还没中异常、抗性低的高威胁目标放控场精灵，控完再集火输出
				chosen := false
				if c, ok := cureCmd(m, me, side, true); ok {
					ft.cmd = &c
					chosen = true
				}
				var unControlled []int
				for _, es := range enemies {
					if b.F[es].Status() == 0 {
						unControlled = append(unControlled, es)
					}
				}
				if !chosen && len(unControlled) > 0 {
					if mag, tgt, ok := w.cloneControlPick(m, me, b, unControlled, boss); ok {
						if c, ok := tryEquipMagic(m, me, func(mg *data.Magic) bool { return mg == mag }, tgt, false); ok {
							ft.cmd = &c
							chosen = true
						}
					}
				}
				if !chosen {
					if hurt, cnt := pickHurtAlly(side, 0.45, false); hurt >= 0 {
						if c, ok := tryEquipMagic(m, me, isHeal, hurt, cnt >= 2); ok {
							ft.cmd = &c
							chosen = true
						}
					}
				}
				if !chosen {
					if c, ok := refillCmd(m, me); ok {
						ft.cmd = &c
						chosen = true
					}
				}
				if !chosen && brain.acts() { // 对手脑子：主动换宠、守镜光、属性反转、属性精灵（vsbrain_act.go）
					if c, ok := w.vsAct(room, m, ft, side, role, brain, focusTarget, enemies); ok {
						ft.cmd = &c
						chosen = true
					}
				}
				if !chosen {
					c := battle.Command{Kind: battle.Attack, Target: focusTarget}
					ft.cmd = &c
				}

			default: // cloneRoleDPS（输出/合击）
				chosen := false
				if hurt, cnt := pickHurtAlly(side, 0.40, false); hurt >= 0 {
					if c, ok := tryEquipMagic(m, me, isHeal, hurt, cnt >= 2); ok {
						ft.cmd = &c
						chosen = true
					}
				}
				if !chosen && brain.acts() { // 对手脑子：主动换宠、守镜光、属性反转、属性精灵（vsbrain_act.go）
					if c, ok := w.vsAct(room, m, ft, side, role, brain, focusTarget, enemies); ok {
						ft.cmd = &c
						chosen = true
					}
				}
				if !chosen {
					c := battle.Command{Kind: battle.Attack, Target: focusTarget}
					ft.cmd = &c
				}
			}
		}

		// ---- 2. 分身出战宠行动 ----
		if pf := b.F[ft.slot+5]; ft.pet >= 0 && pf != nil && pf.Alive() && ft.petCmd == nil {
			// 主人已倒下/不在场：宠物不受控制，随机自主行动（敌我对称）
			if me == nil || !me.Alive() {
				c := w.randomPetCommand(b, pf)
				ft.petCmd = &c
				continue
			}
			owner := w.players[m.cloneOwner]
			preferCoop := owner == nil || owner.cloneFocus
			if brain.PetSkill { // 对手脑子的宠物技能打分：排到所有人物的指令都定了之后再做
				petJobs = append(petJobs, petJob{m, ft, pf, side, enemies, focusTarget})
			} else if role == cloneRoleHealer {
				// 奶妈战宠：头目战优先忠犬护着奶妈自己（场上有一只就够了），日常刷怪跟随前排从上到下合击
				var guardOwner *data.Skill
				if boss && !guardianTaken[side] {
					for _, sk := range pf.Skills {
						if sk != nil && (sk.Field == 0 || sk.Field == 1) && (sk.Func == "PETSKILL_Guardian" || strings.Contains(sk.Name, "忠犬")) {
							guardOwner = sk
							break
						}
					}
				}
				// 忠犬守的是「自己位置 − 5」，也就是这只宠物自己的主人（battle.setup 登记，和指令里写的目标无关）。
				// 以前这里把目标写成这一边的头一号（0 边是本体），宠物会照 80% 攻击力去打自己人，守的也不是本体
				// （考据 8.3 疑点，2026-12-02 跑测试查实，vsbrain_guardian_test.go）：现在目标是集火目标（对面的人），守的是奶妈自己，奶妈还站着才值得守。
				if guardOwner != nil && me != nil && me.Alive() {
					c := battle.Command{Kind: battle.Attack, Target: focusTarget, Skill: guardOwner}
					ft.petCmd = &c
					guardianTaken[side] = true
				} else if sk, tgt := w.vsUnseatPick(room, m, pf, side, enemies, focusTarget); sk != nil {
					c := battle.Command{Kind: battle.Attack, Target: tgt, Skill: sk}
					ft.petCmd = &c
				} else {
					c := battle.Command{Kind: battle.Attack, Target: focusTarget, Skill: pickBestAttackSkill(pf, preferCoop)}
					ft.petCmd = &c
				}
			} else if sk, tgt := w.vsUnseatPick(room, m, pf, side, enemies, focusTarget); sk != nil {
				c := battle.Command{Kind: battle.Attack, Target: tgt, Skill: sk}
				ft.petCmd = &c
			} else {
				c := battle.Command{Kind: battle.Attack, Target: focusTarget, Skill: pickBestAttackSkill(pf, preferCoop)}
				ft.petCmd = &c
			}
		}
	}
	// 对手脑子的宠物技能打分：人物的指令都定了（队友的控场咒术、普攻的人数都看得见），一只一只来；前面的宠物选了非普攻，后面的合击价值就跟着少
	var ctlPlan [2]map[int]float64
	for _, j := range petJobs {
		if ctlPlan[j.side] == nil {
			ctlPlan[j.side] = w.vsControlPlan(room, j.side)
		}
		mates := 0
		for _, x := range room.members {
			if x.fight == nil || x.fight.slot/battle.SideOffset != j.side {
				continue
			}
			if c := x.fight.cmd; c != nil && c.Kind == battle.Attack && c.Skill == nil && c.Target == j.focus && b.F[x.fight.slot].Alive() {
				mates++
			}
			if x == j.m {
				continue
			}
			if px := b.F[x.fight.slot+5]; x.fight.pet >= 0 && px != nil && px.Alive() {
				if c := x.fight.petCmd; c == nil {
					mates++ // 还没轮到的宠物，先当它也普攻（它自己选了别的，后面的就少算一个）
				} else if c.Kind == battle.Attack && (c.Skill == nil || c.Skill.Func == "PETSKILL_NormalAttack") && c.Target == j.focus {
					mates++
				}
			}
		}
		c := w.vsPetPick(room, j.m, j.pf, j.side, j.enemies, j.focus, mates, &guardianTaken[j.side], ctlPlan[j.side])
		j.ft.petCmd = &c
	}
	return true
}
