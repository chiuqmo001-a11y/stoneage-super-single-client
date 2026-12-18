package world

import (
	"fmt"
	"strings"
	"testing"

	"sa/server/internal/proto"
)

// 2026-11-28 用户定：货架上「纪元没到就整行不出现」的项目，一律改成摆出来、锁住——
// 照常列出（价钱、说明照常），灰掉、状态栏写「版本未到」、按不动；服务端成交时仍要再查一次纪元；纪元到了照常成交。
// （整位 NPC 在某纪元之前不出现——铁匠、5.0 以后的任务行商——不在此列，下面最后一个测试照旧。）

// lockRow 表格窗里的一行：名称（第一格）、整行文字、是不是锁住（灰 + 主按钮按不了 + 写了「版本未到」）。
type lockRow struct {
	name   string
	line   string
	locked bool
}

func lockRows(text string) []lockRow {
	var out []lockRow
	for _, ln := range strings.Split(text, "\n") {
		if !strings.HasPrefix(ln, "R|") {
			continue
		}
		f := strings.Split(ln, "|")
		name := ""
		if len(f) > 5 {
			name = f[5]
		}
		dis := len(f) > 2 && strings.Contains(","+f[2]+",", ",1,")
		out = append(out, lockRow{name: name, line: ln, locked: f[1] == "1" && dis && strings.Contains(ln, "版本未到")})
	}
	return out
}

// lockSpec 一张清单：怎么打开、第几项要到哪个纪元、纪元到了按下去该怎样（nav 进下一层 / deal 出预览）。
type lockSpec struct {
	name    string
	fn      string // 开这张清单的 NPC（回传要对得上它的功能）
	seq     int
	open    func(w *World, p, n *entity)
	minEras []int          // 每一行要到的纪元（0 = 一直开放）
	eras    []int          // 要测的纪元
	accept  map[int]string // 行号（从 0 起）→ nav / deal：纪元到了按下去该有的结果
}

func TestLockedRowsStayOnShelf(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, id, cl := psHallSetup(t, "eralock")
	eras := []int{Era40, Era50, Era60, Era70, Era80, EraCleared}

	var specs []lockSpec
	specs = append(specs,
		lockSpec{"版本纪元导师", "PSHub", psSeqEraMain, func(w *World, p, n *entity) { w.openEraHub(p, n) }, []int{0, Era50, Era70}, eras, map[int]string{2: "nav"}},
		lockSpec{"高级点券商城（分页：骑宠、暴龙、年兽之蛋、四圣兽与魔兽之蛋、觉醒）", "PSExchange", psSeqExMain, func(w *World, p, n *entity) { w.openTableAExchangeMain(p, n) }, func() []int {
			var m []int
			for _, it := range tableAUtilityPets {
				m = append(m, it.MinEra)
			}
			for _, it := range tableADinoMech {
				m = append(m, it.MinEra)
			}
			for _, d := range psZodiacEggs {
				m = append(m, d.MinEra)
			}
			m = append(m, psSacredEgg.MinEra, psMagicEgg.MinEra)
			for range tableA2DRecipes {
				m = append(m, Era30)
			}
			return append(m, Era70) // 帖伊诺斯觉醒
		}(), eras, func() map[int]string {
			baseDino := len(tableAUtilityPets)
			baseEgg := baseDino + len(tableADinoMech)
			baseSacred := baseEgg + len(psZodiacEggs)
			return map[int]string{
				0:            "deal", // 经典骑宠首项
				baseDino:     "deal", // 暴龙/机械首项
				baseEgg:      "deal", // 年兽之蛋首项
				baseSacred:   "deal", // 四圣兽之蛋
				baseSacred+1: "deal", // 魔兽之蛋
			}
		}()},
		lockSpec{"骑乘资格", "PSMidShop", psSeqRideCertV2, func(w *World, p, n *entity) { w.openRideCertV2Menu(p, n) }, func() []int {
			var m []int
			for _, r := range psAllRideCertsV2 {
				m = append(m, r.MinEra)
			}
			return m
		}(), eras, map[int]string{0: "deal"}},
		lockSpec{"初级军需官（智慧果、忠诚药、深层羽毛、钻石矿、经验之壶、抓宠棍棒）", "PSBasicShop", psSeqBasicMain, func(w *World, p, n *entity) { w.openBasicMain(p, n) }, func() []int {
			m := []int{0, 0, 0, 0, 0, 0} // 智慧果礼包四行、忠诚药两行一直开放
			for _, f := range psDeepFeathers {
				m = append(m, f.MinEra)
			}
			return append(m, Era40, 0, 0) // 钻石矿；经验之壶、抓宠棍棒一直开放
		}(), append([]int{Era25}, eras...), nil},
		lockSpec{"合成素材行商", "PSMatShop", psSeqMatMain, func(w *World, p, n *entity) { w.openMatShopMain(p, n) }, func() []int {
			var m []int
			for _, g := range allMatGroups() {
				m = append(m, g.MinEra)
			}
			return m
		}(), eras, map[int]string{0: "nav"}},
		lockSpec{"PK专用军需官", "PSPKShop", psSeqPKMain, func(w *World, p, n *entity) { w.openPKShopMain(p, n) }, func() []int {
			var m []int
			for _, c := range psPKCatalog {
				for range c.Items {
					m = append(m, c.MinEra)
				}
			}
			return m
		}(), eras, nil},
		lockSpec{"精炼装备铁匠", "PSBlacksmith", psSeqBlacksmith, func(w *World, p, n *entity) { w.openBlacksmithHub(p, n) }, []int{0, Era80}, []int{Era50, Era70, Era80}, map[int]string{0: "nav", 1: "nav"}},
	)
	var qeras []int
	for _, tier := range psQuestEquipTiers {
		for _, it := range tier.Items {
			qeras = append(qeras, it.MinEra)
		}
	}
	midEras := append([]int(nil), qeras...)
	for _, r := range psAllRideCertsV2 {
		midEras = append(midEras, r.MinEra)
	}
	midEras = append(midEras, 0) // 四维洗点重置
	midEras = append(midEras, 0) // 极品人卡（测试角色是 5 转 Lv140、点数不到满点，买得了）
	specs = append(specs, lockSpec{"中级点券商城（任务神装 T1～T4、骑乘证、洗点、极品人卡）", "PSMidShop", psSeqMidMain, func(w *World, p, n *entity) { w.openMidMain(p, n) }, midEras, eras,
		map[int]string{len(qeras): "deal", len(midEras) - 2: "deal", len(midEras) - 1: "deal"}})

	for _, sp := range specs {
		npc := btnFindNPC(w, sp.fn)
		if npc == nil {
			t.Fatalf("找不到 NPC %s", sp.fn)
		}
		for _, era := range sp.eras {
			// open 打开清单（每次重新配角色：钱、宠物、纪元都是新的）
			open := func() *lockRowSet {
				var rs lockRowSet
				w.Do(func() {
					p := w.players[id]
					psRichSetup(t, w, p)
					w.setEra(p, era)
					w.placeOnFloor(p, npc.floor, npc.x, npc.y+1, 0)
					cl.take()
					sp.open(w, p, npc)
				})
				var win *proto.NpcWindow
				var shop *proto.ShopWindow
				for _, m := range cl.take() {
					switch v := m.(type) {
					case *proto.NpcWindow:
						win = v
					case *proto.ShopWindow:
						shop = v
					}
				}
				if shop != nil && shop.Plain && shop.Seq == sp.seq { // 原版道具店样式的清单：锁住 = 灰掉写「版本未到」
					rs.plain = true
					for _, it := range shop.Items {
						rs.rows = append(rs.rows, lockRow{name: it.Name, line: fmt.Sprintf("%+v", it), locked: psVerLocked(it) || (it.Sealed && it.State == "版本未到")})
					}
					rs.text = fmt.Sprintf("%+v", shop.Items)
					return &rs
				}
				t.Fatalf("%s（纪元 %d）应开原版道具店样式的清单 %d：窗口 %+v、清单 %+v", sp.name, era, sp.seq, win, shop)
				return &rs
			}
			rs := open()
			if len(rs.rows) != len(sp.minEras) {
				t.Errorf("%s（纪元 %d）纪元没到的也要列出：应有 %d 行，实际 %d：%q", sp.name, era, len(sp.minEras), len(rs.rows), rs.text)
				continue
			}
			for i, r := range rs.rows {
				want := era < sp.minEras[i]
				if r.locked != want {
					t.Errorf("%s（纪元 %d）第 %d 行「%s」锁住应为 %v：%q", sp.name, era, i+1, r.name, want, r.line)
				}
				// 序号对应：点第 i+1 行（纪元到了又没写期望的行，例如会开战的晋级战，不点）
				if !want && sp.accept[i] == "" {
					continue
				}
				open()                            // 每一行都重新配角色、重开清单（上一行的回传可能已经改了东西）
				reply := fmt.Sprintf("%d|1", i+1) // 原版道具店样式回传「第几项|个数」
				w.NpcWindowReply(id, npc.id, sp.seq, 0, reply)
				var got *proto.NpcWindow
				var gotShop *proto.ShopWindow
				for _, m := range cl.take() {
					switch v := m.(type) {
					case *proto.NpcWindow:
						got = v
					case *proto.ShopWindow:
						gotShop = v
					}
				}
				switch {
				case want && !(got == nil && (gotShop == nil || gotShop.Seq == sp.seq && gotShop.Mode == "buy")):
					t.Errorf("%s（纪元 %d）第 %d 行「%s」纪元没到，成交 / 进入应被拒（清单原样重开或什么都不开），却得到 %+v / %+v", sp.name, era, i+1, r.name, got, gotShop)
				case !want && sp.accept[i] == "nav" && !(gotShop != nil && gotShop.Seq != sp.seq): // 进下一层：另一张原版道具店样式的清单
					t.Errorf("%s（纪元 %d）第 %d 行「%s」纪元到了，应能进下一层，却得到 %+v / %+v", sp.name, era, i+1, r.name, got, gotShop)
				case !want && sp.accept[i] == "deal" && !(gotShop != nil && (gotShop.Mode == "ask" || gotShop.Seq == psSeqDealPick)): // 出预览：确认窗 / 「你的宠物」清单
					t.Errorf("%s（纪元 %d）第 %d 行「%s」纪元到了，应出预览，却得到 %+v / %+v", sp.name, era, i+1, r.name, got, gotShop)
				}
			}
		}
	}
}

type lockRowSet struct {
	rows  []lockRow
	text  string
	plain bool // 原版道具店样式的清单（不是表格窗）
}

// 5.0 以后的东西纪元没到时，成交时服务端自己还要再查一次（不能只靠窗口灰掉）：直接绕过窗口调用成交函数。
func TestLockedRowsRejectedServerSide(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, id, cl := psHallSetup(t, "eralock2")
	basic := psFindNPC(w, "PSBasicShop")
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p)
		w.setEra(p, Era40)
		w.placeOnFloor(p, psHallFloor, basic.x, basic.y+1, 0)
		cl.take()
		v0, g0 := w.getVouchers(p), p.char.Gold
		// 魔兽之蛋（5.0）、帖伊诺斯觉醒（7.0）、骑乘证（8.0 的斑尼迪克）、钻石矿（降回 2.5）都不能成交
		w.psBuyPetEgg(p, psMagicEgg)
		w.psExchangeMechDragon(p)
		for i, r := range psAllRideCertsV2 {
			if r.MinEra > Era40 {
				w.handleRideCertV2(p, basic, 0, i+1)
			}
		}
		w.setEra(p, Era25)
		w.handleDiamondOreBuy(p, 1)
		for _, m := range cl.take() {
			if sw, ok := m.(*proto.ShopWindow); ok && (sw.Mode == "ask" || sw.Seq == psSeqDealPick) {
				t.Errorf("纪元没到不该出预览：%+v", m)
			}
		}
		if p.psPending != nil && p.psPending.deal != nil {
			t.Errorf("纪元没到不该登记要确认的交易：%+v", p.psPending.deal)
		}
		if w.getVouchers(p) != v0 || p.char.Gold != g0 || psInvCount(p, psDiamondOreItem) != 0 {
			t.Errorf("纪元没到不该扣东西")
		}
	})
}

// 整位 NPC 在某纪元之前不出现的（5.0 以后的任务行商）照旧不动。
func TestEraGatedNPCsStillHidden(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, id, _ := psHallSetup(t, "eraveil_npc")
	set := func(era int) { w.Do(func() { w.setEra(w.players[id], era) }) }
	for _, c := range []struct {
		fn  string
		era int
	}{{"PSQuestShop56", Era50}, {"PSQuestShop70", Era70}, {"PSQuestShop80", Era80}} {
		n := psFindNPC(w, c.fn)
		if n == nil {
			t.Fatalf("要有 %s", c.fn)
		}
		set(Era40)
		w.Do(func() {
			if !w.npcLockedFor(w.players[id], n) {
				t.Errorf("4.0 时 %s 应对玩家隐藏", c.fn)
			}
		})
		set(c.era)
		w.Do(func() {
			if w.npcLockedFor(w.players[id], n) {
				t.Errorf("%d 纪元时 %s 应出现", c.era, c.fn)
			}
		})
	}
}
