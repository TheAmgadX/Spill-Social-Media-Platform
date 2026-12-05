package models

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type FeedbackItem struct {
	ID        string    `json:"id"`
	UserID    *string   `json:"userId,omitempty"`
	Category  string    `json:"category"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"createdAt"`
}

type HistoryItem struct {
	ID         string         `json:"id"`
	UserID     string         `json:"userId"`
	Action     string         `json:"action"`
	EntityType *string        `json:"entityType,omitempty"`
	EntityID   *string        `json:"entityId,omitempty"`
	Metadata   map[string]any `json:"metadata"`
	CreatedAt  time.Time      `json:"createdAt"`
}

func (r *Repository) BlockUser(ctx context.Context, blockerID, blockedID string) (bool, error) {
	if blockerID == blockedID {
		return false, fmt.Errorf("cannot block yourself")
	}

	const query = `
INSERT INTO public.blocks (blocker_id, blocked_id)
VALUES ($1::uuid, $2::uuid)
ON CONFLICT (blocker_id, blocked_id) DO NOTHING;`

	tag, err := r.db.Exec(ctx, query, blockerID, blockedID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23514" {
			return false, fmt.Errorf("cannot block yourself: %s", pgErr.Message)
		}
		return false, fmt.Errorf("failed to block user: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *Repository) UnblockUser(ctx context.Context, blockerID, blockedID string) (bool, error) {
	const query = `
DELETE FROM public.blocks
WHERE blocker_id = $1::uuid AND blocked_id = $2::uuid;`

	tag, err := r.db.Exec(ctx, query, blockerID, blockedID)
	if err != nil {
		return false, fmt.Errorf("failed to unblock user: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *Repository) GetBlockedUsers(ctx context.Context, blockerID string, limit int, cursorTime *time.Time, cursorID string) ([]*UserDetail, error) {
	var rows pgx.Rows
	var err error

	if cursorTime != nil && cursorID != "" {
		const query = `
SELECT u.id, u.username, u.email, u.display_name, u.bio, u.cover_color, u.cover_asset_id,
       ca.storage_key, u.birthdate, u.avatar_asset_id,
       aa.storage_key, u.role, u.follower_count, u.following_count,
       u.created_at, b.created_at
FROM public.blocks b
JOIN public.users u ON u.id = b.blocked_id
LEFT JOIN public.assets aa ON aa.id = u.avatar_asset_id
LEFT JOIN public.assets ca ON ca.id = u.cover_asset_id
WHERE b.blocker_id = $1::uuid
  AND u.deleted_at IS NULL
  AND (b.created_at, b.blocked_id) < ($2, $3::uuid)
ORDER BY b.created_at DESC, b.blocked_id DESC
LIMIT $4;`
		rows, err = r.db.Query(ctx, query, blockerID, *cursorTime, cursorID, limit)
	} else {
		const query = `
SELECT u.id, u.username, u.email, u.display_name, u.bio, u.cover_color, u.cover_asset_id,
       ca.storage_key, u.birthdate, u.avatar_asset_id,
       aa.storage_key, u.role, u.follower_count, u.following_count,
       u.created_at, b.created_at
FROM public.blocks b
JOIN public.users u ON u.id = b.blocked_id
LEFT JOIN public.assets aa ON aa.id = u.avatar_asset_id
LEFT JOIN public.assets ca ON ca.id = u.cover_asset_id
WHERE b.blocker_id = $1::uuid
  AND u.deleted_at IS NULL
ORDER BY b.created_at DESC, b.blocked_id DESC
LIMIT $2;`
		rows, err = r.db.Query(ctx, query, blockerID, limit)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to query blocked users: %w", err)
	}
	defer rows.Close()

	var users []*UserDetail
	for rows.Next() {
		var u UserDetail
		var edgeTime time.Time
		if err := rows.Scan(
			&u.ID,
			&u.Username,
			&u.Email,
			&u.DisplayName,
			&u.Bio,
			&u.CoverColor,
			&u.CoverAssetID,
			&u.CoverStorageKey,
			&u.Birthdate,
			&u.AvatarAssetID,
			&u.AvatarStorageKey,
			&u.Role,
			&u.FollowerCount,
			&u.FollowingCount,
			&u.CreatedAt,
			&edgeTime,
		); err != nil {
			return nil, fmt.Errorf("failed to scan blocked user: %w", err)
		}
		u.EdgeCreatedAt = &edgeTime
		users = append(users, &u)
	}
	return users, rows.Err()
}

func (r *Repository) CreateFeedback(ctx context.Context, userID *string, category, message string) (*FeedbackItem, error) {
	var userArg any
	if userID != nil && *userID != "" {
		userArg = *userID
	}

	const query = `
INSERT INTO public.feedback (user_id, category, message)
VALUES ($1::uuid, $2, $3)
RETURNING id, user_id, category, message, created_at;`

	var item FeedbackItem
	if err := r.db.QueryRow(ctx, query, userArg, category, message).Scan(
		&item.ID,
		&item.UserID,
		&item.Category,
		&item.Message,
		&item.CreatedAt,
	); err != nil {
		return nil, fmt.Errorf("failed to create feedback: %w", err)
	}
	return &item, nil
}

func (r *Repository) AddHistory(ctx context.Context, userID, action string, entityType, entityID *string, metadata map[string]any) (*HistoryItem, error) {
	if metadata == nil {
		metadata = map[string]any{}
	}
	metaBytes, err := json.Marshal(metadata)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal history metadata: %w", err)
	}

	var entityTypeArg any
	if entityType != nil && *entityType != "" {
		entityTypeArg = *entityType
	}
	var entityIDArg any
	if entityID != nil && *entityID != "" {
		entityIDArg = *entityID
	}

	const query = `
INSERT INTO public.user_history (user_id, action, entity_type, entity_id, metadata)
VALUES ($1::uuid, $2, $3, $4::uuid, $5::jsonb)
RETURNING id, user_id, action, entity_type, entity_id, metadata, created_at;`

	var item HistoryItem
	var rawMeta []byte
	if err := r.db.QueryRow(ctx, query, userID, action, entityTypeArg, entityIDArg, string(metaBytes)).Scan(
		&item.ID,
		&item.UserID,
		&item.Action,
		&item.EntityType,
		&item.EntityID,
		&rawMeta,
		&item.CreatedAt,
	); err != nil {
		return nil, fmt.Errorf("failed to insert user history: %w", err)
	}

	item.Metadata = map[string]any{}
	if len(rawMeta) > 0 {
		_ = json.Unmarshal(rawMeta, &item.Metadata)
	}
	return &item, nil
}

func (r *Repository) GetUserHistory(ctx context.Context, userID string, limit int, cursorTime *time.Time, cursorID string) ([]*HistoryItem, error) {
	var rows pgx.Rows
	var err error

	if cursorTime != nil && cursorID != "" {
		const query = `
SELECT id, user_id, action, entity_type, entity_id, metadata, created_at
FROM public.user_history
WHERE user_id = $1::uuid
  AND (created_at, id) < ($2, $3::uuid)
ORDER BY created_at DESC, id DESC
LIMIT $4;`
		rows, err = r.db.Query(ctx, query, userID, *cursorTime, cursorID, limit)
	} else {
		const query = `
SELECT id, user_id, action, entity_type, entity_id, metadata, created_at
FROM public.user_history
WHERE user_id = $1::uuid
ORDER BY created_at DESC, id DESC
LIMIT $2;`
		rows, err = r.db.Query(ctx, query, userID, limit)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to query user history: %w", err)
	}
	defer rows.Close()

	var items []*HistoryItem
	for rows.Next() {
		var item HistoryItem
		var rawMeta []byte
		if err := rows.Scan(
			&item.ID,
			&item.UserID,
			&item.Action,
			&item.EntityType,
			&item.EntityID,
			&rawMeta,
			&item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan user history row: %w", err)
		}
		item.Metadata = map[string]any{}
		if len(rawMeta) > 0 {
			_ = json.Unmarshal(rawMeta, &item.Metadata)
		}
		items = append(items, &item)
	}
	return items, rows.Err()
}

func (r *Repository) ClearUserHistory(ctx context.Context, userID string) (int64, error) {
	const query = `DELETE FROM public.user_history WHERE user_id = $1::uuid;`
	tag, err := r.db.Exec(ctx, query, userID)
	if err != nil {
		return 0, fmt.Errorf("failed to clear user history: %w", err)
	}
	return tag.RowsAffected(), nil
}
