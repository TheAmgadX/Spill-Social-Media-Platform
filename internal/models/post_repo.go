package models

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Post struct {
	ID                 string
	AuthorID           string
	Body               string
	RepostedFromPostID *string
	LikeCount          int
	CommentCount       int
	ShareCount         int
	CreatedAt          time.Time
	EditedAt           *time.Time
	DeletedAt          *time.Time
}

type PostAssetInfo struct {
	ID         string
	StorageKey string
	MimeType   string
	SizeBytes  int64
	Status     string
	Position   int
}

type PostDetail struct {
	Post
	AuthorUsername         string
	AuthorDisplayName      string
	AuthorAvatarStorageKey *string
	AuthorRole             string
	AuthorFollowerCount    int
	AuthorFollowingCount   int
	AuthorCreatedAt        time.Time
	Assets                 []PostAssetInfo
	Liked                  *bool
	RepostedFromPost       *PostDetail
}

type TriggerError struct {
	Message string
}

func (e *TriggerError) Error() string {
	return e.Message
}

// CreatePost inserts a post and its post_assets rows in a single transaction.
func (r *Repository) CreatePost(ctx context.Context, authorID, body string, assetIDs []string) (*PostDetail, error) {
	return r.createPostWithRepost(ctx, authorID, body, assetIDs, nil)
}

// CreateRepost inserts a new post referencing originalPostID and its optional post_assets rows.
func (r *Repository) CreateRepost(ctx context.Context, authorID, originalPostID, body string, assetIDs []string) (*PostDetail, error) {
	if _, err := r.GetPostByID(ctx, originalPostID, nil); err != nil {
		return nil, err
	}
	return r.createPostWithRepost(ctx, authorID, body, assetIDs, &originalPostID)
}

func (r *Repository) createPostWithRepost(ctx context.Context, authorID, body string, assetIDs []string, repostedFromPostID *string) (*PostDetail, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin post transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	var authorActive bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.users WHERE id = $1 AND deleted_at IS NULL);`, authorID).Scan(&authorActive); err != nil {
		return nil, fmt.Errorf("failed to verify active author: %w", err)
	}
	if !authorActive {
		return nil, &TriggerError{Message: "author does not exist"}
	}

	var p Post
	insertPostQuery := `
INSERT INTO public.posts (id, author_id, body, reposted_from_post_id, created_at)
VALUES (gen_random_uuid(), $1, $2, $3::uuid, now())
RETURNING id, author_id, body, reposted_from_post_id, like_count, comment_count, share_count, created_at;`

	err = tx.QueryRow(ctx, insertPostQuery, authorID, body, repostedFromPostID).Scan(
		&p.ID,
		&p.AuthorID,
		&p.Body,
		&p.RepostedFromPostID,
		&p.LikeCount,
		&p.CommentCount,
		&p.ShareCount,
		&p.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			if pgErr.Code == "P0001" {
				return nil, &TriggerError{Message: pgErr.Message}
			}
			if pgErr.Code == "23503" { // foreign_key_violation (missing author)
				return nil, &TriggerError{Message: "author does not exist"}
			}
		}
		return nil, fmt.Errorf("failed to insert post: %w", err)
	}

	for pos, assetID := range assetIDs {
		insertAssetQuery := `
INSERT INTO public.post_assets (post_id, asset_id, position, created_at)
VALUES ($1, $2, $3, now());`
		_, err := tx.Exec(ctx, insertAssetQuery, p.ID, assetID, pos)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) {
				if pgErr.Code == "P0001" {
					return nil, &TriggerError{Message: pgErr.Message}
				}
				if pgErr.Code == "23514" { // check_violation (e.g. position > 3)
					return nil, &TriggerError{Message: "posts cannot have more than 4 images"}
				}
				if pgErr.Code == "23503" { // foreign_key_violation (missing/non-existent asset)
					return nil, &TriggerError{Message: fmt.Sprintf("asset %s does not exist or is not available", assetID)}
				}
				if pgErr.Code == "23505" { // unique_violation (asset already attached to a post)
					return nil, &TriggerError{Message: fmt.Sprintf("asset %s is already attached to another post", assetID)}
				}
			}
			return nil, fmt.Errorf("failed to attach asset %s: %w", assetID, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit post transaction: %w", err)
	}

	return r.GetPostByID(ctx, p.ID, &authorID)
}

// GetPostByID fetches a single non-deleted post by ID.
func (r *Repository) GetPostByID(ctx context.Context, id string, currentUserID *string) (*PostDetail, error) {
	query := `
SELECT p.id, p.author_id, p.body, p.reposted_from_post_id, p.like_count, p.comment_count, p.share_count, p.created_at, p.edited_at,
       u.username, u.display_name, a_u.storage_key, u.role, u.follower_count, u.following_count, u.created_at,
       CASE WHEN $2::uuid IS NOT NULL THEN
         EXISTS (SELECT 1 FROM public.likes l WHERE l.user_id = $2::uuid AND l.post_id = p.id)
       ELSE NULL END AS liked
FROM public.posts p
JOIN public.users u ON u.id = p.author_id
LEFT JOIN public.assets a_u ON a_u.id = u.avatar_asset_id
WHERE p.id = $1 AND p.deleted_at IS NULL AND u.deleted_at IS NULL;`

	var p PostDetail
	err := r.db.QueryRow(ctx, query, id, currentUserID).Scan(
		&p.ID,
		&p.AuthorID,
		&p.Body,
		&p.RepostedFromPostID,
		&p.LikeCount,
		&p.CommentCount,
		&p.ShareCount,
		&p.CreatedAt,
		&p.EditedAt,
		&p.AuthorUsername,
		&p.AuthorDisplayName,
		&p.AuthorAvatarStorageKey,
		&p.AuthorRole,
		&p.AuthorFollowerCount,
		&p.AuthorFollowingCount,
		&p.AuthorCreatedAt,
		&p.Liked,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to get post by id: %w", err)
	}

	assets, err := r.getAssetsForPosts(ctx, []string{p.ID})
	if err != nil {
		return nil, err
	}
	p.Assets = assets[p.ID]
	if p.Assets == nil {
		p.Assets = []PostAssetInfo{}
	}

	if err := r.hydrateRepostedFromPosts(ctx, []*PostDetail{&p}, currentUserID); err != nil {
		return nil, err
	}

	return &p, nil
}

// GetDeletedPostByID fetches a single soft-deleted post by ID.
func (r *Repository) GetDeletedPostByID(ctx context.Context, id string) (*PostDetail, error) {
	query := `
SELECT p.id, p.author_id, p.body, p.reposted_from_post_id, p.like_count, p.comment_count, p.share_count, p.created_at, p.edited_at, p.deleted_at,
       u.username, u.display_name, a_u.storage_key, u.role, u.follower_count, u.following_count, u.created_at
FROM public.posts p
JOIN public.users u ON u.id = p.author_id
LEFT JOIN public.assets a_u ON a_u.id = u.avatar_asset_id
WHERE p.id = $1 AND p.deleted_at IS NOT NULL;`

	var p PostDetail
	err := r.db.QueryRow(ctx, query, id).Scan(
		&p.ID,
		&p.AuthorID,
		&p.Body,
		&p.RepostedFromPostID,
		&p.LikeCount,
		&p.CommentCount,
		&p.ShareCount,
		&p.CreatedAt,
		&p.EditedAt,
		&p.DeletedAt,
		&p.AuthorUsername,
		&p.AuthorDisplayName,
		&p.AuthorAvatarStorageKey,
		&p.AuthorRole,
		&p.AuthorFollowerCount,
		&p.AuthorFollowingCount,
		&p.AuthorCreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to get deleted post by id: %w", err)
	}

	assets, err := r.getAssetsForPosts(ctx, []string{p.ID})
	if err != nil {
		return nil, err
	}
	p.Assets = assets[p.ID]
	if p.Assets == nil {
		p.Assets = []PostAssetInfo{}
	}

	return &p, nil
}

// RestorePost restores a soft-deleted post by clearing deleted_at.
func (r *Repository) RestorePost(ctx context.Context, id string, currentUserID *string) (*PostDetail, error) {
	query := `
UPDATE public.posts
SET deleted_at = NULL
WHERE id = $1 AND deleted_at IS NOT NULL
RETURNING id;`

	var restoredID string
	if err := r.db.QueryRow(ctx, query, id).Scan(&restoredID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to restore post: %w", err)
	}

	return r.GetPostByID(ctx, restoredID, currentUserID)
}

// GetDeletedPostsByUser returns soft-deleted posts written by userID using keyset pagination.
func (r *Repository) GetDeletedPostsByUser(ctx context.Context, userID string, limit int, cursorTime *time.Time, cursorID string) ([]*PostDetail, error) {
	var query string
	var rows pgx.Rows
	var err error

	if cursorTime != nil && cursorID != "" {
		query = `
SELECT p.id, p.author_id, p.body, p.reposted_from_post_id, p.like_count, p.comment_count, p.share_count, p.created_at, p.edited_at, p.deleted_at,
       u.username, u.display_name, a_u.storage_key, u.role, u.follower_count, u.following_count, u.created_at,
       EXISTS (SELECT 1 FROM public.likes l WHERE l.user_id = $1::uuid AND l.post_id = p.id) AS liked
FROM public.posts p
JOIN public.users u ON u.id = p.author_id
LEFT JOIN public.assets a_u ON a_u.id = u.avatar_asset_id
WHERE p.author_id = $1::uuid
  AND p.deleted_at IS NOT NULL
  AND (p.created_at, p.id) < ($2, $3::uuid)
ORDER BY p.created_at DESC, p.id DESC
LIMIT $4;`
		rows, err = r.db.Query(ctx, query, userID, *cursorTime, cursorID, limit)
	} else {
		query = `
SELECT p.id, p.author_id, p.body, p.reposted_from_post_id, p.like_count, p.comment_count, p.share_count, p.created_at, p.edited_at, p.deleted_at,
       u.username, u.display_name, a_u.storage_key, u.role, u.follower_count, u.following_count, u.created_at,
       EXISTS (SELECT 1 FROM public.likes l WHERE l.user_id = $1::uuid AND l.post_id = p.id) AS liked
FROM public.posts p
JOIN public.users u ON u.id = p.author_id
LEFT JOIN public.assets a_u ON a_u.id = u.avatar_asset_id
WHERE p.author_id = $1::uuid
  AND p.deleted_at IS NOT NULL
ORDER BY p.created_at DESC, p.id DESC
LIMIT $2;`
		rows, err = r.db.Query(ctx, query, userID, limit)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to query deleted posts: %w", err)
	}
	defer rows.Close()

	var posts []*PostDetail
	var postIDs []string

	for rows.Next() {
		var p PostDetail
		if err := rows.Scan(
			&p.ID,
			&p.AuthorID,
			&p.Body,
			&p.RepostedFromPostID,
			&p.LikeCount,
			&p.CommentCount,
			&p.ShareCount,
			&p.CreatedAt,
			&p.EditedAt,
			&p.DeletedAt,
			&p.AuthorUsername,
			&p.AuthorDisplayName,
			&p.AuthorAvatarStorageKey,
			&p.AuthorRole,
			&p.AuthorFollowerCount,
			&p.AuthorFollowingCount,
			&p.AuthorCreatedAt,
			&p.Liked,
		); err != nil {
			return nil, fmt.Errorf("failed to scan deleted post detail: %w", err)
		}
		p.Assets = []PostAssetInfo{}
		posts = append(posts, &p)
		postIDs = append(postIDs, p.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(postIDs) > 0 {
		assetsMap, err := r.getAssetsForPosts(ctx, postIDs)
		if err != nil {
			return nil, err
		}
		for _, p := range posts {
			if a, ok := assetsMap[p.ID]; ok {
				p.Assets = a
			}
		}
	}

	return posts, nil
}

// HidePost idempotently hides a post from userID's feed.
func (r *Repository) HidePost(ctx context.Context, userID, postID string) error {
	query := `
INSERT INTO public.hidden_posts (user_id, post_id, created_at)
VALUES ($1::uuid, $2::uuid, now())
ON CONFLICT (user_id, post_id) DO NOTHING;`
	if _, err := r.db.Exec(ctx, query, userID, postID); err != nil {
		return fmt.Errorf("failed to hide post: %w", err)
	}
	return nil
}

// UnhidePost idempotently unhides a post for userID.
func (r *Repository) UnhidePost(ctx context.Context, userID, postID string) error {
	query := `DELETE FROM public.hidden_posts WHERE user_id = $1::uuid AND post_id = $2::uuid;`
	if _, err := r.db.Exec(ctx, query, userID, postID); err != nil {
		return fmt.Errorf("failed to unhide post: %w", err)
	}
	return nil
}

// GetHiddenPosts returns posts hidden by userID using keyset pagination on hidden_posts.created_at DESC, hp.post_id DESC.
func (r *Repository) GetHiddenPosts(ctx context.Context, userID string, limit int, cursorTime *time.Time, cursorPostID string) ([]*PostDetail, []time.Time, error) {
	var query string
	var rows pgx.Rows
	var err error

	if cursorTime != nil && cursorPostID != "" {
		query = `
SELECT p.id, p.author_id, p.body, p.reposted_from_post_id, p.like_count, p.comment_count, p.share_count, p.created_at, p.edited_at, p.deleted_at,
       u.username, u.display_name, a_u.storage_key, u.role, u.follower_count, u.following_count, u.created_at,
       EXISTS (SELECT 1 FROM public.likes l WHERE l.user_id = $1::uuid AND l.post_id = p.id) AS liked,
       hp.created_at AS hidden_at
FROM public.hidden_posts hp
JOIN public.posts p ON p.id = hp.post_id
JOIN public.users u ON u.id = p.author_id
LEFT JOIN public.assets a_u ON a_u.id = u.avatar_asset_id
WHERE hp.user_id = $1::uuid
  AND p.deleted_at IS NULL
  AND u.deleted_at IS NULL
  AND (hp.created_at, hp.post_id) < ($2, $3::uuid)
ORDER BY hp.created_at DESC, hp.post_id DESC
LIMIT $4;`
		rows, err = r.db.Query(ctx, query, userID, *cursorTime, cursorPostID, limit)
	} else {
		query = `
SELECT p.id, p.author_id, p.body, p.reposted_from_post_id, p.like_count, p.comment_count, p.share_count, p.created_at, p.edited_at, p.deleted_at,
       u.username, u.display_name, a_u.storage_key, u.role, u.follower_count, u.following_count, u.created_at,
       EXISTS (SELECT 1 FROM public.likes l WHERE l.user_id = $1::uuid AND l.post_id = p.id) AS liked,
       hp.created_at AS hidden_at
FROM public.hidden_posts hp
JOIN public.posts p ON p.id = hp.post_id
JOIN public.users u ON u.id = p.author_id
LEFT JOIN public.assets a_u ON a_u.id = u.avatar_asset_id
WHERE hp.user_id = $1::uuid
  AND p.deleted_at IS NULL
  AND u.deleted_at IS NULL
ORDER BY hp.created_at DESC, hp.post_id DESC
LIMIT $2;`
		rows, err = r.db.Query(ctx, query, userID, limit)
	}

	if err != nil {
		return nil, nil, fmt.Errorf("failed to query hidden posts: %w", err)
	}
	defer rows.Close()

	var posts []*PostDetail
	var hiddenTimes []time.Time
	var postIDs []string

	for rows.Next() {
		var p PostDetail
		var hiddenAt time.Time
		if err := rows.Scan(
			&p.ID,
			&p.AuthorID,
			&p.Body,
			&p.RepostedFromPostID,
			&p.LikeCount,
			&p.CommentCount,
			&p.ShareCount,
			&p.CreatedAt,
			&p.EditedAt,
			&p.DeletedAt,
			&p.AuthorUsername,
			&p.AuthorDisplayName,
			&p.AuthorAvatarStorageKey,
			&p.AuthorRole,
			&p.AuthorFollowerCount,
			&p.AuthorFollowingCount,
			&p.AuthorCreatedAt,
			&p.Liked,
			&hiddenAt,
		); err != nil {
			return nil, nil, fmt.Errorf("failed to scan hidden post detail: %w", err)
		}
		p.Assets = []PostAssetInfo{}
		posts = append(posts, &p)
		hiddenTimes = append(hiddenTimes, hiddenAt)
		postIDs = append(postIDs, p.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	if len(postIDs) > 0 {
		assetsMap, err := r.getAssetsForPosts(ctx, postIDs)
		if err != nil {
			return nil, nil, err
		}
		for _, p := range posts {
			if a, ok := assetsMap[p.ID]; ok {
				p.Assets = a
			}
		}
		if err := r.hydrateRepostedFromPosts(ctx, posts, &userID); err != nil {
			return nil, nil, err
		}
	}

	return posts, hiddenTimes, nil
}

// UpdatePost updates the body of a non-deleted post.
func (r *Repository) UpdatePost(ctx context.Context, id, body string) (*Post, error) {
	query := `
UPDATE public.posts
SET body = $2, edited_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, author_id, body, reposted_from_post_id, like_count, comment_count, share_count, created_at, edited_at;`

	var p Post
	err := r.db.QueryRow(ctx, query, id, body).Scan(
		&p.ID,
		&p.AuthorID,
		&p.Body,
		&p.RepostedFromPostID,
		&p.LikeCount,
		&p.CommentCount,
		&p.ShareCount,
		&p.CreatedAt,
		&p.EditedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to update post: %w", err)
	}
	return &p, nil
}

// SoftDeletePost marks a post as soft-deleted.
func (r *Repository) SoftDeletePost(ctx context.Context, id string) error {
	query := `UPDATE public.posts SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL;`
	tag, err := r.db.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to soft delete post: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SoftDeleteRepostsByUserAndOriginalPost soft-deletes active reposts created by userID for originalPostID
// and returns the soft-deleted repost post IDs.
func (r *Repository) SoftDeleteRepostsByUserAndOriginalPost(ctx context.Context, userID, originalPostID string) ([]string, error) {
	const query = `
UPDATE public.posts
SET deleted_at = now()
WHERE author_id = $1::uuid
  AND reposted_from_post_id = $2::uuid
  AND deleted_at IS NULL
RETURNING id;`

	rows, err := r.db.Query(ctx, query, userID, originalPostID)
	if err != nil {
		return nil, fmt.Errorf("failed to soft delete reposts: %w", err)
	}
	defer rows.Close()

	var deletedIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan deleted repost id: %w", err)
		}
		deletedIDs = append(deletedIDs, id)
	}
	return deletedIDs, rows.Err()
}

// GetFeed returns posts from followed authors using keyset pagination, excluding hidden posts.
func (r *Repository) GetFeed(ctx context.Context, userID string, limit int, cursorTime *time.Time, cursorID string) ([]*PostDetail, error) {
	var query string
	var rows pgx.Rows
	var err error

	if cursorTime != nil && cursorID != "" {
		query = `
SELECT p.id, p.author_id, p.body, p.reposted_from_post_id, p.like_count, p.comment_count, p.share_count, p.created_at, p.edited_at,
       u.username, u.display_name, a_u.storage_key, u.role, u.follower_count, u.following_count, u.created_at,
       EXISTS (SELECT 1 FROM public.likes l WHERE l.user_id = $1::uuid AND l.post_id = p.id) AS liked
FROM public.posts p
JOIN public.follows f ON f.followee_id = p.author_id
JOIN public.users u ON u.id = p.author_id
LEFT JOIN public.assets a_u ON a_u.id = u.avatar_asset_id
WHERE f.follower_id = $1::uuid
  AND p.deleted_at IS NULL
  AND u.deleted_at IS NULL
  AND NOT EXISTS (
    SELECT 1 FROM public.hidden_posts hp
    WHERE hp.user_id = $1::uuid AND hp.post_id = p.id
  )
  AND (p.created_at, p.id) < ($2, $3::uuid)
ORDER BY p.created_at DESC, p.id DESC
LIMIT $4;`
		rows, err = r.db.Query(ctx, query, userID, *cursorTime, cursorID, limit)
	} else {
		query = `
SELECT p.id, p.author_id, p.body, p.reposted_from_post_id, p.like_count, p.comment_count, p.share_count, p.created_at, p.edited_at,
       u.username, u.display_name, a_u.storage_key, u.role, u.follower_count, u.following_count, u.created_at,
       EXISTS (SELECT 1 FROM public.likes l WHERE l.user_id = $1::uuid AND l.post_id = p.id) AS liked
FROM public.posts p
JOIN public.follows f ON f.followee_id = p.author_id
JOIN public.users u ON u.id = p.author_id
LEFT JOIN public.assets a_u ON a_u.id = u.avatar_asset_id
WHERE f.follower_id = $1::uuid
  AND p.deleted_at IS NULL
  AND u.deleted_at IS NULL
  AND NOT EXISTS (
    SELECT 1 FROM public.hidden_posts hp
    WHERE hp.user_id = $1::uuid AND hp.post_id = p.id
  )
ORDER BY p.created_at DESC, p.id DESC
LIMIT $2;`
		rows, err = r.db.Query(ctx, query, userID, limit)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to query feed: %w", err)
	}
	defer rows.Close()

	return r.scanPostDetails(ctx, rows, &userID)
}

// GetUserPosts returns posts written by a specific user using keyset pagination.
func (r *Repository) GetUserPosts(ctx context.Context, targetUserID string, currentUserID *string, limit int, cursorTime *time.Time, cursorID string) ([]*PostDetail, error) {
	var query string
	var rows pgx.Rows
	var err error

	if cursorTime != nil && cursorID != "" {
		query = `
SELECT p.id, p.author_id, p.body, p.reposted_from_post_id, p.like_count, p.comment_count, p.share_count, p.created_at, p.edited_at,
       u.username, u.display_name, a_u.storage_key, u.role, u.follower_count, u.following_count, u.created_at,
       CASE WHEN $2::uuid IS NOT NULL THEN
         EXISTS (SELECT 1 FROM public.likes l WHERE l.user_id = $2::uuid AND l.post_id = p.id)
       ELSE NULL END AS liked
FROM public.posts p
JOIN public.users u ON u.id = p.author_id
LEFT JOIN public.assets a_u ON a_u.id = u.avatar_asset_id
WHERE p.author_id = $1::uuid
  AND p.deleted_at IS NULL
  AND u.deleted_at IS NULL
  AND (p.created_at, p.id) < ($3, $4::uuid)
ORDER BY p.created_at DESC, p.id DESC
LIMIT $5;`
		rows, err = r.db.Query(ctx, query, targetUserID, currentUserID, *cursorTime, cursorID, limit)
	} else {
		query = `
SELECT p.id, p.author_id, p.body, p.reposted_from_post_id, p.like_count, p.comment_count, p.share_count, p.created_at, p.edited_at,
       u.username, u.display_name, a_u.storage_key, u.role, u.follower_count, u.following_count, u.created_at,
       CASE WHEN $2::uuid IS NOT NULL THEN
         EXISTS (SELECT 1 FROM public.likes l WHERE l.user_id = $2::uuid AND l.post_id = p.id)
       ELSE NULL END AS liked
FROM public.posts p
JOIN public.users u ON u.id = p.author_id
LEFT JOIN public.assets a_u ON a_u.id = u.avatar_asset_id
WHERE p.author_id = $1::uuid
  AND p.deleted_at IS NULL
  AND u.deleted_at IS NULL
ORDER BY p.created_at DESC, p.id DESC
LIMIT $3;`
		rows, err = r.db.Query(ctx, query, targetUserID, currentUserID, limit)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to query user posts: %w", err)
	}
	defer rows.Close()

	return r.scanPostDetails(ctx, rows, currentUserID)
}

func (r *Repository) scanPostDetails(ctx context.Context, rows pgx.Rows, currentUserID *string) ([]*PostDetail, error) {
	var posts []*PostDetail
	var postIDs []string

	for rows.Next() {
		var p PostDetail
		if err := rows.Scan(
			&p.ID,
			&p.AuthorID,
			&p.Body,
			&p.RepostedFromPostID,
			&p.LikeCount,
			&p.CommentCount,
			&p.ShareCount,
			&p.CreatedAt,
			&p.EditedAt,
			&p.AuthorUsername,
			&p.AuthorDisplayName,
			&p.AuthorAvatarStorageKey,
			&p.AuthorRole,
			&p.AuthorFollowerCount,
			&p.AuthorFollowingCount,
			&p.AuthorCreatedAt,
			&p.Liked,
		); err != nil {
			return nil, fmt.Errorf("failed to scan post detail: %w", err)
		}
		p.Assets = []PostAssetInfo{}
		posts = append(posts, &p)
		postIDs = append(postIDs, p.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(postIDs) > 0 {
		assetsMap, err := r.getAssetsForPosts(ctx, postIDs)
		if err != nil {
			return nil, err
		}
		for _, p := range posts {
			if a, ok := assetsMap[p.ID]; ok {
				p.Assets = a
			}
		}
		if err := r.hydrateRepostedFromPosts(ctx, posts, currentUserID); err != nil {
			return nil, err
		}
	}

	return posts, nil
}

func (r *Repository) hydrateRepostedFromPosts(ctx context.Context, posts []*PostDetail, currentUserID *string) error {
	seen := make(map[string]struct{})
	var origIDs []string
	for _, p := range posts {
		if p.RepostedFromPostID != nil && *p.RepostedFromPostID != "" {
			if _, ok := seen[*p.RepostedFromPostID]; !ok {
				seen[*p.RepostedFromPostID] = struct{}{}
				origIDs = append(origIDs, *p.RepostedFromPostID)
			}
		}
	}
	if len(origIDs) == 0 {
		return nil
	}

	origPosts, err := r.GetPostsByIDs(ctx, origIDs, currentUserID)
	if err != nil {
		return err
	}
	byID := make(map[string]*PostDetail, len(origPosts))
	for _, op := range origPosts {
		byID[op.ID] = op
	}
	for _, p := range posts {
		if p.RepostedFromPostID != nil {
			if op, ok := byID[*p.RepostedFromPostID]; ok {
				p.RepostedFromPost = op
			}
		}
	}
	return nil
}

func (r *Repository) getAssetsForPosts(ctx context.Context, postIDs []string) (map[string][]PostAssetInfo, error) {
	query := `
SELECT pa.post_id, a.id, a.storage_key, a.mime_type, a.size_bytes, a.status, pa.position
FROM public.post_assets pa
JOIN public.assets a ON a.id = pa.asset_id
WHERE pa.post_id = ANY($1)
ORDER BY pa.post_id, pa.position ASC;`

	rows, err := r.db.Query(ctx, query, postIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to query assets for posts: %w", err)
	}
	defer rows.Close()

	res := make(map[string][]PostAssetInfo)
	for rows.Next() {
		var postID string
		var asset PostAssetInfo
		if err := rows.Scan(
			&postID,
			&asset.ID,
			&asset.StorageKey,
			&asset.MimeType,
			&asset.SizeBytes,
			&asset.Status,
			&asset.Position,
		); err != nil {
			return nil, fmt.Errorf("failed to scan post asset: %w", err)
		}
		res[postID] = append(res[postID], asset)
	}
	return res, rows.Err()
}
