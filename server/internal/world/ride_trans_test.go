package world

import (
	"testing"

	"sa/server/internal/proto"
)

// 骑乘不看宠物转生次数（用户 2026-11-28 定：只要资格符合，转没转的宠都可以骑）：
// 老虎（出生自带）与证书骑宠（机暴，位元 0）各取 0、1、2、3 转的宠物，资格符合都骑得上，形象不变，宠物窗口的骑乘说明也是 ok。
func TestRideTransmigratedPets(t *testing.T) {
	w, db, g := setup(t)
	tiger := petByTemp(t, g, 193)
	robo := petByTemp(t, g, 304)
	c, cl := petOwner(t, w, db, "ride_trans", 20, 100)
	id := int(c.ID)
	w.Do(func() { w.players[id].pets.Licence[0] |= 1 << 0 }) // 机暴证书

	for _, e := range []struct {
		name string
		temp int
	}{{"红虎", 193}, {"机暴", 304}} {
		ene := tiger
		if e.temp == 304 {
			ene = robo
		}
		for trans := 0; trans <= 3; trans++ {
			slot := givePet(t, w, id, ene, 1)
			var plain int
			w.Do(func() {
				p := w.players[id].pets.Pets[slot]
				p.VariableAI = 100 * 100
				p.Trans = trans
				plain = w.mountSprite(w.players[id], p.Sprite)
			})
			cl.take()
			w.PetRide(id, slot)
			msgs := cl.take()
			pets, _ := find[*proto.Pets](msgs)
			if pets == nil || pets.Ride != slot || pets.Pets[0].State != "ride" || !pets.Pets[0].Rideable {
				t.Fatalf("%s %d 转应骑得上：%+v", e.name, trans, pets)
			}
			w.Do(func() {
				ep := w.players[id]
				if got := w.rideSprite(ep); got == 0 || got != plain {
					t.Errorf("%s %d 转骑乘形象应与原形象一致（%d），实际 %d", e.name, trans, plain, got)
				}
				if info := w.rideInfo(ep, ep.pets.Pets[slot]); info != "ok" {
					t.Errorf("%s %d 转骑乘说明应是 ok，实际 %q", e.name, trans, info)
				}
			})
			w.PetRide(id, -1) // 下来
			cl.take()
			w.Do(func() { w.players[id].pets.Pets[slot] = nil })
		}
	}
}
