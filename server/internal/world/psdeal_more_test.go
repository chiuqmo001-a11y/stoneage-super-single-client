package world

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"sa/server/internal/proto"
)

// 总测试走不到（要特定宠物、技能栏满、要有家族）的几项要确认的操作，在这里逐一走：
// 预览写对了什么、取消回上一层不扣、确定扣的和得到的与预览一样。

// 2D 人龙觉醒：主祭、副祭、MM 各有好几只符合时依序让玩家挑；出战宠不在候选里。
func TestPSDealAwaken2DPicks(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "aw2d", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p)
		rc := tableA2DRecipes[0] // 利则诺顿（模板 91）
		dragon := func(trans int, alloc [4]int) *Pet {
			pt := w.createAuthenticPet(54, p.char.ID, false)
			pt.Alloc, pt.Trans = alloc, trans
			for pt.Level < 125 {
				pt.Level++
				w.petLevelUp(pt)
			}
			return pt
		}
		mm := &Pet{TempNo: transPetRebel, Name: "玛蕾菲雅", Level: 1, GetLevel: 1, Rank: 1, Alloc: [4]int{26, 26, 26, 26},
			Vital: 520, Str: 520, Tgh: 520, Dex: 520, Born: &[4]int{520, 520, 520, 520}}
		for mm.Level < 79 {
			w.petLevelUp(mm)
			mm.Level++
		}
		hi1, hi2, sub := dragon(1, [4]int{32, 44, 26, 22}), dragon(1, [4]int{32, 44, 26, 22}), dragon(0, [4]int{29, 39, 23, 19})
		battle := dragon(1, [4]int{32, 44, 26, 22})
		p.pets.Pets = [PetSlots]*Pet{battle, hi1, hi2, sub, mm}
		p.pets.Battle = 0
		if w.petGrowthSum(hi1) < tableA2DMainGrow || w.petGrowthSum(sub) < tableA2DSubGrow || w.petGrowthSum(mm) < tableA2DMMGrow {
			t.Skipf("测试宠成长不够：%.2f %.2f %.2f", w.petGrowthSum(hi1), w.petGrowthSum(sub), w.petGrowthSum(mm))
		}
		v0, g0 := w.getVouchers(p), p.char.Gold
		w.psExchange2DDragonV2(p, rc)
		if p.window == nil || p.window.seq != psSeqDealPick || strings.Contains(p.window.text, "#1 ") || !strings.Contains(p.window.text, "#2 ") || !strings.Contains(p.window.text, "#3 ") {
			t.Fatalf("主祭有 #2、#3 两只（#1 出战不算）应先让玩家挑：%+v", p.window)
		}
		psTestPick(t, w, p, 2) // 主祭 #3
		if p.window == nil || p.window.seq != psSeqDealPick || strings.Contains(p.window.text, "#3 ") {
			t.Fatalf("副祭候选不能再含已挑的主祭 #3：%+v", p.window)
		}
		psTestPick(t, w, p, 1) // 副祭 #2
		pv := psTestPreview(p)
		for _, want := range []string{"交出：#3", "交出：#2", "交出：#5", "点券1000", fmt.Sprintf("手续费：石币%d", psFeeGold(tableA2DCostV, 0)), "合计：", "2D利则诺顿", "随机", "无法撤回"} {
			if !strings.Contains(pv, want) {
				t.Errorf("2D 觉醒预览缺「%s」：%q", want, pv)
			}
		}
		psTestAnswer(t, w, p, BtnNo)
		if w.getVouchers(p) != v0 || p.pets.Pets[2] != hi2 || p.pets.Pets[1] != hi1 || p.pets.Pets[4] != mm {
			t.Fatal("预览按取消什么都不该扣")
		}
		w.psExchange2DDragonV2(p, rc)
		psTestPick(t, w, p, 2)
		psTestPick(t, w, p, 1)
		psTestAnswer(t, w, p, BtnYes)
		if w.getVouchers(p) != v0-tableA2DCostV || p.char.Gold != g0-psFeeGold(tableA2DCostV, 0) {
			t.Fatalf("确定后应扣 1000 券 + 手续费：券 %d→%d 石 %d→%d", v0, w.getVouchers(p), g0, p.char.Gold)
		}
		for _, gone := range []*Pet{hi1, hi2, mm} {
			for _, pt := range p.pets.Pets {
				if pt == gone {
					t.Fatal("挑的三只祭品都应交出")
				}
			}
		}
		if p.pets.Pets[0] != battle || p.pets.Pets[3] != sub {
			t.Fatal("出战宠与没挑的副祭不能被交出")
		}
	})
}

// 技能栏满：先选要换掉哪一格 → 预览写出「第 N 格 旧技能 换成 新技能」与价钱 → 取消回到格位选单 → 再选、确定才换。
func TestPSDealSkillReplace(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "skillrep", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		psRichSetup(t, w, p)
		p.pets.Pets[0] = w.createAuthenticPet(353, p.char.ID, false) // 帖拉所伊朵：只有它能学 T 技
		pt := p.pets.Pets[0]
		limit := max(1, min(len(pt.Skills), pt.Slot))
		for i := 0; i < limit; i++ {
			pt.Skills[i] = 2 // 防御
		}
		pt.Skills[0] = 1
		g0, e0 := p.char.Gold, w.getEssence(p)
		p.menuPage = 0
		// 常规宠技大全已删（改在渔村宠物店学）：用限定 T 技走同一条换格流程。出战宠换成帖拉所伊朵 → T不防守战法2 50 精
		k := slices.IndexFunc(psTrainSkills(pt), func(o essenceSkillOffer) bool { return o.SkillID == 151 }) // 表里只列这只能学的
		p.psTrainPet = 0
		w.handleEssenceSkillLearn(p, nil, 0, k+2) // 第二层第 1 行是回炉，其后才是限定技
		if p.window == nil || p.window.seq != psSeqSkillSlot {
			t.Fatalf("技能栏满应先选要换掉哪一格：%+v", p.window)
		}
		picker := *p.window
		p.psLastWin = &picker // NpcWindowReply 会记下这一层（这里直接叫处理函数）
		w.handleSkillOverwritePick(p, 2)
		pv := psTestPreview(p)
		if !strings.Contains(pv, "第2格") || !strings.Contains(pv, "换成【T不防守战法2】") || !strings.Contains(pv, "精华50") {
			t.Fatalf("换技能预览应写出换哪一格、换成什么、多少钱：%q", pv)
		}
		psTestAnswer(t, w, p, BtnNo)
		if p.window == nil || p.window.seq != psSeqSkillSlot || p.char.Gold != g0 || w.getEssence(p) != e0 || pt.Skills[1] != 2 {
			t.Fatalf("取消应回到格位选单、不扣钱不换技能：%+v", p.window)
		}
		w.handleSkillOverwritePick(p, 2)
		psTestAnswer(t, w, p, BtnYes)
		if pt.Skills[1] != 151 || w.getEssence(p) != e0-psSpecialSkillCost || p.char.Gold != g0-psFeeGold(0, psSpecialSkillCost) || p.pendingSk != nil {
			t.Fatalf("确定后第 2 格应换成 T不防守战法2、扣 50 精 + 手续费：skills=%v 石 %d→%d", pt.Skills, g0, p.char.Gold)
		}
	})
}

// 预览超过一页（8 行）：分页、每页都带标题；只有最后一页有「确定」，前面的页按「下一页」「上一页」翻，按「取消」回上一层；
// 超过 40 半角字的行自己折好，不会被窗口截掉。
func TestPSDealPaging(t *testing.T) {
	w, db, _ := setup(t)
	w.PrivateServer = true
	c, _ := enterPlayer(t, w, db, "paging", 100000, 140)
	id := int(c.ID)
	w.Do(func() {
		p := w.players[id]
		done := 0
		var notes []string
		for i := 1; i <= 10; i++ {
			notes = append(notes, fmt.Sprintf("说明第%d行", i))
		}
		notes = append(notes, strings.Repeat("长", 25)) // 50 个半角字：要折成两行
		back := &npcWindow{npc: 0, seq: 12345, kind: "select", buttons: BtnCancel, text: "1\n上一层\n＞ 某项"}
		p.psLastWin = back
		w.psOffer(p, func([]int) psDealPlan {
			return psDealPlan{Deal: &psDeal{Key: "paging", Title: "【测试】分页", Pay: psCost{Gold: 10}, Notes: notes, Exec: func() { done++ }}}
		})
		pages := p.psPending.pages
		if len(pages) != 2 {
			t.Fatalf("15 行应分成 2 页：%q", pages)
		}
		for _, pg := range pages {
			lines := strings.Split(pg, "\n")
			if lines[0] != "【测试】分页" || len(lines) > psDealPageLines {
				t.Errorf("每页第一行是标题、最多 8 行：%q", pg)
			}
			for _, ln := range lines {
				if gbkLen(ln) > psDealLineBytes {
					t.Errorf("一行超过 40 半角字：%q", ln)
				}
			}
		}
		if b := p.window.buttons; b&BtnYes != 0 || b&BtnNext == 0 || b&BtnNo == 0 {
			t.Fatalf("第一页只有下一页、取消，没有确定：%b", b)
		}
		win := p.window
		p.window = nil
		w.psDealReply(p, win, BtnYes, "") // 第一页没有「确定」：按了不算
		if done != 0 || p.window != win {
			t.Fatal("第一页按确定不该成交")
		}
		p.window = nil
		w.psDealReply(p, win, BtnNext, "")
		if b := p.window.buttons; b&BtnYes == 0 || b&BtnPrev == 0 || p.window.text != pages[1] {
			t.Fatalf("最后一页要有确定与上一页：%b %q", b, p.window.text)
		}
		win = p.window
		p.window = nil
		w.psDealReply(p, win, BtnPrev, "")
		if p.window.text != pages[0] {
			t.Fatal("上一页应回第一页")
		}
		win = p.window
		p.window = nil
		w.psDealReply(p, win, BtnNo, "")
		if done != 0 || p.window == nil || p.window.seq != back.seq || p.psPending != nil {
			t.Fatalf("取消应回上一层、不成交：%+v", p.window)
		}
		w.psOffer(p, func([]int) psDealPlan {
			return psDealPlan{Deal: &psDeal{Key: "paging", Title: "【测试】分页", Pay: psCost{Gold: 10}, Notes: notes, Exec: func() { done++ }}}
		})
		psTestAnswer(t, w, p, BtnYes)
		if done != 1 {
			t.Fatal("翻到最后一页按确定应成交一次")
		}
	})
}

// 家族银行捐款：捐出去就领不回来，先预览；取消回到家族银行窗口不扣；确定后共同帐户加上。
func TestPSDealFamilyDonate(t *testing.T) {
	w, db, g := setup(t)
	w.PrivateServer = true
	id, cl := foundFamily(t, w, db, g, "捐款家族", "捐款族长")
	w.Do(func() { w.players[id].char.Gold = 50000; w.openPortableStorageMain(w.players[id]) })
	cl.take()
	w.NpcWindowReply(id, 0, psSeqStorageMain, 0, "fmbank")
	if m, ok := find[*proto.NpcWindow](cl.take()); !ok || m.Kind != "psbank" {
		t.Fatalf("应打开家族银行：%+v", m)
	}
	fmGold := func() int {
		n := 0
		w.Do(func() {
			defer w.famLock()()
			if fm, _, _ := w.fmOf(w.players[id]); fm != nil {
				n = fm.Gold
			}
		})
		return n
	}
	f0 := fmGold()
	w.NpcWindowReply(id, 0, psSeqStorageFamilyBank, 0, "T|1000")
	m, _ := find[*proto.NpcWindow](cl.take())
	if m == nil || m.Seq != psSeqConfirmDeal || !strings.Contains(m.Text, "石币1000") || !strings.Contains(m.Text, "不能领回") {
		t.Fatalf("捐款应先预览：%+v", m)
	}
	w.NpcWindowReply(id, 0, psSeqConfirmDeal, BtnNo, "")
	if back, _ := find[*proto.NpcWindow](cl.take()); back == nil || back.Kind != "psbank" {
		t.Fatalf("取消应回到家族银行窗口：%+v", back)
	}
	w.Do(func() {
		if w.players[id].char.Gold != 50000 {
			t.Error("取消不该扣钱")
		}
	})
	w.NpcWindowReply(id, 0, psSeqStorageFamilyBank, 0, "T|1000")
	cl.take()
	w.NpcWindowReply(id, 0, psSeqConfirmDeal, BtnYes, "")
	w.Do(func() {
		if w.players[id].char.Gold != 49000 {
			t.Errorf("确定后应扣 1000 石，剩 %d", w.players[id].char.Gold)
		}
	})
	if f := fmGold(); f != f0+1000 {
		t.Errorf("家族共同帐户应 +1000：%d→%d", f0, f)
	}
}
