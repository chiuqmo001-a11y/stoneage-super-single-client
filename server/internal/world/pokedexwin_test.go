package world

import (
	"fmt"
	"strings"
	"testing"

	"sa/server/internal/proto"
)

// 宠物图鉴窗口：名册读现成资料（野外遇敌表 + 表 A 兑换），已收录的标出来，没开放纪元的只送数量，只显示不改收录规则与加成。
func TestPokedexWindow(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, g := setup(t)
	c, cl := petOwner(t, w, db, "dex_win", 20, 100)
	id := int(c.ID)
	w.PrivateServer = true

	cat := w.pokedexCatalog()
	if len(cat) < 30 {
		t.Fatalf("名册太小（%d 种），资料没读到？", len(cat))
	}
	byName := map[string]*dexSpecies{}
	for _, sp := range cat {
		byName[sp.Name] = sp
	}
	t.Logf("名册 %d 种", len(cat))
	if sp := byName["格鲁西斯"]; sp == nil || sp.Era != Era25 || len(sp.Wild) == 0 {
		t.Errorf("红虎应是 2.5 野外宠：%+v", sp)
	}
	if sp := byName["帖拉所伊朵"]; sp == nil || sp.Exchange == "" {
		t.Errorf("机暴应有兑换处：%+v", sp)
	}
	// 找一种 3.0-4.0 才开放的宠物（名字不和 2.5 的重复），晋级前不该送名字、晋级后才出现
	var late *dexSpecies
	for _, sp := range cat {
		if sp.Era == Era40 && sp.Name != "" {
			dup := false
			for _, o := range cat {
				if o.Name == sp.Name && o.Era < Era40 {
					dup = true
				}
			}
			if !dup {
				late = sp
				break
			}
		}
	}
	if late == nil {
		t.Fatal("名册里没有 3.0-4.0 才开放的宠物")
	}
	lateKey := "|" + late.Name + "|"

	// 抓一只红虎入包：图鉴收录它；窗口里标已收录，并写收录时的名字
	slot := givePet(t, w, id, petByTemp(t, g, 193), 1)
	w.Do(func() { w.recordPokedex(w.players[id], w.players[id].pets.Pets[slot]) })
	var before int
	var pct int
	w.Do(func() { before = len(w.loadPokedex(w.players[id])); pct = w.pokedexBonusPct(w.players[id]) })

	w.Chat(id, "near", "/pokedexwin", 0, 3)
	win, ok := find[*proto.NpcWindow](cl.take())
	if !ok || win.Kind != "psdex" || win.Seq != psSeqPokedexWin || win.ID != 0 {
		t.Fatalf("应送 psdex 窗口：%+v", win)
	}
	lines := strings.Split(win.Text, "\n")
	if !strings.HasPrefix(lines[0], fmt.Sprintf("head|%d|", before)) || !strings.Contains(lines[0], fmt.Sprintf("|%d|", pct)) {
		t.Errorf("head 行应有已收录 %d 与加成 %d%%：%q", before, pct, lines[0])
	}
	if !strings.HasPrefix(lines[1], "lock|") || lines[1] == "lock|0|2.5" {
		t.Errorf("2.5 纪元应有没开放的宠物：%q", lines[1])
	}
	var tiger string
	rows := 0
	for _, l := range lines[2:] {
		if strings.HasPrefix(l, "row|") {
			rows++
		}
		if strings.Contains(l, "|格鲁西斯|") {
			tiger = l
		}
	}
	f := strings.Split(tiger, "|")
	if len(f) != 10 || f[3] != "1" || f[6] != "2.5" || f[7] != "w" || !strings.HasPrefix(f[8], "野外：") {
		t.Errorf("红虎行应是已收录、2.5、野外来源、写出楼层：%q", tiger)
	}
	if rows == 0 || strings.Contains(win.Text, lateKey) {
		t.Errorf("没开放纪元的宠物不能送名字（%s 要 3.0-4.0）：%d 行", late.Name, rows)
	}
	// 总数 >= 已收录；晋级后没开放的变少、开放的变多
	var open1 int
	fmt.Sscanf(strings.Split(lines[0], "|")[2], "%d", &open1)
	if open1 < before {
		t.Errorf("共 %d 种不该比已收录 %d 少", open1, before)
	}
	w.Do(func() { w.setEra(w.players[id], Era40) })
	var text2 string
	w.Do(func() { text2 = w.pokedexWinText(w.players[id]) })
	var open2 int
	fmt.Sscanf(strings.Split(strings.Split(text2, "\n")[0], "|")[2], "%d", &open2)
	if open2 <= open1 || !strings.Contains(text2, lateKey) {
		t.Errorf("晋级 3.0-4.0 后 "+late.Name+" 应出现、总数变多：%d → %d", open1, open2)
	}
	// 不改收录规则：开窗前后已收录与加成不变
	w.Do(func() {
		if n := len(w.loadPokedex(w.players[id])); n != before || w.pokedexBonusPct(w.players[id]) != pct {
			t.Errorf("开窗不该改图鉴：%d→%d", before, n)
		}
	})
	// 图鉴里有、名册里没有的（任务宠之类）：另列、算进共
	w.Do(func() { w.loadPokedex(w.players[id])[999999] = "怪宠"; text2 = w.pokedexWinText(w.players[id]) })
	if !strings.Contains(text2, "|999999|") && !strings.Contains(text2, "row|999999|") {
		t.Errorf("名册外的收录应另列：%q", text2[:200])
	}
	w.NpcWindowReply(id, 0, psSeqPokedexWin, BtnCancel, "")
	w.Do(func() {
		if w.players[id].window != nil {
			t.Error("关窗后窗口记录应清掉")
		}
	})
}
