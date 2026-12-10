package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/models"
	"github.com/google/uuid"
)

type fakeNotificationRepo struct {
	items []*models.NotificationDetail
}

func (f *fakeNotificationRepo) CreateNotification(_ context.Context, userID, actorID string, nType models.NotificationType, postID, commentID *string) error {
	if userID == actorID {
		return nil
	}
	f.items = append(f.items, &models.NotificationDetail{
		ID:               uuid.NewString(),
		UserID:           userID,
		ActorID:          actorID,
		Type:             nType,
		PostID:           postID,
		CommentID:        commentID,
		CreatedAt:        time.Now().UTC(),
		ActorUsername:    "alice",
		ActorDisplayName: "Alice",
		ActorRole:        "user",
		ActorCreatedAt:   time.Now().UTC(),
	})
	return nil
}

func (f *fakeNotificationRepo) DeleteNotification(_ context.Context, userID, actorID string, nType models.NotificationType, postID, commentID *string) error {
	var kept []*models.NotificationDetail
	for _, n := range f.items {
		matchUser := userID == "" || n.UserID == userID
		matchActor := actorID == "" || n.ActorID == actorID
		matchType := n.Type == nType
		matchPost := postID == nil || (n.PostID != nil && *n.PostID == *postID)
		matchComment := commentID == nil || (n.CommentID != nil && *n.CommentID == *commentID)
		if matchUser && matchActor && matchType && matchPost && matchComment {
			continue
		}
		kept = append(kept, n)
	}
	f.items = kept
	return nil
}

func (f *fakeNotificationRepo) GetNotifications(_ context.Context, userID string, limit int, _ *time.Time, _ string) ([]*models.NotificationDetail, error) {
	var res []*models.NotificationDetail
	for i := len(f.items) - 1; i >= 0; i-- {
		if f.items[i].UserID == userID {
			res = append(res, f.items[i])
			if len(res) >= limit {
				break
			}
		}
	}
	return res, nil
}

func (f *fakeNotificationRepo) GetUnreadNotificationCount(_ context.Context, userID string) (int, error) {
	count := 0
	for _, n := range f.items {
		if n.UserID == userID && n.ReadAt == nil {
			count++
		}
	}
	return count, nil
}

func (f *fakeNotificationRepo) MarkNotificationRead(_ context.Context, userID, notificationID string) (bool, error) {
	for _, n := range f.items {
		if n.ID == notificationID && n.UserID == userID {
			now := time.Now().UTC()
			n.ReadAt = &now
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeNotificationRepo) MarkAllNotificationsRead(_ context.Context, userID string) (int64, error) {
	var updated int64
	now := time.Now().UTC()
	for _, n := range f.items {
		if n.UserID == userID && n.ReadAt == nil {
			n.ReadAt = &now
			updated++
		}
	}
	return updated, nil
}

func TestNotificationService_Lifecycle(t *testing.T) {
	ctx := context.Background()
	repo := &fakeNotificationRepo{}
	svc := NewNotificationService(repo, "http://localhost:8080/uploads/media")

	bobID := uuid.NewString()
	aliceID := uuid.NewString()
	postID := uuid.NewString()

	// Self-notification is ignored.
	svc.Notify(ctx, bobID, bobID, models.NotificationTypeLike, &postID, nil)
	if len(repo.items) != 0 {
		t.Fatalf("expected 0 notifications for self-action, got %d", len(repo.items))
	}

	// Cross-user like & follow create notifications.
	svc.Notify(ctx, bobID, aliceID, models.NotificationTypeLike, &postID, nil)
	svc.Notify(ctx, bobID, aliceID, models.NotificationTypeFollow, nil, nil)

	unread, err := svc.GetUnreadCount(ctx, bobID)
	if err != nil || unread.UnreadCount != 2 {
		t.Fatalf("expected unreadCount=2, got %+v (err=%v)", unread, err)
	}

	list, err := svc.GetNotifications(ctx, bobID, 20, "")
	if err != nil || len(list.Data) != 2 {
		t.Fatalf("expected 2 notifications, got %+v (err=%v)", list, err)
	}

	// Mark single notification read.
	if _, err := svc.MarkRead(ctx, bobID, list.Data[0].ID); err != nil {
		t.Fatalf("MarkRead failed: %v", err)
	}
	unread, _ = svc.GetUnreadCount(ctx, bobID)
	if unread.UnreadCount != 1 {
		t.Fatalf("expected unreadCount=1 after marking one read, got %d", unread.UnreadCount)
	}

	// Marking someone else's notification returns ErrNotFound.
	if _, err := svc.MarkRead(ctx, aliceID, list.Data[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for non-owner MarkRead, got %v", err)
	}

	// Mark all read clears remaining unread count.
	allRead, err := svc.MarkAllRead(ctx, bobID)
	if err != nil || allRead.UnreadCount != 0 {
		t.Fatalf("expected unreadCount=0 after MarkAllRead, got %+v (err=%v)", allRead, err)
	}

	// Undoing an action removes matching notification.
	svc.RemoveNotification(ctx, bobID, aliceID, models.NotificationTypeLike, &postID, nil)
	list, _ = svc.GetNotifications(ctx, bobID, 20, "")
	if len(list.Data) != 1 || list.Data[0].Type != string(models.NotificationTypeFollow) {
		t.Fatalf("expected only follow notification remaining, got %+v", list.Data)
	}
}
