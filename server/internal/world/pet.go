package world

import (
	"encoding/json"
	"strings"

	"sa/server/internal/battle"
	"sa/server/internal/proto"
)

// 宠物（原版宠物也是一个 Char，CHAR_TYPEPET；gmsv/char/pet.c、enemy.c、char_data.c）：
//   宠物栏      CHAR_MAXPETHAVE 5 格；出战的宠物是 CHAR_DEFAULTPET，待命的是 CHAR_WORKSTANDBYPET 的位元
//   产生        PET_createPetFromCharaIndex（捕获）：照抄敌人当时的数值
//   忠诚度      CHAR_complianceParameter 的 CHAR_WORKFIXAI
//   升级        CHAR_LevelUpCheck + CHAR_PetLevelUp（按 ALLOCPOINT 与 PETRANK 成长）

const (
	PetSlots    = 5  // CHAR_MAXPETHAVE
	maxStandby  = 4  // 原客户端 BattlePetStMenCnt < 4：待命的最多 4 只
	petNameMax  = 16 // lssproto_KN_recv：名字最多 16 个字节
	petSkillMax = 7  // CHAR_MAXPETSKILLHAVE
)

// Pet 是宠物栏里的一只宠物。Vital/Str/Tgh/Dex 是原版内部值（不像角色的点数，宠物的是成长次数 × 成长率，不一定是 100 的倍数）。
type Pet struct {
	TempNo     int    `json:"temp"`  // CHAR_PETID：敌人模板编号
	EnemyID    int    `json:"enemy"` // CHAR_PETENEMYID
	Name       string `json:"name"`
	FreeName   string `json:"free,omitempty"` // CHAR_USERPETNAME：主人取的名字
	Owner      int64  `json:"owner"`          // 捕获它的角色（CHAR_CDKEY；只有原主人能改名）
	Sprite     int    `json:"sprite"`
	Level      int    `json:"lv"`
	Exp        int    `json:"exp"`
	HP         int    `json:"hp"`
	Vital      int    `json:"vit"`
	Str        int    `json:"str"`
	Tgh        int    `json:"tgh"`
	Dex        int    `json:"dex"`
	Alloc      [4]int `json:"alloc"` // CHAR_ALLOCPOINT
	Rank       int    `json:"rank"`  // CHAR_PETRANK
	Attr       [4]int `json:"attr"`  // 地水火风 0..100
	Resist     [6]int `json:"resist"`
	Skills     [7]int `json:"skills"` // 技能编号，-1 为空
	Slot       int    `json:"slot"`   // CHAR_SLOT：可用的技能栏数
	ModAI      int    `json:"modai"`
	VariableAI int    `json:"vai"` // CHAR_VARIABLEAI（100 为 1 点忠诚度）
	Rare       int    `json:"rare"`
	Critical   int    `json:"cri"`
	Counter    int    `json:"ctr"`
	GetLevel   int    `json:"getlv"` // CHAR_PETGETLV：捕获时的等级
	LimitLevel int    `json:"limit,omitempty"`
	Trans      int    `json:"trans,omitempty"`
	EventPet   bool   `json:"ev,omitempty"` // CHAR_ENDEVENT：任务给的宠物（任务条件里写了 EV 的才认它）
	// Mag 是魔法熟练度与抗魔（CHAR_EARTH_EXP.. 等），没打过魔法的宠物为 nil
	Mag *battle.MagicSkill `json:"mag,omitempty"`
	// Items 是身上的道具（_PET_ITEM，7 格，petitem.go），都没有时为 nil
	Items []*Item `json:"items,omitempty"`
	// 旧存档：宠物邮件（已删，2026-11-27）飞出去的宠物与它带着的道具；上线时 returnAwayPets 收回，之后不会再是 true
	Away     bool  `json:"away,omitempty"`
	MailItem *Item `json:"mailItem,omitempty"`
	// Guard 是家族守护兽（CHAR_PETFAMILY）
	Guard bool `json:"guard,omitempty"`
	// GuardChar 只在宠物放进账号共用的寄放时有值：是哪个角色的家族守护兽（stash.go）；在身上时是 0
	GuardChar int64 `json:"gchar,omitempty"`
	// Born 是捕获时的体腕耐敏（扩展资料算实际成长用，petext.go）；旧存档没有
	Born *[4]int `json:"born,omitempty"`
	// Lv1 是 1 级时的体腕耐敏记录（petgrade.go 算成长率用）：拍卖行的宠物是卖家养上来的，GetLevel / Born 记成交时的等级与数，
	// 1 级时的数留在这里；别的宠物没有（1 级到手的看 GetLevel = 1 与 Born）
	Lv1 *[4]int `json:"lv1,omitempty"`
	// GradeMark 是上次显示给玩家的评级档位 + 1（0 = 还没有记；petgrade.go 防跳动用），旧存档没有
	GradeMark int `json:"gmark,omitempty"`
	// IsFusion 标记该宠物是否为 5.0 融合孵化的专属融合宠（不可再次融合或 MM 转生）
	IsFusion bool `json:"fus,omitempty"`
}

// gbkLen 是字串在原版（GBK）里的字节数：中文 2 个字节。
func gbkLen(s string) int {
	n := 0
	for _, r := range s {
		if r < 0x80 {
			n++
		} else {
			n += 2
		}
	}
	return n
}

// petBag 是宠物栏：Battle 是出战的那一格（-1 没有），Standby 是待命的位元。
type petBag struct {
	Pets    [PetSlots]*Pet `json:"pets"`
	Battle  int            `json:"battle"`
	Standby int            `json:"standby"`
	Pool    []*Pet         `json:"pool,omitempty"` // 寄放在宠物店的宠物（CHAR_POOLPET，petshop.go）
	// 骑宠（ride.go）：骑着的那一格（CHAR_RIDEPET，-1 没有）、能骑的宠物等级上限（CHAR_LEARNRIDE，0 当作预设）、
	// 骑宠证书（CHAR_LOWRIDEPETS / 1 / 2 的位元）
	Ride      int       `json:"ride"`
	LearnRide int       `json:"learnride,omitempty"`
	Licence   [3]uint32 `json:"licence"`
}

func parsePets(s string) *petBag {
	b := &petBag{Battle: -1, Ride: -1}
	if s != "" {
		if err := json.Unmarshal([]byte(s), b); err != nil {
			return &petBag{Battle: -1, Ride: -1}
		}
	}
	if b.Battle < 0 || b.Battle >= PetSlots || b.Pets[b.Battle] == nil {
		b.Battle = -1
	}
	if b.Ride < 0 || b.Ride >= PetSlots || b.Pets[b.Ride] == nil {
		b.Ride = -1
	}
	return b
}

func (b *petBag) String() string {
	out, _ := json.Marshal(b)
	return string(out)
}

// free 是第一个空格（CHAR_getCharPetElement），满了回 -1。
func (b *petBag) free() int {
	for i, p := range b.Pets {
		if p == nil {
			return i
		}
	}
	return -1
}

// freeCount 是空格数（NPC 条件 rePET）。
func (b *petBag) freeCount() int {
	n := 0
	for _, p := range b.Pets {
		if p == nil {
			n++
		}
	}
	return n
}

// displayName：有主人取的名字就用它（CHAR_getUseName）。
func (p *Pet) displayName() string {
	if p.FreeName != "" {
		return p.FreeName
	}
	return p.Name
}

func (p *Pet) derive() battle.Stats {
	return battle.Derive(float64(p.Vital), float64(p.Str), float64(p.Tgh), float64(p.Dex))
}

// addVariableAI 是 CHAR_PetAddVariableAi：变动值限制在 ±100×100 之间。
func (p *Pet) addVariableAI(n int) {
	p.VariableAI = max(battle.MinVariableAI, min(battle.MaxVariableAI, p.VariableAI+n))
}

// petFromFighter 是 PET_createPetFromCharaIndex：把被捕获的敌人照当时的数值变成宠物（HP 也是当时的 HP）。
func petFromFighter(f *battle.Fighter, owner int64) *Pet {
	s := f.Seed
	p := &Pet{TempNo: s.TempNo, EnemyID: s.EnemyID, Name: f.Name, Owner: owner, Sprite: f.Sprite, Level: f.Level,
		HP: f.HP, Vital: int(f.Base[0]), Str: int(f.Base[1]), Tgh: int(f.Base[2]), Dex: int(f.Base[3]),
		Alloc: s.Alloc, Rank: s.Rank, Attr: f.Attr, Skills: s.Skills, Slot: s.Slot, ModAI: s.ModAI,
		Rare: f.Rare, Critical: s.Critical, Counter: s.Counter, GetLevel: f.Level, LimitLevel: s.LimitLevel}
	p.Born = &[4]int{p.Vital, p.Str, p.Tgh, p.Dex}
	for i := range p.Resist {
		p.Resist[i] = f.Resist[i+1]
	}
	return p
}

// petLoyalty 是 CHAR_complianceParameter 的宠物忠诚度（CHAR_WORKFIXAI）：
// (主人等级 × 主人魅力 × 1.1) / (宠物等级 × MODAI) × 100，最多 100；再加 VARIABLEAI / 100；
// 主人转生过时再加 (最高等级 − 主人等级) / 2；结果在 0..100。
func (w *World) petLoyalty(e *entity, p *Pet) int {
	return max(0, min(100, w.petLoyaltyRaw(e, p)))
}

// petLoyaltyRaw 是 petLoyalty 还没夹到 0..100 之前的值（捕获时按它算要扣多少 VARIABLEAI）。
func (w *World) petLoyaltyRaw(e *entity, p *Pet) int {
	modai := p.ModAI
	if modai <= 0 {
		modai = 100
	}
	charm := w.stats(e).Charm
	ai := int(float64(e.char.Level*charm) * 1.10 / float64(max(1, p.Level)*modai) * 100)
	ai = min(ai, 100)
	ai = int(float64(ai) + float64(p.VariableAI)*0.01)
	if e.char.Trans > 0 {
		ai += (MaxLevel - e.char.Level) / 2
	}
	return ai
}

// TransCaptureMaxAI 是转生过的角色刚抓到的宠物的忠诚上限。17173「关于转生」：转生角色抓 Lv1 宠初始忠诚约 90，
// 普通角色为 59（CHAR_DEFAULTMAXAI 60）。gmsv 的 BATTLE_Capture 只把夹过 100 的忠诚度压回 60，转生加成
// (最高等级 − 主人等级) / 2 夹掉后才加回来，人物等级一高就几乎只剩 60；这里照 17173 的数字直接以 90 为准（用户决定 2026-11-26）。
const TransCaptureMaxAI = 90

// captureLoyalty 是 BATTLE_Capture 后的忠诚度上限：VARIABLEAI 清零后，忠诚度超过上限的部分从 VARIABLEAI 扣掉，
// 让刚抓到时正好是上限（普通角色 60，转生角色 90）；本来就不到上限的不动。
func (w *World) captureLoyalty(e *entity, p *Pet) {
	limit := battle.DefaultMaxAI
	if e.char.Trans > 0 {
		limit = TransCaptureMaxAI
	}
	p.VariableAI = 0
	if over := w.petLoyaltyRaw(e, p) - limit; over > 0 {
		p.addVariableAI(-over * 100)
	}
}

// petMaxLevel：宠物的等级上限（CHAR_LevelUpCheck：有 LIMITLEVEL 的到那一级为止）。
func petMaxLevel(p *Pet) int {
	if p.LimitLevel > 0 {
		return min(MaxLevel, p.LimitLevel)
	}
	return MaxLevel
}

// petGainExp 加经验并升级，返回升了几级（CHAR_LevelUpCheck + CHAR_HandleExp：经验按级累计、升级扣掉；每级 CHAR_PetLevelUp 与 AI_FIX_PETLEVELUP）。
// 每升一级主人得到 levelUpFame（和人物升级同一张表，从 2 级起每级都有），正式族人另外把同样的量加到家族的饲育（CHAR_PetLevelUp 的 CoolFish 饲育家族声望，FM_FIX_FMFEED）。
func (w *World) petGainExp(e *entity, p *Pet, exp int) int {
	return w.petGainExpFame(e, p, exp, true)
}

// petGainExpFame 同 petGainExp；rewardFame 为 false 时不给声望也不加家族饲育声望（经验之壶升级用，其余照原来逐级升级）。
func (w *World) petGainExpFame(e *entity, p *Pet, exp int, rewardFame bool) int {
	p.Exp += exp
	ups, feed := 0, 0
	for p.Level < petMaxLevel(p) {
		next := w.game.Battle.NextLevelExp(p.Level)
		if next < 0 || p.Exp < next {
			break
		}
		p.Exp -= next
		w.marefiaLevelUpLoss(e, p, p.Level) // 升级前的等级（CHAR_CheckPetDoLimitlevel 在 CHAR_PetLevelUp 之前）
		p.Level++
		w.petLevelUp(p)
		p.addVariableAI(battle.AIFixPetLevelUp)
		ups++
		feed += levelUpFame(p.Level)
	}
	if rewardFame && feed > 0 && e != nil {
		w.earnFame(e, feed)
		w.famFame(e, 0, feed)
	}
	return ups
}

// isMarefia：玛蕾菲雅（模板 718 一转用、401 二转用，_PET_LIMITLEVEL / _PET_2LIMITLEVEL）。
func isMarefia(p *Pet) bool {
	return p != nil && (p.TempNo == transPetRebel || p.TempNo == transPetRebl2)
}

// marefiaAllocMax 是玛蕾菲雅每项成长率（ALLOCPOINT 的体腕耐敏）的上限（ITEM_useOtherEditBase 的 maxnums、Pet_Check_Die 的 50）。
const marefiaAllocMax = 50

// marefiaLevelUpLoss 是 CHAR_CheckPetDoLimitlevel（char_data.c）：玛蕾菲雅升级前是 20 的倍数（20→21、40→41、60→61）时，
// 随机挑 3 次、每次一项扣 1（可以重复），最低 0。
//
// 原版另有「不是原主人带着升级，每级四项各扣 RAND(2,10)」一条；单机版用户定：交易给谁谁就是主人，
// 没有前主人、后主人的任何影响，所以不做（e 只为保留呼叫方式）。
func (w *World) marefiaLevelUpLoss(e *entity, p *Pet, level int) {
	if !isMarefia(p) {
		return
	}
	if level%20 == 0 {
		for j := 0; j < 3; j++ {
			k := w.rnd.IntN(4) // 0 体、1 腕、2 耐、3 敏
			p.Alloc[k] = max(0, p.Alloc[k]-1)
		}
	}
}

// marefiaDeathLoss 是 Pet_Check_Die（battle.c，只有模板 718）：玛蕾菲雅在战斗中倒下，
// 体扣 RAND(1,8)、腕耐敏各扣 RAND(1,4)，每项夹在 0..50；忠诚度修正（CHAR_MODAI）× 95%。原版不说话。
func (w *World) marefiaDeathLoss(p *Pet) {
	if p == nil || p.TempNo != transPetRebel {
		return
	}
	sub := [4]int{1 + w.rnd.IntN(8), 1 + w.rnd.IntN(4), 1 + w.rnd.IntN(4), 1 + w.rnd.IntN(4)}
	for i := range p.Alloc {
		p.Alloc[i] = clamp(p.Alloc[i]-sub[i], 0, marefiaAllocMax)
	}
	p.ModAI = int(float64(p.ModAI) - float64(p.ModAI)*5/100)
}

// petSay 是 CHAR_talkToCli(主人, 宠物, ...)：宠物对主人说的话（近距离频道，说话者是宠物）。
func (w *World) petSay(e *entity, p *Pet, text string) {
	if e == nil || e.client == nil {
		return
	}
	e.client.Send(&proto.ChatMsg{Channel: "near", From: p.displayName(), Text: text, Color: colorWhite})
}

// rankRand 是 CHAR_PetLevelUp 的 RankRandTbl：按档次决定成长倍率的范围（÷100）。
var rankRand = [6][2]int{{450, 500}, {470, 520}, {490, 540}, {510, 560}, {530, 580}, {550, 600}}

// petLevelUp 是 CHAR_PetLevelUp：ALLOCPOINT 的四项成长率各加上随机分配的 10 点，
// 乘上按档次随机的倍率（4.5..6.0），加到体腕耐敏上。
func (w *World) petLevelUp(p *Pet) {
	// 从 1 级升上来：记下它自己 1 级时的数（评级算成长率用，petgrade.go）。任务、转生送的 1 级宠 GetLevel 是 0，
	// 以前因此改用「这种宠物平均的 1 级三围」，等级低的时候评级会偏；现在凡是从 1 级养的都用自己的数
	if p.Level == 2 && p.Lv1 == nil {
		p.Lv1 = &[4]int{p.Vital, p.Str, p.Tgh, p.Dex}
	}
	// 升级前显示的评级档（调用方已经把等级加了 1，这里退回去算；petgrade.go 防跳动：换档要越过线再多一个缓冲）
	prevGrade := -1
	if !isMarefia(p) && p.Level >= 3 {
		p.Level--
		if g, ok := w.petGrade(p); ok {
			prevGrade = g
		}
		p.Level++
	}
	rank := p.Rank
	if rank < 0 || rank > 5 {
		rank = 0
	}
	var param [4]float64
	for i := 0; i < 10; i++ {
		param[w.rnd.IntN(4)]++
	}
	lo, hi := rankRand[rank][0], rankRand[rank][1]
	f := float64(lo+w.rnd.IntN(hi-lo+1)) * 0.01
	add := func(grow int, k int) int { return max(0, int(float64(grow)*f+param[k]*f)) }
	p.Vital += add(p.Alloc[0], 0)
	p.Str += add(p.Alloc[1], 1)
	p.Tgh += add(p.Alloc[2], 2)
	p.Dex += add(p.Alloc[3], 3)
	w.petGradeRemember(p, prevGrade)
}

// petFighter 把出战的宠物换成战斗数值，站在主人位置 +5。
func (w *World) petFighter(e *entity, idx, slot int) *battle.Fighter {
	p := e.pets.Pets[idx]
	d, attr := w.petDerive(p)
	if pct := w.pokedexBonusPct(e); pct > 0 {
		d.HP += d.HP * pct / 100
		d.Atk += d.Atk * pct / 100
		d.Def += d.Def * pct / 100
		d.Quick += d.Quick * pct / 100
	}
	// 四大庄园光环 + 庄园科技 + PK 荣誉称号（两者合计每项封顶 +10%，manorTitleBonus）
	tb := w.manorTitleBonus(e, w.getManorBonuses(e))
	if tb.atk > 0 {
		d.Atk += d.Atk * tb.atk / 100
	}
	if tb.def > 0 {
		d.Def += d.Def * tb.def / 100
	}
	if tb.quick > 0 {
		d.Quick += d.Quick * tb.quick / 100
	}
	if tb.hp > 0 {
		d.HP += d.HP * tb.hp / 100
	}
	attr = equipAttr(p.Attr, attr) // 宠物身上的道具加属性，同人物的官方算法
	f := &battle.Fighter{Slot: slot, Name: p.displayName(), Sprite: p.Sprite, Level: p.Level,
		HP: max(0, min(p.HP, d.HP)), MaxHP: d.HP, Atk: d.Atk, Def: d.Def, Quick: d.Quick, Attr: attr,
		Base: [4]float64{float64(p.Vital), float64(p.Str), float64(p.Tgh), float64(p.Dex)},
		Pet:  true, CharID: int(e.char.ID), Loyalty: w.petLoyalty(e, p), Rare: p.Rare, Weapon: -1}
	if p.Mag == nil {
		p.Mag = &battle.MagicSkill{}
	}
	f.Mag = p.Mag
	f.TempNo = p.TempNo // 鞭炮按宠物模板认
	for i := range p.Resist {
		f.Resist[i+1] = p.Resist[i]
	}
	for i, id := range p.Skills {
		if id >= 0 && i < petSkillMax {
			f.Skills[i] = w.game.Battle.Skills[id]
		}
	}
	return f
}

// petState 是宠物窗口显示的状态：battle 出战、standby 待命、rest 休息。
func (b *petBag) state(i int) string {
	switch {
	case i == b.Ride:
		return "ride"
	case i == b.Battle:
		return "battle"
	case b.Standby&(1<<i) != 0:
		return "standby"
	}
	return "rest"
}

// returnAwayPets：旧存档里还在外面的邮件宠物（宠物邮件已删；下线或重开时还没飞回来的）上线时收回，
// 带着的道具放回道具栏，满了放在脚边（要在 placeOnFloor 之后叫）。
func (w *World) returnAwayPets(e *entity) {
	for _, p := range e.pets.Pets {
		if p == nil || !p.Away {
			continue
		}
		p.Away = false
		if it := p.MailItem; it != nil {
			p.MailItem = nil
			if w.addItem(e.inv, it) < 0 {
				w.groundItem(e, it)
			}
			w.itemsChanged(e)
		}
		w.petsChanged(e)
		w.sysMsg(e, p.displayName()+" 回来了！", colorWhite)
	}
}

// groundItem 把道具放在 e 脚边（道具栏满了的时候）。
func (w *World) groundItem(e *entity, it *Item) {
	def := w.game.Items[it.ID]
	if def == nil {
		return
	}
	if x, y, ok := w.dropTile(e, true, "item", "gold"); ok {
		w.putGround(e.floor, x, y, "item", def.Name, def.Image, &ground{item: it, owner: e.char.ID})
	}
}

// petInfo 是原版 CHAR_makeStatusString 的 "K" 字串（宠物窗口的内容）。
func (w *World) petInfo(e *entity, i int) proto.PetInfo {
	p := e.pets.Pets[i]
	d, _ := w.petDerive(p)
	next := 0
	if w.game.Battle != nil {
		next = max(0, w.game.Battle.NextLevelExp(p.Level))
	}
	info := proto.PetInfo{Slot: i, Name: p.Name, FreeName: p.FreeName, Sprite: p.Sprite, Level: p.Level, Exp: p.Exp,
		NextExp: next, HP: max(0, min(p.HP, d.HP)), MaxHp: d.HP, Atk: d.Atk, Def: d.Def, Agi: d.Quick,
		Loyalty: w.petLoyalty(e, p), Attrs: p.Attr[:], Trans: p.Trans, MaxSkill: p.Slot, Skills: []proto.PetSkill{},
		State: e.pets.state(i), CanRename: (p.Owner == 0 || p.Owner == e.char.ID) && !p.Guard, Items: w.petItems(p), Guard: p.Guard,
		Ext: w.petExt(p), RideInfo: w.rideInfo(e, p),

		// 骑乘钮：这个角色骑得上这只宠物才出现（原客户端按自己的人物与骑宠对照表决定；四色老虎要同色、证书骑宠要学过）
		Rideable: w.mountSprite(e, p.Sprite) != 0}
	for k, id := range p.Skills {
		if s := w.game.Battle.Skills[id]; id >= 0 && s != nil {
			info.Skills = append(info.Skills, proto.PetSkill{Slot: k, ID: id, Name: s.Name, Memo: s.Comment, Field: s.Field, Target: s.Target, Func: s.Func, Option: s.Option})
		}
	}
	return info
}

func (w *World) sendPets(e *entity) {
	msg := &proto.Pets{Battle: e.pets.Battle, Ride: e.pets.Ride, Pets: []proto.PetInfo{}}
	for i, p := range e.pets.Pets {
		if p != nil {
			msg.Pets = append(msg.Pets, w.petInfo(e, i))
		}
	}
	e.client.Send(msg)
	w.refreshQuests(e) // 阶段指引看身上的宠物（抓到 / 交出任务宠），宠物栏变了指引跟着变
}

// petsChanged：宠物栏变了，序列化、通知并存档。
func (w *World) petsChanged(e *entity) {
	e.char.Pets = e.pets.String()
	w.sendPets(e)
	w.saveProgress(e)
}

// addPet 放进第一个空格，返回格位，满了回 -1；成功入包自动点亮宠物图鉴。
func (w *World) addPet(e *entity, p *Pet) int {
	i := e.pets.free()
	if i >= 0 {
		if p.Owner == 0 { // 原版 ENEMY_createPetFromEnemyIndex 等给宠物时都把 OWNERCDKEY 记成拿到的人（只用在改名锁）
			p.Owner = e.char.ID
		}
		e.pets.Pets[i] = p
		if !e.isClone {
			w.recordPokedex(e, p)
		}
	}
	return i
}

// PetState 是宠物窗口点状态（原客户端按 休息 → 待命 → 出战 → 休息 轮换）：
// 出战用 lssproto_KS（PET_SelectBattleEntryPet：倒下的不能出战，只能有一只），待命用 lssproto_SPET（最多 4 只）。
// 战斗中不能改。
func (w *World) PetState(charID, slot int, state string) {
	w.Do(func() {
		e := w.players[charID]
		if e == nil || e.fight != nil || slot < 0 || slot >= PetSlots || e.pets.Pets[slot] == nil || e.pets.Pets[slot].Away {
			return
		}
		b := e.pets
		bit := 1 << slot
		if slot == b.Ride {
			// 原客户端点骑着的宠物的状态钮：先下来（"R|P|-1"）再改成休息
			w.dismount(e)
			w.petsChanged(e)
			return
		}
		switch state {
		case "rest":
			b.Standby &^= bit
			if b.Battle == slot {
				b.Battle = -1
			}
		case "standby":
			n := 0
			for i := 0; i < PetSlots; i++ {
				if b.Standby&(1<<i) != 0 && i != slot {
					n++
				}
			}
			if n >= maxStandby {
				break
			}
			b.Standby |= bit
			if b.Battle == slot {
				b.Battle = -1
			}
		case "battle":
			if b.Pets[slot].HP <= 0 {
				break
			}
			b.Battle = slot
			b.Standby &^= bit
		}
		w.petsChanged(e)
	})
}

// PetRename 是 lssproto_KN_recv + CHAR_inputUserPetName：只有捕获它的人能改名，最多 16 个字节；空字串回到原名。
func (w *World) PetRename(charID, slot int, name string) {
	w.Do(func() {
		e := w.players[charID]
		if e == nil || slot < 0 || slot >= PetSlots || e.pets.Pets[slot] == nil {
			return
		}
		p := e.pets.Pets[slot]
		if p.Owner != 0 && p.Owner != e.char.ID {
			w.sysMsg(e, "无法为宠物命名。", colorYellow)
			return
		}
		if p.Guard {
			w.sysMsg(e, "家族守护兽无法修改名字！", colorYellow)
			return
		}
		name = strings.TrimSpace(name)
		if gbkLen(name) > petNameMax || strings.ContainsAny(name, "|\\") {
			return
		}
		p.FreeName = name
		w.petsChanged(e)
	})
}

// PetDrop 是 lssproto_DP（丢出宠物）：放到地上（dropPet），30 秒内丢的人可以捡回来，之后就消失。
func (w *World) PetDrop(charID, slot int) {
	w.Do(func() {
		e := w.players[charID]
		if e == nil || e.busy() || slot < 0 || slot >= PetSlots || e.pets.Pets[slot] == nil || e.pets.Pets[slot].Away {
			return
		}
		if e.pets.Pets[slot].Guard {
			w.sysMsg(e, "家族守护兽无法丢出！", colorYellow)
			return
		}
		w.dropPet(e, slot) // 放到地上（ground.go）
	})
}

// petsHurt 是 NPC_PetHealerCheck：有宠物的 HP 不满。
func (w *World) petsHurt(e *entity) bool {
	for _, p := range e.pets.Pets {
		if p != nil && p.HP != w.petMaxHP(p) {
			return true
		}
	}
	return false
}

// healPets 是 NPC_WindowHealerAllHeal 里宠物的部分：全部回复到最大 HP。
func (w *World) healPets(e *entity) {
	if w.fillPetsHP(e) {
		w.petsChanged(e)
	}
}

// fillPetsHP 让宠物栏所有宠物的 HP 回满（不送封包）；回传有没有宠物变了。
func (w *World) fillPetsHP(e *entity) (changed bool) {
	for _, p := range e.pets.Pets {
		if p != nil && p.HP != w.petMaxHP(p) {
			p.HP, changed = w.petMaxHP(p), true
		}
	}
	return changed
}

// fullHeal 让 e 的人物 HP、MP 与宠物栏所有宠物的 HP 回满（不送封包、不存档）；回传宠物有没有变。
// 「全员回满」都走这里：渔村护士 /ps_nurseheal、PK 裁判（fullHealPartyWithClones）、分身战后、家族护士（healAll）。
func (w *World) fullHeal(e *entity) bool {
	e.char.HP, e.char.MP = w.maxHPMP(e)
	return w.fillPetsHP(e)
}

// parseMagic 读 characters.magic（空字串为都是 0）。
func parseMagic(s string) *battle.MagicSkill {
	m := &battle.MagicSkill{}
	if s != "" {
		_ = json.Unmarshal([]byte(s), m)
	}
	return m
}

func magicString(m *battle.MagicSkill) string {
	if m == nil || *m == (battle.MagicSkill{}) {
		return ""
	}
	out, _ := json.Marshal(m)
	return string(out)
}
