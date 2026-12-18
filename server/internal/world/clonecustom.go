package world

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 头目战配置的逐位定制（用户 2026-12-02 定，见 reports/建队与手控_定稿_2026-12-02.md 第 3 节）：
//   - 只对头目战配置（/clone preset boss）生效；刷怪配置（默认）行为完全不动，发来的定制请求一律拒绝；
//   - 能改的：定位、人物加点方案、四属性、武器、铠甲、两个饰品、出战宠、备用宠；头盔不可选（统一那一顶）；
//   - 装备只能从玩家自己有的里选：身上穿着的、道具栏里的、随身寄放里的（去重后列给客户端）。有一件就四个队友都能选，不扣、不限件数；
//     队友拿到的是那一件的复制品（能力值、精工镶嵌照本体的那一件，耐久回满）。每一格另有「默认」= 沿用 cloneloadout.go 的档案装备；
//   - 宠物只能从本体宠物栏、随身寄放栏里选，做法同 /clone pet（队友带的是复制品，不动本体的宠物）；不选就照旧从同纪元的池里随机；
//   - 服务端校验：选的东西此刻必须真的在那几处；记住的配置在生效时东西已经不在了，那一格退回默认（存档里的记录留着，东西回来就又生效）；
//   - 配置存 KV（ps_clonecfg:<角色ID>），解散分身、重新登录都还在；队伍解散只把模式复位成刷怪，存档不动；/clone preset grind 也不动它；
//   - 「重置」一键回到默认档案并清掉存档；战斗中不能改；玩家一改定制就自动关掉「照抄本人」（照抄开着时定制不生效）。
// 没定制过的位置，头目战配置的结果和以前一模一样。

// cloneStatProfiles 是人物加点方案（体腕耐敏的权重，照 cloneAllocate 的最大余数法分 625 点）；"auto" = 沿用档案配点。
var cloneStatProfiles = map[string][4]int{
	"spd_ctrl": {20, 0, 10, 70},  // 全敏精灵
	"spd_atk":  {15, 40, 5, 40},  // 高敏攻人
	"pwr_atk":  {15, 65, 5, 15},  // 重攻暴力
	"bal_atk":  {25, 40, 10, 25}, // 攻敏均衡
	"fast_doc": {40, 0, 15, 45},  // 高敏医生
	"slow_doc": {50, 0, 30, 20},  // 慢敏血医
	"tank_doc": {55, 0, 35, 10},  // 铁盾血防
}

// cloneElemProfiles 是人物四属性（地水火风，合计 10）；"auto" = 跟本体。
var cloneElemProfiles = map[string][4]int{
	"e10":  {10, 0, 0, 0},
	"w10":  {0, 10, 0, 0},
	"f10":  {0, 0, 10, 0},
	"a10":  {0, 0, 0, 10},
	"e5w5": {5, 5, 0, 0},
	"w5f5": {0, 5, 5, 0},
	"f5a5": {0, 0, 5, 5},
	"a5e5": {5, 0, 0, 5},
}

// 两个预设的阵容（cloneApplyPreset 与「重置」共用）。
var (
	cloneGrindRoles = [4]string{cloneRoleDPS, cloneRoleDPS, cloneRoleDPS, cloneRoleHealer}
	cloneBossRoles  = [4]string{cloneRoleDPS, cloneRoleDPS, cloneRoleControl, cloneRoleHealer}
)

// clonePetRef 记住玩家指定的一只宠物。宠物没有唯一编号，也会被换格、存进寄放，所以按「特征」认：
// 先看上次的位置（Where "b" 宠物栏 / "p" 寄放，Idx 序号）那一只特征对不对，不对再在宠物栏、寄放里找特征相同的；都找不到这一格就退回随机。
type clonePetRef struct {
	Sig   string `json:"sig"`
	Where string `json:"w"`
	Idx   int    `json:"i"`
}

// cloneSlotCfg 是一个位置（1..4 号分身）的头目战定制；零值 = 全默认。
type cloneSlotCfg struct {
	Role   string       `json:"role,omitempty"`
	Stat   string       `json:"stat,omitempty"`
	Elem   string       `json:"elem,omitempty"`
	Weapon int          `json:"weapon,omitempty"` // 道具编号，0 = 默认
	Armor  int          `json:"armor,omitempty"`
	Deco1  int          `json:"deco1,omitempty"`
	Deco2  int          `json:"deco2,omitempty"`
	Pet    *clonePetRef `json:"pet,omitempty"`
	Spare  *clonePetRef `json:"spare,omitempty"`
	Ride   *clonePetRef `json:"ride,omitempty"`
}

// cloneBossCfg 是一个角色的头目战配置存档（四个位置各一份）。
type cloneBossCfg struct {
	Slots [4]cloneSlotCfg `json:"slots"`
}

func (c *cloneBossCfg) empty() bool { return c.Slots == [4]cloneSlotCfg{} }

func cloneCfgKey(charID int64) string { return fmt.Sprintf("ps_clonecfg:%d", charID) }

// cloneCfgLoad 取 owner 的头目战配置（第一次用时从 KV 读，之后留在内存里）。
// 读库出错时回传（空配置, false）：记一条日志，不缓存（下次再试），cloneCfgSave 因没有缓存也不会写库，所以库里原有的存档不会被空配置盖掉；
// 要改配置的地方看 ok，读不出来就拒绝（cloneConfigure）。
func (w *World) cloneCfgLoad(owner *entity) (*cloneBossCfg, bool) {
	if owner.cloneCfg != nil {
		return owner.cloneCfg, true
	}
	cfg := &cloneBossCfg{}
	if w.db == nil {
		owner.cloneCfg = cfg
		return cfg, true
	}
	raw, err := w.db.GetKV(context.Background(), cloneCfgKey(owner.char.ID))
	if err != nil {
		w.log.Error("分身头目战配置读取失败，这次不改它也不覆盖库里的存档", "char", owner.char.ID, "err", err)
		return cfg, false
	}
	if strings.TrimSpace(raw) != "" {
		if json.Unmarshal([]byte(raw), cfg) != nil {
			*cfg = cloneBossCfg{} // 存档坏了：当没有，下次改动时会重写
		}
	}
	owner.cloneCfg = cfg
	return cfg, true
}

// cloneCfgOf 是只读用的 cloneCfgLoad（读不出来就当没有定制）。
func (w *World) cloneCfgOf(owner *entity) *cloneBossCfg {
	cfg, _ := w.cloneCfgLoad(owner)
	return cfg
}

// cloneCfgSave 把配置写回 KV（全默认就写空串，等于清掉存档）。
func (w *World) cloneCfgSave(owner *entity) {
	if w.db == nil || owner.cloneCfg == nil {
		return
	}
	val := ""
	if !owner.cloneCfg.empty() {
		b, err := json.Marshal(owner.cloneCfg)
		if err != nil {
			return
		}
		val = string(b)
	}
	if err := w.db.PutKV(context.Background(), cloneCfgKey(owner.char.ID), val); err != nil {
		w.log.Error("分身头目战配置存档失败", "char", owner.char.ID, "err", err)
	}
}

// cloneSlotIndex 是分身 cl 在 owner 队伍里的位置（1..4），不在队里回 0。
func cloneSlotIndex(owner, cl *entity) int {
	if owner == nil || owner.party == nil {
		return 0
	}
	for i := 1; i < partyMax; i++ {
		if owner.party.slots[i] == cl {
			return i
		}
	}
	return 0
}

// cloneSlotCfgOf 是现在对分身 cl 生效的头目战定制：只有头目战配置且没开照抄本人才有，否则回 nil。
func (w *World) cloneSlotCfgOf(owner, cl *entity) *cloneSlotCfg {
	if owner == nil || !owner.cloneBossMode || owner.cloneMirror {
		return nil
	}
	i := cloneSlotIndex(owner, cl)
	if i < 1 || i > 4 {
		return nil
	}
	return &w.cloneCfgOf(owner).Slots[i-1]
}

// ---------------- 装备：只认玩家自己有的 ----------------

// cloneGearKind 是道具能当哪一类装备：武器（SlotArm）、铠甲（SlotBody）、饰品（SlotDeco1）；别的（头盔、盾、鞋…）回 -1。
func (w *World) cloneGearKind(id int) int {
	def := w.game.Items[id]
	if def == nil {
		return -1
	}
	switch s := data.EquipSlot(def.Type); s {
	case data.SlotArm, data.SlotBody, data.SlotDeco1:
		return s
	}
	return -1
}

// cloneGearSources 依次列出玩家的装备来源：身上穿着的、道具栏里的、随身寄放里的（来源名与那一件）。
func (w *World) cloneGearSources(owner *entity, fn func(where string, it *Item) bool) {
	if owner.inv != nil {
		for i, it := range owner.inv {
			if it == nil {
				continue
			}
			where := "道具栏"
			if i < data.EquipSlots {
				where = "穿着"
			}
			if !fn(where, it) {
				return
			}
		}
	}
	for _, it := range w.poolItems(owner) {
		if it != nil && !fn("寄放", it) {
			return
		}
	}
}

// cloneFindGear 找玩家此刻有的这件道具（身上 > 道具栏 > 寄放），没有回 nil；同时回有几件（算两个饰品格能不能放同一件）。
func (w *World) cloneFindGear(owner *entity, id int) (found *Item, count int) {
	w.cloneGearSources(owner, func(_ string, it *Item) bool {
		if it.ID == id {
			if found == nil {
				found = it
			}
			count += it.count()
		}
		return true
	})
	return found, count
}

// cloneGearUsable：这件道具现在能不能给队友用（是对的那一类、玩家有、队友穿得上）。kind 是 SlotArm / SlotBody / SlotDeco1。
func (w *World) cloneGearUsable(owner *entity, id, kind, level int) (*Item, bool) {
	def := w.game.Items[id]
	if def == nil || w.cloneGearKind(id) != kind || def.Level > level {
		return nil, false
	}
	it, _ := w.cloneFindGear(owner, id)
	return it, it != nil
}

// cloneGearCopy 是给队友的那一件：玩家那件的复制品（Pile 1，耐久回满）。
func cloneGearCopy(src *Item) *Item {
	x := *src
	x.Pile, x.Dur, x.Crush = 1, 0, 0
	if src.Magic != nil {
		m := *src.Magic
		x.Magic = &m
	}
	return &x
}

// cloneApplyGear 在 cloneLoadout 默认档案装备之后，把玩家指定的武器、铠甲、饰品换上去；指定的东西不在了就留默认。
func (w *World) cloneApplyGear(owner, cl *entity, inv *inventory, cfg *cloneSlotCfg) {
	level := cl.char.Level
	put := func(slot, id, kind int) {
		if id == 0 {
			return
		}
		src, ok := w.cloneGearUsable(owner, id, kind, level)
		if !ok {
			return
		}
		if slot == data.SlotDeco2 { // 一个饰品栏已经戴着这件、玩家又只有一件：不重复戴
			if d1 := inv[data.SlotDeco1]; d1 != nil && d1.ID == id {
				if _, n := w.cloneFindGear(owner, id); n < 2 {
					return
				}
			}
		}
		inv[slot] = cloneGearCopy(src)
	}
	put(data.SlotArm, cfg.Weapon, data.SlotArm)
	put(data.SlotBody, cfg.Armor, data.SlotBody)
	put(data.SlotDeco1, cfg.Deco1, data.SlotDeco1)
	put(data.SlotDeco2, cfg.Deco2, data.SlotDeco1)
}

// cloneGearOptions 是可选装备清单：玩家身上、道具栏、寄放里的武器 / 铠甲 / 饰品，按道具编号去重（先到的来源算）。
func (w *World) cloneGearOptions(owner *entity) (weapons, armors, decos []proto.CloneItemOpt) {
	seen := map[int]bool{}
	w.cloneGearSources(owner, func(where string, it *Item) bool {
		if seen[it.ID] {
			return true
		}
		def := w.game.Items[it.ID]
		kind := w.cloneGearKind(it.ID)
		if def == nil || kind < 0 || def.Level > cloneMateLevel {
			return true
		}
		seen[it.ID] = true
		opt := proto.CloneItemOpt{ID: it.ID, Name: w.itemName(it), Info: psSquash(def.Memo), Where: where}
		switch kind {
		case data.SlotArm:
			weapons = append(weapons, opt)
		case data.SlotBody:
			armors = append(armors, opt)
		default:
			decos = append(decos, opt)
		}
		return true
	})
	return
}

// ---------------- 宠物：只认本体宠物栏与随身寄放 ----------------

// clonePetSig 是宠物的「特征」：模板、来历、捕获时的等级与成长、评级；这些捕获后就不再变（等级、名字会变，不算）。
func clonePetSig(p *Pet) string {
	var born [4]int
	if p.Born != nil {
		born = *p.Born
	}
	return fmt.Sprintf("%d.%d.%d.%d.%d.%v", p.TempNo, p.EnemyID, p.Owner, p.GetLevel, p.Rank, born)
}

// clonePetAt 取 "b:3"（宠物栏第 4 格）/ "p:7"（寄放第 8 只）指的那一只，没有回 nil。
func (w *World) clonePetAt(owner *entity, where string, idx int) *Pet {
	switch where {
	case "b":
		if owner.pets != nil && idx >= 0 && idx < PetSlots {
			return owner.pets.Pets[idx]
		}
	case "p":
		if pool := w.poolPets(owner); idx >= 0 && idx < len(pool) {
			return pool[idx]
		}
	}
	return nil
}

// cloneParsePetRef 解析客户端送来的 "b:<格>" / "p:<序号>"。
func cloneParsePetRef(s string) (where string, idx int, ok bool) {
	a, b, found := strings.Cut(strings.TrimSpace(s), ":")
	if !found || (a != "b" && a != "p") {
		return "", 0, false
	}
	n, err := strconv.Atoi(b)
	if err != nil || n < 0 {
		return "", 0, false
	}
	return a, n, true
}

// cloneFindPet 按记录找回玩家现在的那一只：先看上次的位置，再在宠物栏、寄放里按特征找；找不到回 nil。
func (w *World) cloneFindPet(owner *entity, ref *clonePetRef) *Pet {
	if ref == nil {
		return nil
	}
	if p := w.clonePetAt(owner, ref.Where, ref.Idx); p != nil && clonePetSig(p) == ref.Sig {
		return p
	}
	if owner.pets != nil {
		for _, p := range owner.pets.Pets {
			if p != nil && clonePetSig(p) == ref.Sig {
				return p
			}
		}
	}
	for _, p := range w.poolPets(owner) {
		if p != nil && clonePetSig(p) == ref.Sig {
			return p
		}
	}
	return nil
}

// cloneNewPetCopy 给分身 cl 一只玩家那只宠物的复制品：满血、满忠诚、主人是分身（不进任何人的宠物栏、不写库）。
func (w *World) cloneNewPetCopy(cl *entity, src *Pet) *Pet {
	cp := copyPet(src)
	if cp == nil {
		return nil
	}
	cp.Owner, cp.VariableAI = cl.char.ID, battle.MaxVariableAI
	cp.HP = w.petMaxHP(cp)
	return cp
}

func clonePetOptInfo(p *Pet) string {
	s := fmt.Sprintf("体%d 腕%d 耐%d 敏%d", p.Vital, p.Str, p.Tgh, p.Dex)
	if p.Trans > 0 {
		s = fmt.Sprintf("%d转 ", p.Trans) + s
	}
	return s
}

// clonePetOptions 是可选宠物清单：本体宠物栏、随身寄放栏里的每一只。
func (w *World) clonePetOptions(owner *entity) []proto.ClonePetOpt {
	var out []proto.ClonePetOpt
	if owner.pets != nil {
		for i, p := range owner.pets.Pets {
			if p != nil {
				out = append(out, proto.ClonePetOpt{Ref: fmt.Sprintf("b:%d", i), Name: p.displayName(), Level: p.Level, Trans: p.Trans, Where: "宠物栏", Info: clonePetOptInfo(p)})
			}
		}
	}
	for i, p := range w.poolPets(owner) {
		if p != nil {
			out = append(out, proto.ClonePetOpt{Ref: fmt.Sprintf("p:%d", i), Name: p.displayName(), Level: p.Level, Trans: p.Trans, Where: "寄放", Info: clonePetOptInfo(p)})
		}
	}
	return out
}

// cloneRideUsable 检查宠物 p 能否被 owner 的头目战分身骑乘（本体能骑，或属于基础四色老虎 / Common1 配对坐骑）。
func (w *World) cloneRideUsable(owner *entity, p *Pet) bool {
	if owner == nil || p == nil || w.game.Ride == nil {
		return false
	}
	if w.mountSprite(owner, p.Sprite) != 0 {
		return true
	}
	for _, sp := range w.game.Ride.CommonPets {
		if sp == p.Sprite {
			return true
		}
	}
	for _, c := range w.game.Ride.Common1 {
		if len(c) >= 3 && c[2] == p.Sprite {
			return true
		}
	}
	return false
}

// cloneAdaptSpriteForRide 当指定坐骑为基础四色老虎或固定配对坐骑且分身当前形象不匹配时，
// 优先保持分身原人物编号只换对应色系形象（四色老虎），或切到该坐骑对应的配对形象（雷龙等），确保统一坐骑 4 名队友全都能骑上。
func (w *World) cloneAdaptSpriteForRide(cl *entity, petSprite int) {
	if cl == nil || w.game.Ride == nil || w.mountSprite(cl, petSprite) != 0 {
		return
	}
	r := w.game.Ride
	bodyIdx := -1
	if cl.char.Sprite >= 100000 && cl.char.Sprite < 100240 {
		bodyIdx = (cl.char.Sprite - 100000) / 20
	}
	for colorIdx, sp := range r.CommonPets {
		if sp == petSprite && bodyIdx >= 0 && bodyIdx < len(r.PlayerColor) && colorIdx < len(r.PlayerColor[bodyIdx]) {
			if base := r.PlayerColor[bodyIdx][colorIdx]; base > 0 {
				cl.char.Sprite = base
				return
			}
		}
	}
	fallback := 0
	for _, c := range r.Common1 {
		if len(c) < 3 || c[2] != petSprite {
			continue
		}
		if fallback == 0 {
			fallback = c[1]
		}
		if bodyIdx >= 0 && c[1] >= 100000 && c[1] < 100240 && (c[1]-100000)/20 == bodyIdx {
			cl.char.Sprite = c[1]
			return
		}
	}
	if fallback > 0 {
		cl.char.Sprite = fallback
	}
}

// cloneRideOptions 是可选坐骑清单：本体宠物栏与随身寄放里所有分身骑得上的宠物。
func (w *World) cloneRideOptions(owner *entity) []proto.ClonePetOpt {
	var out []proto.ClonePetOpt
	if owner.pets != nil {
		for i, p := range owner.pets.Pets {
			if p != nil && w.cloneRideUsable(owner, p) {
				out = append(out, proto.ClonePetOpt{Ref: fmt.Sprintf("b:%d", i), Name: p.displayName(), Level: p.Level, Trans: p.Trans, Where: "宠物栏", Info: clonePetOptInfo(p)})
			}
		}
	}
	for i, p := range w.poolPets(owner) {
		if p != nil && w.cloneRideUsable(owner, p) {
			out = append(out, proto.ClonePetOpt{Ref: fmt.Sprintf("p:%d", i), Name: p.displayName(), Level: p.Level, Trans: p.Trans, Where: "寄放", Info: clonePetOptInfo(p)})
		}
	}
	return out
}

// ---------------- 名册（客户端复制建队面板的数据） ----------------

func (w *World) sendCloneRoster(owner *entity) {
	if owner == nil || owner.isClone || owner.client == nil {
		return
	}
	owner.client.Send(w.buildCloneRoster(owner))
}

func (w *World) buildCloneRoster(owner *entity) *proto.CloneRoster {
	out := &proto.CloneRoster{Mode: "grind", Focus: owner.cloneFocus, Mirror: owner.cloneMirror, Plain: w.clonePlainPref(owner)}
	if owner.cloneBossMode {
		out.Mode = "boss"
	}
	out.Weapons, out.Armors, out.Decos = w.cloneGearOptions(owner)
	out.Pets = w.clonePetOptions(owner)
	out.Rides = w.cloneRideOptions(owner)
	out.Profiles = w.cloneProfileOptions(owner)
	if !owner.isLeader() {
		return out
	}
	for i := 1; i < partyMax; i++ {
		m := owner.party.slots[i]
		if m == nil || !m.isClone || m.cloneOwner != owner.id || m.cloneMate == nil {
			continue
		}
		st := w.stats(m)
		s := proto.CloneSlot{Slot: i, Name: m.char.Name, Level: m.char.Level, Role: m.cloneRole,
			Vital: m.char.Vital, Str: m.char.Str, Tgh: m.char.Tgh, Dex: m.char.Dex, Atk: st.Atk, Def: st.Def, Quick: st.Quick,
			HP: m.char.HP, MaxHp: st.MaxHP, Mp: m.char.MP, MaxMp: st.MaxMP,
			Earth: m.char.Earth, Water: m.char.Water, Fire: m.char.Fire, Wind: m.char.Wind,
			PetName: "随机", SpareName: "随机", RideName: "默认"}
		itemName := func(slot int) string {
			if it := m.inv[slot]; it != nil {
				return w.itemName(it)
			}
			return "无"
		}
		s.WeaponName, s.ArmorName, s.Deco1Name, s.Deco2Name = itemName(data.SlotArm), itemName(data.SlotBody), itemName(data.SlotDeco1), itemName(data.SlotDeco2)
		if m.pets != nil {
			if b := m.pets.Battle; b >= 0 && m.pets.Pets[b] != nil {
				s.PetName = m.pets.Pets[b].displayName()
			}
			if sp := m.pets.Pets[3]; sp != nil {
				s.SpareName = sp.displayName()
			}
			if rd := m.pets.Ride; rd >= 0 && m.pets.Pets[rd] != nil {
				s.RideName = m.pets.Pets[rd].displayName()
			}
		}
		if owner.cloneBossMode {
			c := w.cloneCfgOf(owner).Slots[i-1]
			s.Stat, s.Elem = c.Stat, c.Elem
			level := m.char.Level
			cur := func(id, kind int) int { // 现在真的生效的指定装备（东西不在了就是 0 = 默认）
				if _, ok := w.cloneGearUsable(owner, id, kind, level); ok && id != 0 {
					return id
				}
				return 0
			}
			s.Weapon, s.Armor = cur(c.Weapon, data.SlotArm), cur(c.Armor, data.SlotBody)
			s.Deco1, s.Deco2 = cur(c.Deco1, data.SlotDeco1), cur(c.Deco2, data.SlotDeco1)
			petRef := func(r *clonePetRef) string {
				if p := w.cloneFindPet(owner, r); p != nil {
					where, idx := w.clonePetLocate(owner, p)
					return fmt.Sprintf("%s:%d", where, idx)
				}
				return ""
			}
			s.Pet, s.Spare = petRef(c.Pet), petRef(c.Spare)
			if p := w.cloneFindPet(owner, c.Ride); p != nil && w.cloneRideUsable(owner, p) {
				where, idx := w.clonePetLocate(owner, p)
				s.Ride = fmt.Sprintf("%s:%d", where, idx)
			}
		}
		out.Slots = append(out.Slots, s)
	}
	return out
}

// clonePetLocate 是宠物 p 现在在本体宠物栏还是寄放、第几个（客户端用它高亮当前选中的那一只）。
func (w *World) clonePetLocate(owner *entity, p *Pet) (string, int) {
	if owner.pets != nil {
		for i, q := range owner.pets.Pets {
			if q == p {
				return "b", i
			}
		}
	}
	for i, q := range w.poolPets(owner) {
		if q == p {
			return "p", i
		}
	}
	return "b", -1
}

// ---------------- 客户端的定制请求 ----------------

// ConfigureClone 处理客户端「复制建队」工作台送来的定制请求（proto.CloneConfig）。
func (w *World) ConfigureClone(charID, slot int, field, value string) {
	w.Do(func() {
		if owner := w.players[charID]; owner != nil && !owner.isClone {
			w.cloneConfigure(owner, slot, field, value)
		}
	})
}

// cloneConfigure 的字段：info 要名册（面板打开时用，不出聊天行）；reset 重置全部；stat / elem（值 "auto" = 默认）；weapon / armor / deco1 / deco2（道具编号，"auto" 或 0 = 默认）；
// pet / spare（"b:<格>" / "p:<序号>"，"auto" = 随机）。除 info 以外都只在头目战配置、战斗外、有这个位置的分身时才收；收下后重新对齐、回传名册。
func (w *World) cloneConfigure(owner *entity, slot int, field, value string) {
	reject := func(msg string) {
		w.sysMsg(owner, "【分身配置】"+msg, colorRed)
		w.sendCloneRoster(owner)
	}
	if field == "info" {
		w.sendCloneRoster(owner)
		return
	}
	if owner.fight != nil || owner.watch != nil {
		reject("战斗中不能改分身配置。")
		return
	}
	switch field {
	case "profile_save":
		w.cloneProfileSave(owner, slot)
		return
	case "profile_load":
		w.cloneProfileLoad(owner, slot)
		return
	case "profile_del":
		w.cloneProfileDelete(owner, slot)
		return
	}
	if !owner.cloneBossMode {
		reject("头目配置才能改。")
		return
	}
	if field == "reset" {
		w.cloneResetBossCfg(owner)
		return
	}
	if field == "ride_all" {
		cfg, ok := w.cloneCfgLoad(owner)
		if !ok {
			reject("配置存档读取失败，稍后再试。")
			return
		}
		auto := value == "" || value == "auto" || value == "0"
		var ref *clonePetRef
		petName := ""
		if !auto {
			where, idx, ok := cloneParsePetRef(value)
			var p *Pet
			if ok {
				p = w.clonePetAt(owner, where, idx)
			}
			if p == nil {
				reject("你没有这只宠物（要在宠物栏或随身寄放里）。")
				return
			}
			if !w.cloneRideUsable(owner, p) {
				reject("这只宠物无法作为坐骑（需已学对应骑乘证或为基础坐骑）。")
				return
			}
			ref = &clonePetRef{Sig: clonePetSig(p), Where: where, Idx: idx}
			petName = p.displayName()
		}
		for i := 0; i < 4; i++ {
			if ref == nil {
				cfg.Slots[i].Ride = nil
			} else {
				cp := *ref
				cfg.Slots[i].Ride = &cp
			}
		}
		if owner.cloneMirror {
			owner.cloneMirror = false
			w.sysMsg(owner, "【分身配置】已关掉照抄本人，改用你定的配置。", colorYellow)
		}
		w.cloneCfgSave(owner)
		w.alignCloneMates(owner)
		if ref == nil {
			w.sysMsg(owner, "【分身配置】已将全部 4 名队友的坐骑恢复为默认。", colorYellow)
		} else {
			w.sysMsg(owner, fmt.Sprintf("【分身配置】已将全部 4 名队友的坐骑统一为【%s】！", petName), colorYellow)
		}
		w.sendCloneStatusMsg(owner)
		return
	}
	if !owner.isLeader() || slot < 1 || slot >= partyMax {
		reject("这个位置没有分身。")
		return
	}
	m := owner.party.slots[slot]
	if m == nil || !m.isClone || m.cloneOwner != owner.id || m.cloneMate == nil {
		reject(fmt.Sprintf("%d 号位没有分身。", slot))
		return
	}
	cfg, ok := w.cloneCfgLoad(owner)
	if !ok {
		reject("配置存档读取失败，稍后再试。")
		return
	}
	sc := &cfg.Slots[slot-1]
	auto := value == "" || value == "auto" || value == "0"

	setItem := func(dst *int, kind int) bool {
		if auto {
			*dst = 0
			return true
		}
		id, err := strconv.Atoi(value)
		if err != nil {
			reject("没有这件装备。")
			return false
		}
		if _, ok := w.cloneGearUsable(owner, id, kind, cloneMateLevel); !ok {
			reject("你没有这件装备（要在身上、道具栏或随身寄放里）。")
			return false
		}
		*dst = id
		return true
	}
	setPet := func(dst **clonePetRef) bool {
		if auto {
			*dst = nil
			return true
		}
		where, idx, ok := cloneParsePetRef(value)
		p := (*Pet)(nil)
		if ok {
			p = w.clonePetAt(owner, where, idx)
		}
		if p == nil {
			reject("你没有这只宠物（要在宠物栏或随身寄放里）。")
			return false
		}
		*dst = &clonePetRef{Sig: clonePetSig(p), Where: where, Idx: idx}
		return true
	}

	switch field {
	case "stat":
		if _, ok := cloneStatProfiles[value]; !ok && !auto {
			reject("没有这个加点方案。")
			return
		}
		sc.Stat = value
		if auto {
			sc.Stat = ""
		}
	case "elem":
		if _, ok := cloneElemProfiles[value]; !ok && !auto {
			reject("没有这个属性方案。")
			return
		}
		sc.Elem = value
		if auto {
			sc.Elem = ""
		}
	case "weapon":
		if !setItem(&sc.Weapon, data.SlotArm) {
			return
		}
	case "armor":
		if !setItem(&sc.Armor, data.SlotBody) {
			return
		}
	case "deco1", "deco2":
		dst := &sc.Deco1
		if field == "deco2" {
			dst = &sc.Deco2
		}
		prev := *dst
		if !setItem(dst, data.SlotDeco1) {
			return
		}
		// 两格饰品实际将戴同一件、玩家又只有一件：选的时候就拒掉（含另一格沿用默认档案饰品的情况）
		eff1, eff2 := sc.Deco1, sc.Deco2
		if eff1 == 0 || eff2 == 0 {
			if prof := cloneProfileFor(m.cloneRole, cloneRoleOrdinal(owner, m)); prof != nil {
				for _, gi := range prof.Items {
					if gi.slot == data.SlotDeco1 && eff1 == 0 {
						eff1 = gi.item
					} else if gi.slot == data.SlotDeco2 && eff2 == 0 {
						eff2 = gi.item
					}
				}
			}
		}
		if eff1 != 0 && eff1 == eff2 {
			if _, n := w.cloneFindGear(owner, eff1); n < 2 {
				*dst = prev
				reject("这件饰品你只有一件，两格不能戴同一件。")
				return
			}
		}
	case "pet":
		if !setPet(&sc.Pet) {
			return
		}
		m.clonePetSrc = -1 // 头目战配置的出战宠以存档为准，不再另挂 /clone pet 的格位指派
	case "spare":
		if !setPet(&sc.Spare) {
			return
		}
	case "ride":
		if auto {
			sc.Ride = nil
		} else {
			where, idx, ok := cloneParsePetRef(value)
			var p *Pet
			if ok {
				p = w.clonePetAt(owner, where, idx)
			}
			if p == nil {
				reject("你没有这只宠物（要在宠物栏或随身寄放里）。")
				return
			}
			if !w.cloneRideUsable(owner, p) {
				reject("这只宠物无法作为坐骑（需已学对应骑乘证或为基础坐骑）。")
				return
			}
			sc.Ride = &clonePetRef{Sig: clonePetSig(p), Where: where, Idx: idx}
		}
	default:
		reject("不认识这项配置。")
		return
	}
	if owner.cloneMirror {
		owner.cloneMirror = false
		w.sysMsg(owner, "【分身配置】已关掉照抄本人，改用你定的配置。", colorYellow)
		w.alignCloneMates(owner) // 照抄一关，所有队友都回到各自的配置
	}
	w.cloneCfgSave(owner)
	w.cloneRefresh(owner, m)
	w.sendCloneStatusMsg(owner)
}

// cloneRefresh 让分身 m 马上按新配置对齐并刷新头上与队伍窗口。
func (w *World) cloneRefresh(owner, m *entity) {
	if m.cloneMate != nil {
		m.name = cloneName(owner, m)
		m.char.Name = m.name
	}
	if w.cloneAlign(owner, m) {
		w.refreshCloneAppearance(m)
	}
	w.partyUpdate(m)
}

// cloneResetBossCfg 是「重置」：清掉四个位置的定制并删存档，现有分身回到预设阵容与默认档案。
func (w *World) cloneResetBossCfg(owner *entity) {
	owner.cloneCfg = &cloneBossCfg{}
	w.cloneCfgSave(owner)
	if owner.isLeader() {
		for i := 1; i < partyMax; i++ {
			if m := owner.party.slots[i]; m != nil && m.isClone && m.cloneOwner == owner.id {
				m.clonePetSrc = -1
				m.cloneRole = cloneBossRoles[i-1]
				w.renameCloneForRole(owner, m)
			}
		}
		w.alignCloneMates(owner)
	}
	w.sysMsg(owner, "【分身配置】头目配置已重置为默认档案。", colorYellow)
	w.sendCloneStatusMsg(owner)
}

// ---------------- 建队方案 Profile 存档 / 读档（4 组，支持刷怪与头目全套配置一键保存与恢复） ----------------

const cloneProfileCount = 4

type cloneSavedProfile struct {
	Saved  bool         `json:"saved,omitempty"`
	Mode   string       `json:"mode,omitempty"` // "grind" | "boss"
	Count  int          `json:"count,omitempty"`
	Focus  bool         `json:"focus,omitempty"`
	Mirror bool         `json:"mirror,omitempty"`
	Plain  bool         `json:"plain,omitempty"`
	Roles  [4]string    `json:"roles,omitempty"`
	Boss   cloneBossCfg `json:"boss,omitempty"`
}

func cloneProfilesKey(charID int64) string { return fmt.Sprintf("ps_cloneprof:%d", charID) }

func clonePetRefCopy(r *clonePetRef) *clonePetRef {
	if r == nil {
		return nil
	}
	cp := *r
	return &cp
}

func cloneBossCfgCopy(src cloneBossCfg) cloneBossCfg {
	out := src
	for i := range out.Slots {
		out.Slots[i].Pet = clonePetRefCopy(src.Slots[i].Pet)
		out.Slots[i].Spare = clonePetRefCopy(src.Slots[i].Spare)
		out.Slots[i].Ride = clonePetRefCopy(src.Slots[i].Ride)
	}
	return out
}

func (w *World) cloneProfilesLoad(owner *entity) ([cloneProfileCount]cloneSavedProfile, bool) {
	var list [cloneProfileCount]cloneSavedProfile
	if w.db == nil || owner == nil {
		return list, true
	}
	raw, err := w.db.GetKV(context.Background(), cloneProfilesKey(owner.char.ID))
	if err != nil {
		w.log.Error("分身方案读取失败", "char", owner.char.ID, "err", err)
		return list, false
	}
	if strings.TrimSpace(raw) != "" {
		if json.Unmarshal([]byte(raw), &list) != nil {
			return [cloneProfileCount]cloneSavedProfile{}, true
		}
	}
	return list, true
}

func (w *World) cloneProfilesSave(owner *entity, list [cloneProfileCount]cloneSavedProfile) bool {
	if w.db == nil || owner == nil {
		return true
	}
	empty := true
	for _, p := range list {
		if p.Saved {
			empty = false
			break
		}
	}
	val := ""
	if !empty {
		b, err := json.Marshal(list)
		if err != nil {
			return false
		}
		val = string(b)
	}
	if err := w.db.PutKV(context.Background(), cloneProfilesKey(owner.char.ID), val); err != nil {
		w.log.Error("分身方案存档失败", "char", owner.char.ID, "err", err)
		return false
	}
	return true
}

func cloneRoleShortLabel(r string) string {
	switch r {
	case cloneRoleHealer:
		return "奶"
	case cloneRoleControl:
		return "控"
	default:
		return "攻"
	}
}

func cloneProfileSummary(p cloneSavedProfile) string {
	if !p.Saved {
		return ""
	}
	modeTag := "刷怪"
	if p.Mode == "boss" {
		modeTag = "头目"
	}
	var roles []string
	n := max(0, min(4, p.Count))
	for i := 0; i < n; i++ {
		roles = append(roles, cloneRoleShortLabel(p.Roles[i]))
	}
	parts := []string{fmt.Sprintf("%s %d名", modeTag, n)}
	if len(roles) > 0 {
		parts = append(parts, strings.Join(roles, "/"))
	}
	if p.Mirror {
		parts = append(parts, "照抄")
	} else if p.Mode == "grind" && p.Plain {
		parts = append(parts, "普通套")
	}
	if !p.Focus {
		parts = append(parts, "散打")
	}
	return strings.Join(parts, " · ")
}

func (w *World) cloneProfileOptions(owner *entity) []proto.CloneProfileOpt {
	list, _ := w.cloneProfilesLoad(owner)
	out := make([]proto.CloneProfileOpt, cloneProfileCount)
	for i, p := range list {
		out[i] = proto.CloneProfileOpt{
			Slot:    i + 1,
			Saved:   p.Saved,
			Mode:    p.Mode,
			Count:   p.Count,
			Summary: cloneProfileSummary(p),
		}
	}
	return out
}

func (w *World) cloneProfileSave(owner *entity, slot int) {
	if slot < 1 || slot > cloneProfileCount {
		w.sysMsg(owner, fmt.Sprintf("【分身方案】方案编号需为 1~%d。", cloneProfileCount), colorRed)
		w.sendCloneRoster(owner)
		return
	}
	list, ok := w.cloneProfilesLoad(owner)
	if !ok {
		w.sysMsg(owner, "【分身方案】读取存档失败，请稍后再试。", colorRed)
		w.sendCloneRoster(owner)
		return
	}
	cfg, ok := w.cloneCfgLoad(owner)
	if !ok {
		w.sysMsg(owner, "【分身方案】读取当前配置失败，请稍后再试。", colorRed)
		w.sendCloneRoster(owner)
		return
	}
	mode := "grind"
	defRoles := cloneGrindRoles
	if owner.cloneBossMode {
		mode = "boss"
		defRoles = cloneBossRoles
	}
	prof := cloneSavedProfile{
		Saved:  true,
		Mode:   mode,
		Focus:  owner.cloneFocus,
		Mirror: owner.cloneMirror,
		Plain:  w.clonePlainPref(owner),
		Roles:  defRoles,
		Boss:   cloneBossCfgCopy(*cfg),
	}
	if owner.isLeader() {
		for i := 1; i < partyMax; i++ {
			if m := owner.party.slots[i]; m != nil && m.isClone && m.cloneOwner == owner.id && m.cloneMate != nil {
				prof.Count++
				prof.Roles[i-1] = m.cloneRole
				if owner.cloneBossMode {
					prof.Boss.Slots[i-1].Role = m.cloneRole
				}
			}
		}
	}
	list[slot-1] = prof
	if !w.cloneProfilesSave(owner, list) {
		w.sysMsg(owner, "【分身方案】保存失败，请稍后再试。", colorRed)
		w.sendCloneRoster(owner)
		return
	}
	w.sysMsg(owner, fmt.Sprintf("【分身方案】已保存到「方案 %d」（%s）！", slot, cloneProfileSummary(prof)), colorYellow)
	w.sendCloneRoster(owner)
}

func (w *World) cloneProfileLoad(owner *entity, slot int) {
	if slot < 1 || slot > cloneProfileCount {
		w.sysMsg(owner, fmt.Sprintf("【分身方案】方案编号需为 1~%d。", cloneProfileCount), colorRed)
		w.sendCloneRoster(owner)
		return
	}
	if owner.fight != nil || owner.watch != nil || owner.trade != nil || owner.stall != nil || owner.buying != nil {
		w.sysMsg(owner, "【分身方案】战斗或交易中无法读取方案。", colorRed)
		w.sendCloneRoster(owner)
		return
	}
	if owner.isFollower() {
		w.sysMsg(owner, "【分身方案】你目前是队员，请先离队再读取建队方案。", colorRed)
		w.sendCloneRoster(owner)
		return
	}
	list, ok := w.cloneProfilesLoad(owner)
	if !ok {
		w.sysMsg(owner, "【分身方案】读取存档失败，请稍后再试。", colorRed)
		w.sendCloneRoster(owner)
		return
	}
	prof := list[slot-1]
	if !prof.Saved {
		w.sysMsg(owner, fmt.Sprintf("【分身方案】「方案 %d」尚未保存配置。", slot), colorRed)
		w.sendCloneRoster(owner)
		return
	}

	// 1. 先恢复普通套与头目定制存档
	owner.clonePlain = 1
	plainVal := ""
	if prof.Plain {
		owner.clonePlain, plainVal = 2, "plain"
	}
	if w.db != nil {
		_ = w.db.PutKV(context.Background(), clonePlainKey(owner.char.ID), plainVal)
	}
	cp := cloneBossCfgCopy(prof.Boss)
	owner.cloneCfg = &cp
	w.cloneCfgSave(owner)

	// 2. 调整分身人数到方案保存的数量
	wantCount := max(0, min(4, prof.Count))
	curClones := 0
	if owner.isLeader() {
		for i := 1; i < partyMax; i++ {
			if m := owner.party.slots[i]; m != nil && m.isClone && m.cloneOwner == owner.id && m.cloneMate != nil {
				curClones++
			}
		}
	}
	if wantCount == 0 {
		w.clearClones(owner)
	} else {
		if curClones > wantCount {
			w.clearClones(owner)
			curClones = 0
		}
		if curClones < wantCount {
			w.cloneAdd(owner, wantCount-curClones)
		}
	}

	// 3. 恢复模式、集火/照抄开关与 1..4 号位定位并对齐全部属性/装备/宠物/坐骑（放在 cloneAdd 之后，避免被新队默认值覆盖）
	owner.cloneBossMode = prof.Mode == "boss"
	owner.cloneFocus = prof.Focus
	owner.cloneMirror = prof.Mirror
	if owner.isLeader() {
		for i := 1; i < partyMax; i++ {
			if m := owner.party.slots[i]; m != nil && m.isClone && m.cloneOwner == owner.id && m.cloneMate != nil {
				role := prof.Roles[i-1]
				if role != cloneRoleDPS && role != cloneRoleHealer && role != cloneRoleControl {
					if owner.cloneBossMode {
						role = cloneBossRoles[i-1]
					} else {
						role = cloneGrindRoles[i-1]
					}
				}
				m.cloneRole = role
				m.clonePetSrc = -1
				w.renameCloneForRole(owner, m)
			}
		}
		w.alignCloneMates(owner)
	}
	w.sysMsg(owner, fmt.Sprintf("【分身方案】已读取「方案 %d」（%s）！", slot, cloneProfileSummary(prof)), colorYellow)
	w.sendCloneStatusMsg(owner)
}

func (w *World) cloneProfileDelete(owner *entity, slot int) {
	if slot < 1 || slot > cloneProfileCount {
		w.sysMsg(owner, fmt.Sprintf("【分身方案】方案编号需为 1~%d。", cloneProfileCount), colorRed)
		w.sendCloneRoster(owner)
		return
	}
	list, ok := w.cloneProfilesLoad(owner)
	if !ok {
		w.sysMsg(owner, "【分身方案】读取存档失败，请稍后再试。", colorRed)
		w.sendCloneRoster(owner)
		return
	}
	list[slot-1] = cloneSavedProfile{}
	if !w.cloneProfilesSave(owner, list) {
		w.sysMsg(owner, "【分身方案】清空失败，请稍后再试。", colorRed)
		w.sendCloneRoster(owner)
		return
	}
	w.sysMsg(owner, fmt.Sprintf("【分身方案】已清空「方案 %d」。", slot), colorYellow)
	w.sendCloneRoster(owner)
}
