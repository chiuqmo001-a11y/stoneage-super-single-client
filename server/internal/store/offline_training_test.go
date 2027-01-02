package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestOfflineTrainingLifecycleAndExactlyOnceSettlement(t *testing.T) {
	ctx:=context.Background()
	s,err:=OpenSQLite(filepath.Join(t.TempDir(),"offline.db"));if err!=nil{t.Fatal(err)};defer s.Close()
	a,err:=s.CreateAccount(ctx,"OfflineUser","pw","code");if err!=nil{t.Fatal(err)}
	c,err:=s.CreateCharacter(ctx,Character{AccountID:a.ID,Name:"離線勇者",Sprite:100000,Level:3,Exp:120,Gold:50});if err!=nil{t.Fatal(err)}
	record:=OfflineTraining{CharacterID:c.ID,SessionID:"session-one",StartedAt:1700000000,Snapshot:`{"level":3,"exp":120}`}
	if err:=s.StartOfflineTraining(ctx,record);err!=nil{t.Fatal(err)}
	if err:=s.StartOfflineTraining(ctx,OfflineTraining{CharacterID:c.ID,SessionID:"session-two",StartedAt:1700000100,Snapshot:"{}"});!errors.Is(err,ErrExists){t.Fatalf("active session must not be replaced: %v",err)}
	got,err:=s.GetOfflineTraining(ctx,c.ID);if err!=nil||got.SessionID!=record.SessionID||got.Status!="active"{t.Fatalf("unexpected training record: %+v %v",got,err)}
	c.Exp=250;c.Gold=75;c.Level=4
	if err:=s.SettleOfflineTraining(ctx,c,record.SessionID,1700003600);err!=nil{t.Fatal(err)}
	if err:=s.SettleOfflineTraining(ctx,c,record.SessionID,1700003601);!errors.Is(err,ErrNotFound){t.Fatalf("settlement must be one-shot: %v",err)}
	got,err=s.GetOfflineTraining(ctx,c.ID);if err!=nil||got.Status!="settled"||got.SettledAt!=1700003600{t.Fatalf("settled state not persisted: %+v %v",got,err)}
	saved,err:=s.GetCharacter(ctx,a.ID,c.ID);if err!=nil{t.Fatal(err)}
	if saved.Exp!=250||saved.Gold!=75||saved.Level!=4{t.Fatalf("character reward not committed atomically: %+v",saved)}
	if err:=s.StartOfflineTraining(ctx,OfflineTraining{CharacterID:c.ID,SessionID:"session-two",StartedAt:1700004000,Snapshot:"{}"});err!=nil{t.Fatalf("new session after settlement should be allowed: %v",err)}
}
