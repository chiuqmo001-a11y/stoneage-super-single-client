package server

import (
	"testing"

	"sa/server/internal/proto"
)

func TestSendFriendCardToUsesServerWideOnlineMap(t *testing.T) {
	target := &session{out: make(chan []byte, 1)}
	srv := &Server{online: map[int64]*session{42: target}}
	sender := &session{srv: srv}

	if !sender.SendFriendCardTo(42, &proto.FriendCardResult{
		Cmd: "incoming", Ok: true, Message: "有人向你提出交換名片",
	}) {
		t.Fatal("online character should receive the notification")
	}
	select {
	case payload := <-target.out:
		if len(payload) == 0 {
			t.Fatal("encoded notification is empty")
		}
	default:
		t.Fatal("notification was not queued for the online session")
	}
}

func TestSendFriendCardToReturnsFalseWhenOffline(t *testing.T) {
	sender := &session{srv: &Server{online: map[int64]*session{}}}
	if sender.SendFriendCardTo(42, &proto.FriendCardResult{Cmd: "updated", Ok: true}) {
		t.Fatal("offline character must not be reported as notified")
	}
}
