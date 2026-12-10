package services

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/models"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/views"
)

type NotificationRepository interface {
	CreateNotification(ctx context.Context, userID, actorID string, nType models.NotificationType, postID, commentID *string) error
	DeleteNotification(ctx context.Context, userID, actorID string, nType models.NotificationType, postID, commentID *string) error
	GetNotifications(ctx context.Context, userID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.NotificationDetail, error)
	GetUnreadNotificationCount(ctx context.Context, userID string) (int, error)
	MarkNotificationRead(ctx context.Context, userID, notificationID string) (bool, error)
	MarkAllNotificationsRead(ctx context.Context, userID string) (int64, error)
}

// NotificationRecorder lets domain services record/remove in-app notifications without tight coupling.
type NotificationRecorder interface {
	Notify(ctx context.Context, recipientID, actorID string, nType models.NotificationType, postID, commentID *string)
	RemoveNotification(ctx context.Context, recipientID, actorID string, nType models.NotificationType, postID, commentID *string)
}

type NotificationService struct {
	repo                 NotificationRepository
	storagePublicBaseURL string
}

func NewNotificationService(repo NotificationRepository, storagePublicBaseURL string) *NotificationService {
	return &NotificationService{
		repo:                 repo,
		storagePublicBaseURL: strings.TrimRight(storagePublicBaseURL, "/"),
	}
}

func (s *NotificationService) Notify(
	ctx context.Context,
	recipientID, actorID string,
	nType models.NotificationType,
	postID, commentID *string,
) {
	if s == nil || s.repo == nil || recipientID == "" || actorID == "" || recipientID == actorID {
		return
	}
	if err := s.repo.CreateNotification(ctx, recipientID, actorID, nType, postID, commentID); err != nil {
		slog.Warn("failed to create notification", "recipient_id", recipientID, "actor_id", actorID, "type", nType, "error", err)
	}
}

func (s *NotificationService) RemoveNotification(
	ctx context.Context,
	recipientID, actorID string,
	nType models.NotificationType,
	postID, commentID *string,
) {
	if s == nil || s.repo == nil {
		return
	}
	if err := s.repo.DeleteNotification(ctx, recipientID, actorID, nType, postID, commentID); err != nil {
		slog.Warn("failed to remove notification", "recipient_id", recipientID, "actor_id", actorID, "type", nType, "error", err)
	}
}

func truncatePreview(raw *string, maxRunes int) *string {
	if raw == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil
	}
	runes := []rune(trimmed)
	if len(runes) > maxRunes {
		trimmed = strings.TrimSpace(string(runes[:maxRunes])) + "…"
	}
	return &trimmed
}

func (s *NotificationService) GetNotifications(
	ctx context.Context,
	userID string,
	limit int,
	cursorStr string,
) (*views.NotificationListResponse, error) {
	cleanUserID, cleanLimit, cursorTime, cursorID, err := ValidateUserListPagination(userID, limit, cursorStr)
	if err != nil {
		return nil, err
	}

	items, err := s.repo.GetNotifications(ctx, cleanUserID, cleanLimit+1, cursorTime, cursorID)
	if err != nil {
		return nil, err
	}

	hasMore := len(items) > cleanLimit
	if hasMore {
		items = items[:cleanLimit]
	}

	data := make([]views.NotificationView, 0, len(items))
	for _, n := range items {
		var readAt *string
		if n.ReadAt != nil {
			formatted := n.ReadAt.Format(time.RFC3339)
			readAt = &formatted
		}
		actor := views.PublicUserResponse{
			ID:             n.ActorID,
			Username:       n.ActorUsername,
			DisplayName:    n.ActorDisplayName,
			AvatarURL:      optionalAssetURL(s.storagePublicBaseURL, n.ActorAvatarStorageKey),
			Role:           n.ActorRole,
			FollowerCount:  n.ActorFollowerCount,
			FollowingCount: n.ActorFollowingCount,
			CreatedAt:      n.ActorCreatedAt.Format(time.RFC3339),
		}
		data = append(data, views.NotificationView{
			ID:             n.ID,
			Type:           string(n.Type),
			Actor:          actor,
			PostID:         n.PostID,
			PostPreview:    truncatePreview(n.PostBody, 140),
			CommentID:      n.CommentID,
			CommentPreview: truncatePreview(n.CommentBody, 140),
			ReadAt:         readAt,
			CreatedAt:      n.CreatedAt.Format(time.RFC3339),
		})
	}

	var nextCursor *string
	if hasMore && len(items) > 0 {
		last := items[len(items)-1]
		c := views.EncodeCursor(last.CreatedAt, last.ID)
		nextCursor = &c
	}

	return &views.NotificationListResponse{
		Data: data,
		Pagination: views.PaginationMeta{
			NextCursor: nextCursor,
			Limit:      cleanLimit,
			HasMore:    hasMore,
		},
	}, nil
}

func (s *NotificationService) GetUnreadCount(ctx context.Context, userID string) (*views.UnreadCountResponse, error) {
	cleanUserID, err := ValidateGetMe(userID)
	if err != nil {
		return nil, err
	}

	count, err := s.repo.GetUnreadNotificationCount(ctx, cleanUserID)
	if err != nil {
		return nil, err
	}
	return &views.UnreadCountResponse{UnreadCount: count}, nil
}

func (s *NotificationService) MarkRead(ctx context.Context, userID, notificationID string) (*views.NotificationReadResponse, error) {
	if err := ValidateUUID(userID, "userID"); err != nil {
		return nil, err
	}
	if err := ValidateUUID(notificationID, "notificationID"); err != nil {
		return nil, err
	}

	updated, err := s.repo.MarkNotificationRead(ctx, userID, notificationID)
	if err != nil {
		return nil, err
	}
	if !updated {
		return nil, ErrNotFound
	}
	return &views.NotificationReadResponse{Read: true}, nil
}

func (s *NotificationService) MarkAllRead(ctx context.Context, userID string) (*views.UnreadCountResponse, error) {
	cleanUserID, err := ValidateGetMe(userID)
	if err != nil {
		return nil, err
	}

	if _, err := s.repo.MarkAllNotificationsRead(ctx, cleanUserID); err != nil {
		return nil, err
	}
	return &views.UnreadCountResponse{UnreadCount: 0}, nil
}
