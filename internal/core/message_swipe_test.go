package core

import (
	"context"
	"testing"

	"goonhub/internal/apperrors"
	"goonhub/internal/config"
	"goonhub/internal/data"

	"github.com/google/uuid"
)

// fakeSwipes stands in for Swipe Match: the sessions by member.
type fakeSwipes map[uuid.UUID]map[uint]bool

func (f fakeSwipes) CanSendCard(id uuid.UUID, sender uint) error {
	if !f[id][sender] {
		return apperrors.ErrSwipeSessionNotFound
	}
	return nil
}

func (f fakeSwipes) InviteCards(ids []uuid.UUID, viewer *UserAccess) (map[uuid.UUID]*SwipeInviteCard, error) {
	out := map[uuid.UUID]*SwipeInviteCard{}
	for _, id := range ids {
		if f[id][viewer.UserID] {
			out[id] = &SwipeInviteCard{ID: id.String(), Name: "tonight", Running: true}
		}
	}
	return out, nil
}

// The card of a Swipe Match session is only shown to its members, with swipe:use; only somebody
// the session lets send it does.
func TestSwipeAttachment(t *testing.T) {
	ctx := context.Background()
	e := newMessageTestEnv(t, config.MessagesConfig{})
	session := uuid.New()
	e.svc.SetSwipeInvites(fakeSwipes{session: {1: true, 2: true}})
	kind, sender := data.AttachmentSwipe, uint(1)
	msgs := []data.Message{{ID: 1, SenderID: &sender, AttachmentKind: &kind, AttachmentSwipeUUID: &session}}

	for _, tt := range []struct {
		name   string
		viewer *UserAccess
		card   bool
	}{
		{"member", NewUserAccess(2, "user", false, PermSwipeUse), true},
		{"member without swipe:use", NewUserAccess(2, "user", false), false},
		{"not in the session (anymore)", NewUserAccess(3, "user", false, PermSwipeUse), false},
	} {
		views, err := e.svc.views(ctx, msgs, tt.viewer, false)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		a := views[0].Attachment
		if a == nil || a.Available != tt.card || (a.Swipe != nil) != tt.card {
			t.Errorf("%s: attachment = %+v", tt.name, a)
		}
	}

	e.expectConversation(7, 1, 2)
	outsider := actorWith(3, PermMessagesUse, PermSwipeUse)
	e.expectConversation(8, 3, 2)
	e.expectUsers(2)
	e.expectRelation(3, 2, data.UserRelation{Friend: true, MessagePolicy: "friends"})
	_, err := e.svc.Send(ctx, outsider, 8, SendMessageInput{Attachment: &AttachmentInput{Kind: kind, SwipeID: session.String()}})
	if !apperrors.IsNotFound(err) {
		t.Errorf("card sent by somebody out of the session: %v", err)
	}
	_, err = e.svc.Send(ctx, outsider, 8, SendMessageInput{Attachment: &AttachmentInput{Kind: kind, SwipeID: "x"}})
	if !apperrors.IsValidation(err) {
		t.Errorf("bad session id: %v", err)
	}
}
