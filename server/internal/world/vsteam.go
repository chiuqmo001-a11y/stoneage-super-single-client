package world

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/store"
)

// 真人式对手队伍（2026-12-02，reports/制作要求_真人式对手与手动指挥_2026-12-01.md 第 3 节「工作包 A」）。
//
// startBattleVsTeam(e, team, onEnd)：e 的队伍站 0 边，team 描述的 1–5 名对手站 1 边（人物 10..14，宠物 15..19）。
// 对手是真的 entity（isClone + vsFoe，和陪打队友同一种东西）：自己的装备（精灵从装备来）、战宠、备用宠、骑宠、气；
// 出招用的是同一套 fillCloneCommands（cloneai.go，按成员站的边算「我方」与「敌方」），没有另写一份 AI。
// 队伍定义里的「脑子」（vsBrain，零值 = 全关 = 上面这套老办法一步不变）可以按项打开宠物技能打分、主动换宠、守镜光、属性精灵、属性反转
// （vsbrain.go、vsbrain_act.go）；每个成员还可以给战宠与备用宠指定技能栏（vsMemberDef.PetSkills / SpareSkills，校验见 vsCheckSkills）。
// 对手只活在这一场战斗里：不上地图、不进队伍、不进 w.players、不存档；id 从 foeIDBase 起（和陪打的 cloneIDBase 隔开）。
// 经验、掉落、石币一律没有：奖励由调用方在 onEnd 里发。打完（赢、输、逃、超时、本体掉线）对手实体都会清掉（fight = nil、不留在任何表里）。
//
// 这场战斗不用 room.pvp（那是决斗：DP、捐献、不能复活人物），而是 room.vsTeam。所有 pvp / PvP 分支各自怎么走：
//
//	world/rescue.go BattleHelp、JoinBattle   决斗不能求救、不能加入        → 同决斗：vsTeam 关掉（观战 watch.go 也关）
//	world/fight.go sendBattleStart          BattleStart.Pvp 给客户端         → 送 true（客户端：不走快速战斗、不显示求救、自动战斗不逃跑、结算不计打怪经验；协议不改）
//	world/watch.go startWatch               观战者的 BattleStart.Pvp       → 不会走到（vsTeam 不能观战）；字段同上
//	world/fight.go resolveTurn duelDeaths   DP 增减                        → 不走（不动 DP）
//	world/fight.go resolveTurn duelEscape   逃跑扣 DP                      → 不走
//	world/fight.go endMember（pvp）          ① 没有经验 / 掉落 / 倒下的魅力惩罚 → 照对打：没有（奖励归调用方）
//	                                        ② duelResult（DP、决斗开关、冷却）、warLose → 不走
//	world/fight.go abandonBattle            决斗中下线算逃跑扣 DP           → 不走；改成对手一起退场，onEnd 调 "abort"
//	world/petfight.go afterTurn ×2          宠物 / 自己被击飞的忠诚、魅力惩罚 → 照对打：没有（battleRoom.noPenalty）
//	world/petfight.go settlePet、settleRecalled、afterTurn 的 Leave   宠物倒下 / 主人倒下的忠诚惩罚、petDeathLoss、宠物自己离场的魅力惩罚 → 照对打：没有；
//	                                        玛蕾菲雅倒下扣成长（marefiaDeathLoss，原版决斗也扣）→ 对手队伍里也不扣（调用方没有奖励给她）
//	battle/magic.go 回复 / 异常的敌我检查    PvP 时不检查                    → 照打怪（b.PvP = false）：AI 本来就分边，没有影响
//	battle/magic.go 复活                     PvP 不能复活玩家                → 照打怪：能复活人物（奶妈要能复活）
//	battle/skill2.go、battle.go 爆裂攻击     PvP 才生效                      → 照打怪：当普通攻击
//	battle/battle.go escapeCheck            PvP 逃跑一定成功                → 照打怪：按运气与等级差；另在世界层 room.noEscape 为真时挡成防御（调用方定，默认不能逃）
//	捐献（wireStealMoney）                   决斗拿对方石币                   → 不接（b.GoldFull 恒真，机率为 0）；偷窃道具 / 石币（PETSKILL_Steal）也不生效
//	b.CanCapture、b.NoAbduct                不能捕捉、带不走人              → 同对打（也同 NPC 战斗）
//
// 照打怪的：有 onEnd；本体的装备磨损照常；允许自动战斗；不判偷袭。
//
// onEnd(result, members) 恰好调一次（room.ended 守着），result 有四种，members 只含我方（队长在前，对手不在里面）：
//
//	"win"    我方赢（对手全倒，或对手的人物全倒）
//	"lose"   我方输（我方人物全倒；本体被击飞也算输，队友一起清场）
//	"escape" 本体逃跑成功（要调用方开了 CanEscape），队友跟着走
//	"abort"  中断，这场不算数：本体掉线、回合总时限到被请出战斗（BattleTimeLimit）、别的任何让我方真人离场却没分出胜负的情况。
//	         调用方应当像「没打过」一样处理（还原开战前扣的东西、清掉「挑战中」之类的旗标），不要当成输或赢发奖惩
//
// 无论哪种结局，对手实体都已清干净（fight = nil，没有任何表留着它们），计时器已停。

// foeIDBase 是对手实体的 id 起点（陪打队友从 cloneIDBase = 900_000_000 起；两段隔开，各自不会撞）。
const foeIDBase = 920_000_000

const (
	vsStrengthMin = 0.5 // 强度系数的范围
	vsStrengthMax = 1.2
	vsMaxMembers  = 5

	vsGradeAny    = 0 // 默认不限（沿用旧 0 转随机）
	vsGradeNormal = 1 // 普通（服务器真实成长 20%–55% 分位）
	vsGradeUpper  = 2 // 上等（服务器真实成长 55%–85% 分位）
	vsGradeTop    = 3 // 极品（服务器真实成长 85%–97% 分位，绝不超极品作弊）

	vsGearDefault = 0 // 默认档案装（+0，保留零值旧行为供黄金测试）
	vsGearEra25   = 1 // 2.5 合法常规装（+0，剔除越级 Lv20 斧与同类型饰品冲突）
	vsGearAdv     = 2 // 4.0 进阶名装（默认精炼 +0）
	vsGearElite   = 3 // 4.0 精锐名装（默认精炼 +3）
	vsGearMax     = 4 // 4.0 顶配毕业装（默认精炼 +5，可按队覆写至 +7）
)

// vsMemberDef 是对手队伍里一名成员的定义；零值的项一律用默认。
type vsMemberDef struct {
	Name    string // 名字；空 = 从模拟玩家的名字池里抽
	Role    string // 定位：cloneRoleDPS / cloneRoleHealer / cloneRoleControl；空 = 默认五人阵里这个位置的定位
	Profile string // 沿用 cloneProfiles 里哪一套档案（按名字，如 "高敏攻击"）；空 = 按定位与「同定位第几个」自动取（cloneProfileFor）
	Alloc   [4]int // 单独给的加点权重（体腕耐敏）；全 0 = 用档案的
	Elem    [4]int // 四属性（地水火风，合计 10）；全 0 = 默认（按位置轮换 地水 / 水火 / 火风 / 风地 各 5）
	Weapon  int    // 武器的道具编号；0 = 档案的
	Deco1   int    // 饰品 1；0 = 档案的
	Deco2   int    // 饰品 2；0 = 档案的
	Pet     int    // 战宠的敌人编号；0 = 从 4.0 的宠物池里抽（队内不重复）
	Spare   int    // 备用宠的敌人编号；0 = 从池里抽一只；-1 = 不带
	Ride    int    // 骑宠的敌人编号；0 = 这个人物形象骑得上的同色老虎；-1 = 不骑（骑不上就不骑）。青龙、朱雀、玄武（凯恩、菲奇亚、美拉）不能骑
	// 战宠与备用宠各自的技能栏（技能编号，按栏位顺序）；空 = 这只宠物天生的技能栏。校验（validateVsTeam）：技能存在、能在战斗里用、
	// 引擎里有实现（不在 vsDeadSkills 的「没实现 / 空转」名单里）、这只宠物天生就会或游戏里现有的学法学得到（vsSkillLearnable）、不超过它的技能栏格数、不重复
	PetSkills   []int
	SpareSkills []int
}

// vsBrain 是一支对手队伍的「脑子」设定（出招判断，vsbrain.go）：几个布尔项，零值 = 全关 = 和以前一模一样的行为（陪打队友那一套 AI + 宠物只普攻合击）。
// 它是阵容定义的一部分（先锋队用简单脑子、族长队用全套），不是运行时开关：只有 startBattleVsTeam 把 team.Brain 带进战斗，别的地方打不开。
// 只对打开了的那一项生效；我方陪打队友（玩家自己的队伍）永远是零值。
type vsBrain struct {
	PetSkill bool // 宠物技能打分制：宠物按局面在自己的技能栏里挑最合适的一招（普攻合击、连击打穿光镜守、一击必杀、背水、落马、忠犬……）
	Swap     bool // 主动换宠：开场 / 中途看对面的宠克自己就换备用宠；宠物倒下又没人能复活时也换
	Guard    bool // 守镜光：给正被集火或最可能被集火的人上守护、镜子、光的精灵（装备上有才会放）；Smart 关着时是保守放法（高门槛）
	Element  bool // 属性精灵：我方战宠属性占优时，把战场属性换成对我方有利的（地水火风精灵、调和）
	Reverse  bool // 属性反转：彩虹 / 极光的精灵，翻转对我方不利的那个人的属性
	// Smart：守镜光、属性反转按对手最近两回合的打法来判断（vsbrain_react.go）：每个目标挨了几下、单下伤害多大、是合击 / 多段 / 单发，
	// 对手有没有用过采光 / 破镜 / 穿透；属性反转按这两回合实际被打、实际打出去的人来加权。
	// 关着时守镜光、属性反转是老的保守放法（只算静态值、门槛 4 倍）。
	Smart bool
	// Detour：进攻这一边会绕开光 / 镜（vsbrain_react.go vsAvoidShielded）：全队集火的候选里去掉身上有光或镜的人（打上去伤害被弹回自己 / 变成对方的血），
	// 只有候选全都有时才照旧。对手有守镜光的队伍打起来，这一项决定守镜光是「真挡伤害」还是只是把火力引到别人身上。
	Detour bool
	// Style 是模拟器的「对手打法」脚本（只有测试代码会设，validateVsTeam 拒绝）：0 不管；1 重击流（宠物有一击必杀 / 背水就用）；2 多段流（有狂暴 / 连击 / 三段就用）；
	// 3 混合流（站位单数的宠物走重击、双数的走多段）。为的是让「对手少数几下大伤害 / 多段」的局面真的出现，测守镜光对不同打法有没有用。
	Style int
	// Plain 是模拟器的「纯普攻」对照脑子（只有测试代码会设；validateVsTeam 拒绝它，所以 startBattleVsTeam、/vsteam 和任何正式入口都开不了）：
	// 人和宠都只普通攻击、能合击就合击，不补血、不复活、不放任何精灵、不换宠。放在这里而不是测试文件里，是因为出招流程（cloneai.go）要在同一处判断。
	Plain bool
}

// acts 是脑子里有没有要在人物行动里判断的项（主动换宠、守镜光、属性反转、属性精灵）。
func (b vsBrain) acts() bool { return b.Swap || b.Guard || b.Reverse || b.Element }

// vsBrainAll 是全开的脑子（五项全开，不含 Plain）。
func vsBrainAll() vsBrain {
	return vsBrain{PetSkill: true, Swap: true, Guard: true, Element: true, Reverse: true, Smart: true, Detour: true}
}

// vsTeamDef 是一支对手队伍的定义（庄园守军、PK 竞技场等主题阵容吃这一份数据）。
type vsTeamDef struct {
	Name      string        // 队伍名
	Strength  float64       // 强度系数 0.5..1.2；1.0 = 5 转 140 级 625 点。作用在人物总点数上（0 转宠时也缩放宠等级；1 转宠固定满级 140）
	CanEscape bool          // 我方能不能逃跑（默认不能）
	Brain     vsBrain       // 出招的脑子；零值 = 全关 = 现在的行为（三个预置阵与 /vsteam 默认阵都不填）
	PetTrans  int           // 战宠/备用宠/骑宠转数（0 = 旧默认 0 转；1 = 满石 MM 1 转 140 级）
	PetGrade  int           // 宠物成长评级档位（vsGradeAny / Normal / Upper / Top，按服务器真实转宠公式与 petgrade 分位线模拟）
	GearTier  int           // 装备档位（vsGearDefault / Adv / Elite / Max，全为 4.0 规则内合法装备）
	Refine    int           // 可选精炼等级覆盖（0 = 沿用 GearTier 默认；1..7 严守 4.0 上限）
	Members   []vsMemberDef // 1..5 名
}

// vsDefaultRoles 是默认五人阵的定位（原文 3.2）：高敏控场、高敏攻击、低敏攻击、高敏医生、低敏医生；人数不足时取前几名。
// 同定位第 1 个是高敏档案、第 2 个起是低敏（cloneProfileFor），所以这五个正好对上六套档案里的五套。
var vsDefaultRoles = [vsMaxMembers]string{cloneRoleControl, cloneRoleDPS, cloneRoleDPS, cloneRoleHealer, cloneRoleHealer}

// vsDefaultTeam 是默认阵：n 名（1..5）、强度 strength，全部用默认。
func vsDefaultTeam(n int, strength float64) vsTeamDef {
	n = max(1, min(vsMaxMembers, n))
	t := vsTeamDef{Name: "对手队伍", Strength: strength, Members: make([]vsMemberDef, n)}
	for i := range t.Members {
		t.Members[i].Role = vsDefaultRoles[i]
	}
	return t
}

// vsPresetTeams 是 GM 用名字开的预置主题阵（/vsteam 名字）：只是几个示范；后面庄园的守军阵容由别人照这个格式填。
// 里面的宠物、道具都是 4.0 以内的（validateVsTeam 会校验，vsteam_test.go 守着）。
var vsPresetTeams = []vsTeamDef{
	{Name: "毒雾游击队", Strength: 0.9, Members: []vsMemberDef{
		{Role: cloneRoleControl, Profile: "高敏控场·毒雾", Pet: 307},
		{Role: cloneRoleControl, Profile: "低敏控场·昏睡", Pet: 308},
		{Role: cloneRoleDPS, Profile: "高敏攻击", Pet: 1581},
		{Role: cloneRoleHealer, Profile: "高敏医生·守", Pet: 1585},
		{Role: cloneRoleHealer, Profile: "低敏医生·光", Pet: 1709, Spare: -1},
	}},
	{Name: "重击战斧队", Strength: 1.0, Members: []vsMemberDef{
		{Role: cloneRoleDPS, Profile: "低敏攻击·重击", Pet: 353},
		{Role: cloneRoleDPS, Profile: "低敏攻击·重击", Pet: 1645},
		{Role: cloneRoleDPS, Profile: "低敏攻击·重击", Pet: 1660, Alloc: [4]int{10, 65, 10, 15}},
		{Role: cloneRoleHealer, Profile: "高敏医生·守"},
		{Role: cloneRoleHealer, Profile: "低敏医生·光"},
	}},
	{Name: "圣兽卫队", Strength: 1.1, Members: []vsMemberDef{
		{Role: cloneRoleDPS, Profile: "高敏攻击", Pet: 1946, Ride: 1610}, // 艾迪希洛当战宠，骑白虎（佩露夏）
		{Role: cloneRoleDPS, Profile: "低敏攻击·重击", Pet: 1926},          // 鲁比
		{Role: cloneRoleControl, Profile: "高敏控场·毒雾", Pet: 1610, Ride: -1},
		{Role: cloneRoleHealer, Profile: "高敏医生·守", Pet: 1845, Ride: -1}, // 凯恩（青龙）当战宠，不能骑
		{Role: cloneRoleHealer, Profile: "低敏医生·光", Pet: 2258, Spare: 2474, Ride: -1},
	}},
}

// vsPresetByName 按名字找预置主题阵（取副本，调用方可以改强度）。
func vsPresetByName(name string) (vsTeamDef, bool) {
	for _, t := range vsPresetTeams {
		if t.Name == name {
			t.Members = slices.Clone(t.Members)
			return t, true
		}
	}
	return vsTeamDef{}, false
}

// role 是成员 i 的定位（没写就取默认五人阵这个位置的）。
func (t *vsTeamDef) role(i int) string {
	if r := t.Members[i].Role; r != "" {
		return r
	}
	return vsDefaultRoles[i%vsMaxMembers]
}

// roleOrdinal 是成员 i 在队里同定位的第几个（0 起）：决定高敏还是低敏档案。
func (t *vsTeamDef) roleOrdinal(i int) int {
	n := 0
	for j := 0; j < i; j++ {
		if t.role(j) == t.role(i) {
			n++
		}
	}
	return n
}

// profile 是成员 i 用的档案：写了名字就按名字找，没写按「定位 + 同定位第几个」。
func (t *vsTeamDef) profile(i int) *cloneProfile {
	if name := t.Members[i].Profile; name != "" {
		for k := range cloneProfiles {
			if cloneProfiles[k].Name == name {
				return &cloneProfiles[k]
			}
		}
		return nil
	}
	return cloneProfileFor(t.role(i), t.roleOrdinal(i))
}

// ---------------- 校验 ----------------

// vsPetKeep 是用户点名留下的宠物（2026-12-01「放到现在」）：艾迪希洛（机豹）、鲁比、斑尼迪克、四圣兽；按具体的敌人编号放行
// （数据里有同名的别的模板，例如另一只「斑尼迪克」3102 是被清除的私服模板，不能因为同名放行）。不论图鉴里标哪个版本都可以用。
var vsPetKeep = map[int]string{1946: "艾迪希洛", 1926: "鲁比", 1645: "斑尼迪克", 1610: "佩露夏", 1845: "凯恩", 2258: "菲奇亚", 2474: "美拉"}

// vsPetEraOf 是宠物模板 temp 的开放版本：图鉴名册里的版本（野外最早抓得到的纪元、兑换处的纪元），查不到回 0。名册算一次，记在 World 上。
func (w *World) vsPetEraOf(temp int) int {
	if w.vsEraCache == nil {
		w.vsEraCache = map[int]int{}
		for _, sp := range w.pokedexCatalog() {
			w.vsEraCache[sp.TempNo] = sp.Era
			for _, a := range sp.Aliases {
				w.vsEraCache[a] = sp.Era
			}
		}
	}
	return w.vsEraCache[temp]
}

// vsCheckPet 校验一个宠物编号（敌人编号）：存在、能当宠物、在 4.0 以内（用户点名留下的几只例外）、不是魔兽。
func (w *World) vsCheckPet(eid int) error {
	bd := w.game.Battle
	if bd == nil {
		return fmt.Errorf("没有战斗资料")
	}
	en := bd.Enemies[eid]
	if en == nil {
		return fmt.Errorf("宠物编号 %d 不存在", eid)
	}
	tp := bd.Temps[en.TempNo]
	if tp == nil {
		return fmt.Errorf("宠物编号 %d 没有模板", eid)
	}
	if en.PetFlag == 0 {
		return fmt.Errorf("编号 %d（%s）不能当宠物", eid, tp.Name)
	}
	for _, mb := range psMagicEgg.Pets { // 魔兽不行（不论图鉴怎么标）
		if mb.EID == eid {
			return fmt.Errorf("编号 %d（%s）是魔兽，不能用", eid, tp.Name)
		}
	}
	if name, ok := vsPetKeep[eid]; ok && name == tp.Name {
		return nil
	}
	era := w.vsPetEraOf(en.TempNo)
	switch {
	case era == 0:
		return fmt.Errorf("编号 %d（%s）查不到开放的版本，不能用", eid, tp.Name)
	case eraBeyondCap(era):
		return fmt.Errorf("编号 %d（%s）是 %s 的宠物，超过 4.0", eid, tp.Name, eraVer(era))
	case eraBeyondCap(petRequiredEra(en.TempNo)):
		return fmt.Errorf("编号 %d（%s）要 %s 才抓得到，超过 4.0", eid, tp.Name, eraVer(petRequiredEra(en.TempNo)))
	}
	return nil
}

// vsSetSkills 把定义里给的技能栏放进宠物（空 = 不动，保留天生的）；其余栏位留空（-1）。
func vsSetSkills(p *Pet, skills []int) {
	if len(skills) == 0 {
		return
	}
	p.Skills = [7]int{-1, -1, -1, -1, -1, -1, -1}
	copy(p.Skills[:], skills)
}

// vsDeadSkills 是考据（reports/考据_宠物技能与精灵实效_2026-12-02.md 附表 A）里引擎没实现 / 空转 / 没有数值效果的宠物技能：
// 选了等于普通攻击或什么也不做，所以对手的技能栏里一律不配、也不选。值是原因。
var vsDeadSkills = map[int]string{
	// 函数引擎里没写：当普通攻击
	502: "招唤没实现", 573: "救援没实现", 581: "大吼没实现", 612: "魔之诅咒没实现", 614: "栗子连激改没实现", 617: "毒煞蔓延没实现", 618: "音波冲击没实现",
	620: "威吓攻击没实现", 621: "追迹攻击没实现", 622: "针刺外皮没实现", 639: "蚁葬没实现", 642: "觉醒没实现", 643: "蛊惑没实现", 647: "栗子连激改没实现",
	652: "力固四方没实现", 704: "齿突没实现",
	// 函数名没登记：这回合什么也不做
	659: "相栖共生没登记", 670: "食物化没登记", 672: "进化没登记", 673: "挑衅反击没登记", 674: "黏液攻击没登记", 675: "魔幻之术没登记", 676: "骑乘术没登记",
	677: "偷窃T改没登记", 713: "解除食物化没登记",
	// 综合法指向的咒术编号 magic.txt 里没有：什么也不做
	684: "深层注射没有咒术", 685: "结晶光线没有咒术", 686: "精神催眠没有咒术", 687: "沉睡大地没有咒术", 696: "绝对屏障没有咒术",
	800: "土系魔法初级没有咒术", 801: "土系魔法中级没有咒术", 802: "土系魔法高级没有咒术", 803: "水系魔法初级没有咒术", 804: "水系魔法中级没有咒术",
	805: "水系魔法高级没有咒术", 806: "火系魔法初级没有咒术", 807: "火系魔法中级没有咒术", 808: "火系魔法高级没有咒术", 809: "风系魔法初级没有咒术",
	810: "风系魔法中级没有咒术", 811: "风系魔法高级没有咒术",
	// 加成类：只发动画，数值没改
	552: "铁壁没有数值效果", 601: "大地铠甲没有数值效果", 603: "火焰威能没有数值效果", 666: "脱力没有数值效果", 667: "乏劲没有数值效果", 690: "幽暗陷阱没有数值效果",
	700: "狂野之心没有数值效果", 707: "怒吼没有数值效果", 710: "火焰祝福没有数值效果", 644: "祝福什么也不做",
}

// vsSkillLearnable：这只宠物（敌人模板 tempNo，天生技能 natural）能不能有技能 id：天生就会，或游戏里现有的学法学得到
// （考据 2.3：宠物培育大师的 31 个普通技能；限定技只有指定的模板能学）。渔村饲育员、各村宠物技能店卖的都是 31 个普通技能的子集。
func vsSkillLearnable(tempNo int, natural [7]int, id int) bool {
	if slices.Contains(natural[:], id) || slices.Contains(psTrainCommonIDs, id) {
		return true
	}
	for _, of := range psEssenceSpecialSkills {
		if of.SkillID == id && slices.Contains(of.AllowedTemps, tempNo) {
			return true
		}
	}
	return false
}

// vsCheckSkills 校验一份技能栏：不超过这只宠物的格数（最多 7）、技能存在、能在战斗里用、引擎有实现、这只宠物学得到、不重复。
func (w *World) vsCheckSkills(eid int, skills []int) error {
	bd := w.game.Battle
	en := bd.Enemies[eid]
	if en == nil || bd.Temps[en.TempNo] == nil {
		return fmt.Errorf("宠物编号 %d 不存在", eid)
	}
	tp := bd.Temps[en.TempNo]
	if n := min(7, tp.Slot); len(skills) > n {
		return fmt.Errorf("%s 只有 %d 格技能栏，给了 %d 个", tp.Name, n, len(skills))
	}
	seen := map[int]bool{}
	for _, id := range skills {
		sk := bd.Skills[id]
		switch {
		case sk == nil:
			return fmt.Errorf("技能编号 %d 不存在", id)
		case seen[id]:
			return fmt.Errorf("技能 %d（%s）重复", id, sk.Name)
		case sk.Field != 0 && sk.Field != 1:
			return fmt.Errorf("技能 %d（%s）只能在地图上用", id, sk.Name)
		case vsDeadSkills[id] != "":
			return fmt.Errorf("技能 %d（%s）引擎里没有效果：%s", id, sk.Name, vsDeadSkills[id])
		case !vsSkillLearnable(tp.TempNo, tp.Skills, id):
			return fmt.Errorf("技能 %d（%s）%s 既不是天生会的，游戏里也学不到", id, sk.Name, tp.Name)
		}
		seen[id] = true
	}
	return nil
}

// vsItemEra 是已知开放版本的装备：psequip_v2.go 里各分档表能查到的（PK 军需官的各版本货架 psPKCatalog、任务神装点券店的各梯队
// psQuestEquipTiers），同一件在几处出现取最早的版本；查不到的装备不知道版本，校验时放行（只查存在与能不能穿在那一格）。
// 例：威鲁护身符5（守5）、Lv5 金币乐器、阿鲁帖拉金币（彩虹5）在 PK 军需官的 6.0+ 档，对手队伍用不了。
func vsItemEra(id int) int {
	era := 0
	note := func(e int) {
		if era == 0 || e < era {
			era = e
		}
	}
	for _, c := range psPKCatalog {
		for _, it := range c.Items {
			if it.ItemID == id {
				note(c.MinEra)
			}
		}
	}
	for _, tier := range psQuestEquipTiers {
		for _, it := range tier.Items {
			if it.ItemID == id {
				note(it.MinEra)
			}
		}
	}
	return era
}

// vsCheckGear 校验一件装备：道具存在、穿得上 slot 这一格（饰品的两格都是饰品类）、不是职业装、版本（已知的）在 4.0 以内。
func (w *World) vsCheckGear(id, slot int) error {
	def := w.game.Items[id]
	if def == nil {
		return fmt.Errorf("道具编号 %d 不存在", id)
	}
	place := data.EquipSlot(def.Type)
	if place < 0 || place != slot && !(place == data.SlotDeco1 && slot == data.SlotDeco2) {
		return fmt.Errorf("道具 %d（%s）不能穿在这一格", id, def.Name)
	}
	if def.NeedProfession > 0 {
		return fmt.Errorf("道具 %d（%s）是职业装，不能用", id, def.Name)
	}
	if era := vsItemEra(id); era > 0 && eraBeyondCap(era) {
		return fmt.Errorf("道具 %d（%s）是 %s 的装备，超过 4.0", id, def.Name, eraVer(era))
	}
	return nil
}

// validateVsTeam 校验一份队伍定义：人数 1..5、强度 0.5..1.2、每名成员的定位、档案、加点、四属性、装备（存在、穿得上）、宠物（存在、4.0 以内、非魔兽）、骑宠（青龙、朱雀、玄武不能骑）。
// 有问题就回第一个错误（带成员序号），开战入口（startBattleVsTeam）与 GM 指令都先过它。
func (w *World) validateVsTeam(t *vsTeamDef) error {
	if t == nil {
		return fmt.Errorf("没有队伍定义")
	}
	if n := len(t.Members); n < 1 || n > vsMaxMembers {
		return fmt.Errorf("队伍「%s」人数是 %d，要 1..%d 名", t.Name, n, vsMaxMembers)
	}
	if math.IsNaN(t.Strength) || t.Strength < vsStrengthMin || t.Strength > vsStrengthMax {
		return fmt.Errorf("队伍「%s」强度 %v 不在 %.1f..%.1f", t.Name, t.Strength, vsStrengthMin, vsStrengthMax)
	}
	if t.Brain.Plain || t.Brain.Style != 0 {
		return fmt.Errorf("队伍「%s」的脑子设了模拟器专用的项（纯普攻 / 打法脚本，只有测试代码能用）", t.Name)
	}
	if t.PetTrans < 0 || t.PetTrans > 1 {
		return fmt.Errorf("队伍「%s」宠物转数 %d 不在 0..1", t.Name, t.PetTrans)
	}
	if t.PetGrade < vsGradeAny || t.PetGrade > vsGradeTop {
		return fmt.Errorf("队伍「%s」宠物评级档 %d 不在 0..3", t.Name, t.PetGrade)
	}
	if t.GearTier < vsGearDefault || t.GearTier > vsGearMax {
		return fmt.Errorf("队伍「%s」装备档 %d 不在 0..%d", t.Name, t.GearTier, vsGearMax)
	}
	if t.Refine < 0 || t.Refine > eraRefineCap(Era40) {
		return fmt.Errorf("队伍「%s」精炼 +%d 超过 4.0 上限 +%d", t.Name, t.Refine, eraRefineCap(Era40))
	}
	for i := range t.Members {
		m := &t.Members[i]
		bad := func(format string, a ...any) error {
			return fmt.Errorf("队伍「%s」第 %d 名：%s", t.Name, i+1, fmt.Sprintf(format, a...))
		}
		if m.Role != "" && m.Role != cloneRoleDPS && m.Role != cloneRoleHealer && m.Role != cloneRoleControl {
			return bad("定位 %q 不对（dps / healer / control）", m.Role)
		}
		if m.Profile != "" && t.profile(i) == nil {
			return bad("没有叫 %q 的档案", m.Profile)
		}
		if t.profile(i) == nil {
			return bad("找不到档案")
		}
		if sum := m.Alloc[0] + m.Alloc[1] + m.Alloc[2] + m.Alloc[3]; m.Alloc != [4]int{} {
			if slices.Min(m.Alloc[:]) < 0 || slices.Max(m.Alloc[:]) > 100000 || sum <= 0 {
				return bad("加点权重 %v 不对（不能为负、不能全 0、单项不超过 10 万）", m.Alloc)
			}
		}
		if sum := m.Elem[0] + m.Elem[1] + m.Elem[2] + m.Elem[3]; m.Elem != [4]int{} {
			if slices.Min(m.Elem[:]) < 0 || sum != 10 {
				return bad("四属性 %v 要合计 10", m.Elem)
			}
		}
		for _, g := range []struct{ id, slot int }{{m.Weapon, data.SlotArm}, {m.Deco1, data.SlotDeco1}, {m.Deco2, data.SlotDeco2}} {
			if g.id != 0 {
				if err := w.vsCheckGear(g.id, g.slot); err != nil {
					return bad("%v", err)
				}
			}
		}
		if m.Deco1 != 0 && m.Deco2 != 0 {
			d1, d2 := w.game.Items[m.Deco1], w.game.Items[m.Deco2]
			if d1 != nil && d2 != nil && d1.Type == d2.Type {
				return bad("两个饰品不能是同一种类")
			}
		}
		if m.Pet < 0 || m.Spare < -1 || m.Ride < -1 {
			return bad("宠物编号不对（战宠 %d、备用宠 %d、骑宠 %d；备用宠与骑宠 -1 是不带）", m.Pet, m.Spare, m.Ride)
		}
		for _, p := range []struct {
			what   string
			eid    int
			skills []int
		}{{"战宠", m.Pet, m.PetSkills}, {"备用宠", m.Spare, m.SpareSkills}, {"骑宠", m.Ride, nil}} {
			if len(p.skills) > 0 {
				if p.eid <= 0 {
					return bad("%s：要配技能栏就得指定宠物编号（随机抽的宠物不知道它会什么）", p.what)
				}
				if err := w.vsCheckSkills(p.eid, p.skills); err != nil {
					return bad("%s技能栏：%v", p.what, err)
				}
			}
			if p.eid > 0 {
				if err := w.vsCheckPet(p.eid); err != nil {
					return bad("%s：%v", p.what, err)
				}
			}
		}
		if m.Ride > 0 {
			if en := w.game.Battle.Enemies[m.Ride]; en != nil {
				if tp := w.game.Battle.Temps[en.TempNo]; tp != nil && extraSacredRideBit(tp.Image) >= 0 {
					return bad("骑宠 %s 不能骑（青龙、朱雀、玄武只有 8.0 通关才骑得上）", tp.Name)
				}
			}
		}
	}
	return nil
}

// ---------------- 造对手 ----------------

// vsElemRotation 是默认的四属性：按位置轮换两属性各 5（自然建角常见的 地水 / 水火 / 火风 / 风地）。
var vsElemRotation = [4][4]int{{5, 5, 0, 0}, {0, 5, 5, 0}, {0, 0, 5, 5}, {5, 0, 0, 5}}

// vsGrantRide 给对手 foe 发骑 petSprite 这种宠物要的证（老虎、雷龙不用证；证书骑宠、庄园骑宠要对应位元）。青龙、朱雀、玄武不发（骑不上）。
func (w *World) vsGrantRide(foe *entity, petSprite int) {
	if w.game.Ride == nil || extraSacredRideBit(petSprite) >= 0 {
		return
	}
	if i := w.game.Ride.LicenceIndex(petSprite); i >= 0 {
		foe.pets.Licence[0] |= 1 << i
	}
	if i := w.game.Ride.ManorIndex(petSprite); i >= 0 {
		foe.pets.Licence[0] |= 1 << w.game.Ride.ManorLicence(i)
	}
}

// buildVsTeam 造出 team 描述的全部对手（不放进任何表；调用方用 joinRoom 放进战斗）。team 必须已过 validateVsTeam。
// 总点数 = 625 × 强度、宠物与骑宠等级 = 140 × 强度（宠物不超过各自的等级上限；人物固定 5 转 140 级），不另外发明公式。
func (w *World) buildVsTeam(host *entity, team *vsTeamDef) ([]*entity, error) {
	if w.game.Battle == nil {
		return nil, fmt.Errorf("没有战斗资料")
	}
	var foes []*entity
	usedBody := map[int]bool{}
	usedName := map[string]bool{}
	for _, x := range w.battleMembers(host) {
		usedName[x.name], usedName[x.char.Name] = true, true
	}
	usedTemp := map[int]bool{} // 战宠、备用宠已经用过的模板（默认抽的尽量队内不重复）
	for i := range team.Members {
		f, err := w.buildVsFoe(host, team, i, usedBody, usedName, usedTemp)
		if err != nil {
			return nil, fmt.Errorf("队伍「%s」第 %d 名：%w", team.Name, i+1, err)
		}
		foes = append(foes, f)
	}
	return foes, nil
}

// vsApplyGearTier 按 4.0 规则内合法毕业档位（vsGearAdv 默认+0 / vsGearElite 默认+3 / vsGearMax 默认+5，可按队覆写精炼 0..7）给对手换装。
// 全部装备均出自 4.0 合法道具与任务神装表（合成斧头11/13、熔岩斧、铁棍3、战士枪、双头叉、真灵力铠、铜铠3、铜兜3、三大手环、B3双抗等），
// 彻底替换掉老档案里越级的「合成斧头 20」，精炼严守 4.0 上限（≤+7），不附带玩家拿不到的词条或假光环。
func (w *World) vsApplyGearTier(inv *inventory, profName string, tier int) {
	if tier <= vsGearDefault {
		return
	}
	put := func(slot, itemID int) {
		if def := w.game.Items[itemID]; def != nil {
			inv[slot] = w.newItem(def)
		}
	}
	// 2.5 合法常规档：仅替换老档案里越级的「合成斧头 20」与同类型饰品冲突（2159+11704 同属护身符类）
	if tier == vsGearEra25 {
		switch profName {
		case "低敏攻击·重击":
			put(data.SlotArm, 90) // 萨姆吉尔的斧头（2.5 村店合法斧，Lv60，攻+60 防-20 敏-20）
		case "高敏医生·守":
			put(data.SlotDeco1, 2765)  // 月光的手镯（2.5，Type 8 复活守护）
			put(data.SlotDeco2, 11704) // 合成护身符（Type 15 高等净化 Lv2）
		}
		return
	}
	if tier >= vsGearMax {
		put(data.SlotHead, 20275) // 铜兜 3（4.0，防+40 敏-8，仅顶配王牌档穿）
	}
	switch profName {
	case "高敏攻击":
		if tier == vsGearAdv {
			put(data.SlotArm, 20149) // 战士枪（3.0，攻+64 敏-13 魅+7）
		} else {
			put(data.SlotArm, 20281) // 铁棍 3（4.0，攻+80 无减敏）
		}
		put(data.SlotDeco1, 1337) // 英雄手环（攻+37 敏+37 复活光）
		if tier >= vsGearElite {
			put(data.SlotDeco2, 18307) // 合成首饰 B3（毒+石抗+60）
		}
	case "低敏攻击·重击":
		switch tier {
		case vsGearAdv:
			put(data.SlotArm, 14001) // 合成斧头 11（4.0，攻+65 防-22 敏-22）
		case vsGearElite:
			put(data.SlotArm, 14061) // 合成斧头 13（4.0 蒙哲上限，攻+78 防-26 敏-26）
		default:
			put(data.SlotArm, 20175)  // 熔岩斧（4.0 名装，攻+81 防-27 敏-27 恩惠Lv5）
			put(data.SlotBody, 20272) // 铜铠 3（4.0，防+80 敏-20）
		}
		put(data.SlotDeco1, 20142) // 力之手环（攻+37 防+37 敏-37）
		if tier >= vsGearElite {
			put(data.SlotDeco2, 18306) // 合成首饰 B3（毒+睡抗+60）
		}
	case "高敏控场·毒雾":
		put(data.SlotDeco1, 20145) // 心之手环（防+37 敏+37）
		if tier >= vsGearElite {
			put(data.SlotDeco2, 18309) // 合成首饰 B3（毒+混抗+60）
		}
	case "低敏控场·昏睡":
		put(data.SlotDeco1, 20145) // 心之手环（防+37 敏+37）
		if tier >= vsGearElite {
			put(data.SlotDeco2, 18306) // 合成首饰 B3（毒+睡抗+60）
		}
	case "高敏医生·守":
		put(data.SlotDeco1, 2765)  // 月光的手镯（复活守护）
		put(data.SlotDeco2, 11704) // 合成护身符（高等净化 Lv2）
	case "低敏医生·光":
		if tier >= vsGearMax {
			put(data.SlotArm, 20147) // 双头叉（3.0 名装，攻+75 滋润 Lv5）
		}
		put(data.SlotDeco1, 2902)  // 柯雅拉Lv4护身符（复活 Lv4）
		put(data.SlotDeco2, 18537) // 萨姆吉尔的首饰（复活光）
	}
}

func vsRefineForTier(tier int) int {
	switch tier {
	case vsGearAdv:
		return 0
	case vsGearElite:
		return 3
	case vsGearMax:
		return 5
	default:
		return 0
	}
}

// newVsPet 按服务器真实出生与满石 MM 转宠流程（createAuthenticPet + petTransWork + petReborn 等价算法 + petLevelUp）
// 造出指定转数、指定评级档位（普通 / 上等 / 极品）与目标等级的宠物，绝不凭空造假数值。
func (w *World) newVsPet(eid int, ownerID int64, petLv, trans, wantGrade int) *Pet {
	if w.game == nil || w.game.Battle == nil {
		return nil
	}
	en := w.game.Battle.Enemies[eid]
	if en == nil {
		return nil
	}
	temp := w.game.Battle.Temps[en.TempNo]
	if temp == nil {
		return nil
	}
	roll := func() *Pet {
		p := w.createAuthenticPet(eid, ownerID, false)
		if p == nil {
			return nil
		}
		if trans >= 1 {
			mm := [4]int{petMMFull, petMMFull, petMMFull, petMMFull}
			work := petTransWork(mm, p.Alloc, petMMTransLv, p.Rank, 0)
			for k := range work {
				work[k] = max(0, work[k]+w.rnd.IntN(5)-2)
			}
			p.Alloc = work
			p.Rank = petRankOfTransSum(work[0] + work[1] + work[2] + work[3])
			initW := work
			for k := 0; k < 10; k++ {
				initW[w.rnd.IntN(4)]++
			}
			p.Vital, p.Str, p.Tgh, p.Dex = temp.InitNum*initW[0], temp.InitNum*initW[1], temp.InitNum*initW[2], temp.InitNum*initW[3]
			p.Born = &[4]int{p.Vital, p.Str, p.Tgh, p.Dex}
			p.Level, p.GetLevel, p.Exp, p.Slot, p.Trans = 1, 1, 0, 7, 1
			p.GradeMark, p.Lv1 = 0, nil
		} else {
			p.Level, p.Exp = 1, 0
		}
		return p
	}

	var picked *Pet
	if wantGrade > vsGradeAny {
		targetGrade := wantGrade + 1 // vsGradeNormal(1)→gradeNormal(2), Upper(2)→gradeUpper(3), Top(3)→gradeTop(4)
		lines := w.petLinesOf(temp.TempNo, trans)
		var targetMid float64
		if lines != nil {
			loIdx := max(0, targetGrade-1)
			hiIdx := min(4, targetGrade)
			targetMid = (lines[loIdx] + lines[hiIdx]) / 2
		}
		bestDiff := math.MaxFloat64
		for try := 0; try < 96; try++ {
			cand := roll()
			if cand == nil {
				return nil
			}
			if lines == nil {
				picked = cand
				break
			}
			rate := petRateExpect(cand.Alloc, cand.Rank)
			if petGradeByRate(lines, rate) == targetGrade {
				picked = cand
				break
			}
			if diff := math.Abs(rate - targetMid); diff < bestDiff {
				bestDiff = diff
				picked = cand
			}
		}
	} else {
		picked = roll()
	}
	if picked == nil {
		return nil
	}
	targetLv := max(1, min(petMaxLevel(picked), petLv))
	for picked.Level < targetLv {
		picked.Level++
		w.petLevelUp(picked)
	}
	picked.Exp = 0
	picked.Owner = ownerID
	picked.VariableAI = battle.MaxVariableAI
	picked.HP = w.petMaxHP(picked)
	return picked
}

func (w *World) buildVsFoe(host *entity, team *vsTeamDef, i int, usedBody map[int]bool, usedName map[string]bool, usedTemp map[int]bool) (*entity, error) {
	md := &team.Members[i]
	role := team.role(i)
	prof := team.profile(i)
	if prof == nil {
		return nil, fmt.Errorf("找不到档案")
	}
	w.foeSeq++
	id := foeIDBase + w.foeSeq

	// ---- 名字：定义里给的，或名字池里没人用的 ----
	name := md.Name
	if name == "" {
		var names []string
		seen := map[string]bool{}
		for _, pool := range [][]string{simClanNamePool, simPKNames} {
			for _, n := range pool {
				if !usedName[n] && !seen[n] {
					seen[n] = true
					names = append(names, n)
				}
			}
		}
		if len(names) > 0 {
			name = names[w.rnd.IntN(len(names))]
		} else {
			name = fmt.Sprintf("对手%d", w.foeSeq%1000)
		}
	}
	usedName[name] = true

	// ---- 能力：5 转 140 级，总点数 625 × 强度，按档案（或定义给的）权重分；四属性 ----
	weights := prof.Alloc
	if md.Alloc != [4]int{} {
		weights = md.Alloc
	}
	points := int(math.Round(float64(cloneMatePoints) * team.Strength))
	pts := cloneAllocate(points, weights)
	elem := vsElemRotation[i%4]
	if md.Elem != [4]int{} {
		elem = md.Elem
	}
	petLv := max(1, min(MaxLevel, int(math.Round(float64(cloneMateLevel)*team.Strength))))
	if team.PetTrans >= 1 {
		petLv = cloneMateLevel // 1 转对手严格配满 1 转 140 级宠物
	}

	foe := &entity{
		id: id, kind: "player", name: name, floor: host.floor, x: host.x, y: host.y, dir: host.dir,
		client: nopClient{}, visible: map[int]bool{}, isClone: true, vsFoe: true, cloneRole: role, clonePetSrc: -1,
		dispTrans: cloneMateTrans + 1, // 名字颜色 = 5 转（紫）
	}
	foe.char = store.Character{ID: int64(id), Name: name, Level: cloneMateLevel, Trans: cloneMateTrans,
		Vital: pts[0], Str: pts[1], Tgh: pts[2], Dex: pts[3], Earth: elem[0], Water: elem[1], Fire: elem[2], Wind: elem[3], Charm: 60, Luck: 1}
	foe.magic = &battle.MagicSkill{}

	// ---- 装备：铠、头盔统一（cloneLoadout 的那一套），武器与饰品按档案，定义里给了就用定义的；若设了 GearTier 再升级为 4.0 合法毕业装与精炼 ----
	inv := &inventory{}
	put := func(slot, itemID int) {
		if def := w.game.Items[itemID]; def != nil {
			inv[slot] = w.newItem(def)
		}
	}
	put(data.SlotBody, cloneArmorItem)
	put(data.SlotHead, cloneHelmetItem)
	for _, x := range prof.Items {
		put(x.slot, x.item)
	}
	if team.GearTier > vsGearDefault {
		w.vsApplyGearTier(inv, prof.Name, team.GearTier)
	}
	for _, g := range []struct{ id, slot int }{{md.Weapon, data.SlotArm}, {md.Deco1, data.SlotDeco1}, {md.Deco2, data.SlotDeco2}} {
		if g.id != 0 {
			put(g.slot, g.id)
		}
	}
	// 防两格饰品意外撞成同一种类（当自定义饰品覆盖了 GearTier 默认饰品之一时，去掉冲突的默认那一格）
	if inv[data.SlotDeco1] != nil && inv[data.SlotDeco2] != nil {
		d1, d2 := w.game.Items[inv[data.SlotDeco1].ID], w.game.Items[inv[data.SlotDeco2].ID]
		if d1 != nil && d2 != nil && d1.Type == d2.Type {
			if md.Deco2 != 0 && md.Deco1 == 0 {
				inv[data.SlotDeco1] = nil
			} else if md.Deco1 != 0 && md.Deco2 == 0 {
				inv[data.SlotDeco2] = nil
			}
		}
	}
	refLv := vsRefineForTier(team.GearTier)
	if team.Refine > 0 {
		refLv = team.Refine
	}
	if refLv > 0 {
		for s := 0; s < data.EquipSlots; s++ {
			if inv[s] != nil {
				inv[s].Refine = refLv
			}
		}
	}
	foe.inv = inv
	foe.char.Items = inv.String()

	// ---- 宠物：0 格战宠、1 格骑宠、3 格备用宠（和陪打队友的宠物栏同一个格局，换宠的逻辑 cloneSpareSlot 通用）----
	pool := cloneMatePetPool(Era40)
	drawPet := func() int { // 池里没被用过的随机一只（用光了才允许重复）
		var cands []int
		for _, eid := range pool {
			if en := w.game.Battle.Enemies[eid]; en != nil && !usedTemp[en.TempNo] && w.vsCheckPet(eid) == nil {
				cands = append(cands, eid)
			}
		}
		if len(cands) == 0 {
			for _, eid := range pool {
				if w.vsCheckPet(eid) == nil {
					cands = append(cands, eid)
				}
			}
		}
		if len(cands) == 0 {
			return 0
		}
		return cands[w.rnd.IntN(len(cands))]
	}
	makePet := func(eid int) *Pet {
		if team.PetTrans == 0 && team.PetGrade == vsGradeAny {
			g := w.newCloneGrowPet(eid, foe.char.ID)
			if g == nil {
				return nil
			}
			w.growTo(g, petLv)
			g.pet.Owner = foe.char.ID
			usedTemp[g.pet.TempNo] = true
			return g.pet
		}
		p := w.newVsPet(eid, foe.char.ID, petLv, team.PetTrans, team.PetGrade)
		if p != nil {
			usedTemp[p.TempNo] = true
		}
		return p
	}
	bag := &petBag{Battle: -1, Ride: -1, LearnRide: RidePetLevel}
	foe.pets = bag
	petEid := md.Pet
	if petEid == 0 {
		petEid = drawPet()
	}
	var spares []int
	if p := makePet(petEid); p != nil {
		vsSetSkills(p, md.PetSkills)
		bag.Pets[0], bag.Battle = p, 0
		spares = append(spares, 0)
	}
	if md.Spare >= 0 {
		eid := md.Spare
		if eid == 0 {
			eid = drawPet()
		}
		if p := makePet(eid); p != nil {
			vsSetSkills(p, md.SpareSkills)
			bag.Pets[3] = p
			spares = append(spares, 3)
		}
	}

	// ---- 人物形象与骑宠：形象要和骑宠对得上（骑不上就换一个形象；换遍了还骑不上就不骑）----
	type look struct{ body, color, ride int }
	var looks []look
	for k := 0; k < 12; k++ {
		if usedBody[k] && len(usedBody) < 12 {
			continue
		}
		for c := 0; c < 4; c++ {
			sp := 100000 + 20*k + 5*c
			switch {
			case md.Ride < 0:
				looks = append(looks, look{k, c, 0})
			case md.Ride > 0:
				looks = append(looks, look{k, c, md.Ride})
			default:
				for _, eid := range cloneMateTigers {
					if w.cloneMateCanRide(sp, eid) {
						looks = append(looks, look{k, c, eid})
					}
				}
			}
		}
	}
	if len(looks) == 0 {
		looks = []look{{w.rnd.IntN(12), w.rnd.IntN(4), 0}}
	}
	w.rnd.Shuffle(len(looks), func(a, b int) { looks[a], looks[b] = looks[b], looks[a] })
	chosen := looks[0]
	foe.char.Sprite = 100000 + 20*chosen.body + 5*chosen.color
	rideOK := false
	if chosen.ride > 0 {
		if p := makePet(chosen.ride); p != nil {
			bag.Pets[1] = p
			tryMount := func(cands []look) bool {
				for _, lk := range cands {
					foe.char.Sprite = 100000 + 20*lk.body + 5*lk.color
					w.vsGrantRide(foe, p.Sprite)
					if w.mountSprite(foe, p.Sprite) != 0 {
						chosen = lk
						return true
					}
				}
				return false
			}
			// 先从未被队友占用的形象里挑；若限体型骑宠被队友占满，退回全体 12 体型里挑，避免静默脱骑
			rideOK = tryMount(looks)
			if !rideOK {
				allLooks := make([]look, 0, 48)
				for k := 0; k < 12; k++ {
					for c := 0; c < 4; c++ {
						allLooks = append(allLooks, look{k, c, chosen.ride})
					}
				}
				w.rnd.Shuffle(len(allLooks), func(a, b int) { allLooks[a], allLooks[b] = allLooks[b], allLooks[a] })
				rideOK = tryMount(allLooks)
			}
			if rideOK {
				bag.Ride = 1
			} else { // 骑不上就不骑
				bag.Pets[1] = nil
				bag.Licence = [3]uint32{}
				foe.char.Sprite = 100000 + 20*chosen.body + 5*chosen.color
			}
		}
	}
	usedBody[chosen.body] = true
	foe.char.Face = data.FaceNumber(chosen.body, chosen.color, w.rnd.IntN(5), w.rnd.IntN(5))
	foe.char.Pets = bag.String()
	foe.cloneMate = &cloneMate{sprite: foe.char.Sprite, face: foe.char.Face, name: name, trans: cloneMateTrans + 1, spares: spares}

	foe.char.HP, foe.char.MP = w.maxHPMP(foe)
	foe.level = foe.char.Level
	foe.sprite = foe.char.Sprite
	w.updateSprite(foe)
	return foe, nil
}

// ---------------- 开打 ----------------

// startBattleVsTeam 是开打入口：e（队长或单人）的队伍站 0 边，team 的对手站 1 边。打完以 "win" / "lose" / "escape"（中断是 "abort"，见文件开头）调用 onEnd
// （members 只含我方还在场的人，队长在前；对手不在里面）。定义没过校验、e 在战斗 / 观战 / 是队员时开不了，回 false 并且什么都没动。
// 奖励、经验、掉落都没有，由调用方在 onEnd 里处理。
func (w *World) startBattleVsTeam(e *entity, team vsTeamDef, onEnd func(result string, members []*entity)) bool {
	if e == nil || e.fight != nil || e.watch != nil || e.isFollower() || e.isClone {
		return false
	}
	if err := w.validateVsTeam(&team); err != nil {
		w.log.Error("对手队伍定义不合格，没有开战", "team", team.Name, "err", err)
		return false
	}
	foes, err := w.buildVsTeam(e, &team)
	if err != nil {
		w.log.Error("造对手队伍失败，没有开战", "team", team.Name, "err", err)
		return false
	}
	b := battle.New(w.rnd)
	w.battleSeq++
	room := &battleRoom{b: b, started: w.now(), no: w.battleSeq, onEnd: onEnd, vsTeam: true, noEscape: !team.CanEscape}
	room.vsBrain[1] = team.Brain // 脑子只属于对手队伍这一边（0 边永远是零值）
	for i, m := range w.battleMembers(e) {
		w.joinRoom(room, m, i)
	}
	// 陪打队友跟着本体一起逃（和打怪一样）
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
	for i, f := range foes {
		w.joinRoom(room, f, battle.SideOffset+i)
	}
	b.CanCapture = func(a, d *battle.Fighter) bool { return false }
	b.NoAbduct = true
	b.GoldFull = func(*battle.Fighter) bool { return true } // 不发生捐献（偷石币）
	b.OnHit = func(a, d *battle.Fighter, dmg int) {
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
	b.AttMagics, b.Magics = w.game.Battle.AttMagics, w.game.Battle.Magics
	b.Notice = func(slot int, text string) {
		if m := room.member(slot); m != nil && slot == m.fight.slot {
			w.sysMsg(m, text, colorRed)
		}
	}
	room.field = w.battleField(e)
	for _, m := range room.members {
		w.sendBattleStart(m, room.field, 0)
		w.sendBattleSquad(m)
		if !m.vsFoe {
			w.broadcastMark(m)
		}
	}
	w.armTurnTimer(room, 0)
	w.submitCloneCommands(room, 0)
	return true
}

// vsFoeSide：这一边是不是对手队伍（只有对手队伍战斗里的 1 边）。
func (w *World) vsFoeSide(room *battleRoom, side int) bool {
	return room.vsTeam && (side == 1 || room.vsBoth)
}

// vsHasOurs：这场战斗里还有没有我方的成员（本体、陪打队友、别的真人），对手不算。
func vsHasOurs(room *battleRoom) bool {
	if room.vsBoth { // 模拟器：两边都是电脑队伍，谁也不是「对手」
		return true
	}
	for _, m := range room.members {
		if !m.vsFoe {
			return true
		}
	}
	return false
}

// vsFinish 收掉一场对手队伍战斗：对手实体全部退场清掉（fight = nil）、计时器停、观战的人回地图，
// 然后以 result 调一次 onEnd（room.ended 保证恰好一次）。members 是离场 / 打完时我方的人（队长在前）。
func (w *World) vsFinish(room *battleRoom, result string, members []*entity) {
	for _, f := range append([]*entity(nil), room.members...) {
		ft := f.fight
		if !f.vsFoe || ft == nil {
			continue
		}
		ft.b.F[ft.slot].Escaped = true
		if pf := ft.b.F[ft.slot+5]; pf != nil {
			pf.Escaped = true
		}
		room.removeMember(f)
		w.endMember(f, -1)
	}
	if room.timer != nil {
		room.timer.Stop()
	}
	w.endWatchers(room)
	if room.ended {
		return
	}
	room.ended = true
	if room.onEnd != nil {
		room.onEnd(result, members)
	}
}

// vsDissolveIfEmpty：对手队伍战斗里我方的人都被请出去了（本体下线、回合总时限到被请出战斗）：对手一起退场，
// 不留 AI 在场上对着空气打，onEnd 以 "abort"（这场不算数）调一次。aborted 是被请出去的人。回传是不是收场了。
func (w *World) vsDissolveIfEmpty(room *battleRoom, aborted []*entity) bool {
	if !room.vsTeam || vsHasOurs(room) {
		return false
	}
	w.vsFinish(room, "abort", aborted)
	return true
}

// ---------------- 对手的出招 ----------------

// vsIsHealer：这个站着的人物是不是奶妈：陪打队友与对手按定位；真人（本体）没有定位，装着复活类精灵的算。
func (w *World) vsIsHealer(m *entity) bool {
	if m == nil {
		return false
	}
	if m.isClone {
		return m.cloneRole == cloneRoleHealer
	}
	for eq := 0; eq < data.EquipSlots; eq++ {
		if mag, _ := w.equipMagic(m, eq); mag != nil && (mag.Func == "MAGIC_Ressurect" || mag.Func == "MAGIC_ResAndDef") {
			return true
		}
	}
	return false
}

// vsFocusTarget 是对手队伍（没有本体可跟）这回合全队集火打谁，按这个顺序挑：
//
//	① 这一回合能被打倒的（我方输出的普通攻击期望伤害合计 ≥ 它的血，骑着的加上骑宠的血）：奶妈优先，其次人物，最后宠物，同类取血比例低的；
//	② 对方的奶妈（血比例最低的那个）；
//	③ 对方血量比例最低的人物；
//	④ 其余：视觉站位的第一个（对面前排从上到下，再后排）。
//
// enemies 是对面站着的人（视觉顺序）。同一回合全队打同一个，所以每边每回合只算一次（fillCloneCommands 的 focusOf）。
func (w *World) vsFocusTarget(room *battleRoom, side int, enemies []int) int {
	b := room.b
	// 我方这一边会用普通攻击的输出：输出与控场的人物、所有站着的宠物（奶妈的人物要治疗，不算；忠犬、技能的倍率与合击都不计，所以估得偏保守）
	var attackers []*battle.Fighter
	for i := side * battle.SideOffset; i < (side+1)*battle.SideOffset; i++ {
		f := b.F[i]
		if f == nil || !f.Alive() {
			continue
		}
		if f.Player {
			if m := room.member(i); m != nil && w.vsIsHealer(m) {
				continue
			}
		}
		attackers = append(attackers, f)
	}
	useView := room.vsBrain[side] != (vsBrain{})
	hpRatio := func(f *battle.Fighter) float64 { return float64(f.HP) / float64(max(1, f.MaxHP)) }
	killable := func(t *battle.Fighter) bool {
		sum := 0
		for _, a := range attackers {
			if !cloneCureStatus(a.Status()) { // 石化、睡着、混乱、麻痹的这回合不出手
				if useView {
					sum += vsED(b, a, t)
				} else {
					sum += b.ExpectedDamage(a, t)
				}
			}
		}
		hp := t.HP
		if t.Ride != nil && !t.Ride.Fell && t.Ride.HP > 0 {
			hp += t.Ride.HP
		}
		return sum >= hp
	}
	rank := func(s int) int { // 越小越优先：奶妈 0、人物 1、宠物 2
		f := b.F[s]
		if f.Player {
			if w.vsIsHealer(room.member(s)) {
				return 0
			}
			return 1
		}
		return 2
	}
	best := -1
	for _, s := range enemies {
		t := b.F[s]
		if !killable(t) {
			continue
		}
		if best < 0 || rank(s) < rank(best) || rank(s) == rank(best) && hpRatio(t) < hpRatio(b.F[best]) {
			best = s
		}
	}
	if best >= 0 {
		return best
	}
	for _, s := range enemies { // 奶妈（人物）
		if t := b.F[s]; t.Player && w.vsIsHealer(room.member(s)) && (best < 0 || hpRatio(t) < hpRatio(b.F[best])) {
			best = s
		}
	}
	if best >= 0 {
		return best
	}
	for _, s := range enemies { // 血比例最低的人物
		if t := b.F[s]; t.Player && (best < 0 || hpRatio(t) < hpRatio(b.F[best])) {
			best = s
		}
	}
	if best >= 0 {
		return best
	}
	return enemies[0]
}

// vsUnseatPick：对手的宠物带着落马术（PETSKILL_FallGround）时，优先打对方骑着宠的人物；返回 (技能, 目标)，没有落马术或对面没人骑着就回 nil。
// 目标：集火目标本身骑着就打它，否则骑着的奶妈，否则骑着的人里血比例最低的。只对手队伍的成员生效，陪打队友不变。
func (w *World) vsUnseatPick(room *battleRoom, m *entity, pf *battle.Fighter, side int, enemies []int, focus int) (*data.Skill, int) {
	if !m.vsFoe {
		return nil, 0
	}
	var sk *data.Skill
	for _, s := range pf.Skills {
		if s != nil && (s.Field == 0 || s.Field == 1) && s.Func == "PETSKILL_FallGround" {
			sk = s
			break
		}
	}
	if sk == nil {
		return nil, 0
	}
	b := room.b
	var riders []int
	for _, s := range enemies {
		if f := b.F[s]; f.Player && f.Ride != nil && !f.Ride.Fell && f.Ride.HP > 0 {
			riders = append(riders, s)
		}
	}
	if len(riders) == 0 {
		return nil, 0
	}
	if slices.Contains(riders, focus) {
		return sk, focus
	}
	pick := riders[0]
	score := func(s int) (int, float64) {
		h := 1
		if w.vsIsHealer(room.member(s)) {
			h = 0
		}
		return h, float64(b.F[s].HP) / float64(max(1, b.F[s].MaxHP))
	}
	for _, s := range riders[1:] {
		h1, r1 := score(s)
		h0, r0 := score(pick)
		if h1 < h0 || h1 == h0 && r1 < r0 {
			pick = s
		}
	}
	return sk, pick
}

// ---------------- GM 测试指令 ----------------

// gmVsTeam 是 GM 的 /vsteam（只有 GM 走得到，gmCommand 前面已经查过 e.gm；不加任何玩家入口）：
//
//	/vsteam [人数] [强度]      开默认阵（高敏控场、高敏攻击、低敏攻击、高敏医生、低敏医生；人数 1..5 默认 5，强度 0.5..1.2 默认 1.0）
//	/vsteam 名字 [强度]        开预置主题阵（不带强度就用阵容自己的强度）
//	/vsteam list              列出预置主题阵
//
// 打完把结果回给 GM（聊天栏），不发任何奖励。
func (w *World) gmVsTeam(e *entity, f []string, reply func(string, ...any)) {
	if len(f) > 1 && f[1] == "list" {
		var names []string
		for _, t := range vsPresetTeams {
			names = append(names, fmt.Sprintf("%s(%d人,强度%.2f)", t.Name, len(t.Members), t.Strength))
		}
		reply("预置主题阵：%s", strings.Join(names, "、"))
		return
	}
	if e.fight != nil || e.watch != nil {
		reply("已经在战斗中")
		return
	}
	team := vsDefaultTeam(5, 1.0)
	strengthAt := 2
	if len(f) > 1 {
		if n, err := strconv.Atoi(f[1]); err == nil {
			if n < 1 || n > vsMaxMembers {
				reply("人数要 1..%d", vsMaxMembers)
				return
			}
			team = vsDefaultTeam(n, 1.0)
		} else if t, ok := vsPresetByName(f[1]); ok {
			team = t
		} else {
			reply("用法：/vsteam [人数] [强度]｜/vsteam 阵容名 [强度]｜/vsteam list（没有叫 %q 的预置阵）", f[1])
			return
		}
	}
	if len(f) > strengthAt {
		s, err := strconv.ParseFloat(f[strengthAt], 64)
		if err != nil || math.IsNaN(s) || s < vsStrengthMin || s > vsStrengthMax {
			reply("强度要 %.1f..%.1f", vsStrengthMin, vsStrengthMax)
			return
		}
		team.Strength = s
	}
	if err := w.validateVsTeam(&team); err != nil {
		reply("队伍定义不合格：%v", err)
		return
	}
	name := team.Name
	if !w.startBattleVsTeam(e, team, func(result string, members []*entity) {
		reply("【对手队伍】%s：%s（没有奖励）", name, map[string]string{"win": "赢了", "lose": "输了", "escape": "逃跑了", "abort": "中断（不算数）"}[result])
	}) {
		reply("开不了战斗（你在队伍里当队员、或对手队伍造不出来）")
		return
	}
	reply("【对手队伍】%s，%d 人，强度 %.2f%s", name, len(team.Members), team.Strength, map[bool]string{true: "，可以逃跑", false: ""}[team.CanEscape])
}
