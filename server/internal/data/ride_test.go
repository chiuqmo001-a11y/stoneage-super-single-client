package data

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestWhiteTigerAndAllCertRideSpritesExistInAssets 校验全部 12 个人物骑白虎与所有证书骑宠的动画文件在 assets/anim 中真实存在，
// 防止服务端返回客户端不存在的骑乘编号导致人物隐身或动画缺失。
func TestWhiteTigerAndAllCertRideSpritesExistInAssets(t *testing.T) {
	r, err := LoadRide("../../../gamedata")
	if err != nil {
		t.Fatalf("LoadRide 失败: %v", err)
	}
	animDir := "../../../assets/anim"
	if _, err := os.Stat(animDir); err != nil {
		t.Skip("无 assets/anim 目录，跳过资源核对")
	}

	// 校验 12 个人物骑白虎全部映射到 106157..106168 且动画存在
	baihuBit := r.LicenceIndex(100872)
	if baihuBit < 0 {
		t.Fatal("petlist 中找不到白虎 100872")
	}
	seen := map[int]bool{}
	for p := 0; p < 12; p++ {
		base := 100000 + p*20
		s := r.Sprite(base, base, 100872, 1<<baihuBit)
		if s < 106157 || s > 106168 {
			t.Fatalf("人物 %d (%d) 骑白虎编号异常：%d（应为 106157..106168）", p+1, base, s)
		}
		if seen[s] {
			t.Fatalf("白虎骑乘编号重复：%d", s)
		}
		seen[s] = true
		if _, err := os.Stat(filepath.Join(animDir, fmt.Sprintf("%d.json", s))); err != nil {
			t.Fatalf("白虎骑乘动画文件缺失：%d.json", s)
		}
	}

	// 校验 NewRideNo 中所有证书骑宠动画均存在
	for p, row := range r.NewRideNo {
		for col, s := range row {
			if s <= 0 {
				continue
			}
			if _, err := os.Stat(filepath.Join(animDir, fmt.Sprintf("%d.json", s))); err != nil {
				t.Errorf("NewRideNo[%d][%d] 动画缺失：%d.json", p, col, s)
			}
		}
	}
}
