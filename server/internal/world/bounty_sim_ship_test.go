//go:build bountysim

package world

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// TestBountySimFindWeekly：每周讨伐「丁档」的 k —— 各纪元找出让「练满的 5 转 140（装备按纪元）带齐陪打队友」胜率约 20% 的 k（二分，每个点 BSIM_N 场），
// 同时列出这个 k 取整前后的胜率。结果写 weekly_k.txt。
//
//	BSIM_ONLY=3.0-4.0 go test -tags bountysim -run TestBountySimFindWeekly -v ./internal/world
func TestBountySimFindWeekly(t *testing.T) {
	w := simSetup(t)
	n := simN()
	o := &simOutput{t: t}
	for _, row := range simEntryTable {
		if !simShouldRun(eraVer(row.Era)) {
			continue
		}
		mF, _ := w.simMaxedAt(row.Era, 4)
		maxF := w.simBuildHero(t, mF)
		raw := w.simFindK(maxF, row.Era, 0.20, n)
		k := simRoundK(raw)
		r := w.simRun(maxF, simOptionBase(row.Era, k), n)
		o.line("era=%d %s 丁档：二分得 k=%.3f，取整 k=%.2f → 练满满编 %s", row.Era, eraVer(row.Era), raw, k, r.String())
	}
	o.save(fmt.Sprintf("weekly_k_%s.txt", strings.ReplaceAll(simOnly(), "/", "_")))
}

// TestBountySimShipped：按正式的 k 表（psbounty.go 的 bountyFightK，每日丙档 / 每周丁档）、走正式的建敌人代码，
// 各参照队伍各打 BSIM_N 场。格内：胜率 / 平均回合 / 胜场剩血。结果写 shipped.txt。
func TestBountySimShipped(t *testing.T) {
	w := simSetup(t)
	n := simN()
	o := &simOutput{t: t}
	o.line("# 正式 k 表 × 参照队伍（每格 %d 场）：格内 胜率%% / 平均回合 / 胜场剩血%%", n)
	for _, row := range simEntryTable {
		if !simShouldRun(eraVer(row.Era)) {
			continue
		}
		type tm struct {
			name string
			h    *simHero
		}
		plS, _ := w.simEntryPlayer(row.Era, 0)
		plF, _ := w.simEntryPlayer(row.Era, 4)
		mS, _ := w.simMaxedAt(row.Era, 0)
		mF, _ := w.simMaxedAt(row.Era, 4)
		// 练满满编的陪打队友宠物成长是随机的，换一批队伍胜率能差十几个点：这一列用 8 支重新抽过的队伍各打 N/8 场再合计
		var maxFs []*simHero
		for i := 0; i < 8; i++ {
			maxFs = append(maxFs, w.simBuildHero(t, mF))
		}
		teams := []tm{{"练满满编", maxFs[0]}, {"练满单人", w.simBuildHero(t, mS)}, {"新晋级满编", w.simBuildHero(t, plF)}, {"新晋级单人", w.simBuildHero(t, plS)}}
		o.line("## %s（era=%d）", eraVer(row.Era), row.Era)
		hdr := "| 档 | k |"
		for _, x := range teams {
			hdr += " " + x.name + " |"
		}
		o.line("%s", hdr)
		for _, weekly := range []bool{false, true} {
			name := "每日丙"
			if weekly {
				name = "每周丁"
			}
			k := bountyKFor(row.Era, weekly)
			b := simOptionBase(row.Era, k)
			line := fmt.Sprintf("| %s | %.2f |", name, k)
			for ti, x := range teams {
				var r simResult
				if ti == 0 {
					for _, h := range maxFs {
						rr := w.simRun(h, b, max(1, n/8))
						r.N, r.Wins, r.Turns, r.HPLeft = r.N+rr.N, r.Wins+rr.Wins, r.Turns+rr.Turns, r.HPLeft+rr.HPLeft
					}
				} else {
					r = w.simRun(x.h, b, n)
				}
				line += fmt.Sprintf(" %.1f%%/%.1f/%.0f%% |", r.WinPct(), r.Turns/float64(max(1, r.Wins)), r.HPLeft/float64(max(1, r.Wins))*100)
			}
			o.line("%s", line)
		}
	}
	o.save(fmt.Sprintf("shipped_%s.txt", strings.ReplaceAll(simOnly(), "/", "_")))
}

// simOnly BSIM_ONLY 的值（拿来给结果档命名），没设写 all。
func simOnly() string {
	if s := os.Getenv("BSIM_ONLY"); s != "" {
		return s
	}
	return "all"
}

// TestBountySimScanWeekly：在 BSIM_KS（逗号分隔，没设就用「正式表每周 k」的 0.88～1.12 倍）里逐个 k 打练满满编。
// 陪打队友的宠物成长是随机的，同一个队伍打 1000 场的胜率会比换一批队伍差十几个百分点，所以每个 k 用 8 支重新抽过的队伍各打 BSIM_N/8 场再合计。
// BSIM_DAILY=1 时取每日 k 当基准。
func TestBountySimScanWeekly(t *testing.T) {
	w := simSetup(t)
	n := simN()
	o := &simOutput{t: t}
	const teams = 8
	for _, row := range simEntryTable {
		if !simShouldRun(eraVer(row.Era)) {
			continue
		}
		var heroes []*simHero
		for i := 0; i < teams; i++ {
			mF, _ := w.simMaxedAt(row.Era, 4)
			heroes = append(heroes, w.simBuildHero(t, mF))
		}
		base := bountyKFor(row.Era, os.Getenv("BSIM_DAILY") == "")
		ks := simKs()
		if os.Getenv("BSIM_KS") == "" {
			ks = nil
			for _, m := range []float64{0.88, 0.92, 0.96, 1.0, 1.04, 1.08, 1.12} {
				ks = append(ks, base*m)
			}
		}
		for _, k := range ks {
			var tot simResult
			for _, h := range heroes {
				r := w.simRun(h, simOptionBase(row.Era, k), max(1, n/teams))
				tot.N += r.N
				tot.Wins += r.Wins
				tot.Turns += r.Turns
				tot.HPLeft += r.HPLeft
				tot.Timeouts += r.Timeouts
			}
			o.line("era=%d %s k=%.2f → %s", row.Era, eraVer(row.Era), k, tot.String())
		}
	}
	o.save(fmt.Sprintf("scan_%s.txt", simOnly()))
}
