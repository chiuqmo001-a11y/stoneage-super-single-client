package data

import "testing"

func TestApplyCustomItems(t *testing.T) {
	items := map[int]*ItemDef{
		1: {ID: 1, Name: "合成爪 15", Type: ItemFist, Image: 115},
		2: {ID: 2, Name: "合成护身符", Type: ItemAmulet, Image: 209},
		3: {ID: 3, Name: "合成铠 10", Type: ItemArmour, Image: 310},
		19641: {ID: 19641, Name: "原版魔法戒指", Type: ItemRing, Image: 441},
	}
	if err := ApplyCustomItems(items); err != nil {
		t.Fatal(err)
	}
	bow, amulet, armour := items[CustomPoisonBowID], items[CustomMirrorAmuletID], items[CustomGraceArmourID]
	if bow == nil || amulet == nil || armour == nil || items[CustomEarthRingID] == nil || items[CustomWaterRingID] == nil || items[CustomFireRingID] == nil || items[CustomWindRingID] == nil || items[CustomDoomRingID] == nil {
		t.Fatal("custom items were not registered")
	}
	if bow.Image != 115 || amulet.Image != 209 || armour.Image != 310 {
		t.Fatal("custom item appearance did not preserve source image")
	}
	for _, item := range []*ItemDef{bow, amulet, armour} {
		if item.Level != 0 || item.NeedStr != 0 || item.NeedDex != 0 || item.NeedTrans != 0 || item.NeedProfession != 0 {
			t.Fatalf("custom item %d still has an equipment requirement", item.ID)
		}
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
	for id, want := range map[int][]int{CustomEarthRingID: {301, 302, 303, 304, 305, 306}, CustomWaterRingID: {307, 308, 309, 310, 311, 312}, CustomFireRingID: {313, 314, 315, 316, 317, 318}, CustomWindRingID: {319, 320, 321, 322, 323, 324}, CustomDoomRingID: {325}} {
		got := items[id]
		if got.Type != ItemRing || got.MagicMP != 0 || got.MagicID != -1 || len(got.MagicIDs) != len(want) || got.Image != 441 { t.Fatalf("ring %d is incorrect: %+v", id, got) }
		for i := range want { if got.MagicIDs[i] != want[i] { t.Fatalf("ring %d magic list = %v, want %v", id, got.MagicIDs, want) } }
		if got.Level != 0 || got.NeedProfession != 0 { t.Fatalf("ring %d has requirements", id) }
	}
	if items[1].Name != "合成爪 15" || items[2].Name != "合成护身符" || items[3].Name != "合成铠 10" {
		t.Fatal("original equipment was modified")
	}
}
