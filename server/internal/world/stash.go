package world

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	"sa/server/internal/data"
	"sa/server/internal/store"
)

// 账号共享的随身寄放（道具寄放与宠物寄放）。
//
// 原本每个角色自己一份：道具在 characters.pool 栏，宠物在宠物栏 JSON 的 pool 里。单机版（用户 2026-11-30）改成
// 「一个账号下所有角色共用一个寄放」：整份放在 KV `ps_stash:<账号编号>`（JSON：items 道具、pets 宠物），
// 角色那两处从此留空。KV 与角色存档同一个 SQLite 事务写入（SaveProgressAndKV），寄放与取回不会一边有一边没有。
//
// 同账号的两个角色可以同时在线（顶号只看角色编号），甚至在不同线路，所以内存里的那份由 StashHub 持有、所有线路共用，
// 一把锁管着：读写都在锁里做，写的时候连同角色存档一起落盘。非私服（上游单元测试）仍用角色自己的两处，行为不变。
//
// 旧存档：开机时 MigrateStash 把同账号各角色的寄放合并进来（见该函数），上线时 stashAdopt 再收一次漏网的。

const psStashKeyPrefix = "ps_stash:"

func psStashKey(acct int64) string { return fmt.Sprintf("%s%d", psStashKeyPrefix, acct) }

// acctStash 是一个账号的寄放：道具、宠物，各自按存入的先后排。
type acctStash struct {
	Items []*Item `json:"items,omitempty"`
	Pets  []*Pet  `json:"pets,omitempty"`
}

// StashHub 持有各账号寄放的内存副本；所有线路共用同一个（cmd/saserver 在 Run 之前设定，同 Families）。
type StashHub struct {
	mu sync.Mutex
	m  map[int64]*acctStash
}

func NewStashHub() *StashHub { return &StashHub{m: map[int64]*acctStash{}} }

// StashHub 回传这条线路用的寄放；ShareStash 让几条线路共用同一份。
func (w *World) StashHub() *StashHub    { return w.stashes }
func (w *World) ShareStash(h *StashHub) { w.stashes = h }

// stashBound：这个角色的寄放是不是账号共用的那份（私服、真人角色）。分身没有寄放。
func (w *World) stashBound(e *entity) bool {
	return w.PrivateServer && e != nil && !e.isClone && w.stashes != nil
}

// loadLocked 取账号的寄放（hub.mu 已锁）：内存里没有就从 KV 读。读失败或 JSON 坏了回错误，
// 不当成空的——不然下一次写入会把真正的寄放盖掉。
func (h *StashHub) loadLocked(ctx context.Context, db store.Store, acct int64) (*acctStash, error) {
	if s := h.m[acct]; s != nil {
		return s, nil
	}
	raw, err := db.GetKV(ctx, psStashKey(acct))
	if err != nil {
		return nil, err
	}
	s := &acctStash{}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), s); err != nil {
			return nil, fmt.Errorf("寄放存档解析失败：%w", err)
		}
	}
	h.m[acct] = s
	return s, nil
}

// stashRun 在锁里对 e 的寄放执行 fn（回 true 表示改动了）。persist 为真且改动了，就把角色存档与寄放一起写库。
// 没有共用寄放的角色（非私服、分身、测试里手搭的实体）用角色自己的两处：fn 看到的是临时拼出来的，改动了再写回去。
// fn 里不要再呼叫寄放的函数（锁不可重入），也不要做会等别人的事。
func (w *World) stashRun(e *entity, persist bool, fn func(s *acctStash) bool) bool {
	if e == nil {
		return false
	}
	if !w.stashBound(e) {
		s := &acctStash{Items: parsePool(e.char.Pool)}
		if e.pets != nil {
			s.Pets = e.pets.Pool
		}
		if !fn(s) {
			return false
		}
		e.char.Pool = poolString(s.Items)
		if e.pets != nil {
			e.pets.Pool = s.Pets
		}
		return true
	}
	h := w.stashes
	h.mu.Lock()
	defer h.mu.Unlock()
	s, err := h.loadLocked(context.Background(), w.db, e.char.AccountID)
	if err != nil {
		w.log.Error("读取随身寄放失败，这次不动它", "char", e.char.ID, "account", e.char.AccountID, "err", err)
		return false
	}
	if !fn(s) {
		return false
	}
	if persist {
		w.stashPersistLocked(e, s)
	}
	return true
}

// stashPersistLocked 把角色存档（道具栏、宠物栏、石币……）与寄放放在同一个事务里写下（hub.mu 已锁）：
// 寄放 / 取回时东西在身上与寄放之间搬家，进程中途被杀也不会复制或弄丢。写库失败就退回两次分开写。
func (w *World) stashPersistLocked(e *entity, s *acctStash) {
	e.char.Items = e.inv.String()
	if e.pets != nil {
		e.char.Pets = e.pets.String()
	}
	b, err := json.Marshal(s)
	if err == nil {
		err = w.db.SaveProgressAndKV(context.Background(), e.char, map[string]string{psStashKey(e.char.AccountID): string(b)})
	}
	if err != nil {
		w.log.Error("随身寄放存档失败，改用分开写入", "char", e.char.ID, "err", err)
		if b != nil {
			_ = w.db.PutKV(context.Background(), psStashKey(e.char.AccountID), string(b))
		}
	}
	w.saveProgress(e) // 存档队列里可能还排着这个角色更早的快照，再排一次最新的盖过去
}

// stashTx 是「改寄放并立刻存档」：fn 里可以同时改 e 的道具栏、宠物栏、石币（它们和寄放一起落盘）。
func (w *World) stashTx(e *entity, fn func(s *acctStash) bool) bool { return w.stashRun(e, true, fn) }

// stashEdit 只改内存不落盘：呼叫的人随后自己存（例如 psSaveEcoAtomic 把寄放放进别的事务）。
func (w *World) stashEdit(e *entity, fn func(s *acctStash) bool) bool {
	return w.stashRun(e, false, fn)
}

// stashKVs 把现在的寄放放进 kvs（给别的事务一起写）；没有共用寄放的角色什么都不放。
func (w *World) stashKVs(e *entity, kvs map[string]string) {
	if !w.stashBound(e) {
		return
	}
	w.stashRun(e, false, func(s *acctStash) bool {
		if b, err := json.Marshal(s); err == nil {
			kvs[psStashKey(e.char.AccountID)] = string(b)
		}
		return false
	})
}

// poolItems / poolPets 是寄放里道具、宠物的副本（列表是新的，里面的东西还是同一批）。
func (w *World) poolItems(e *entity) []*Item {
	var out []*Item
	w.stashRun(e, false, func(s *acctStash) bool { out = slices.Clone(s.Items); return false })
	return out
}

func (w *World) poolPets(e *entity) []*Pet {
	var out []*Pet
	w.stashRun(e, false, func(s *acctStash) bool { out = slices.Clone(s.Pets); return false })
	return out
}

func (w *World) poolItemCount(e *entity) (n int) {
	w.stashRun(e, false, func(s *acctStash) bool { n = len(s.Items); return false })
	return n
}

func (w *World) poolPetCount(e *entity) (n int) {
	w.stashRun(e, false, func(s *acctStash) bool { n = len(s.Pets); return false })
	return n
}

// legacyPoolItems 解析角色身上旧的寄放道具；字串不是空的却解析不出来（存档坏了）回 ok=false，调用的人别去清它，免得把坏档里还救得回的东西抹掉。
func legacyPoolItems(raw string) (items []*Item, ok bool) {
	if raw == "" {
		return nil, true
	}
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil, false
	}
	return items, true
}

// stashAdopt 上线时收一次这个角色身上留着的旧寄放（角色那两处）：并进账号的寄放、角色那两处清空、一起落盘。
// 开机时 MigrateStash 已经做过了，这里只是兜底（例如恢复了旧备份）；没有旧东西时只是确认寄放读得出来。
func (w *World) stashAdopt(e *entity) {
	if !w.stashBound(e) || e.pets == nil {
		return
	}
	legacyItems, itemsOK := legacyPoolItems(e.char.Pool)
	if !itemsOK {
		w.log.Error("角色身上旧的寄放道具存档解析不了，原样留着", "char", e.name)
	}
	legacyPets := e.pets.Pool
	if len(legacyItems) == 0 && len(legacyPets) == 0 {
		if itemsOK && e.char.Pool != "" { // "[]" 之类的空壳
			e.char.Pool = ""
		}
		w.stashRun(e, false, func(*acctStash) bool { return false })
		return
	}
	if w.stashTx(e, func(s *acctStash) bool {
		s.Items = append(s.Items, legacyItems...)
		for _, pt := range legacyPets {
			if pt != nil {
				if pt.Guard {
					pt.GuardChar = e.char.ID
				}
				s.Pets = append(s.Pets, pt)
			}
		}
		if itemsOK {
			e.char.Pool = ""
		}
		e.pets.Pool = nil
		return true
	}) {
		w.log.Info("旧寄放并进账号寄放", "char", e.name, "items", len(legacyItems), "pets", len(legacyPets))
	}
}

// ---------------- 家族守护兽跟着寄放走 ----------------

// 守护兽的记号（Pet.Guard）在寄放里照样保留，GuardChar 记着是哪个角色的家族守护兽——
// 寄放是同账号各角色共用的，各角色可以在不同的家族。退出家族、解散、让位、重新指定守护兽时，只清自己的那只；
// 别的角色的守护兽不动，别的角色也取不出来（用户 2026-11-30 定：不让取），只有存它的那个角色能领回。

// guardMine：寄放里这只守护兽是不是 e 的。没记下是谁的（GuardChar 为 0）只会出现在不共用寄放的角色身上，算他自己的。
func (w *World) guardMine(e *entity, p *Pet) bool {
	return p != nil && p.Guard && (p.GuardChar == e.char.ID || p.GuardChar == 0 && !w.stashBound(e))
}

// guardInStash 是 e 放在寄放里的守护兽有几只。
func (w *World) guardInStash(e *entity) (n int) {
	w.stashRun(e, false, func(s *acctStash) bool {
		for _, p := range s.Pets {
			if w.guardMine(e, p) {
				n++
			}
		}
		return false
	})
	return n
}

// clearStashGuard 清掉 e 放在寄放里的守护兽记号，回传清了几只。
func (w *World) clearStashGuard(e *entity) (n int) {
	w.stashTx(e, func(s *acctStash) bool {
		for _, p := range s.Pets {
			if w.guardMine(e, p) {
				p.Guard, p.GuardChar = false, 0
				n++
			}
		}
		return n > 0
	})
	return n
}

// ---------------- 寄放与取回（ESC 随身寄放、寄放 NPC、聊天指令共用） ----------------

// stashDepositItem 把背包第 slot 格寄放进去并扣 fee 石币。要先查过格位、道具能不能寄放、石币够不够；
// 寄放栏满了在这里查（回 full）。
func (w *World) stashDepositItem(e *entity, slot, fee int) (it *Item, full bool) {
	ok := w.stashTx(e, func(s *acctStash) bool {
		if len(s.Items) >= maxPoolItems {
			full = true
			return false
		}
		it = e.inv[slot]
		s.Items = append(s.Items, it)
		e.inv[slot] = nil
		e.char.Gold -= fee
		return true
	})
	if !ok {
		it = nil
	}
	return it, full
}

// stashDrawItem 取回寄放里第 k 件（从 0 起，放进道具栏第一个空格）。没有这一件、背包满了回 nil。
func (w *World) stashDrawItem(e *entity, k int) (it *Item) {
	w.stashTx(e, func(s *acctStash) bool {
		if k < 0 || k >= len(s.Items) {
			return false
		}
		for i := data.EquipSlots; i < data.ItemSlots; i++ {
			if e.inv[i] == nil {
				it = s.Items[k]
				e.inv[i] = it
				s.Items = slices.Delete(s.Items, k, k+1)
				return true
			}
		}
		return false
	})
	return it
}

// stashDepositPet 把宠物栏第 i 格的宠物寄放进去并扣 cost 石币；寄放栏满了回 false。
// 守护兽照样能存，记号留着（GuardChar 记下是谁的）。
func (w *World) stashDepositPet(e *entity, i, cost int) (ok bool) {
	return w.stashTx(e, func(s *acctStash) bool {
		pet := e.pets.Pets[i]
		if pet == nil || len(s.Pets) >= w.poolLimit(e) {
			return false
		}
		if pet.Guard {
			pet.GuardChar = e.char.ID
		}
		w.removePet(e, i)
		s.Pets = append(s.Pets, pet)
		e.char.Gold -= cost
		return true
	})
}

// stashDrawPet 领回寄放里第 idx 只（宠物栏要有空格）。回传领到的宠物；othersGuard 是「它是别的角色的家族守护兽，不让取」（这时 pet 是 nil）。
func (w *World) stashDrawPet(e *entity, idx int) (pet *Pet, othersGuard bool) {
	w.stashTx(e, func(s *acctStash) bool {
		if idx < 0 || idx >= len(s.Pets) || s.Pets[idx] == nil || e.pets.free() < 0 {
			return false
		}
		pt := s.Pets[idx]
		if pt.Guard && pt.GuardChar != 0 && pt.GuardChar != e.char.ID {
			othersGuard = true
			return false
		}
		if w.addPet(e, pt) < 0 {
			return false
		}
		pt.GuardChar = 0 // 回到宠物栏：守护兽记号照旧，是谁的只在寄放里才要记
		s.Pets = slices.Delete(s.Pets, idx, idx+1)
		pet = pt
		return true
	})
	return pet, othersGuard
}

// ---------------- 开机时合并旧存档 ----------------

// MigrateStash 把旧存档里各角色自己的寄放合并成账号共用的一份（开机时、世界启动前做，在 MigrateExp 之后）：
// 同账号各角色的寄放道具（characters.pool）与寄放宠物（宠物栏 JSON 的 pool）按角色编号从小到大并进 KV `ps_stash:<账号>`，
// 角色那两处清空；每个账号一个事务（寄放 KV 与它名下各角色存档一起提交）。
// 合并后超过上限的照样留着能取，只是满了不能再存；不丢、不重复。
// 可以重复执行：做完以后角色身上不再有旧寄放，再跑什么都不动。
func MigrateStash(ctx context.Context, db store.Store, log *slog.Logger) error {
	chars, err := db.AllCharacters(ctx)
	if err != nil {
		return err
	}
	byAcct := map[int64][]store.Character{}
	var order []int64
	for _, c := range chars {
		if _, ok := byAcct[c.AccountID]; !ok {
			order = append(order, c.AccountID)
		}
		byAcct[c.AccountID] = append(byAcct[c.AccountID], c)
	}
	accounts, items, pets := 0, 0, 0
	for _, acct := range order {
		var changed []store.Character
		var addItems []*Item
		var addPets []*Pet
		for _, c := range byAcct[acct] { // AllCharacters 按编号排好
			legacy, itemsOK := legacyPoolItems(c.Pool)
			if !itemsOK {
				log.Error("角色旧的寄放道具存档解析不了，原样留着", "char", c.ID)
			}
			var bag *petBag
			if c.Pets != "" {
				bag = parsePets(c.Pets)
			}
			hasPets := bag != nil && len(bag.Pool) > 0
			if len(legacy) == 0 && !hasPets && (c.Pool == "" || !itemsOK) {
				continue
			}
			addItems = append(addItems, legacy...)
			if hasPets {
				for _, pt := range bag.Pool {
					if pt != nil {
						if pt.Guard {
							pt.GuardChar = c.ID
						}
						addPets = append(addPets, pt)
					}
				}
				bag.Pool = nil
				c.Pets = bag.String()
			}
			if itemsOK {
				c.Pool = ""
			}
			changed = append(changed, c)
		}
		if len(changed) == 0 {
			continue
		}
		s := &acctStash{}
		raw, err := db.GetKV(ctx, psStashKey(acct))
		if err != nil {
			return err
		}
		if raw != "" {
			if err := json.Unmarshal([]byte(raw), s); err != nil {
				return fmt.Errorf("账号 %d 的寄放存档解析失败：%w", acct, err)
			}
		}
		s.Items = append(s.Items, addItems...)
		s.Pets = append(s.Pets, addPets...)
		b, err := json.Marshal(s)
		if err != nil {
			return err
		}
		if err := db.SaveProgressesAndKV(ctx, map[string]string{psStashKey(acct): string(b)}, changed...); err != nil {
			return err
		}
		accounts++
		items += len(addItems)
		pets += len(addPets)
	}
	if accounts > 0 {
		log.Info("各角色的寄放已合并成账号共用的一份", "accounts", accounts, "items", items, "pets", pets)
	}
	return nil
}
