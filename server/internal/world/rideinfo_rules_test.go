package world

import (
	"strings"
	"testing"
)

// 持有栏：宠物寄放处里的也算，标「寄放中」；身上有、正在骑的优先。
func TestRideOverviewPooled(t *testing.T) {
	w, db, g := setup(t)
	c, _ := petOwner(t, w, db, "ride_pool", 20, 100)
	id := int(c.ID)
	w.PrivateServer = true
	tiger := petByTemp(t, g, 193)
	slot := givePet(t, w, id, tiger, 1)
	var rows []rideInfoRow
	var text string
	w.Do(func() {
		e := w.players[id]
		addPoolPets(w, e, e.pets.Pets[slot]) // 寄放到宠物店
		e.pets.Pets[slot] = nil
		rows = w.rideOverview(e)
		text = w.rideInfoText(e)
	})
	if r := rideRowOf(t, rows, "格鲁西斯"); r.Held != rideHeldPool {
		t.Errorf("只在寄放处的红虎应标寄放中：%+v", r)
	}
	if r := rideRowOf(t, rows, "布林帖斯"); r.Held != "" {
		t.Errorf("没有的不标：%+v", r)
	}
	if !strings.Contains(text, "|格鲁西斯|ok|红虎|pool") {
		t.Errorf("窗口文字里应有寄放中：%q", text)
	}
}

// 资质表是从服务端的骑乘规则表（psAllRideCertsV2）动态生成的：以后在骑证表里新增骑宠（4.0 家族骑宠等），
// 这个窗口不用改就会出现，而且判定照样走 mountSprite。这里临时往表里加一项来守住这一点。
func TestRideOverviewFollowsRuleTable(t *testing.T) {
	legacyEraRules(t) // 封顶放开：测的是 5.0 以后 / 逐代晋级那套老规则（era_cap_test.go）
	w, db, _ := setup(t)
	c, _ := petOwner(t, w, db, "ride_rules", 20, 100)
	id := int(c.ID)
	w.PrivateServer = true
	old := psAllRideCertsV2
	defer func() { psAllRideCertsV2 = old }()
	// 白象（证书位元 1，petlist 100358）：骑证表原来没有，当作「新增的 4.0 家族骑宠」
	psAllRideCertsV2 = append(append([]psRideCertV2Def(nil), old...), psRideCertV2Def{Bit: 1, MinEra: Era40, ReqTempNo: 0, Name: "新增白象", Label: "[4.0]新增白象证(1转140)"})
	var rows []rideInfoRow
	w.Do(func() { rows = w.rideOverview(w.players[id]) })
	if len(rows) != len(old)+1+2 { // 出生自带 2 种（配这个人物的老虎、雷龙）+ 骑证表（多了一项）
		t.Fatalf("表里每多一项，窗口就该多一行：%d 行，骑证表 %d 项", len(rows), len(old))
	}
	if r := rideRowOf(t, rows, "新增白象"); r.State != rideStateLocked || r.Group != "3.0-4.0" {
		t.Errorf("新增项应按它的纪元分组、没到纪元是未开放：%+v", r)
	}
	w.Do(func() { w.setEra(w.players[id], Era40); rows = w.rideOverview(w.players[id]) })
	if r := rideRowOf(t, rows, "新增白象"); r.State != rideStateNeed {
		t.Errorf("到了纪元没证书是未取得：%+v", r)
	}
	w.Do(func() { w.players[id].pets.Licence[0] |= 1 << 1; rows = w.rideOverview(w.players[id]) })
	if r := rideRowOf(t, rows, "新增白象"); r.State != rideStateOK {
		t.Errorf("取得证书后（mountSprite 骑得上）应是可骑：%+v", r)
	}
}
