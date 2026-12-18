package world

import (
	"fmt"
	"strings"
	"testing"
)

// 2026-11-28 宠物修正：五个模板的基础四维、宠物百科 / 图鉴名册、三只官方兑换宠进高级点券商城。

// 用户逐条定的四维；其余（菲奇亚 933、美拉 1140、佩露夏 777）一个都不动。
func TestPetfixTemplateBases(t *testing.T) {
	_, _, g := setup(t)
	want := map[int][4]int{
		811: {27, 40, 24, 27}, // 朵巴奈特（野外）
		756: {31, 40, 18, 22}, // 迪基格斯
		755: {29, 46, 16, 24}, // 杨格斯
		778: {27, 36, 16, 26}, // 萨格鲁
		918: {23, 37, 12, 46}, // 凯恩
		812: {26, 48, 21, 29}, // 斑尼迪克（捕捉规则不动：只在 60054、要魔法钻戒）
		// 没动的
		933:  {27, 47, 22, 26},
		1140: {26, 32, 44, 20},
		777:  {27, 43, 19, 28},
		979:  {27, 40, 24, 27},
	}
	for tid, b := range want {
		tp := g.Battle.Temps[tid]
		if tp == nil || tp.Base != b {
			t.Errorf("模板 %d 四维应是 %v，实际 %+v", tid, b, tp)
		}
	}
}

func dexCatalogByTemp(w *World) map[int]*dexSpecies {
	m := map[int]*dexSpecies{}
	for _, sp := range w.pokedexCatalog() {
		m[sp.TempNo] = sp
	}
	return m
}

// 饲养丛林（7025）不算取得途径：只在 7025 出现的不进名册，名册里没有宠物把它写成产地，版本也不再被它拉成 3.0-4.0。
func TestPetfixDexIgnoresBreedingJungle(t *testing.T) {
	w, _, g := setup(t)
	w.PrivateServer = true
	cat := dexCatalogByTemp(w)
	jungle := ""
	if fl := g.Floors[psBreedingJungleFloor]; fl != nil {
		jungle = fl.Name
	}
	if jungle == "" {
		t.Fatal("资料里应有 7025 楼层名")
	}
	for _, sp := range cat {
		if containsStr(sp.Wild, jungle) {
			t.Errorf("%s(%d) 的产地不该含饲养丛林", sp.Name, sp.TempNo)
		}
	}
	// 只在 7025 出现的：史卡皮诺 35、贝里莱欧 117、格林巴肯 981、帖尼布 1052、特雷克洛 1113……都不再列
	for _, tn := range []int{35, 36, 117, 981, 984, 1052, 1113} { // 957 卡恩格登、969 蒙奇 2026-12-01 进了高级点券商城，名册里有（来路是兑换，不是饲养丛林）
		if cat[tn] != nil {
			t.Errorf("模板 %d 只在饲养丛林出现，不该在名册里", tn)
		}
	}
	// 有别的途径的，按别的途径判版本：斯达克 125 只剩泪之海海底（5.0）
	if sp := cat[125]; sp == nil || sp.Era != Era50 || containsStr(sp.Wild, jungle) {
		t.Errorf("斯达克应只按泪之海海底算 5.0：%+v", sp)
	}
	// 沙瓦列 911 有地下水路，仍在，且 795 并进它
	if sp := cat[911]; sp == nil || sp.Era != Era40 || len(sp.Wild) == 0 {
		t.Errorf("沙瓦列 911 应在名册、3.0-4.0、有产地：%+v", sp)
	}
	// 名册里每一只靠野外的，版本都不早于捕捉门槛
	for _, sp := range cat {
		if len(sp.Wild) > 0 && sp.Exchange == "" && sp.Era < normEra(petRequiredEra(sp.TempNo)) {
			t.Errorf("%s(%d) 版本 %d 早于捕捉门槛 %d", sp.Name, sp.TempNo, sp.Era, petRequiredEra(sp.TempNo))
		}
	}
}

// 捕捉门槛是 3.0 的 11 只（原先因楼层没有纪元规则被标成 2.5）现在写 3.0-4.0。
func TestPetfixDexEraNotEarlierThanCapture(t *testing.T) {
	w, _, _ := setup(t)
	w.PrivateServer = true
	cat := dexCatalogByTemp(w)
	for _, tn := range []int{760, 766, 776, 791, 806, 815, 817, 820, 953, 961, 962} { // 克达达…讦谯龙，普鲁夏 776
		sp := cat[tn]
		if sp == nil || sp.Era != Era40 {
			t.Errorf("模板 %d 应在名册且版本 3.0-4.0：%+v", tn, sp)
		}
	}
}

// 同名同数值只列一行，克克洛斯只留 292，朵巴奈特只留 979（点券商城）；任一编号收录都算这一行已收录。
func TestPetfixDexMergedRows(t *testing.T) {
	w, db, g := setup(t)
	c, cl := petOwner(t, w, db, "dex_merge", 20, 100)
	id := int(c.ID)
	w.PrivateServer = true
	cat := dexCatalogByTemp(w)

	names := map[string]int{}
	for _, sp := range cat {
		names[sp.Name]++
	}
	for n, k := range names {
		if k > 1 {
			t.Errorf("名册里「%s」出现 %d 行", n, k)
		}
	}
	// 合并的每一对：被并掉的不在名册、留下的在，名字一致；同数值的那 7 组四维相同
	identical := map[int]int{586: 3, 587: 11, 588: 53, 589: 104, 559: 211, 560: 51, 795: 911}
	for alias, canon := range dexMergedInto {
		if cat[alias] != nil {
			t.Errorf("被并掉的模板 %d 不该单独在名册里", alias)
		}
		if cat[canon] == nil || !containsInt(cat[canon].Aliases, alias) {
			t.Errorf("模板 %d 应在名册、并着 %d：%+v", canon, alias, cat[canon])
		}
		if g.Battle.Temps[alias].Name != g.Battle.Temps[canon].Name {
			t.Errorf("%d 与 %d 名字不同", alias, canon)
		}
	}
	for alias, canon := range identical {
		if g.Battle.Temps[alias].Base != g.Battle.Temps[canon].Base {
			t.Errorf("%d 与 %d 四维应完全一样", alias, canon)
		}
	}
	if g.Battle.Temps[811].Base != g.Battle.Temps[979].Base {
		t.Error("811 改完四维应与 979 一样")
	}
	if cat[558] != nil || cat[590] != nil || cat[292] == nil {
		t.Error("克克洛斯只留 292")
	}
	// 朵巴奈特：一行，来源是点券商城，不带野外
	dob := cat[979]
	if dob == nil || dob.Exchange == "" || len(dob.Wild) != 0 || cat[811] != nil {
		t.Fatalf("朵巴奈特只留 979、来源点券商城：%+v", dob)
	}

	// 收录了任一编号都算这一行已收录；收录数里同一行只算一种
	for alias, canon := range dexMergedInto {
		got := map[int]string{alias: "旧名"}
		name, has := dexHas(got, cat[canon])
		if !has || name != "旧名" {
			t.Errorf("收录了 %d 应算 %d 已收录", alias, canon)
		}
		got[canon] = "本名"
		if dexCount(got) != 1 {
			t.Errorf("%d 与 %d 同时收录应只算 1 种，得 %d", alias, canon, dexCount(got))
		}
	}
	// 窗口里：收录 811（旧存档里的野外朵巴奈特）→ 979 那一行已收录，不另列
	w.Do(func() {
		p := w.players[id]
		m := w.loadPokedex(p)
		m[811] = "朵巴奈特"
		m[590] = "克克洛斯"
		m[35] = "史卡皮诺" // 已不在名册的旧收录
		m[2423] = "代蒙迪斯"
		n0 := dexCount(m)
		text := w.pokedexWinText(p)
		rowOf := func(tn int) []string {
			for _, l := range strings.Split(text, "\n") {
				if f := strings.Split(l, "|"); len(f) == 10 && f[0] == "row" && f[1] == fmt.Sprint(tn) {
					return f
				}
			}
			return nil
		}
		if f := rowOf(979); f == nil || f[3] != "1" || f[7] != "x" || !strings.Contains(f[8], "高级点券商城") {
			t.Errorf("朵巴奈特行应已收录、来源兑换：%v", f)
		}
		if f := rowOf(292); f == nil || f[3] != "1" {
			t.Errorf("克克洛斯行应已收录：%v", f)
		}
		if rowOf(811) != nil || rowOf(590) != nil {
			t.Error("并掉的编号不该另列")
		}
		// 旧存档里收录了已不在名册的模板：另列在其他来源、不报错、不丢
		if f := rowOf(35); f == nil || f[3] != "1" || f[7] != "o" {
			t.Errorf("已不在名册的旧收录应另列：%v", f)
		}
		if _, ok := m[35]; !ok || len(m) != 4 {
			t.Errorf("旧收录记录不该丢：%v", m)
		}
		head := strings.Split(strings.Split(text, "\n")[0], "|")
		var x, total int
		fmt.Sscanf(head[1], "%d", &x)
		fmt.Sscanf(head[2], "%d", &total)
		if x != n0 || x > total {
			t.Errorf("已收录 %d（应 %d）不该多于共 %d", x, n0, total)
		}
		// /petdex 的行也一样、不报错
		rows, got := w.petDexRows(p)
		if got != n0 || len(rows) == 0 {
			t.Errorf("petDexRows 已收录应 %d，得 %d", n0, got)
		}
	})
	cl.take()
}

// 代蒙特斯、代蒙迪斯、代蒙那贝、代蒙索尼（2422–2425）移出名册；凡是禁止捕捉又没有兑换来源的都不进名册。
func TestPetfixDexDropsDemons(t *testing.T) {
	w, _, g := setup(t)
	w.PrivateServer = true
	cat := dexCatalogByTemp(w)
	for tn := 2422; tn <= 2425; tn++ {
		if cat[tn] != nil {
			t.Errorf("模板 %d 不该在名册里", tn)
		}
	}
	for tn, sp := range cat {
		if isPurgedPrivatePetTemp(tn) && sp.Exchange == "" {
			t.Errorf("%s(%d) 禁止捕捉又没有兑换来源，不该在名册里", sp.Name, tn)
		}
	}
	// 遇敌表照旧：它们仍是伊甸地下通道的敌人
	found := false
	for _, en := range g.Battle.Enemies {
		found = found || en.TempNo == 2422
	}
	if !found {
		t.Error("代蒙特斯的敌人资料不该被动")
	}
}

// 三只官方兑换宠进高级点券商城：3.0-4.0 之前买不了，之后 3000 点券能买；敌人都是 1 级、有贴图。
func TestPetfixShopThreeDinos(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	c, _ := petOwner(t, w, db, "dino_shop", 140, 100)
	id := int(c.ID)
	cases := []struct {
		name         string
		eid, temp, v int
	}{{"邦司凉朵", 1647, 814, 1800}, {"阿米朵", 1646, 813, 1600}, {"邦诺斯娜", 1588, 754, 2000}, {"朵巴奈特", 1973, 979, 2200}}
	idx := func(eid int) int {
		for i, it := range tableADinoMech {
			if it.EID == eid {
				return i + 1
			}
		}
		return 0
	}
	count := func(p *entity, temp int) int {
		n := 0
		for _, pt := range p.pets.Pets {
			if pt != nil && pt.TempNo == temp {
				n++
			}
		}
		return n
	}
	for _, cs := range cases {
		en := g.Battle.Enemies[cs.eid]
		tp := g.Battle.Temps[cs.temp]
		if en == nil || tp == nil || en.TempNo != cs.temp || en.LvMin != 1 || en.LvMax != 1 || tp.Image == 0 || en.PetFlag == 0 || tp.Name != cs.name {
			t.Fatalf("%s：敌人 %d 应是模板 %d 的 1 级宠、有贴图：%+v %+v", cs.name, cs.eid, cs.temp, en, tp)
		}
		i := idx(cs.eid)
		if i == 0 {
			t.Fatalf("%s 没上架", cs.name)
		}
		it := tableADinoMech[i-1]
		if it.CostV != cs.v || it.MinEra != Era40 || it.Name != cs.name {
			t.Errorf("%s 应 3.0-4.0、%d 点券：%+v", cs.name, cs.v, it)
		}
		// 3.0-4.0 之前：灰掉、买不了
		w.Do(func() {
			p := w.players[id]
			p.pets.Pets = [5]*Pet{}
			p.pets.Battle, p.pets.Ride = -1, -1
			w.setEra(p, Era25)
			w.addVouchers(p, 5000-w.getVouchers(p))
			p.char.Gold = 2000000
			w.handleTableADinoMech(p, i)
			if count(p, cs.temp) != 0 || w.getVouchers(p) != 5000 {
				t.Errorf("%s：2.5 不该买得到", cs.name)
			}
			// 晋级后按新定价能买
			w.setEra(p, Era40)
			gold := p.char.Gold
			w.handleTableADinoMech(p, i)
			psTestAnswer(t, w, p, BtnYes)
			if count(p, cs.temp) != 1 || w.getVouchers(p) != 5000-cs.v {
				t.Errorf("%s：3.0-4.0 后应花 %d 点券买到：宠 %d 点券 %d", cs.name, cs.v, count(p, cs.temp), w.getVouchers(p))
			}
			if want := gold - psFeeGold(cs.v, 0); p.char.Gold != want {
				t.Errorf("%s 石币手续费应 %d，实扣 %d", cs.name, psFeeGold(cs.v, 0), gold-p.char.Gold)
			}
		})
	}
	// 买来就进图鉴；百科里这几只来源是点券商城
	cat := dexCatalogByTemp(w)
	for _, tn := range []int{814, 813, 754, 979} {
		if sp := cat[tn]; sp == nil || sp.Exchange == "" || sp.Era != Era40 || len(sp.Wild) != 0 {
			t.Errorf("模板 %d 应在名册、来源点券商城、3.0-4.0：%+v", tn, sp)
		}
	}
	// 页头涵盖人龙，且页名（去掉 NPC 名）不超过 17 个全角字
	ex := psFindNPC(w, "PSExchange")
	w.Do(func() {
		for _, sec := range w.exShopSecs(w.players[id], ex) {
			head := strings.TrimPrefix(sec.title, ex.name+"：")
			if strings.Contains(head, "暴龙") && !strings.Contains(head, "人龙") {
				t.Errorf("暴龙那一页的名字应涵盖人龙：%s", head)
			}
			if n := len([]rune(head)); n > 17 {
				t.Errorf("页名太长：%s", head)
			}
		}
	})
}
