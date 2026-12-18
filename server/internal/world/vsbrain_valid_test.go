package world

import (
	"testing"

	"sa/server/internal/data"
)

// 五套满配阵容、三个预置阵都过校验；备用宠主属性与主战宠不同；技能栏里的技能都有打分规则。
func TestVsFullTeamsValid(t *testing.T) {
	w, _, g := setup(t)
	mainAttr := func(eid int) int {
		tp := g.Battle.Temps[g.Battle.Enemies[eid].TempNo]
		best := 0
		for i := 1; i < 4; i++ {
			if tp.Attr[i] > tp.Attr[best] {
				best = i
			}
		}
		return best
	}
	teams := vsFullTeams()
	if len(teams) != 5 {
		t.Fatalf("应有 5 套：%d", len(teams))
	}
	scored := func(sk *data.Skill) bool {
		c := &vsPetCtx{Enemies: []vsUnit{{Dmg: func(int) int { return 100 }, StatusPct: func(int) float64 { return 50 }, Riding: true}}, Incoming: func(int) float64 { return 50 }, OwnerAlive: true}
		_, _, ok := vsPetScore(sk, c)
		return ok
	}
	w.Do(func() {
		for _, tm := range teams {
			tm := tm
			if err := w.validateVsTeam(&tm); err != nil {
				t.Errorf("%s 过不了校验：%v", tm.Name, err)
				continue
			}
			if tm.Brain != vsBrainAll() {
				t.Errorf("%s 的脑子应是全开", tm.Name)
			}
			for i, m := range tm.Members {
				if m.Spare <= 0 || m.Pet <= 0 {
					t.Errorf("%s 第 %d 名要指定战宠与备用宠", tm.Name, i+1)
					continue
				}
				if mainAttr(m.Pet) == mainAttr(m.Spare) {
					t.Errorf("%s 第 %d 名备用宠的主属性和战宠一样", tm.Name, i+1)
				}
				for _, id := range append(append([]int{}, m.PetSkills...), m.SpareSkills...) {
					if id == 1 || id == 2 {
						continue
					}
					if !scored(g.Battle.Skills[id]) {
						t.Errorf("%s 第 %d 名的技能 %d（%s）没有打分规则，配了也不会用", tm.Name, i+1, id, g.Battle.Skills[id].Name)
					}
				}
			}
		}
		for _, p := range vsPresetTeams { // 预置阵一个字不改：脑子零值
			if p.Brain != (vsBrain{}) {
				t.Errorf("预置阵 %s 不该填脑子", p.Name)
			}
			for i, m := range p.Members {
				if m.PetSkills != nil || m.SpareSkills != nil {
					t.Errorf("预置阵 %s 第 %d 名不该填技能栏", p.Name, i+1)
				}
			}
		}
		if (vsDefaultTeam(5, 1).Brain != vsBrain{}) {
			t.Errorf("默认阵不该填脑子")
		}
	})
}

// 校验：技能栏的几种错误都被拦下。
func TestVsSkillValidate(t *testing.T) {
	w, _, _ := setup(t)
	vsHero(t, w, "vsval")
	base := func() vsTeamDef {
		tm := vsDefaultTeam(1, 1.0)
		tm.Members[0].Pet = 307
		return tm
	}
	w.Do(func() {
		cases := []struct {
			name   string
			skills []int
			ok     bool
		}{
			{"天生 + 常见技能", []int{1, 2, 11, 150, 3}, true},
			{"不给 = 天生", nil, true},
			{"技能不存在", []int{1, 99999}, false},
			{"引擎没实现（威吓攻击）", []int{1, 620}, false},
			{"空转（进化）", []int{1, 672}, false},
			{"咒术编号缺失（土系魔法初级）", []int{1, 800}, false},
			{"只发动画的加成类（铁壁）", []int{1, 552}, false},
			{"地图技能（加工）", []int{1, 200}, false},
			{"贝鲁卡学不到的限定技（T五段）", []int{1, 13}, false},
			{"重复", []int{1, 1}, false},
			{"超过格数（5 格给 6 个）", []int{1, 2, 3, 10, 11, 20}, false},
		}
		for _, c := range cases {
			tm := base()
			tm.Members[0].PetSkills = c.skills
			err := w.validateVsTeam(&tm)
			if (err == nil) != c.ok {
				t.Errorf("%s：期望 ok=%v，得到 %v", c.name, c.ok, err)
			}
		}
		tm := base()
		tm.Members[0].Pet = 0
		tm.Members[0].PetSkills = []int{1, 2}
		if err := w.validateVsTeam(&tm); err == nil {
			t.Errorf("随机抽的战宠不能配技能栏")
		}
		tm = base()
		tm.Members[0].Spare = -1
		tm.Members[0].SpareSkills = []int{1, 2}
		if err := w.validateVsTeam(&tm); err == nil {
			t.Errorf("没带备用宠不能配备用宠技能栏")
		}
		// 限定技：帖拉所伊朵（模板 304）能学 T五段
		tm = base()
		tm.Members[0].Pet = 353
		tm.Members[0].PetSkills = []int{1, 2, 13, 41}
		if err := w.validateVsTeam(&tm); err != nil {
			t.Errorf("帖拉所伊朵该学得到 T 技能：%v", err)
		}
		// 定义里给的技能栏真的进了宠物
		tm = base()
		tm.Members[0].PetSkills = []int{1, 11, 150}
		foes, err := w.buildVsTeam(testHost(t, w), &tm)
		if err != nil || len(foes) != 1 {
			t.Fatalf("造不出：%v", err)
		}
		got := foes[0].pets.Pets[0].Skills
		if got != [7]int{1, 11, 150, -1, -1, -1, -1} {
			t.Errorf("技能栏没放进宠物：%v", got)
		}
	})
}

// testHost 是造对手用的站位（任何一个玩家实体）。
func testHost(t *testing.T, w *World) *entity {
	t.Helper()
	for _, e := range w.players {
		return e
	}
	t.Fatal("没有玩家")
	return nil
}

// 装备版本：psequip_v2.go 分档表里能查到的按表判，超过 4.0 的拒（以前只认任务神装店，PK 军需官的 6.0+ 货架漏过）。
func TestVsGearEra(t *testing.T) {
	w, _, _ := setup(t)
	if vsItemEra(1469) != Era60 || vsItemEra(1279) != Era60 || vsItemEra(1280) != Era60 || vsItemEra(1283) != Era60 {
		t.Fatalf("守5、水5、火5、彩虹5 应查到 6.0 档：%d %d %d %d", vsItemEra(1469), vsItemEra(1279), vsItemEra(1280), vsItemEra(1283))
	}
	if vsItemEra(1468) != Era30 || vsItemEra(1272) != Era30 || vsItemEra(10343) != Era30 || vsItemEra(1269) != Era25 {
		t.Fatalf("守4、水4、极光4、彩虹 应是 3.0 / 2.5 档")
	}
	for _, c := range []struct {
		id, slot int
		ok       bool
	}{{1469, data.SlotDeco1, false}, {1279, data.SlotDeco2, false}, {1280, data.SlotDeco1, false}, {1283, data.SlotDeco2, false}, {1459, data.SlotDeco1, false},
		{1468, data.SlotDeco1, true}, {1272, data.SlotDeco2, true}, {1273, data.SlotDeco1, true}, {10343, data.SlotDeco2, true}, {1269, data.SlotDeco1, true},
		{2519, data.SlotDeco1, true}, {2520, data.SlotDeco2, true}} {
		err := w.vsCheckGear(c.id, c.slot)
		if (err == nil) != c.ok {
			t.Errorf("装备 %d：期望可用=%v，得到 %v", c.id, c.ok, err)
		}
	}
	tm := vsDefaultTeam(1, 1.0)
	tm.Members[0].Deco1 = 1469
	if err := w.validateVsTeam(&tm); err == nil {
		t.Errorf("队伍定义里带 6.0+ 的守5 应过不了校验")
	}
	// 五套满配阵容：每个人的武器、饰品（含档案自带的），凡是表里查得到版本的都不超过 4.0
	for _, tm := range vsFullTeams() {
		for i := range tm.Members {
			m := tm.Members[i]
			ids := []int{m.Weapon, m.Deco1, m.Deco2}
			if p := tm.profile(i); p != nil {
				for _, x := range p.Items {
					ids = append(ids, x.item)
				}
			}
			for _, id := range ids {
				if id != 0 && eraBeyondCap(vsItemEra(id)) {
					t.Errorf("%s 第 %d 名的装备 %d 是 %s 的", tm.Name, i+1, id, eraVer(vsItemEra(id)))
				}
			}
		}
	}
}

// 纯普攻对照脑子只有测试代码能用：正式的校验（startBattleVsTeam、GM 指令都先过它）拒绝；vsBoth 只有 vsBothStart 会设。
func TestVsPlainBrainNotForOfficialEntries(t *testing.T) {
	w, _, _ := setup(t)
	vsHero(t, w, "vsplainval")
	tm := vsDefaultTeam(2, 1.0)
	tm.Brain.Plain = true
	w.Do(func() {
		if err := w.validateVsTeam(&tm); err == nil {
			t.Errorf("纯普攻脑子不该过正式校验")
		}
		if w.startBattleVsTeam(testHost(t, w), tm, func(string, []*entity) {}) {
			t.Errorf("startBattleVsTeam 不该开出纯普攻脑子的战斗")
		}
	})
}

// 守镜光 / 属性反转对照测试的队伍（vsbrain_guardteams_test.go）：宠物、技能、装备全部过校验，装备都 4.0 以内，技能栏里的技能都有打分规则或是打法脚本要用的。
func TestVsGuardTeamsValid(t *testing.T) {
	w, _, g := setup(t)
	teams := append([]vsTeamDef{vsGuardTeamTank(), vsGuardTeamDPS(), vsRevTeam(), vsWaterTeam()}, vsStyleTeams()...)
	scored := func(id int) bool {
		c := &vsPetCtx{Enemies: []vsUnit{{Dmg: func(int) int { return 100 }, StatusPct: func(int) float64 { return 50 }, Riding: true}}, Incoming: func(int) float64 { return 50 }, OwnerAlive: true}
		_, _, ok := vsPetScore(g.Battle.Skills[id], c)
		return ok
	}
	w.Do(func() {
		for _, tm := range teams {
			tm := tm
			tm.Brain.Plain, tm.Brain.Style = false, 0
			if err := w.validateVsTeam(&tm); err != nil {
				t.Errorf("%s 过不了校验：%v", tm.Name, err)
			}
			for i, m := range tm.Members {
				for _, id := range append(append([]int{}, m.PetSkills...), m.SpareSkills...) {
					if id > 2 && !scored(id) {
						t.Errorf("%s 第 %d 名的技能 %d 没有打分规则", tm.Name, i+1, id)
					}
				}
				for _, id := range []int{m.Weapon, m.Deco1, m.Deco2} {
					if id != 0 && eraBeyondCap(vsItemEra(id)) {
						t.Errorf("%s 第 %d 名的装备 %d 超过 4.0", tm.Name, i+1, id)
					}
				}
			}
		}
	})
}
