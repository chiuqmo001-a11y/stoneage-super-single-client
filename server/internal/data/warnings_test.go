package data

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 资料档缺了不中断，但要留下警告（不再静默略过）。
func TestMissingDataFilesWarn(t *testing.T) {
	dir := t.TempDir()
	if _, _, warns := LoadMagic(dir); len(warns) != 2 {
		t.Fatalf("magic.txt 与 attmagic.bin 都缺，应有 2 条警告：%v", warns)
	}
	if _, warns := LoadPetTalk(dir); len(warns) != 1 {
		t.Fatalf("pettalk.menu 缺，应有 1 条警告：%v", warns)
	}
	if r, err := LoadRide(dir); err == nil || r == nil {
		t.Fatal("骑宠对照档缺，应回空资料与错误")
	}
	if _, err := loadHitPoints(filepath.Join(dir, "hitpoints.txt")); err == nil {
		t.Fatal("hitpoints.txt 缺，应回错误")
	}
	if _, err := loadJobDailyFile(dir); err == nil {
		t.Fatal("jobdaily 缺，应回错误")
	}
	// NPC 的窗口设定档（conff）读不到：这个 NPC 不做，并记警告
	npcDir := filepath.Join(dir, "npc")
	if err := os.MkdirAll(npcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	create := "NPCCREATE\n{\nfloorid=1000\nborncorner=1,1,1,1\nname=窗口人\ngraphicname=1\nenemy=windowman|conff:nosuch.txt\n}\n"
	if err := os.WriteFile(filepath.Join(npcDir, "a.create"), []byte(create), 0o644); err != nil {
		t.Fatal(err)
	}
	ns, warns, err := loadNPCs(npcDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ns) != 1 || ns[0].Function != "" {
		t.Fatalf("读不到 conff 的 NPC 不做：%+v", ns)
	}
	if len(warns) != 1 || !strings.Contains(warns[0], "nosuch.txt") {
		t.Fatalf("应记下读不到的 conff：%v", warns)
	}
}
