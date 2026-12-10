package models

import (
	"context"
	"fmt"
	"time"
)

// NotificationType enumerates the supported in-app notification types.
type NotificationType string

const (
	NotificationTypeLike    NotificationType = "like"
	NotificationTypeComment NotificationType = "comment"
	NotificationTypeRepost  NotificationType = "repost"
	NotificationTypeFollow  NotificationType = "follow"
)

func (t NotificationType) IsValid() bool {
	switch t {
	case NotificationTypeLike, NotificationTypeComment, NotificationTypeRepost, NotificationTypeFollow:
		return true
	default:
		return false
	}
}

type NotificationDetail struct {
	ID                     string
	UserID                 string
	ActorID                string
	Type                   NotificationType
	PostID                 *string
	CommentID              *string
	ReadAt                 *time.Time
	CreatedAt              time.Time
	ActorUsername          string
	ActorDisplayName       string
	ActorAvatarStorageKey  *string
	ActorRole              string
	ActorFollowerCount     int
	ActorFollowingCount    int
	ActorCreatedAt         time.Time
	PostBody               *string
	CommentBody            *string
}

// CreateNotification inserts an in-app notification when recipient != actor.
func (r *Repository) CreateNotification(
	ctx context.Context,
	userID, actorID string,
	nType NotificationType,
	postID, commentID *string,
) error {
	if userID == "" || actorID == "" || userID == actorID {
		return nil
	}
	if !nType.IsValid() {
		return fmt.Errorf("invalid notification type: %q", nType)
	}

	var postArg any
	if postID != nil && *postID != "" {
		postArg = *postID
	}
	var commentArg any
	if commentID != nil && *commentID != "" {
		commentArg = *commentID
	}

	const query = `
INSERT INTO public.notifications (user_id, actor_id, type, post_id, comment_id)
VALUES ($1::uuid, $2::uuid, $3::public.notification_type, $4::uuid, $5::uuid);`

	if _, err := r.db.Exec(ctx, query, userID, actorID, string(nType), postArg, commentArg); err != nil {
		return fmt.Errorf("failed to insert notification: %w", err)
	}
	return nil
}

// DeleteNotification removes matching notification(s) when an action is undone.
func (r *Repository) DeleteNotification(
	ctx context.Context,
	userID, actorID string,
	nType NotificationType,
	postID, commentID *string,
) error {
	if !nType.IsValid() {
		return fmt.Errorf("invalid notification type: %q", nType)
	}

	var postArg any
	if postID != nil && *postID != "" {
		postArg = *postID
	}
	var commentArg any
	if commentID != nil && *commentID != "" {
		commentArg = *commentID
	}

	var userArg any
	if userID != "" {
		userArg = userID
	}
	var actorArg any
	if actorID != "" {
		actorArg = actorID
	}

	const query = `
DELETE FROM public.notifications
WHERE ($1::uuid IS NULL OR user_id = $1::uuid)
  AND ($2::uuid IS NULL OR actor_id = $2::uuid)
  AND type = $3::public.notification_type
  AND ($4::uuid IS NULL OR post_id = $4::uuid)
  AND ($5::uuid IS NULL OR comment_id = $5::uuid);`

	if _, err := r.db.Exec(ctx, query, userArg, actorArg, string(nType), postArg, commentArg); err != nil {
		return fmt.Errorf("failed to delete notification: %w", err)
	}
	return nil
}

// GetNotifications returns keyset-paginated notifications for userID ordered newest-first.
func (r *Repository) GetNotifications(
	ctx context.Context,
	userID string,
	limit int,
	cursorTime *time.Time,
	cursorID string,
) ([]*NotificationDetail, error) {
	args := []any{userID}
	cursorClause := ""
	limitPlaceholder := "$2"
	if cursorTime != nil && cursorID != "" {
		args = append(args, *cursorTime, cursorID)
		cursorClause = "\n  AND (n.created_at, n.id) < ($2, $3::uuid)"
		limitPlaceholder = "$4"
	}
	args = append(args, limit)

	query := `
SELECT n.id, n.user_id, n.actor_id, n.type::text, n.post_id, n.comment_id, n.read_at, n.created_at,
       a.username, a.display_name, aa.storage_key, a.role, a.follower_count, a.following_count, a.created_at,
       p.body, c.body
FROM public.notifications n
JOIN public.users a ON a.id = n.actor_id
LEFT JOIN public.assets aa ON aa.id = a.avatar_asset_id
LEFT JOIN public.posts p ON p.id = n.post_id
LEFT JOIN public.comments c ON c.id = n.comment_id
WHERE n.user_id = $1::uuid
  AND a.deleted_at IS NULL
  AND (n.post_id IS NULL OR (p.id IS NOT NULL AND p.deleted_at IS NULL))
  AND (n.comment_id IS NULL OR (c.id IS NOT NULL AND c.deleted_at IS NULL))
  AND NOT EXISTS (
    SELECT 1 FROM public.blocks b
    WHERE b.blocker_id = $1::uuid AND b.blocked_id = n.actor_id
  )` + cursorClause + `
ORDER BY n.created_at DESC, n.id DESC
LIMIT ` + limitPlaceholder + `;`

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query notifications: %w", err)
	}
	defer rows.Close()

	var items []*NotificationDetail
	for rows.Next() {
		var n NotificationDetail
		var rawType string
		if err := rows.Scan(
			&n.ID,
			&n.UserID,
			&n.ActorID,
			&rawType,
			&n.PostID,
			&n.CommentID,
			&n.ReadAt,
			&n.CreatedAt,
			&n.ActorUsername,
			&n.ActorDisplayName,
			&n.ActorAvatarStorageKey,
			&n.ActorRole,
			&n.ActorFollowerCount,
			&n.ActorFollowingCount,
			&n.ActorCreatedAt,
			&n.PostBody,
			&n.CommentBody,
		); err != nil {
			return nil, fmt.Errorf("failed to scan notification row: %w", err)
		}
		n.Type = NotificationType(rawType)
		items = append(items, &n)
	}
	return items, rows.Err()
}

// GetUnreadNotificationCount returns the number of visible unread notifications for userID.
func (r *Repository) GetUnreadNotificationCount(ctx context.Context, userID string) (int, error) {
	const query = `
SELECT COUNT(*)
FROM public.notifications n
JOIN public.users a ON a.id = n.actor_id
LEFT JOIN public.posts p ON p.id = n.post_id
LEFT JOIN public.comments c ON c.id = n.comment_id
WHERE n.user_id = $1::uuid
  AND n.read_at IS NULL
  AND a.deleted_at IS NULL
  AND (n.post_id IS NULL OR (p.id IS NOT NULL AND p.deleted_at IS NULL))
  AND (n.comment_id IS NULL OR (c.id IS NOT NULL AND c.deleted_at IS NULL))
  AND NOT EXISTS (
    SELECT 1 FROM public.blocks b
    WHERE b.blocker_id = $1::uuid AND b.blocked_id = n.actor_id
  );`

	var count int
	if err := r.db.QueryRow(ctx, query, userID).Scan(&count); err != nil {
		return 0, fmt.Errorf("failed to count unread notifications: %w", err)
	}
	return count, nil
}

// MarkNotificationRead marks a single notification owned by userID as read.
func (r *Repository) MarkNotificationRead(ctx context.Context, userID, notificationID string) (bool, error) {
	const query = `
UPDATE public.notifications
SET read_at = COALESCE(read_at, now())
WHERE id = $1::uuid AND user_id = $2::uuid;`

	tag, err := r.db.Exec(ctx, query, notificationID, userID)
	if err != nil {
		return false, fmt.Errorf("failed to mark notification read: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// MarkAllNotificationsRead marks all unread notifications for userID as read.
func (r *Repository) MarkAllNotificationsRead(ctx context.Context, userID string) (int64, error) {
	const query = `
UPDATE public.notifications
SET read_at = now()
WHERE user_id = $1::uuid AND read_at IS NULL;`

	tag, err := r.db.Exec(ctx, query, userID)
	if err != nil {
		return 0, fmt.Errorf("failed to mark all notifications read: %w", err)
	}
	return tag.RowsAffected(), nil
}
