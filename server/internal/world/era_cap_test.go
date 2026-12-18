package world

import "testing"

// legacyEraRules 测试钩子：把开放封顶放开（eraCap = EraCleared）、纪元下限降回 2.5（eraFloor = Era25），
// 恢复成封顶之前「2.5 起步、逐代晋级到 8.0」的老规则，测试结束自动还原。
//
// 2026-12-01 起线上封顶在 3.0-4.0、所有人一上线就是 3.0-4.0（era.go 的 eraCap / eraFloor）。
// 5.0 以后的功能代码（晋级、导师、融合、精炼、各版本货架、各版本地图……）都还留着，只是走不到；
// 这些功能自己的测试照旧要守：它们先调这个钩子放开封顶，再按原来的写法测。
// （包里没有测试用 t.Parallel，改全局变量是安全的。）
func legacyEraRules(t testing.TB) {
	t.Helper()
	oldCap, oldFloor := eraCap, eraFloor
	eraCap, eraFloor = EraCleared, Era25
	t.Cleanup(func() { eraCap, eraFloor = oldCap, oldFloor })
}
