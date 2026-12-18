package world

import (
	"fmt"
	"strings"
	"testing"
)

// 恐龙博士、卡坦的愿望：用户 2026-11-27 决定任务宠抓到即可交、不看等级，且绝不能交出玩家自己的出战宠 / 骑宠
// （gamedata/npc/sainasu/event/event15_1、gamedata/npc/seimu/event/event02_1；交宠规则见 petnpc.go 的 exDelPetsSafe）。

// dinoPets 是身上的宠物：temp 模板、lv 等级；battle / ride 标记出战、骑乘。回传各自的格子。
type dinoPet struct {
	temp, lv     int
	battle, ride bool
}

func dinoGive(t *testing.T, w *World, id int, pets []dinoPet) []int {
	t.Helper()
	var slots []int
	for _, dp := range pets {
		s := givePet(t, w, id, enemyOfTemp(t, w.game, dp.temp), dp.lv)
		slots = append(slots, s)
		exChar(w, id, func(p *entity) {
			if dp.battle {
				p.pets.Battle = s
			}
			if dp.ride {
				p.pets.Ride = s
			}
		})
	}
	return slots
}

// dinoTalk 跟 NPC 说话并一路按"是"/"确定"，回传沿途的讯息。
func dinoTalk(w *World, cl *fakeClient, id int, n *entity) string {
	win, msgs := exTalk(w, cl, id, n)
	all := fmtMsgs(msgs)
	if win != nil {
		all += fmtMsgs(exFinish(w, cl, id, n, win))
	}
	return all
}

func TestDinoDoctorAnyLevel(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	npc := findNPC(t, w, "ExChangeMan", "sainasu/event/event15_1")
	type tc struct {
		name   string
		ev     int // 15 = (一) 鲁尼帖斯，16 = (二) 贝鲁卡
		pets   []dinoPet
		gone   int  // 应交出的那一格（pets 的下标），-1 为不交
		done   bool // 任务应完成
		busyOK bool // 应提示出战 / 骑乘中不能交
	}
	cases := []tc{
		{"一_1级", 15, []dinoPet{{74, 1, false, false}}, 0, true, false},
		{"一_高级", 15, []dinoPet{{74, 60, false, false}}, 0, true, false},
		{"一_出战加新抓", 15, []dinoPet{{74, 40, true, false}, {74, 3, false, false}}, 1, true, false},
		{"一_只有出战", 15, []dinoPet{{74, 40, true, false}}, -1, false, true},
		{"二_1级", 16, []dinoPet{{191, 1, false, false}}, 0, true, false},
		{"二_高级", 16, []dinoPet{{191, 80, false, false}}, 0, true, false},
		{"二_出战加新抓", 16, []dinoPet{{191, 60, true, false}, {191, 17, false, false}}, 1, true, false},
		{"二_骑乘加新抓", 16, []dinoPet{{191, 60, false, true}, {191, 17, false, false}}, 1, true, false},
		{"二_练高的同种加新抓", 16, []dinoPet{{191, 70, false, false}, {191, 16, false, false}}, 1, true, false},
		{"二_只有骑乘", 16, []dinoPet{{191, 60, false, true}}, -1, false, true},
		{"二_只有出战", 16, []dinoPet{{191, 60, true, false}}, -1, false, true},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			char, cl := besideNPC(t, w, db, fmt.Sprintf("dino%d", i), npc)
			id := int(char.ID)
			exChar(w, id, func(p *entity) {
				p.char.Level = 20
				if c.ev == 16 {
					p.setEventDone(15)
				}
				p.setEventNow(c.ev)
			})
			slots := dinoGive(t, w, id, c.pets)
			msgs := dinoTalk(w, cl, id, npc)
			exChar(w, id, func(p *entity) {
				if p.eventDone(c.ev) != c.done {
					t.Fatalf("事件 %d 完成 = %v，应为 %v；讯息：%s", c.ev, p.eventDone(c.ev), c.done, msgs)
				}
				for k, s := range slots {
					has := p.pets.Pets[s] != nil && p.pets.Pets[s].TempNo == c.pets[k].temp && p.pets.Pets[s].Level == c.pets[k].lv
					if k == c.gone && has {
						t.Errorf("第 %d 只（Lv%d）应交出", k, c.pets[k].lv)
					}
					if k != c.gone && !has {
						t.Errorf("第 %d 只（Lv%d，出战 %v 骑乘 %v）不该交出", k, c.pets[k].lv, c.pets[k].battle, c.pets[k].ride)
					}
				}
				if c.pets[0].battle && p.pets.Battle != slots[0] {
					t.Error("出战宠应维持出战")
				}
				if c.pets[0].ride && p.pets.Ride != slots[0] {
					t.Error("骑宠应维持骑乘")
				}
				if c.done && c.ev == 16 {
					got := false
					for _, pet := range p.pets.Pets {
						if pet != nil && pet.TempNo != 191 {
							got = true
						}
					}
					if !got {
						t.Error("交出贝鲁卡应拿到谢礼宠物（布克布克）")
					}
				}
			})
			if c.busyOK != strings.Contains(msgs, "不能交出") {
				t.Errorf("出战 / 骑乘提示 = %v，应为 %v：%s", !c.busyOK, c.busyOK, msgs)
			}
		})
	}
}

func TestKatanWishAnyLevel(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	npc := findNPC(t, w, "ExChangeMan", "seimu/event/event02_1")
	if g.Items[2607] == nil {
		t.Skip("没有火难的戒指")
	}
	// 第一批 加格(223)+邦恩吉(224)，第二批 克邦凯斯(221)+加克拉(222)；1 级与高等级都收，出战的加格不交
	for _, lv := range []int{1, 40} {
		t.Run(fmt.Sprint(lv), func(t *testing.T) {
			char, cl := besideNPC(t, w, db, fmt.Sprintf("katan%d", lv), npc)
			id := int(char.ID)
			exChar(w, id, func(p *entity) { p.setEventNow(35) })
			// 出战中的是一只高等级加格，另外带一只刚抓的加格
			first := dinoGive(t, w, id, []dinoPet{{223, 50, true, false}, {223, lv, false, false}, {224, lv, false, false}})
			msgs := dinoTalk(w, cl, id, npc)
			exChar(w, id, func(p *entity) {
				if !w.hasItem(p, 2607) {
					t.Fatalf("交加格、邦恩吉应拿到火难的戒指：%s", msgs)
				}
				if pet := p.pets.Pets[first[0]]; pet == nil || pet.Level != 50 || p.pets.Battle != first[0] {
					t.Error("出战中的加格不该交出")
				}
				if p.pets.Pets[first[1]] != nil || p.pets.Pets[first[2]] != nil {
					t.Error("应交出刚抓的加格与邦恩吉")
				}
			})
			// 第二批：只有骑乘中的克邦凯斯 → 不交、提示
			second := dinoGive(t, w, id, []dinoPet{{221, lv, false, true}, {222, lv, false, false}})
			msgs = dinoTalk(w, cl, id, npc)
			exChar(w, id, func(p *entity) {
				if p.eventDone(35) || p.pets.Pets[second[0]] == nil || p.pets.Pets[second[1]] == nil || p.pets.Ride != second[0] {
					t.Fatalf("只有骑乘中的克邦凯斯时不该交换：%s", msgs)
				}
				p.pets.Ride = -1 // 下骑
			})
			if !strings.Contains(msgs, "不能交出") {
				t.Errorf("应提示骑乘中的不能交：%s", msgs)
			}
			msgs = dinoTalk(w, cl, id, npc)
			exChar(w, id, func(p *entity) {
				if !p.eventDone(35) {
					t.Fatalf("下骑后应完成卡坦的愿望：%s", msgs)
				}
				if p.pets.Pets[second[0]] != nil && p.pets.Pets[second[0]].TempNo == 221 {
					t.Error("克邦凯斯应交出")
				}
				if w.hasItem(p, 2607) {
					t.Error("火难的戒指应交回")
				}
				if pet := p.pets.Pets[first[0]]; pet == nil || pet.TempNo != 223 {
					t.Error("出战中的加格一直不该交出")
				}
			})
		})
	}
}
