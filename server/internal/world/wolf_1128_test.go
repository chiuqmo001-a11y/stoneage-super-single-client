package world

import (
	"testing"

	"sa/server/internal/battle"
)

// 2026-11-28 双头狼与瑞里西尔：
//   · 萨德迪比（145）、萨德斯凯（146）：官方 7.0，四维按正服 0 转实测；
//   · 瑞里西尔：官方没有野外 1 级，改进高级点券商城（3.0-4.0、3000 点券），地图 60071 不再遇到 1 级的。

// 双头狼两只的新四维；同名的 1395 / 1396、瑞里西尔 809 不动。
func TestWolfTemplateBases(t *testing.T) {
	_, _, g := setup(t)
	want := map[int][4]int{
		145:  {30, 36, 26, 25}, // 萨德迪比（原 35/39/24/30）
		146:  {23, 38, 23, 27}, // 萨德斯凯（原 25/46/22/34）
		1395: {39, 44, 26, 35}, // 没动
		1396: {27, 53, 23, 36}, // 没动
		809:  {24, 34, 16, 49}, // 瑞里西尔：四维不改
	}
	for tid, b := range want {
		tp := g.Battle.Temps[tid]
		if tp == nil || tp.Base != b {
			t.Errorf("模板 %d 四维应是 %v，实际 %+v", tid, b, tp)
		}
	}
}

// 双头狼要 7.0 才抓得到：带着道具 2236 在 7.0 之前也抓不了，7.0 之后可以；没带道具 7.0 之后也抓不了。
func TestWolfCaptureNeedsEra70(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, g := setup(t)
	w.PrivateServer = true
	c, _ := petOwner(t, w, db, "wolf_cap", 140, 100)
	id := int(c.ID)
	if petRequiredEra(145) != Era70 || petRequiredEra(146) != Era70 {
		t.Fatalf("萨德迪比、萨德斯凯的门槛应是 7.0：%d %d", petRequiredEra(145), petRequiredEra(146))
	}
	if petRequiredEra(1395) == Era70 || petRequiredEra(811) == Era70 {
		t.Error("别的宠物的门槛不该被动")
	}
	if g.Items[2236] == nil {
		t.Fatal("资料里应有道具 2236")
	}
	w.Do(func() {
		p := w.players[id]
		p.pets.Pets = [5]*Pet{}
		p.pets.Battle, p.pets.Ride = -1, -1
		type wd struct {
			eid int
			f   *battle.Fighter
		}
		var ds []wd
		for _, eid := range []int{2455, 2456} {
			en := g.Battle.Enemies[eid]
			if en == nil || en.PetFlag == 0 {
				t.Fatalf("敌人 %d 应存在且能抓", eid)
			}
			ds = append(ds, wd{eid, enemyFighter(w, en, 1, 15)})
		}
		// 7.0 没带道具：抓不了
		w.setEra(p, Era70)
		for _, d := range ds {
			if w.canCapture(p, d.f) {
				t.Errorf("敌人 %d：7.0 没带道具 2236 也抓不了", d.eid)
			}
		}
		w.addItem(p.inv, w.newItem(g.Items[2236]))
		for _, d := range ds {
			for _, era := range []int{Era25, Era40, Era50, Era60} {
				w.setEra(p, era)
				if w.canCapture(p, d.f) {
					t.Errorf("敌人 %d：纪元 %d 带着道具也不该抓得到", d.eid, era)
				}
			}
			for _, era := range []int{Era70, Era80, EraCleared} {
				w.setEra(p, era)
				if !w.canCapture(p, d.f) {
					t.Errorf("敌人 %d：纪元 %d 带着道具应抓得到", d.eid, era)
				}
			}
		}
	})
}

// 宠物百科：双头狼的版本是 7.0。
func TestWolfDexEra70(t *testing.T) {
	w, _, _ := setup(t)
	w.PrivateServer = true
	cat := dexCatalogByTemp(w)
	for _, tn := range []int{145, 146} {
		sp := cat[tn]
		if sp == nil {
			t.Fatalf("模板 %d 应在百科名册", tn)
		}
		if sp.Era != Era70 {
			t.Errorf("%s(%d) 版本应是 7.0，实际纪元 %d", sp.Name, tn, sp.Era)
		}
	}
}

// 瑞里西尔：地图 60071 的野外不再有 1 级（敌人 1642），101-110 级的风洞瑞里西尔（2187）还在；
// 百科里瑞里西尔来源是点券商城、没有野外；点券商城 3.0-4.0 之前买不了、之后 3000 点券能买。
func TestRelixirOffWildIntoShop(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	bd := g.Battle
	// 1. 60071 的遇敌队伍里没有 1642、有 2187；全部遇敌区里 1642 都没出现
	has := map[int]bool{}
	areas := 0
	for i := range bd.Areas {
		a := &bd.Areas[i]
		for _, gid := range a.Groups {
			gp := bd.Groups[gid]
			if gp == nil {
				continue
			}
			for _, eid := range gp.Enemies {
				if eid == 1642 {
					t.Errorf("遇敌区 %d（地图 %d）的队伍 %d 还有 1 级瑞里西尔 1642", a.Index, a.Floor, gid)
				}
				if a.Floor == 60071 {
					has[eid] = true
				}
			}
		}
		if a.Floor == 60071 {
			areas++
		}
	}
	if areas == 0 {
		t.Fatal("地图 60071 应有遇敌区")
	}
	if !has[2187] {
		t.Error("地图 60071 应还遇得到 101-110 级的风洞瑞里西尔 2187")
	}
	if en := bd.Enemies[2187]; en == nil || en.LvMin != 101 || en.LvMax != 110 || en.TempNo != 809 {
		t.Errorf("风洞瑞里西尔 2187 不该被动：%+v", en)
	}
	// 敌人 1642 本身还在（商城靠它做 1 级宠）：模板 809、Lv1、有贴图、能当宠物
	en, tp := bd.Enemies[1642], bd.Temps[809]
	if en == nil || tp == nil || en.TempNo != 809 || en.LvMin != 1 || en.LvMax != 1 || en.PetFlag == 0 || tp.Image == 0 || tp.Name != "瑞里西尔" {
		t.Fatalf("敌人 1642 应是模板 809 的 1 级宠、有贴图：%+v %+v", en, tp)
	}
	// 2. 2026-12-03 用户定：瑞里西尔（总点 123 敏底 49 + 落马术）超模偏离 4.0，从高级点券商城下架
	for _, it := range tableADinoMech {
		if it.EID == 1642 {
			t.Fatalf("瑞里西尔(1642) 应已从高级点券商城下架：%+v", it)
		}
	}
	if sp := dexCatalogByTemp(w)[809]; sp != nil && sp.Exchange != "" {
		t.Errorf("瑞里西尔已下架，百科不应再标点券商城来源：%+v", sp)
	}
	_ = db
}
