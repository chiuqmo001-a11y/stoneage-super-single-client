//go:build bountysim

package world

// 悬赏讨伐强度模拟器（2026-11-28 调查用，只在 -tags bountysim 时编译，不影响平常的 go test ./...）。
//
// 做法：用真正的世界与战斗引擎（startBattleWith / resolveTurn / 陪打队友 AI），不开客户端、不开沙盒：
//   - 造一个「参照人物」：纪元、转生次数、等级、总点数、配点、装备整套加成、出战宠、骑宠、陪打队友人数；
//   - 敌人用 bountyFightersK（正式的讨伐）、simTowerBountyFighters（旧版讨伐）或自定义的 simBoss（阵容、等级、倍率、是否不逃跑）；
//   - 本体每回合普攻集火（敌方前排从上到下），宠物用最好的攻击技，陪打队友照他们自己的 AI（奶妈补血等）；
//   - 每组打 N 场，记录胜率、胜场的平均回合数、胜场结束时我方（人 + 宠）剩余血量比例、平均倒地人数。
//
// 运行：go test -tags bountysim -run 'TestBountySim(Matrix|Options)' -v -timeout 3600s ./internal/world
// 环境变量：BSIM_N（每组场数，默认 200）、BSIM_ONLY（只跑名字含这个字串的组）。
// 其他调查用的 dump 测试在 bounty_sim_dump*_test.go、bounty_sim_refs_test.go。

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/store"
)

// ---------------- 参照人物 ----------------

// simGear 是一整套装备的合计加成（估算值，来源见调查报告「装备假设」）：武器给攻与敏，铠与兜平分防，铠给血与回复咒术。
type simGear struct {
	Name             string
	Atk, Def, Qk, HP int
	HealFrom         int // 铠带哪件真实装备的回复咒术（0 = 没有）
}

const (
	simHealWeak = 1109 // 提欧Lv1服：恩惠 Lv1，回 50、MP20
	simHealLv5  = 1292 // 真．灵力铠：恩惠 Lv5，回 500、MP30
)

var (
	simGearNone = simGear{"无装备", 0, 0, 0, 0, 0}
	simGear1    = simGear{"装备1", 60, 105, -20, 45, simHealWeak}
	simGear2    = simGear{"装备2", 100, 160, 0, 0, simHealLv5}
	simGear3    = simGear{"装备3", 150, 240, -10, 100, simHealLv5}
	simGear4    = simGear{"装备4", 200, 330, 0, 150, simHealLv5}
)

type simPlayer struct {
	Name     string
	Era      int
	Trans    int
	Level    int
	Points   int    // 总点数（体腕耐敏之和）
	Weights  [4]int // 配点比例：体腕耐敏
	Gear     simGear
	PetEid   int
	PetLv    int
	PetHigh  bool // 成长上等（createAuthenticPet high）
	RideLv   int  // 0 不骑
	Clones   int  // 陪打队友人数（0 或 4）
	NoHealer bool // 陪打队友全是输出（默认 3 输出 + 1 奶妈）
}

// simPoints 是「普通玩家」转到第 k 转、升到 L 级的总点数估算：创角 20 点 + 每级 3 点 + 每转净增约 30 点（龙王点与满任务另算，
// 只用于「练满」的 625）。
func simPoints(trans, level int) int { return 20 + 3*(level-1) + 30*trans }

var simItemSeq = 990000

// simGearItem 注册一件合成装备（照抄一件真实装备的定义，只改加成与咒术），回传定义。
func simGearItem(w *World, base int, atk, def, qk, hp, magicFrom int) *data.ItemDef {
	src := w.game.Items[base]
	d := *src
	simItemSeq++
	d.ID = simItemSeq
	d.Name = fmt.Sprintf("%s(模拟)", src.Name)
	d.Mods = [data.ModCount][2]int{}
	d.Mods[data.ModAtk] = [2]int{atk, atk}
	d.Mods[data.ModDef] = [2]int{def, def}
	d.Mods[data.ModQuick] = [2]int{qk, qk}
	d.Mods[data.ModHP] = [2]int{hp, hp}
	d.Argument, d.MagicID, d.MagicMP = "", -1, 0
	if magicFrom > 0 {
		m := w.game.Items[magicFrom]
		d.MagicID, d.MagicMP = m.MagicID, m.MagicMP
	}
	d.NeedStr, d.NeedDex, d.NeedTrans, d.NeedProfession, d.Level = 0, 0, 0, 0, 1
	d.Resist = [6][2]int{}
	d.AttachFunc, d.DetachFunc, d.UseFunc = "", "", ""
	w.game.Items[d.ID] = &d
	return &d
}

// simBestPet 从该纪元陪打队友宠物池里挑一只在 lv 级时最强的（攻×1.5 + 防 + 血×0.2 + 敏×0.5），当参照人物的战宠。
func (w *World) simBestPet(era, lv int, high bool) (int, string) {
	best, bestScore, name := 0, -1.0, ""
	for _, eid := range cloneMatePetPool(era) {
		p := w.createAuthenticPet(eid, 1, high)
		if p == nil {
			continue
		}
		for p.Level < lv {
			p.Level++
			w.petLevelUp(p)
		}
		d, _ := w.petDerive(p)
		sc := float64(d.Atk)*1.5 + float64(d.Def) + float64(d.HP)*0.2 + float64(d.Quick)*0.5
		if sc > bestScore {
			best, bestScore, name = eid, sc, p.displayName()
		}
	}
	return best, name
}

type simHero struct {
	id                int
	snapChar          store.Character
	snapInv, snapPets string
	petName           string
}

func (w *World) simBuildHero(t *testing.T, p simPlayer) *simHero {
	t.Helper()
	simSeq++
	name := fmt.Sprintf("bs%d", simSeq)
	acc, err := w.db.CreateAccount(context.Background(), name, "pw", "")
	if err != nil {
		t.Fatal(err)
	}
	al := cloneAllocate(p.Points, p.Weights)
	c, err := w.db.CreateCharacter(context.Background(), store.Character{AccountID: acc.ID, Name: name, Sprite: 100000, Level: p.Level, Trans: p.Trans,
		Floor: 1000, X: 47, Y: 82, Vital: al[0], Str: al[1], Tgh: al[2], Dex: al[3], Earth: 10, Charm: 60})
	if err != nil {
		t.Fatal(err)
	}
	w.Enter(c, &fakeClient{})
	id := int(c.ID)
	h := &simHero{id: id}
	w.Do(func() {
		e := w.players[id]
		w.setEra(e, p.Era)
		wp := simGearItem(w, 20850, p.Gear.Atk, 0, p.Gear.Qk, 0, 0)
		ar := simGearItem(w, 20853, 0, p.Gear.Def*6/10, 0, p.Gear.HP, p.Gear.HealFrom)
		hm := simGearItem(w, 20852, 0, p.Gear.Def-p.Gear.Def*6/10, 0, 0, 0)
		for _, d := range []*data.ItemDef{wp, ar, hm} {
			e.inv[data.EquipSlot(d.Type)] = w.newItem(d)
		}
		e.char.Items = e.inv.String()
		pt := w.createAuthenticPet(p.PetEid, e.char.ID, p.PetHigh)
		for pt.Level < p.PetLv {
			pt.Level++
			w.petLevelUp(pt)
		}
		pt.HP = w.petMaxHP(pt)
		h.petName = pt.displayName()
		e.pets.Battle = w.addPet(e, pt)
		if p.RideLv > 0 {
			tiger, _, _, _ := w.starterMatchingTigerAndRenlong(e.char.Sprite)
			r := w.createAuthenticPet(tiger, e.char.ID, true)
			for r.Level < p.RideLv {
				r.Level++
				w.petLevelUp(r)
			}
			r.HP, r.VariableAI = w.petMaxHP(r), battle.MaxVariableAI
			e.pets.Ride = w.addPet(e, r)
		}
		w.updateSprite(e)
		e.char.MP = 100
		e.char.HP = -1
		if p.Clones > 0 {
			w.cloneAdd(e, p.Clones)
			if p.NoHealer {
				w.cloneSetRole(e, "all", "dps")
			} else {
				w.cloneApplyPreset(e, "grind")
			}
			e.cloneFocus = true
		}
		h.snapChar, h.snapInv, h.snapPets = e.char, e.inv.String(), e.pets.String()
	})
	return h
}

var simSeq int

// ---------------- 敌人 ----------------

// simBoss 自定义的头目阵容。ProdK > 0 时直接用正式的讨伐建法（psbounty.go 的 bountyFightersK，ProdEra 纪元、系数 ProdK），其余字段忽略；
// Floor > 0 且没有 EIDs 时用旧版讨伐（simTowerBountyFighters，可再叠 NoEscape），其余字段忽略。
type simBoss struct {
	Name     string
	ProdEra  int
	ProdK    float64
	Floor    int
	EIDs     []int
	Lv       int
	HPMul    float64
	AtkMul   float64
	DefMul   float64
	QkMul    float64
	NoEscape bool // 把行动方针里的逃跑权重改成 0
	NoMagic  bool // 照塔 20 层以上与晋级战：把「魔法」技能换成经典物理技能
	EraCap   int  // 照晋级战 era.go 的封顶公式（0 = 不封顶）：血 1000+era×260、攻 120+era×28…（护卫 70/82/85/90%）
	NPCFloor int  // 用某个战斗 NPC（NPCEnemy）的整支阵容：所在楼层与名字（原版数值，等级照 LvMin..LvMax 随机），再叠倍率
	NPCName  string
}

// simNPCArg 找楼层 floor 上名字为 name 的战斗 NPC 的参数。
func (w *World) simNPCArg(floor int, name string) string {
	for _, n := range w.floors[floor] {
		if n.npc != nil && n.npc.Function == "NPCEnemy" && n.name == name {
			return n.npc.Arg
		}
	}
	return ""
}

var simEscRe = regexp.MustCompile(`es:\d+`)

func (w *World) simBossFighters(b simBoss) []*battle.Fighter {
	if b.ProdK > 0 {
		_, _, fs := w.bountyFightersK(b.ProdEra, b.ProdK)
		return fs
	}
	if b.NPCFloor > 0 {
		fs := w.npcEnemies(w.simNPCArg(b.NPCFloor, b.NPCName))
		for _, f := range fs {
			if f.Seed != nil {
				f.Seed.Capture = false
			}
			mul := func(v int, m float64) int {
				if m <= 0 {
					return v
				}
				return int(float64(v) * m)
			}
			f.MaxHP = mul(f.MaxHP, b.HPMul)
			f.HP = f.MaxHP
			f.Atk, f.Def, f.Quick = mul(f.Atk, b.AtkMul), mul(f.Def, b.DefMul), mul(f.Quick, b.QkMul)
			if b.NoEscape {
				f.Tactics = simEscRe.ReplaceAllString(f.Tactics, "es:0")
			}
		}
		return fs
	}
	if b.Floor > 0 && len(b.EIDs) == 0 {
		_, _, fs := w.simTowerBountyFighters(b.Floor)
		if b.NoEscape {
			for _, f := range fs {
				f.Tactics = simEscRe.ReplaceAllString(f.Tactics, "es:0")
			}
		}
		return fs
	}
	var out []*battle.Fighter
	for i, eid := range b.EIDs {
		en := w.game.Battle.Enemies[eid]
		if en == nil {
			continue
		}
		tmp := w.game.Battle.Temps[en.TempNo]
		if tmp == nil {
			continue
		}
		spec := battle.EnemySpec{Enemy: en, Temp: tmp, Level: b.Lv, DropRate: w.Rules.DropRate}
		f := battle.NewEnemy(spec, battle.EnemySlot(i), w.game.Battle.Skills, w.rnd)
		if f.Seed != nil {
			f.Seed.Capture = false
		}
		if b.EraCap > 0 {
			era := b.EraCap
			hpCap, atkCap, defCap, qkCap := 1000+era*260, 120+era*28, 80+era*18, 80+era*20
			if i > 0 {
				hpCap, atkCap, defCap, qkCap = hpCap*70/100, atkCap*82/100, defCap*85/100, qkCap*90/100
			}
			f.MaxHP, f.HP = min(f.MaxHP, hpCap), min(f.HP, hpCap)
			f.Atk, f.Def, f.Quick = min(f.Atk, atkCap), min(f.Def, defCap), min(f.Quick, qkCap)
		}
		mul := func(v int, m float64) int {
			if m <= 0 {
				return v
			}
			return int(float64(v) * m)
		}
		f.MaxHP = mul(f.MaxHP, b.HPMul)
		f.HP = f.MaxHP
		f.Atk, f.Def, f.Quick = mul(f.Atk, b.AtkMul), mul(f.Def, b.DefMul), mul(f.Quick, b.QkMul)
		if b.NoMagic {
			fallback := []int{40, 11, 51, 80, 150}
			for k, sk := range f.Skills {
				if sk != nil && strings.Contains(sk.Func, "Magic") {
					f.Skills[k] = w.game.Battle.Skills[fallback[k%len(fallback)]]
				}
			}
		}
		if b.NoEscape {
			f.Tactics = simEscRe.ReplaceAllString(f.Tactics, "es:0")
		}
		out = append(out, f)
	}
	return out
}

// ---------------- 战斗 ----------------

type simResult struct {
	N, Wins                          int
	Turns                            float64 // 胜场回合数合计
	HPLeft                           float64 // 胜场剩余血量比例合计
	KO                               float64 // 所有场次倒地人数合计（人物，不含宠物）
	Timeouts                         int
	Escaped                          float64 // 所有场次逃跑离场的敌人数合计
	HeroAtk, HeroDef, HeroHP, HeroQk int
	PetAtk, PetDef, PetHP, PetQk     int
}

func (r simResult) WinPct() float64 { return float64(r.Wins) * 100 / float64(max(1, r.N)) }

func (r simResult) String() string {
	wins := float64(max(1, r.Wins))
	return fmt.Sprintf("胜率%5.1f%% 回合%5.1f 剩血%3.0f%% 倒地%.2f 超时%d 敌逃%.2f", r.WinPct(), r.Turns/wins, r.HPLeft/wins*100, r.KO/float64(max(1, r.N)), r.Timeouts, r.Escaped/float64(max(1, r.N)))
}

const simTurnLimit = 40

// simFight 打一场：回传（是否赢、回合数、剩余血量比例、倒地人数、敌方逃跑数）。必须在世界协程里调用。
func (w *World) simFight(h *simHero, e *entity, enemies []*battle.Fighter) (win bool, turns int, hpLeft float64, ko, escaped int, timeout bool) {
	// 每场开打前把人物、背包、宠物还原成刚造好的样子（战败的损耗、经验、掉落都不累积）
	e.char = h.snapChar
	e.inv = parseInventory(h.snapInv)
	e.pets = parsePets(h.snapPets)
	w.fullHealPartyWithClones(e)
	w.simResetParty(e) // 魔抗经验等跨场累加的状态也还原（2026-12-02 审查：不还原的话参照队伍连打胜率一路爬升）
	e.char.Exp = -1 << 40
	for _, pt := range e.pets.Pets {
		if pt != nil {
			pt.Exp = -1 << 40
			pt.VariableAI = battle.MaxVariableAI
		}
	}
	result := ""
	w.startBattleWith(e, enemies, nil, func(res string, members []*entity) { result = res })
	if e.fight == nil {
		return false, 0, 0, 0, 0, false
	}
	room := e.fight.room
	visual := []int{19, 17, 15, 16, 18, 14, 12, 10, 11, 13}
	for e.fight != nil && turns < simTurnLimit {
		focus := -1
		for _, s := range visual {
			if f := room.b.F[s]; f != nil && f.Alive() {
				focus = s
				break
			}
		}
		if focus < 0 {
			break
		}
		ft := e.fight
		if room.b.F[ft.slot].Alive() {
			ft.cmd = &battle.Command{Kind: battle.Attack, Target: focus}
			w.syncCloneFocusTarget(room, e, *ft.cmd)
		}
		if pf := room.b.F[ft.slot+5]; ft.pet >= 0 && pf != nil && pf.Alive() {
			ft.petCmd = &battle.Command{Kind: battle.Attack, Target: focus, Skill: pickBestAttackSkill(pf, true)}
		}
		w.resolveTurn(room)
		turns++
	}
	if room.timer != nil {
		room.timer.Stop()
	}
	timeout = e.fight != nil
	if e.fight != nil {
		w.abandonBattle(e)
	}
	var hp, mx float64
	for slot := 0; slot < battle.SideOffset; slot++ {
		if f := room.b.F[slot]; f != nil && (f.Player || f.Pet) {
			mx += float64(f.MaxHP)
			hp += float64(max(0, f.HP))
			if f.Player && !f.Alive() {
				ko++
			}
		}
	}
	for slot := battle.SideOffset; slot < battle.SideOffset*2; slot++ {
		if f := room.b.F[slot]; f != nil && f.Escaped {
			escaped++
		}
	}
	if mx > 0 {
		hpLeft = hp / mx
	}
	win = !timeout && result == "win"
	return
}

// simRun 对一个人物打 N 场同一个头目。
func (w *World) simRun(h *simHero, boss simBoss, n int) simResult {
	var r simResult
	w.Do(func() {
		e := w.players[h.id]
		w.Rules.EnemyGuardRate = 0.5 // 与本机 config.local.yaml 一致（敌人防御机率减半）
		e.char = h.snapChar
		e.inv = parseInventory(h.snapInv)
		e.pets = parsePets(h.snapPets)
		s := w.stats(e)
		r.HeroAtk, r.HeroDef, r.HeroHP, r.HeroQk = s.Atk, s.Def, s.MaxHP, s.Quick
		if b := e.pets.Battle; b >= 0 && e.pets.Pets[b] != nil {
			d, _ := w.petDerive(e.pets.Pets[b])
			r.PetAtk, r.PetDef, r.PetHP, r.PetQk = d.Atk, d.Def, d.HP, d.Quick
		}
		for i := 0; i < n; i++ {
			win, turns, hpLeft, ko, esc, to := w.simFight(h, e, w.simBossFighters(boss))
			r.N++
			r.KO += float64(ko)
			r.Escaped += float64(esc)
			if to {
				r.Timeouts++
			}
			if win {
				r.Wins++
				r.Turns += float64(turns)
				r.HPLeft += hpLeft
			}
		}
	})
	return r
}

func simN() int {
	if s := os.Getenv("BSIM_N"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			return n
		}
	}
	return 200
}

// ---------------- 参照队伍 ----------------

type simTeam struct {
	Name   string
	Player simPlayer
}

// simEntryTeams 各纪元「刚晋级」的普通玩家：等级与转生次数取上一代的晋级门槛（eraDefs 的 NeedLv / NeedTrans；2.5 与 3.0-4.0 取当时常见的等级）。
var simEntryTable = []struct {
	Era, Trans, Level int
	Gear              simGear
}{
	{Era25, 0, 70, simGear1},
	{Era40, 0, 85, simGear2},
	{Era50, 1, 90, simGear2},
	{Era60, 1, 100, simGear3},
	{Era70, 2, 110, simGear3},
	{Era80, 3, 120, simGear3},
	{EraCleared, 4, 130, simGear4},
}

func (w *World) simEntryPlayer(era int, clones int) (simPlayer, string) {
	for _, r := range simEntryTable {
		if r.Era != era {
			continue
		}
		petLv := r.Level - 5
		eid, pn := w.simBestPet(era, petLv, true)
		return simPlayer{Name: fmt.Sprintf("新晋级%s", eraVer(era)), Era: era, Trans: r.Trans, Level: r.Level, Points: simPoints(r.Trans, r.Level),
			Weights: [4]int{30, 40, 10, 20}, Gear: r.Gear, PetEid: eid, PetLv: petLv, PetHigh: true, RideLv: r.Level, Clones: clones}, pn
	}
	panic("没有这个纪元")
}

// simMaxedPlayer 练满的 5 转 140：用户定的满点 625（178 + 417 + 30），Lv140 上等宠、骑 Lv140 老虎；gear 决定装备档。
func (w *World) simMaxedPlayer(gear simGear, clones int) (simPlayer, string) {
	eid, pn := w.simBestPet(EraCleared, 140, true)
	return simPlayer{Name: "练满5转140", Era: EraCleared, Trans: 5, Level: 140, Points: 625, Weights: [4]int{30, 40, 10, 20}, Gear: gear,
		PetEid: eid, PetLv: 140, PetHigh: true, RideLv: 140, Clones: clones}, pn
}

// simOldBountyFloors 调查时「旧版讨伐」（试炼之塔现成阵容）的层数表：纪元 → {每日, 每周}。正式的讨伐已改成 psbounty.go 的 bountyFightK，
// 这张表与下面的 simTowerBountyFighters 只留给「旧版 vs 新版」的对照。
var simOldBountyFloors = map[int][2]int{
	Era25: {5, 10}, Era40: {15, 20}, Era50: {20, 25}, Era60: {20, 25}, Era70: {25, 30}, Era80: {25, 30}, EraCleared: {25, 30},
}

// simEraFloors 各纪元旧版讨伐的（每日层, 每周层）。
func simEraFloors(era int) [2]int { return simOldBountyFloors[era] }

// simTowerBountyFighters 旧版讨伐头目（调查时 psbounty.go 的 bountyFighters 原样搬来）：照试炼之塔 startTowerFloor 用 towerStageInfo 的阵容生成，
// 20 层以上温和封顶、换掉魔法技能。
func (w *World) simTowerBountyFighters(fl int) (title string, lv int, fs []*battle.Fighter) {
	title, lv, eids, _ := towerStageInfo(fl)
	for i, eid := range eids {
		en := w.game.Battle.Enemies[eid]
		if en == nil {
			continue
		}
		tmp := w.game.Battle.Temps[en.TempNo]
		if tmp == nil {
			continue
		}
		spec := battle.EnemySpec{Enemy: en, Temp: tmp, Level: lv, DropRate: w.Rules.DropRate}
		f := battle.NewEnemy(spec, battle.EnemySlot(i), w.game.Battle.Skills, w.rnd)
		if f.Seed != nil {
			f.Seed.Capture = false
		}
		if fl >= 20 {
			hpCap, atkCap, defCap := 1200+fl*70, 160+fl*6, 110+fl*4
			if f.MaxHP > hpCap {
				f.MaxHP, f.HP = hpCap, hpCap
			}
			if f.Atk > atkCap {
				f.Atk = atkCap
			}
			if f.Def > defCap {
				f.Def = defCap
			}
			fallback := []int{40, 11, 51, 80, 150}
			for k, sk := range f.Skills {
				if sk != nil && strings.Contains(sk.Func, "Magic") {
					f.Skills[k] = w.game.Battle.Skills[fallback[k%len(fallback)]]
				}
			}
		}
		fs = append(fs, f)
	}
	return title, lv, fs
}

// ---------------- 测试 ----------------

func simSetup(t *testing.T) *World {
	w, _, _ := setup(t)
	w.PrivateServer = true
	return w
}

func simShouldRun(name string) bool {
	if s := os.Getenv("BSIM_ONLY"); s != "" {
		return strings.Contains(name, s)
	}
	return true
}

// simOutput 把结果同时写日志与档案（scratchpad）。
type simOutput struct {
	t  *testing.T
	sb strings.Builder
}

func (o *simOutput) line(format string, a ...any) {
	s := fmt.Sprintf(format, a...)
	o.t.Log(s)
	o.sb.WriteString(s + "\n")
}

func (o *simOutput) save(name string) {
	_ = os.WriteFile(bountySimOut+name, []byte(o.sb.String()), 0o644)
}

// TestBountySimSmoke：先打几场确认模拟器能跑、数字合理。
func TestBountySimSmoke(t *testing.T) {
	w := simSetup(t)
	pl, pn := w.simEntryPlayer(Era40, 0)
	pl.Level, pl.Points = 90, simPoints(1, 90)
	pl.Trans = 1
	h := w.simBuildHero(t, pl)
	t.Logf("宠物 %s", pn)
	for _, fl := range []int{5, 10, 15} {
		r := w.simRun(h, simBoss{Floor: fl}, 20)
		t.Logf("层%d：%s  人物 攻%d 防%d 血%d 敏%d / 宠 攻%d 防%d 血%d 敏%d", fl, r, r.HeroAtk, r.HeroDef, r.HeroHP, r.HeroQk, r.PetAtk, r.PetDef, r.PetHP, r.PetQk)
	}
}

// TestBountySimMatrix：现用讨伐 × 各参照队伍。
func TestBountySimMatrix(t *testing.T) {
	w := simSetup(t)
	n := simN()
	o := &simOutput{t: t}
	o.line("# 现用讨伐 × 参照队伍（每组 %d 场）", n)
	run := func(team string, pl simPlayer, pn string, bosses []simBoss) {
		if !simShouldRun(team) {
			return
		}
		h := w.simBuildHero(t, pl)
		first := true
		for _, b := range bosses {
			r := w.simRun(h, b, n)
			if first {
				o.line("## %s｜%d转Lv%d 点%d %s｜宠 %s Lv%d｜人 攻%d 防%d 血%d 敏%d｜宠 攻%d 防%d 血%d 敏%d｜陪打 %d", team, pl.Trans, pl.Level, pl.Points, pl.Gear.Name, pn, pl.PetLv, r.HeroAtk, r.HeroDef, r.HeroHP, r.HeroQk, r.PetAtk, r.PetDef, r.PetHP, r.PetQk, pl.Clones)
				first = false
			}
			o.line("   %-22s %s", b.Name, r)
		}
	}
	// 1. 各纪元新晋级的普通玩家，打自己纪元的每日、每周头目
	for _, row := range simEntryTable {
		fl := simEraFloors(row.Era)
		bosses := []simBoss{{Name: fmt.Sprintf("每日(层%d)", fl[0]), Floor: fl[0]}, {Name: fmt.Sprintf("每周(层%d)", fl[1]), Floor: fl[1]}}
		for _, cl := range []int{0, 4} {
			pl, pn := w.simEntryPlayer(row.Era, cl)
			run(fmt.Sprintf("%s·%s", pl.Name, map[int]string{0: "单人", 4: "满编"}[cl]), pl, pn, bosses)
		}
	}
	// 2. 练满的 5 转 140，打全部六层
	var all []simBoss
	for _, fl := range []int{5, 10, 15, 20, 25, 30} {
		all = append(all, simBoss{Name: fmt.Sprintf("层%d", fl), Floor: fl})
	}
	for _, g := range []simGear{simGear4, simGear2, simGearNone} {
		for _, cl := range []int{0, 4} {
			pl, pn := w.simMaxedPlayer(g, cl)
			if g.Name == "无装备" {
				pl.Name = "练满5转140无装备"
			}
			run(fmt.Sprintf("%s·%s·%s", pl.Name, g.Name, map[int]string{0: "单人", 4: "满编"}[cl]), pl, pn, all)
		}
	}
	o.save("matrix_current.txt")
}
