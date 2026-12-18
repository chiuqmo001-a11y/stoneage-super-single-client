package world

import (
	"fmt"
	"strings"
	"testing"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

// ASSA 宠物百科的成长范围：照官方规则（ENEMY_getRank 档次、CHAR_PetLevelUp 的 RankRandTbl 中间值、每级随机 10 点平均每项 2.5、
// 成长率模板 ±2）从模板算出来。验算：
//
//	贝鲁卡（资料 temp 191，25/30/18/27，和 100 → 0 档 ×4.75）手算：4.24 / 4.57 / 4.90
//	利则诺顿（研究资料 official_pet_numbers.md 的 27/37/19/17）：模板列 攻2.165+防1.395+敏0.926=4.486、+2 列 2.284+1.514+1.021=4.819
//	邦奇诺（韩文解析文档 24/38/16/20，和 98 → 1 档 ×4.95）：S 基数（+2）平均攻2.40698+防1.42693+敏1.21281=5.0467
func TestDexGrowth(t *testing.T) {
	_, _, g := setup(t)
	tiger := g.Battle.Temps[191]
	if tiger == nil || tiger.Name != "贝鲁卡" || tiger.Base != [4]int{25, 30, 18, 27} {
		t.Fatalf("temp 191 应是贝鲁卡 25/30/18/27：%+v", tiger)
	}
	cases := []struct {
		name        string
		t           *data.EnemyTemp
		lo, avg, hi int // ×100
	}{
		{"贝鲁卡", tiger, 424, 457, 490},
		{"利则诺顿(研究资料)", &data.EnemyTemp{Base: [4]int{27, 37, 19, 17}}, 415, 449, 482},
		{"邦奇诺(韩文文档)", &data.EnemyTemp{Base: [4]int{24, 38, 16, 20}}, 435, 470, 505},
	}
	for _, c := range cases {
		lo, avg, hi := dexGrowth(c.t)
		if lo != c.lo || avg != c.avg || hi != c.hi {
			t.Errorf("%s 成长范围应 %d/%d/%d，得 %d/%d/%d", c.name, c.lo, c.avg, c.hi, lo, avg, hi)
		}
	}
	// 档次分界：模板四维和 100 以上 0 档（×4.75），80 以下 5 档（×5.75）：同一组四维，档次越低倍率越大
	_, a0, _ := dexGrowth(&data.EnemyTemp{Base: [4]int{25, 25, 25, 25}})
	_, a5, _ := dexGrowth(&data.EnemyTemp{Base: [4]int{19, 19, 19, 19}})
	if a0 != 457 || a5 != 433 { // 25 组：27.5×4.75×(1.25+1.25+1)=4.572；19 组（和 76 → 5 档）：21.5×5.75×3.5=4.327
		t.Errorf("等值四维的成长：和 100 得 %d、和 76 得 %d", a0, a5)
	}
	// 资料里每一种都算得出、范围成序
	for _, tp := range g.Battle.Temps {
		lo, avg, hi := dexGrowth(tp)
		if !(lo <= avg && avg <= hi) {
			t.Fatalf("%s(%d) 范围不成序 %d %d %d", tp.Name, tp.TempNo, lo, avg, hi)
		}
	}
}

// /petdex：只读送名册（proto.PetDex），和 ESC 宠物图鉴同一份名册，没开放纪元的也列出来（locked），不开窗口、不改图鉴
func TestPetDexForAssa(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, g := setup(t)
	c, cl := petOwner(t, w, db, "dex_assa", 20, 100)
	id := int(c.ID)
	w.PrivateServer = true
	cat := w.pokedexCatalog()

	var before int
	w.Do(func() { before = len(w.loadPokedex(w.players[id])) })
	w.Chat(id, "near", "/petdex", 0, 3)
	msgs := cl.take()
	if _, isWin := find[*proto.NpcWindow](msgs); isWin {
		t.Fatal("/petdex 不该开窗口")
	}
	m, ok := find[*proto.PetDex](msgs)
	if !ok {
		t.Fatal("应送 PetDex")
	}
	if len(m.Rows) < len(cat) {
		t.Fatalf("名册 %d 种，只送了 %d 行", len(cat), len(m.Rows))
	}
	locked, byName := 0, map[string]string{}
	for _, r := range m.Rows {
		f := strings.Split(r, "|")
		if len(f) != 13 {
			t.Fatalf("行应有 13 栏（第 11 栏是贴图编号，末尾两栏是去哪抓、能不能传送）：%q", r)
		}
		if f[8] == "1" {
			locked++
		}
		byName[f[1]] = r
	}
	if locked == 0 {
		t.Error("2.5 纪元应有没开放的宠物（带锁）")
	}
	tiger := strings.Split(byName["贝鲁卡"], "|")
	lo, avg, hi := dexGrowth(g.Battle.Temps[191])
	if tiger[2] != "2.5" || tiger[3] != "60,40,0,0" || tiger[4] != fmt.Sprint(lo) || tiger[5] != fmt.Sprint(avg) || tiger[6] != fmt.Sprint(hi) || tiger[8] != "0" || tiger[9] != "w" {
		t.Errorf("贝鲁卡行不对：%q", byName["贝鲁卡"])
	}
	w.Do(func() {
		if n := len(w.loadPokedex(w.players[id])); n != before {
			t.Errorf("只读：图鉴不该变 %d → %d", before, n)
		}
	})
	// 晋级后带锁的变少
	w.Do(func() { w.setEra(w.players[id], Era40) })
	w.Chat(id, "near", "/petdex", 0, 3)
	m2, _ := find[*proto.PetDex](cl.take())
	locked2 := 0
	for _, r := range m2.Rows {
		if f := strings.Split(r, "|"); f[8] == "1" {
			locked2++
		}
	}
	if locked2 >= locked {
		t.Errorf("晋级后带锁的应变少：%d → %d", locked, locked2)
	}
}
