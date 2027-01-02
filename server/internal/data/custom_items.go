package data

import (
	"fmt"
	"strings"
)

// Custom item IDs are kept outside the original data range. Their visuals are
// cloned from the matching original equipment, while gameplay values are ours.
const (
	CustomPoisonBowID   = 990101
	CustomMirrorAmuletID = 990102
	CustomGraceArmourID = 990103
	CustomEarthRingID   = 990104
	CustomWaterRingID   = 990105
	CustomFireRingID    = 990106
	CustomWindRingID    = 990107
	CustomDoomRingID    = 990108

	customPoisonMagicID = 990101
	customMirrorMagicID = 990102
)

func normalizedItemName(s string) string {
	r := strings.NewReplacer("護", "护", "鎧", "铠", "箭", "", " ", "")
	return r.Replace(strings.TrimSpace(s))
}

func findOriginalItem(items map[int]*ItemDef, names ...string) *ItemDef {
	for _, want := range names {
		w := normalizedItemName(want)
		for _, it := range items {
			if normalizedItemName(it.Name) == w {
				return it
			}
		}
	}
	return nil
}

// ApplyCustomItems clones the original appearance and replaces only the
// requested custom stats/skills. Original item definitions remain untouched.
func ApplyCustomItems(items map[int]*ItemDef) error {
	bow := findOriginalItem(items, "合成爪15", "合成爪 15")
	amulet := findOriginalItem(items, "合成护身符9", "合成護身符9", "合成护身符 9", "合成護身符 9", "合成护身符", "合成護身符")
	armour := findOriginalItem(items, "合成铠10", "合成鎧10", "合成铠 10", "合成鎧 10")
	if bow == nil || amulet == nil || armour == nil {
		return fmt.Errorf("custom equipment source appearance missing: bow=%t amulet=%t armour=%t", bow != nil, amulet != nil, armour != nil)
	}

	clone := func(src *ItemDef, id int, name, memo string) *ItemDef {
		d := *src
		d.ID, d.Name, d.SecretName, d.Memo = id, name, name, memo
		d.Cost = 0
		d.Level = 0 // No level requirement for all custom equipment.
		d.NeedStr, d.NeedDex, d.NeedTrans, d.NeedProfession = 0, 0, 0, 0
		d.MagicID, d.MagicMP = -1, 0
		return &d
	}

	poison := clone(bow, CustomPoisonBowID, "合成爪・毒雾改造型", "攻击+999 敏捷+999；毒雾精灵Lv5（不扣气力）")
	poison.Mods[ModAtk] = [2]int{999, 999}
	poison.Mods[ModQuick] = [2]int{999, 999}
	poison.MagicID, poison.MagicMP = 139, 0

	mirror := clone(amulet, CustomMirrorAmuletID, "合成护身符・镜像改造型", "耐力+999；镜子精灵（全体反射3回合，不扣气力）")
	mirror.Mods[ModDef] = [2]int{999, 999}
	mirror.MagicID, mirror.MagicMP = customMirrorMagicID, 0

	grace := clone(armour, CustomGraceArmourID, "合成铠・恩惠改造型", "体力+999；恩惠精灵Lv6（不扣气力）")
	grace.Mods[ModHP] = [2]int{999, 999}
	grace.MagicID, grace.MagicMP = 25, 0

	ringSource := items[19641]
	if ringSource == nil || ringSource.Type != ItemRing {
		return fmt.Errorf("custom magic ring source 19641 missing or is not a ring")
	}
	ring := func(id int, name string, spells []int) *ItemDef {
		d := clone(ringSource, id, name, "可施放多種攻擊魔法；不消耗 MP")
		d.MagicIDs = append([]int(nil), spells...)
		d.MagicID, d.MagicMP = -1, 0
		return d
	}
	earth := ring(CustomEarthRingID, "大地魔法戒指", []int{301, 302, 303, 304, 305, 306})
	water := ring(CustomWaterRingID, "海洋魔法戒指", []int{307, 308, 309, 310, 311, 312})
	fire := ring(CustomFireRingID, "烈焰魔法戒指", []int{313, 314, 315, 316, 317, 318})
	wind := ring(CustomWindRingID, "疾風魔法戒指", []int{319, 320, 321, 322, 323, 324})
	doom := ring(CustomDoomRingID, "毀天滅地戒指", []int{325})

	items[poison.ID], items[mirror.ID], items[grace.ID] = poison, mirror, grace
	items[earth.ID], items[water.ID], items[fire.ID], items[wind.ID], items[doom.ID] = earth, water, fire, wind, doom
	return nil
}
