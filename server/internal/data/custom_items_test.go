package data

import "testing"

func TestApplyCustomItems(t *testing.T) {
	items := map[int]*ItemDef{
		1: {ID: 1, Name: "合成弓箭 15", Type: ItemBow, Image: 115},
		2: {ID: 2, Name: "合成护身符", Type: ItemAmulet, Image: 209},
		3: {ID: 3, Name: "合成铠 10", Type: ItemArmour, Image: 310},
	}
	if err := ApplyCustomItems(items); err != nil {
		t.Fatal(err)
	}
	bow, amulet, armour := items[CustomPoisonBowID], items[CustomMirrorAmuletID], items[CustomGraceArmourID]
	if bow == nil || amulet == nil || armour == nil {
		t.Fatal("custom items were not registered")
	}
	if bow.Image != 115 || amulet.Image != 209 || armour.Image != 310 {
		t.Fatal("custom item appearance did not preserve source image")
	}
	if bow.Mods[ModAtk] != [2]int{999, 999} || bow.Mods[ModQuick] != [2]int{999, 999} || bow.MagicID != 139 || bow.MagicMP != 0 {
		t.Fatal("custom bow stats or skill are incorrect")
	}
	if amulet.Mods[ModDef] != [2]int{999, 999} || amulet.MagicID != customMirrorMagicID || amulet.MagicMP != 0 {
		t.Fatal("custom amulet stats or skill are incorrect")
	}
	if armour.Mods[ModHP] != [2]int{999, 999} || armour.MagicID != 25 || armour.MagicMP != 0 {
		t.Fatal("custom armour stats or skill are incorrect")
	}
	if items[1].Name != "合成弓箭 15" || items[2].Name != "合成护身符" || items[3].Name != "合成铠 10" {
		t.Fatal("original equipment was modified")
	}
}
