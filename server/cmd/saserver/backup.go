package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"sa/server/internal/server"
	"sa/server/internal/store"
)

// 本机存档快照：
//   - 每小时用 SQLite VACUUM INTO 原子热备一份到 <db 所在目录>/backups/auto_hourly_*.db，保留最近 10 份；
//   - 手动恢复：把要恢复的快照复制成 <db>.restore_pending，下次启动时 applyPendingRestore 自动换上
//     （换之前的存档与它的 WAL / SHM 改名留底成 <db>.before_restore_<时间>*）。

func backupDir(dbPath string) string {
	return filepath.Join(filepath.Dir(dbPath), "backups")
}

func pendingRestorePath(dbPath string) string {
	return dbPath + ".restore_pending"
}

// applyPendingRestore 在打开数据库之前检查有没有待生效的快照：先把现在的 db / -wal / -shm 一起改名留底，
// 再把快照改名成 db；换不上就把留底的改回去（不会先删掉 WAL 弄丢还没 checkpoint 的进度）。
func applyPendingRestore(dbPath string, log *slog.Logger) {
	pend := pendingRestorePath(dbPath)
	if _, err := os.Stat(pend); err != nil {
		return
	}
	keep := dbPath + ".before_restore_" + time.Now().Format("20060102_150405")
	var moved [][2]string // 已改名留底的 {原名, 新名}
	undo := func() {
		for _, m := range slices.Backward(moved) {
			_ = os.Rename(m[1], m[0])
		}
	}
	for _, suf := range []string{"", "-wal", "-shm"} {
		src := dbPath + suf
		if _, err := os.Stat(src); err != nil {
			continue
		}
		if err := os.Rename(src, keep+suf); err != nil {
			undo()
			log.Error("应用待恢复存档失败：旧存档改名留底失败", "file", src, "err", err)
			return
		}
		moved = append(moved, [2]string{src, keep + suf})
	}
	if err := os.Rename(pend, dbPath); err != nil {
		undo()
		log.Error("应用待恢复存档失败", "err", err)
		return
	}
	log.Info("已成功从快照恢复存档数据库", "db", dbPath, "旧存档留底", keep)
}

// startHourlyAutoBackup 后台每小时自动原子热备一份滚动快照，自动保留最近 10 份 auto_hourly_*.db。
func startHourlyAutoBackup(ctx context.Context, dbPath string, db store.Store, lines []*server.Line, log *slog.Logger) {
	if p, ok := db.(interface{ IsPostgres() bool }); ok && p.IsPostgres() { log.Info("Neon PostgreSQL：略过本机 SQLite 定时快照"); return }
	dir := backupDir(dbPath)
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := os.MkdirAll(dir, 0o755); err != nil {
					continue
				}
				for _, ln := range lines { // 在线角色当前的状态先排进存档队列，再等队列写完
					ln.World.SaveAll()
					ln.World.Flush(3 * time.Second)
				}
				name := fmt.Sprintf("auto_hourly_%s.db", time.Now().Format("20060102_150405"))
				dst := filepath.Join(dir, name)
				bctx, cancel := context.WithTimeout(ctx, 10*time.Second)
				err := db.BackupTo(bctx, dst)
				cancel()
				if err != nil {
					log.Warn("定时自动备份失败", "err", err)
					continue
				}
				log.Info("定时自动快照已保存", "file", name)
				// 清理多余旧自动快照，仅保留最新 10 份
				entries, _ := os.ReadDir(dir)
				var autos []string
				for _, e := range entries {
					if !e.IsDir() && strings.HasPrefix(e.Name(), "auto_hourly_") && strings.HasSuffix(e.Name(), ".db") {
						autos = append(autos, e.Name())
					}
				}
				slices.Sort(autos)
				for len(autos) > 10 {
					_ = os.Remove(filepath.Join(dir, autos[0]))
					autos = autos[1:]
				}
			}
		}
	}()
}
