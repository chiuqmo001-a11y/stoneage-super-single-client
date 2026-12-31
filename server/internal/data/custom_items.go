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
	bow := findOriginalItem(items, "合成弓15", "合成弓 15", "合成弓箭15", "合成弓箭 15")
	amulet := findOriginalItem(items, "合成护身符9", "合成護身符9", "合成护身符 9", "合成護身符 9", "合成护身符", "合成護身符")
	armour := findOriginalItem(items, "合成铠10", "合成鎧10", "合成铠 10", "合成鎧 10")
	if bow == nil || amulet == nil || armour == nil {
		return fmt.Errorf("custom equipment source appearance missing: bow=%t amulet=%t armour=%t", bow != nil, amulet != nil, armour != nil)
	}

	clone := func(src *ItemDef, id int, name, memo string) *ItemDef {
		d := *src
		d.ID, d.Name, d.SecretName, d.Memo = id, name, name, memo
		d.Cost = 0
		d.Level = 0 // No level requirement for all custom equipment.\n\t\td.NeedStr, d.NeedDex, d.NeedTrans, d.NeedProfession = 0, 0, 0, 0
		d.MagicID, d.MagicMP = -1, 0
		return &d
	}

	poison := clone(bow, CustomPoisonBowID, "合成弓・毒雾改造型", "攻击+999 敏捷+999；毒雾精灵Lv5（不扣气力）")
	poison.Mods[ModAtk] = [2]int{999, 999}
	poison.Mods[ModQuick] = [2]int{999, 999}
	poison.MagicID, poison.MagicMP = 139, 0

	mirror := clone(amulet, CustomMirrorAmuletID, "合成护身符・镜像改造型", "耐力+999；镜子精灵（全体反射3回合，不扣气力）")
	mirror.Mods[ModDef] = [2]int{999, 999}
	mirror.MagicID, mirror.MagicMP = customMirrorMagicID, 0

	grace := clone(armour, CustomGraceArmourID, "合成铠・恩惠改造型", "体力+999；恩惠精灵Lv6（不扣气力）")
	grace.Mods[ModHP] = [2]int{999, 999}
	grace.MagicID, grace.MagicMP = 25, 0

	items[poison.ID], items[mirror.ID], items[grace.ID] = poison, mirror, grace
	return nil
}
