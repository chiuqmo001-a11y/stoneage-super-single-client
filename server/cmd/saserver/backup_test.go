package main

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 换上待恢复快照前，旧的 db / -wal / -shm 一起改名留底（不先删 WAL）。
func TestApplyPendingRestoreKeepsOld(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "sa.db")
	for suf, body := range map[string]string{"": "old", "-wal": "wal", "-shm": "shm", ".restore_pending": "snap"} {
		if err := os.WriteFile(db+suf, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	applyPendingRestore(db, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if b, _ := os.ReadFile(db); string(b) != "snap" {
		t.Fatalf("应换上快照：%q", b)
	}
	for _, suf := range []string{"-wal", "-shm", ".restore_pending"} {
		if _, err := os.Stat(db + suf); err == nil {
			t.Fatalf("%s 不该还在（旧的应已改名留底）", suf)
		}
	}
	kept := map[string]string{}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "sa.db.before_restore_") {
			b, _ := os.ReadFile(filepath.Join(dir, e.Name()))
			kept[strings.TrimLeft(strings.TrimPrefix(e.Name(), "sa.db.before_restore_"), "0123456789_")] = string(b)
		}
	}
	if kept[""] != "old" || kept["-wal"] != "wal" || kept["-shm"] != "shm" {
		t.Fatalf("旧存档与 WAL / SHM 应一起留底：%v", kept)
	}
}
