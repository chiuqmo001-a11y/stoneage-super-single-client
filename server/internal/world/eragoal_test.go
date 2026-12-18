package world

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"sa/server/internal/data"
	"sa/server/internal/proto"
	"sa/server/internal/store"
)

// 纪元合并（用户 2026-11-27）：完成 2.5 精灵王任务（ENDEV=72）只是具备晋级资格，不自动晋级；
// 要到版本纪元导师对话（startEraBossChallenge）才晋级，而且直接进 3.0-4.0（Era40），点券是原本两次的合计，只发一次。
func TestEraAdvanceByGoalQuest(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, cl := enterPlayer(t, w, db, "era_goal", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era25)
		cl.take()
		// 没做精灵王：找导师只会说还差什么
		w.startEraBossChallenge(p)
		if p.fight != nil || w.getEra(p) != Era25 {
			t.Fatal("2.5 没做精灵王任务不该开 Boss 战，也不该晋级")
		}
		if txt := chatTexts(cl); !strings.Contains(txt, "还差") || !strings.Contains(txt, "精灵王任务") {
			t.Fatalf("没资格时导师要说还差精灵王任务：%s", txt)
		}
		// 完成精灵王：不自动晋级，但提示去找导师（只提示一次）
		p.setEventDone(72)
		w.sendQuests(p)
		w.sendQuests(p)
		if got := w.getEra(p); got != Era25 {
			t.Fatalf("完成精灵王任务不该自动晋级，得到 %d", got)
		}
		txt := chatTexts(cl)
		if strings.Count(txt, "【纪元晋级资格】") != 1 || !strings.Contains(txt, "版本纪元导师") {
			t.Fatalf("具备资格时要提示一次去找版本纪元导师：%s", txt)
		}
		if g := w.stageGuide(31, p); !strings.Contains(g, "版本纪元导师") {
			t.Fatalf("精灵王任务完成、还没晋级时，任务日志指引要叫玩家去找导师：%q", g)
		}
		if !strings.Contains(w.eraAdvanceHint(p), "版本纪元导师") {
			t.Fatalf("门禁提示要说去找导师：%s", w.eraAdvanceHint(p))
		}
		// 找导师：直接进 3.0-4.0，发合并奖励
		v0 := w.getVouchers(p)
		w.startEraBossChallenge(p)
		if got := w.getEra(p); got != Era40 {
			t.Fatalf("找导师后应直接进 3.0-4.0（Era40），得到 %d", got)
		}
		if got := w.getVouchers(p) - v0; got != eraMergedRewardV || eraMergedRewardV != 100 {
			t.Fatalf("晋级奖励应是原本两次点券的合计（压缩 10 倍后 100），得到 %d", got)
		}
		txt = chatTexts(cl)
		if !strings.Contains(txt, "3.0-4.0") || strings.Count(txt, "【当前纪元:") != 1 {
			t.Fatalf("晋级要发 3.0-4.0 横幅（一次）：%s", txt)
		}
		// 奖励只发一次：再找导师、再送任务日志都不会再晋级或再发点券
		v1 := w.getVouchers(p)
		if w.eraGoalAdvance(p) || w.eraGoalReady(p) {
			t.Fatal("晋级后不该再有 2.5 的晋级资格")
		}
		w.sendQuests(p)
		w.startEraBossChallenge(p) // 3.0-4.0 照旧打 Boss：140 级 0 转不够格，只会提示
		if p.fight != nil || w.getEra(p) != Era40 || w.getVouchers(p) != v1 {
			t.Fatalf("奖励只发一次、不会继续跳：era=%d 点券差 %d", w.getEra(p), w.getVouchers(p)-v1)
		}
		// 转生清掉 ENDEV 也不会倒退
		p.clearEvent(72)
		w.sendQuests(p)
		if w.getEra(p) != Era40 {
			t.Fatal("纪元存在 KV，不会因为旗标被清而倒退")
		}
	})
}

// 2.5 打完精灵王、找导师晋级后，3.0 与 4.0 的地图、NPC、任务行商与任务都一起开。
func TestEraMergedUnlocks30And40(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "era_merge", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era25)
		for _, fl := range []int{7000, 7200, 7300, 7400, 60300} {
			if _, locked := w.eraLocked(p, fl); !locked {
				t.Fatalf("2.5 不该进得了 %d", fl)
			}
		}
		p.setEventDone(72)
		w.startEraBossChallenge(p)
		if w.getEra(p) != Era40 {
			t.Fatalf("应晋级到 Era40，得到 %d", w.getEra(p))
		}
		// 地图：3.0 的伊甸园 / 水城，4.0 的火城 / 风城 / 火山洞窟、斯洛克洞窟都开；5.0 泪之海还锁
		for _, fl := range []int{7000, 7100, 7200, 60034, 704, 7300, 7400, 60300, 60057, 7133} {
			if _, locked := w.eraLocked(p, fl); locked {
				t.Errorf("3.0-4.0 应进得了 %d", fl)
			}
		}
		if _, locked := w.eraLocked(p, 817); !locked {
			t.Error("5.0 泪之海还不该开")
		}
		// 3.0、4.0 任务行商都有货
		for _, m := range psQuestMerchants {
			if m.Ver == "3.0" || m.Ver == "4.0" {
				if w.getEra(p) < m.MinEra || len(m.Offers) == 0 {
					t.Errorf("%s 在 3.0-4.0 应开卖", m.Name)
				}
			}
		}
		// 4.0 的 NPC（eden3）看得到
		for _, src := range []string{"eden3/offer/druve.create", "add80/eden3/lumberjack/x.create", "add80/eden2/fight40.create"} {
			if npcRequiredEra(&data.NPC{Source: src}) > w.getEra(p) {
				t.Errorf("%s 在 3.0-4.0 应看得到", src)
			}
		}
		// 任务总览：3.0、4.0 的任务都不锁，5.0 以后锁
		cat := w.questCatalog(p, w.questLog(p), nil)
		seen := map[int]string{}
		for _, q := range cat {
			seen[q.ID] = q.State
		}
		for _, qid := range []int{32, 34, 39, 40, 42, 46} {
			if strings.HasPrefix(seen[qid], "[锁") {
				t.Errorf("任务 %d 在 3.0-4.0 不该锁：%s", qid, seen[qid])
			}
		}
		if !strings.HasPrefix(seen[47], "[锁·需5.0]") || !strings.HasPrefix(seen[51], "[锁·需6.0]") || !strings.HasPrefix(seen[58], "[锁·需7.0]") {
			t.Errorf("5.0 以后的任务要锁：47=%s 51=%s 58=%s", seen[47], seen[51], seen[58])
		}
		// 纪元显示名
		if eraShortLabel(w.getEra(p)) != "3.0-4.0 伊甸·九大家族" || getEraDef(Era30) != getEraDef(Era40) {
			t.Errorf("合并纪元的显示名不对：%s", eraShortLabel(w.getEra(p)))
		}
	})
}

// 2.5 角色在 3.0-4.0 解锁前看任务总览：3.0、4.0 的任务都锁着，具备资格时提示去找导师。
func TestEraLockedCatalogHint(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "era_cat", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era25)
		find := func(qid int) proto.QuestEntry {
			for _, q := range w.questCatalog(p, w.questLog(p), nil) {
				if q.ID == qid {
					return q
				}
			}
			t.Fatalf("任务总览没有 %d", qid)
			return proto.QuestEntry{}
		}
		for qid, lbl := range map[int]string{32: "[锁·需3.0]", 39: "[锁·需3.0]", 40: "[锁·需4.0]", 46: "[锁·需4.0]"} {
			if q := find(qid); q.State != lbl {
				t.Errorf("2.5 时任务 %d 应是 %s，得到 %s", qid, lbl, q.State)
			}
		}
		if q := find(40); strings.Contains(q.Hint, "版本纪元导师") && strings.Contains(q.Hint, "具备晋级资格") {
			t.Errorf("还没做精灵王不该说已具备资格：%s", q.Hint)
		}
		p.setEventDone(72)
		if q := find(40); !strings.Contains(q.Hint, "具备晋级资格") || !strings.Contains(q.Hint, "版本纪元导师") {
			t.Errorf("具备资格时锁着的任务要提示去找导师：%s", q.Hint)
		}
	})
}

// 神秘老人（ENDEV=84）只是普通 3.0 任务，不影响纪元。
func TestElderNotEraGate(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "era_elder", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era25)
		p.setEventDone(84)
		w.sendQuests(p)
		w.startEraBossChallenge(p)
		if w.getEra(p) != Era25 || w.eraGoalReady(p) {
			t.Fatalf("只做完神秘老人不该晋级或具备资格：era=%d", w.getEra(p))
		}
		w.setEra(p, Era40)
		v := w.getVouchers(p)
		w.sendQuests(p)
		if w.getEra(p) != Era40 || w.eraGoalReady(p) || w.getVouchers(p) != v {
			t.Fatal("3.0-4.0 做完神秘老人不该再晋级或发点券")
		}
		for _, d := range eraDefs {
			if d.GoalEv == 84 || strings.Contains(d.GoalName+d.UnlockNote, "神秘老人") {
				t.Fatalf("纪元表里不该再有神秘老人当门槛：%+v", d)
			}
		}
	})
}

// 旧档：纪元停在 3.0（ps_era=2）的角色，上线时升到 3.0-4.0，补发差额 60 点券（压缩 10 倍后；之前已领 2.5→3.0 的 40），只补一次。
// 旧档点券 500 先折算成 50（点券压缩 10 倍，只折算一次），再补 60 = 110。
func TestLegacyEra30Migrates(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	ctx := t.Context()
	acc, err := db.CreateAccount(ctx, "legacy30_acc", "pw123456", "")
	if err != nil {
		t.Fatal(err)
	}
	ch, err := db.CreateCharacter(ctx, store.Character{
		AccountID: acc.ID, Name: "legacy30", Sprite: 100000, Face: 30000,
		Level: 100, Vital: 10, Str: 10, Tgh: 5, Dex: 5,
		Floor: 2000, X: 70, Y: 92, Hometown: 1, HP: -1, MP: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	id := int(ch.ID)
	_ = db.PutKV(ctx, fmt.Sprintf("ps_era:%d", id), strconv.Itoa(Era30))
	_ = db.PutKV(ctx, fmt.Sprintf("ps_voucher:%d", id), "500")
	_ = db.PutKV(ctx, fmt.Sprintf("ps_born_kit:%d", id), "1") // 旧档：新手礼包早就领过
	cl := &fakeClient{}
	w.Enter(ch, cl)
	w.Do(func() {
		p := w.players[id]
		if got := w.getEra(p); got != Era40 {
			t.Fatalf("旧档 3.0 上线应升到 3.0-4.0，得到 %d", got)
		}
		if got := w.getVouchers(p); got != 50+eraLegacy30Topup || eraLegacy30Topup != 60 {
			t.Fatalf("旧档点券 500 先折成 50、再补 60 差额 = 110，点券 %d", got)
		}
	})
	if v, _ := db.GetKV(ctx, fmt.Sprintf("ps_era:%d", id)); v != strconv.Itoa(Era40) {
		t.Fatalf("纪元要写回 3，得到 %q", v)
	}
	if txt := chatTexts(cl); !strings.Contains(txt, "【纪元开放】") || !strings.Contains(txt, "3.0-4.0") {
		t.Fatalf("上线要说明纪元合并：%s", txt)
	}
	// 再上线不会再补
	w.Leave(id, cl)
	ch2, _ := db.GetCharacter(ctx, acc.ID, ch.ID)
	cl2 := &fakeClient{}
	w.Enter(ch2, cl2)
	w.Do(func() {
		if got := w.getVouchers(w.players[id]); got != 50+eraLegacy30Topup {
			t.Fatalf("差额只补一次、也不再折算，点券 %d（应为 110）", got)
		}
	})
	if strings.Contains(chatTexts(cl2), "【纪元开放】") {
		t.Fatal("第二次上线不该再说纪元合并")
	}
	// GM /setera 2 也当 3.0-4.0
	w.Do(func() {
		p := w.players[id]
		w.setEra(p, Era30)
		if w.getEra(p) != Era40 {
			t.Fatal("setEra(2) 要当 3.0-4.0")
		}
	})
}

// questEraInfo：任务总览的版本标签照官方（17173 任务攻略总表的版本分组），锁照合并后的纪元。
func TestQuestEraInfoOfficial(t *testing.T) {
	want := map[int]struct {
		era int
		ver string
	}{
		1: {Era25, "1.82"}, 4: {Era25, "1.82"}, 22: {Era25, "1.82"}, 25: {Era25, "1.82"}, 28: {Era25, "1.82"},
		29: {Era25, "2.0"}, 30: {Era25, "2.0"},
		31: {Era25, "2.5"},
		32: {Era40, "3.0"}, 34: {Era40, "3.0"}, 35: {Era40, "3.0"}, 38: {Era40, "3.0"}, 39: {Era40, "3.0"},
		40: {Era40, "4.0"}, 41: {Era40, "4.0"}, 42: {Era40, "4.0"}, 43: {Era40, "4.0"}, 44: {Era40, "4.0"}, 45: {Era40, "4.0"}, 46: {Era40, "4.0"},
		47: {Era50, "5.0"}, 48: {Era50, "5.0"},
		49: {Era60, "6.0"}, 50: {Era60, "6.0"}, 51: {Era60, "6.0"}, 52: {Era60, "6.0"}, 53: {Era60, "6.0"}, 54: {Era60, "6.0"}, 55: {Era60, "6.0"}, 56: {Era60, "6.0"},
		57: {Era70, "7.0"}, 58: {Era70, "7.0"}, 59: {Era70, "7.0"},
		60: {Era70, "7.5"}, 61: {Era70, "7.5"}, 62: {Era70, "7.5"},
		63: {Era80, "8.0"}, 64: {Era80, "8.0"}, 69: {Era80, "8.0"}, 75: {Era80, "8.0"},
		77: {Era40, "4.0"}, // 讦谯龙任务（官方 4.0 蜥蜴任务，jobdaily_h5 补的编号）
	}
	for qid, wnt := range want {
		era, ver := questEraInfo(qid)
		if era != wnt.era || ver != wnt.ver {
			t.Errorf("任务 %d 应是 %s（纪元 %d），得到 %s（%d）", qid, wnt.ver, wnt.era, ver, era)
		}
	}
}
