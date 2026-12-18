package world

import (
	"strings"
	"testing"
)

// 任务行商送的宠物（用户 2026-11-30 定：未来任务要用的宠物，免费放在对应的 24H 任务行商）：
// 8.0 任务行商清单末尾有四村长老宠（第六转要交一只转生过 2 次的），1 级、免费、每个角色每种一只。
func TestQuestShopElderPets(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, id, cl := psHallSetup(t, "qpet")
	npc := psFindNPC(w, "PSQuestShop80")
	if npc == nil {
		t.Fatal("找不到 8.0 任务行商")
	}
	var nOffers int
	for _, m := range psQuestMerchants {
		if m.FnName == "PSQuestShop80" {
			nOffers = len(m.Offers)
		}
	}
	open := func() []string {
		w.Do(func() {
			p := w.players[id]
			w.setEra(p, Era80)
			w.placeOnFloor(p, psHallFloor, npc.x, npc.y+1, 0)
			cl.take()
			w.psTalk(p, npc)
		})
		sw := psLastShop(cl)
		if sw == nil || len(sw.Items) != nOffers+4 {
			t.Fatalf("8.0 任务行商应是原来的 %d 行加 4 只长老宠：%+v", nOffers, sw)
		}
		var out []string
		for _, it := range sw.Items[nOffers:] {
			state := "能领"
			if it.Sealed {
				state = "已领"
			}
			if !strings.Contains(it.Info, "第六转") {
				t.Errorf("说明里要写哪个任务用：%q", it.Info)
			}
			if bad := psInfoLineTooWide(it.Info); bad != "" {
				t.Errorf("说明区这一行太宽：%q", bad)
			}
			out = append(out, it.Name+state)
		}
		return out
	}
	if got := strings.Join(open(), " "); got != "乌力乌力能领 凯比能领 克克尔能领 威伯能领" {
		t.Fatalf("末尾四行：%s", got)
	}
	w.Do(func() {
		p := w.players[id]
		for i := range p.pets.Pets {
			p.pets.Pets[i] = nil
		}
		p.pets.Ride, p.pets.Battle = -1, -1
		fame := p.char.Fame
		w.handleQuestShopReply(p, nOffers+2) // 凯比
		pet := p.pets.Pets[0]
		if pet == nil || pet.TempNo != transElderPets[1] || pet.Level != 1 || pet.Owner != p.char.ID {
			t.Fatalf("应领到自己的 1 级凯比：%+v", pet)
		}
		if p.char.Fame != fame {
			t.Error("免费，不该扣声望")
		}
		w.handleQuestShopReply(p, nOffers+2) // 再领一次：不给
		if n := len(p.pets.Pets) - 0; n > 0 && p.pets.Pets[1] != nil {
			t.Fatal("每个角色每种只能领一只")
		}
		// 宠物栏满了领不了、也不算领过
		for i := range p.pets.Pets {
			if p.pets.Pets[i] == nil {
				p.pets.Pets[i] = &Pet{Name: "占位", Level: 1}
			}
		}
		w.handleQuestShopReply(p, nOffers+1) // 乌力乌力
		if w.questShopPetTaken(p, 1) {
			t.Fatal("宠物栏满了没领到，不该记成领过")
		}
		p.pets.Pets[4] = nil
		w.handleQuestShopReply(p, nOffers+1)
		if pet := p.pets.Pets[4]; pet == nil || pet.TempNo != transElderPets[0] {
			t.Fatalf("空出一格后应领到乌力乌力：%+v", pet)
		}
		// 原来的道具行不受影响：序号没有错位
		w.handleQuestShopReply(p, nOffers+5)
	})
	if got := strings.Join(open(), " "); got != "乌力乌力已领 凯比已领 克克尔能领 威伯能领" {
		t.Fatalf("领过的两只应锁住：%s", got)
	}
	// 别的任务行商没有宠物行
	if len(psQuestPets) != 1 {
		t.Errorf("现在只有 8.0 任务行商送宠物：%v", psQuestPets)
	}
}
