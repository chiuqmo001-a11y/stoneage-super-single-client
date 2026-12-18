package world

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"sa/server/internal/battle"
	"sa/server/internal/data"
)

// 悬赏讨伐的强度（2026-11-28 用户定：每日丙档、每周比丙更难的丁档；头目不逃跑）与跨零点领奖。

var bountyTestEsRe = regexp.MustCompile(`es:(\d+)`)

// bountyTestEs 行动方针里所有逃跑权重（es）的第一项。
func bountyTestEs(tactics string) []int {
	var out []int
	for _, m := range bountyTestEsRe.FindAllStringSubmatch(tactics, -1) {
		n, _ := strconv.Atoi(m[1])
		out = append(out, n)
	}
	return out
}

var bountyAllEras = []int{Era25, Era40, Era50, Era60, Era70, Era80, EraCleared}

// 每日 / 每周的 k 表：每日是丙档（报告 5.2 节的值），每周更难，所有纪元都有值。
func TestBountyFightKTable(t *testing.T) {
	dailyWant := map[int]float64{Era25: 11.5, Era40: 5.2, Era50: 7.75, Era60: 5.0, Era70: 6.5, Era80: 3.7, EraCleared: 4.1}
	for _, era := range bountyAllEras {
		ks, ok := bountyFightK[era]
		if !ok {
			t.Fatalf("era=%d k 表缺这一格", era)
		}
		if ks[0] != dailyWant[era] {
			t.Errorf("era=%d 每日 k 应是丙档 %.2f，得到 %.2f", era, dailyWant[era], ks[0])
		}
		if ks[1] <= ks[0] {
			t.Errorf("era=%d 每周（丁档）要比每日（丙档）更难：每周 k=%.2f 每日 k=%.2f", era, ks[1], ks[0])
		}
		if bountyKFor(era, false) != ks[0] || bountyKFor(era, true) != ks[1] {
			t.Errorf("era=%d bountyKFor 要取表里的值", era)
		}
	}
	// Era30 当 Era40；表外的大纪元取最高一档
	if bountyKFor(Era30, false) != bountyFightK[Era40][0] {
		t.Error("Era30 应当 Era40")
	}
}

// 讨伐阵容（2026-11-30 用户定）：讨伐自己的阵容表，各 5 只；等级沿用旧阵容（2.5 = 试炼之塔 10 层，其余 = 晋级终章），8.0 通关借用 8.0 的。
// 阵型规整：第 1 只（正中间）是头目，第 2、3 只（两边）、第 4、5 只（最外面）各是一对（同一种，或同一系的两种）。
func TestBountyFightLineup(t *testing.T) {
	w, _, _ := setup(t)
	bd := w.game.Battle
	_, lv, eids := bountyFightLineup(Era25)
	if lv != 85 || fmt.Sprint(eids) != "[1404 352 351 350 350]" {
		t.Errorf("2.5 应是暴龙军团（中间帖拉所伊朵，两边巴朵兰恩、左迪洛斯，最外面两只奥卡洛斯），等级 Lv85：Lv%d %v", lv, eids)
	}
	names := func(eids []int) (out []string) {
		for _, id := range eids {
			en := bd.Enemies[id]
			if en == nil || bd.Temps[en.TempNo] == nil {
				t.Fatalf("敌人 %d 不在资料里", id)
			}
			out = append(out, bd.Temps[en.TempNo].Name)
		}
		return out
	}
	if got := strings.Join(names(eids), ","); got != "帖拉所伊朵,巴朵兰恩,左迪洛斯,奥卡洛斯,奥卡洛斯" {
		t.Errorf("2.5 阵容的名字：%s", got)
	}
	for _, era := range []int{Era25, Era40, Era50, Era60, Era70, Era80} {
		title, lv, eids := bountyFightLineup(era)
		refLv, refEids := bountyStrengthRef(era)
		if lv != refLv || len(eids) != 5 || len(refEids) != 5 {
			t.Errorf("era=%d 等级沿用旧阵容、各 5 只：Lv%d（旧 %d）%v", era, lv, refLv, eids)
		}
		if title == "" || strings.Contains(title, "终章") || strings.Contains(title, "·") {
			t.Errorf("era=%d 阵容名不带前缀：%q", era, title)
		}
		n := names(eids)
		// 头目只有一只，站正中间（不和两边重复）
		for _, x := range n[1:] {
			if x == n[0] && era != Era40 { // 3.0-4.0 的头目是神圣斑尼迪克，两边没有同名的；其余纪元也一样，这里一并查
				t.Errorf("era=%d 中间的头目 %s 不该又出现在两边：%v", era, n[0], n)
			}
		}
	}
	if era40 := names(bountyLineups[Era40].EIDs); era40[0] != "神圣斑尼迪克" || era40[3] != era40[4] {
		t.Errorf("3.0-4.0：中间神圣斑尼迪克，最外面两只同一种：%v", era40)
	}
	t8, lv8, e8 := bountyFightLineup(Era80)
	tc, lvc, ec := bountyFightLineup(EraCleared)
	if t8 != tc || lv8 != lvc || fmt.Sprint(e8) != fmt.Sprint(ec) {
		t.Error("8.0 通关借用 8.0 的阵容")
	}
	// 旧阵容（定强度用）没变：2.5 = 原 Lv85 五只暴龙雷龙参考阵，其余 = 晋级终章
	if refLv, ref := bountyStrengthRef(Era25); refLv != 85 || fmt.Sprint(ref) != "[352 351 330 333 352]" {
		t.Errorf("2.5 的强度基准应保持原 Lv85 暴龙雷龙五只参考阵：Lv%d %v", refLv, ref)
	}
	for _, era := range []int{Era40, Era50, Era60, Era70, Era80} {
		if lv, ref := bountyStrengthRef(era); lv != getEraDef(era).BossLv || fmt.Sprint(ref) != fmt.Sprint(getEraDef(era).BossEIDs) {
			t.Errorf("era=%d 的强度基准应是晋级终章阵容", era)
		}
	}
}

// 强度沿用旧阵容：各纪元每日 / 每周建出来的敌人，整队的血、攻、防合计 = 旧阵容照 k 表（血 ×k、攻 ×(1+0.4(k-1))、防 ×(1+0.2(k-1))）建出来的合计，
// 不套晋级战的封顶。敌人的成长是随机的，所以用同一个随机种子各建一遍来比（新阵容里先建新的 5 只、再建旧的 5 只）。
func TestBountyFightersKeepStrength(t *testing.T) {
	w, _, _ := setup(t)
	w.PrivateServer = true
	sum := func(fs []*battle.Fighter) (hp, atk, def int) {
		for _, f := range fs {
			hp, atk, def = hp+f.MaxHP, atk+f.Atk, def+f.Def
		}
		return
	}
	near := func(a, b int) bool { return a-b <= 5 && b-a <= 5 } // 每只各自四舍五入，合计最多差几点
	for _, era := range bountyAllEras {
		for _, weekly := range []bool{false, true} {
			k := bountyKFor(era, weekly)
			name := fmt.Sprintf("era=%d weekly=%v k=%.2f", era, weekly, k)
			title, wantLv, eids := bountyFightLineup(era)
			_, refEids := bountyStrengthRef(era)
			w.rnd = rand.New(rand.NewPCG(11, uint64(era)))
			gotTitle, lv, fs := w.bountyFighters(era, weekly)
			w.rnd = rand.New(rand.NewPCG(11, uint64(era)))
			_ = w.bountyBuild(eids, wantLv, k) // 消耗掉同样多的随机数
			ref := w.bountyBuild(refEids, wantLv, k)
			if len(fs) != 5 || len(ref) != 5 {
				t.Fatalf("%s 要 5 只敌人：%d/%d", name, len(fs), len(ref))
			}
			if lv != wantLv || gotTitle != title || title == "" {
				t.Errorf("%s 等级 / 名字不对：%q Lv%d", name, gotTitle, lv)
			}
			if sameIDs(eids, refEids) {
				// 同一批敌人只是换了站位：数值就是照 k 表直接建的（上面第一遍建出来的那一份）
				w.rnd = rand.New(rand.NewPCG(11, uint64(era)))
				ref = w.bountyBuild(eids, wantLv, k)
			}
			hp, atk, def := sum(fs)
			rhp, ratk, rdef := sum(ref)
			if !near(hp, rhp) || !near(atk, ratk) || !near(def, rdef) {
				t.Errorf("%s 整队血 / 攻 / 防 %d/%d/%d，应对齐旧阵容的 %d/%d/%d", name, hp, atk, def, rhp, ratk, rdef)
			}
			for i, f := range fs {
				if f.Level != wantLv || f.HP != f.MaxHP || f.MaxHP <= 0 || f.Atk <= 0 {
					t.Errorf("%s 第 %d 只 %s：Lv%d 血 %d/%d 攻 %d", name, i, f.Name, f.Level, f.HP, f.MaxHP, f.Atk)
				}
				if f.Seed != nil && f.Seed.Capture {
					t.Errorf("%s 讨伐头目不可捕捉", name)
				}
			}
			// 不套晋级战的封顶：整队的血远超晋级战主将的封顶
			if promoCap := 1000 + min(era, Era80)*260; era >= Era40 && fs[0].MaxHP <= promoCap {
				t.Errorf("%s 主将血 %d 没超过晋级战封顶 %d：不该封顶", name, fs[0].MaxHP, promoCap)
			}
		}
	}
}

// 敌人照真实技能出招（2026-11-30 用户定）：
//   - 有官方特别技能的照资料原样（2.5 的帖拉所伊朵是带 T 技能的头目版；T 技能是它专有的，别的暴龙不带）；
//   - 没有官方特别技能的一律「标准技能满配」：攻击、防御 + 背水之战其之２、三段攻击、一击必杀、突击、破除防御；
//   - 带着的每个真技能在行动方针里都有权重（真的会用）。
func TestBountyFightersUseRealSkills(t *testing.T) {
	w, _, _ := setup(t)
	w.PrivateServer = true
	realSkills := func(f *battle.Fighter) (names []string, weighted int) {
		wa := bountyTestWa(f.Tactics)
		for i, sk := range f.Skills {
			if sk == nil || sk.Func == "PETSKILL_NormalAttack" || sk.Func == "PETSKILL_NormalGuard" {
				continue
			}
			names = append(names, sk.Name)
			if i < len(wa) && wa[i] > 0 {
				weighted++
			}
		}
		return
	}
	std := []string{"背水之战其之２", "三段攻击", "一击必杀", "突击", "破除防御"}
	_, _, fs := w.bountyFighters(Era25, false)
	want := [][]string{
		{"T背水之战之其３", "T不防守战法3", "T五段攻击", "双重突击", "催眠攻击", "混乱攻击", "破除防御"},
		std, std, std, std,
	}
	for i, f := range fs {
		names, weighted := realSkills(f)
		if strings.Join(names, ",") != strings.Join(want[i], ",") || weighted != len(names) {
			t.Errorf("2.5 第 %d 只 %s：技能 %v（有权重的 %d 个），应为 %v 且个个会用；方针 %q", i, f.Name, names, weighted, want[i], f.Tactics)
		}
		if i > 0 {
			for _, n := range names {
				if strings.HasPrefix(n, "T") {
					t.Errorf("2.5 第 %d 只 %s 不该带帖拉所伊朵专有的 T 技能：%s", i, f.Name, n)
				}
			}
		}
	}
	for _, era := range bountyAllEras {
		_, _, eids := bountyFightLineup(era)
		_, _, fs := w.bountyFighters(era, true)
		for i, f := range fs {
			names, weighted := realSkills(f)
			if len(names) == 0 || weighted != len(names) {
				t.Errorf("era=%d %s 要带真技能而且个个有权重：%v，有权重的 %d 个：%q", era, f.Name, names, weighted, f.Tactics)
			}
			// 资料里只有攻击、防御（或只带标准技能）的：标准满配；有特别技能的：照资料原样
			tp := w.game.Battle.Temps[w.game.Battle.Enemies[eids[i]].TempNo]
			var orig []*data.Skill
			for _, id := range tp.Skills {
				if sk := w.game.Battle.Skills[id]; id >= 0 && sk != nil {
					orig = append(orig, sk)
				}
			}
			if !bountyHasSpecial(orig) {
				if strings.Join(names, ",") != strings.Join(std, ",") {
					t.Errorf("era=%d %s 没有官方特别技能，应标准满配：%v", era, f.Name, names)
				}
			} else {
				var on []string
				for _, sk := range orig {
					if sk.Func != "PETSKILL_NormalAttack" && sk.Func != "PETSKILL_NormalGuard" && !strings.Contains(sk.Func, "Magic") {
						on = append(on, sk.Name)
					}
				}
				for _, n := range on {
					if !slices.Contains(names, n) {
						t.Errorf("era=%d %s 的官方技能 %s 不见了：%v", era, f.Name, n, names)
					}
				}
			}
		}
	}
	// 规则本身：没有真技能的不动；已经写了权重的不动；没写的每个真技能给 2；空方针补上攻击与防御
	sk := func(fn string) *data.Skill { return &data.Skill{Func: fn} }
	basic := []*data.Skill{sk("PETSKILL_NormalAttack"), sk("PETSKILL_NormalGuard")}
	if got := bountySkillTactics("at:10;1;1|gu:1|es:0|wa:0;0;0;0;0;0;0;", basic); got != "at:10;1;1|gu:1|es:0|wa:0;0;0;0;0;0;0;" {
		t.Errorf("只有攻击、防御的不动：%q", got)
	}
	with := append(append([]*data.Skill{}, basic...), sk("PETSKILL_Mighty"), sk("PETSKILL_PowerBalance"))
	if got := bountySkillTactics("at:5;1;1|gu:2|es:0|rn:|wa:0;0;0;0;0;0;0;", with); got != "at:5;1;1|gu:2|es:0|rn:|wa:0;0;2;2;0;0;0;" {
		t.Errorf("没写权重的给上：%q", got)
	}
	if got := bountySkillTactics("at:1;1;1|gu:1|es:0|wa:0;0;3;0;0;0;0;", with); got != "at:1;1;1|gu:1|es:0|wa:0;0;3;0;0;0;0;" {
		t.Errorf("已经写了权重的不动：%q", got)
	}
	if got := bountySkillTactics("", with); got != "at:5;1;1|gu:1|es:0|wa:0;0;2;2;0;0;0;" {
		t.Errorf("空方针补上攻击、防御与技能权重：%q", got)
	}
}

// 头目不逃跑：所有纪元、每日 / 每周的每一只，行动方针里的逃跑权重都是 0；魔法类技能都换掉了。
// 原来的行动方针里确实有会逃跑的（不然这条测试没意义），而且不能改到资料本身。
func TestBountyFightersNeverEscape(t *testing.T) {
	w, _, _ := setup(t)
	w.PrivateServer = true
	hadEscape := false
	for _, era := range bountyAllEras {
		_, _, eids := bountyFightLineup(era)
		orig := map[int]string{}
		for _, eid := range eids {
			en := w.game.Battle.Enemies[eid]
			orig[eid] = en.Tactics
			for _, n := range bountyTestEs(en.Tactics) {
				if n > 0 {
					hadEscape = true
				}
			}
		}
		for _, weekly := range []bool{false, true} {
			_, _, fs := w.bountyFighters(era, weekly)
			for _, f := range fs {
				for _, n := range bountyTestEs(f.Tactics) {
					if n != 0 {
						t.Errorf("era=%d weekly=%v %s 逃跑权重 %d，应为 0：%q", era, weekly, f.Name, n, f.Tactics)
					}
				}
				for _, sk := range f.Skills {
					if sk != nil && strings.Contains(sk.Func, "Magic") {
						t.Errorf("era=%d %s 还带着魔法技能 %s", era, f.Name, sk.Name)
					}
				}
			}
		}
		for _, eid := range eids {
			if w.game.Battle.Enemies[eid].Tactics != orig[eid] {
				t.Errorf("era=%d 敌人 %d 的资料被改了", era, eid)
			}
		}
	}
	if !hadEscape {
		t.Error("所有阵容原来都不逃跑？测试没意义")
	}
}

// 行动方针：有官方特别技能的保留原有的，只有逃跑权重变 0、没写技能权重的真技能补上权重（bountySkillTactics）；
// 标准满配的一律用 bountyStdTactics。
func TestBountyFightersKeepOtherTactics(t *testing.T) {
	w, _, _ := setup(t)
	w.PrivateServer = true
	for _, era := range bountyAllEras {
		_, _, eids := bountyFightLineup(era)
		_, _, fs := w.bountyFighters(era, true)
		for i, f := range fs {
			want := bountySkillTactics(bountyEscRe.ReplaceAllString(w.game.Battle.Enemies[eids[i]].Tactics, "es:0"), f.Skills[:])
			if !bountyHasSpecial(f.Skills[:]) { // 标准满配的：出招一律用 bountyStdTactics
				want = bountyStdTactics
			}
			if f.Tactics != want {
				t.Errorf("era=%d %s 行动方针：%q → %q，应为 %q", era, f.Name, w.game.Battle.Enemies[eids[i]].Tactics, f.Tactics, want)
			}
		}
	}
}

// bountyTestWa / bountyTestAt 读行动方针里的技能权重、攻击权重。
func bountyTestWa(tactics string) []int {
	out := make([]int, 7)
	for _, part := range strings.Split(tactics, "|") {
		if k, v, ok := strings.Cut(part, ":"); ok && k == "wa" {
			for i, n := range strings.Split(v, ";") {
				if i < 7 {
					fmt.Sscan(strings.TrimSpace(n), &out[i])
				}
			}
		}
	}
	return out
}

func bountyTestAt(tactics string) int {
	n := 0
	for _, part := range strings.Split(tactics, "|") {
		if k, v, ok := strings.Cut(part, ":"); ok && k == "at" {
			fmt.Sscan(strings.Split(v, ";")[0], &n)
		}
	}
	return n
}

// bountyTestGuardOnly 技能栏里一个攻击手段都没有（没有普通攻击、也没有真技能）。
func bountyTestGuardOnly(f *battle.Fighter) bool {
	for _, sk := range f.Skills {
		if sk != nil && sk.Func != "PETSKILL_NormalGuard" {
			return false
		}
	}
	return true
}

// bountyTestEnemies 战斗里的敌方（side 1）。
func bountyTestEnemies(p *entity) []*battle.Fighter {
	var out []*battle.Fighter
	for slot := battle.SideOffset; slot < battle.SideOffset*2; slot++ {
		if f := p.fight.b.F[slot]; f != nil {
			out = append(out, f)
		}
	}
	return out
}

// 试炼之塔与晋级战的敌人没变：塔 25 层仍带逃跑权重、血不超过温和封顶；晋级战仍照封顶公式、仍带逃跑权重。
func TestTowerAndPromotionEnemiesUnchanged(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, _ := setup(t)
	w.PrivateServer = true
	escCount := func(fs []*battle.Fighter) int {
		n := 0
		for _, f := range fs {
			for _, e := range bountyTestEs(f.Tactics) {
				if e > 0 {
					n++
				}
			}
		}
		return n
	}
	srcEsCount := func(eids []int) int {
		n := 0
		for _, eid := range eids {
			for _, e := range bountyTestEs(w.game.Battle.Enemies[eid].Tactics) {
				if e > 0 {
					n++
				}
			}
		}
		return n
	}
	c, _ := enterPlayer(t, w, db, "btower", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, EraCleared)
		// 试炼之塔 25 层
		w.startTowerFloor(p, 25)
		if p.fight == nil {
			t.Fatal("试炼之塔 25 层应开战")
		}
		fs := bountyTestEnemies(p)
		_, _, eids, _ := towerStageInfo(25)
		if len(fs) != 5 {
			t.Fatalf("塔 25 层 5 只：%d", len(fs))
		}
		if escCount(fs) != srcEsCount(eids) || srcEsCount(eids) == 0 {
			t.Errorf("试炼之塔的敌人逃跑权重不该动：战斗里 %d 只带逃跑，资料里 %d", escCount(fs), srcEsCount(eids))
		}
		for _, f := range fs {
			if hpCap := 1200 + 25*70; f.MaxHP > hpCap {
				t.Errorf("塔 25 层 %s 血 %d 超过温和封顶 %d", f.Name, f.MaxHP, hpCap)
			}
		}
		p.fight = nil
	})
	// 晋级战（6.0 → 7.0，要 2 转 110 级）
	c2, _ := enterPlayer(t, w, db, "bpromo", 100000, 140)
	id2 := int(c2.ID)
	w.Do(func() {
		p := w.players[id2]
		w.setEra(p, Era60)
		p.char.Trans = 5
		w.startEraBossChallenge(p)
		if p.fight == nil {
			t.Fatal("6.0 晋级战应开战")
		}
		fs := bountyTestEnemies(p)
		def := getEraDef(Era60)
		if len(fs) != len(def.BossEIDs) {
			t.Fatalf("晋级战敌人数 %d", len(fs))
		}
		if escCount(fs) != srcEsCount(def.BossEIDs) {
			t.Errorf("晋级战敌人逃跑权重不该动：战斗里 %d 只带逃跑，资料里 %d", escCount(fs), srcEsCount(def.BossEIDs))
		}
		for i, f := range fs {
			hpCap := 1000 + Era60*260
			if i > 0 {
				hpCap = hpCap * 70 / 100
			}
			if f.MaxHP > hpCap {
				t.Errorf("晋级战第 %d 只血 %d 超过封顶 %d（仍应套晋级战封顶）", i, f.MaxHP, hpCap)
			}
		}
	})
}

// ---------------- 跨零点 / 跨周 ----------------

// 23:59 开战、00:01 打赢：打赢记在开战那一期，领得到奖；奖只能领一次，也不影响新一天的单。
func TestBountyFightCrossMidnightClaim(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := enterPlayer(t, w, db, "bmidnight", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era40)
		day1 := bountyFindDay(t, w, Era40, false, bountyKindFight)
		start := time.Date(day1.Year(), day1.Month(), day1.Day(), 23, 59, 0, 0, day1.Location())
		win := start.Add(2 * time.Minute) // 第二天 00:01
		if bountyDayIdx(win) != bountyDayIdx(start)+1 {
			t.Fatalf("测试时间没跨零点：%v → %v", start, win)
		}
		bountyClock(w, start)
		w.bountyPick(p, nil, false)
		if p.fight == nil {
			t.Fatal("23:59 接讨伐应开战")
		}
		// 第二天（00:01）才打赢：用真正的战斗结束回调
		bountyClock(w, win)
		if o2 := w.bountyOrder(p, win, false); o2.Kind != bountyKindPet {
			t.Fatalf("第二天的每日单应是交宠（和前一天轮流）：%d", o2.Kind)
		}
		onEnd := p.fight.room.onEnd
		p.fight = nil
		onEnd("win", []*entity{p})
		rec := w.loadPetEco(p).Bty
		if rec.DayWon != bountyDateKey(start) || rec.DayDone != "" {
			t.Fatalf("打赢应记在开战那天 %s：%+v", bountyDateKey(start), rec)
		}
		// 主表：每日这一行显示往日讨伐待领奖
		w.openBountyMain(p, nil)
		if row := bountyRowText(w, p, 1); !strings.Contains(row, "往日") || !strings.Contains(row, "待领奖") || !strings.Contains(row, "讨伐") {
			t.Errorf("主表应显示往日讨伐待领奖：%q", row)
		}
		// 领奖：声望 500，领一次
		f0, g0, v0 := p.char.Fame/100, p.char.Gold, w.getVouchers(p)
		w.psOffer(p, func(picks []int) psDealPlan { return w.planBountyClaim(p, false, 3, picks) })
		pv := psTestPreview(p)
		if !strings.Contains(pv, "声望500") || strings.Contains(pv, "石币") {
			t.Errorf("往日讨伐领奖预览不对：%q", pv)
		}
		psTestAnswer(t, w, p, BtnYes)
		if p.char.Fame/100 != f0+500 || p.char.Gold != g0 || w.getVouchers(p) != v0 {
			t.Errorf("应只加声望 500：声望 %d→%d 石币 %d→%d 点券 %d→%d", f0, p.char.Fame/100, g0, p.char.Gold, v0, w.getVouchers(p))
		}
		// 不能重复领
		w.psOffer(p, func(picks []int) psDealPlan { return w.planBountyClaim(p, false, 1, picks) })
		if p.psPending != nil && p.psPending.deal != nil {
			t.Fatal("领过的往日讨伐不能重复领")
		}
		cl.take()
		rec = w.loadPetEco(p).Bty
		if _, stale := rec.stale(false, win); stale {
			t.Errorf("领完后不该还有往期待领：%+v", rec)
		}
		// 新一天的单不受影响：交宠单还没完成、可以接
		if rec.done(false, win) {
			t.Errorf("第二天的单不该被算成已完成：%+v", rec)
		}
		w.openBountyMain(p, nil)
		if row := bountyRowText(w, p, 1); !strings.Contains(row, "今日交宠") {
			t.Errorf("领完往日讨伐后每日应回到今日的交宠单：%q", row)
		}
	})
}

// 周日 23:59 开战、周一 00:01 打赢：同样记在开战那一周，领得到、只领一次。
func TestBountyFightCrossWeekClaim(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "bweekcross", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era50)
		d := bountyFindDay(t, w, Era50, true, bountyKindFight)
		sun := d.AddDate(0, 0, 6-bountyWeekday(d))
		start := time.Date(sun.Year(), sun.Month(), sun.Day(), 23, 59, 0, 0, sun.Location())
		win := start.Add(2 * time.Minute)
		if bountyWeekIdx(win) != bountyWeekIdx(start)+1 {
			t.Fatalf("测试时间没跨周：%v → %v", start, win)
		}
		bountyClock(w, start)
		w.bountyPick(p, nil, true)
		if p.fight == nil {
			t.Fatal("周日 23:59 接每周讨伐应开战")
		}
		bountyClock(w, win)
		onEnd := p.fight.room.onEnd
		p.fight = nil
		onEnd("win", []*entity{p})
		rec := w.loadPetEco(p).Bty
		if rec.WeekWon != bountyWeekIdx(start) {
			t.Fatalf("打赢应记在开战那一周 %d：%+v", bountyWeekIdx(start), rec)
		}
		if _, stale := rec.stale(true, win); !stale {
			t.Fatalf("新的一周应能看到上周待领的奖：%+v", rec)
		}
		f0 := p.char.Fame / 100
		w.psOffer(p, func(picks []int) psDealPlan { return w.planBountyClaim(p, true, 3, picks) })
		psTestAnswer(t, w, p, BtnYes)
		if p.char.Fame/100 != f0+3000 {
			t.Errorf("上周讨伐应领声望 3000：%d → %d", f0, p.char.Fame/100)
		}
		w.psOffer(p, func(picks []int) psDealPlan { return w.planBountyClaim(p, true, 1, picks) })
		if p.psPending != nil && p.psPending.deal != nil {
			t.Fatal("领过的上周讨伐不能重复领")
		}
		rec = w.loadPetEco(p).Bty
		if _, stale := rec.stale(true, win); stale || rec.done(true, win) {
			t.Errorf("领完后这一周的单应原封不动：%+v", rec)
		}
	})
}

// 记录的边界：领过的奖不会在之后被当成往期没领的再领；领往期的奖不覆盖较新一期的完成记录。
func TestBountyRecStaleRules(t *testing.T) {
	d1 := time.Date(2026, 11, 24, 12, 0, 0, 0, time.Local)
	d2, d3 := d1.AddDate(0, 0, 1), d1.AddDate(0, 0, 2)
	// 旧存档：d1 打赢并领过（Won == Done == d1），之后 d3 交宠领奖 → 不该冒出往期待领
	r := psBountyRec{DayWon: bountyDateKey(d1), DayDone: bountyDateKey(d1)}
	if _, st := r.stale(false, d2); st {
		t.Error("领过的不算往期待领")
	}
	r.setDone(false, d3)
	if _, st := r.stale(false, d3.AddDate(0, 0, 1)); st || r.DayWon != "" {
		t.Errorf("之后领别的单不该让旧的已领奖复活：%+v", r)
	}
	// 往期待领：d1 打赢没领，d2 已经完成了 d2 的单，这时补领 d1 → d2 的完成记录不被覆盖
	r = psBountyRec{DayWon: bountyDateKey(d1), DayDone: bountyDateKey(d2)}
	t1, st := r.stale(false, d3)
	if !st || bountyDateKey(t1) != bountyDateKey(d1) {
		t.Fatalf("应识别出 d1 待领：%v %v", t1, st)
	}
	r.setDone(false, t1)
	if r.DayDone != bountyDateKey(d2) || r.DayWon != "" {
		t.Errorf("补领往期不该覆盖较新的完成记录：%+v", r)
	}
	// 周：同理
	w1, w2 := bountyWeekIdx(d1), bountyWeekIdx(d1)+2
	rw := psBountyRec{WeekWon: w1, WeekDone: w2}
	tw, st := rw.stale(true, d1.AddDate(0, 0, 21))
	if !st || bountyWeekIdx(tw) != w1 {
		t.Fatalf("周：应识别出上上周待领：%v %v", tw, st)
	}
	rw.setDone(true, tw)
	if rw.WeekDone != w2 || rw.WeekWon != 0 {
		t.Errorf("周：补领往期不该覆盖较新的完成记录：%+v", rw)
	}
	// 现在这一期打赢了、没领：不算往期
	r = psBountyRec{DayWon: bountyDateKey(d3)}
	if _, st := r.stale(false, d3); st {
		t.Error("这一期打赢的不算往期")
	}
}
