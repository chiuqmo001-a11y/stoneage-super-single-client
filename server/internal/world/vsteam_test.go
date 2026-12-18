package world

import (
	"context"
	"math"
	"strings"
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
	"sa/server/internal/store"
)

// 对手队伍（vsteam.go）的测试：造人、校验、出招（奶妈补血复活、控场、集火顺序、落马、补气）、赢 / 输 / 逃 / 掉线的收尾、
// 手动指挥不卡、GM 指令、决斗里 1 边陪打的目标。

// vsHero 建一个 100 级、带一只 80 级红人龙的本体（站在 1000 号地图），回传实体与它的客户端。
func vsHero(t *testing.T, w *World, name string) (*entity, *fakeClient) {
	t.Helper()
	acc, err := w.db.CreateAccount(context.Background(), name, "pw", "")
	if err != nil {
		t.Fatal(err)
	}
	c, err := w.db.CreateCharacter(context.Background(), store.Character{AccountID: acc.ID, Name: name, Sprite: 100000, Level: 100,
		Floor: 1000, X: 47, Y: 82, Vital: 100, Str: 100, Tgh: 40, Dex: 60, Earth: 10, Charm: 60})
	if err != nil {
		t.Fatal(err)
	}
	cl := &fakeClient{}
	w.Enter(c, cl)
	var e *entity
	w.Do(func() {
		e = w.players[int(c.ID)]
		p := w.createAuthenticPet(57, e.char.ID, false)
		for p.Level < 80 {
			p.Level++
			w.petLevelUp(p)
		}
		p.HP = w.petMaxHP(p)
		e.pets.Battle = w.addPet(e, p)
		e.char.HP = -1
		e.char.MP = 100
	})
	return e, cl
}

// vsBegin 在世界协程里开一场对手队伍战斗（带 n 名陪打队友：2 输出、1 控场、1 奶妈的头目战配置），回传房间与 onEnd 的记录。
type vsEnded struct {
	calls   int
	result  string
	members []*entity
}

func vsBegin(t *testing.T, w *World, e *entity, clones int, team vsTeamDef) (room *battleRoom, ended *vsEnded) {
	t.Helper()
	ended = &vsEnded{}
	w.Do(func() {
		if clones > 0 {
			w.cloneAdd(e, clones)
			e.cloneBossMode = true
			w.cloneSetRole(e, "all", "dps")
			if clones >= 3 {
				w.cloneSetRole(e, "3", "control")
			}
			if clones >= 4 {
				w.cloneSetRole(e, "4", "healer")
			}
		}
		if !w.startBattleVsTeam(e, team, func(res string, ms []*entity) {
			ended.calls++
			ended.result, ended.members = res, ms
		}) {
			t.Error("没有开战")
			return
		}
		room = e.fight.room
	})
	if room == nil {
		t.FailNow()
	}
	return
}

// vsFoes 是这场战斗里还在场的对手实体。
func vsFoes(room *battleRoom) []*entity {
	var out []*entity
	for _, m := range room.members {
		if m.vsFoe {
			out = append(out, m)
		}
	}
	return out
}

func foeAt(room *battleRoom, slot int) *entity {
	for _, m := range room.members {
		if m.fight != nil && m.fight.slot == slot {
			return m
		}
	}
	return nil
}

// clearAll 清掉所有成员（含本体、对手）的指令。
func clearAll(room *battleRoom) {
	for _, m := range room.members {
		m.fight.cmd, m.fight.petCmd = nil, nil
	}
}

// bulk 把 side 一边的所有战斗者血量设成一个很大的数（让「这回合能打倒谁」只由测试特意压低的那几个决定）。
func bulk(room *battleRoom, side int) {
	for i := side * 10; i < side*10+10; i++ {
		if f := room.b.F[i]; f != nil {
			f.HP, f.MaxHP = 1_000_000, 1_000_000
		}
	}
}

func TestVsTeamIDsApart(t *testing.T) {
	if foeIDBase-cloneIDBase < 10_000_000 {
		t.Fatalf("对手 id 段要和陪打隔开：%d 与 %d", foeIDBase, cloneIDBase)
	}
	if foeIDBase >= 1<<31-1 || cloneIDBase >= foeIDBase {
		t.Fatalf("id 段不对")
	}
}

// 造对手：5 人默认阵，每人 5 转 140、625 点、整套档案装备、战宠 + 备用宠 + 骑宠；名字、形象不重复；不在任何表里。
func TestVsTeamBuild(t *testing.T) {
	w, _, g := setup(t)
	e, _ := vsHero(t, w, "vsbuild")
	w.Do(func() {
		team := vsDefaultTeam(5, 1.0)
		if err := w.validateVsTeam(&team); err != nil {
			t.Fatal(err)
		}
		foes, err := w.buildVsTeam(e, &team)
		if err != nil || len(foes) != 5 {
			t.Fatalf("应造出 5 名：%d %v", len(foes), err)
		}
		names, bodies := map[string]bool{}, map[int]bool{}
		roles := []string{cloneRoleControl, cloneRoleDPS, cloneRoleDPS, cloneRoleHealer, cloneRoleHealer}
		for i, f := range foes {
			if !f.isClone || !f.vsFoe || f.cloneOwner != 0 || f.id < foeIDBase || f.client == nil {
				t.Errorf("第 %d 名身份不对：%+v", i, f)
			}
			if f.cloneRole != roles[i] {
				t.Errorf("第 %d 名定位应是 %s：%s", i, roles[i], f.cloneRole)
			}
			if f.char.Level != 140 || f.char.Trans != 5 || f.char.Vital+f.char.Str+f.char.Tgh+f.char.Dex != 625 {
				t.Errorf("第 %d 名应 5 转 140 级 625 点：%+v", i, f.char)
			}
			if f.char.Earth+f.char.Water+f.char.Fire+f.char.Wind != 10 {
				t.Errorf("第 %d 名四属性应合计 10", i)
			}
			if names[f.name] || bodies[(f.char.Sprite-100000)/20] {
				t.Errorf("第 %d 名名字或形象重复了：%s", i, f.name)
			}
			names[f.name], bodies[(f.char.Sprite-100000)/20] = true, true
			if f.inv[data.SlotBody] == nil || f.inv[data.SlotBody].ID != cloneArmorItem || f.inv[data.SlotHead] == nil || f.inv[data.SlotHead].ID != cloneHelmetItem {
				t.Errorf("第 %d 名铠、头盔应是统一的那两件", i)
			}
			if p := f.pets.Pets[0]; p == nil || f.pets.Battle != 0 || p.Level != 140 && p.Level != petMaxLevel(p) {
				t.Errorf("第 %d 名应带 140 级战宠：%+v", i, p)
			}
			if f.pets.Pets[3] == nil {
				t.Errorf("第 %d 名应带备用宠", i)
			}
			if f.pets.Ride < 0 || f.pets.Pets[f.pets.Ride] == nil || w.rideSprite(f) == 0 {
				t.Errorf("第 %d 名应骑着宠：%d", i, f.pets.Ride)
			}
			if w.players[f.id] != nil || len(w.floors[f.floor]) > 0 && w.floors[f.floor][f.id] != nil || f.party != nil {
				t.Errorf("第 %d 名不该在玩家表、地图、队伍里", i)
			}
			if f.cloneMate == nil || len(f.cloneMate.spares) != 2 {
				t.Errorf("第 %d 名应有备用宠的格位：%+v", i, f.cloneMate)
			}
		}
		// 武器、饰品按档案：高敏控场·毒雾拿 191（毒雾精灵）
		if foes[0].inv[data.SlotArm] == nil || foes[0].inv[data.SlotArm].ID != 191 {
			t.Errorf("高敏控场应拿 191：%+v", foes[0].inv[data.SlotArm])
		}
		// 数据里给的武器、饰品、战宠、备用宠、骑宠、加点、属性要生效；骑不上就不骑
		custom := vsTeamDef{Name: "自定", Strength: 1.0, Members: []vsMemberDef{
			{Role: cloneRoleDPS, Weapon: 14277, Deco1: 2490, Deco2: 2606, Pet: 1645, Spare: -1, Ride: -1, Alloc: [4]int{1, 1, 1, 1}, Elem: [4]int{10, 0, 0, 0}, Name: "自定名"},
			{Role: cloneRoleDPS, Pet: 1946, Spare: 1926, Ride: 1610},
		}}
		if err := w.validateVsTeam(&custom); err != nil {
			t.Fatal(err)
		}
		cf, err := w.buildVsTeam(e, &custom)
		if err != nil {
			t.Fatal(err)
		}
		a := cf[0]
		if a.name != "自定名" || a.inv[data.SlotArm].ID != 14277 || a.inv[data.SlotDeco1].ID != 2490 || a.inv[data.SlotDeco2].ID != 2606 {
			t.Errorf("自定的名字与装备应生效：%s %v", a.name, a.inv[:data.EquipSlots])
		}
		if a.pets.Pets[0].TempNo != g.Battle.Enemies[1645].TempNo || a.pets.Pets[3] != nil || a.pets.Ride != -1 {
			t.Errorf("自定战宠 1645、不带备用宠、不骑：%+v ride %d", a.pets.Pets[0], a.pets.Ride)
		}
		if a.char.Vital < 156 || a.char.Vital > 157 || a.char.Earth != 10 || a.char.Fire != 0 {
			t.Errorf("自定加点（均分 625）与四属性应生效：%+v", a.char)
		}
		b := cf[1]
		if b.pets.Pets[0].TempNo != g.Battle.Enemies[1946].TempNo || b.pets.Pets[3] == nil || b.pets.Pets[3].TempNo != g.Battle.Enemies[1926].TempNo {
			t.Errorf("自定战宠 1946 与备用宠 1926：%+v %+v", b.pets.Pets[0], b.pets.Pets[3])
		}
		if b.pets.Ride != 1 || b.pets.Pets[1] == nil || b.pets.Pets[1].TempNo != g.Battle.Enemies[1610].TempNo || w.rideSprite(b) == 0 {
			t.Errorf("骑宠 1610（白虎）应骑上：ride=%d %+v", b.pets.Ride, b.pets.Pets[1])
		}
	})
}

// 强度系数：总点数与宠物（含骑宠）等级按它缩放，1.0 = 625 点、140 级；人物固定 5 转 140 级。
func TestVsTeamStrength(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsstr")
	for _, s := range []float64{0.5, 0.6, 0.85, 1.0, 1.2} {
		w.Do(func() {
			team := vsDefaultTeam(2, s)
			foes, err := w.buildVsTeam(e, &team)
			if err != nil {
				t.Fatal(err)
			}
			wantPts := int(math.Round(625 * s))
			wantLv := min(140, int(math.Round(140*s)))
			for _, f := range foes {
				if got := f.char.Vital + f.char.Str + f.char.Tgh + f.char.Dex; got != wantPts {
					t.Errorf("强度 %.2f 总点数应 %d：%d", s, wantPts, got)
				}
				if f.char.Level != 140 || f.char.Trans != 5 {
					t.Errorf("人物固定 5 转 140 级：%+v", f.char)
				}
				if p := f.pets.Pets[0]; p.Level != min(wantLv, petMaxLevel(p)) {
					t.Errorf("强度 %.2f 战宠应 %d 级：%d", s, wantLv, p.Level)
				}
				if f.pets.Ride >= 0 {
					if p := f.pets.Pets[f.pets.Ride]; p.Level != min(wantLv, petMaxLevel(p)) {
						t.Errorf("强度 %.2f 骑宠应 %d 级：%d", s, wantLv, p.Level)
					}
				}
			}
		})
	}
}

// 校验：人数、强度、档案、加点、四属性、装备（存在、穿得上）、宠物（存在、4.0 以内、魔兽不行、点名留下的可以）、骑宠。
func TestVsTeamValidate(t *testing.T) {
	w, _, g := setup(t)
	one := func(m vsMemberDef) vsTeamDef { return vsTeamDef{Name: "t", Strength: 1.0, Members: []vsMemberDef{m}} }
	w.Do(func() {
		ok := func(name string, team vsTeamDef) {
			if err := w.validateVsTeam(&team); err != nil {
				t.Errorf("%s 应通过：%v", name, err)
			}
		}
		bad := func(name string, team vsTeamDef, want string) {
			err := w.validateVsTeam(&team)
			if err == nil {
				t.Errorf("%s 应报错", name)
			} else if want != "" && !strings.Contains(err.Error(), want) {
				t.Errorf("%s 的错误应含 %q：%v", name, want, err)
			}
		}
		ok("默认五人", vsDefaultTeam(5, 1.0))
		ok("默认一人", vsDefaultTeam(1, 0.5))
		ok("强度上限", vsDefaultTeam(3, 1.2))
		bad("0 人", vsTeamDef{Name: "t", Strength: 1}, "人数")
		six := vsDefaultTeam(5, 1)
		six.Members = append(six.Members, vsMemberDef{Role: cloneRoleDPS})
		bad("6 人", six, "人数")
		for _, s := range []float64{0.49, 1.21, 0, -1, math.NaN(), math.Inf(1)} {
			bad("强度", vsDefaultTeam(2, s), "强度")
		}
		bad("定位", one(vsMemberDef{Role: "tank"}), "定位")
		bad("档案", one(vsMemberDef{Profile: "不存在的档案"}), "档案")
		ok("按名字的档案", one(vsMemberDef{Role: cloneRoleDPS, Profile: "低敏攻击·重击"}))
		bad("加点为负", one(vsMemberDef{Role: cloneRoleDPS, Alloc: [4]int{-1, 5, 5, 5}}), "加点")
		bad("四属性不是 10", one(vsMemberDef{Role: cloneRoleDPS, Elem: [4]int{5, 5, 5, 5}}), "四属性")
		bad("不存在的武器", one(vsMemberDef{Role: cloneRoleDPS, Weapon: 99999999}), "不存在")
		bad("不存在的饰品", one(vsMemberDef{Role: cloneRoleDPS, Deco1: 99999999}), "不存在")
		bad("铠当武器", one(vsMemberDef{Role: cloneRoleDPS, Weapon: 1292}), "不能穿")
		bad("武器当饰品", one(vsMemberDef{Role: cloneRoleDPS, Deco2: 5072}), "不能穿")
		bad("两个同类饰品", one(vsMemberDef{Role: cloneRoleDPS, Deco1: 2490, Deco2: 18537}), "同一种类")
		ok("两个不同饰品", one(vsMemberDef{Role: cloneRoleDPS, Deco1: 2490, Deco2: 2606}))
		bad("不存在的宠物", one(vsMemberDef{Role: cloneRoleDPS, Pet: 99999999}), "不存在")
		bad("不是宠物（克克尔）", one(vsMemberDef{Role: cloneRoleDPS, Pet: 918}), "不能当宠物")
		bad("宠物编号为负", one(vsMemberDef{Role: cloneRoleDPS, Pet: -1}), "编号")
		bad("备用宠 -2", one(vsMemberDef{Role: cloneRoleDPS, Spare: -2}), "编号")
		// 魔兽：赫拉克勒斯、翟贝里恩、洛奇斯德、缪那、雷帝斯洛
		for _, mb := range psMagicEgg.Pets {
			bad("魔兽 "+mb.Name, one(vsMemberDef{Role: cloneRoleDPS, Pet: mb.EID}), "魔兽")
			bad("魔兽备用宠 "+mb.Name, one(vsMemberDef{Role: cloneRoleDPS, Spare: mb.EID}), "魔兽")
		}
		// 超过 4.0 的宠物（5.0 格林巴肯、7.0 怀沃夫、双头狼 7.0、5.0 融合系）
		hits := 0
		for _, eid := range []int{1975, 2565, 2455, 2456, 2138} {
			if g.Battle.Enemies[eid] == nil {
				continue
			}
			hits++
			bad("超过 4.0 的宠物", one(vsMemberDef{Role: cloneRoleDPS, Pet: eid}), "")
		}
		if hits < 3 {
			t.Errorf("数据里应有至少 3 只超过 4.0 的宠物可测：%d", hits)
		}
		// 同名但不是点名的那一只（斑尼迪克 3102 是被清除的私服模板）：按名字不能放行
		if en := g.Battle.Enemies[3102]; en == nil || g.Battle.Temps[en.TempNo].Name != "斑尼迪克" {
			t.Errorf("数据里应有同名的 3102 号斑尼迪克可测")
		} else {
			bad("同名的别的斑尼迪克", one(vsMemberDef{Role: cloneRoleDPS, Pet: 3102}), "")
			bad("同名的别的斑尼迪克当备用宠", one(vsMemberDef{Role: cloneRoleDPS, Spare: 3102}), "")
		}
		for _, eid := range []int{1946, 1926, 1645, 1610, 1845, 2258, 2474} { // 点名的编号对应的名字也要对得上
			if _, ok := vsPetKeep[eid]; !ok || g.Battle.Temps[g.Battle.Enemies[eid].TempNo].Name != vsPetKeep[eid] {
				t.Errorf("白名单 %d 的名字对不上", eid)
			}
		}
		bad("加点权重过大", one(vsMemberDef{Role: cloneRoleDPS, Alloc: [4]int{1 << 61, 1 << 61, 1 << 61, 0}}), "加点")
		// 用户点名留下的：艾迪希洛 1946、鲁比 1926、斑尼迪克 1645、四圣兽 佩露夏 1610 / 凯恩 1845 / 菲奇亚 2258 / 美拉 2474
		for _, eid := range []int{1946, 1926, 1645, 1610, 1845, 2258, 2474} {
			ok("点名留下的宠物", one(vsMemberDef{Role: cloneRoleDPS, Pet: eid, Spare: eid, Ride: -1}))
		}
		// 骑宠：青龙、朱雀、玄武不能骑；白虎可以
		for _, eid := range []int{1845, 2258, 2474} {
			bad("不能骑的四圣兽", one(vsMemberDef{Role: cloneRoleDPS, Ride: eid}), "不能骑")
		}
		ok("白虎", one(vsMemberDef{Role: cloneRoleDPS, Ride: 1610}))
		// 4.0 的普通宠物池全部过得了校验
		for _, eid := range cloneMatePetPool(Era40) {
			if err := w.vsCheckPet(eid); err != nil {
				t.Errorf("4.0 宠物池里的 %d 应通过：%v", eid, err)
			}
		}
		// 预置主题阵与默认阵全部合格
		for _, p := range vsPresetTeams {
			p := p
			if err := w.validateVsTeam(&p); err != nil {
				t.Errorf("预置阵 %s 应合格：%v", p.Name, err)
			}
		}
	})
}

// 一开战：每个站着的对手人物与宠物都有指令（对手永远是 AI，不会欠指令）；陪打队友同样。
func TestVsTeamNeverOwes(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsowe")
	room, _ := vsBegin(t, w, e, 4, vsDefaultTeam(5, 1.0))
	w.Do(func() {
		defer w.abandonBattle(e)
		if !room.vsTeam || room.pvp || room.b.PvP || room.noEscape == false || len(room.members) != 10 {
			t.Fatalf("房间不对：vs=%v pvp=%v PvP=%v noEscape=%v 成员 %d", room.vsTeam, room.pvp, room.b.PvP, room.noEscape, len(room.members))
		}
		for i := 0; i < 5; i++ {
			f := foeAt(room, 10+i)
			if f == nil || room.b.F[10+i] == nil || room.b.F[15+i] == nil || !room.b.F[10+i].Player {
				t.Fatalf("对手 %d 应站在 %d（人物）与 %d（宠物）", i, 10+i, 15+i)
			}
		}
		check := func(when string) {
			for _, m := range room.members {
				if !m.isClone {
					continue
				}
				ft := m.fight
				if room.b.F[ft.slot].Alive() && ft.cmd == nil {
					t.Errorf("%s：%s（位置 %d）欠人物指令", when, m.name, ft.slot)
				}
				if pf := room.b.F[ft.slot+5]; ft.pet >= 0 && pf != nil && pf.Alive() && ft.petCmd == nil {
					t.Errorf("%s：%s（位置 %d）欠宠物指令", when, m.name, ft.slot)
				}
			}
		}
		check("开战")
		for k := 0; k < 3 && e.fight != nil; k++ {
			e.fight.cmd = &battle.Command{Kind: battle.Guard}
			e.fight.petCmd = &battle.Command{Kind: battle.None}
			w.resolveTurn(room)
			if e.fight != nil {
				check("第 " + string(rune('1'+k)) + " 回合后")
			}
		}
	})
}

// 对手奶妈：我方把对手某人打到半血以下 → 下一回合奶妈对他放了恢复；打倒一个 → 奶妈放复活。
func TestVsHealerHealsAndRevives(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsheal")
	room, _ := vsBegin(t, w, e, 0, vsDefaultTeam(5, 1.0))
	w.Do(func() {
		defer w.abandonBattle(e)
		healers := []int{13, 14}
		for _, s := range healers {
			if m := foeAt(room, s); m == nil || m.cloneRole != cloneRoleHealer {
				t.Fatalf("位置 %d 应是奶妈", s)
			}
		}
		// 11 号（输出）掉到 40%：奶妈放恢复。对象是这个人，或者「我方全体」（1 边的整边是 21，不能是 20）
		hurt := room.b.F[11]
		hurt.HP = hurt.MaxHP * 40 / 100
		clearAll(room)
		w.submitCloneCommands(room, 0)
		healed := false
		for _, s := range healers {
			c := foeAt(room, s).fight.cmd
			if c != nil && c.Kind == battle.Magic && c.Magic.Func == "MAGIC_Recovery" {
				if c.Target != 11 && c.Target != 21 {
					t.Errorf("对手奶妈的恢复对象应是受伤的 11 或自己这边全体 21：%d", c.Target)
				}
				healed = true
			}
		}
		if !healed {
			t.Errorf("11 号 40%% 血，对手奶妈应放恢复：%+v / %+v", foeAt(room, 13).fight.cmd, foeAt(room, 14).fight.cmd)
		}
		// 打倒 12 号（输出）：奶妈放复活，对象是 12 号
		hurt.HP = hurt.MaxHP
		dead := room.b.F[12]
		dead.HP = 0
		clearAll(room)
		w.submitCloneCommands(room, 0)
		revived := false
		for _, s := range healers {
			c := foeAt(room, s).fight.cmd
			if c != nil && c.Kind == battle.Magic && (c.Magic.Func == "MAGIC_Ressurect" || c.Magic.Func == "MAGIC_ResAndDef") {
				if c.Target != 12 {
					t.Errorf("复活的对象应是倒下的 12：%d", c.Target)
				}
				revived = true
			}
		}
		if !revived {
			t.Errorf("12 号倒下，对手奶妈应放复活：%+v / %+v", foeAt(room, 13).fight.cmd, foeAt(room, 14).fight.cmd)
		}
		// 真的结算一回合：复活真的发生（人物能被复活，不是 PvP）
		before := room.b.F[12].HP
		e.fight.cmd = &battle.Command{Kind: battle.Guard}
		e.fight.petCmd = &battle.Command{Kind: battle.None}
		w.resolveTurn(room)
		if room.b.F[12].HP <= before {
			t.Errorf("复活应让 12 号站起来：%d → %d", before, room.b.F[12].HP)
		}
	})
}

// 对手控场：第一回合对我方放异常精灵，对象在我方（0 边），不会放在自己人身上。
func TestVsControlTargetsUs(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsctrl")
	room, _ := vsBegin(t, w, e, 3, vsDefaultTeam(5, 1.0))
	w.Do(func() {
		defer w.abandonBattle(e)
		c := foeAt(room, 10).fight.cmd // 高敏控场·毒雾
		if c == nil || c.Kind != battle.Magic || !cloneHostileMagic(c.Magic) {
			t.Fatalf("第一回合对手控场应放异常精灵：%+v", c)
		}
		own := c.Target >= 10 && c.Target < 20 && c.Target != 20 && c.Target != 21
		if own || c.Target == 21 {
			t.Errorf("异常精灵不能放在自己这边：%d", c.Target)
		}
		if !(c.Target == 20 || c.Target >= 0 && c.Target < 10) {
			t.Errorf("异常精灵应对我方（0 边）：%d", c.Target)
		}
	})
}

// 对手输出的集火：同一回合全队（人物与宠物）打同一个，顺序 ① 能被打倒的 ② 奶妈 ③ 血比例最低的人物 ④ 前排从上到下。
func TestVsFocusOrder(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsfocus")
	room, _ := vsBegin(t, w, e, 4, vsDefaultTeam(5, 1.0)) // 我方：本体 0、输出 1、2、控场 3、奶妈 4
	w.Do(func() {
		defer w.abandonBattle(e)
		// 同一回合全队打同一个：看对手的输出（人物与宠物）。奶妈的人物去治疗、不算
		same := func(want int, why string) {
			t.Helper()
			clearAll(room)
			w.submitCloneCommands(room, 0)
			for _, s := range []int{11, 12} {
				c := foeAt(room, s).fight.cmd
				if c == nil || c.Kind != battle.Attack || c.Target != want {
					t.Errorf("%s：输出 %d 应打 %d：%+v", why, s, want, c)
				}
			}
			for s := 10; s <= 14; s++ {
				if pc := foeAt(room, s).fight.petCmd; pc != nil && pc.Skill != nil && pc.Skill.Func == "PETSKILL_Guardian" {
					continue
				}
				pc := foeAt(room, s).fight.petCmd
				if pc == nil || pc.Kind != battle.Attack || pc.Target != want {
					if pc != nil && pc.Skill != nil && pc.Skill.Func == "PETSKILL_FallGround" {
						continue
					}
					t.Errorf("%s：位置 %d 的宠物应打 %d：%+v", why, s, want, pc)
				}
			}
		}
		bulk(room, 0)
		bulk(room, 1)
		// ② 没有能被打倒的：打对方奶妈（4 号）
		same(4, "没有能打倒的，该打奶妈")
		// ③ 奶妈倒下后：血比例最低的人物。把 2 号压到 60%
		room.b.F[4].HP = 0
		room.b.F[2].HP = room.b.F[2].MaxHP * 60 / 100
		same(2, "没有奶妈，该打血比例最低的人物")
		room.b.F[4].HP = room.b.F[4].MaxHP
		// ① 能被打倒的：只有宠物 7 号一点血 → 打它
		room.b.F[2].HP = room.b.F[2].MaxHP
		room.b.F[7].HP = 1
		same(7, "只有 7 号宠物能被打倒")
		// ① 人物与宠物都能被打倒：人物优先（1 号）
		room.b.F[1].HP = 1
		same(1, "人物与宠物都能被打倒，先打人物")
		// ① 奶妈也能被打倒：奶妈优先
		room.b.F[4].HP = 1
		same(4, "奶妈也能被打倒，先打奶妈")
		// ④ 其余：没有人物、没有奶妈可选时取视觉顺序第一个（对面前排从上到下）
		if got := w.vsFocusTarget(room, 1, []int{9, 5}); got != 9 {
			t.Errorf("只剩宠物且都打不倒：取视觉顺序第一个 9：%d", got)
		}
		// 视觉顺序：1 边看 0 边是 9,7,5,6,8,4,2,0,1,3
		if got := foeOrder(1); got != [10]int{9, 7, 5, 6, 8, 4, 2, 0, 1, 3} {
			t.Errorf("1 边的视觉顺序不对：%v", got)
		}
		if got := foeOrder(0); got != [10]int{19, 17, 15, 16, 18, 14, 12, 10, 11, 13} {
			t.Errorf("0 边的视觉顺序不对：%v", got)
		}
	})
}

// 落马：对手的宠物带落马术时，优先打对方骑着宠的人物；对面没人骑着就照常。
func TestVsUnseat(t *testing.T) {
	w, _, g := setup(t)
	e, _ := vsHero(t, w, "vsunseat")
	room, _ := vsBegin(t, w, e, 0, vsDefaultTeam(3, 1.0))
	w.Do(func() {
		defer w.abandonBattle(e)
		var fall *data.Skill
		for _, s := range g.Battle.Skills {
			if s != nil && s.Func == "PETSKILL_FallGround" && (s.Field == 0 || s.Field == 1) {
				fall = s
				break
			}
		}
		if fall == nil {
			t.Skip("没有落马术")
		}
		pf := room.b.F[11+5] // 11 号输出的宠物
		pf.Skills[len(pf.Skills)-1] = fall
		bulk(room, 0)
		bulk(room, 1)
		clearAll(room)
		w.submitCloneCommands(room, 0)
		if pc := foeAt(room, 11).fight.petCmd; pc == nil || pc.Skill == fall {
			t.Errorf("对面没人骑着：不该用落马术：%+v", pc)
		}
		// 本体骑上宠物
		room.b.F[0].Ride = &battle.Mount{Name: "骑宠", Level: 100, HP: 5000, MaxHP: 5000, Atk: 10, Def: 10, Quick: 10}
		clearAll(room)
		w.submitCloneCommands(room, 0)
		pc := foeAt(room, 11).fight.petCmd
		if pc == nil || pc.Skill != fall || pc.Target != 0 {
			t.Errorf("本体骑着：落马术宠物应打 0 号：%+v", pc)
		}
		// 别的队伍的宠物不带落马术、陪打队友不受影响：我方的宠物不会因为这条改行为（0 边没有 vsFoe）
		if pc0 := e.fight.petCmd; pc0 != nil && pc0.Skill == fall {
			t.Errorf("我方宠物不该走落马术逻辑")
		}
		// 骑宠落马后不再是目标
		room.b.F[0].Ride.Fell = true
		clearAll(room)
		w.submitCloneCommands(room, 0)
		if pc := foeAt(room, 11).fight.petCmd; pc == nil || pc.Skill == fall {
			t.Errorf("骑宠已落马：不该再用落马术：%+v", pc)
		}
	})
}

// 补气：对手补气不扣任何人的钱，次数上限照旧（每边 5 次）；我方的补气计数与扣钱不受影响。
func TestVsRefillFree(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsrefill")
	room, _ := vsBegin(t, w, e, 0, vsDefaultTeam(5, 1.0))
	w.Do(func() {
		defer w.abandonBattle(e)
		gold := e.char.Gold
		room.b.F[13].MP = 10 // 13 号奶妈气不够，没有人要治疗、解控
		clearAll(room)
		w.submitCloneCommands(room, 0)
		c := foeAt(room, 13).fight.cmd
		if c == nil || c.Kind != battle.UseItem || c.ItemFunc != "ITEM_useRecovery" {
			t.Fatalf("对手奶妈气不够应补气：%+v", c)
		}
		if e.char.Gold != gold || room.mpRefills1 != 1 || room.mpRefills != 0 {
			t.Errorf("补气不扣钱、计在 1 边：钱 %d→%d 计数 %d / %d", gold, e.char.Gold, room.mpRefills1, room.mpRefills)
		}
		room.mpRefills1 = cloneRefillMax
		clearAll(room)
		w.submitCloneCommands(room, 0)
		if c := foeAt(room, 13).fight.cmd; c == nil || c.Kind == battle.UseItem {
			t.Errorf("用满 %d 次不再补气：%+v", cloneRefillMax, c)
		}
	})
}

// 赢：onEnd 只调一次、members 只有我方；没有经验、掉落、DP；对手实体清干净；本体马上能开下一场。
func TestVsWinOnceAndClean(t *testing.T) {
	w, _, _ := setup(t)
	e, cl := vsHero(t, w, "vswin")
	var exp, dp, gold int
	var itemsBefore string
	var petExp, petAI int
	var foes []*entity
	room, ended := vsBegin(t, w, e, 2, vsDefaultTeam(5, 1.0))
	w.Do(func() {
		exp, dp, gold, itemsBefore = e.char.Exp, e.char.DP, e.char.Gold, e.inv.String()
		petExp, petAI = e.pets.Pets[e.pets.Battle].Exp, e.pets.Pets[e.pets.Battle].VariableAI
		foes = vsFoes(room)
		if len(foes) != 5 {
			t.Fatalf("应有 5 名对手：%d", len(foes))
		}
		for i := 10; i < 20; i++ {
			if f := room.b.F[i]; f != nil {
				f.HP = 0
			}
		}
		e.fight.cmd = &battle.Command{Kind: battle.Guard}
		e.fight.petCmd = &battle.Command{Kind: battle.None}
		w.resolveTurn(room)
	})
	w.Do(func() {
		if ended.calls != 1 || ended.result != "win" {
			t.Fatalf("onEnd 应只调一次且是 win：%d %q", ended.calls, ended.result)
		}
		for _, m := range ended.members {
			if m.vsFoe {
				t.Errorf("onEnd 的 members 不该含对手：%s", m.name)
			}
		}
		if len(ended.members) == 0 || ended.members[0] != e {
			t.Errorf("onEnd 的 members 队长在前：%+v", ended.members)
		}
		if e.fight != nil || len(room.members) != 0 {
			t.Errorf("打完本体不该还在战斗里")
		}
		for _, f := range foes {
			if f.fight != nil || w.players[f.id] != nil || f.party != nil {
				t.Errorf("对手 %s 没清干净", f.name)
			}
			for _, fl := range w.floors {
				if fl[f.id] != nil {
					t.Errorf("对手 %s 还在地图上", f.name)
				}
			}
		}
		if e.char.Exp != exp || e.char.DP != dp || e.char.Gold != gold || e.inv.String() != itemsBefore || e.pets.Pets[e.pets.Battle].Exp != petExp {
			t.Errorf("没有经验、DP、石币、掉落：exp %d→%d dp %d→%d gold %d→%d", exp, e.char.Exp, dp, e.char.DP, gold, e.char.Gold)
		}
		if end, ok := find[*proto.BattleEnd](cl.take()); !ok || end.Result != "win" || end.Exp != 0 || len(end.Items) != 0 || len(end.Pets) != 0 {
			t.Errorf("结算讯息应是 win 且没有经验、道具、宠物经验：%+v", end)
		}
		if got := e.pets.Pets[e.pets.Battle].VariableAI; got < petAI {
			t.Errorf("赢了宠物忠诚不该降：%d → %d", petAI, got)
		}
		// 马上能开下一场
		if !w.startBattleVsTeam(e, vsDefaultTeam(2, 0.5), nil) || e.fight == nil {
			t.Errorf("打完应能马上开下一场")
		}
		w.abandonBattle(e)
	})
}

// 输：onEnd "lose" 只调一次，对手清干净，我方不扣魅力（不走打怪的倒下惩罚），倒下的回到 1 血。
func TestVsLoseOnce(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vslose")
	var charm int
	var foes []*entity
	room, ended := vsBegin(t, w, e, 0, vsDefaultTeam(5, 1.0))
	w.Do(func() {
		charm = e.char.Charm
		foes = vsFoes(room)
		for i := 0; i < 10; i++ {
			if f := room.b.F[i]; f != nil {
				f.HP = 0
			}
		}
		w.resolveTurn(room)
	})
	w.Do(func() {
		if ended.calls != 1 || ended.result != "lose" {
			t.Fatalf("onEnd 应只调一次且是 lose：%d %q", ended.calls, ended.result)
		}
		if e.fight != nil || e.char.HP != 1 || e.char.Charm != charm {
			t.Errorf("输了：本体回到 1 血、不扣魅力：fight=%v hp=%d charm %d→%d", e.fight != nil, e.char.HP, charm, e.char.Charm)
		}
		for _, f := range foes {
			if f.fight != nil {
				t.Errorf("对手 %s 没清干净", f.name)
			}
		}
	})
}

// 逃跑：默认不能逃（指令变防御）；调用方开了逃跑才逃得掉，onEnd "escape" 只调一次。
func TestVsEscapeRule(t *testing.T) {
	for _, can := range []bool{false, true} {
		w, _, _ := setup(t)
		e, _ := vsHero(t, w, "vsesc")
		team := vsDefaultTeam(2, 0.5)
		team.CanEscape = can
		room, ended := vsBegin(t, w, e, 0, team)
		w.Do(func() {
			bulk(room, 0)
			room.b.F[0].Luck = 5
		})
		escaped := false
		for k := 0; k < 25 && !escaped; k++ {
			w.BattleCommand(e.id, "escape", -1, 0)
			w.BattlePetCommand(e.id, -1, -1)
			w.Do(func() { escaped = e.fight == nil || ended.calls > 0 })
		}
		w.Do(func() {
			if !can {
				if escaped || ended.calls != 0 || e.fight == nil {
					t.Errorf("默认不能逃跑：escaped=%v calls=%d", escaped, ended.calls)
				}
				w.abandonBattle(e)
				return
			}
			if !escaped || ended.calls != 1 || ended.result != "escape" {
				t.Errorf("开了逃跑应逃得掉：escaped=%v calls=%d %q", escaped, ended.calls, ended.result)
			}
		})
	}
}

// 本体掉线、回合总时限到：对手一起退场，onEnd 以 abort 调一次，不留房间、计时器与对手实体。
func TestVsAbandonDissolves(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsquit")
	room, ended := vsBegin(t, w, e, 3, vsDefaultTeam(5, 1.0))
	w.Do(func() {
		foes := vsFoes(room)
		w.abandonBattle(e)
		if e.fight != nil || len(room.members) != 0 {
			t.Errorf("掉线后房间应空：%d", len(room.members))
		}
		for _, f := range foes {
			if f.fight != nil {
				t.Errorf("对手 %s 没清干净", f.name)
			}
		}
		if ended.calls != 1 || ended.result != "abort" {
			t.Errorf("掉线应以 abort 调一次 onEnd：%d %q", ended.calls, ended.result)
		}
	})
	// 超时离场（BATTLE_TIME_LIMIT）：本体没下指令被请出，对手一起退场
	e2, _ := vsHero(t, w, "vstimeout")
	room2, ended2 := vsBegin(t, w, e2, 0, vsDefaultTeam(3, 0.6))
	w.Do(func() {
		foes := vsFoes(room2)
		room2.started = w.now().Add(-BattleTimeLimit - 1)
		w.turnTimeout(room2)
		if e2.fight != nil || len(room2.members) != 0 || ended2.calls != 1 || ended2.result != "abort" {
			t.Errorf("超时：房间应空且以 abort 调一次 onEnd：%d %d %q", len(room2.members), ended2.calls, ended2.result)
		}
		for _, f := range foes {
			if f.fight != nil {
				t.Errorf("超时：对手 %s 没清干净", f.name)
			}
		}
	})
}

// 求救、观战对这种战斗关掉。
func TestVsNoHelpNoWatch(t *testing.T) {
	w, _, _ := setup(t)
	e, _ := vsHero(t, w, "vsnohelp")
	w2, _ := vsHero(t, w, "vswatcher")
	room, _ := vsBegin(t, w, e, 0, vsDefaultTeam(2, 0.5))
	w.BattleHelp(e.id, true)
	w.Do(func() {
		defer w.abandonBattle(e)
		if room.help {
			t.Errorf("对手队伍战斗不能求救")
		}
		w2.x, w2.y, w2.dir = e.x+MOVE[0][0], e.y+MOVE[0][1], 4 // 站在本体旁边面向他
		w.watchEntry(w2, e)
		if w2.watch != nil || len(room.watchers) != 0 {
			t.Errorf("对手队伍战斗不能观战")
		}
	})
}

// 开了手动指挥的本体打对手队伍：对手仍是 AI（不被当成「等玩家下指令」）、不卡：队友等玩家，让路与超时都能走。
func TestVsManualSquadNotStuck(t *testing.T) {
	w, _, _ := setup(t)
	w.PrivateServer = true
	e, _ := vsHero(t, w, "vsmanual")
	w.Do(func() { w.setSquadManual(e, true) })
	room, _ := vsBegin(t, w, e, 4, vsDefaultTeam(5, 1.0))
	foesFilled := func(when string) {
		w.Do(func() {
			for _, f := range vsFoes(room) {
				ft := f.fight
				if w.squadManualFor(room, f) {
					t.Errorf("%s：对手不能被当成手动指挥", when)
				}
				if room.b.F[ft.slot].Alive() && ft.cmd == nil {
					t.Errorf("%s：对手 %s 欠人物指令", when, f.name)
				}
				if pf := room.b.F[ft.slot+5]; ft.pet >= 0 && pf != nil && pf.Alive() && ft.petCmd == nil {
					t.Errorf("%s：对手 %s 欠宠物指令", when, f.name)
				}
			}
		})
	}
	foesFilled("开战")
	t0 := turnOf(w, room)
	ownerCommands(w, e, "guard", -1)
	if n := turnOf(w, room); n != t0 {
		t.Fatalf("手动开着：队友还没下，不该结算：%d → %d", t0, n)
	}
	w.BattleSquadMode(e.id, false, true) // 让路：其余交给 AI
	if n := turnOf(w, room); n != t0+1 {
		t.Fatalf("让路后应结算一回合：%d → %d", t0, n)
	}
	foesFilled("第一回合后")
	// 下一回合：本体下完，队友仍等玩家；到时间补完再结算，不卡
	if e.fight == nil {
		return // 本体已被打倒结束了，没法再测
	}
	ownerCommands(w, e, "guard", -1)
	t1 := turnOf(w, room)
	w.Do(func() {
		if e.fight == nil {
			return
		}
		w.turnTimeout(room)
	})
	if n := turnOf(w, room); n != t1+1 && !(func() bool { var done bool; w.Do(func() { done = e.fight == nil }); return done })() {
		t.Errorf("到时间应补完队友并结算：%d → %d", t1, n)
	}
	w.Do(func() {
		if e.fight != nil {
			w.abandonBattle(e)
		}
	})
}

// BattleStart 送 Pvp=true，含 5 个对手、各自骑着宠、形象各不相同。
func TestVsBattleStartMessage(t *testing.T) {
	w, _, _ := setup(t)
	e, cl := vsHero(t, w, "vsmsg")
	cl.take()
	vsBegin(t, w, e, 0, vsDefaultTeam(5, 1.0))
	if st, ok := find[*proto.BattleStart](cl.take()); !ok || !st.Pvp || st.MySlot != 0 || len(st.Fighters) < 12 {
		t.Errorf("BattleStart 应送 Pvp、本体在 0、含 5 对手 5 宠：%+v", st)
	} else {
		sprites := map[int]bool{}
		for _, f := range st.Fighters {
			if f.Slot >= 10 && f.Slot < 15 {
				sprites[f.Sprite] = true
				if f.RideName == "" || f.RideHp <= 0 {
					t.Errorf("对手 %d 应骑着宠：%+v", f.Slot, f)
				}
			}
		}
		if len(sprites) != 5 {
			t.Errorf("5 个对手应是 5 个不同的形象：%v", sprites)
		}
	}
	w.Do(func() { w.abandonBattle(e) })
}

// 决斗里站在 1 边的陪打队友：目标是 0 边（以前一直假设敌人在 10..19，1 边的陪打打到了自己人那一侧）；
// 1 边的本体攻击也同步给自己的输出队友；0 边的陪打照旧打 1 边。
func TestDuelSide1Clones(t *testing.T) {
	w, _, _ := setup(t)
	ea, _ := vsHero(t, w, "duelaaa")
	eb, _ := vsHero(t, w, "duelbbb")
	w.Do(func() {
		ea.pets.Battle, eb.pets.Battle = -1, -1
		w.cloneAdd(ea, 2)
		w.cloneAdd(eb, 3)
		eb.cloneBossMode = true
		w.cloneSetRole(eb, "all", "dps")
		w.cloneSetRole(eb, "3", "healer")
		eb.x, eb.y = ea.x+MOVE[ea.dir][0], ea.y+MOVE[ea.dir][1]
		eb.dir = (ea.dir + 4) & 7
	})
	w.SetFlags(eb.id, fsParty|fsDuel)
	w.Duel(ea.id)
	w.Do(func() {
		defer func() {
			if ea.fight != nil {
				w.abandonBattle(ea)
			}
		}()
		if ea.fight == nil || !ea.fight.room.pvp || eb.fight == nil {
			t.Fatalf("应开打决斗：%+v %+v", ea.fight, eb.fight)
		}
		room := ea.fight.room
		count := 0
		for _, m := range room.members {
			if !m.isClone {
				continue
			}
			side := m.fight.slot / 10
			count++
			for _, c := range []*battle.Command{m.fight.cmd, m.fight.petCmd} {
				if c == nil {
					continue
				}
				switch {
				case c.Kind == battle.Attack:
					if c.Target/10 == side {
						t.Errorf("%s（%d 边）的攻击打到了自己这一边：目标 %d", m.name, side, c.Target)
					}
				case c.Kind == battle.Magic && cloneHostileMagic(c.Magic):
					if (c.Target == 20+side) || c.Target < 20 && c.Target/10 == side {
						t.Errorf("%s（%d 边）的异常精灵放在了自己这一边：目标 %d", m.name, side, c.Target)
					}
				case c.Kind == battle.Magic && (c.Magic.Func == "MAGIC_Recovery") && c.Target >= 20:
					if c.Target != 20+side {
						t.Errorf("%s（%d 边）的全体恢复应是自己这一边 %d：%d", m.name, side, 20+side, c.Target)
					}
				}
			}
		}
		if count != 5 {
			t.Fatalf("应有 5 个陪打队友：%d", count)
		}
		// 1 边的本体攻击 2 号：1 边的输出队友跟着打 2 号；0 边的记忆不受影响
		clearAll(room)
		w.submitCloneCommands(room, 0)
		c := battle.Command{Kind: battle.Attack, Target: 2}
		eb.fight.cmd = &c
		w.syncCloneFocusTarget(room, eb, c)
		if got := room.focusGet(1); got != 2 {
			t.Errorf("1 边的集火记忆应是 2：%d", got)
		}
		for _, m := range room.members {
			if m.isClone && m.cloneOwner == eb.id && m.cloneRole == cloneRoleDPS {
				if m.fight.cmd == nil || m.fight.cmd.Kind != battle.Attack || m.fight.cmd.Target != 2 {
					t.Errorf("1 边的输出队友应跟着打 2：%+v", m.fight.cmd)
				}
			}
		}
		// 本体这回合不攻击：1 边的输出队友继续打 2 号（记忆）
		room.b.F[2].HP = max(1, room.b.F[2].HP)
		clearAll(room)
		w.submitCloneCommands(room, 0)
		for _, m := range room.members {
			if m.isClone && m.cloneOwner == eb.id && m.cloneRole == cloneRoleDPS && room.b.F[2].Alive() {
				if m.fight.cmd == nil || m.fight.cmd.Target != 2 {
					t.Errorf("集火记忆：1 边的输出队友应继续打 2：%+v", m.fight.cmd)
				}
			}
		}
		// 0 边的陪打照旧打 1 边
		for _, m := range room.members {
			if m.isClone && m.cloneOwner == ea.id && m.fight.cmd != nil && m.fight.cmd.Kind == battle.Attack && m.fight.cmd.Target < 10 {
				t.Errorf("0 边的陪打应打 1 边：%+v", m.fight.cmd)
			}
		}
	})
}

// GM 指令：非 GM 没有效果；GM 能开默认阵（人数、强度）、预置主题阵；参数不对只回话不开战。
func TestVsGMCommand(t *testing.T) {
	w, _, _ := setup(t)
	e, cl := vsHero(t, w, "vsgm")
	// 非 GM：什么也不会发生
	w.GmCommand(e.id, "/vsteam 3 0.7")
	w.Do(func() {
		if e.fight != nil {
			t.Fatalf("非 GM 不能开")
		}
		e.gm = true
	})
	cl.take()
	for _, bad := range []string{"/vsteam 0", "/vsteam 6", "/vsteam 3 0.4", "/vsteam 3 1.3", "/vsteam 3 abc", "/vsteam 没有这个阵", "/vsteam 3 NaN"} {
		w.GmCommand(e.id, bad)
		w.Do(func() {
			if e.fight != nil {
				t.Errorf("%q 不该开战", bad)
				w.abandonBattle(e)
			}
		})
	}
	w.GmCommand(e.id, "/vsteam list")
	if txt := fmtMsgs(cl.take()); !strings.Contains(txt, "毒雾游击队") {
		t.Errorf("list 应列出预置阵：%s", txt)
	}
	for _, c := range []struct {
		cmd  string
		n    int
		str  float64
		name string
	}{{"/vsteam", 5, 1.0, ""}, {"/vsteam 3 0.7", 3, 0.7, ""}, {"/vsteam 毒雾游击队", 5, 0.9, "毒雾游击队"}, {"/vsteam 重击战斧队 1.2", 5, 1.2, "重击战斧队"}, {"/vsteam 圣兽卫队", 5, 1.1, "圣兽卫队"}} {
		w.GmCommand(e.id, c.cmd)
		w.Do(func() {
			if e.fight == nil || !e.fight.room.vsTeam {
				t.Errorf("%q 应开战", c.cmd)
				return
			}
			foes := vsFoes(e.fight.room)
			if len(foes) != c.n {
				t.Errorf("%q 应 %d 名对手：%d", c.cmd, c.n, len(foes))
			}
			wantPts := int(math.Round(625 * c.str))
			for _, f := range foes {
				if got := f.char.Vital + f.char.Str + f.char.Tgh + f.char.Dex; got != wantPts {
					t.Errorf("%q 总点数应 %d：%d", c.cmd, wantPts, got)
				}
			}
			w.abandonBattle(e)
		})
	}
	// 战斗中再开：不动
	w.Do(func() { w.startBattleVsTeam(e, vsDefaultTeam(1, 0.5), nil) })
	w.GmCommand(e.id, "/vsteam 2")
	w.Do(func() {
		if e.fight != nil && len(vsFoes(e.fight.room)) != 1 {
			t.Errorf("战斗中再开不该换对手")
		}
		w.abandonBattle(e)
	})
}

// 预置主题阵打得起来：每个阵都能开战、造出的宠物与装备如定义。
func TestVsPresetsBattle(t *testing.T) {
	for _, p := range vsPresetTeams {
		w, _, g := setup(t)
		e, _ := vsHero(t, w, "vspre")
		room, _ := vsBegin(t, w, e, 0, p)
		w.Do(func() {
			defer w.abandonBattle(e)
			foes := vsFoes(room)
			if len(foes) != len(p.Members) {
				t.Fatalf("%s 应有 %d 名：%d", p.Name, len(p.Members), len(foes))
			}
			for i, f := range foes {
				md := p.Members[i]
				if md.Pet > 0 && f.pets.Pets[0].TempNo != g.Battle.Enemies[md.Pet].TempNo {
					t.Errorf("%s 第 %d 名战宠应是 %d：%+v", p.Name, i+1, md.Pet, f.pets.Pets[0])
				}
				if md.Ride == -1 && f.pets.Ride != -1 {
					t.Errorf("%s 第 %d 名不骑", p.Name, i+1)
				}
			}
		})
	}
}
