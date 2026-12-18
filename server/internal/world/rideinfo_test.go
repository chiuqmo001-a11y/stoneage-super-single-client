package world

import (
	"strings"
	"testing"

	"sa/server/internal/proto"
)

// rideRowOf 按宠物名找资质表的一行。
func rideRowOf(t *testing.T, rows []rideInfoRow, name string) rideInfoRow {
	t.Helper()
	for _, r := range rows {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("资质表里没有 %q：%+v", name, rows)
	return rideInfoRow{}
}

// 骑宠资质一览：判定与 PetRide 同一套（mountSprite），不改任何骑乘规则。
// 形象 100000（PlayerColor 第 1 色 = 红虎、雷龙配布林帖斯）：出生自带的红虎、布林帖斯可骑，别的色系老虎与别人的雷龙骑不了、不列；
// 要证书的左迪洛斯还没交本体是未取得，后面纪元的机暴、斑尼迪克、罗多克雷、史卡鲁、四圣兽是未开放；取得证书、推进纪元后各自变成可骑 / 未取得。
func TestRideOverview(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, g := setup(t)
	c, cl := petOwner(t, w, db, "ride_overview", 20, 100) // 形象 100000（先进场再开单机开关：免得出生礼包给一只自动骑上的老虎）
	w.PrivateServer = true
	id := int(c.ID)
	tiger := petByTemp(t, g, 193) // 红虎（格鲁西斯 100329）
	slot := givePet(t, w, id, tiger, 1)
	w.Do(func() { w.players[id].pets.Pets[slot].VariableAI = 100 * 100 })

	var rows []rideInfoRow
	w.Do(func() { rows = w.rideOverview(w.players[id]) })
	want := map[string]string{
		"格鲁西斯": rideStateOK, // 别的色系的老虎、别人的雷龙：骑不了，不列
		"布林帖斯": rideStateOK,
		"左迪洛斯": rideStateNeed, "巴朵兰恩": rideStateNeed, // 2.5：开放了，没交过本体
		"帖拉所伊朵": rideStateLocked, "斑尼迪克": rideStateLocked, "罗多克雷": rideStateLocked, "史卡鲁": rideStateLocked, // 后面的纪元
		"佩露夏": rideStateLocked, "凯恩": rideStateLocked, "菲奇亚": rideStateLocked, "美拉": rideStateLocked,
		// 4.0 九大家族七种（2026-11-27 补进骑乘证，hall）：骑宠资质窗口照骑乘证表自动列出
		"玛恩摩洛斯": rideStateLocked, "朵拉比斯": rideStateLocked, "拉奇鲁哥": rideStateLocked, "扬奇洛斯": rideStateLocked,
		"卡达鲁卡斯": rideStateLocked, "卡卡金宝": rideStateLocked, "格尔格": rideStateLocked,
	}
	for name, st := range want {
		if got := rideRowOf(t, rows, name).State; got != st {
			t.Errorf("%s：想要 %s，实际 %s", name, st, got)
		}
	}
	if len(rows) != len(want) {
		t.Errorf("一共应有 %d 种，实际 %d", len(want), len(rows))
	}
	if r := rideRowOf(t, rows, "格鲁西斯"); r.Held != rideHeldHave || r.Group != rideGroupBorn {
		t.Errorf("宠物栏里有红虎应标「有」：%+v", r)
	}
	for _, r := range rows {
		if r.Name == "贝鲁卡" || r.Name == "布洛多斯" {
			t.Errorf("别的色系的老虎 / 别人的雷龙不应列出：%+v", r)
		}
	}
	if r := rideRowOf(t, rows, "罗多克雷"); !strings.Contains(r.Note, "8.0") || r.Group != "8.0" {
		t.Errorf("未开放要写需要哪个纪元：%+v", r)
	}
	if r := rideRowOf(t, rows, "左迪洛斯"); !strings.Contains(r.Note, "1转Lv140") {
		t.Errorf("未取得要写怎么取得：%+v", r)
	}

	// 骑上红虎：持有改成骑乘中；判定要和 PetRide 一致（真的骑得上）
	w.PetRide(id, slot)
	cl.take()
	w.Do(func() {
		e := w.players[id]
		if e.pets.Ride != slot {
			t.Errorf("红虎应骑得上")
		}
		rows = w.rideOverview(e)
	})
	if r := rideRowOf(t, rows, "格鲁西斯"); r.Held != rideHeldRide {
		t.Errorf("正在骑的应标骑乘中：%+v", r)
	}

	// 取得左迪洛斯证书（位元 8）、推进到 3.0-4.0：左迪洛斯可骑、机暴变成未取得（机暴要五转）、斑尼迪克等 8.0 的仍未开放
	w.Do(func() {
		e := w.players[id]
		e.pets.Licence[0] |= 1 << 8
		w.setEra(e, Era40)
		rows = w.rideOverview(e)
	})
	for name, st := range map[string]string{"左迪洛斯": rideStateOK, "巴朵兰恩": rideStateNeed, "帖拉所伊朵": rideStateNeed, "斑尼迪克": rideStateNeed, "罗多克雷": rideStateLocked} {
		if got := rideRowOf(t, rows, name).State; got != st {
			t.Errorf("取得证书并晋级后 %s：想要 %s，实际 %s", name, st, got)
		}
	}
	if r := rideRowOf(t, rows, "帖拉所伊朵"); !strings.Contains(r.Note, "5转") {
		t.Errorf("机暴要写人物五转：%+v", r)
	}
	// 同一份判定：可骑的，PetRide 真的骑得上去（用 mountSprite 比对，不另抄规则）
	w.Do(func() {
		e := w.players[id]
		if w.mountSprite(e, w.game.Ride.ManorPets[0]) == 0 {
			t.Error("资质表说左迪洛斯可骑，mountSprite 却是 0")
		}
	})

	// 其他形象：100005 配绿虎（贝鲁卡）而不是红虎
	w.Do(func() {
		e := w.players[id]
		e.char.Sprite = 100005
		rows = w.rideOverview(e)
	})
	if rideRowOf(t, rows, "贝鲁卡").State != rideStateOK {
		t.Errorf("形象 100005 应配绿虎：%+v", rows[:4])
	}
	for _, r := range rows {
		if r.Name == "格鲁西斯" {
			t.Errorf("形象 100005 不配红虎，不应列出：%+v", r)
		}
	}

	// 窗口：/rideinfo 送 psride 窗口，文字格式 foot + row；回传关窗不出错；战斗中不开
	w.Chat(id, "near", "/rideinfo", 0, 3)
	win, ok := find[*proto.NpcWindow](cl.take())
	if !ok || win.Kind != "psride" || win.Seq != psSeqRideInfo || win.ID != 0 {
		t.Fatalf("应送 psride 窗口：%+v", win)
	}
	if !strings.HasPrefix(win.Text, "foot|") || strings.Count(win.Text, "\nrow|") != len(want) || !strings.Contains(win.Text, "|贝鲁卡|ok|") {
		t.Errorf("窗口文字不对：%q", win.Text)
	}
	w.NpcWindowReply(id, 0, psSeqRideInfo, BtnCancel, "")
	w.Do(func() {
		if w.players[id].window != nil {
			t.Error("关窗后窗口记录应清掉")
		}
	})
}
