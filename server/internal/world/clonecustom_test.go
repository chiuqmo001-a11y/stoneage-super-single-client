package world

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"sa/server/internal/battle"
	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// 头目战配置的逐位定制（用户 2026-12-02 定，clonecustom.go）。

// customHero 叫出 4 个分身、切到头目战配置，并给本体摆好：身上穿合成爪 5072、道具栏里有合成斧头 14277（另有一件重复的 5072 与头盔 8078）、
// 寄放里有贝洛萨棍棒 191 与青藤护身符 2159；宠物栏有红人龙（出战）、老虎（骑）、再放一只 54 人龙；寄放里一只 56 人龙。
func customHero(t *testing.T, w *World, name string) (id int) {
	t.Helper()
	id = mateHero(t, w, name, 40, 35, 38)
	w.Do(func() {
		e := w.players[id]
		g := w.game
		e.inv[data.SlotArm] = w.newItem(g.Items[5072])
		e.inv[data.EquipSlots] = w.newItem(g.Items[14277])
		e.inv[data.EquipSlots+1] = w.newItem(g.Items[5072])
		e.inv[data.EquipSlots+2] = w.newItem(g.Items[8078])
		setPoolItems(w, e, []*Item{w.newItem(g.Items[191]), w.newItem(g.Items[2159])})
		if i := w.addPet(e, w.createAuthenticPet(54, e.char.ID, false)); i < 0 {
			t.Fatal("宠物栏该有空格")
		}
		addPoolPets(w, e, w.createAuthenticPet(56, e.char.ID, false))
		w.cloneAdd(e, partyMax-1)
		w.handleCloneAndWarpCmd(e, "/clone preset boss")
		if !e.cloneBossMode || len(mates(e)) != 4 {
			t.Fatal("应是头目战配置、4 个分身")
		}
	})
	return id
}

func cfgKV(t *testing.T, w *World, charID int64) string {
	t.Helper()
	raw, err := w.db.GetKV(context.Background(), cloneCfgKey(charID))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// armID 是分身 m 武器栏的道具编号（没有回 0）。
func slotID(m *entity, slot int) int {
	if it := m.inv[slot]; it != nil {
		return it.ID
	}
	return 0
}

// defaultBossAlloc 是什么都没定制时头目战配置分身 m 的配点（档案配点，同档案的两个靠个性错开一两点）。
func defaultBossAlloc(e, m *entity) [4]int {
	p := cloneProfileFor(m.cloneRole, cloneRoleOrdinal(e, m))
	style := cloneStyleFor(m.cloneRole, m.cloneMate.trait)
	if m.cloneRole == cloneRoleHealer {
		style = cloneHealerStyleFor(e, m, m.cloneMate.trait)
	}
	style.w = p.Alloc
	tr := max(0, m.cloneMate.trait) % 4
	style.w[0] += tr
	style.w[2] -= tr
	return cloneAllocate(cloneMatePoints, style.w)
}

// 可选装备清单只含本体身上、道具栏、随身寄放里的；去重；头盔与别的类别不列；没有的不在清单里，选了被拒（服务端校验，不是只靠界面不列）。
func TestCloneCustomGearOptionsAndValidation(t *testing.T) {
	w, _, _ := setup(t)
	id := customHero(t, w, "cgear")
	cl := w.players[id].client.(*fakeClient)
	w.Do(func() {
		e := w.players[id]
		weapons, armors, decos := w.cloneGearOptions(e)
		ids := func(o []proto.CloneItemOpt) map[int]string {
			m := map[int]string{}
			for _, x := range o {
				if _, dup := m[x.ID]; dup {
					t.Fatalf("清单该按道具编号去重：%d", x.ID)
				}
				m[x.ID] = x.Where
			}
			return m
		}
		wm, dm := ids(weapons), ids(decos)
		if len(wm) != 3 || wm[5072] != "穿着" || wm[14277] != "道具栏" || wm[191] != "寄放" {
			t.Fatalf("武器清单应是身上 5072、道具栏 14277、寄放 191：%v", wm)
		}
		if len(dm) != 1 || dm[2159] != "寄放" {
			t.Fatalf("饰品清单应只有寄放里的 2159：%v", dm)
		}
		if len(armors) != 0 {
			t.Fatalf("玩家没有铠甲，不该列（默认真．灵力铠是档案的，不算他有）：%v", armors)
		}
		if _, ok := wm[165]; ok || wm[8078] != "" {
			t.Fatal("没有的、头盔都不该在清单里")
		}
		for _, o := range weapons {
			if o.Name == "" || o.Info == "" {
				t.Fatalf("每项要有名字和一句效果说明：%+v", o)
			}
		}

		// 选没有的：被拒、不改存档、不改装备（165 玩家没有；1292 玩家没有铠甲；8078 头盔不可选；武器栏不能放饰品）
		before := cfgKV(t, w, e.char.ID)
		for _, c := range []struct {
			field string
			val   string
		}{{"weapon", "165"}, {"armor", "1292"}, {"deco1", "2490"}, {"weapon", "8078"}, {"weapon", "2159"}, {"deco2", "191"}, {"weapon", "999999"}, {"weapon", "abc"}} {
			cl.take()
			w.cloneConfigure(e, 1, c.field, c.val)
			red := false
			for _, m := range cl.take() {
				if c, ok := m.(*proto.ChatMsg); ok && c.Color == colorRed && strings.HasPrefix(c.Text, "【分身配置】") {
					red = true
				}
			}
			if !red {
				t.Fatalf("选 %s=%s 该被拒并红字提示", c.field, c.val)
			}
		}
		if cfgKV(t, w, e.char.ID) != before || !w.cloneCfgOf(e).empty() {
			t.Fatal("被拒的请求不该改存档")
		}
		if slotID(mates(e)[0], data.SlotArm) != 5072 {
			t.Fatalf("1 号默认武器应还是档案的 5072：%d", slotID(mates(e)[0], data.SlotArm))
		}

		// 选有的：身上的、道具栏的、寄放的都行；四个队友可以选同一件（不扣、不限件数）
		w.cloneConfigure(e, 1, "weapon", "14277")
		w.cloneConfigure(e, 2, "weapon", "14277")
		w.cloneConfigure(e, 3, "weapon", "191")
		w.cloneConfigure(e, 4, "deco1", "2159")
		w.cloneConfigure(e, 1, "deco1", "2159")
		ms := mates(e)
		if slotID(ms[0], data.SlotArm) != 14277 || slotID(ms[1], data.SlotArm) != 14277 || slotID(ms[2], data.SlotArm) != 191 {
			t.Fatalf("武器：%d %d %d", slotID(ms[0], data.SlotArm), slotID(ms[1], data.SlotArm), slotID(ms[2], data.SlotArm))
		}
		if slotID(ms[3], data.SlotDeco1) != 2159 || slotID(ms[0], data.SlotDeco1) != 2159 {
			t.Fatal("饰品 1 该换成 2159")
		}
		// 本体的东西一件没少，队友拿的是复制品
		if slotID(e, data.SlotArm) != 5072 || e.inv[data.EquipSlots] == nil || e.inv[data.EquipSlots].ID != 14277 || w.poolItemCount(e) != 2 {
			t.Fatal("本体的装备、道具栏、寄放都不该被动")
		}
		if ms[0].inv[data.SlotArm] == e.inv[data.EquipSlots] || ms[0].inv[data.SlotArm] == ms[1].inv[data.SlotArm] {
			t.Fatal("队友拿到的该是各自的复制品")
		}
		// 头盔与铠甲不动：仍是统一的头盔、真．灵力铠
		for _, m := range ms {
			if slotID(m, data.SlotHead) != cloneHelmetItem || slotID(m, data.SlotBody) != cloneArmorItem {
				t.Fatalf("头盔、铠甲该保持默认：%d %d", slotID(m, data.SlotHead), slotID(m, data.SlotBody))
			}
		}
		// 一个饰品栏已经戴了、玩家又只有一件：另一个饰品栏不重复戴
		w.cloneConfigure(e, 1, "deco2", "2159")
		if slotID(mates(e)[0], data.SlotDeco2) == 2159 {
			t.Fatal("只有一件 2159，不该两个饰品栏都戴")
		}
		// 选「默认」回到档案
		w.cloneConfigure(e, 1, "weapon", "auto")
		if slotID(mates(e)[0], data.SlotArm) != 5072 {
			t.Fatal("选默认应回到档案武器")
		}
	})
}

// 选了铠甲：玩家得有一件铠才能选；列出来的是他有的铠。
func TestCloneCustomArmorFromOwnedOnly(t *testing.T) {
	w, _, _ := setup(t)
	id := customHero(t, w, "carmor")
	w.Do(func() {
		e := w.players[id]
		e.inv[data.SlotBody] = w.newItem(w.game.Items[29902]) // 本体穿新手滋润铠
		_, armors, _ := w.cloneGearOptions(e)
		if len(armors) != 1 || armors[0].ID != 29902 || armors[0].Where != "穿着" {
			t.Fatalf("铠甲清单应只有身上的新手滋润铠：%+v", armors)
		}
		w.cloneConfigure(e, 2, "armor", "29902")
		if slotID(mates(e)[1], data.SlotBody) != 29902 {
			t.Fatalf("2 号该穿上本体的铠：%d", slotID(mates(e)[1], data.SlotBody))
		}
		w.cloneConfigure(e, 2, "armor", "1292") // 玩家没有真．灵力铠
		if slotID(mates(e)[1], data.SlotBody) != 29902 {
			t.Fatal("没有的铠被拒后，原来选的不变")
		}
	})
}

// 可选宠物只有本体宠物栏、随身寄放里的；选没有的被拒；队友带复制品，本体的宠物一只不少。
func TestCloneCustomPets(t *testing.T) {
	w, _, _ := setup(t)
	id := customHero(t, w, "cpet")
	w.Do(func() {
		e := w.players[id]
		opts := w.clonePetOptions(e)
		refs := map[string]string{}
		for _, o := range opts {
			refs[o.Ref] = o.Where
		}
		if len(opts) != 4 || refs["b:0"] != "宠物栏" || refs["b:1"] != "宠物栏" || refs["b:2"] != "宠物栏" || refs["p:0"] != "寄放" {
			t.Fatalf("宠物清单应是宠物栏 3 只 + 寄放 1 只：%v", refs)
		}
		for _, bad := range []string{"b:3", "b:4", "p:1", "p:9", "b:-1", "x:0", "eid:1797", "0", "b:"} {
			w.cloneConfigure(e, 1, "pet", bad)
			if w.cloneCfgOf(e).Slots[0].Pet != nil {
				t.Fatalf("没有的宠物 %q 该被拒", bad)
			}
		}
		// 宠物栏的
		w.cloneConfigure(e, 1, "pet", "b:2")
		m := mates(e)[0]
		if m.pets.Battle != 2 || m.pets.Pets[2] == nil || m.pets.Pets[2].TempNo != e.pets.Pets[2].TempNo || m.pets.Pets[2] == e.pets.Pets[2] {
			t.Fatalf("1 号该带本体第 3 格宠物的复制品：battle=%d", m.pets.Battle)
		}
		if m.pets.Pets[0] == nil || m.pets.Pets[3] == nil {
			t.Fatal("自己的战宠与备用宠照旧放着")
		}
		// 寄放的当备用宠（3 格），本体宠物栏、寄放不动
		w.cloneConfigure(e, 1, "spare", "p:0")
		m = mates(e)[0]
		if m.pets.Pets[3] == nil || m.pets.Pets[3].TempNo != w.poolPets(e)[0].TempNo || m.pets.Pets[3] == w.poolPets(e)[0] {
			t.Fatal("1 号备用宠该是寄放里那只的复制品")
		}
		if w.poolPetCount(e) != 1 || e.pets.Pets[2] == nil {
			t.Fatal("本体的宠物栏、寄放都不该被动")
		}
		// 寄放的当出战宠
		w.cloneConfigure(e, 2, "pet", "p:0")
		if m2 := mates(e)[1]; m2.pets.Battle != 2 || m2.pets.Pets[2].EnemyID != 56 {
			t.Fatalf("2 号出战宠该是寄放的 56 人龙：%+v", m2.pets.Pets[2])
		}
		// 选随机：回到自己抽的战宠
		w.cloneConfigure(e, 1, "pet", "auto")
		if m = mates(e)[0]; m.pets.Battle != 0 || m.pets.Pets[2] != nil {
			t.Fatalf("选随机应回到自己的战宠：battle=%d", m.pets.Battle)
		}
		// 宠物换了格：按特征找回，不会指到别的宠物
		w.cloneConfigure(e, 3, "pet", "b:2")
		want := clonePetSig(e.pets.Pets[2])
		e.pets.Pets[4], e.pets.Pets[2] = e.pets.Pets[2], nil
		w.alignCloneMates(e)
		if m3 := mates(e)[2]; m3.pets.Battle != 2 || m3.pets.Pets[2].EnemyID != 54 || w.cloneCfgOf(e).Slots[2].Pet.Sig != want {
			t.Fatal("宠物从 3 格挪到 5 格，指定应跟着特征走")
		}
		// 指定的宠物不在了（本体放生）：退回随机，存档的记录留着
		e.pets.Pets[4] = nil
		w.alignCloneMates(e)
		if m3 := mates(e)[2]; m3.pets.Battle != 0 || m3.pets.Pets[2] != nil {
			t.Fatalf("宠物不在了该退回随机：battle=%d", m3.pets.Battle)
		}
		if w.cloneCfgOf(e).Slots[2].Pet == nil {
			t.Fatal("存档里的记录该留着")
		}
	})
}

// 头目战配置的定制：解散分身、重新登录都还在；队伍解散只把模式复位成刷怪；重置回到默认档案并清掉存档。
func TestCloneCustomPersistAndReset(t *testing.T) {
	w, db, _ := setup(t)
	id := customHero(t, w, "cpersist")
	var charID, accID int64
	var defGear [4][5]int
	w.Do(func() {
		e := w.players[id]
		charID, accID = e.char.ID, e.char.AccountID
		for i, m := range mates(e) { // 什么都没定制时的样子
			for j, s := range []int{data.SlotHead, data.SlotBody, data.SlotArm, data.SlotDeco1, data.SlotDeco2} {
				defGear[i][j] = slotID(m, s)
			}
		}
		if cfgKV(t, w, charID) != "" {
			t.Fatal("没定制过不该有存档")
		}
		w.cloneConfigure(e, 1, "weapon", "14277")
		w.cloneConfigure(e, 2, "stat", "tank_doc")
		w.cloneConfigure(e, 2, "elem", "w5f5")
		w.cloneConfigure(e, 3, "pet", "b:2")
		w.cloneConfigure(e, 4, "spare", "p:0")
		w.handleCloneAndWarpCmd(e, "/clone role 2 healer") // 头目战配置下定位也记进存档
		m2 := mates(e)[1]
		if got := [4]int{m2.char.Vital, m2.char.Str, m2.char.Tgh, m2.char.Dex}; got != cloneAllocate(cloneMatePoints, cloneStatProfiles["tank_doc"]) {
			t.Fatalf("加点方案该按权重分 625 点：%v", got)
		}
		if m2.char.Earth != 0 || m2.char.Water != 5 || m2.char.Fire != 5 || m2.char.Wind != 0 {
			t.Fatalf("四属性该是水 5 火 5：%d/%d/%d/%d", m2.char.Earth, m2.char.Water, m2.char.Fire, m2.char.Wind)
		}
		if cfgKV(t, w, charID) == "" {
			t.Fatal("改了配置就该存档")
		}
		saved := cfgKV(t, w, charID)

		// 解散分身：模式复位成刷怪，存档不动
		w.handleCloneAndWarpCmd(e, "/clone clear")
		if e.cloneBossMode || cfgKV(t, w, charID) != saved {
			t.Fatal("解散只复位模式，不动存档")
		}
		// 新建队伍从刷怪开始（行为不变），定制不生效
		w.cloneAdd(e, partyMax-1)
		for _, m := range mates(e) {
			grindMateOK(t, w, e, m)
		}
		// 再切头目：自动套用
		w.handleCloneAndWarpCmd(e, "/clone preset boss")
		ms := mates(e)
		if slotID(ms[0], data.SlotArm) != 14277 || ms[1].cloneRole != cloneRoleHealer || ms[1].char.Water != 5 ||
			ms[2].pets.Battle != 2 || ms[3].pets.Pets[3] == nil || ms[3].pets.Pets[3].EnemyID != 56 {
			t.Fatal("切回头目配置该自动套用记住的定制")
		}
	})

	// 重新登录：新的角色实体，配置从 KV 读回来
	var cl Client
	w.Do(func() {
		e := w.players[id]
		w.itemsChanged(e) // 本体的装备、宠物先存好，重登后才有东西可选
		w.petsChanged(e)
		w.saveProgress(e)
		cl = e.client
	})
	w.Leave(id, cl)
	w.Flush(5 * time.Second)
	saved, err := db.GetCharacter(context.Background(), accID, charID)
	if err != nil {
		t.Fatal(err)
	}
	cl2 := &fakeClient{}
	w.Enter(saved, cl2)
	w.Do(func() {
		e := w.players[id]
		if e.cloneCfg != nil || e.cloneBossMode {
			t.Fatal("新上线的角色没有载入配置、是刷怪配置")
		}
		w.cloneAdd(e, partyMax-1)
		w.handleCloneAndWarpCmd(e, "/clone preset boss")
		ms := mates(e)
		if slotID(ms[0], data.SlotArm) != 14277 {
			t.Fatalf("重登后 1 号武器该还是 14277（本体的斧头还在道具栏里）：%d", slotID(ms[0], data.SlotArm))
		}
		if ms[1].cloneRole != cloneRoleHealer || ms[1].char.Water != 5 || ms[1].char.Fire != 5 {
			t.Fatal("重登后 2 号的定位、属性该还在")
		}
		if got := [4]int{ms[1].char.Vital, ms[1].char.Str, ms[1].char.Tgh, ms[1].char.Dex}; got != cloneAllocate(cloneMatePoints, cloneStatProfiles["tank_doc"]) {
			t.Fatalf("重登后 2 号加点：%v", got)
		}
		if ms[2].pets.Battle != 2 {
			t.Fatalf("重登后 3 号的出战宠指定该还在（宠物栏那只）：%d %+v %d", ms[2].pets.Battle, w.cloneCfgOf(e).Slots[2].Pet, len(e.pets.Pets))
		}

		// 重置：回到默认档案，存档清掉
		w.handleCloneAndWarpCmd(e, "/clone reset")
		if cfgKV(t, w, charID) != "" || !w.cloneCfgOf(e).empty() {
			t.Fatal("重置该清掉存档")
		}
		for i, m := range mates(e) {
			for j, s := range []int{data.SlotHead, data.SlotBody, data.SlotArm, data.SlotDeco1, data.SlotDeco2} {
				if slotID(m, s) != defGear[i][j] {
					t.Fatalf("重置后 %d 号装备栏 %d 该回到默认档案：%d 原 %d", i+1, s, slotID(m, s), defGear[i][j])
				}
			}
			if got := [4]int{m.char.Vital, m.char.Str, m.char.Tgh, m.char.Dex}; got != defaultBossAlloc(e, m) {
				t.Fatalf("重置后 %d 号加点该回到默认：%v", i+1, got)
			}
			if m.cloneRole != cloneBossRoles[i] {
				t.Fatalf("重置后 %d 号定位该回到预设：%s", i+1, m.cloneRole)
			}
			if m.char.Earth != e.char.Earth {
				t.Fatal("重置后属性该跟本体")
			}
			bossMateOK(t, m)
		}
	})
}

// /clone preset grind 不改头目战配置的存档；刷怪配置下发来的定制请求被拒、不生效。
func TestCloneCustomGrindUntouched(t *testing.T) {
	w, _, _ := setup(t)
	id := customHero(t, w, "cgrind")
	cl := w.players[id].client.(*fakeClient)
	w.Do(func() {
		e := w.players[id]
		w.cloneConfigure(e, 1, "weapon", "14277")
		w.cloneConfigure(e, 2, "stat", "pwr_atk")
		w.handleCloneAndWarpCmd(e, "/clone role 3 healer")
		saved := cfgKV(t, w, e.char.ID)
		if saved == "" {
			t.Fatal("应已存档")
		}

		w.handleCloneAndWarpCmd(e, "/clone preset grind")
		if cfgKV(t, w, e.char.ID) != saved {
			t.Fatal("preset grind 不能改头目战配置的存档")
		}
		for _, m := range mates(e) {
			grindMateOK(t, w, e, m) // 刷怪配置：定制不生效
		}
		if mates(e)[2].cloneRole != cloneRoleDPS { // 刷怪的阵容是 3 输出 + 1 奶妈，不吃头目战存档里的定位
			t.Fatalf("刷怪配置的定位不该用头目战存档：%s", mates(e)[2].cloneRole)
		}
		// 刷怪配置下的定制请求：拒绝，红字，不生效、不存
		for _, c := range [][3]string{{"1", "weapon", "14277"}, {"2", "stat", "spd_ctrl"}, {"1", "elem", "w10"}, {"1", "pet", "b:2"}, {"1", "spare", "p:0"}, {"0", "reset", ""}} {
			cl.take()
			slot := int(c[0][0] - '0')
			w.cloneConfigure(e, slot, c[1], c[2])
			red := false
			for _, m := range cl.take() {
				if x, ok := m.(*proto.ChatMsg); ok && x.Color == colorRed && strings.Contains(x.Text, "头目配置才能改") {
					red = true
				}
			}
			if !red {
				t.Fatalf("刷怪配置下 %v 该被拒", c)
			}
		}
		if cfgKV(t, w, e.char.ID) != saved {
			t.Fatal("被拒的请求不该改存档")
		}
		for _, m := range mates(e) {
			grindMateOK(t, w, e, m)
		}
		// 回头目：存档还在
		w.handleCloneAndWarpCmd(e, "/clone preset boss")
		if slotID(mates(e)[0], data.SlotArm) != 14277 || mates(e)[2].cloneRole != cloneRoleHealer {
			t.Fatal("回头目配置该还是记住的那份")
		}
	})
}

// 什么都没定制时，头目战配置的结果就是档案：装备（铠、头盔、武器、饰品）、配点、属性、宠物都和档案一样。
func TestCloneCustomDefaultsUnchanged(t *testing.T) {
	w, _, _ := setup(t)
	id := customHero(t, w, "cdefault")
	w.Do(func() {
		e := w.players[id]
		if !w.cloneCfgOf(e).empty() {
			t.Fatal("没定制过")
		}
		for i, m := range mates(e) {
			bossMateOK(t, m)
			p := cloneProfileFor(m.cloneRole, cloneRoleOrdinal(e, m))
			if p == nil {
				t.Fatal("每个位置该有档案")
			}
			want := map[int]int{}
			for _, x := range p.Items {
				want[x.slot] = x.item
			}
			for _, s := range []int{data.SlotArm, data.SlotDeco1, data.SlotDeco2} {
				if slotID(m, s) != want[s] {
					t.Fatalf("%d 号栏位 %d 该是档案的 %d：%d", i+1, s, want[s], slotID(m, s))
				}
			}
			if got := [4]int{m.char.Vital, m.char.Str, m.char.Tgh, m.char.Dex}; got != defaultBossAlloc(e, m) {
				t.Fatalf("%d 号配点该是档案的：%v", i+1, got)
			}
			if m.char.Earth != e.char.Earth || m.char.Water != e.char.Water {
				t.Fatal("属性默认跟本体")
			}
			if m.pets.Battle != 0 || m.pets.Pets[2] != nil || m.pets.Pets[0] == nil {
				t.Fatalf("宠物默认是自己随机抽的战宠：battle=%d", m.pets.Battle)
			}
		}
		// 不带存档时，对齐不会去读寄放或写 KV
		if cfgKV(t, w, e.char.ID) != "" {
			t.Fatal("没改就不该有存档")
		}
	})
}

// 记住的装备后来不在了（卖了、丢了、换了）：那一格退回默认，存档里的记录留着，东西回来又生效。
func TestCloneCustomGearGoneFallsBack(t *testing.T) {
	w, _, _ := setup(t)
	id := customHero(t, w, "cgone")
	w.Do(func() {
		e := w.players[id]
		w.cloneConfigure(e, 1, "weapon", "14277")
		w.cloneConfigure(e, 3, "weapon", "191")
		w.cloneConfigure(e, 1, "deco2", "2159")
		if slotID(mates(e)[0], data.SlotArm) != 14277 || slotID(mates(e)[2], data.SlotArm) != 191 || slotID(mates(e)[0], data.SlotDeco2) != 2159 {
			t.Fatal("先确认选上了")
		}
		e.inv[data.EquipSlots] = nil // 斧头丢了
		setPoolItems(w, e, nil)      // 寄放取空
		w.alignCloneMates(e)
		ms := mates(e)
		if slotID(ms[0], data.SlotArm) != 5072 { // 1 号档案武器
			t.Fatalf("1 号武器该退回默认 5072：%d", slotID(ms[0], data.SlotArm))
		}
		if slotID(ms[2], data.SlotArm) != 191 { // 3 号档案武器本来就是 191
			t.Fatalf("3 号默认武器是 191：%d", slotID(ms[2], data.SlotArm))
		}
		if slotID(ms[0], data.SlotDeco2) != 0 { // 1 号档案没有饰品
			t.Fatalf("1 号饰品 2 该退回默认（空）：%d", slotID(ms[0], data.SlotDeco2))
		}
		c := w.cloneCfgOf(e).Slots
		if c[0].Weapon != 14277 || c[0].Deco2 != 2159 {
			t.Fatal("存档里的记录该留着")
		}
		// 名册里指定栏回报成默认（0）
		r := w.buildCloneRoster(e)
		if r.Slots[0].Weapon != 0 || r.Slots[0].Deco2 != 0 {
			t.Fatalf("名册该把失效的指定显示为默认：%d %d", r.Slots[0].Weapon, r.Slots[0].Deco2)
		}
		e.inv[data.EquipSlots] = w.newItem(w.game.Items[14277]) // 东西回来
		w.alignCloneMates(e)
		if slotID(mates(e)[0], data.SlotArm) != 14277 {
			t.Fatal("东西回来该又生效")
		}
	})
}

// 照抄本人开着时定制不生效；玩家一改定制（不含定位）就自动关掉照抄；战斗中不能改。
func TestCloneCustomMirrorAndFight(t *testing.T) {
	w, _, _ := setup(t)
	id := customHero(t, w, "cmirror")
	cl := w.players[id].client.(*fakeClient)
	w.Do(func() {
		e := w.players[id]
		w.cloneConfigure(e, 1, "weapon", "14277")
		w.handleCloneAndWarpCmd(e, "/clone mirror on")
		for _, m := range mates(e) {
			mirrorSame(t, w, e, m) // 照抄：定制不生效
		}
		w.handleCloneAndWarpCmd(e, "/clone role 1 healer")
		if !e.cloneMirror {
			t.Fatal("改定位不该关照抄")
		}
		w.cloneConfigure(e, 2, "stat", "pwr_atk")
		if e.cloneMirror {
			t.Fatal("改了定制该自动关掉照抄本人")
		}
		if slotID(mates(e)[0], data.SlotArm) != 14277 {
			t.Fatal("关掉照抄后记住的定制该生效")
		}

		e.fight = &fight{}
		cl.take()
		before := cfgKV(t, w, e.char.ID)
		w.cloneConfigure(e, 1, "weapon", "auto")
		w.cloneConfigure(e, 0, "reset", "")
		red := 0
		for _, m := range cl.take() {
			if x, ok := m.(*proto.ChatMsg); ok && x.Color == colorRed && strings.Contains(x.Text, "战斗中") {
				red++
			}
		}
		if red != 2 || cfgKV(t, w, e.char.ID) != before {
			t.Fatalf("战斗中该红字拒绝并不改存档：红字 %d", red)
		}
		e.fight = nil
	})
}

// 名册里有定位、指定的装备与宠物、可选清单，客户端面板靠它画。
func TestCloneRosterContent(t *testing.T) {
	w, _, _ := setup(t)
	id := customHero(t, w, "croster")
	cl := w.players[id].client.(*fakeClient)
	w.Do(func() {
		e := w.players[id]
		cl.take()
		w.cloneConfigure(e, 1, "weapon", "14277")
		w.cloneConfigure(e, 1, "stat", "spd_atk")
		w.cloneConfigure(e, 1, "pet", "p:0")
		var r *proto.CloneRoster
		for _, m := range cl.take() {
			if x, ok := m.(*proto.CloneRoster); ok {
				r = x
			}
		}
		if r == nil {
			t.Fatal("改完该回传名册")
		}
		if r.Mode != "boss" || len(r.Slots) != 4 || len(r.Weapons) != 3 || len(r.Decos) != 1 || len(r.Pets) != 4 {
			t.Fatalf("名册：mode=%s 位置 %d 武器 %d 饰品 %d 宠物 %d", r.Mode, len(r.Slots), len(r.Weapons), len(r.Decos), len(r.Pets))
		}
		s := r.Slots[0]
		if s.Weapon != 14277 || s.Stat != "spd_atk" || s.Pet != "p:0" || s.WeaponName == "" || s.PetName == "" || s.Level != cloneMateLevel || s.MaxHp <= 0 {
			t.Fatalf("1 号：%+v", s)
		}
		if r.Slots[1].Weapon != 0 || r.Slots[1].Pet != "" {
			t.Fatal("没指定的位置该是默认")
		}
		// 刷怪配置的名册不带指定
		w.handleCloneAndWarpCmd(e, "/clone preset grind")
		for _, m := range cl.take() {
			if x, ok := m.(*proto.CloneRoster); ok {
				r = x
			}
		}
		if r.Mode != "grind" || r.Slots[0].Weapon != 0 || r.Slots[0].Stat != "" {
			t.Fatalf("刷怪配置的名册不该显示头目战的指定：%+v", r.Slots[0])
		}
	})
}

// 表里的方案都有对应的有效权重 / 属性点（客户端的钮和这里的键一一对应）。
func TestCloneCustomTables(t *testing.T) {
	for k, wt := range cloneStatProfiles {
		if wt[0]+wt[1]+wt[2]+wt[3] != 100 {
			t.Errorf("加点方案 %s 权重合计应为 100：%v", k, wt)
		}
	}
	for k, ep := range cloneElemProfiles {
		if ep[0]+ep[1]+ep[2]+ep[3] != 10 {
			t.Errorf("属性方案 %s 合计应为 10：%v", k, ep)
		}
	}
	if len(cloneStatProfiles) != 7 || len(cloneElemProfiles) != 8 {
		t.Errorf("加点方案 7 种 + 默认、四属性 8 种 + 跟本体：%d %d", len(cloneStatProfiles), len(cloneElemProfiles))
	}
}

// A1：头目模式下同时指定出战宠与备用宠时，备用宠（3 格）排在随机宠（0 格）之前，出战宠被打飞后先招玩家指定的备用宠。
func TestCloneBossSparePriorityOverRandom(t *testing.T) {
	w, _, g := setup(t)
	w.PrivateServer = true
	id := mateHero(t, w, "bossspare", 120, 80, 0)
	w.Do(func() {
		e := w.players[id]
		p1 := w.createAuthenticPet(54, e.char.ID, false)
		p2 := w.createAuthenticPet(56, e.char.ID, false)
		p1.Level, p2.Level = 100, 100
		p1.HP, p2.HP = w.petMaxHP(p1), w.petMaxHP(p2)
		w.addPet(e, p1)
		w.addPet(e, p2)
		w.cloneAdd(e, 1)
		e.cloneBossMode = true
		w.cloneConfigure(e, 1, "pet", "b:0")
		w.cloneConfigure(e, 1, "spare", "b:1")
		m := mates(e)[0]
		if m.pets.Battle != 2 || len(m.cloneMate.spares) < 1 || m.cloneMate.spares[0] != 3 {
			t.Fatalf("配了备用宠时 3 格应排在随机 0 格之前：battle=%d spares=%v", m.pets.Battle, m.cloneMate.spares)
		}
		if g.Battle == nil {
			t.Skip("无战斗数据")
		}
		ene := petEnemy(t, g, 1)
		f := enemyFighter(w, ene, 20, 15)
		w.startBattleWith(e, []*battle.Fighter{f}, nil, func(string, []*entity) {})
		ft := m.fight
		ft.petUsed[2] = true
		ft.b.F[ft.slot+5].Flown = true
		if got := w.cloneSpareSlot(m, ft, ft.b); got != 3 {
			t.Fatalf("出战宠飞走后应招出配置的备用宠 3 格，实测 %d", got)
		}
		w.abandonBattle(e)
	})
}

// 头目模式坐骑定制与一键「统一坐骑」：
//   - 白虎(1610)+白虎骑乘证：ride_all 一键让全部 4 名队友骑上白虎且合成形象有效；
//   - 基础四色老虎(307 绿虎)：ride_all 自动适配各队友同人物编号的对应色系形象，全队 4 人都能骑上；
//   - 单人 ride 定制、ride_all "auto" 恢复默认，以及不可骑乘宠物被拒绝。
func TestCloneBossUnifiedAndPerSlotRide(t *testing.T) {
	w, _, _ := setup(t)
	w.PrivateServer = true
	id := mateHero(t, w, "bossride", 140, 0, 0)
	cl := w.players[id].client.(*fakeClient)
	w.Do(func() {
		e := w.players[id]
		// 给本体放入：白虎(1610)+证书、绿虎(307)、绿人龙(54，不可骑乘)
		wt := w.createAuthenticPet(1610, e.char.ID, false)
		gt := w.createAuthenticPet(307, e.char.ID, false)
		dr := w.createAuthenticPet(54, e.char.ID, false)
		wt.Level, gt.Level, dr.Level = 140, 140, 140
		wt.HP, gt.HP, dr.HP = w.petMaxHP(wt), w.petMaxHP(gt), w.petMaxHP(dr)
		wtRef := fmt.Sprintf("b:%d", w.addPet(e, wt))
		gtRef := fmt.Sprintf("b:%d", w.addPet(e, gt))
		drRef := fmt.Sprintf("b:%d", w.addPet(e, dr))
		if idx := w.game.Ride.LicenceIndex(wt.Sprite); idx >= 0 {
			e.pets.Licence[0] |= 1 << idx
		}

		w.cloneAdd(e, 4)
		w.handleCloneAndWarpCmd(e, "/clone preset boss")

		// 1. 统一坐骑：全部 4 名队友一键骑上白虎（即使本体当下没骑宠也能统一骑上）
		w.cloneConfigure(e, 0, "ride_all", wtRef)
		for i, m := range mates(e) {
			if m.pets.Ride != 1 || m.pets.Pets[1] == nil || m.pets.Pets[1].Sprite != wt.Sprite {
				t.Fatalf("队友 %d 应已骑上白虎：ride=%d pet=%+v", i+1, m.pets.Ride, m.pets.Pets[1])
			}
			if ms := w.mountSprite(m, m.pets.Pets[1].Sprite); ms == 0 {
				t.Fatalf("队友 %d 骑白虎合成形象不应为 0（charSprite=%d）", i+1, m.char.Sprite)
			}
		}
		r := w.buildCloneRoster(e)
		hasWT, hasGT, hasDR := false, false, false
		for _, opt := range r.Rides {
			switch opt.Ref {
			case wtRef:
				hasWT = true
			case gtRef:
				hasGT = true
			case drRef:
				hasDR = true
			}
		}
		if !hasWT || !hasGT || hasDR {
			t.Fatalf("可选坐骑应含白虎(%v)与绿虎(%v)且不含不可骑绿人龙(%v)：%+v", hasWT, hasGT, hasDR, r.Rides)
		}
		for i, s := range r.Slots {
			if s.Ride != wtRef {
				t.Fatalf("名册 %d 号位应回报 ride=%s，实际 %q", i+1, wtRef, s.Ride)
			}
		}

		// 2. 统一坐骑为基础绿虎：自动适配 4 名队友色系，全队 4 人都能骑上绿虎
		w.cloneConfigure(e, 0, "ride_all", gtRef)
		for i, m := range mates(e) {
			if m.pets.Ride != 1 || m.pets.Pets[1] == nil || m.pets.Pets[1].Sprite != gt.Sprite {
				t.Fatalf("队友 %d 应已骑上绿虎：ride=%d", i+1, m.pets.Ride)
			}
			if ms := w.mountSprite(m, m.pets.Pets[1].Sprite); ms == 0 {
				t.Fatalf("队友 %d 骑绿虎合成形象不应为 0（charSprite=%d）", i+1, m.char.Sprite)
			}
		}

		// 3. 单独把 1 号位改成白虎，其余 3 位保持绿虎
		w.cloneConfigure(e, 1, "ride", wtRef)
		ms := mates(e)
		if ms[0].pets.Pets[1].Sprite != wt.Sprite || ms[1].pets.Pets[1].Sprite != gt.Sprite {
			t.Fatalf("单独改 1 号位坐骑不应影响 2 号位：s1=%d s2=%d", ms[0].pets.Pets[1].Sprite, ms[1].pets.Pets[1].Sprite)
		}

		// 4. 不可骑乘宠（绿人龙）应被红字拒绝
		cl.take()
		w.cloneConfigure(e, 0, "ride_all", drRef)
		sawRed := false
		for _, msg := range cl.take() {
			if cm, ok := msg.(*proto.ChatMsg); ok && cm.Color == colorRed {
				sawRed = true
			}
		}
		if !sawRed {
			t.Fatal("不可骑乘的宠物(绿人龙)设为统一坐骑应被红字拒绝")
		}

		// 5. ride_all "auto" 全部清空回默认
		w.cloneConfigure(e, 0, "ride_all", "auto")
		r2 := w.buildCloneRoster(e)
		for i, s := range r2.Slots {
			if s.Ride != "" {
				t.Fatalf("恢复默认后 %d 号位 ride 应为空，实际 %q", i+1, s.Ride)
			}
		}
	})
}

// 建队方案 Profile：支持保存/读取/清空最多 4 组完整建队方案（含模式、人数、定位、加点、属性、装备、宠物、坐骑、集火/普通套开关），
// 即使解散全队重开后也能一键读取恢复，且跨重登持久化在 KV 中。
func TestCloneProfileSaveLoadDelete(t *testing.T) {
	w, _, _ := setup(t)
	w.PrivateServer = true
	id := mateHero(t, w, "profhero", 140, 0, 0)
	w.Do(func() {
		e := w.players[id]
		wt := w.createAuthenticPet(1610, e.char.ID, false)
		mb := w.createAuthenticPet(353, e.char.ID, false)
		wt.Level, mb.Level = 140, 140
		wt.HP, mb.HP = w.petMaxHP(wt), w.petMaxHP(mb)
		wtRef := fmt.Sprintf("b:%d", w.addPet(e, wt))
		mbRef := fmt.Sprintf("b:%d", w.addPet(e, mb))
		if idx := w.game.Ride.LicenceIndex(wt.Sprite); idx >= 0 {
			e.pets.Licence[0] |= 1 << idx
		}

		// 方案 1：高难Boss 4 名满编（自定义 1 号位奶妈 + 铁盾 + 纯水10 + 帖拉所伊朵 + 统一白虎骑 + 集火关）
		w.cloneAdd(e, 4)
		w.handleCloneAndWarpCmd(e, "/clone preset boss")
		w.handleCloneAndWarpCmd(e, "/clone role 1 healer")
		w.handleCloneAndWarpCmd(e, "/clone focus off")
		w.cloneConfigure(e, 1, "stat", "tank_doc")
		w.cloneConfigure(e, 1, "elem", "w10")
		w.cloneConfigure(e, 1, "pet", mbRef)
		w.cloneConfigure(e, 0, "ride_all", wtRef)
		w.cloneConfigure(e, 1, "profile_save", "")

		// 方案 2：标准刷怪 2 名 + 普通套 + 集火开
		w.clearClones(e)
		w.cloneAdd(e, 2)
		w.handleCloneAndWarpCmd(e, "/clone focus on")
		w.handleCloneAndWarpCmd(e, "/clone gear plain")
		w.cloneConfigure(e, 2, "profile_save", "")

		// 全部解散并清空内存配置后，从 0 人一键读取方案 1
		w.clearClones(e)
		e.cloneCfg = nil
		w.cloneConfigure(e, 1, "profile_load", "")
		ms := mates(e)
		if len(ms) != 4 || !e.cloneBossMode || e.cloneFocus {
			t.Fatalf("读取方案 1 应恢复 4 名头目队且集火关：len=%d boss=%v focus=%v", len(ms), e.cloneBossMode, e.cloneFocus)
		}
		if ms[0].cloneRole != cloneRoleHealer {
			t.Fatalf("方案 1 的 1 号位应为奶妈，实际 %s", ms[0].cloneRole)
		}
		c1 := w.cloneCfgOf(e).Slots[0]
		if c1.Stat != "tank_doc" || c1.Elem != "w10" || c1.Pet == nil || c1.Ride == nil {
			t.Fatalf("方案 1 的 1 号位定制未完整恢复：%+v", c1)
		}

		// 一键切换到方案 2：自动缩减为 2 名刷怪队 + 普通套 + 集火开
		w.cloneConfigure(e, 2, "profile_load", "")
		ms2 := mates(e)
		if len(ms2) != 2 || e.cloneBossMode || !e.cloneFocus || !w.clonePlainPref(e) {
			t.Fatalf("读取方案 2 应恢复 2 名刷怪普通套队：len=%d boss=%v focus=%v plain=%v", len(ms2), e.cloneBossMode, e.cloneFocus, w.clonePlainPref(e))
		}

		// 清空方案 2，核验名册只剩方案 1 已保存
		w.cloneConfigure(e, 2, "profile_del", "")
		r := w.buildCloneRoster(e)
		if len(r.Profiles) != cloneProfileCount || !r.Profiles[0].Saved || r.Profiles[1].Saved {
			t.Fatalf("方案名册状态异常：%+v", r.Profiles)
		}
	})
}
