package world

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 手动指挥陪打队友（用户 2026-12-02 定，定稿见 reports/建队与手控_定稿_2026-12-02.md 第 4 节）。
//
//   - 只有一个开关「手动 / 全自动」，只管陪打队友：本体永远自己下指令（走原来的 BattleCommand / BattlePetCommand）。
//     默认全自动，和以前完全一样。开关按角色存 KV（ps_squadmanual:<角色ID>），重新登录还在。
//   - 手动：每个队友本人和他的宠物都等玩家下指令（cloneai.go 不替他们填）。
//     手动的回合里切成自动：这一回合还没下指令的队友和宠物立刻由 AI 补上并尝试结算，之后保持自动；
//     自动时切成手动：这一回合不动（AI 已经填好的指令保留），下一回合起 AI 不再替队友出招。
//   - 回合时间不特殊处理（一律 TurnTime）：到时间没下指令的手动队友由 AI 补上再结算（armTurnTimer → fillManualClones）。
//   - 道具用本体的：格位指本体道具栏，用掉的是本体的那一件（fight.itemFrom），目标合法性按队友的站位算。
//   - 本体倒下后仍能指挥手动的队友；本体离开战斗（逃跑、被击飞、掉线、超时）时队友一起退场（withdrawClones），不会卡住。
//   - 自动让路：外挂的自动战斗、快速战斗、行动脚本是客户端的事，客户端那时发「本回合其余交给 AI」（BattleSquadMode.autoRest），
//     服务端照做，不改存着的开关；任何情况下战斗都不会停下来等指令（最迟到回合时间）。

// squadKVFmt 是手动开关的 KV 键。
const squadKVFmt = "ps_squadmanual:%d"

// squadManual 是这个角色存着的开关（true 手动，默认 false 全自动）；第一次读时从 KV 取，之后用缓存。
func (w *World) squadManual(e *entity) bool {
	if !w.PrivateServer || e == nil || e.isClone || e.kind != "player" { // 只在单机世界生效（和别的陪打功能一样，红线第 8 节）
		return false
	}
	if !e.squadManualLoaded {
		if w.db == nil {
			return e.squadManualOn
		}
		v, err := w.db.GetKV(context.Background(), fmt.Sprintf(squadKVFmt, e.char.ID))
		if err == nil {
			e.squadManualLoaded = true
			e.squadManualOn = v == "1"
		}
	}
	return e.squadManualOn
}

// setSquadManual 改开关并存 KV。
func (w *World) setSquadManual(e *entity, on bool) {
	e.squadManualLoaded, e.squadManualOn = true, on
	if w.db == nil {
		return
	}
	v := "0"
	if on {
		v = "1"
	}
	if err := w.db.PutKV(context.Background(), fmt.Sprintf(squadKVFmt, e.char.ID), v); err != nil {
		w.log.Error("保存手动指挥开关失败", "char", e.char.ID, "err", err)
	}
}

// squadManualFor：m 这回合要不要等玩家下指令（手动指挥中的陪打队友）：
// 只在单机生效、是陪打队友（cloneMate；庄园族人助战不算）、本体还在同一场战斗里、本回合开着手动且未让路。
func (w *World) squadManualFor(room *battleRoom, m *entity) bool {
	if !w.PrivateServer || !m.isClone || m.cloneMate == nil || m.fight == nil || m.fight.room != room {
		return false
	}
	o := w.players[m.cloneOwner]
	return o != nil && !o.isClone && o.fight != nil && o.fight.room == room && o.fight.turnManual && !o.fight.squadYield
}

// squadClones 是 owner 在这场战斗里的陪打队友，按站位排。
func squadClones(room *battleRoom, owner *entity) []*entity {
	var out []*entity
	for _, m := range room.members {
		if m.isClone && m.cloneMate != nil && m.cloneOwner == owner.id && m.fight != nil {
			out = append(out, m)
		}
	}
	slices.SortFunc(out, func(a, b *entity) int { return cmp.Compare(a.fight.slot, b.fight.slot) })
	return out
}

// fillManualClones 把手动指挥的队友还没下的指令由 AI 补上（到时间、切成自动、自动让路）；已经下好的保留。没有手动队友什么也不做。
func (w *World) fillManualClones(room *battleRoom) {
	for _, m := range room.members {
		if w.squadManualFor(room, m) {
			w.fillCloneCommands(room, true)
			return
		}
	}
}

// equipItems 是 e 身上装备位里的道具（含装备带的咒术）：手动指挥时客户端要列队友的精灵、放精灵目标用。
// 队友的背包不用送（道具用的是本体的）。
func (w *World) equipItems(e *entity) []proto.InvItem {
	items := []proto.InvItem{}
	for i := 0; i < data.EquipSlots; i++ {
		it := e.inv[i]
		if it == nil {
			continue
		}
		def := w.game.Items[it.ID]
		if def == nil {
			continue
		}
		items = append(items, invItem(i, it, def))
		if m, mp := w.equipMagic(e, i); m != nil {
			x := &items[len(items)-1]
			x.Magic, x.MagicMemo, x.MagicMp, x.MagicField, x.MagicTarget, x.MagicDead, x.MagicFunc, x.MagicOption = m.Name, m.Comment, mp, m.Field, m.Target, m.Dead, m.Func, m.Option
		}
		if len(def.MagicIDs) > 0 && w.game.Battle != nil {
			x := &items[len(items)-1]
			for _, id := range def.MagicIDs { if m := w.game.Battle.Magics[id]; m != nil { x.MagicOptions = append(x.MagicOptions, proto.MagicOption{ID:id, Name:m.Name, Memo:m.Comment, MP:0, Field:m.Field, Target:m.Target, Dead:m.Dead, Func:m.Func, Option:m.Option}) } }
		}
	}
	return items
}

// sendBattleSquad 把 owner 在这场战斗里的陪打队友资料与开关送给他的客户端：队友的位置、定位、身上装备（放精灵用）、
// 出战宠与宠物栏（含宠物技能）。没带陪打队友（或 owner 是分身）什么也不送，没带队友的战斗和以前一样。
func (w *World) sendBattleSquad(owner *entity) {
	if !w.PrivateServer || owner == nil || owner.isClone || owner.fight == nil {
		return
	}
	clones := squadClones(owner.fight.room, owner)
	if len(clones) == 0 {
		return
	}
	units := make([]proto.SquadUnit, 0, len(clones))
	for _, cl := range clones {
		pets := []proto.PetInfo{}
		for i, p := range cl.pets.Pets {
			if p != nil {
				pi := w.petInfo(cl, i)
				if cl.fight.petFlown[i] {
					pi.HP = 0
				}
				pets = append(pets, pi)
			}
		}
		u := proto.SquadUnit{Slot: cl.fight.slot, Name: cl.char.Name, Role: cl.cloneRole,
			Items: w.equipItems(cl), BattlePet: cl.pets.Battle, RidePet: cl.pets.Ride, Pets: pets}
		if f := cl.fight.b.F[cl.fight.slot]; f != nil { // 现在的气（放精灵够不够、名牌的气条用；战斗画面里只有本体的气是实时跟着事件走的）
			u.Mp, u.MaxMp = f.MP, f.MaxMP
		}
		units = append(units, u)
	}
	owner.client.Send(&proto.BattleSquad{Manual: w.squadManual(owner), Units: units})
}

// squadMember 是 charID 能指挥的陪打队友：只在单机生效、同一场战斗、他的队友（cloneOwner）、站在 slot、人物还站着、本回合开着手动且未让路。
func (w *World) squadMember(charID, slot int) (owner, m *entity) {
	owner = w.players[charID]
	if !w.PrivateServer || owner == nil || owner.isClone || owner.fight == nil || !owner.fight.turnManual || owner.fight.squadYield {
		return nil, nil
	}
	for _, x := range squadClones(owner.fight.room, owner) {
		if x.fight.slot == slot && x.fight.b.F[slot].Alive() {
			return owner, x
		}
	}
	return nil, nil
}

// itemAvailCount：这场战斗里一格道具最多能分给几个人用。整叠一次耗光的道具（ITEM_useImprecate）同回合只能用 1 份。
func (w *World) itemAvailCount(it *Item) int {
	if it == nil {
		return 0
	}
	if def := w.game.Items[it.ID]; def != nil && def.UseFunc == "ITEM_useImprecate" {
		return 1
	}
	return it.count()
}

// itemOverClaimed：src 道具栏 item 格的东西，这回合别人（本体自己或手动指挥的队友）已经各选了一份，再选就超过它的可用件数了。
// 只有手动指挥时才会有两个人选同一格；默认全自动（没有 itemFrom）永远是 false。
func (w *World) itemOverClaimed(room *battleRoom, src *entity, item int, self *entity) bool {
	if room == nil || src.inv == nil || src.inv[item] == nil {
		return false
	}
	claims := 0
	for _, m := range room.members {
		if m == self || m.fight == nil || m.fight.cmd == nil || m.fight.cmd.Kind != battle.UseItem || m.fight.cmd.ItemSlot != item {
			continue
		}
		if m == src && m.fight.itemFrom == nil || m.fight.itemFrom == src {
			claims++
		}
	}
	return claims >= w.itemAvailCount(src.inv[item])
}

// voidItemClaims：本体刚选了 item 这一格的道具。这一格的可用件数不够本体加队友们各一份时，本体优先：
// 占用它的队友（站位靠后的先让）指令作废、回到待选，并说一句（客户端同样的规则，名牌状态跟着变）。
func (w *World) voidItemClaims(room *battleRoom, owner *entity, item int) {
	if room == nil || owner.inv == nil || owner.inv[item] == nil {
		return
	}
	var mates []*entity
	for _, m := range squadClones(room, owner) {
		if m.fight.itemFrom == owner && m.fight.cmd != nil && m.fight.cmd.Kind == battle.UseItem && m.fight.cmd.ItemSlot == item {
			mates = append(mates, m)
		}
	}
	for keep := w.itemAvailCount(owner.inv[item]) - 1; len(mates) > max(0, keep); {
		m := mates[len(mates)-1]
		mates = mates[:len(mates)-1]
		m.fight.cmd, m.fight.petCmd, m.fight.itemFrom = nil, nil, nil
		w.sysMsg(owner, fmt.Sprintf("【手动指挥】%s 的道具指令作废：那一件被你自己选了，请重新给他下指令。", m.char.Name), colorYellow)
	}
}

// squadTurnOK：队友指令带的回合号要和服务端的回合数对上，上一回合晚到的指令不落到下一回合。
func squadTurnOK(owner *entity, turn int) bool { return owner.fight.room.turn == turn }

// BattleSquadCmd 收下玩家替陪打队友下的人物指令（结算前可以改已经下过的）。能下的和本体一样：
// 攻击、防御、精灵（他装备上的咒术，耗他自己的气）、道具（本体道具栏）、换宠（他自己带的宠物）；逃跑、捕获不给。
func (w *World) BattleSquadCmd(charID, slot, turn int, kind string, target, item int) {
	w.Do(func() {
		owner, m := w.squadMember(charID, slot)
		if m == nil || !squadTurnOK(owner, turn) {
			return
		}
		ft := m.fight
		c, ok := w.buildBattleCmd(m, owner, kind, target, item, true)
		if !ok {
			return
		}
		if ft.cmd != nil && (ft.cmd.Kind == battle.PetSwap || c.Kind == battle.PetSwap) {
			ft.petCmd = nil
		}
		ft.itemFrom = nil
		if c.Kind == battle.UseItem {
			ft.itemFrom = owner
		}
		ft.cmd = &c
		w.tryResolve(ft.room)
	})
}

// BattleSquadPetCmd 收下玩家替陪打队友的宠物下的指令（同 BattlePetCommand，结算前可以改）。
func (w *World) BattleSquadPetCmd(charID, slot, turn, skill, target int) {
	w.Do(func() {
		owner, m := w.squadMember(charID, slot)
		if m == nil || !squadTurnOK(owner, turn) {
			return
		}
		ft := m.fight
		pf := ft.b.F[ft.slot+5]
		if ft.pet < 0 || pf == nil || !pf.Alive() {
			return
		}
		c := petCommandFor(pf, skill, target)
		ft.petCmd = &c
		w.tryResolve(ft.room)
	})
}

// BattleSquadMode 有两种用法：
//   - autoRest 为真：本回合其余交给 AI（没下指令的手动队友与宠物由 AI 补上并尝试结算），不改存着的开关。
//     给客户端的自动战斗 / 快速战斗 / 行动脚本让路用，也用在回合时间到的时候。
//   - 否则按 manual 改开关（存 KV）。手动 → 自动：这一回合没下指令的队友立刻由 AI 补上并尝试结算，之后保持自动；
//     自动 → 手动：这一回合不动，下一回合起 AI 不再替队友出招（cloneai.go 的 squadManualFor）。
func (w *World) BattleSquadMode(charID int, manual, autoRest bool) {
	w.Do(func() {
		owner := w.players[charID]
		if !w.PrivateServer || owner == nil || owner.isClone {
			return
		}
		inRoom := owner.fight != nil && owner.fight.room != nil && len(owner.fight.room.members) > 0
		if autoRest {
			// 对「这一回合」幂等：同一回合收到几条都只做一次（客户端多发、重发都不会连结算几回合）
			if inRoom && !owner.fight.squadYield {
				room := owner.fight.room
				owner.fight.squadYield = true
				w.fillCloneCommands(room, false) // 只给已让路的 owner 自己的队友补 AI，不动决斗对手的手动队友
				w.settleAfterFill(room)
			}
			return
		}
		if w.squadManual(owner) != manual {
			w.setSquadManual(owner, manual)
			if inRoom && !manual {
				room := owner.fight.room
				owner.fight.turnManual = false
				w.fillCloneCommands(room, false) // 开关已经是自动：没下指令的队友与宠物由 AI 补上
				w.settleAfterFill(room)
			}
		}
		if owner.fight != nil {
			w.sendBattleSquad(owner) // 把新的开关回给客户端
		}
	})
}

// settleAfterFill：AI 补完手动队友的指令之后怎么往下走。还有真人欠指令就等他；真人都下完了就照常结算；
// 一个真人也不用下指令了（本体倒下）就走原来的自动推进，按演出时间隔开（armCloneAutoTurn），不能比改动前快。
func (w *World) settleAfterFill(room *battleRoom) {
	switch {
	case w.realOwed(room):
	case w.humanActing(room):
		w.tryResolve(room)
	default:
		w.armCloneAutoTurn(room, room.lastEvents)
	}
}

// humanActing：还有站着的真人（本体）在这场战斗里（他的指令已经下完了）。
func (w *World) humanActing(room *battleRoom) bool {
	for _, m := range room.members {
		if !m.isClone && m.fight != nil && room.b.F[m.fight.slot].Alive() {
			return true
		}
	}
	return false
}
