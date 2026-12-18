package battle

import (
	"math/rand/v2"
	"os"
	"testing"

	"sa/server/internal/data"
)

func rnd(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, 7)) }

func player(slot int) *Fighter {
	// 建角 8/6/4/2 点：HP 44、攻 7、防 5、速 2
	d := Derive(800, 600, 400, 200)
	return &Fighter{Slot: slot, Name: "p", Level: 1, HP: d.HP, MaxHP: d.HP, MP: 100, MaxMP: 100,
		Atk: d.Atk, Def: d.Def, Quick: d.Quick, Attr: [4]int{50, 50, 0, 0}, Luck: 1, Player: true,
		Base: [4]float64{800, 600, 400, 200}}
}

func TestDerive(t *testing.T) {
	d := Derive(800, 600, 400, 200)
	if d.HP != 44 || d.Atk != 7 || d.Def != 5 || d.Quick != 2 {
		t.Fatalf("换算不对：%+v", d)
	}
}

func TestAttrAdjust(t *testing.T) {
	none := [4]int{}
	// 无属性打无属性：AJ_SAME，伤害不变
	if got := attrAdjust(none, none, 100); got != 100 {
		t.Fatalf("无打无应为 100，得 %d", got)
	}
	// 纯火打纯风：1.5 倍；纯火打纯水：0.6 倍
	fire, wind, water := [4]int{0, 0, 100, 0}, [4]int{0, 0, 0, 100}, [4]int{0, 100, 0, 0}
	if got := attrAdjust(fire, wind, 100); got != 150 {
		t.Fatalf("火打风应为 150，得 %d", got)
	}
	if got := attrAdjust(fire, water, 100); got != 60 {
		t.Fatalf("火打水应为 60，得 %d", got)
	}
}

func TestGuardReducesDamage(t *testing.T) {
	b := New(rnd(1))
	a := &Fighter{Slot: 10, Level: 5, HP: 100, MaxHP: 100, Atk: 60, Def: 10, Quick: 10}
	d := player(0)
	d.HP, d.MaxHP = 1000, 1000
	d.guard = true
	sum := 0
	for i := 0; i < 200; i++ {
		e, _ := b.attackOnce(a, d, attackOpts{}, false)
		if e.Result == Dodge {
			t.Fatal("防御中不应闪避")
		}
		sum += e.Damage
	}
	b2 := New(rnd(1))
	d.guard, d.HP = false, 100000
	sum2 := 0
	for i := 0; i < 200; i++ {
		e, _ := b2.attackOnce(a, d, attackOpts{}, false)
		sum2 += e.Damage
	}
	if sum*2 > sum2 {
		t.Fatalf("防御后伤害应明显减少：防御 %d，不防御 %d", sum, sum2)
	}
}

func TestTurnAndOutcome(t *testing.T) {
	b := New(rnd(3))
	p := player(0)
	p.Atk = 200 // 一击必杀
	b.Add(p)
	e := &Fighter{Slot: EnemySlot(0), Name: "e", Level: 1, HP: 5, MaxHP: 5, Atk: 1, Def: 1, Quick: 1, Tactics: "at:1;1;1"}
	b.Add(e)
	var ev []Event
	for i := 0; i < 10; i++ {
		ev = b.Resolve(map[int]Command{0: {Kind: Attack, Target: e.Slot}})
		if over, _ := b.Over(); over {
			break
		}
	}
	over, win := b.Over()
	if !over || win != 0 {
		t.Fatalf("应打赢：%v %d %+v", over, win, ev)
	}
}

func TestEscapeAndTimeout(t *testing.T) {
	b := New(rnd(5))
	p := player(0)
	p.Luck = 5 // 运气 5：95% 逃跑
	b.Add(p)
	b.Add(&Fighter{Slot: EnemySlot(0), Level: 1, HP: 50, MaxHP: 50, Atk: 1, Def: 1, Quick: 1, Tactics: "gu:1"})
	ok := false
	for i := 0; i < 5 && !ok; i++ {
		for _, e := range b.Resolve(map[int]Command{0: {Kind: Escape}}) {
			if e.Actor == 0 && e.Kind == Escape && e.OK {
				ok = true
			}
		}
	}
	if !ok || !p.Escaped {
		t.Fatal("运气 5 应能逃掉")
	}
	if over, win := b.Over(); !over || win != 1 {
		t.Fatal("玩家逃掉后战斗结束（己方没赢）")
	}
	// 没给指令的玩家当作 None
	b2 := New(rnd(6))
	b2.Add(player(0))
	b2.Add(&Fighter{Slot: EnemySlot(0), Level: 1, HP: 50, MaxHP: 50, Tactics: "gu:1"})
	if ev := b2.Resolve(nil); len(ev) == 0 || ev[0].Kind != None && ev[1].Kind != None {
		t.Fatalf("超时应为 None：%+v", ev)
	}
}

func TestEnemyAITargetsPlayer(t *testing.T) {
	b := New(rnd(9))
	b.Add(player(0))
	e := &Fighter{Slot: EnemySlot(0), Tactics: "at:1;2;3|gu:0|es:0", HP: 1}
	b.Add(e)
	for i := 0; i < 20; i++ {
		if c := b.enemyAI(e); c.Kind != Attack || c.Target != 0 {
			t.Fatalf("应攻击玩家：%+v", c)
		}
	}
}

func TestKillExp(t *testing.T) {
	if KillExp(30, 10, 8) != 30 || KillExp(30, 20, 5) != 30*5/15 || KillExp(30, 40, 5) != 1 {
		t.Fatal("经验递减不符合原版")
	}
}

func TestPickEnemiesFromRealData(t *testing.T) {
	const dir = "../../../gamedata"
	if _, err := os.Stat(dir); err != nil {
		t.Skip("没有原版数据")
	}
	bd, err := data.LoadBattle(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(bd.Areas) < 1000 || len(bd.Groups) < 600 || len(bd.Enemies) < 2000 || len(bd.Temps) < 1000 {
		t.Fatalf("数据数量不对：区域 %d 队伍 %d 敌人 %d 模板 %d", len(bd.Areas), len(bd.Groups), len(bd.Enemies), len(bd.Temps))
	}
	if bd.NextLevelExp(1) != 2 || bd.NextLevelExp(2) != 6 || bd.NextLevelExp(0) != 0 {
		t.Fatalf("exp.txt：1 级升 2 级应需 2（第 2 行）、2 升 3 要 6，得 %d", bd.NextLevelExp(1))
	}
	r := rnd(11)
	tried := 0
	for i := range bd.Areas {
		a := &bd.Areas[i]
		if a.ZOrder <= 0 {
			continue
		}
		specs := PickEnemies(bd, a, r, nil)
		if len(specs) == 0 {
			continue
		}
		tried++
		if len(specs) > a.EnemyMax {
			t.Fatalf("区域 %d 出了 %d 只，超过上限 %d", a.Index, len(specs), a.EnemyMax)
		}
		for j, s := range specs {
			if j >= 5 && s.Temp.Size == 1 {
				t.Fatalf("区域 %d：大型敌人排在第 %d 只（应只站前排）", a.Index, j+1)
			}
			f := NewEnemy(s, EnemySlot(j), bd.Skills, r)
			if f.HP <= 0 || f.Sprite < 100000 || f.Level < s.Enemy.LvMin || f.Level > s.Enemy.LvMax || f.Exp < 0 {
				t.Fatalf("敌人数据不对：%+v", f)
			}
		}
	}
	if tried < 500 {
		t.Fatalf("能出敌人的区域太少：%d", tried)
	}
	// 萨姆吉尔村外（floor 100）应该有遇敌区域，敌人是乌力一类的低级怪
	if a := bd.AreaAt(100, 650, 450); a == nil {
		t.Fatal("floor 100 (650,450) 应在遇敌区域内")
	}

	// 驗證薩姆吉爾村外圍（區域 21、22、23）抽樣敵人等級。
	// 透過多次抽樣確保所有抽出之敵人等級上限皆不超過 10 級，防止新手村周邊混入高等怪。
	for _, areaIdx := range []int{21, 22, 23} {
		var targetArea *data.EncountArea
		for i := range bd.Areas {
			if bd.Areas[i].Index == areaIdx {
				targetArea = &bd.Areas[i]
				break
			}
		}
		if targetArea == nil {
			t.Fatalf("未找到區域 %d", areaIdx)
		}
		for sample := 0; sample < 100; sample++ {
			specs := PickEnemies(bd, targetArea, r, nil)
			for _, s := range specs {
				if s.Enemy.LvMax > 10 {
					t.Fatalf("薩村外圍區域 %d 出現高等怪（ID: %d, LvMax: %d > 10）",
						areaIdx, s.Enemy.ID, s.Enemy.LvMax)
				}
			}
		}
	}
}

// 击飞（gmsv BATTLE_DamageSub 的 IsUltimate）：一下 ≥ 最大 HP × 1.2 + 20 直接击飞（2）；
// 只有 HP 打穿 0 的溢出伤害才累计，累计到门槛击飞（1）；活着挨打不累计；雷尔不会被击飞。
func TestUltimate(t *testing.T) {
	b := New(rnd(2))
	a := &Fighter{Slot: 10, Level: 50, HP: 1000, MaxHP: 1000, Atk: 100000, Quick: 10}
	d := player(0)
	d.HP, d.MaxHP = 500, 500
	e, _ := b.attackOnce(a, d, attackOpts{}, false)
	if e.Fly != 2 || !e.Dead || !d.Flown || d.HP != 0 {
		t.Fatalf("一下超过 1.2 倍最大 HP 应直接击飞：%+v flown=%v", e, d.Flown)
	}
	// 活着挨打：HP 很厚、每下都打不穿，挨再多也不累计、不击飞
	a.Atk = 150
	d = player(0)
	d.HP, d.MaxHP, d.Def = 100000, 1000, 0
	for i := 0; i < 60; i++ {
		if e, _ := b.attackOnce(a, d, attackOpts{}, false); e.Fly != 0 {
			t.Fatalf("活着挨打不该累计击飞：第 %d 下 %+v", i, e)
		}
	}
	if d.ultimate != 0 || d.Flown {
		t.Fatalf("活着挨打不累计：ultimate=%d flown=%v", d.ultimate, d.Flown)
	}
	// 打穿 0 之后的溢出伤害累计：倒地的单位继续挨打（例如合击后几下）累计到门槛就击飞
	d = player(0)
	d.HP, d.MaxHP, d.Def = 10, 1000, 0
	fly, hits := 0, 0
	for ; hits < 200 && fly == 0; hits++ {
		e, _ := b.attackOnce(a, d, attackOpts{}, false)
		fly = e.Fly
	}
	if fly != 1 || !d.Flown || d.HP != 0 || hits < 2 {
		t.Fatalf("溢出伤害累计到了应击飞（1）：fly=%d flown=%v hp=%d hits=%d", fly, d.Flown, d.HP, hits)
	}
	ler := player(0)
	ler.Sprite, ler.HP, ler.MaxHP = 101813, 500, 500
	a.Atk = 100000
	if e, _ := b.attackOnce(a, ler, attackOpts{}, false); e.Fly != 0 || ler.Flown {
		t.Fatalf("雷尔不该被击飞：%+v", e)
	}
}

// BATTLE_GuardAdjust：防御有 25% 机会完全挡掉（AllGuard），其余按 10%..50% 减伤。
func TestGuardAdjustOriginal(t *testing.T) {
	b := New(rnd(5))
	zero, other := 0, 0
	for i := 0; i < 4000; i++ {
		switch got := b.guardAdjust(1000); got {
		case 0:
			zero++
		case 100, 200, 300, 400, 500:
			other++
		default:
			t.Fatalf("防御减伤只该是 0/10/20/30/40/50%%：%d", got)
		}
	}
	if zero < 800 || zero > 1200 {
		t.Fatalf("完全挡掉的机率应约 25%%：%d/4000", zero)
	}
	// 走完整一下攻击：防御中会出现 AllGuard
	a := &Fighter{Slot: 10, Level: 5, HP: 100, MaxHP: 100, Atk: 60, Def: 10, Quick: 10}
	d := player(0)
	d.HP, d.MaxHP, d.guard = 100000, 100000, true
	all := 0
	for i := 0; i < 200; i++ {
		if e, _ := b.attackOnce(a, d, attackOpts{}, false); e.Result == AllGuard {
			all++
			if e.Damage != 0 {
				t.Fatalf("完全格挡应 0 伤害：%+v", e)
			}
		}
	}
	if all == 0 {
		t.Fatal("防御 200 下一次都没完全挡掉")
	}
}

// rules.enemyGuardRate：敌人选防御的权重乘上倍率；NoEnemyGuard 完全不防御。
func TestEnemyGuardScale(t *testing.T) {
	count := func(scale float64, none bool) int {
		b := New(rnd(9))
		b.GuardScale, b.NoEnemyGuard = scale, none
		f := &Fighter{Slot: EnemySlot(0), Tactics: "at:10;1;1,gu:10"}
		b.Add(player(0))
		n := 0
		for i := 0; i < 2000; i++ {
			if b.enemyAI(f).Kind == Guard {
				n++
			}
		}
		return n
	}
	full, half, none := count(1, false), count(0.5, false), count(0, true)
	if none != 0 || half*10 > full*8 || half*10 < full*4 {
		t.Fatalf("防御次数：原版 %d、0.5 倍 %d、不防御 %d", full, half, none)
	}
}

// 队伍的出现道具 / 不出现道具（ENEMY_getEnemy 的 GROUP_APPEARBYITEMID / NOTAPPEARBYITEMID）：
// 宝珠地（队伍 711）要带结晶石 2764 才出现；逃走鲁尼帖斯（605）带着雅哈奴的日记 2698 就不出现。
func TestPickEnemiesByItem(t *testing.T) {
	const dir = "../../../gamedata"
	if _, err := os.Stat(dir); err != nil {
		t.Skip("没有原版数据")
	}
	bd, err := data.LoadBattle(dir)
	if err != nil {
		t.Fatal(err)
	}
	appear, hide := bd.Groups[711], bd.Groups[605]
	if appear == nil || appear.AppearItem != 2764 || hide == nil || hide.HideItem != 2698 {
		t.Fatalf("队伍数据不对：%+v %+v", appear, hide)
	}
	r := rnd(5)
	area := func(g int) *data.EncountArea {
		return &data.EncountArea{EnemyMax: 5, Groups: []int{g}, GroupProbs: []int{100}}
	}
	carry := func(id int) func(int) bool { return func(x int) bool { return x == id } }
	if len(PickEnemies(bd, area(711), r, nil)) != 0 || len(PickEnemies(bd, area(711), r, carry(1))) != 0 {
		t.Error("没带结晶石不应遇到宝珠")
	}
	if len(PickEnemies(bd, area(711), r, carry(2764))) == 0 {
		t.Error("带着结晶石应遇到宝珠")
	}
	if len(PickEnemies(bd, area(605), r, nil)) == 0 || len(PickEnemies(bd, area(605), r, carry(2698))) != 0 {
		t.Error("逃走鲁尼帖斯应在带着日记时不出现、没带时出现")
	}
}

// 光/镜/守互斥：后施放必须清掉前一个，不得叠加。
func TestMagicDefMutualExclusion(t *testing.T) {
	f := player(0)
	setMagicDef(f, "吸 turn 2")
	if f.Absorb != 2 || f.Reflect != 0 || f.Vanish != 0 {
		t.Fatalf("光之精灵应只设 Absorb：%d/%d/%d", f.Absorb, f.Reflect, f.Vanish)
	}
	setMagicDef(f, "反 turn 1")
	if f.Absorb != 0 || f.Reflect != 1 || f.Vanish != 0 {
		t.Fatalf("镜之精灵应顶掉光之精灵：%d/%d/%d", f.Absorb, f.Reflect, f.Vanish)
	}
	setMagicDef(f, "无 turn 3")
	if f.Absorb != 0 || f.Reflect != 0 || f.Vanish != 3 {
		t.Fatalf("守护精灵应顶掉镜之精灵：%d/%d/%d", f.Absorb, f.Reflect, f.Vanish)
	}
}

// 合击队列连续性 & 全员击杀经验：
// 1) 同敏人宠连续相邻打同一目标时触发合击，且目标阵亡时人宠均记录在 CoopKillers；
// 2) 中间夹着敌方高速单位插队时，严格打断合击链。
func TestCoopContiguousQueueAndExp(t *testing.T) {
	// 场景 1：连续相邻合击并击杀
	b := New(rnd(7))
	p := player(0)
	p.Atk, p.Quick = 300, 100
	p.Ride = &Mount{Name: "蓝雷", Level: 50, HP: 500, MaxHP: 500, Atk: 100, Def: 100, Quick: 100}
	pet := &Fighter{Slot: 5, Name: "红人龙", Pet: true, Level: 50, HP: 500, MaxHP: 500, Atk: 300, Quick: 100, Loyalty: 100}
	e := &Fighter{Slot: 15, Name: "乌力", Level: 10, HP: 50, MaxHP: 50, Def: 1, Quick: 10}
	b.Add(p)
	b.Add(pet)
	b.Add(e)
	ev := b.Resolve(map[int]Command{
		0: {Kind: Attack, Target: 15},
		5: {Kind: Attack, Target: 15},
	})
	coopHits := 0
	for _, x := range ev {
		if x.Coop > 0 {
			coopHits++
		}
	}
	if coopHits != 2 {
		t.Fatalf("同敏人宠连续打同一目标应触发 2 人合击，实际 coopHits=%d", coopHits)
	}
	if !e.KilledBySlot(0) || !e.KilledBySlot(5) || !e.KilledRideBy(0) {
		t.Fatalf("合击击杀后人(0)、宠(5)及骑宠均应计入击杀经验：KilledBy=%d CoopKillers=%b RideMask=%b", e.KilledBy, e.CoopKillers, e.CoopRideMask)
	}

	// 场景 2：中间夹着敌方插队，严禁跨敌合击
	b2 := New(rnd(7))
	p1 := player(0)
	p1.Atk, p1.Quick = 50, 200
	p2 := &Fighter{Slot: 5, Name: "慢宠", Pet: true, Level: 50, HP: 500, MaxHP: 500, Atk: 50, Quick: 40, Loyalty: 100}
	midEnemy := &Fighter{Slot: 15, Name: "插队怪", Level: 50, HP: 900, MaxHP: 900, Atk: 10, Def: 10, Quick: 120}
	b2.Add(p1)
	b2.Add(p2)
	b2.Add(midEnemy)
	ev2 := b2.Resolve(map[int]Command{
		0: {Kind: Attack, Target: 15},
		5: {Kind: Attack, Target: 15},
	})
	for _, x := range ev2 {
		if x.Coop > 0 {
			t.Fatalf("中间有敌方单位插队时不应触发跨敌合击：%+v", x)
		}
	}
}

// 骑宠放精灵咒术偏重人敏（80% 人敏 + 20% 骑宠敏），而非近战的 20% 人敏 + 80% 骑宠敏。
func TestRideMagicQuick(t *testing.T) {
	f := player(0)
	f.Quick = 200
	f.Ride = &Mount{Name: "低敏雷龙", HP: 500, MaxHP: 500, Quick: 50}
	if got := f.rideQuick(); got != 80 {
		t.Fatalf("近战骑敏应为 80，实际 %v", got)
	}
	if got := f.rideMagicQuick(); got != 170 {
		t.Fatalf("精灵咒术骑敏应为 170，实际 %v", got)
	}
}

// 复活（咒术 / 道具 MAGIC_Ressurect、敌人 ENEMYSKILL_ReLife）清掉击杀记录：再被打倒时经验照新的击杀者算。
func TestReviveClearsKill(t *testing.T) {
	dead := func(f *Fighter) {
		f.HP, f.KilledBy, f.KilledRide, f.CoopKillers, f.CoopRideMask = 0, 3, true, 1<<3|1<<4, 1<<3
	}
	b := New(rnd(4))
	p := player(0)
	b.Add(p)
	ally := player(1)
	b.Add(ally)
	dead(ally)
	var ev []Event
	b.magicRessurect(p, Command{Kind: Magic, Target: 1, Magic: &data.Magic{Name: "复活", Func: "MAGIC_Ressurect", Option: "0", Idx: -1}}, &ev)
	if ally.HP <= 0 || ally.KilledBy != -1 || ally.KilledRide || ally.CoopKillers != 0 || ally.CoopRideMask != 0 {
		t.Fatalf("咒术复活应清掉击杀记录：hp=%d by=%d ride=%v coop=%b/%b", ally.HP, ally.KilledBy, ally.KilledRide, ally.CoopKillers, ally.CoopRideMask)
	}
	// 敌人复活技
	e1 := enemy(EnemySlot(0), "")
	e2 := enemy(EnemySlot(1), "")
	b.Add(e1)
	b.Add(e2)
	dead(e2)
	ev = nil
	b.support(e1, Command{Kind: Revive, Target: -1}, &ev)
	if e2.HP <= 0 || e2.KilledBy != -1 || e2.CoopKillers != 0 {
		t.Fatalf("敌人复活应清掉击杀记录：hp=%d by=%d coop=%b", e2.HP, e2.KilledBy, e2.CoopKillers)
	}
}
