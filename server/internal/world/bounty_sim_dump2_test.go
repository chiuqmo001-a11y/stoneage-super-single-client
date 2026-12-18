//go:build bountysim

package world

import (
	"testing"
)

// 列出几件带回复咒术的神装（给模拟的奶妈挑一件合理的）。
func TestBountySimDumpHeal(t *testing.T) {
	_, _, g := setup(t)
	for _, id := range []int{20175, 20147, 19719, 2775, 1448, 1714, 22899, 20184, 18537, 1292, 1337} {
		def := g.Items[id]
		if def == nil {
			t.Logf("id%d 不存在", id)
			continue
		}
		s := ""
		if m := g.Battle.Magics[def.MagicID]; m != nil {
			s = m.Name + " " + m.Func + " opt=" + m.Option
		}
		t.Logf("id%d %s 种%d Lv%d 攻%v 防%v 敏%v 体%v 魔[%s] MP%d", id, def.Name, def.Type, def.Level, def.Mods[0], def.Mods[1], def.Mods[2], def.Mods[3], s, def.MagicMP)
	}
}
