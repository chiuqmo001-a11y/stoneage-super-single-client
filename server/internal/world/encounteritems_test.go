package world

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"sa/server/internal/battle"
	"sa/server/internal/data"
)

// 遇敌石：岳 / 涛 / 岚之遇敌石（29920 / 29921 / 29922）。挑遇敌队伍时当成原本的岳 / 涛 / 岚之圣石（英雄岛后传才遇得到的
// 奥卡洛斯 / 布林帖斯 / 加美），任务判断（原编号）不算；名字不含「圣石」，免得内置脚本的 ifitem（名字包含）把它当成真的圣石。
var encounterStones = []struct {
	id, orig int
	name     string
	pet      string
	petLv    int // 要看到的那只英雄岛后传宠物的等级下限（资料里奥卡洛斯、加美固定 120，布林帖斯 120–140 随机）
	petLvMax int // 上限
}{
	{29920, 18556, "岳之遇敌石", "奥卡洛斯", 120, 120},
	{29921, 18557, "涛之遇敌石", "布林帖斯", 120, 140},
	{29922, 18559, "岚之遇敌石", "加美", 120, 120},
}

// 四圣石任务里会用 ifitem 比对名字的道具（脚本是「名字包含」）。
var fourStoneNames = []string{"岳之圣石", "涛之圣石", "岚之圣石", "炎之圣石"}

func TestEncounterOnlyStoneNames(t *testing.T) {
	w, _, g := setup(t)
	w.registerEncounterOnlyItems()
	for _, s := range encounterStones {
		def := g.Items[s.id]
		if def == nil {
			t.Fatalf("遇敌石 %d 没登记", s.id)
		}
		if def.Name != s.name || def.SecretName != s.name {
			t.Errorf("%d 名字 = %q / %q，应为 %q", s.id, def.Name, def.SecretName, s.name)
		}
		for _, q := range fourStoneNames {
			if strings.Contains(def.Name, q) || strings.Contains(q, def.Name) {
				t.Errorf("%q 和 %q 互相包含：脚本的 ifitem 是名字包含比对，会把遇敌石当成真的圣石", def.Name, q)
			}
		}
		if !strings.Contains(def.Memo, s.pet) || !strings.Contains(def.Memo, "交任务不算") {
			t.Errorf("%q 的说明没写对应的宠物 / 交任务不算：%q", def.Name, def.Memo)
		}
		if orig := g.Items[s.orig]; orig == nil || def.Image != orig.Image {
			t.Errorf("%q 应沿用原本圣石的图", def.Name)
		}
		if !isEncounterOnlyItem(s.id) || isEncounterOnlyItem(s.orig) {
			t.Errorf("isEncounterOnlyItem 对 %d / %d 判断不对", s.id, s.orig)
		}
	}
}

// 行商菜单：三颗遇敌石都换得到，菜单名不含旧名字，也不含「圣石」，每行不超过 17 个全角字（34 个字符宽）。
func TestEncounterOnlyStoneShop(t *testing.T) {
	w, _, _ := setup(t)
	w.registerEncounterOnlyItems()
	found := map[int]bool{}
	for _, m := range psQuestMerchants {
		for _, of := range m.Offers {
			if len(of.Items) != 1 || !isEncounterOnlyItem(of.Items[0]) {
				continue
			}
			found[of.Items[0]] = true
			row := psRowName(of.Label)
			if strings.Contains(row, "遇敌用") || strings.Contains(row, "圣石") {
				t.Errorf("菜单名 %q 还带旧名字 / 圣石", row)
			}
			width := 0
			for _, r := range row {
				if r > 0x7f {
					width += 2
				} else {
					width++
				}
			}
			if width > 34 {
				t.Errorf("菜单名 %q 宽 %d，超过 17 个全角字", row, width)
			}
			if of.CostFame != 0 { // 2026-11-28 用户定：遇敌石免费
				t.Errorf("%q 应免费（0 声望），现在 %d", row, of.CostFame)
			}
			def := w.game.Items[of.Items[0]]
			for _, s := range encounterStones {
				if s.id == of.Items[0] && (!strings.HasPrefix(row, s.name) || !strings.Contains(row, s.pet)) {
					t.Errorf("菜单名 %q 应以 %q 开头并写明 %s", row, s.name, s.pet)
				}
			}
			if def == nil || def.Name == "" {
				t.Errorf("%d 道具表没登记", of.Items[0])
			}
		}
	}
	for _, s := range encounterStones {
		if !found[s.id] {
			t.Errorf("行商没卖 %s（%d）", s.name, s.id)
		}
	}
}

// 带着遇敌石：挑遇敌队伍时当成原本那颗（遇得到对应的英雄岛后传宠物），任务判断（原编号）不算；没带遇不到。
func TestEncounterOnlyStone(t *testing.T) {
	w, db, g := setup(t)
	for _, s := range encounterStones {
		t.Run(s.name, func(t *testing.T) {
			var area *data.EncountArea
			for i := range g.Battle.Areas {
				a := &g.Battle.Areas[i]
				for _, gid := range a.Groups {
					if gr := g.Battle.Groups[gid]; gr != nil && gr.AppearItem == s.orig {
						area = a
					}
				}
				if area != nil {
					break
				}
			}
			if area == nil {
				t.Fatalf("资料里找不到要 %d 才出现的队伍", s.orig)
			}
			c, _ := enterPlayer(t, w, db, fmt.Sprintf("stone_%d", s.id), 100000, 80)
			id := int(c.ID)
			w.Do(func() {
				w.registerEncounterOnlyItems()
				p := w.players[id]
				// 遇到的宠物：挑 400 次队伍，数有几次出现了那只后传宠物
				seen := func() int {
					rnd := rand.New(rand.NewPCG(7, uint64(s.id)))
					n := 0
					for i := 0; i < 400; i++ {
						for _, sp := range battle.PickEnemies(g.Battle, area, rnd, func(item int) bool { return w.hasEncounterItem(p, item) }) {
							if sp.Temp != nil && sp.Temp.Name == s.pet && sp.Level >= s.petLv && sp.Level <= s.petLvMax {
								n++
							}
						}
					}
					return n
				}
				if w.hasEncounterItem(p, s.orig) || seen() != 0 {
					t.Fatalf("身上没有遇敌石不该遇到 Lv%d–%d 的%s", s.petLv, s.petLvMax, s.pet)
				}
				if w.addItem(p.inv, w.newItem(g.Items[s.id])) < 0 {
					t.Fatal("背包放不进去")
				}
				if !w.hasEncounterItem(p, s.orig) {
					t.Error("带着遇敌石，挑遇敌队伍时应当算有对应的圣石")
				}
				if n := seen(); n == 0 {
					t.Errorf("带着%s，400 次遇敌一次都没遇到 Lv%d–%d 的%s", s.name, s.petLv, s.petLvMax, s.pet)
				}
				if w.hasItem(p, s.orig) {
					t.Error("任务判断（原编号）不该把遇敌石当成圣石")
				}
			})
		})
	}
}

// 四圣石三位队长（poru/team01..03）：只收任务专用的鲁乌 / 迪欧 / 爱丽儿队的加美（模板 720 / 719 / 721），
// 身上有一只同模板的出战宠 / 骑宠时不会被交出，玩家自己的一般宠物（同名「加美」不同模板）更不会。
// 脚本因此可以自动交宠，不必每次暂停等玩家确认。
func TestFourStonesCaptainsOnlyTakeQuestPet(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	captains := []struct {
		file        string
		temp, stage int // 任务宠模板、进行中的事件
		stone       int // 交换后拿到的圣石
		petName     string
	}{
		{"poru/team01", 720, 55, 18556, "鲁乌"},
		{"poru/team02", 719, 56, 18557, "迪欧"},
		{"poru/team03", 721, 57, 18559, "爱丽儿队的加美"},
	}
	for ci, cp := range captains {
		n := findNPC(t, w, "ExChangeMan", cp.file)
		type pet struct {
			temp, lv     int
			battle, ride bool
		}
		cases := []struct {
			name string
			pets []pet
			gone int // 应交出的那只（pets 下标），-1 = 不交
		}{
			{"只有任务宠", []pet{{cp.temp, 1, false, false}}, 0},
			{"出战的同模板加刚领到的", []pet{{cp.temp, 30, true, false}, {cp.temp, 1, false, false}}, 1},
			{"骑乘的同模板加刚领到的", []pet{{cp.temp, 30, false, true}, {cp.temp, 1, false, false}}, 1},
			{"任务宠自己在出战", []pet{{cp.temp, 1, true, false}}, -1},
		}
		for k, c := range cases {
			t.Run(fmt.Sprintf("%s_%s", cp.petName, c.name), func(t *testing.T) {
				char, cl := besideNPC(t, w, db, fmt.Sprintf("cap%d_%d", ci, k), n)
				id := int(char.ID)
				exChar(w, id, func(p *entity) {
					p.setEventNow(64)
					p.setEventNow(cp.stage)
				})
				var slots []int
				for _, pt := range c.pets {
					s := givePet(t, w, id, enemyOfTemp(t, w.game, pt.temp), pt.lv)
					slots = append(slots, s)
					exChar(w, id, func(p *entity) {
						if pt.battle {
							p.pets.Battle = s
						}
						if pt.ride {
							p.pets.Ride = s
						}
					})
				}
				dinoTalk(w, cl, id, n)
				exChar(w, id, func(p *entity) {
					if got := w.hasItem(p, cp.stone); got != (c.gone >= 0) {
						t.Errorf("拿到圣石 = %v，应为 %v", got, c.gone >= 0)
					}
					for i, s := range slots {
						has := p.pets.Pets[s] != nil && p.pets.Pets[s].TempNo == c.pets[i].temp && p.pets.Pets[s].Level == c.pets[i].lv
						if i == c.gone && has {
							t.Errorf("第 %d 只应交出", i)
						}
						if i != c.gone && !has {
							t.Errorf("第 %d 只（出战 %v 骑乘 %v）不该交出", i, c.pets[i].battle, c.pets[i].ride)
						}
					}
				})
			})
		}
	}
	// 玩家自己的一般「加美」（别的模板）：队长不收，也不会因为名字像就交出去
	n := findNPC(t, w, "ExChangeMan", "poru/team03")
	normal := 0
	for no, tp := range g.Battle.Temps {
		if tp != nil && tp.Name == "加美" && no != 721 {
			normal = no
			break
		}
	}
	if normal == 0 {
		t.Skip("没有一般的加美模板")
	}
	char, cl := besideNPC(t, w, db, "cap_own_gami", n)
	id := int(char.ID)
	exChar(w, id, func(p *entity) { p.setEventNow(64); p.setEventNow(57) })
	own := givePet(t, w, id, enemyOfTemp(t, w.game, normal), 5)
	givePet(t, w, id, enemyOfTemp(t, w.game, 721), 1)
	dinoTalk(w, cl, id, n)
	exChar(w, id, func(p *entity) {
		if p.pets.Pets[own] == nil || p.pets.Pets[own].TempNo != normal {
			t.Error("玩家自己的一般加美不该被交出")
		}
		for _, pet := range p.pets.Pets {
			if pet != nil && pet.TempNo == 721 {
				t.Error("任务专用的加美应该交出")
			}
		}
	})
}
