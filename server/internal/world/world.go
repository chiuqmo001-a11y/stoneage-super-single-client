// Package world 是游戏世界：楼层、实体、移动校验、视野同步、传送与聊天。
// 所有状态只在 World.run 这一个协程里读写，外部通过 World.Do 投递指令，因此不需要锁。
package world

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"math/rand/v2"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
	"sa/server/internal/store"
)

const (
	ViewRadius   = 16                     // 视野半径（格）。原客户端一屏约 ±13 格，多留几格避免边缘闪现
	MinStepGap   = 200 * time.Millisecond // 两步之间的最短间隔（客户端每步约 260ms）
	StepBurst    = 3                      // 允许网络抖动造成的连续快步数
	MaxMapReq    = 64                     // 一次 MapReq 的最大边长
	MaxChatRunes = 120
	// chatBurst / chatPerSecond：一个人连说几句之后限到每秒几句（防刷屏）
	chatBurst     = 4.0
	chatPerSecond = 1.5
	// worldChatGap：世界频道两句之间要超过这么久（CHAR_WORKWORLDSENDTIME，原版 > 5 秒）

	worldChatGap = 5 * time.Second
	SaveInterval = 30 * time.Second
	// 多久按 SA 时间检查一次 TimeMan 的图（原版是周围有人动作时 NPC_TimeManWatch 检查；一个 SA 时约 5.3 秒）
	timeManInterval = 5 * time.Second
	npcIDBase       = 1_000_000
)

// Client 是世界向一个在线玩家发送消息的出口（由网络层实现）。
type Client interface {
	Send(m proto.Message)
	Kick(reason string)
}

// MOVE 为客户端方向 0..7 的格子位移（原客户端 map.cpp moveAddTbl）。
var MOVE = [8][2]int{{-1, 1}, {-1, 0}, {-1, -1}, {0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}}

type entity struct {
	id               int
	kind             string // "player" / "npc"
	name             string
	sprite           int
	floor, x, y, dir int
	client           Client    // 玩家才有
	party            *party    // 组队（party.go）
	fs               int       // FS 开关（fsParty 等）
	trade            *trade    // 交易中（trade.go）
	act              int       // 身上的动作（action.go）：0 没有，否则动作编号 + 1
	duelCool         time.Time // 这之前不能 PK（_BATTLE_OVER_STAR_TIME）
	rankStart        int       // 强者表现在的第一行（CHAR_WORKSHOPRELEVANT）
	fm               famView   // 家族的快照（family.go）
	fmc              fmChar    // 存在角色上的家族资料（个人气势、家族银行个人帐户）
	char             store.Character
	visible          map[int]bool // 玩家当前能看到的实体
	stepTokens       float64
	lastStep         time.Time
	npc              *data.NPC    // NPC 才有：对话行为与内容
	follow           *entity      // 溜着的宠物（地上的 "pet" 物件，petfollow.go；CHAR_WORKPETFOLLOW）
	evWarp           int          // 任务交换 NPC 的 NpcWarp 下一个位置的序号（CHAR_WORK_EVENTWARP，0 当 1）
	cep              int          // 遇敌值（原版 CONNECT_get_CEP）
	watch            *battleRoom  // 正在观战的那场（watch.go），不能走动
	bus              *bus         // 会走动的 NPC（bus.go）：巴士 / 飞机的路线与状态
	stall            *vendorStall // 摆着的摊位（vendor.go，CHAR_WORKSTREETVENDOR 1 / 2）
	buying           *entity      // 正在看谁的摊位（CHAR_WORKSTREETVENDOR 3）
	warOut           bool         // 家族对战里倒下 / 逃跑过，等着被送出场（fmwar.go）
	gm               bool         // 账号在 World.GMs 里（上线时定）
	account          string       // 登录账号名（GM 的 /setpw、/setsecret 用）
	questDirty       bool         // 任务旗标改过、任务日志还没重送（quest.go）
	questHold        bool         // 任务交换 NPC 对话处理中：任务日志的重送延到对话结尾（quest.go holdQuests；不存档）
	questSig         string       // 上次送出的任务日志签名（道具栏变动后比对，quest.go refreshQuests）
	muteUntil        time.Time    // GM 的 /mute：这之前不能说话（不存档）
	mind             int          // 留在头上的心情图示（CHAR_MIND_NUM：睡觉 / 咖啡 / 强调）
	worldSentAt      time.Time    // 上次在世界频道说话（CHAR_WORKWORLDSENDTIME）
	chatTokens       float64      // 说话的令牌桶（chatBurst 满、每秒回 chatPerSecond），刷屏的句子直接丢掉
	chatAt           time.Time
	dbAt             time.Time // 上次在世界协程里替它同步查库（传言板、强者表）的时间：刷太快就不理，免得卡住所有人

	fight          *fight             // 战斗中
	window         *npcWindow         // 打开中的 NPC 窗口
	inv            *inventory         // 道具与装备
	pets           *petBag            // 宠物栏（pet.go）
	magic          *battle.MagicSkill // 魔法熟练度与抗魔（characters.magic）
	noenemy        int                // 驱魔（ITEM_useNoenemy）：剩下的分钟数，> 0 不遇敌（原版记在连线上，不存档）
	eqRand         int                // 月亮首饰 / 星星之守护的 eqrandenemy（noenemy.go），不存档
	stay           bool               // 原地遇敌（ITEM_useEncounter / UseDeathCounter），走动或传送就取消
	water          int                // 水中呼吸剩下的分钟数（鱼鳃草，CHAR_WORKSTATUSWATER，不存档）
	lastMerge      int64              // 上次加工 / 料理的时间（CHAR_WORKLASTMERGETIME，unix 秒）
	ground         *ground            // 地上的道具 / 石币 / 宠物才有（ground.go）
	addExp         addExp             // 智慧之果（itemuse.go）
	metamo         *metamoState       // 变身中（itemuse.go）
	npcBBI         int                // NPC 把人变成的形象（CHANGEBBI，_NPCCHANGE_PLAYERIMG；CHAR_WORKNPCMETAMO），0 是没变；不存档，下线就变回原形（npcs.go changeBBI）
	pendingSk      *pendingSkillLearn // 宠技满栏时待玩家确认替换的目标格位（pseconomy_v2.go）
	level          int                // 地上的宠物的等级（滑鼠停着时显示）
	vouchers       int                // 私服代金券缓存（privateserver.go）
	vouchersLoaded bool
	essence        int // 私服宠物精华缓存（pspay.go，loadPetEco / savePetEco 时更新）
	essenceLoaded  bool
	boxPage        int           // 私服选单暂存：选中的分组 / 页码（年兽系列、任务行商、素材分组、PK 分类、神装梯队），不存档
	noclip         bool          // GM 穿墙模式
	lastBattleEnd  time.Time     // 上次战斗结束时间（原地遇敌战后安全冷却窗口）
	stayHoldUntil  time.Time     // 非快速战斗播放动画期间暂停原地遇敌触发，防止客户端未退战服务端抢先开新战
	stayDelay      time.Duration // ASSA 自定义战后遇敌延迟（0 = 默认 stayBattleCooldown）
	stayStopItem   string        // 原地遇敌「够数就停」：背包里这种道具（名字）到 stayStopCount 件，战斗一收场就关原地遇敌（/eo stopitem，行动脚本打灵石用）
	stayStopCount  int
	trashQueue     []*Item        // 战斗中外挂要销毁的道具（/trash），这一场收场时销毁（ground.go flushTrash）
	staySafeOff    bool           // 外挂把「危险时停止遇敌」关掉了（/eo safe 0）：耐久力低于 20%、战败都不自动关原地遇敌
	visualHold     bool           // 客户端正处于视觉战斗画面中（直至收到 /eo_resume）
	isClone        bool           // 单机自建分身队友（cloneparty.go，不写库）
	cloneOwner     int            // 分身所属本体角色 ID
	vsFoe          bool           // 对手队伍的成员（vsteam.go）：只活在那一场战斗里，不在地图、队伍、玩家表里；也是 isClone（电脑出招、没有经验掉落），cloneOwner 为 0
	cloneRole      string         // 分身战术定位：dps / healer / control / catch
	clonePetSrc    int            // 分身自定义指派的本体宠物格位（-1 表示用队友自己的同纪元战宠）
	cloneMate      *cloneMate     // 陪打队友的独立档案（形象、名字、配点风格、自己的战宠与骑宠；只在内存，cloneparty.go）
	cloneFocus     bool           // 队长开关：是否让 dps 分身自动集火本体目标（默认开）
	cloneMirror    bool           // 队长开关：分身照抄本人（形象、名字、四项、战宠、骑宠都和本体一样；默认关，和集火一样只记在内存里，/clone mirror，cloneparty.go）
	cloneBossMode  bool           // 队长的分身战术配置：true 头目战配置（/clone preset boss：5 转 140 级、整套档案装备、头目打法），false 刷怪配置（默认；分身队解散就复位）。只记在内存里，不落库
	clonePlain     int            // 刷怪配置的队友装备：0 还没读 KV，1 抄本体（默认），2 普通套（cloneplain.go；存 KV ps_clonegear:<角色ID>）
	cloneCfg       *cloneBossCfg  // 头目战配置的逐位定制（clonecustom.go）：存 KV ps_clonecfg:<角色ID>，第一次用时读进来
	eraCache       int            // 当前版本纪元缓存（1=2.5 .. 8=8.0通关，era.go）
	eraReadyTold   bool           // 本次上线已提示过「具备晋级资格，去找版本纪元导师」（era.go notifyEraReady）
	pokedexCache   map[int]string // 宠物图鉴已点亮物种缓存（tempNo -> name）
	jobSpec        string         // 7.0 职业专精徽章（wolf / hunter / mage）
	jobLoaded      bool
	refineSlot     int          // 当前正在精炼的装备格位
	menuGroup      int          // 当前私服商铺/寄放子菜单分组下标
	menuPage       int          // 当前私服商铺/寄放子菜单页码（0起）
	manorCache     psManorState // 九大庄园状态与周赛进度缓存（psmanor.go）
	manorLoaded    bool
	manorPrepID    int // 庄园战前备战页当前选中的庄园下标（0..8）
	manorPrepBack  int // 备战页「返回」回哪一层（psSeqManorNisi / psSeqManorEden / psSeqManorDefend）
	pkTitlesCache  map[string]bool // PK 荣誉称号光环缓存（events.go）
	pkTitlesLoaded bool
	lastWildGift   int64          // 野外模拟玩家赠礼冷却（unix 秒）
	simLeader      bool           // 模拟队伍的队长（头上显示队长标记，simparty.go）
	dispTrans      int            // 名字颜色用的转数 + 1（0 = 不另设，照人物自己的转数）：模拟玩家、陪打队友各自随机 0~5 转（randDispTrans），只管显示、不影响能力
	psPending      *psPendingDeal // 单机 NPC 正在预览确认（或挑祭品）的那一笔（psconfirm.go）
	psLastWin      *npcWindow     // 最近一次回传的窗口：确认窗按「取消」回到这里（psconfirm.go）
	psLastFail     string         // psChooseSacrifice 最近一次「做不了」要说的话（原版道具店样式的窗口把它放进说明窗，psplainask.go）
	psTrainPet     int            // 宠物培育大师清单里选中的宠物格位（限定技那一页学给它，pswin2_pet.go）

	squadManualOn     bool // 战斗里手动指挥陪打队友的开关（用户 2026-12-02 定）：true 手动，默认 false 全自动；按角色存 KV（ps_squadmanual:<ID>），第一次用时读（squad.go）
	squadManualLoaded bool

	aucSnap [3][]*auctionGoods // 拍卖行清单（原版道具店样式）发出去时三类货各是哪几件（宠物、装备、素材），回传的第几项照它换算，免得刷新后买到别的（pswin3_auction.go）
}

// randDispTrans 给模拟玩家 / 陪打队友随机一个显示用的转数（0~5 转，机率一样），回传的是 dispTrans 的写法（转数 + 1）。
// 用户 2026-11-29 定：队友、模拟人的名字颜色要随机，颜色照转生的那张表（白、黄、绿、青、红、紫）。
func randDispTrans() int { return rand.IntN(6) + 1 }

// dispTransOf 照名字定一个固定的显示用转数（0~5 转，写法同 randDispTrans）：有固定名册的模拟人（家族的模拟族人）用，免得每次叫出来换颜色。
func dispTransOf(name string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return int(h.Sum32()%6) + 1
}

// hidden：按时间出现的人不在的时候（图号 9999）看不到。
func (e *entity) hidden() bool { return e.npc != nil && e.sprite == timeManHidden }

func (e *entity) info() proto.ObjInfo {
	m := e.mark() // 头上的队长 / 战斗记号（CHAR_sendCharaAtWalk 补送的 CA）
	tr := 0
	if e.dispTrans > 0 {
		tr = e.dispTrans - 1
	} else if e.kind == "player" {
		tr = e.char.Trans
	}
	return proto.ObjInfo{ID: e.id, Kind: e.kind, Name: e.name, Sprite: e.sprite, X: e.x, Y: e.y, Dir: e.dir, Level: e.level, Trans: tr, Mind: e.mind,
		Leader: m.Leader, Battle: m.Battle, Help: m.Help, Action: e.act - 1, Family: e.fm.Name, Trade: m.Trade, Vendor: m.Vendor}
}

type World struct {
	dexWarpCache map[int]bool      // 宠物百科抓宠传送能直接送的楼层（dexspot.go，算一次）
	dexSpotCache map[int][]dexSpot // 各种宠物的 1 级抓宠点（dexspot.go，算一次）
	Name         string            // 线路名（大区 + 线路，星球频道的 [星球X] 用）
	game         *data.Game
	db           store.Store
	log          *slog.Logger
	cmds         chan func()
	floors       map[int]map[int]*entity // 楼层 → 实体
	players      map[int]*entity         // 角色 ID → 实体
	mergeCache   []mergeTarget           // 能加工出来的道具（merge.go，第一次加工时建立）
	towns        []gmTown                // GM /town2 的村庄清单（记录点 / 长老的位置，开机建）
	now          func() time.Time
	// 悬赏官（psbounty.go）：各纪元的交宠物种池缓存、上次公共频道喊话的时间
	bountyPools   map[int][]int
	bountyShoutAt time.Time
	rnd           *rand.Rand
	// groundSeq 编地上物的 id（groundIDBase 起）；ticks 是时钟跳了几次（5 秒一次）
	groundSeq, ticks int
	groundFloors     map[int]bool // 放过地上物、还没扫干净的楼层（sweepGround 只扫这些，不扫整个世界）
	cloneSeq         int          // 单机分身队友 ID 序列（cloneIDBase 起）
	foeSeq           int          // 对手队伍成员 ID 序列（foeIDBase 起，vsteam.go）
	vsEraCache       map[int]int      // 宠物模板 → 开放版本（对手队伍校验用，vsteam.go，算一次）
	petEquipsCache   []*data.ItemDef  // 宠物装备工坊/兜底用的精选宠装清单（endgame.go，算一次）
	petEquipsCached  bool
	partyWarping     bool         // 正在把队员跟着队长传送
	battleSeq        int          // 战斗的编号（地图上的战斗记号 CG_VS_MARK 按它轮换）
	// GMs 是 config.yaml 的 gms：这些账号（登录用的账号名，不分大小写）上线的角色是 GM，
	// 有 GM 指令选单、能用 GM 指令（gm.go）；别的玩家收不到选单，送来的指令也不执行
	GMs map[string]bool
	// PrivateServer 为 true 时启用单机私服扩展（新角色出生礼包等），由 cmd/saserver 开启，单元测试默认关闭
	PrivateServer bool
	auction       auctionState  // 拍卖行的卖家与货架（auction.go）
	marketCache   *auctionCache // 拍卖行货品池（auction.go，按纪元缓存）
	simPK         simPKArenaState
	simWild       []*entity
	simParties    simPartyState // 练级点与渔村的模拟玩家队伍（simparty.go，只在内存）
	// Rules 是 config.yaml 的 rules（rules.go），开机时设定，之后只读
	Rules Rules
	// panics 是 safe 拦下的 panic 次数
	panics    atomic.Int64
	buses     []*entity         // 会走动的 NPC（bus.go tickBuses）
	warPlace  map[int]*warPlace // 对战场的位置（fmwar.go warPlaces，算一次）
	qhints    map[int]string    // 事件编号 → 相关 NPC 的提示（quest.go questHints，算一次）
	qsettable map[int]bool      // 资料里有办法设起来的事件（quest.go questSettable，算一次）
	floorVers map[int]string    // 楼层资料的版本（floorVer，客户端拿它决定本机存的地图还能不能用）

	// saves 是存档队列：由一个协程按顺序写库，保证同一角色的新存档不会被旧存档盖掉。
	// enqueue 按 key 合并：同一个 key 还没写时只换掉要写的内容，不再排一笔（道具栏一秒动 40 次也只写一次），
	// 队列里顶多每个在线角色各一笔，不会被刷爆而卡住世界协程
	saves      chan func()
	saveMu     sync.Mutex
	saveLatest map[string]func()
	started    time.Time          // 开机时间（记录点报"本星球已经启动了…"）
	timeMen    []*entity          // 按时间换图的 NPC（TimeMan）
	quizzes    map[int]*quizState // 角色 ID → 正在进行的猜谜（quiz.go）
	fam        *Families          // 家族（所有线路共用，family.go）
	stashes    *StashHub          // 账号共用的随身寄放（所有线路共用，stash.go）
	// inbox 是别的线路送来的事（post），世界协程在 Do 之后与 wake 时做
	inboxMu  sync.Mutex
	inbox    []func()
	wake     chan struct{}
	stopped  chan struct{}
	stopOnce sync.Once
}

// New 创建一条线路的世界。seed 决定 NPC 的随机出生位置（不同线路的 NPC 站位可以不同）。
func New(game *data.Game, db store.Store, log *slog.Logger, seed int64) *World {
	w := &World{game: game, db: db, log: log, cmds: make(chan func(), 1024),
		floors: map[int]map[int]*entity{}, players: map[int]*entity{}, now: time.Now,
		rnd: rand.New(rand.NewPCG(uint64(seed), 1)), saves: make(chan func(), 4096), started: time.Now(),
		quizzes: map[int]*quizState{}, wake: make(chan struct{}, 1), stopped: make(chan struct{}), Rules: DefaultRules()}

	w.fam = NewFamilies(db, log)
	w.stashes = NewStashHub()
	if q := buildQuestItems(game); len(q) > 0 {
		questItems.Store(&q)
		wd := buildReobtainItems(game)
		reobtainItems.Store(&wd)
	}
	go func() {
		for f := range w.saves {
			f()
		}
	}()
	id := npcIDBase
	floors := make([]int, 0, len(game.NPCs))
	for f := range game.NPCs {
		floors = append(floors, f)
	}
	slices.Sort(floors) // 固定遍历顺序，同一 seed 得到同样的站位
	for _, floor := range floors {
		for i := range game.NPCs[floor] {
			n := &game.NPCs[floor][i]
			// 渔村24H大厅(2009)原版寄放店已集成进 ESC「随身寄放/银行」，大厅不再生成该 NPC
			if floor == psHallFloor && n.Function == "PoolItemShop" {
				continue
			}
			x, y := w.bornPoint(n)
			id++
			e := &entity{id: id, kind: "npc", name: n.Name, sprite: n.Sprite, floor: floor, x: x, y: y, dir: n.Dir, npc: n}
			if n.Function == "Bus" || n.Function == "Airplane" {
				if b := w.newBus(e); b != nil { // 巴士是乘客的队长：要有一个（什么都不送的）连线与视野表，party.go 才能照常用
					e.bus, e.client, e.visible = b, nopClient{}, map[int]bool{}
					w.buses = append(w.buses, e)
				}
			}
			w.addToFloor(e)
			if n.Function == "TimeMan" {
				w.timeMen = append(w.timeMen, e)
			}
		}
	}
	w.initPrivateServerNPCs()
	w.updateTimeMen()
	w.towns = gmTowns(game)
	return w
}

// bornPoint 在出生矩形内随机挑一格可走的位置（原版 npcgen 在 borncenter 范围内随机出生）；找不到时用中心点。
func (w *World) bornPoint(n *data.NPC) (int, int) {
	f := w.game.Floors[n.Floor]
	if n.X2 > n.X1 || n.Y2 > n.Y1 {
		for try := 0; try < 20; try++ {
			x := n.X1 + w.rnd.IntN(n.X2-n.X1+1)
			y := n.Y1 + w.rnd.IntN(n.Y2-n.Y1+1)
			if w.game.Tiles.Walkable(f, x, y) {
				return x, y
			}
		}
	}
	return n.X, n.Y
}

// Run 处理指令直到 ctx 结束；退出前保存所有在线角色的位置。
func (w *World) Run(ctx context.Context) {
	markStopped := func() { w.stopOnce.Do(func() { close(w.stopped) }) }
	defer markStopped()
	save := time.NewTicker(SaveInterval)
	defer save.Stop()
	clock := time.NewTicker(timeManInterval)
	defer clock.Stop()
	busStep := w.Rules.BusStep
	if busStep <= 0 {
		busStep = busLoopTime
	}
	busTick := time.NewTicker(busStep)
	defer busTick.Stop()
	stayTick := time.NewTicker(200 * time.Millisecond)
	defer stayTick.Stop()
	raceStepTick := time.NewTicker(20 * time.Millisecond)
	defer raceStepTick.Stop()
	rouletteStepTick := time.NewTicker(50 * time.Millisecond)
	defer rouletteStepTick.Stop()
	for {
		select {
		case <-ctx.Done():
			markStopped()
			for _, e := range w.players {
				w.psOnLogout(e)
				w.save(e)
				w.saveProgress(e)
			}
			// 等存档队列写完再退出
			done := make(chan struct{})
			w.saves <- func() { close(done) }
			select {
			case <-done:
			case <-time.After(10 * time.Second):
			}
			return
		case f := <-w.cmds:
			f() // Do 包好的，里面已经 safe
		case <-w.wake:
			w.drain()
		case <-save.C:
			w.safe(w.saveAll)
		case <-busTick.C:
			w.safe(w.tickBuses)
		case <-stayTick.C:
			w.safe(w.tickStayEncount)
			w.safe(w.tickCasino) // 伊甸游乐场十八豆（casino.go）
		case <-raceStepTick.C:
			w.safe(w.tickRace) // 原版竞速宠物每 20–100ms 随机移动
		case <-rouletteStepTick.C:
			w.safe(w.tickRoulette) // 原版轮盘扑满乌力每 50ms 走一步
		case <-clock.C:
			w.safe(w.updateTimeMen)
			w.safe(w.sweepGround)
			w.safe(w.tickPlayers)
			w.safe(w.tickBountyShout) // 悬赏官：每 10 分钟在公共频道喊一次（psbounty.go）
			w.safe(w.tickSimWorld)
			w.safe(w.tickWars)
			if w.ticks%6 == 0 {
				w.safe(w.tickSimClanMembers)
			}
		}
	}
}

// safe 执行 f；f panic 时记下错误与堆栈、计一次数（Panics），世界协程照常运行：
// 玩家送来的怪资料（或我们漏掉的边界检查）只能弄坏那一次指令，不能拖垮整台服务器。
func (w *World) safe(f func()) {
	defer func() {
		if r := recover(); r != nil {
			w.panics.Add(1)
			w.log.Error("世界协程出错（已拦下）", "err", r, "stack", string(debug.Stack()))
		}
	}()
	f()
}

// Panics 是 safe 拦下过几次 panic（测试与监控用）。
func (w *World) Panics() int64 { return w.panics.Load() }

// Do 把 f 投递到世界协程执行，并等待它完成（f panic 或世界已退出时均安全放行，不会永久阻塞）。
func (w *World) Do(f func()) {
	select {
	case <-w.stopped:
		return
	default:
	}
	done := make(chan struct{})
	select {
	case w.cmds <- func() {
		defer close(done)
		w.safe(f)
		w.drain()
	}:
	case <-w.stopped:
		return
	}
	select {
	case <-done:
	case <-w.stopped:
	}
}

// post 把 f 交给世界协程稍后执行，不等待、不会阻塞（别的线路、家族资料送来的事用它，避免互相等待）。
func (w *World) post(f func()) {
	w.inboxMu.Lock()
	w.inbox = append(w.inbox, f)
	w.inboxMu.Unlock()
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *World) drain() {
	for {
		w.inboxMu.Lock()
		fs := w.inbox
		w.inbox = nil
		w.inboxMu.Unlock()
		if len(fs) == 0 {
			return
		}
		for _, f := range fs {
			w.safe(f)
		}
	}
}

// Families 回传这条线路用的家族资料；ShareFamilies 让几条线路共用同一份（cmd/saserver 在 Run 之前设定）。
func (w *World) Families() *Families { return w.fam }
func (w *World) ShareFamilies(f *Families) {
	w.fam = f
	f.mu.Lock()
	f.worlds = append(f.worlds, w)
	f.mu.Unlock()
}

// ---------------- 进入与离开 ----------------

// Enter 让角色上线；同一角色已在线时踢掉旧连接。返回实体 ID。
func (w *World) Enter(c store.Character, cl Client) {
	w.Do(func() {
		if old := w.players[int(c.ID)]; old != nil {
			old.client.Kick("角色在别处登录")
			w.leave(old)
		}
		f := w.game.Floors[c.Floor]
		if f == nil || !w.game.Tiles.Walkable(f, c.X, c.Y) {
			h := data.Hometowns[max(0, min(c.Hometown, len(data.Hometowns)-1))]
			c.Floor, c.X, c.Y = h.Floor, h.X, h.Y
		}
		e := &entity{id: int(c.ID), kind: "player", name: c.Name, sprite: c.Sprite, floor: c.Floor, x: c.X, y: c.Y,
			dir: c.Dir, client: cl, char: c, visible: map[int]bool{}, stepTokens: StepBurst}
		w.players[e.id] = e
		w.setLuck(e)
		if a, ok := cl.(interface{ Account() string }); ok {
			e.account = a.Account()
			e.gm = w.GMs["*"] || w.GMs[strings.ToLower(e.account)]
		}
		inv, overflow := splitInventory(c.Items)
		e.inv = inv
		e.pets = parsePets(c.Pets)
		w.stashAdopt(e) // 旧存档角色身上留着的寄放并进账号共用的寄放（stash.go）；要在安置多出的道具之前
		toBag, toPool := w.rescueBagOverflow(e, overflow)
		w.unequipProfession(e)

		e.magic = parseMagic(c.Magic)
		e.addExp = parseAddExp(c.AddExp)
		e.fmc = parseFmChar(c.Family)
		w.psOnLogin(e)                             // 私服：新手礼包、旧宠仓 / 寄售 / 牧场的宠物并进寄放栏
		if n := w.fixStuckAcceptEvents(e); n > 0 { // 旧档：交任务时「进行中」被切换而残留（stuckevents.go）
			w.log.Info("清掉残留的进行中旗标", "char", e.name, "count", n)
		}
		e.sprite = w.equipSprite(e)
		e.fs = fsParty | fsAllServ // 上线时组队开着（_ALWAYS_TEAM_OPEN），交易、名片关着（char.c CHAR_ISTRADE / ISTRADECARD = 0）；星球频道收得到
		cl.Send(&proto.Self{ID: e.id, Name: e.name, Sprite: e.sprite})
		w.famLogin(e) // ACFMCharLogin：F 状态、家族频道
		cl.Send(&proto.Flags{Flags: e.fs})
		cl.Send(w.statusOf(e))
		w.psRestoreDur(e) // 单机版没有耐久：旧存档里磨过的装备补满（crush.go）
		w.sendInventory(e)
		w.loginAttach(e) // CHAR_login：装着的道具执行 attachfunc（太阳神 / 月亮首饰）
		w.sendPets(e)
		w.migrateMergedEra(e) // 3.0、4.0 合并前停在 3.0 的旧档升到 3.0-4.0（era.go）
		w.sendQuests(e)
		w.placeOnFloor(e, c.Floor, c.X, c.Y, c.Dir)
		w.returnAwayPets(e) // 旧存档还在外面的邮件宠物收回
		w.sendEraSyncBanner(e)
		w.syncManorWeek(e, true)
		w.syncSimClanMembers(e, false)
		w.sendOverviewSync(e)
		if toPool > 0 {
			w.sysMsg(e, fmt.Sprintf("【道具栏】道具栏已改为原版 15 格，旧存档多出的 %d 件道具已移进寄放（ESC 随身寄放可取回）。", toPool), colorYellow)
		} else if toBag > 0 {
			w.sysMsg(e, fmt.Sprintf("【道具栏】道具栏已改为原版 15 格，旧存档后两页的 %d 件道具已移到道具栏的空格。", toBag), colorYellow)
		}
		w.log.Info("上线", "char", e.name, "floor", e.floor, "x", e.x, "y", e.y, "gm", e.gm)
	})
}

// hasItemWhere：身上（装备与道具栏）有没有符合条件的道具。
// FriendCard handles original-style name-card exchange. All writes go through the persistent Store.
func (w *World) FriendCard(charID int, cmd string, target int) {
 w.Do(func() {
  e:=w.players[charID]; if e==nil{return}
  ctx:=context.Background()
  fail:=func(msg string){e.client.Send(&proto.FriendCardResult{Cmd:cmd,OK:false,Message:msg})}
  switch cmd {
  case "request":
   if target==charID { fail("不能與自己交換名片");return }
   other:=w.players[target]
   if other==nil || other.floor!=e.floor || !e.visible[target] { fail("請選擇目前視野內的在線玩家");return }
   if err:=w.db.CreateFriendRequest(ctx,int64(charID),int64(target));err!=nil {
    if errors.Is(err,store.ErrExists){fail("已經是名片好友或申請已送出")}else{fail("送出交換名片申請失敗")};return
   }
   if c,ok:=e.client.(interface{ SendFriendCardTo(int64,*proto.FriendCardResult) bool });ok { c.SendFriendCardTo(int64(target),&proto.FriendCardResult{Cmd:"incoming",OK:true,Message:e.name+" 向你提出交換名片"}) }
   e.client.Send(&proto.FriendCardResult{Cmd:cmd,OK:true,Message:"已送出交換名片申請"})
  case "list":
   friends,err:=w.db.ListFriends(ctx,int64(charID));if err!=nil{fail("讀取名片簿失敗");return}
   incoming,err:=w.db.IncomingFriendRequests(ctx,int64(charID));if err!=nil{fail("讀取交換申請失敗");return}
   out:=make([]proto.FriendCardEntry,0,len(friends));for _,f:=range friends{out=append(out,proto.FriendCardEntry{ID:int(f.ID),Name:f.Name,Online:w.players[int(f.ID)]!=nil})}
   req:=make([]proto.FriendCardEntry,0,len(incoming));for _,f:=range incoming{req=append(req,proto.FriendCardEntry{ID:int(f.ID),Name:f.Name,Online:w.players[int(f.ID)]!=nil})}
   e.client.Send(&proto.FriendCardList{Friends:out,Incoming:req})
  case "accept","reject":
   var err error;if cmd=="accept"{err=w.db.AcceptFriendRequest(ctx,int64(charID),int64(target))}else{err=w.db.RejectFriendRequest(ctx,int64(charID),int64(target))}
   if err!=nil{fail("找不到這筆交換申請");return}
   e.client.Send(&proto.FriendCardResult{Cmd:cmd,OK:true,Message:map[bool]string{true:"已交換名片",false:"已拒絕交換名片"}[cmd=="accept"]})
   msg:=e.name+" 已接受你的交換名片申請";if cmd=="reject"{msg=e.name+" 已拒絕你的交換名片申請"};if c,ok:=e.client.(interface{ SendFriendCardTo(int64,*proto.FriendCardResult) bool });ok { c.SendFriendCardTo(int64(target),&proto.FriendCardResult{Cmd:"updated",OK:true,Message:msg}) }
  case "remove":
   if err:=w.db.RemoveFriend(ctx,int64(charID),int64(target));err!=nil{fail("刪除名片失敗");return}
   e.client.Send(&proto.FriendCardResult{Cmd:cmd,OK:true,Message:"已刪除名片"})
   if c,ok:=e.client.(interface{ SendFriendCardTo(int64,*proto.FriendCardResult) bool });ok { c.SendFriendCardTo(int64(target),&proto.FriendCardResult{Cmd:"updated",OK:true,Message:e.name+" 已刪除與你的名片關係"}) }
  default: fail("未知的名片操作")
  }
 })
}

func (w *World) hasItemWhere(e *entity, ok func(*data.ItemDef) bool) bool {
	for _, it := range e.inv {
		if d := w.itemDef(it); d != nil && ok(d) {
			return true
		}
	}
	return false
}

// itemDef 是道具实例的定义（nil 安全）。
func (w *World) itemDef(it *Item) *data.ItemDef {
	if it == nil {
		return nil
	}
	return w.game.Items[it.ID]
}

// dropItemsAtLogout 是 CHAR_dropItemAtLogout：下线时，身上（装备与道具栏）登出消失的道具（ITEM_DROPATLOGOUT）都消失。
func (w *World) dropItemsAtLogout(e *entity) {
	gone := false
	for i, it := range e.inv {
		if d := w.itemDef(it); d != nil && d.DropAtLogout {
			e.inv[i] = nil
			gone = true
		}
	}
	if gone {
		e.char.Items = e.inv.String()
	}
}

// setLuck 是 CHAR_setLuck（上线时）：上次抽运气不是同一个 SA 日（RealTimeToLSTime 的年、日不同）才重抽，
// 运气与抽的时间都存档，所以重新登录不会换运气。
func (w *World) setLuck(e *entity) {
	now := w.now().Unix()
	if e.char.Luck >= 1 && e.char.LuckTime > 0 && saDayOf(e.char.LuckTime) == saDayOf(now) {
		return
	}
	e.char.Luck, e.char.LuckTime = battle.RollLuck(w.rnd), now
	w.saveProgress(e)
}

// saDayOf 是 Unix 秒所在的 SA 日（一天 5400 秒，从 saEra 起算）。
func saDayOf(t int64) int64 {
	d := t - saEra
	if d < 0 {
		return (d - saDay + 1) / saDay
	}
	return d / saDay
}

// Leave 让角色下线并存档。只有当前在线的正是这个连接时才生效：
// 被顶号的旧连接断开时，不能把新连接的角色也带下线。
func (w *World) Leave(charID int, cl Client) {
	w.Do(func() {
		if e := w.players[charID]; e != nil && e.client == cl {
			w.leave(e)
		}
	})
}

func (w *World) leave(e *entity) {
	w.casinoLeave(e) // 游乐场押注是连线内状态：登出后作废，不可重登领取旧局奖金
	e.visualHold = false
	e.stayHoldUntil = time.Time{}
	w.abandonBattle(e) // 先退出战斗：分身与族人助战随本体一起退场（不会只剩分身替他打完）
	w.clearClones(e)
	w.cancelTrade(e)
	w.vendorClear(e)
	w.dropItemsAtLogout(e)
	w.leaveParty(e, true) // _CHAR_logout：CHAR_DischargeParty
	if o := w.followPetOf(e); o != nil {
		w.pickupFollowPet(e, o) // 下线收回溜着的宠物（栏位满了就留在地上，回来还能右键收回）
	}
	w.removeFromFloor(e)
	delete(w.players, e.id)
	w.famLogout(e)
	w.psOnLogout(e) // 私服：下线（现在没有要记的事）
	w.save(e)
	w.saveProgress(e) // 下线时把数值也存一次：登出消失的道具（上面刚拿掉）与还没来得及存的变化都写进去
	w.log.Info("下线", "char", e.name)
}

// ---------------- 玩家指令 ----------------

func (w *World) Move(charID, x, y, dir int) {
	w.Do(func() {
		e := w.players[charID]
		if e == nil {
			return
		}
		if e.fight != nil || e.watch != nil || e.isFollower() || e.trade != nil || e.stall != nil || e.buying != nil {
			// 战斗中（含观战）不能走；队员不能自己走（CHAR_walk_init 只收转身）；交易中不能走；摆摊中、看别人的摊位时也不能走（iOnStreetVendor）
			e.client.Send(&proto.PosCorrect{X: e.x, Y: e.y, Dir: e.dir})
			return
		}
		f := w.game.Floors[e.floor]
		ok := dir >= 0 && dir < 8 && x == e.x && y == e.y && w.takeStepToken(e)
		nx, ny := e.x, e.y
		if ok {
			nx, ny = e.x+MOVE[dir][0], e.y+MOVE[dir][1]
			if e.noclip {
				ok = f != nil && f.In(nx, ny)
			} else {
				ok = w.game.Tiles.Walkable(f, nx, ny)
			}
		}
		if !ok {
			e.client.Send(&proto.PosCorrect{X: e.x, Y: e.y, Dir: e.dir})
			return
		}
		ox, oy := e.x, e.y
		e.x, e.y, e.dir = nx, ny, dir
		e.clearAction()
		if warp, found := w.game.WarpAt(e.floor, nx, ny); found {
			fl, x, y := warp.ToFloor, warp.ToX, warp.ToY
			if warp.Free != "" {
				fl, x, y = w.freeWarpDest(e, warp)
			}
			// 单机私服版本门禁：徒步/脚本踩传送点同样受版本纪元限制，禁止提前跨版本进入高级地图
			if w.eraBlocked(e, fl, "前方区域") {
				e.x, e.y = ox, oy
				e.client.Send(&proto.PosCorrect{X: ox, Y: oy, Dir: e.dir})
				return
			}
			w.placeOnFloor(e, fl, x, y, e.dir)
			return
		}
		w.broadcastMove(e)
		w.partyFollow(e, ox, oy)
		w.petFollowStep(e) // 溜着的宠物跟上来
		e.stay = false     // 走一步就不再原地遇敌（clearStayEncount）
		w.rollEncounter(e)
	})
}

// walkSpeed 是 rules.walkSpeed（没设或不合理就 1）。
func (w *World) walkSpeed() float64 {
	if w.Rules.WalkSpeed <= 0 {
		return 1
	}
	return w.Rules.WalkSpeed
}

// battleSpeedPct 是 rules.battleSpeed 的百分比（BattleStart.speed，客户端 battle.ts 用它加速演出）。
func (w *World) battleSpeedPct() int {
	if w.Rules.BattleSpeed <= 0 {
		return 100
	}
	return int(w.Rules.BattleSpeed*100 + 0.5)
}

// clientStepMs 是客户端自己走一格要用的毫秒数（EnterFloor.step）：原版 260 ms 除以速度倍数。
func (w *World) clientStepMs() int { return int(260/w.walkSpeed() + 0.5) }

// takeStepToken 是简单的令牌桶：平均不快于 MinStepGap / walkSpeed 一步，允许 StepBurst 步的突发。
func (w *World) takeStepToken(e *entity) bool {
	now := w.now()
	if !e.lastStep.IsZero() {
		gap := time.Duration(float64(MinStepGap) / w.walkSpeed())
		e.stepTokens = min(StepBurst, e.stepTokens+float64(now.Sub(e.lastStep))/float64(gap))
	}
	e.lastStep = now
	if e.stepTokens < 1 {
		return false
	}
	e.stepTokens--
	return true
}

func (w *World) Turn(charID, dir int) {
	w.Do(func() {
		e := w.players[charID]
		if e == nil || dir < 0 || dir >= 8 {
			return
		}
		e.dir = dir
		for _, o := range w.floors[e.floor] {
			if o != e && o.client != nil && o.visible[e.id] {
				o.client.Send(&proto.ObjTurn{ID: e.id, Dir: dir})
			}
		}
	})
}

// Talk 与 NPC 对话。规则来自原版：
//   - TownPeople（npc_townpeople.c）：玩家在 NPC 前方 3 格内并面朝它，随机回一句（台词以逗号分隔）
//   - SignBoard（npc_signboard.c）：玩家与告示牌距离不超过 1，弹窗显示全文
//
// 原版要求玩家先面朝 NPC；这里由服务端替玩家转身并广播，省去客户端额外的转向请求。
func (w *World) Talk(charID, npcID int) {
	w.Do(func() {
		p := w.players[charID]
		if p == nil {
			return
		}
		n := w.floors[p.floor][npcID]
		if n != nil && n.ground != nil && n.ground.pet != nil && !p.busy() { // 点地上的宠物：跟它说话（pettalk.go）
			if max(abs(n.x-p.x), abs(n.y-p.y)) <= 1 {
				w.face(p, n)
				w.petTalk(p, n, "")
			}
			return
		}
		if n == nil || n.npc == nil || n.npc.Function == "" || n.hidden() || p.busy() { // 交易、摆摊中不能找 NPC（CHAR_WORKTRADEMODE）
			return
		}
		if w.npcLockedFor(p, n) { // 纪元不够：看不到也说不上话
			return
		}
		dist := max(abs(n.x-p.x), abs(n.y-p.y))
		switch n.npc.Function {
		case "TownPeople":
			if dist > 3 {
				return
			}
			w.face(p, n)
			if n.npc.Text == "" {
				return
			}
			lines := strings.Split(n.npc.Text, ",")
			p.client.Send(&proto.NpcTalk{ID: n.id, Name: n.name, Text: strings.TrimSpace(lines[w.rnd.IntN(len(lines))])})
		case "SignBoard":
			if dist > 1 || n.npc.Text == "" {
				return
			}
			w.face(p, n)
			p.client.Send(&proto.NpcTalk{ID: n.id, Name: n.name, Text: npcText(w.manorText(n.npc.Text)), Window: true}) // 告示牌文字里写成两个字的 \n 是换行
		case "WindowHealer", "Healer":
			if dist > healerRange(n) {
				return
			}
			w.face(p, n)
			w.healerOpen(p, n)
		case "WarpMan":
			if dist > 2 {
				return
			}
			w.face(p, n)
			w.warpmanTalk(p, n, "")
		case "Windowman":
			if dist > 1 {
				return
			}
			w.face(p, n)
			w.windowmanOpen(p, n, 1)
		case "SavePoint":
			if dist > 2 {
				return
			}
			w.face(p, n)
			w.savePointTalk(p, n)
		case "TimeMan":
			if dist > 3 {
				return
			}
			w.face(p, n)
			w.timeManTalk(p, n)
		case "ItemShop":
			if dist > 2 {
				return
			}
			w.face(p, n)
			w.shopTalk(p, n, "")
		case "PoolItemShop":
			if dist > 2 {
				return
			}
			w.face(p, n)
			w.poolShopOpen(p, n)
		case "Dengon":
			if dist > 3 { // DENGONDISTANCE
				return
			}
			w.face(p, n)
			w.dengonOpen(p, n)
		case "Bankman":
			if dist > 1 {
				return
			}
			w.face(p, n)
			w.windowmanOpen(p, n, 1) // NPC_Bankman_selectWindow 与万事通相同
		case "Charm":
			if dist > 2 {
				return
			}
			w.face(p, n)
			w.charmOpen(p, n)
		case "LuckyMan":
			if dist > 2 {
				return
			}
			w.face(p, n)
			w.luckyOpen(p, n)
		case "Duelranking": // NPC_DuelrankingLooked（原版是"看"不是说话，这里点它就算）
			w.duelRankingOpen(p, n)
		case "Janken":
			if dist > 1 {
				return
			}
			w.face(p, n)
			w.jankenOpen(p, n)
		case "ExChangeMan":
			if dist > 2 {
				return
			}
			w.face(p, n)
			w.exchangeTalk(p, n, "")
		case "NPCEnemy":
			if dist > 2 {
				return
			}
			w.face(p, n)
			w.npcEnemyTalk(p, n)
		case "Quiz":
			if dist > 2 {
				return
			}
			w.face(p, n)
			w.quizTalk(p, n)
		case "ItemchangeMan":
			if dist > 2 {
				return
			}
			w.face(p, n)
			w.itemChangeOpen(p, n)
		case "Riderman":
			if dist > 1 {
				return
			}
			w.face(p, n)
			w.windowmanOpen(p, n, 1) // NPC_Riderman_selectWindow(1)
		case "Bus", "Airplane":
			w.busTalk(p, n)
		case "GambleMaster", "PetRaceMaster", "DiceMaster", "GambleBank": // 伊甸游乐场（casino.go）
			w.casinoTalk(p, n, dist)
		case "Transmigration":
			// NPC_TransmigrationTalked：2 格内面对面（服务端替玩家转身）
			if dist > 2 {
				return
			}
			w.face(p, n)
			w.transTalk(p, n)
		case "ManorSman":
			w.manorSmanTalk(p, n)
		case "Scheduleman":
			w.schedulemanTalk(p, n)
		case "FMWarpMan":
			w.fmWarpManTalk(p, n)
		case "FMPKMan":
			w.fmPkManTalk(p, n)
		case "FMPKCallMan":
			w.fmPkCallManTalk(p, n)
		case "Familyman": // NPC_FamilymanLooked
			w.face(p, n)
			w.familymanTalk(p, n)
		case "FmDengon": // _FM_MODIFY 的 NPC_FmDengonLooked 不检查距离；这里照传言板 3 格
			if dist > 3 {
				return
			}
			w.face(p, n)
			w.fmDengonTalk(p)
		case "FmLetter":
			if dist > 1 {
				return
			}
			w.face(p, n)
			w.fmLetterTalk(p, n)
		case "FmHealer":
			if dist > 1 {
				return
			}
			w.face(p, n)
			w.fmHealerTalk(p, n)
		case "PSBasicShop", "PSMidShop", "PSExchange", "PSPetTrain", "PSMMShop", "PSPetEco", "PSBounty", "PSTower", "PSHub", "PSGuild", "PSBlacksmith",
			"PSPKDuelist", "PSPKRef", "PSWildPlayer",
			"PSMatShop", "PSPKShop", "PSQuestShop182", "PSQuestShop25", "PSQuestShop30", "PSQuestShop40", "PSQuestShop56", "PSQuestShop70", "PSQuestShop80":
			if dist > 3 {
				return
			}
			w.face(p, n)
			w.psTalk(p, n)
		case "PetShop":
			if dist > 2 {
				return
			}
			w.face(p, n)
			w.petShopTalk(p, n)
		case "PetSkillShop":
			if dist > 2 {
				return
			}
			w.face(p, n)
			w.petSkillShopOpen(p, n)
		case "Action":
			if dist > 1 {
				return
			}
			w.face(p, n)
			w.actionTalk(p, n)
		}
	})
}

// face 让 p 转向 t（八方向中最接近的一个）并通知周围玩家。
func (w *World) face(p, t *entity) {
	dx, dy := sign(t.x-p.x), sign(t.y-p.y)
	for d, m := range MOVE {
		if m[0] == dx && m[1] == dy && p.dir != d {
			p.dir = d
			for _, o := range w.floors[p.floor] {
				if o.client != nil && (o == p || o.visible[p.id]) {
					o.client.Send(&proto.ObjTurn{ID: p.id, Dir: d})
				}
			}
		}
	}
}

func sign(v int) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

// NpcList 是世界地图要的一层楼全部 NPC 的位置（H5 新增：原版自动地图只画视野内的人）。不限楼层（NPC 站哪里不是秘密），
// 没名字的（传送点 npcgen_warp 等）与按时间消失的不列；巴士 / 飞机列当下的位置。
func (w *World) NpcList(charID, floor int) {
	w.Do(func() {
		e := w.players[charID]
		if e == nil || w.game.Floors[floor] == nil {
			return
		}
		m := &proto.NpcList{Floor: floor, Npcs: []proto.NpcPos{}}
		for _, o := range w.floors[floor] {
			if o.kind == "npc" && o.name != "" && !o.hidden() && !w.npcLockedFor(e, o) {
				m.Npcs = append(m.Npcs, proto.NpcPos{Name: o.name, X: o.x, Y: o.y})
			}
		}
		slices.SortFunc(m.Npcs, func(a, b proto.NpcPos) int { return strings.Compare(a.Name, b.Name) })
		e.client.Send(m)
	})
}

func (w *World) MapReq(charID, floor, x1, y1, x2, y2 int) {
	w.Do(func() {
		e := w.players[charID]
		f := w.game.Floors[floor]
		// 先把座标限制在楼层附近再相减：极端值（±MaxInt）相减会溢出，绕过边长检查后 make 负长度就 panic
		// 不限楼层：世界地图看去过的别层时会补要那一层看过的格子（地图资料不是秘密，一次最多 64×64）
		if e == nil || f == nil || x1 < -MaxMapReq || y1 < -MaxMapReq || x2 > f.W+MaxMapReq || y2 > f.H+MaxMapReq ||
			x2 <= x1 || y2 <= y1 || x2-x1 > MaxMapReq || y2-y1 > MaxMapReq {
			return
		}
		n := (x2 - x1) * (y2 - y1)
		md := &proto.MapData{Floor: floor, X1: x1, Y1: y1, X2: x2, Y2: y2, Tiles: make([]int, n), Objs: make([]int, n)}
		// walk：每格一个字符，'1' 可走、'0' 不可走、'2' 传送点。由服务端按 mapset 规则算好，客户端预判与服务端一致
		walk := make([]byte, n)
		i := 0
		for y := y1; y < y2; y++ {
			for x := x1; x < x2; x++ {
				walk[i] = '0'
				if f.In(x, y) {
					md.Tiles[i], md.Objs[i] = int(f.Tiles[y*f.W+x]), int(f.Objs[y*f.W+x])
					if _, ok := w.game.WarpAt(floor, x, y); ok {
						walk[i] = '2'
					} else if w.game.Tiles.Walkable(f, x, y) {
						walk[i] = '1'
					}
				}
				i++
			}
		}
		md.Walk = string(walk)
		md.Ver = w.floorVer(floor)
		e.client.Send(md)
	})
}

// Chat 发言。color 为原版文字调色 0..9（FONT_PAL_*）；area 为聊天设定里的"音量"1..10（原版 NowMaxVoice）。
// 附近频道按原版 CHAR_Talk 决定听得到的范围：音量 = area-1+句末'!'个数，范围查 chatvol 表；
// 以"..."结尾是悄悄话，只有脚下和面前一格的人听得到。
func (w *World) Chat(charID int, channel, text string, color, area int) {
	w.Do(func() {
		e := w.players[charID]
		if e == nil || text == "" || !utf8.ValidString(text) {
			return
		}
		if utf8.RuneCountInString(text) > MaxChatRunes {
			text = string([]rune(text)[:MaxChatRunes])
		}
		// ESC 菜单与快捷指令（/eo、/qwarp、/clone）不受公屏发言限速影响
		if w.handleStayCmd(e, text) {
			return
		}
		// 发言限速：一个人刷屏会把看得到他的每个人的发送队列塞满（慢的那个会被踢），所以每秒最多几句
		now := w.now()
		if e.chatAt.IsZero() {
			e.chatTokens = chatBurst
		} else {
			e.chatTokens = min(chatBurst, e.chatTokens+now.Sub(e.chatAt).Seconds()*chatPerSecond)
		}
		e.chatAt = now
		if e.chatTokens < 1 {
			w.sysMsg(e, "说话太快了，慢一点。", colorRed)
			return
		}
		e.chatTokens--
		if e.gm && strings.HasPrefix(text, "/") && w.gmCommand(e, text) {
			return
		}
		if w.now().Before(e.muteUntil) {
			w.sysMsg(e, fmt.Sprintf("你被禁言了，还有 %d 分钟。", int(e.muteUntil.Sub(w.now()).Minutes())+1), colorRed)
			return
		}

		if color < 0 || color >= FontPalCount {
			color = 0
		}
		if strings.HasPrefix(text, "/tell ") { // 密语（char_talk.c OneByOneTkChannel，_TELLCHANNEL）
			w.tell(e, strings.TrimSpace(text[len("/tell "):]), color)
			return
		}
		msg := &proto.ChatMsg{Channel: channel, FromID: e.id, From: e.name, Text: text, Color: color}
		switch channel {
		case "world":
			// char_talk.c _THE_WORLD_SEND：间隔 5 秒以上、转生与等级够、声望够（每句扣掉）才说得出去
			now := w.now()
			r := w.Rules
			switch {
			case now.Sub(e.worldSentAt) <= worldChatGap:
				w.sysMsg(e, "每次使用世界频道需间隔五秒才能使用世界频道!", colorRed)
				return
			case e.char.Trans < r.WorldTrans || e.char.Level < r.WorldLevel:
				w.sysMsg(e, "您的转生等级未达到要求,暂不能使用世界频道!", colorRed)
				return
			case e.char.Fame < r.WorldFame:
				w.sysMsg(e, "您的声望不足,暂无法使用世界频道!", colorRed)
				return
			}
			e.char.Fame -= r.WorldFame
			e.worldSentAt = now
			if r.WorldFame > 0 {
				w.saveProgress(e)
			}
			for _, p := range w.players {
				p.client.Send(msg)
			}
		case "allserv":
			// 星球频道（char_talk.c _ALL_SERV_SEND：转生、等级、声望门槛同世界频道的写法；原版经 AC 广播到所有 gmsv，这里是同一进程的所有线路）
			r := w.Rules
			switch {
			case e.char.Trans < r.AllServTrans || e.char.Level < r.AllServLevel:
				w.sysMsg(e, "您的转生等级未达到要求,暂不能使用星球频道!", colorRed)
				return
			case e.char.Fame < r.AllServFame:
				w.sysMsg(e, fmt.Sprintf("您的声望不足%d，无法使用星球频道功能！", r.AllServFame), colorRed)
				return
			}
			e.char.Fame -= r.AllServFame
			if r.AllServFame > 0 {
				w.saveProgress(e)
			}
			// saacproto_AllServSend_recv：所有线路的所有人都收到，颜色随机（rand() % CHAR_COLORNUM）
			msg := &proto.ChatMsg{Channel: "allserv", Text: fmt.Sprintf("[星球%s] %s 说：%s", w.Name, e.name, text), Color: w.rnd.IntN(FontPalCount)}
			w.fam.each(func(o *World) {
				for _, p := range o.players {
					p.client.Send(msg)
				}
			})
		case "family": // 家族频道（客户端的 /FM）
			w.familyChat(e, msg)
		case "party":
			// 队伍频道（CHAR_ISPARTYCHAT）：只有同一队的人听得到，"[队]" 开头（_CHANNEL_MODIFY 的 P|T|）
			if e.party == nil {
				return
			}
			msg.Text = "[队]" + text
			for _, m := range e.party.slots {
				if m != nil {
					m.client.Send(msg)
				}
			}
		default:
			msg.Channel = "near"
			hear := chatHears(e, text, area)
			for _, o := range w.floors[e.floor] {
				if o.client != nil && (o == e || (o.visible[e.id] && hear(o))) {
					o.client.Send(msg)
				}
			}
			w.talkAction(e, text)
			if e.party != nil { // CHAR_Talk：队员不管多远都听得到
				for _, m := range e.party.slots {
					if m != nil && m != e && !(m.floor == e.floor && m.visible[e.id] && hear(m)) {
						m.client.Send(msg)
					}
				}
			}
			// 原版 CHAR_Talk 会把话转给听得到的 NPC（Talked）；用得到说的内容的是带暗语（warp_msg）的传送员和道具店（buy_msg 等）；地上的宠物也听（PET_Talkfunc）
			if e.fight == nil {
				for _, o := range w.floors[e.floor] {
					if o.ground != nil && o.ground.pet != nil && hear(o) { // 地上的宠物（PET_Talkfunc）
						w.petTalk(e, o, text)
						continue
					}
					if o.npc == nil || !hear(o) || e.window != nil && e.window.kind == "shop" {
						continue
					}
					switch {
					case o.npc.Function == "WarpMan" && strings.Contains(o.npc.Arg, "warp_msg"):
						w.warpmanTalk(e, o, text)
					case o.npc.Function == "ItemShop":
						w.shopTalk(e, o, text)
					case o.npc.Function == "ExChangeMan" && strings.Contains(o.npc.Arg, "KeyWord"):
						w.exchangeTalk(e, o, text)
					case o.npc.Function == "Mic":
						w.micTalk(e, o, text)
					}
				}
			}
		}
	})
}

// FontPalCount 原版 FONT_PAL_NUM：可选的文字颜色数。
const FontPalCount = 10

// chatVolumeRange 原版 char_talk.c CHAR_getRangeFromVolume 的 chatvol 表。
var chatVolumeRange = []int{3, 5, 7, 9, 11, 13, 15, 17, 19, 21, 23, 25, 27, 29, 31}

// textVolume 原版 CHAR_getVolume：句末每个'!'加大一级音量，"..."结尾返回 -1（悄悄话）。
func textVolume(s string) int {
	switch {
	case len(s) >= 3 && strings.HasSuffix(s, "..."):
		return -1
	case strings.HasSuffix(s, "."):
		return 0
	}
	return len(s) - len(strings.TrimRight(s, "!"))
}

// chatHears 返回判断某个实体能否听到 e 这句话的函数。
func chatHears(e *entity, text string, area int) func(o *entity) bool {
	if area <= 0 {
		area = 3 // 原版：area 为 0 时按 3
	}
	area = min(area, 10) // 聊天设定的音量 1..10（NowMaxVoice）；再大就是乱送的，下面的下标相加会溢出
	v := textVolume(text)

	if v < 0 {
		fx, fy := e.x+MOVE[e.dir][0], e.y+MOVE[e.dir][1]
		return func(o *entity) bool { return (o.x == e.x && o.y == e.y) || (o.x == fx && o.y == fy) }
	}
	r := chatVolumeRange[min(area-1+v, len(chatVolumeRange)-1)]
	return func(o *entity) bool { return abs(o.x-e.x) <= r && abs(o.y-e.y) <= r }
}

// ReturnHome 回记录点（原版 _CHAR_NEWLOGOUT 的 CharLogout(1)：不下线，传回 CHAR_LASTTALKELDER 的长老位置）。
// 没在记录点登记过时是出生村落的村长家门口。
func (w *World) ReturnHome(charID int) {
	w.Do(func() {
		e := w.players[charID]
		if e == nil {
			return
		}
		// lssproto_CharLogout_recv（flg 1 回记录点，_CHAR_NEWLOGOUT）的检查，照原版的顺序
		h := w.elderPos(e)
		msg := ""
		switch {
		case e.party != nil && h.Floor == 30691: // _NO_TEAMWARP_SKYLAND
			msg = "团队中无法回天空之岛！"
		case e.fight != nil || e.watch != nil:
			msg = "战斗中无法回纪录点！"
		case w.hasItemWhere(e, func(d *data.ItemDef) bool { return d.Type == data.ItemWares }): // _ITEM_CHECKWARES
			msg = "携带货物无法使用。"
		case e.isFollower(): // 队员不能回记录点，队长回就全队一起
			msg = "团队中无法回纪录点！"
		case w.hasItemWhere(e, func(d *data.ItemDef) bool { return d.DropAtLogout }): // _ITEM_CHECKDROPATLOGOUT
			msg = "携带的物品使你无法回纪录点！"
		}
		if msg != "" {
			w.sysMsg(e, msg, colorYellow)
			return
		}
		w.placeOnFloor(e, h.Floor, h.X, h.Y, e.dir)
		if w.PrivateServer {
			// 单机版（用户 2026-11-29 定）：回记录点就把人物的血、气和身上所有宠物的血补满，自动的（跟着回去的分身也一起补）
			w.fullHealPartyWithClones(e)
			w.sysMsg(e, "回到记录点，人物与宠物的体力已补满。", colorYellow)
		}
		w.save(e)
	})
}

// tell 是 OneByOneTkChannel（_CHANNEL_MODIFY）："/tell 名字 内容" 只说给这条线路上叫那个名字的人；对方关了密语频道回"X 关闭了此频道"，
// 双方各看到"你告诉X：…" / "X告诉你：…"（P|M|）。找不到人时的那一句是 H5 加的（原版不回话）。
func (w *World) tell(e *entity, rest string, color int) {
	name, text, ok := strings.Cut(rest, " ")
	text = strings.TrimSpace(text)
	if !ok || name == "" || text == "" {
		w.sysMsg(e, "用法：/tell 名字 内容", colorYellow)
		return
	}
	var to *entity
	for _, p := range w.players {
		if p.name == name {
			to = p
			break
		}
	}
	switch {
	case to == nil:
		w.sysMsg(e, fmt.Sprintf("找不到叫 %s 的人。", name), colorYellow)
	case to == e:
	case to.fs&fsTell == 0:
		w.sysMsg(e, fmt.Sprintf("%s 关闭了此频道", name), color)
	default:
		w.sysMsg(e, fmt.Sprintf("你告诉%s：%s", name, text), color)
		w.sysMsg(to, fmt.Sprintf("%s告诉你：%s", e.name, text), color)
	}
}

// ---------------- 楼层与视野 ----------------

func (w *World) addToFloor(e *entity) {
	if w.floors[e.floor] == nil {
		w.floors[e.floor] = map[int]*entity{}
	}
	w.floors[e.floor][e.id] = e
	if e.ground != nil {
		if w.groundFloors == nil {
			w.groundFloors = map[int]bool{}
		}
		w.groundFloors[e.floor] = true
	}
}

// placeOnFloor 把玩家放到某楼层的某格（上线或传送），发 EnterFloor 并重建视野。
func (w *World) placeOnFloor(e *entity, floor, x, y, dir int) {
	w.stopWatch(e, true) // 被传送走就不看了
	e.stay = false
	e.visualHold = false
	e.stayHoldUntil = time.Time{}
	e.clearAction()
	w.cancelTrade(e)
	w.vendorClear(e)
	w.removeFromFloor(e)
	e.floor, e.x, e.y, e.dir = floor, x, y, dir
	w.addToFloor(e)
	w.recordVisitedFloor(e, floor)
	f := w.game.Floors[floor]
	e.client.Send(&proto.EnterFloor{Floor: floor, Name: f.Name, Palette: f.Palette, Width: f.W, Height: f.H, X: x, Y: y, Dir: dir, Step: w.clientStepMs(), MapVer: w.floorVer(floor), Bgm: f.DefaultBGM})
	e.visible = map[int]bool{}
	w.refreshView(e)
	w.announce(e)
	w.petFollowWarp(e) // 溜着的宠物传到同一格
	w.refreshQuests(e) // 阶段指引有的看所在楼层（打赢头目被送到下一层之类），换楼层后指引跟着变
	switch {
	case e.isLeader() && !w.partyWarping:
		// 队长传送时队员传到同一格（EVENT_onWarpNPC、MAPPOINT_MapWarpHandle、回记录点都是全队一起）
		w.partyWarping = true
		for _, m := range e.party.slots[1:] {
			if m != nil && m.fight == nil {
				if need, locked := w.eraLocked(m, floor); locked {
					w.leaveParty(m, true)
					if eraBeyondCap(need) {
						w.sysMsg(m, "【未开放】目标区域还没有开放，已自动脱离队伍。", colorRed)
					} else {
						w.sysMsg(m, fmt.Sprintf("【版本门禁】目标区域属于 %s 内容，你的版本进度未解锁，已自动脱离队伍。", eraShortLabel(need)), colorRed)
					}
					continue
				}
				w.placeOnFloor(m, floor, x, y, dir)
			}
		}
		w.partyWarping = false
	case e.isFollower() && !w.partyWarping:
		w.leaveParty(e, true) // 队员自己被传走就离队（原版留在队伍里但跟不上）
	}
}

// removeFromFloor 从当前楼层移除，并让看得到它的玩家删掉它。
func (w *World) removeFromFloor(e *entity) {
	for _, o := range w.floors[e.floor] {
		if o != e && o.client != nil && o.visible[e.id] {
			delete(o.visible, e.id)
			o.client.Send(&proto.ObjDisappear{IDs: []int{e.id}})
		}
	}
	delete(w.floors[e.floor], e.id)
}

func near(a, b *entity) bool {
	return a.floor == b.floor && !a.hidden() && !b.hidden() && abs(a.x-b.x) <= ViewRadius && abs(a.y-b.y) <= ViewRadius
}

// canSee 判断 viewer 能否看到 target：单机版本门禁下，高版本资料目录的 NPC（npcera.go，例如渔村的 4.0 伐木任务「弗斯温蒂」）
// 与 7.5 雷尔任务 NPC「风精灵」仅在玩家推进到对应版本纪元后才显现（原版单元测试 PrivateServer=false 不受影响）。
func (w *World) canSee(viewer, target *entity) bool {
	if !near(viewer, target) {
		return false
	}
	if w.PrivateServer && viewer.kind == "player" && !viewer.isClone && target.npc != nil && target.floor == 2000 {
		if target.name == "风精灵" && w.getEra(viewer) < Era70 {
			return false
		}
	}
	if target.npc != nil && w.npcLockedFor(viewer, target) { // 高版本资料目录的 NPC（npcera.go）
		return false
	}
	return true
}

// noView：分身（含族人助战）与巴士没有自己的画面（client 是 nopClient），不维护视野表、也不收别人的出现与移动。
func (e *entity) noView() bool { return e.isClone || e.bus != nil }

// refreshView 重新计算 e 能看到的实体，发出增减。
func (w *World) refreshView(e *entity) {
	if e.noView() {
		return
	}
	appear := []proto.ObjInfo{}
	gone := []int{}
	for _, o := range w.floors[e.floor] {
		if o == e {
			continue
		}
		in := w.canSee(e, o)
		if in && !e.visible[o.id] {
			e.visible[o.id] = true
			appear = append(appear, o.info())
		} else if !in && e.visible[o.id] {
			delete(e.visible, o.id)
			gone = append(gone, o.id)
		}
	}
	for id := range e.visible {
		if o := w.floors[e.floor][id]; o == nil {
			delete(e.visible, id)
			gone = append(gone, id)
		}
	}
	if len(appear) > 0 {
		e.client.Send(&proto.ObjAppear{Objs: appear})
	}
	if len(gone) > 0 {
		e.client.Send(&proto.ObjDisappear{IDs: gone})
	}
}

// announce 让附近的其他玩家看到 e（新出现）。
func (w *World) announce(e *entity) {
	for _, o := range w.floors[e.floor] {
		if o != e && o.client != nil && !o.noView() && w.canSee(o, e) && !o.visible[e.id] {
			o.visible[e.id] = true
			o.client.Send(&proto.ObjAppear{Objs: []proto.ObjInfo{e.info()}})
		}
	}
}

// broadcastMove 在 e 走了一步之后：更新它自己的视野，并通知其他玩家（移动 / 出现 / 消失）。
func (w *World) broadcastMove(e *entity) {
	if e.client != nil { // 溜着的宠物没有自己的画面
		w.refreshView(e)
	}
	for _, o := range w.floors[e.floor] {
		if o == e || o.client == nil || o.noView() {
			continue
		}
		in := near(o, e)
		switch {
		case in && o.visible[e.id]:
			o.client.Send(&proto.ObjMove{ID: e.id, X: e.x, Y: e.y, Dir: e.dir})
		case in:
			o.visible[e.id] = true
			o.client.Send(&proto.ObjAppear{Objs: []proto.ObjInfo{e.info()}})
		case o.visible[e.id]:
			delete(o.visible, e.id)
			o.client.Send(&proto.ObjDisappear{IDs: []int{e.id}})
		}
	}
}

// ---------------- 存档 ----------------

// save 在后台写库，不阻塞世界协程。
func (w *World) save(e *entity) {
	if e == nil || e.isClone {
		return
	}
	id, fl, x, y, d := e.char.ID, e.floor, e.x, e.y, e.dir
	w.enqueue(fmt.Sprintf("pos:%d", id), func() { w.write(id, fl, x, y, d) })
}

// enqueue 把一笔写库排进存档队列；同一个 key 还在排队时只换成最新的 job（合并），所以每个 key 在队列里顶多一笔。
func (w *World) enqueue(key string, job func()) {
	w.saveMu.Lock()
	if w.saveLatest == nil {
		w.saveLatest = map[string]func(){}
	}
	_, queued := w.saveLatest[key]
	w.saveLatest[key] = job
	w.saveMu.Unlock()
	if queued {
		return
	}
	w.saves <- func() {
		w.saveMu.Lock()
		j := w.saveLatest[key]
		delete(w.saveLatest, key)
		w.saveMu.Unlock()
		if j != nil {
			j()
		}
	}
}

func (w *World) write(id int64, fl, x, y, d int) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := w.db.SavePosition(ctx, id, fl, x, y, d); err != nil {
		w.log.Error("存档失败", "char", id, "err", err)
	}
}

func (w *World) saveAll() {
	for _, e := range w.players {
		w.save(e)
	}
}

// SaveAll 把在线角色当前的位置与数值排进存档队列（定时备份前用；之后再 Flush 等它写完）。
func (w *World) SaveAll() {
	w.Do(func() {
		w.saveAll()
		for _, e := range w.players {
			w.saveProgress(e)
		}
	})
}

// Flush 等存档队列里排在前面的写入都做完（换线路重登前要等旧线路存完，不然读到旧存档）。
func (w *World) Flush(timeout time.Duration) bool {
	done := make(chan struct{})
	select {
	case w.saves <- func() { close(done) }:
	case <-time.After(timeout):
		return false
	}
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

// Online 返回在线人数（调试用）。
func (w *World) Online() (n int) {
	w.Do(func() { n = len(w.players) })
	return
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
