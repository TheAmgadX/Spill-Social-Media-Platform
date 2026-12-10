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

type UserDetail struct {
	ID               string
	Username         string
	Email            string
	DisplayName      string
	Bio              *string
	CoverColor       *string
	CoverAssetID     *string
	CoverStorageKey  *string
	Birthdate        time.Time
	AvatarAssetID    *string
	AvatarStorageKey *string
	Role             string
	FollowerCount    int
	FollowingCount   int
	IsFollowing      bool
	IsFollowedBy     bool
	CreatedAt        time.Time
	DeletedAt        *time.Time
	EdgeCreatedAt    *time.Time // for paginated follow edges
}

type UpdateUserProfileParams struct {
	ID            string
	Username      *string
	DisplayName   *string
	Bio           *string
	ClearBio      bool
	CoverColor    *string
	CoverAssetID  *string
	ClearCover    bool
	AvatarAssetID *string
	ClearAvatar   bool
}

type AssetObjectRef struct {
	Bucket     string `json:"bucket"`
	StorageKey string `json:"storageKey"`
}

type PurgeUsersResult struct {
	DeletedUserIDs    []string         `json:"userIds"`
	DeletedPostIDs    []string         `json:"postIds"`
	DeletedCommentIDs []string         `json:"commentIds"`
	AssetsToDelete    []AssetObjectRef `json:"assets"`
}

// GetUserByUsername retrieves a public/private profile by username.
func (r *Repository) GetUserByUsername(ctx context.Context, username string) (*UserDetail, error) {
	query := `
SELECT u.id, u.username, u.email, u.display_name, u.bio, u.cover_color, u.cover_asset_id,
       ca.storage_key, u.birthdate, u.avatar_asset_id,
       aa.storage_key, u.role, u.follower_count, u.following_count, u.created_at
FROM public.users u
LEFT JOIN public.assets aa ON aa.id = u.avatar_asset_id
LEFT JOIN public.assets ca ON ca.id = u.cover_asset_id
WHERE u.username = $1 AND u.deleted_at IS NULL;`

	var u UserDetail
	err := r.db.QueryRow(ctx, query, username).Scan(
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
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to query user by username: %w", err)
	}
	return &u, nil
}

// GetUserByID retrieves an active user by UUID including avatar and cover storage keys.
func (r *Repository) GetUserByID(ctx context.Context, id string) (*UserDetail, error) {
	query := `
SELECT u.id, u.username, u.email, u.display_name, u.bio, u.cover_color, u.cover_asset_id,
       ca.storage_key, u.birthdate, u.avatar_asset_id,
       aa.storage_key, u.role, u.follower_count, u.following_count, u.created_at
FROM public.users u
LEFT JOIN public.assets aa ON aa.id = u.avatar_asset_id
LEFT JOIN public.assets ca ON ca.id = u.cover_asset_id
WHERE u.id = $1 AND u.deleted_at IS NULL;`

	var u UserDetail
	err := r.db.QueryRow(ctx, query, id).Scan(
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
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to query user by id: %w", err)
	}
	return &u, nil
}

// UpdateUserProfile updates username, display_name, bio, cover, and/or avatar.
func (r *Repository) UpdateUserProfile(ctx context.Context, params UpdateUserProfileParams) (*UserDetail, error) {
	query := `
UPDATE public.users
SET username = COALESCE($2, username),
    display_name = COALESCE($3, display_name),
    bio = CASE
      WHEN $4::boolean THEN NULL
      WHEN $5::text IS NOT NULL THEN $5::text
      ELSE bio
    END,
    cover_color = CASE
      WHEN $6::boolean THEN NULL
      WHEN $7::text IS NOT NULL THEN $7::text
      WHEN $8::uuid IS NOT NULL THEN NULL
      ELSE cover_color
    END,
    cover_asset_id = CASE
      WHEN $6::boolean THEN NULL
      WHEN $8::uuid IS NOT NULL THEN $8::uuid
      WHEN $7::text IS NOT NULL THEN NULL
      ELSE cover_asset_id
    END,
    avatar_asset_id = CASE
      WHEN $9::boolean THEN NULL
      WHEN $10::uuid IS NOT NULL THEN $10::uuid
      ELSE avatar_asset_id
    END
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, username, email, display_name, bio, cover_color, cover_asset_id, birthdate, avatar_asset_id, role, follower_count, following_count, created_at;`

	var u UserDetail
	err := r.db.QueryRow(
		ctx, query,
		params.ID,
		params.Username,
		params.DisplayName,
		params.ClearBio,
		params.Bio,
		params.ClearCover,
		params.CoverColor,
		params.CoverAssetID,
		params.ClearAvatar,
		params.AvatarAssetID,
	).Scan(
		&u.ID,
		&u.Username,
		&u.Email,
		&u.DisplayName,
		&u.Bio,
		&u.CoverColor,
		&u.CoverAssetID,
		&u.Birthdate,
		&u.AvatarAssetID,
		&u.Role,
		&u.FollowerCount,
		&u.FollowingCount,
		&u.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			if pgErr.Code == "23505" {
				return nil, ErrUsernameTaken
			}
			if pgErr.Code == "23503" {
				return nil, fmt.Errorf("foreign key validation error: %s", pgErr.Message)
			}
			if pgErr.Code == "23514" {
				return nil, fmt.Errorf("constraint validation error: %s", pgErr.Message)
			}
			if pgErr.Code == "P0001" {
				return nil, fmt.Errorf("trigger validation error: %s", pgErr.Message)
			}
			if pgErr.Code == "22P02" {
				return nil, fmt.Errorf("invalid uuid syntax: %s", pgErr.Message)
			}
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to update user profile: %w", err)
	}

	if u.AvatarAssetID != nil {
		if err := r.db.QueryRow(ctx, `SELECT storage_key FROM public.assets WHERE id = $1`, *u.AvatarAssetID).Scan(&u.AvatarStorageKey); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("failed to load avatar storage key: %w", err)
		}
	}
	if u.CoverAssetID != nil {
		if err := r.db.QueryRow(ctx, `SELECT storage_key FROM public.assets WHERE id = $1`, *u.CoverAssetID).Scan(&u.CoverStorageKey); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("failed to load cover storage key: %w", err)
		}
	}

	return &u, nil
}

// GetFollowers returns users following followeeID, ordered by edge created_at DESC, follower_id DESC,
// along with is_following and is_followed_by flags relative to currentUserID.
func (r *Repository) GetFollowers(ctx context.Context, followeeID, currentUserID string, limit int, cursorTime *time.Time, cursorID string) ([]*UserDetail, error) {
	var viewerArg any
	if currentUserID != "" {
		viewerArg = currentUserID
	}

	var query string
	var rows pgx.Rows
	var err error

	if cursorTime != nil && cursorID != "" {
		query = `
SELECT u.id, u.username, u.email, u.display_name, u.bio, u.cover_color, u.cover_asset_id,
       ca.storage_key, u.birthdate, u.avatar_asset_id,
       aa.storage_key, u.role, u.follower_count, u.following_count,
       CASE WHEN $1::uuid IS NULL THEN FALSE ELSE EXISTS (
           SELECT 1 FROM public.follows f_out
           WHERE f_out.follower_id = $1::uuid AND f_out.followee_id = u.id
       ) END AS is_following,
       CASE WHEN $1::uuid IS NULL THEN FALSE ELSE EXISTS (
           SELECT 1 FROM public.follows f_in
           WHERE f_in.follower_id = u.id AND f_in.followee_id = $1::uuid
       ) END AS is_followed_by,
       u.created_at, f.created_at
FROM public.follows f
JOIN public.users u ON u.id = f.follower_id
LEFT JOIN public.assets aa ON aa.id = u.avatar_asset_id
LEFT JOIN public.assets ca ON ca.id = u.cover_asset_id
WHERE f.followee_id = $2::uuid
  AND u.deleted_at IS NULL
  AND (f.created_at, f.follower_id) < ($3, $4::uuid)
ORDER BY f.created_at DESC, f.follower_id DESC
LIMIT $5;`
		rows, err = r.db.Query(ctx, query, viewerArg, followeeID, *cursorTime, cursorID, limit)
	} else {
		query = `
SELECT u.id, u.username, u.email, u.display_name, u.bio, u.cover_color, u.cover_asset_id,
       ca.storage_key, u.birthdate, u.avatar_asset_id,
       aa.storage_key, u.role, u.follower_count, u.following_count,
       CASE WHEN $1::uuid IS NULL THEN FALSE ELSE EXISTS (
           SELECT 1 FROM public.follows f_out
           WHERE f_out.follower_id = $1::uuid AND f_out.followee_id = u.id
       ) END AS is_following,
       CASE WHEN $1::uuid IS NULL THEN FALSE ELSE EXISTS (
           SELECT 1 FROM public.follows f_in
           WHERE f_in.follower_id = u.id AND f_in.followee_id = $1::uuid
       ) END AS is_followed_by,
       u.created_at, f.created_at
FROM public.follows f
JOIN public.users u ON u.id = f.follower_id
LEFT JOIN public.assets aa ON aa.id = u.avatar_asset_id
LEFT JOIN public.assets ca ON ca.id = u.cover_asset_id
WHERE f.followee_id = $2::uuid
  AND u.deleted_at IS NULL
ORDER BY f.created_at DESC, f.follower_id DESC
LIMIT $3;`
		rows, err = r.db.Query(ctx, query, viewerArg, followeeID, limit)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to query followers: %w", err)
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
			&u.IsFollowing,
			&u.IsFollowedBy,
			&u.CreatedAt,
			&edgeTime,
		); err != nil {
			return nil, fmt.Errorf("failed to scan follower row: %w", err)
		}
		u.EdgeCreatedAt = &edgeTime
		users = append(users, &u)
	}
	return users, rows.Err()
}

// GetFollowing returns users followed by followerID, ordered by edge created_at DESC, followee_id DESC,
// along with is_following and is_followed_by flags relative to currentUserID.
func (r *Repository) GetFollowing(ctx context.Context, followerID, currentUserID string, limit int, cursorTime *time.Time, cursorID string) ([]*UserDetail, error) {
	var viewerArg any
	if currentUserID != "" {
		viewerArg = currentUserID
	}

	var query string
	var rows pgx.Rows
	var err error

	if cursorTime != nil && cursorID != "" {
		query = `
SELECT u.id, u.username, u.email, u.display_name, u.bio, u.cover_color, u.cover_asset_id,
       ca.storage_key, u.birthdate, u.avatar_asset_id,
       aa.storage_key, u.role, u.follower_count, u.following_count,
       CASE WHEN $1::uuid IS NULL THEN FALSE ELSE EXISTS (
           SELECT 1 FROM public.follows f_out
           WHERE f_out.follower_id = $1::uuid AND f_out.followee_id = u.id
       ) END AS is_following,
       CASE WHEN $1::uuid IS NULL THEN FALSE ELSE EXISTS (
           SELECT 1 FROM public.follows f_in
           WHERE f_in.follower_id = u.id AND f_in.followee_id = $1::uuid
       ) END AS is_followed_by,
       u.created_at, f.created_at
FROM public.follows f
JOIN public.users u ON u.id = f.followee_id
LEFT JOIN public.assets aa ON aa.id = u.avatar_asset_id
LEFT JOIN public.assets ca ON ca.id = u.cover_asset_id
WHERE f.follower_id = $2::uuid
  AND u.deleted_at IS NULL
  AND (f.created_at, f.followee_id) < ($3, $4::uuid)
ORDER BY f.created_at DESC, f.followee_id DESC
LIMIT $5;`
		rows, err = r.db.Query(ctx, query, viewerArg, followerID, *cursorTime, cursorID, limit)
	} else {
		query = `
SELECT u.id, u.username, u.email, u.display_name, u.bio, u.cover_color, u.cover_asset_id,
       ca.storage_key, u.birthdate, u.avatar_asset_id,
       aa.storage_key, u.role, u.follower_count, u.following_count,
       CASE WHEN $1::uuid IS NULL THEN FALSE ELSE EXISTS (
           SELECT 1 FROM public.follows f_out
           WHERE f_out.follower_id = $1::uuid AND f_out.followee_id = u.id
       ) END AS is_following,
       CASE WHEN $1::uuid IS NULL THEN FALSE ELSE EXISTS (
           SELECT 1 FROM public.follows f_in
           WHERE f_in.follower_id = u.id AND f_in.followee_id = $1::uuid
       ) END AS is_followed_by,
       u.created_at, f.created_at
FROM public.follows f
JOIN public.users u ON u.id = f.followee_id
LEFT JOIN public.assets aa ON aa.id = u.avatar_asset_id
LEFT JOIN public.assets ca ON ca.id = u.cover_asset_id
WHERE f.follower_id = $2::uuid
  AND u.deleted_at IS NULL
ORDER BY f.created_at DESC, f.followee_id DESC
LIMIT $3;`
		rows, err = r.db.Query(ctx, query, viewerArg, followerID, limit)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to query following: %w", err)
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
			&u.IsFollowing,
			&u.IsFollowedBy,
			&u.CreatedAt,
			&edgeTime,
		); err != nil {
			return nil, fmt.Errorf("failed to scan following row: %w", err)
		}
		u.EdgeCreatedAt = &edgeTime
		users = append(users, &u)
	}
	return users, rows.Err()
}

// SoftDeleteUser marks an active user as soft-deleted and revokes all active refresh tokens atomically.
func (r *Repository) SoftDeleteUser(ctx context.Context, id string) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin soft delete user transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `UPDATE public.users SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL;`, id)
	if err != nil {
		return fmt.Errorf("failed to soft delete user: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	if _, err := tx.Exec(ctx, `UPDATE public.refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL;`, id); err != nil {
		return fmt.Errorf("failed to revoke refresh tokens on soft delete: %w", err)
	}

	return tx.Commit(ctx)
}

// PurgeDeletedUsers permanently deletes users whose deleted_at <= cutoff (up to limit per batch).
// PostgreSQL ON DELETE CASCADE removes all related rows (posts, comments, shares, follows, assets,
// post_assets, refresh_tokens) while preserving likes made by those users on other users' posts.
func (r *Repository) PurgeDeletedUsers(ctx context.Context, cutoff time.Time, limit int) (*PurgeUsersResult, error) {
	if limit <= 0 {
		limit = 100
	}

	const query = `
WITH expired AS (
	SELECT id, email
	FROM public.users
	WHERE deleted_at IS NOT NULL AND deleted_at <= $1
	ORDER BY deleted_at ASC
	LIMIT $2
	FOR UPDATE SKIP LOCKED
),
meta AS (
	SELECT
		coalesce((SELECT json_agg(id::text) FROM expired), '[]') AS user_ids,
		coalesce((SELECT json_agg(id::text) FROM public.posts WHERE author_id IN (SELECT id FROM expired)), '[]') AS post_ids,
		coalesce((SELECT json_agg(id::text) FROM public.comments WHERE author_id IN (SELECT id FROM expired) OR post_id IN (SELECT id FROM public.posts WHERE author_id IN (SELECT id FROM expired))), '[]') AS comment_ids,
		coalesce((SELECT json_agg(json_build_object('bucket', storage_bucket, 'storageKey', storage_key)) FROM public.assets WHERE owner_id IN (SELECT id FROM expired)), '[]') AS assets
),
del_codes AS (
	DELETE FROM public.login_codes
	WHERE email IN (SELECT email FROM expired)
),
del_users AS (
	DELETE FROM public.users
	WHERE id IN (SELECT id FROM expired)
)
SELECT json_build_object(
	'userIds', user_ids,
	'postIds', post_ids,
	'commentIds', comment_ids,
	'assets', assets
)::text
FROM meta;`

	var payload string
	if err := r.db.QueryRow(ctx, query, cutoff, limit).Scan(&payload); err != nil {
		return nil, fmt.Errorf("failed to purge deleted users: %w", err)
	}

	var res PurgeUsersResult
	if err := json.Unmarshal([]byte(payload), &res); err != nil {
		return nil, fmt.Errorf("failed to decode purge deleted users result: %w", err)
	}
	return &res, nil
}

// HistoryAction enumerates the allowed actions tracked in public.user_history.
type HistoryAction string

const (
	HistoryActionLike    HistoryAction = "like"
	HistoryActionComment HistoryAction = "comment"
	HistoryActionRepost  HistoryAction = "repost"
)

// IsValid reports whether a is one of the allowed history actions.
func (a HistoryAction) IsValid() bool {
	switch a {
	case HistoryActionLike, HistoryActionComment, HistoryActionRepost:
		return true
	default:
		return false
	}
}

type FeedbackItem struct {
	ID        string    `json:"id"`
	UserID    *string   `json:"userId,omitempty"`
	Category  string    `json:"category"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"createdAt"`
}

type HistoryItem struct {
	ID                      string         `json:"id"`
	UserID                  string         `json:"userId"`
	Action                  HistoryAction  `json:"action"`
	EntityType              *string        `json:"entityType,omitempty"`
	EntityID                *string        `json:"entityId,omitempty"`
	Metadata                map[string]any `json:"metadata"`
	TargetPostID            *string        `json:"postId,omitempty"`
	PostPreview             *string        `json:"postPreview,omitempty"`
	CommentPreview          *string        `json:"commentPreview,omitempty"`
	TargetAuthorUsername    *string        `json:"targetAuthorUsername,omitempty"`
	TargetAuthorDisplayName *string        `json:"targetAuthorDisplayName,omitempty"`
	CreatedAt               time.Time      `json:"createdAt"`
}

// BlockUser idempotently inserts a block edge. Returns whether a new row was inserted.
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

// UnblockUser deletes a block edge. Returns whether a row was deleted.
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

// GetBlockedUsers returns users blocked by blockerID using keyset pagination on b.created_at DESC, b.blocked_id DESC.
func (r *Repository) GetBlockedUsers(ctx context.Context, blockerID string, limit int, cursorTime *time.Time, cursorID string) ([]*UserDetail, error) {
	args := []any{blockerID}
	cursorClause := ""
	limitPlaceholder := "$2"
	if cursorTime != nil && cursorID != "" {
		args = append(args, *cursorTime, cursorID)
		cursorClause = "\n  AND (b.created_at, b.blocked_id) < ($2, $3::uuid)"
		limitPlaceholder = "$4"
	}
	args = append(args, limit)

	query := `
SELECT u.id, u.username, u.email, u.display_name, u.bio, u.cover_color, u.cover_asset_id,
       ca.storage_key, u.birthdate, u.avatar_asset_id,
       aa.storage_key, u.role, u.follower_count, u.following_count,
       u.created_at, b.created_at
FROM public.blocks b
JOIN public.users u ON u.id = b.blocked_id
LEFT JOIN public.assets aa ON aa.id = u.avatar_asset_id
LEFT JOIN public.assets ca ON ca.id = u.cover_asset_id
WHERE b.blocker_id = $1::uuid
  AND u.deleted_at IS NULL` + cursorClause + `
ORDER BY b.created_at DESC, b.blocked_id DESC
LIMIT ` + limitPlaceholder + `;`

	rows, err := r.db.Query(ctx, query, args...)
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

// CreateFeedback inserts a feedback submission, optionally tied to a user.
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

// AddHistory records an allowed user action (like, comment, repost) in public.user_history.
func (r *Repository) AddHistory(ctx context.Context, userID string, action HistoryAction, entityType, entityID *string, metadata map[string]any) (*HistoryItem, error) {
	if !action.IsValid() {
		return nil, fmt.Errorf("invalid history action: %q", action)
	}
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
VALUES ($1::uuid, $2::public.history_action, $3, $4::uuid, $5::jsonb)
RETURNING id, user_id, action::text, entity_type, entity_id, metadata, created_at;`

	var item HistoryItem
	var rawAction string
	var rawMeta []byte
	if err := r.db.QueryRow(ctx, query, userID, string(action), entityTypeArg, entityIDArg, string(metaBytes)).Scan(
		&item.ID,
		&item.UserID,
		&rawAction,
		&item.EntityType,
		&item.EntityID,
		&rawMeta,
		&item.CreatedAt,
	); err != nil {
		return nil, fmt.Errorf("failed to insert user history: %w", err)
	}
	item.Action = HistoryAction(rawAction)

	item.Metadata = map[string]any{}
	if len(rawMeta) > 0 {
		_ = json.Unmarshal(rawMeta, &item.Metadata)
	}
	return &item, nil
}

// DeleteHistoryByActionEntity removes matching action history entries when an underlying action
// (such as a like, comment, or repost) is undone/deleted.
func (r *Repository) DeleteHistoryByActionEntity(ctx context.Context, userID string, action HistoryAction, entityType, entityID string) (int64, error) {
	if !action.IsValid() {
		return 0, fmt.Errorf("invalid history action: %q", action)
	}

	const query = `
DELETE FROM public.user_history
WHERE user_id = $1::uuid
  AND action = $2::public.history_action
  AND entity_type = $3
  AND entity_id = $4::uuid;`

	tag, err := r.db.Exec(ctx, query, userID, string(action), entityType, entityID)
	if err != nil {
		return 0, fmt.Errorf("failed to delete user history entry: %w", err)
	}
	return tag.RowsAffected(), nil
}

// GetUserHistory returns keyset-paginated activity history entries for userID ordered newest-first.
func (r *Repository) GetUserHistory(ctx context.Context, userID string, limit int, cursorTime *time.Time, cursorID string) ([]*HistoryItem, error) {
	args := []any{userID}
	cursorClause := ""
	limitPlaceholder := "$2"
	if cursorTime != nil && cursorID != "" {
		args = append(args, *cursorTime, cursorID)
		cursorClause = "\n  AND (h.created_at, h.id) < ($2, $3::uuid)"
		limitPlaceholder = "$4"
	}
	args = append(args, limit)

	query := `
SELECT h.id, h.user_id, h.action::text, h.entity_type, h.entity_id, h.metadata, h.created_at,
       p.id AS target_post_id,
       CASE WHEN p.deleted_at IS NULL THEN p.body ELSE NULL END AS post_body,
       CASE WHEN c.deleted_at IS NULL THEN c.body ELSE NULL END AS comment_body,
       CASE WHEN u.deleted_at IS NULL THEN u.username ELSE NULL END AS target_author_username,
       CASE WHEN u.deleted_at IS NULL THEN u.display_name ELSE NULL END AS target_author_display_name
FROM public.user_history h
LEFT JOIN public.posts p ON p.id = COALESCE(
  CASE WHEN (h.metadata->>'postId') ~ '^[0-9a-fA-F-]{36}$' THEN (h.metadata->>'postId')::uuid END,
  CASE WHEN (h.metadata->>'repostedFromPostId') ~ '^[0-9a-fA-F-]{36}$' THEN (h.metadata->>'repostedFromPostId')::uuid END,
  CASE WHEN h.entity_type = 'post' THEN h.entity_id END
)
LEFT JOIN public.users u ON u.id = p.author_id
LEFT JOIN public.comments c ON h.entity_type = 'comment' AND c.id = h.entity_id
WHERE h.user_id = $1::uuid` + cursorClause + `
ORDER BY h.created_at DESC, h.id DESC
LIMIT ` + limitPlaceholder + `;`

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query user history: %w", err)
	}
	defer rows.Close()

	var items []*HistoryItem
	for rows.Next() {
		var item HistoryItem
		var rawAction string
		var rawMeta []byte
		if err := rows.Scan(
			&item.ID,
			&item.UserID,
			&rawAction,
			&item.EntityType,
			&item.EntityID,
			&rawMeta,
			&item.CreatedAt,
			&item.TargetPostID,
			&item.PostPreview,
			&item.CommentPreview,
			&item.TargetAuthorUsername,
			&item.TargetAuthorDisplayName,
		); err != nil {
			return nil, fmt.Errorf("failed to scan user history row: %w", err)
		}
		item.Action = HistoryAction(rawAction)
		item.Metadata = map[string]any{}
		if len(rawMeta) > 0 {
			_ = json.Unmarshal(rawMeta, &item.Metadata)
		}
		items = append(items, &item)
	}
	return items, rows.Err()
}

// ClearUserHistory deletes all history entries belonging to userID without affecting underlying actions.
func (r *Repository) ClearUserHistory(ctx context.Context, userID string) (int64, error) {
	const query = `DELETE FROM public.user_history WHERE user_id = $1::uuid;`
	tag, err := r.db.Exec(ctx, query, userID)
	if err != nil {
		return 0, fmt.Errorf("failed to clear user history: %w", err)
	}
	return tag.RowsAffected(), nil
}
