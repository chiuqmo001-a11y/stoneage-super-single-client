//go:build bountysim

package world

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

// bountySimOut 是各模拟测试写结果档的目录：环境变量 BSIM_OUT，没设就用系统临时目录下的 bounty_sim_out/。
var bountySimOut = func() string {
	dir := os.Getenv("BSIM_OUT")
	if dir == "" {
		dir = os.TempDir() + "/bounty_sim_out"
	}
	_ = os.MkdirAll(dir, 0o755)
	return dir + "/"
}()

// 悬赏讨伐强度调查（只在 -tags bountysim 时编译）：列出讨伐现用阵容的数值。
func TestBountySimDumpTower(t *testing.T) {
	w, _, _ := setup(t)
	for _, fl := range []int{5, 10, 15, 20, 25, 30} {
		title, lv, fs := w.simTowerBountyFighters(fl)
		t.Logf("层%d %s Lv%d", fl, title, lv)
		for _, f := range fs {
			sk := ""
			for _, s := range f.Skills {
				if s != nil {
					sk += s.Name + "(" + s.Func + ") "
				}
			}
			t.Log(fmt.Sprintf("   %s(模板%d) HP%d 攻%d 防%d 敏%d 属%v 技:%s 方针:%s 抗%v rare%d", f.Name, f.Seed.TempNo, f.MaxHP, f.Atk, f.Def, f.Quick, f.Attr, sk, f.Tactics, f.Resist, f.Rare))
		}
	}
}

func TestBountySimDumpGear(t *testing.T) {
	w, _, _ := setup(t)
	type row struct {
		id int
		s  string
		lv int
	}
	var rows []row
	for id, d := range w.game.Items {
		switch d.Type {
		case 1, 2, 3, 4, 5, 6, 7, 8, 10, 11, 12, 13, 14, 15, 24, 25, 26, 27:
		default:
			continue
		}
		if d.Level < 40 {
			continue
		}
		m := d.Mods
		rows = append(rows, row{id, fmt.Sprintf("id%d %s 种%d Lv%d 转%d 攻%d~%d 防%d~%d 敏%d~%d 体%d~%d 回避%d 会心%d 参数[%s] 次%d~%d 魔%d 价%d", id, d.Name, d.Type, d.Level, d.NeedTrans, m[0][0], m[0][1], m[1][0], m[1][1], m[2][0], m[2][1], m[3][0], m[3][1], m[7][1], m[8][1], d.Argument, d.AttackMin, d.AttackMax, d.MagicID, d.Cost), d.Level})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].lv != rows[j].lv {
			return rows[i].lv < rows[j].lv
		}
		return rows[i].id < rows[j].id
	})
	var sb strings.Builder
	for _, r := range rows {
		sb.WriteString(r.s + "\n")
	}
	_ = os.WriteFile(bountySimOut+"gear.txt", []byte(sb.String()), 0o644)
	t.Logf("%d 行", len(rows))
}
