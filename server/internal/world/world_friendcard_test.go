package world

import (
	"testing"

	"sa/server/internal/data"
	"sa/server/internal/proto"
)

type friendCardTestClient struct {
	fakeClient
	peers map[int]*fakeClient
}

func (c *friendCardTestClient) SendFriendCardTo(target int64, msg *proto.FriendCardResult) bool {
	peer := c.peers[int(target)]
	if peer == nil {
		return false
	}
	peer.Send(msg)
	return true
}

// TestFriendCardExchangeFlow exercises the player-facing request/list/accept/reject/remove
// commands against the real World and Store implementations.
func TestFriendCardExchangeFlow(t *testing.T) {
	w, db, _ := setup(t)
	h := data.Hometowns[0]

	alice := newChar(t, db, "card_alice", h.Floor, h.X, h.Y)
	bob := newChar(t, db, "card_bob", h.Floor, h.X, h.Y)
	carol := newChar(t, db, "card_carol", h.Floor, h.X, h.Y)
	dave := newChar(t, db, "card_dave", h.Floor, h.X, h.Y)

	ca, cb, cc, cd := &friendCardTestClient{}, &friendCardTestClient{}, &friendCardTestClient{}, &friendCardTestClient{}
	ca.peers = map[int]*fakeClient{int(bob.ID): &cb.fakeClient, int(carol.ID): &cc.fakeClient, int(dave.ID): &cd.fakeClient}
	cb.peers = map[int]*fakeClient{int(alice.ID): &ca.fakeClient, int(carol.ID): &cc.fakeClient, int(dave.ID): &cd.fakeClient}
	cc.peers = map[int]*fakeClient{int(alice.ID): &ca.fakeClient, int(bob.ID): &cb.fakeClient, int(dave.ID): &cd.fakeClient}
	cd.peers = map[int]*fakeClient{int(alice.ID): &ca.fakeClient, int(bob.ID): &cb.fakeClient, int(carol.ID): &cc.fakeClient}
	w.Enter(alice, ca)
	w.Enter(bob, cb)
	w.Enter(carol, cc)
	w.Enter(dave, cd)
	ca.take(); cb.take(); cc.take(); cd.take()

	// Alice requests Bob; Bob's incoming list must contain Alice.
	w.FriendCard(int(alice.ID), "request", int(bob.ID))
	if result, ok := find[*proto.FriendCardResult](ca.take()); !ok || !result.OK {
		t.Fatalf("request should succeed: %+v", result)
	}
	if notice, ok := find[*proto.FriendCardResult](cb.take()); !ok || notice.Cmd != "incoming" || !notice.OK {
		t.Fatalf("Bob should receive the incoming request notification: %+v", notice)
	}
	w.FriendCard(int(bob.ID), "list", 0)
	inbox, ok := find[*proto.FriendCardList](cb.take())
	if !ok || len(inbox.Incoming) != 1 || inbox.Incoming[0].ID != int(alice.ID) {
		t.Fatalf("Bob should see Alice's incoming request: %+v", inbox)
	}

	// Bob accepts; both players must see the symmetric friendship.
	w.FriendCard(int(bob.ID), "accept", int(alice.ID))
	if result, ok := find[*proto.FriendCardResult](cb.take()); !ok || !result.OK {
		t.Fatalf("accept should succeed: %+v", result)
	}
	if notice, ok := find[*proto.FriendCardResult](ca.take()); !ok || notice.Cmd != "updated" || !notice.OK {
		t.Fatalf("Alice should receive the acceptance notification: %+v", notice)
	}
	w.FriendCard(int(alice.ID), "list", 0)
	aliceList, ok := find[*proto.FriendCardList](ca.take())
	if !ok || len(aliceList.Friends) != 1 || aliceList.Friends[0].ID != int(bob.ID) {
		t.Fatalf("Alice should see Bob as a friend: %+v", aliceList)
	}
	w.FriendCard(int(bob.ID), "list", 0)
	bobList, ok := find[*proto.FriendCardList](cb.take())
	if !ok || len(bobList.Friends) != 1 || bobList.Friends[0].ID != int(alice.ID) {
		t.Fatalf("Bob should see Alice as a friend: %+v", bobList)
	}

	// Removing from either side removes the shared relationship.
	w.FriendCard(int(alice.ID), "remove", int(bob.ID))
	if result, ok := find[*proto.FriendCardResult](ca.take()); !ok || !result.OK {
		t.Fatalf("remove should succeed: %+v", result)
	}
	if notice, ok := find[*proto.FriendCardResult](cb.take()); !ok || notice.Cmd != "updated" || !notice.OK {
		t.Fatalf("Bob should receive the removal notification: %+v", notice)
	}
	w.FriendCard(int(bob.ID), "list", 0)
	bobList, ok = find[*proto.FriendCardList](cb.take())
	if !ok || len(bobList.Friends) != 0 {
		t.Fatalf("removed friendship should disappear for Bob: %+v", bobList)
	}

	// Carol's request is rejected by Dave and must never create a friendship.
	w.FriendCard(int(carol.ID), "request", int(dave.ID))
	if result, ok := find[*proto.FriendCardResult](cc.take()); !ok || !result.OK {
		t.Fatalf("second request should succeed: %+v", result)
	}
	if notice, ok := find[*proto.FriendCardResult](cd.take()); !ok || notice.Cmd != "incoming" || !notice.OK {
		t.Fatalf("Dave should receive the incoming request notification: %+v", notice)
	}
	w.FriendCard(int(dave.ID), "reject", int(carol.ID))
	if result, ok := find[*proto.FriendCardResult](cd.take()); !ok || !result.OK {
		t.Fatalf("reject should succeed: %+v", result)
	}
	if notice, ok := find[*proto.FriendCardResult](cc.take()); !ok || notice.Cmd != "updated" || !notice.OK {
		t.Fatalf("Carol should receive the rejection notification: %+v", notice)
	}
	w.FriendCard(int(carol.ID), "list", 0)
	carolList, ok := find[*proto.FriendCardList](cc.take())
	if !ok || len(carolList.Friends) != 0 {
		t.Fatalf("rejected request must not create a friendship: %+v", carolList)
	}
}
