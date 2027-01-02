package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestStore(t *testing.T) {
	ctx := context.Background()
	s, err := OpenSQLite(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	a, err := s.CreateAccount(ctx, "Alice", "secret", "code")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAccount(ctx, "alice", "x", "code"); !errors.Is(err, ErrExists) {
		t.Fatalf("账号名应不区分大小写唯一，得到 %v", err)
	}
	if _, err := s.Authenticate(ctx, "alice", "wrong"); !errors.Is(err, ErrBadLogin) {
		t.Fatal("错误密码应失败")
	}
	if _, err := s.Authenticate(ctx, "nobody", "x"); !errors.Is(err, ErrBadLogin) {
		t.Fatal("不存在的账号应失败")
	}
	if got, err := s.Authenticate(ctx, "ALICE", "secret"); err != nil || got.ID != a.ID {
		t.Fatalf("登录失败：%v", err)
	}

	c, err := s.CreateCharacter(ctx, Character{AccountID: a.ID, Name: "石器勇者", Sprite: 100000, Level: 1, Floor: 1006, X: 15, Y: 22})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCharacter(ctx, Character{AccountID: a.ID, Name: "石器勇者", Sprite: 100005}); !errors.Is(err, ErrExists) {
		t.Fatal("角色名应唯一")
	}
	if err := s.SavePosition(ctx, c.ID, 1000, 5, 6, 3); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetCharacter(ctx, a.ID, c.ID)
	if got.Floor != 1000 || got.X != 5 || got.Y != 6 || got.Dir != 3 {
		t.Fatalf("存档位置不对：%+v", got)
	}
	if _, err := s.GetCharacter(ctx, a.ID+1, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("不能读到别人账号下的角色")
	}
	if err := s.DeleteCharacter(ctx, a.ID, c.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.ListCharacters(ctx, a.ID); len(list) != 0 {
		t.Fatal("删除后列表应为空")
	}
	if _, err := s.CreateCharacter(ctx, Character{AccountID: a.ID, Name: "石器勇者", Sprite: 100000}); err != nil {
		t.Fatalf("删除后名字应可重用：%v", err)
	}
}

func TestFriendCardExchange(t *testing.T) {
 ctx := context.Background()
 s, err := OpenSQLite(filepath.Join(t.TempDir(), "friends.db"))
 if err != nil { t.Fatal(err) }
 defer s.Close()
 a, err := s.CreateAccount(ctx, "FriendA", "secret", "code")
 if err != nil { t.Fatal(err) }
 b, err := s.CreateAccount(ctx, "FriendB", "secret", "code")
 if err != nil { t.Fatal(err) }
 ca, err := s.CreateCharacter(ctx, Character{AccountID:a.ID, Name:"勇者甲", Sprite:100000})
 if err != nil { t.Fatal(err) }
 cb, err := s.CreateCharacter(ctx, Character{AccountID:b.ID, Name:"勇者乙", Sprite:100005})
 if err != nil { t.Fatal(err) }
 found, err := s.FindCharacterByName(ctx, "勇者乙")
 if err != nil || found.ID != cb.ID { t.Fatalf("角色名称查询失败：%+v %v", found, err) }
 if err := s.CreateFriendRequest(ctx, ca.ID, cb.ID); err != nil { t.Fatal(err) }
 if err := s.CreateFriendRequest(ctx, ca.ID, cb.ID); !errors.Is(err, ErrExists) { t.Fatalf("重复申请应拒绝：%v", err) }
 if err := s.CreateFriendRequest(ctx, cb.ID, ca.ID); !errors.Is(err, ErrExists) { t.Fatalf("反向重複申請也應拒絕：%v", err) }
 if err := s.CreateFriendRequest(ctx, ca.ID, ca.ID); !errors.Is(err, ErrNotFound) { t.Fatalf("不應允許向自己交換名片：%v", err) }
 incoming, err := s.IncomingFriendRequests(ctx, cb.ID)
 if err != nil || len(incoming) != 1 || incoming[0].ID != ca.ID { t.Fatalf("收件申请错误：%+v %v", incoming, err) }
 if friends, err := s.ListFriends(ctx, ca.ID); err != nil || len(friends) != 0 { t.Fatalf("接受前不应有名片：%+v %v", friends, err) }
 if err := s.AcceptFriendRequest(ctx, cb.ID, ca.ID); err != nil { t.Fatal(err) }
 if incoming, err = s.IncomingFriendRequests(ctx, cb.ID); err != nil || len(incoming) != 0 { t.Fatalf("接受后申请应消失：%+v %v", incoming, err) }
 for _, id := range []int64{ca.ID, cb.ID} {
  friends, err := s.ListFriends(ctx, id)
  if err != nil || len(friends) != 1 { t.Fatalf("雙方都應取得名片，角色 %d：%+v %v", id, friends, err) }
 }
 if err := s.RemoveFriend(ctx, ca.ID, cb.ID); err != nil { t.Fatal(err) }
 if friends, err := s.ListFriends(ctx, cb.ID); err != nil || len(friends) != 0 { t.Fatalf("刪除後雙方名片應消失：%+v %v", friends, err) }
 if err := s.CreateFriendRequest(ctx, ca.ID, cb.ID); err != nil { t.Fatal(err) }
 if err := s.RejectFriendRequest(ctx, cb.ID, ca.ID); err != nil { t.Fatal(err) }
 if incoming, err := s.IncomingFriendRequests(ctx, cb.ID); err != nil || len(incoming) != 0 { t.Fatalf("拒絕後申請應消失：%+v %v", incoming, err) }
}
