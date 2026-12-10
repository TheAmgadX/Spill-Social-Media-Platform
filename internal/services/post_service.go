package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/models"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/views"
	"github.com/jackc/pgx/v5/pgconn"
)

type PostRepository interface {
	GetUserByID(ctx context.Context, id string) (*models.UserDetail, error)
	CreatePost(ctx context.Context, authorID, body string, assetIDs []string) (*models.PostDetail, error)
	CreateRepost(ctx context.Context, authorID, originalPostID, body string, assetIDs []string) (*models.PostDetail, error)
	GetPostByID(ctx context.Context, id string, currentUserID *string) (*models.PostDetail, error)
	GetDeletedPostByID(ctx context.Context, id string) (*models.PostDetail, error)
	RestorePost(ctx context.Context, id string, currentUserID *string) (*models.PostDetail, error)
	GetDeletedPostsByUser(ctx context.Context, userID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.PostDetail, error)
	HidePost(ctx context.Context, userID, postID string) error
	UnhidePost(ctx context.Context, userID, postID string) error
	GetHiddenPosts(ctx context.Context, userID string, limit int, cursorTime *time.Time, cursorPostID string) ([]*models.PostDetail, []time.Time, error)
	UpdatePost(ctx context.Context, id, body string) (*models.Post, error)
	SoftDeletePost(ctx context.Context, id string) error
	SoftDeleteRepostsByUserAndOriginalPost(ctx context.Context, userID, originalPostID string) ([]string, error)
	GetFeed(ctx context.Context, userID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.PostDetail, error)
	GetUserPosts(ctx context.Context, targetUserID string, currentUserID *string, limit int, cursorTime *time.Time, cursorID string) ([]*models.PostDetail, error)
	LikePost(ctx context.Context, userID, postID string) (bool, error)
	UnlikePost(ctx context.Context, userID, postID string) (bool, error)
	CreateShare(ctx context.Context, userID, postID string, quote *string) (*models.Share, error)
	AddHistory(ctx context.Context, userID string, action models.HistoryAction, entityType, entityID *string, metadata map[string]any) (*models.HistoryItem, error)
	DeleteHistoryByActionEntity(ctx context.Context, userID string, action models.HistoryAction, entityType, entityID string) (int64, error)
}

type PostService struct {
	repo                 PostRepository
	storagePublicBaseURL string
	indexer              SearchIndexer
	notifications        NotificationRecorder
}

func NewPostService(repo PostRepository, storagePublicBaseURL string) *PostService {
	return &PostService{
		repo:                 repo,
		storagePublicBaseURL: storagePublicBaseURL,
	}
}

// SetIndexer attaches an optional SearchIndexer to sync post writes and deletes.
func (s *PostService) SetIndexer(indexer SearchIndexer) {
	s.indexer = indexer
}

// SetNotifications attaches an optional NotificationRecorder for like and repost events.
func (s *PostService) SetNotifications(recorder NotificationRecorder) {
	s.notifications = recorder
}

func (s *PostService) ToPostResponse(p *models.PostDetail) views.PostResponse {
	avatarURL := optionalAssetURL(s.storagePublicBaseURL, p.AuthorAvatarStorageKey)

	author := views.PublicUserResponse{
		ID:             p.AuthorID,
		Username:       p.AuthorUsername,
		DisplayName:    p.AuthorDisplayName,
		AvatarURL:      avatarURL,
		Role:           p.AuthorRole,
		FollowerCount:  p.AuthorFollowerCount,
		FollowingCount: p.AuthorFollowingCount,
		CreatedAt:      p.AuthorCreatedAt.Format(time.RFC3339),
	}

	var assets []views.AssetResponse
	for _, a := range p.Assets {
		assets = append(assets, views.AssetResponse{
			ID:        a.ID,
			URL:       formatAssetURL(s.storagePublicBaseURL, a.StorageKey),
			MimeType:  a.MimeType,
			SizeBytes: a.SizeBytes,
			Status:    a.Status,
		})
	}
	if assets == nil {
		assets = []views.AssetResponse{}
	}

	var repostedFromPost *views.PostResponse
	if p.RepostedFromPost != nil {
		orig := s.ToPostResponse(p.RepostedFromPost)
		repostedFromPost = &orig
	}

	return views.PostResponse{
		ID:                 p.ID,
		AuthorID:           p.AuthorID,
		Author:             &author,
		Body:               p.Body,
		Assets:             assets,
		RepostedFromPostID: p.RepostedFromPostID,
		RepostedFromPost:   repostedFromPost,
		LikeCount:          p.LikeCount,
		CommentCount:       p.CommentCount,
		ShareCount:         p.ShareCount,
		Liked:              p.Liked,
		CreatedAt:          p.CreatedAt.Format(time.RFC3339),
	}
}

func (s *PostService) CreatePost(ctx context.Context, authorID, body string, assetIDs []string) (*views.PostResponse, error) {
	cleanAuthorID, cleanBody, cleanAssetIDs, err := ValidateCreatePost(authorID, body, assetIDs)
	if err != nil {
		return nil, err
	}

	post, err := s.repo.CreatePost(ctx, cleanAuthorID, cleanBody, cleanAssetIDs)
	if err != nil {
		var trgErr *models.TriggerError
		if errors.As(err, &trgErr) {
			return nil, fmt.Errorf("%w: %s", ErrValidation, trgErr.Message)
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "P0001", "23503", "23505", "23514":
				return nil, fmt.Errorf("%w: %s", ErrValidation, pgErr.Message)
			}
		}
		return nil, err
	}

	runIndexHook(s.indexer, "index post "+post.ID, func(idxCtx context.Context) error {
		return s.indexer.IndexPost(idxCtx, post.ID, post.Body)
	})

	res := s.ToPostResponse(post)
	return &res, nil
}

// RepostPost creates a new post referencing originalPostID and records a 'repost' history entry.
func (s *PostService) RepostPost(ctx context.Context, authorID, originalPostID, body string, assetIDs []string) (*views.PostResponse, error) {
	cleanAuthorID, cleanOrigID, cleanBody, cleanAssetIDs, err := ValidateRepostPost(authorID, originalPostID, body, assetIDs)
	if err != nil {
		return nil, err
	}

	origPost, err := s.repo.GetPostByID(ctx, cleanOrigID, nil)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	repost, err := s.repo.CreateRepost(ctx, cleanAuthorID, cleanOrigID, cleanBody, cleanAssetIDs)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, ErrNotFound
		}
		var trgErr *models.TriggerError
		if errors.As(err, &trgErr) {
			return nil, fmt.Errorf("%w: %s", ErrValidation, trgErr.Message)
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "P0001", "23503", "23505", "23514":
				return nil, fmt.Errorf("%w: %s", ErrValidation, pgErr.Message)
			}
		}
		return nil, err
	}

	entityType := "post"
	if _, err := s.repo.AddHistory(ctx, cleanAuthorID, models.HistoryActionRepost, &entityType, &repost.ID, map[string]any{
		"repostedFromPostId": cleanOrigID,
	}); err != nil {
		return nil, err
	}

	if s.notifications != nil && origPost != nil && origPost.AuthorID != cleanAuthorID {
		s.notifications.Notify(ctx, origPost.AuthorID, cleanAuthorID, models.NotificationTypeRepost, &cleanOrigID, nil)
	}

	runIndexHook(s.indexer, "index post "+repost.ID, func(idxCtx context.Context) error {
		return s.indexer.IndexPost(idxCtx, repost.ID, repost.Body)
	})

	res := s.ToPostResponse(repost)
	return &res, nil
}

// DeleteRepost soft-deletes the current user's active repost(s) of originalPostID
// and removes the corresponding 'repost' entries from user history.
func (s *PostService) DeleteRepost(ctx context.Context, currentUserID, originalPostID string) error {
	cleanUserID, cleanOrigID, err := ValidateUnlikePost(currentUserID, originalPostID)
	if err != nil {
		return err
	}

	deletedIDs, err := s.repo.SoftDeleteRepostsByUserAndOriginalPost(ctx, cleanUserID, cleanOrigID)
	if err != nil {
		return err
	}

	if len(deletedIDs) == 0 {
		if _, err := s.repo.GetPostByID(ctx, cleanOrigID, nil); err != nil {
			if errors.Is(err, models.ErrNotFound) {
				return ErrNotFound
			}
			return err
		}
		return nil
	}

	for _, repostID := range deletedIDs {
		if _, err := s.repo.DeleteHistoryByActionEntity(ctx, cleanUserID, models.HistoryActionRepost, "post", repostID); err != nil {
			return err
		}
		idCopy := repostID
		runIndexHook(s.indexer, "delete post "+idCopy, func(idxCtx context.Context) error {
			return s.indexer.DeletePost(idxCtx, idCopy)
		})
	}
	if s.notifications != nil {
		s.notifications.RemoveNotification(ctx, "", cleanUserID, models.NotificationTypeRepost, &cleanOrigID, nil)
	}
	return nil
}

func (s *PostService) GetPost(ctx context.Context, id string, currentUserID *string) (*views.PostResponse, error) {
	cleanID, cleanUserID, err := ValidateGetPost(id, currentUserID)
	if err != nil {
		return nil, err
	}

	post, err := s.repo.GetPostByID(ctx, cleanID, cleanUserID)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	res := s.ToPostResponse(post)
	return &res, nil
}

func (s *PostService) UpdatePost(ctx context.Context, id, currentUserID, userRole, body string) (*views.PostResponse, error) {
	cleanID, cleanUserID, cleanRole, cleanBody, err := ValidateUpdatePost(id, currentUserID, userRole, body)
	if err != nil {
		return nil, err
	}

	existing, err := s.repo.GetPostByID(ctx, cleanID, nil)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	if existing.AuthorID != cleanUserID && cleanRole != "admin" {
		return nil, ErrForbidden
	}

	if _, err := s.repo.UpdatePost(ctx, cleanID, cleanBody); err != nil {
		return nil, err
	}

	runIndexHook(s.indexer, "update post "+cleanID, func(idxCtx context.Context) error {
		return s.indexer.IndexPost(idxCtx, cleanID, cleanBody)
	})

	return s.GetPost(ctx, cleanID, &cleanUserID)
}

func (s *PostService) DeletePost(ctx context.Context, id, currentUserID, userRole string) error {
	cleanID, cleanUserID, cleanRole, err := ValidateDeletePost(id, currentUserID, userRole)
	if err != nil {
		return err
	}

	existing, err := s.repo.GetPostByID(ctx, cleanID, nil)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}

	if existing.AuthorID != cleanUserID && cleanRole != "admin" {
		return ErrForbidden
	}

	if err := s.repo.SoftDeletePost(ctx, cleanID); err != nil {
		return err
	}

	if existing.RepostedFromPostID != nil {
		if _, err := s.repo.DeleteHistoryByActionEntity(ctx, existing.AuthorID, models.HistoryActionRepost, "post", cleanID); err != nil {
			return err
		}
		if s.notifications != nil {
			s.notifications.RemoveNotification(ctx, "", existing.AuthorID, models.NotificationTypeRepost, existing.RepostedFromPostID, nil)
		}
	}

	runIndexHook(s.indexer, "delete post "+cleanID, func(idxCtx context.Context) error {
		return s.indexer.DeletePost(idxCtx, cleanID)
	})
	return nil
}

func (s *PostService) GetDeletedPosts(ctx context.Context, currentUserID string, limit int, cursorStr string) (*views.PostListResponse, error) {
	cleanUserID, cleanLimit, cursorTime, cursorID, err := ValidateGetFeed(currentUserID, limit, cursorStr)
	if err != nil {
		return nil, err
	}

	posts, err := s.repo.GetDeletedPostsByUser(ctx, cleanUserID, cleanLimit+1, cursorTime, cursorID)
	if err != nil {
		return nil, err
	}

	hasMore := len(posts) > cleanLimit
	if hasMore {
		posts = posts[:cleanLimit]
	}

	data := make([]views.PostResponse, 0, len(posts))
	for _, p := range posts {
		data = append(data, s.ToPostResponse(p))
	}

	var nextCursor *string
	if hasMore && len(posts) > 0 {
		last := posts[len(posts)-1]
		c := views.EncodeCursor(last.CreatedAt, last.ID)
		nextCursor = &c
	}

	return &views.PostListResponse{
		Data: data,
		Pagination: views.PaginationMeta{
			NextCursor: nextCursor,
			Limit:      cleanLimit,
			HasMore:    hasMore,
		},
	}, nil
}

func (s *PostService) RestorePost(ctx context.Context, id, currentUserID, userRole string) (*views.PostResponse, error) {
	cleanID, cleanUserID, cleanRole, err := ValidateDeletePost(id, currentUserID, userRole)
	if err != nil {
		return nil, err
	}

	existing, err := s.repo.GetDeletedPostByID(ctx, cleanID)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	if existing.AuthorID != cleanUserID && cleanRole != "admin" {
		return nil, ErrForbidden
	}

	restored, err := s.repo.RestorePost(ctx, cleanID, &cleanUserID)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	runIndexHook(s.indexer, "restore post "+cleanID, func(idxCtx context.Context) error {
		return s.indexer.IndexPost(idxCtx, restored.ID, restored.Body)
	})

	res := s.ToPostResponse(restored)
	return &res, nil
}

func (s *PostService) HidePost(ctx context.Context, currentUserID, postID string) error {
	cleanUserID, cleanPostID, err := ValidateLikePost(currentUserID, postID)
	if err != nil {
		return err
	}

	if _, err := s.repo.GetPostByID(ctx, cleanPostID, nil); err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}

	return s.repo.HidePost(ctx, cleanUserID, cleanPostID)
}

func (s *PostService) UnhidePost(ctx context.Context, currentUserID, postID string) error {
	cleanUserID, cleanPostID, err := ValidateUnlikePost(currentUserID, postID)
	if err != nil {
		return err
	}

	if _, err := s.repo.GetPostByID(ctx, cleanPostID, nil); err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}

	return s.repo.UnhidePost(ctx, cleanUserID, cleanPostID)
}

func (s *PostService) GetHiddenPosts(ctx context.Context, currentUserID string, limit int, cursorStr string) (*views.PostListResponse, error) {
	cleanUserID, cleanLimit, cursorTime, cursorPostID, err := ValidateGetFeed(currentUserID, limit, cursorStr)
	if err != nil {
		return nil, err
	}

	posts, hiddenTimes, err := s.repo.GetHiddenPosts(ctx, cleanUserID, cleanLimit+1, cursorTime, cursorPostID)
	if err != nil {
		return nil, err
	}

	hasMore := len(posts) > cleanLimit
	if hasMore {
		posts = posts[:cleanLimit]
		hiddenTimes = hiddenTimes[:cleanLimit]
	}

	data := make([]views.PostResponse, 0, len(posts))
	for _, p := range posts {
		data = append(data, s.ToPostResponse(p))
	}

	var nextCursor *string
	if hasMore && len(posts) > 0 {
		lastIdx := len(posts) - 1
		c := views.EncodeCursor(hiddenTimes[lastIdx], posts[lastIdx].ID)
		nextCursor = &c
	}

	return &views.PostListResponse{
		Data: data,
		Pagination: views.PaginationMeta{
			NextCursor: nextCursor,
			Limit:      cleanLimit,
			HasMore:    hasMore,
		},
	}, nil
}

func (s *PostService) GetFeed(ctx context.Context, currentUserID string, limit int, cursorStr string) (*views.PostListResponse, error) {
	cleanUserID, cleanLimit, cursorTime, cursorID, err := ValidateGetFeed(currentUserID, limit, cursorStr)
	if err != nil {
		return nil, err
	}

	posts, err := s.repo.GetFeed(ctx, cleanUserID, cleanLimit+1, cursorTime, cursorID)
	if err != nil {
		return nil, err
	}

	hasMore := len(posts) > cleanLimit
	if hasMore {
		posts = posts[:cleanLimit]
	}

	data := make([]views.PostResponse, 0, len(posts))
	for _, p := range posts {
		data = append(data, s.ToPostResponse(p))
	}

	var nextCursor *string
	if hasMore && len(posts) > 0 {
		last := posts[len(posts)-1]
		c := views.EncodeCursor(last.CreatedAt, last.ID)
		nextCursor = &c
	}

	return &views.PostListResponse{
		Data: data,
		Pagination: views.PaginationMeta{
			NextCursor: nextCursor,
			Limit:      cleanLimit,
			HasMore:    hasMore,
		},
	}, nil
}

func (s *PostService) GetUserPosts(ctx context.Context, targetUserID string, currentUserID *string, limit int, cursorStr string) (*views.PostListResponse, error) {
	cleanTargetID, cleanUserID, cleanLimit, cursorTime, cursorID, err := ValidateGetUserPosts(targetUserID, currentUserID, limit, cursorStr)
	if err != nil {
		return nil, err
	}

	// Verify user exists
	if _, err := s.repo.GetUserByID(ctx, cleanTargetID); err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	posts, err := s.repo.GetUserPosts(ctx, cleanTargetID, cleanUserID, cleanLimit+1, cursorTime, cursorID)
	if err != nil {
		return nil, err
	}

	hasMore := len(posts) > cleanLimit
	if hasMore {
		posts = posts[:cleanLimit]
	}

	data := make([]views.PostResponse, 0, len(posts))
	for _, p := range posts {
		data = append(data, s.ToPostResponse(p))
	}

	var nextCursor *string
	if hasMore && len(posts) > 0 {
		last := posts[len(posts)-1]
		c := views.EncodeCursor(last.CreatedAt, last.ID)
		nextCursor = &c
	}

	return &views.PostListResponse{
		Data: data,
		Pagination: views.PaginationMeta{
			NextCursor: nextCursor,
			Limit:      cleanLimit,
			HasMore:    hasMore,
		},
	}, nil
}

func (s *PostService) LikePost(ctx context.Context, currentUserID, postID string) (bool, error) {
	cleanUserID, cleanPostID, err := ValidateLikePost(currentUserID, postID)
	if err != nil {
		return false, err
	}

	// Verify post exists and not soft-deleted
	post, err := s.repo.GetPostByID(ctx, cleanPostID, nil)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return false, ErrNotFound
		}
		return false, err
	}

	inserted, err := s.repo.LikePost(ctx, cleanUserID, cleanPostID)
	if err != nil {
		return false, err
	}
	if inserted {
		entityType := "post"
		if _, err := s.repo.AddHistory(ctx, cleanUserID, models.HistoryActionLike, &entityType, &cleanPostID, map[string]any{
			"postId": cleanPostID,
		}); err != nil {
			return false, err
		}
		if s.notifications != nil && post != nil && post.AuthorID != cleanUserID {
			s.notifications.Notify(ctx, post.AuthorID, cleanUserID, models.NotificationTypeLike, &cleanPostID, nil)
		}
	}
	// PUT /posts/{id}/like is idempotent and returns current state (liked: true)
	return true, nil
}

func (s *PostService) UnlikePost(ctx context.Context, currentUserID, postID string) (bool, error) {
	cleanUserID, cleanPostID, err := ValidateUnlikePost(currentUserID, postID)
	if err != nil {
		return false, err
	}

	// Verify post exists and not soft-deleted
	post, err := s.repo.GetPostByID(ctx, cleanPostID, nil)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return false, ErrNotFound
		}
		return false, err
	}

	_, err = s.repo.UnlikePost(ctx, cleanUserID, cleanPostID)
	if err != nil {
		return false, err
	}
	if _, err := s.repo.DeleteHistoryByActionEntity(ctx, cleanUserID, models.HistoryActionLike, "post", cleanPostID); err != nil {
		return false, err
	}
	if s.notifications != nil && post != nil {
		s.notifications.RemoveNotification(ctx, post.AuthorID, cleanUserID, models.NotificationTypeLike, &cleanPostID, nil)
	}
	// DELETE /posts/{id}/like returns current state (liked: false)
	return false, nil
}

func (s *PostService) SharePost(ctx context.Context, currentUserID, postID string, quote *string) (*views.ShareResponse, error) {
	cleanUserID, cleanPostID, cleanQuote, err := ValidateSharePost(currentUserID, postID, quote)
	if err != nil {
		return nil, err
	}

	// Verify post exists and not soft-deleted
	if _, err := s.repo.GetPostByID(ctx, cleanPostID, nil); err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	sh, err := s.repo.CreateShare(ctx, cleanUserID, cleanPostID, cleanQuote)
	if err != nil {
		return nil, err
	}

	return &views.ShareResponse{
		ID:        sh.ID,
		UserID:    sh.UserID,
		PostID:    sh.PostID,
		Quote:     sh.Quote,
		CreatedAt: sh.CreatedAt.Format(time.RFC3339),
	}, nil
}
