package battle

import (
	"math/rand/v2"
	"testing"
)

// 魔法闪避：装备的 QU 按 ×0.9 加进运气项（原版 BATTLE_MagicDodge 的 Dluck = CHAR_EQUITQUIMAGIC × 0.9，只算玩家）。
func TestMagicDodgeEquipQuick(t *testing.T) {
	hit := func(qu int) int {
		n := 0
		for seed := uint64(1); seed <= 400; seed++ {
			b := New(rand.New(rand.NewPCG(seed, 9)))
			p := &Fighter{Slot: 0, Level: 100, Player: true, Luck: 1, QuiMagic: qu}
			b.Add(p)
			if b.magicDodge(p, 0) {
				n++
			}
		}
		return n
	}
	if a, b := hit(0), hit(60); !(b > a+100) {
		t.Fatalf("QU:60 应明显更常闪开魔法：%d → %d", a, b)
	}
}
