package world

import (
	"sort"
	"testing"
)

// psbtn_test.go：每位单机 NPC（含随身窗口）的窗口都走得到、都是原版道具店样式的清单。
//
// 2026-11-28 以前这里审的是「表格窗」的按钮规则（主按钮只叫「确定」或「进入」、离开、没有「买五个」）。
// 所有单机 NPC 的窗口都改成原版道具店样式、表格窗整套删掉以后，按钮是客户端画的「返回 / 离开」，没有什么字好审了；
// 这里只留「逐位 NPC 往下走，每一种进门的窗口都真的走到过」：新增或改动窗口时不会漏登记。

// TestPSEveryWindowReached 把每位单机 NPC 的窗口逐层走一遍（点每个能点的兑换 / 进下一层的行），记下走到过的窗口编号：
//   - 开出来的窗口只能是原版道具店样式的清单（kind "shop"），不准再出现别的样式（表格窗 pstable、交易窗 psdeal、图形清单 pslist）；
//   - 下面这些进门的窗口一个都不能漏。
func TestPSEveryWindowReached(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	w.initPrivateServerNPCs()
	ex := &psExplorer{t: t, w: w, db: db}
	type node struct {
		root psExRoot
		path []psExStep
	}
	var queue []node
	for _, r := range psExploreRoots(w) {
		queue = append(queue, node{root: r})
	}
	visited := map[string]bool{}
	seenSeq := map[int]bool{}
	for len(queue) > 0 && ex.count < 4000 {
		nd := queue[0]
		queue = queue[1:]
		id := ex.fresh(nd.root, nd.path)
		if id == 0 {
			continue
		}
		win := ex.window(id)
		if win == nil {
			continue
		}
		if win.kind != "shop" {
			if win.kind == "pstable" || win.kind == "psdeal" || win.kind == "pslist" {
				t.Errorf("%s → %v：不准再出现旧的窗口样式 %q（seq %d）", nd.root.name, nd.path, win.kind, win.seq)
			}
			continue
		}
		seenSeq[win.seq] = true
		key := nd.root.name + "|" + itoa(win.seq) + "|" + psWinKey(win)
		if visited[key] {
			continue
		}
		visited[key] = true
		for _, act := range psMenuActs(win) {
			id2 := ex.fresh(nd.root, nd.path)
			if id2 == 0 {
				continue
			}
			ex.reply(id2, act)
			if got := ex.window(id2); got != nil && got.kind == "shop" {
				seenSeq[got.seq] = true
				queue = append(queue, node{root: nd.root, path: append(append([]psExStep(nil), nd.path...), act)})
			}
		}
	}
	// 每一种窗口都走到过；这里只记进门这一层，更深的层由 TestPSDealExplorer、pswin2_test.go、pswin3_test.go 逐层走
	for name, seq := range map[string]int{
		"PK军需官": psSeqPKMain, "素材行商": psSeqMatMain,
		"任务行商": psSeqQuestShop, "初级军需官": psSeqBasicMain, "中级商城": psSeqMidMain, "声望点券": psSeqFameEx, "高级商城": psSeqExMain,
		"培育大师": psSeqTrainMain,
		"MM专柜": psSeqEssenceMM, "回收所": psSeqGeneExtract, "悬赏": psSeqBountyMain,
		"试炼塔": psSeqHubTower, "纪元导师": psSeqEraMain,
		"庄园总管": psSeqGuildMain, "铁匠": psSeqBlacksmith,
		"PK裁判": psSeqPKRef,
	} {
		if !seenSeq[seq] {
			t.Errorf("总测试没有走到窗口「%s」(%d)", name, seq)
		}
	}
	seqs := make([]int, 0, len(seenSeq))
	for s := range seenSeq {
		seqs = append(seqs, s)
	}
	sort.Ints(seqs)
	t.Logf("共走了 %d 个角色、%d 份清单、%d 种窗口", ex.count, len(visited), len(seqs))
}

// btnFindNPC 在所有楼层里找第一个这个功能的 NPC（悬赏官在渔村户外，不在大厅）。
func btnFindNPC(w *World, fn string) *entity {
	var n *entity
	w.Do(func() {
		for _, fl := range w.floors {
			for _, o := range fl {
				if o.npc != nil && o.npc.Function == fn && (n == nil || o.id < n.id) {
					n = o
				}
			}
		}
	})
	return n
}
