package world

import (
	"context"
	"encoding/json"
	"testing"

	"sa/server/internal/store"
)

// 测试里直接摆寄放的内容（账号共用的那份，没在锁外碰内存）。

func setPoolItems(w *World, e *entity, items []*Item) {
	w.stashEdit(e, func(s *acctStash) bool { s.Items = items; return true })
}

func setPoolPets(w *World, e *entity, pets []*Pet) {
	w.stashEdit(e, func(s *acctStash) bool { s.Pets = pets; return true })
}

func addPoolPets(w *World, e *entity, pets ...*Pet) {
	w.stashEdit(e, func(s *acctStash) bool { s.Pets = append(s.Pets, pets...); return true })
}

// savedStash 读库里账号寄放的那一份 KV（落盘的样子，不是内存里的）。
func savedStash(t *testing.T, db store.Store, acct int64) *acctStash {
	t.Helper()
	raw, err := db.GetKV(context.Background(), psStashKey(acct))
	if err != nil {
		t.Fatal(err)
	}
	s := &acctStash{}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), s); err != nil {
			t.Fatalf("寄放存档解析失败：%v", err)
		}
	}
	return s
}
