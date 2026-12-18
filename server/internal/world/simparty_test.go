package world

import (
	"fmt"
	"testing"
	"time"
)

// 模拟玩家队伍（simparty.go）：生成数量、纪元门禁、走动不进不可走格 / 不出范围 / 不挡传送点与 NPC 面前、总上限、真人走开就收、不写库。

func simPartyTestPlace(w *World, p *entity, floor, x, y int) {
	w.placeOnFloor(p, floor, x, y, 0)
}

// simPartyRun 让时钟每 0.3 秒走一格，连走 n 次 tick（一次 tick 就是巴士时钟的一下）。
func simPartyRun(w *World, clock *time.Time, n int, each func()) {
	for i := 0; i < n; i++ {
		*clock = clock.Add(300 * time.Millisecond)
		w.tickSimParties()
		if each != nil {
			each()
		}
	}
}

func TestSimPartySpawnWalkAndRules(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	c, _ := enterPlayer(t, w, db, "simpartyA", 100000, 140)
	id := int(c.ID)
	clock := time.Now()
	w.Do(func() {
		w.now = func() time.Time { return clock }
		p := w.players[id]
		w.setEra(p, EraCleared)

		check := func(label string) {
			for _, party := range w.simParties.parties {
				sp := &simPartySpots[party.spot]
				if n := len(party.members); n < 1 || n > 5 {
					t.Fatalf("%s：队伍人数 %d 不在 1~5", label, n)
				}
				if len(party.members) > 1 && !party.members[0].simLeader {
					t.Fatalf("%s：多人队伍的队长没有队长标记", label)
				}
				names := map[string]bool{}
				for _, m := range party.members {
					if names[m.name] {
						t.Fatalf("%s：同一队重名 %s", label, m.name)
					}
					names[m.name] = true
					if !g.Tiles.Walkable(g.Floors[m.floor], m.x, m.y) {
						t.Fatalf("%s：%s 站在不可走的格子 %d (%d,%d)", label, m.name, m.floor, m.x, m.y)
					}
					if abs(m.x-sp.x) > sp.radius || abs(m.y-sp.y) > sp.radius {
						t.Fatalf("%s：%s 走出了范围 (%d,%d) 落点 (%d,%d) 半径 %d", label, m.name, m.x, m.y, sp.x, sp.y, sp.radius)
					}
					for dx := -1; dx <= 1; dx++ {
						for dy := -1; dy <= 1; dy++ {
							if _, ok := g.Warps[m.floor][[2]int{m.x + dx, m.y + dy}]; ok {
								t.Fatalf("%s：%s 挡在传送点旁 (%d,%d)", label, m.name, m.x, m.y)
							}
						}
					}
					for _, o := range w.floors[m.floor] {
						if o.kind == "npc" && w.simPartyOf(o.id) == nil && abs(o.x-m.x) <= 1 && abs(o.y-m.y) <= 1 {
							t.Fatalf("%s：%s 站在 NPC %s 面前 (%d,%d)", label, m.name, o.name, m.x, m.y)
						}
					}
					if m.level < max(1, sp.lvLo-2) || m.level > sp.lvHi+2 {
						t.Fatalf("%s：%s 等级 %d 不贴近练级点 Lv%d~%d", label, m.name, m.level, sp.lvLo, sp.lvHi)
					}
					if m.client != nil || m.char.ID != 0 {
						t.Fatalf("模拟玩家不该有连线或角色存档")
					}
				}
			}
			if w.simParties.entities > simPartyMaxEntities {
				t.Fatalf("%s：实体 %d 超过上限 %d", label, w.simParties.entities, simPartyMaxEntities)
			}
		}

		// 渔村（2000）：五处合计 12~19 组（2026-11-28 铺开后；每处每次检查补一组）
		simPartyTestPlace(w, p, 2000, 70, 92)
		simPartyRun(w, &clock, 60, nil) // 18 秒，6 次检查，每处一次补一组
		simPartyRun(w, &clock, 40, nil)
		cnt := len(w.simParties.parties)
		if cnt < 12 || cnt > 19 {
			t.Fatalf("渔村应有 12~19 组模拟玩家，实际 %d", cnt)
		}
		moved := false
		start := map[int][2]int{}
		for _, party := range w.simParties.parties {
			start[party.members[0].id] = [2]int{party.members[0].x, party.members[0].y}
		}
		simPartyRun(w, &clock, 1200, func() { check("渔村") }) // 6 分钟
		for _, party := range w.simParties.parties {
			if s, ok := start[party.members[0].id]; ok && s != [2]int{party.members[0].x, party.members[0].y} {
				moved = true
			}
		}
		if !moved {
			t.Fatal("渔村的模拟玩家一步都没动")
		}

		// 练级点：每处的组数在该处设定的范围里（6~12 组，一次检查补一组，所以要多等一会）；纪元够才生成
		for _, si := range []int{0, 5, 12} {
			sp := &simPartySpots[si]
			simPartyTestPlace(w, p, sp.floor, sp.x, sp.y)
			simPartyRun(w, &clock, 200, nil) // 60 秒，20 次检查
			n := 0
			for _, party := range w.simParties.parties {
				if party.spot == si {
					n++
				}
			}
			if n < sp.minG || n > sp.maxG {
				t.Fatalf("%s 应有 %d~%d 组，实际 %d", sp.name, sp.minG, sp.maxG, n)
			}
			simPartyRun(w, &clock, 800, func() { check(sp.name) })
		}

		// 真人走开一分钟以上：收光
		simPartyTestPlace(w, p, 2000, 70, 92)
		simPartyRun(w, &clock, 600, nil)
		for _, party := range w.simParties.parties {
			if simPartySpots[party.spot].floor != 2000 {
				t.Fatalf("真人离开后，%s 的模拟队伍还在", simPartySpots[party.spot].name)
			}
		}
		// 到期换批新的：存活超过 16 分钟的队伍不该存在
		simPartyRun(w, &clock, 4000, nil)
		for _, party := range w.simParties.parties {
			if clock.After(party.dieAt.Add(time.Minute)) {
				t.Fatalf("队伍到期没有换掉")
			}
		}
		if len(w.simParties.parties) < 12 {
			t.Fatalf("到期换批之后渔村又补满：实际 %d 组", len(w.simParties.parties))
		}
	})
}

// 低纪元的真人到不了的楼层不放模拟队伍（纪元门禁）；总上限。
func TestSimPartyEraGateAndCap(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	c, _ := enterPlayer(t, w, db, "simpartyB", 100000, 100)
	id := int(c.ID)
	clock := time.Now()
	w.Do(func() {
		w.now = func() time.Time { return clock }
		p := w.players[id]
		w.setEra(p, Era25)
		// 水龙洞窟蓝龟（60009）是 3.0 的楼层：2.5 的人传到那里不该有模拟队伍
		var si int
		for i := range simPartySpots {
			if simPartySpots[i].floor == 60009 {
				si = i
			}
		}
		if floorRequiredEra(60009) <= Era25 {
			t.Skip("60009 不是高纪元楼层")
		}
		simPartyTestPlace(w, p, 60009, simPartySpots[si].x, simPartySpots[si].y)
		simPartyRun(w, &clock, 200, nil)
		if len(w.simParties.parties) != 0 {
			t.Fatalf("2.5 的人在 3.0 楼层不该看到模拟队伍：%d 组", len(w.simParties.parties))
		}
	})
	// 总上限：很多真人分散在各落点
	var ids []int
	for i := 0; i < 12; i++ {
		cc, _ := enterPlayer(t, w, db, fmt.Sprintf("simcap%d", i), 100000, 140)
		ids = append(ids, int(cc.ID))
	}
	w.Do(func() {
		for i, pid := range ids {
			p := w.players[pid]
			w.setEra(p, EraCleared)
			sp := &simPartySpots[i]
			simPartyTestPlace(w, p, sp.floor, sp.x, sp.y)
		}
		simPartyRun(w, &clock, 600, nil)
		if w.simParties.entities > simPartyMaxEntities || w.simParties.entities == 0 {
			t.Fatalf("实体数 %d 应在 1~%d", w.simParties.entities, simPartyMaxEntities)
		}
		total := 0
		for _, party := range w.simParties.parties {
			total += len(party.members)
		}
		if total != w.simParties.entities {
			t.Fatalf("实体计数 %d 与实际 %d 不一致", w.simParties.entities, total)
		}
		t.Logf("12 位真人分散在 12 个落点：%d 组、%d 个实体（上限 %d）", len(w.simParties.parties), total, simPartyMaxEntities)
	})
}

// 点模拟队伍成员出现的是野外偶遇选单（寒暄 / 切磋），不新增奖励来源。
func TestSimPartyTalkUsesWildMenu(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	c, _ := enterPlayer(t, w, db, "simpartyC", 100000, 140)
	id := int(c.ID)
	clock := time.Now()
	w.Do(func() {
		w.now = func() time.Time { return clock }
		p := w.players[id]
		w.setEra(p, EraCleared)
		simPartyTestPlace(w, p, 2000, 70, 92)
		simPartyRun(w, &clock, 120, nil)
		if len(w.simParties.parties) == 0 {
			t.Fatal("没有模拟队伍")
		}
		n := w.simParties.parties[0].members[0]
		if n.npc == nil || n.npc.Function != "PSWildPlayer" {
			t.Fatalf("模拟队伍成员应走 PSWildPlayer：%+v", n.npc)
		}
		w.psWildTalk(p, n)
		if p.window == nil || p.window.seq != psSeqWildTalk {
			t.Fatalf("应出现偶遇选单，实际 %+v", p.window)
		}
	})
}

// 2026-11-28 铺开：每个落点都要真的放得下人——楼层存在、落点能站、范围里可站的格子够多、名字不重复、每处在真人到场后确实长出设定的组数。
func TestSimPartyEverySpotWorks(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, g := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	c, _ := enterPlayer(t, w, db, "simpartyD", 100000, 140)
	id := int(c.ID)
	clock := time.Now()
	if len(simPartySpots) < 70 {
		t.Fatalf("落点应有 70 处以上，实际 %d", len(simPartySpots))
	}
	seenName, seenFam := map[string]bool{}, map[string]bool{}
	for _, n := range simPartyNames {
		if seenName[n] || n == "" {
			t.Errorf("名字池里重复或空白：%q", n)
		}
		seenName[n] = true
	}
	for _, n := range simPartyFamilies {
		if seenFam[n] || n == "" {
			t.Errorf("家族名重复或空白：%q", n)
		}
		seenFam[n] = true
	}
	if len(simPartyNames) < 300 {
		t.Errorf("名字池应有 300 个以上，实际 %d", len(simPartyNames))
	}
	spotName := map[string]bool{}
	w.Do(func() {
		w.now = func() time.Time { return clock }
		p := w.players[id]
		w.setEra(p, EraCleared)
		for si := range simPartySpots {
			sp := &simPartySpots[si]
			if spotName[sp.name] {
				t.Errorf("落点重名：%s", sp.name)
			}
			spotName[sp.name] = true
			fo := g.Floors[sp.floor]
			if fo == nil {
				t.Errorf("%s：楼层 %d 不存在", sp.name, sp.floor)
				continue
			}
			if !g.Tiles.Walkable(fo, sp.x, sp.y) {
				t.Errorf("%s：落点 %d (%d,%d) 不能站", sp.name, sp.floor, sp.x, sp.y)
			}
			if sp.minG < 1 || sp.maxG < sp.minG || sp.maxSize < 1 || sp.maxSize > 5 || sp.lvLo < 1 || sp.lvHi < sp.lvLo || sp.lvHi > 140 || sp.radius < 6 {
				t.Errorf("%s：设定不合理 %+v", sp.name, *sp)
			}
			free := 0
			for x := sp.x - sp.radius; x <= sp.x+sp.radius; x++ {
				for y := sp.y - sp.radius; y <= sp.y+sp.radius; y++ {
					if w.simPartyOK(sp.floor, x, y, sp, nil) {
						free++
					}
				}
			}
			// 最多 maxG 组、每组最多 maxSize 人：可站的格子至少要有它的 3 倍，才不会挤成一团
			if need := sp.maxG * sp.maxSize * 3; free < need {
				t.Errorf("%s：范围里可站的格子只有 %d 个，放 %d 组 × %d 人太挤（至少要 %d）", sp.name, free, sp.maxG, sp.maxSize, need)
			}
			// 真人到场：一分半钟内长到设定的组数范围，同一张地图上不重名
			simPartyTestPlace(w, p, sp.floor, sp.x, sp.y)
			simPartyRun(w, &clock, 300, nil)
			n := 0
			names := map[string]bool{}
			for _, party := range w.simParties.parties {
				if party.spot == si {
					n++
				}
				if simPartySpots[party.spot].floor == sp.floor {
					for _, m := range party.members {
						if names[m.name] {
							t.Errorf("%s：同一张地图上有两个「%s」", sp.name, m.name)
						}
						names[m.name] = true
					}
				}
			}
			if n < sp.minG || n > sp.maxG {
				t.Errorf("%s：应有 %d~%d 组，实际 %d（可站格 %d）", sp.name, sp.minG, sp.maxG, n, free)
			}
		}
	})
}

// 同一队的人彼此隔一格（2026-11-28 用户定：肩并肩站时头上的名字叠在一起）：刚生成时没有两个人相邻；走了很久之后也不会两个人站同一格，
// 队员不落单（离队长不超过 2×人数+2 格）。
func TestSimPartyMembersKeepOneTileApart(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	c, _ := enterPlayer(t, w, db, "simpartyE", 100000, 140)
	id := int(c.ID)
	clock := time.Now()
	w.Do(func() {
		w.now = func() time.Time { return clock }
		p := w.players[id]
		w.setEra(p, EraCleared)
		for _, si := range []int{0, 12, 18} { // 新手区、布林帖斯、渔村医院广场
			sp := &simPartySpots[si]
			simPartyTestPlace(w, p, sp.floor, sp.x, sp.y)
			seen := map[int]bool{}
			multi := 0
			adjacentTicks, ticks := 0, 0
			simPartyRun(w, &clock, 1500, func() {
				for _, party := range w.simParties.parties {
					if party.spot != si || len(party.members) < 2 {
						continue
					}
					if !seen[party.id] { // 刚生成：没有两个人相邻
						seen[party.id] = true
						multi++
						for a, m := range party.members {
							for _, o := range party.members[a+1:] {
								if max(abs(m.x-o.x), abs(m.y-o.y)) < 2 {
									t.Fatalf("%s：刚生成的队伍里 %s 和 %s 挨在一起 (%d,%d) (%d,%d)", sp.name, m.name, o.name, m.x, m.y, o.x, o.y)
								}
							}
						}
					}
					lead := party.members[0]
					for a, m := range party.members {
						if d := max(abs(m.x-lead.x), abs(m.y-lead.y)); d > 2*len(party.members)+2+4 {
							t.Fatalf("%s：%s 离队长 %d 格，落单了", sp.name, m.name, d)
						}
						for _, o := range party.members[a+1:] {
							ticks++
							if m.x == o.x && m.y == o.y {
								t.Fatalf("%s：%s 和 %s 站在同一格 (%d,%d)", sp.name, m.name, o.name, m.x, m.y)
							}
							if max(abs(m.x-o.x), abs(m.y-o.y)) < 2 {
								adjacentTicks++
							}
						}
					}
				}
			})
			if multi == 0 {
				t.Fatalf("%s：没有生成多人的队伍", sp.name)
			}
			// 走动中偶尔会相邻（拐弯、跟上的那一步），但不该是常态
			if ticks > 0 && adjacentTicks*100/ticks > 15 {
				t.Errorf("%s：同队两人相邻的时间占 %d%%，应该大多隔一格", sp.name, adjacentTicks*100/ticks)
			}
			t.Logf("%s：多人队伍 %d 组，同队两人相邻的时间占 %d%%", sp.name, multi, adjacentTicks*100/max(1, ticks))
		}
	})
}
