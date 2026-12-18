package world

import "testing"

// 高版本资料目录的 NPC：纪元不够看不到、说不上话、任务清单也不列；3.0 战斗 NPC 要有对话行为。
func TestNpcEraGate(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, g := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "npc_era", 100000, 80)
	id := int(c.ID)

	// 3.0 战斗 NPC 原版资料缺 .template，补上之后要是 NPCEnemy
	want := map[string]bool{"PC团老大": false, "黑暗精灵王": false, "席格": false, "水怪克拉肯": false, "副园长巴克": false, "席思": false}
	for _, list := range g.NPCs {
		for _, n := range list {
			if _, ok := want[n.Name]; ok && n.Function == "NPCEnemy" {
				want[n.Name] = true
			}
		}
	}
	for name, ok := range want {
		if !ok {
			t.Errorf("%s 没有 NPCEnemy 对话行为", name)
		}
	}

	w.Do(func() {
		p := w.players[id]
		var gem, ok25 *entity
		for _, es := range w.floors {
			for _, o := range es {
				if o.npc == nil {
					continue
				}
				if o.npc.Name == "宝石提炼师" && gem == nil {
					gem = o
				}
				if npcRequiredEra(o.npc) == Era25 && ok25 == nil && o.npc.Function != "" {
					ok25 = o
				}
			}
		}
		if gem == nil || ok25 == nil {
			t.Fatal("找不到测试用的 NPC")
		}
		if got := npcRequiredEra(gem.npc); got != Era40 {
			t.Fatalf("宝石提炼师（%s）应是 4.0，得到 %d", gem.npc.Source, got)
		}
		w.setEra(p, Era25)
		if !w.npcLockedFor(p, gem) {
			t.Error("2.5 纪元不该看得到 4.0 的宝石提炼师")
		}
		if w.npcLockedFor(p, ok25) {
			t.Errorf("一般 NPC %s 不该被挡", ok25.npc.Name)
		}
		w.setEra(p, Era40)
		if w.npcLockedFor(p, gem) {
			t.Error("4.0 纪元应该看得到宝石提炼师")
		}
	})
}

func TestQuestEraInfo30(t *testing.T) {
	// 3.0、4.0 合并：3.0 与 4.0 的任务都在 Era40 解锁（版本标签另见 TestQuestEraInfoOfficial）
	for _, c := range []struct{ id, era int }{{32, Era40}, {38, Era40}, {39, Era40}, {40, Era40}, {46, Era40}, {77, Era40}, {47, Era50}, {48, Era50}, {49, Era60}} {
		if got, _ := questEraInfo(c.id); got != c.era {
			t.Errorf("任务 %d 应属纪元 %d，得到 %d", c.id, c.era, got)
		}
	}
}
