package world

import (
	"strings"
	"testing"
)

// 版本门禁的提示按这一代怎么晋级说：2.5 是「完成本代终章任务（精灵王）再找版本纪元导师」，3.0-4.0 以后是「击败终章 Boss」；被挡下时人不动。
func TestEraBlockedHint(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := enterPlayer(t, w, db, "era_gate", 100000, 140)
	id := int(c.ID)
	cases := []struct {
		era, floor int
		want, not  string
	}{
		{Era25, 7000, "完成本代终章任务「精灵王任务", "Boss"},
		{Era25, 7300, "版本纪元导师", "神秘老人"},
		{Era40, 7500, "击败当前版本终章 Boss", "终章任务"},
	}
	for _, tc := range cases {
		var before, after int
		w.Do(func() {
			p := w.players[id]
			w.setEra(p, tc.era)
			cl.take()
			before = p.floor
			w.warpTo(p, tc.floor, 10, 10)
			after = p.floor
		})
		if after != before {
			t.Errorf("纪元 %d 不应进得了 %d", tc.era, tc.floor)
		}
		txt := chatTexts(cl)
		if !strings.Contains(txt, "【版本门禁】") || !strings.Contains(txt, tc.want) || strings.Contains(txt, tc.not) {
			t.Errorf("纪元 %d 进 %d 的提示应含「%s」、不含「%s」：%s", tc.era, tc.floor, tc.want, tc.not, txt)
		}
	}
	// 分身与非单机不挡
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era25)
		w.PrivateServer = false
		if _, locked := w.eraLocked(p, 7000); locked {
			t.Error("非单机版不应有版本门禁")
		}
		w.PrivateServer = true
		p.isClone = true
		if _, locked := w.eraLocked(p, 7000); locked {
			t.Error("分身不应被版本门禁挡")
		}
		p.isClone = false
	})
}

// 2026-11-28 第二轮：7.0 三个职业公会（8216-8221）的门槛收紧成 7.0；7600、流冰回廊 78-99、魔域 61000 起的旧账归位；
// 同一段 8100..8999 里的其余楼层（魔法之城等）与别的段一点没被带歪。
func TestEraTightenedFloors(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	cases := []struct {
		lo, hi, era int
		what        string
	}{
		{8216, 8221, Era70, "7.0 职业公会与试练洞窟"},
		{7600, 7600, Era50, "无息之境（通往瑞尔亚斯庄园，只有从 8112 走进去）"},
		{7500, 7538, Era50, "瑞尔亚斯之都与庄园"},
		{78, 99, Era60, "流冰回廊"},
		{61000, 61999, Era80, "魔域"},
		// 没被带歪的
		{8030, 8038, Era40, "弗烈顿庄园（4.0 九大庄园之一，用户 2026-11-28 定改回 3.0-4.0）"},
		{8000, 8029, Era50, "史东尔、沙己夫洞窟等"},
		{8039, 8099, Era50, "8000..8099 段里弗烈顿庄园之后的"},
		{8100, 8101, Era60, "沉船：只出 6.0 的沙列克、史比特、罗特克拉（用户 2026-12-01：4.0 以上的拿掉）"},
		{8102, 8215, Era40, "8100..8999 段里 8216 之前的（深海通道、英雄战场、…）"},
		{8222, 8999, Era40, "8100..8999 段里 8221 之后的（魔法之城、…）"},
		{60085, 60085, Era60, "失落高难通道"},
		{17003, 17003, Era80, "魔法牌场地"},
		{817, 817, Era50, "泪之海海底"},
	}
	for _, c := range cases {
		for fl := c.lo; fl <= c.hi; fl++ {
			if got := floorRequiredEra(fl); got != c.era {
				t.Errorf("%s：楼层 %d 的门槛应是纪元 %d，实际 %d", c.what, fl, c.era, got)
			}
		}
	}

	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := enterPlayer(t, w, db, "era_guild", 100000, 140)
	id := int(c.ID)
	for _, tc := range []struct {
		era      int
		floor    int
		x, y     int
		wantIn   bool
		wantWord string
	}{
		{Era25, 8216, 3, 23, false, "版本门禁"},
		{Era40, 8216, 3, 23, false, "版本门禁"}, // 3.0-4.0 进不去（以前能进）
		{Era60, 8217, 16, 34, false, "版本门禁"},
		{Era70, 8216, 3, 23, true, ""},
		{Era70, 8218, 17, 34, true, ""},
		{Era80, 8217, 16, 34, true, ""},
		{EraCleared, 8216, 3, 23, true, ""},
		// 弗烈顿庄园（8030，从 705 的门进来落在 63,35）：2.5 进不去，3.0-4.0 进得去（以前被当成 5.0 挡在门外）
		{Era25, 8030, 63, 35, false, "版本门禁"},
		{Era40, 8030, 63, 35, true, ""},
		{Era50, 8031, 10, 17, true, ""},
	} {
		var before, after int
		w.Do(func() {
			p := w.players[id]
			w.setEra(p, tc.era)
			cl.take()
			w.warpTo(p, 100, 600, 600)
			before = p.floor
			w.warpTo(p, tc.floor, tc.x, tc.y)
			after = p.floor
		})
		in := after == tc.floor
		if in != tc.wantIn {
			t.Errorf("纪元 %d 去 %d：进得去=%v，应是 %v（先在 %d）", tc.era, tc.floor, in, tc.wantIn, before)
		}
		if txt := chatTexts(cl); !tc.wantIn && !strings.Contains(txt, tc.wantWord) {
			t.Errorf("纪元 %d 被挡在 %d 外时应有「%s」提示：%s", tc.era, tc.floor, tc.wantWord, txt)
		}
	}
}

// 完成本代终章任务不自动晋级、不发横幅；找导师晋级时纪元横幅只发一次（setEra 已经发了，eraGoalAdvance 不再补一次）。
func TestEraAdvanceBannerOnce(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := enterPlayer(t, w, db, "era_banner", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era25)
		cl.take()
		p.setEventDone(72)
		w.sendQuests(p)
	})
	if n := strings.Count(chatTexts(cl), "【当前纪元:"); n != 0 {
		t.Fatalf("完成精灵王只是具备资格，不该晋级发横幅：%d 次", n)
	}
	w.Do(func() { w.startEraBossChallenge(w.players[id]) })
	n := strings.Count(chatTexts(cl), "【当前纪元:")
	if n != 1 {
		t.Fatalf("晋级一次只该发 1 次纪元横幅，发了 %d 次", n)
	}
}
