package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/models"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/storage"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/views"
)

type UserRepository interface {
	GetUserByUsername(ctx context.Context, username string) (*models.UserDetail, error)
	GetUserByID(ctx context.Context, id string) (*models.UserDetail, error)
	UpdateUserProfile(ctx context.Context, params models.UpdateUserProfileParams) (*models.UserDetail, error)
	SoftDeleteUser(ctx context.Context, id string) error
	PurgeDeletedUsers(ctx context.Context, cutoff time.Time, limit int) (*models.PurgeUsersResult, error)
	Follow(ctx context.Context, followerID, followeeID string) (bool, error)
	Unfollow(ctx context.Context, followerID, followeeID string) (bool, error)
	GetFollowers(ctx context.Context, followeeID, currentUserID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.UserDetail, error)
	GetFollowing(ctx context.Context, followerID, currentUserID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.UserDetail, error)
	BlockUser(ctx context.Context, blockerID, blockedID string) (bool, error)
	UnblockUser(ctx context.Context, blockerID, blockedID string) (bool, error)
	GetBlockedUsers(ctx context.Context, blockerID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.UserDetail, error)
	CreateFeedback(ctx context.Context, userID *string, category, message string) (*models.FeedbackItem, error)
	GetUserHistory(ctx context.Context, userID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.HistoryItem, error)
	ClearUserHistory(ctx context.Context, userID string) (int64, error)
}

type UserService struct {
	repo                 UserRepository
	storagePublicBaseURL string
	storageClient        storage.StorageClient
	indexer              SearchIndexer
	notifications        NotificationRecorder
}

func NewUserService(repo UserRepository, storagePublicBaseURL string) *UserService {
	return &UserService{
		repo:                 repo,
		storagePublicBaseURL: storagePublicBaseURL,
	}
}

// SetIndexer attaches an optional SearchIndexer to sync profile updates and deletions.
func (s *UserService) SetIndexer(indexer SearchIndexer) {
	s.indexer = indexer
}

// SetNotifications attaches an optional NotificationRecorder for follow events.
func (s *UserService) SetNotifications(recorder NotificationRecorder) {
	s.notifications = recorder
}

// SetStorageClient attaches an optional StorageClient to remove asset objects on permanent user deletion.
func (s *UserService) SetStorageClient(client storage.StorageClient) {
	s.storageClient = client
}

func (s *UserService) AssetURL(storageKey *string) *string {
	return optionalAssetURL(s.storagePublicBaseURL, storageKey)
}

func (s *UserService) GetProfile(ctx context.Context, username string) (*views.PublicUserResponse, error) {
	cleanUsername, err := ValidateGetProfile(username)
	if err != nil {
		return nil, err
	}

	u, err := s.repo.GetUserByUsername(ctx, cleanUsername)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	res := views.PublicUserResponse{
		ID:             u.ID,
		Username:       u.Username,
		DisplayName:    u.DisplayName,
		Bio:            u.Bio,
		AvatarURL:      s.AssetURL(u.AvatarStorageKey),
		CoverColor:     u.CoverColor,
		CoverURL:       s.AssetURL(u.CoverStorageKey),
		Role:           u.Role,
		FollowerCount:  u.FollowerCount,
		FollowingCount: u.FollowingCount,
		IsFollowing:    u.IsFollowing,
		IsFollowedBy:   u.IsFollowedBy,
		CreatedAt:      u.CreatedAt.Format(time.RFC3339),
	}
	return &res, nil
}

func (s *UserService) GetMe(ctx context.Context, userID string) (*views.PrivateUserResponse, error) {
	cleanUserID, err := ValidateGetMe(userID)
	if err != nil {
		return nil, err
	}

	u, err := s.repo.GetUserByID(ctx, cleanUserID)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	res := views.PrivateUserResponse{
		ID:             u.ID,
		Username:       u.Username,
		Email:          u.Email,
		DisplayName:    u.DisplayName,
		Bio:            u.Bio,
		Birthdate:      u.Birthdate.Format("2006-01-02"),
		AvatarURL:      s.AssetURL(u.AvatarStorageKey),
		CoverColor:     u.CoverColor,
		CoverURL:       s.AssetURL(u.CoverStorageKey),
		Role:           u.Role,
		FollowerCount:  u.FollowerCount,
		FollowingCount: u.FollowingCount,
		CreatedAt:      u.CreatedAt.Format(time.RFC3339),
	}
	return &res, nil
}

func (s *UserService) UpdateMe(ctx context.Context, userID string, displayName *string, avatarAssetID *string, clearAvatar bool) (*views.PrivateUserResponse, error) {
	return s.UpdateMeWithInput(ctx, UpdateMeInput{
		UserID:        userID,
		DisplayName:   displayName,
		AvatarAssetID: avatarAssetID,
		ClearAvatar:   clearAvatar,
	})
}

func (s *UserService) UpdateMeWithInput(ctx context.Context, in UpdateMeInput) (*views.PrivateUserResponse, error) {
	clean, err := ValidateUpdateMeInput(in)
	if err != nil {
		return nil, err
	}

	u, err := s.repo.UpdateUserProfile(ctx, models.UpdateUserProfileParams{
		ID:            clean.UserID,
		Username:      clean.Username,
		DisplayName:   clean.DisplayName,
		Bio:           clean.Bio,
		ClearBio:      clean.ClearBio,
		CoverColor:    clean.CoverColor,
		CoverAssetID:  clean.CoverAssetID,
		ClearCover:    clean.ClearCover,
		AvatarAssetID: clean.AvatarAssetID,
		ClearAvatar:   clean.ClearAvatar,
	})
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, ErrNotFound
		}
		if errors.Is(err, models.ErrUsernameTaken) {
			return nil, fmt.Errorf("%w: %s", ErrConflict, err.Error())
		}
		return nil, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}

	runIndexHook(s.indexer, "index user "+u.ID, func(idxCtx context.Context) error {
		return s.indexer.IndexUser(idxCtx, u.ID, u.Username, u.DisplayName)
	})

	res := views.PrivateUserResponse{
		ID:             u.ID,
		Username:       u.Username,
		Email:          u.Email,
		DisplayName:    u.DisplayName,
		Bio:            u.Bio,
		Birthdate:      u.Birthdate.Format("2006-01-02"),
		AvatarURL:      s.AssetURL(u.AvatarStorageKey),
		CoverColor:     u.CoverColor,
		CoverURL:       s.AssetURL(u.CoverStorageKey),
		Role:           u.Role,
		FollowerCount:  u.FollowerCount,
		FollowingCount: u.FollowingCount,
		CreatedAt:      u.CreatedAt.Format(time.RFC3339),
	}
	return &res, nil
}

func (s *UserService) FollowUser(ctx context.Context, currentUserID, targetUserID string) (bool, error) {
	cleanUserID, cleanTargetID, err := ValidateFollowUser(currentUserID, targetUserID)
	if err != nil {
		return false, err
	}

	// Verify target user exists
	if _, err := s.repo.GetUserByID(ctx, cleanTargetID); err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return false, ErrNotFound
		}
		return false, err
	}

	inserted, err := s.repo.Follow(ctx, cleanUserID, cleanTargetID)
	if err != nil {
		return false, err
	}
	if inserted && s.notifications != nil {
		s.notifications.Notify(ctx, cleanTargetID, cleanUserID, models.NotificationTypeFollow, nil, nil)
	}
	// PUT is idempotent and returns current state (following: true)
	return true, nil
}

func (s *UserService) UnfollowUser(ctx context.Context, currentUserID, targetUserID string) (bool, error) {
	cleanUserID, cleanTargetID, err := ValidateUnfollowUser(currentUserID, targetUserID)
	if err != nil {
		return false, err
	}

	// Verify target user exists
	if _, err := s.repo.GetUserByID(ctx, cleanTargetID); err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return false, ErrNotFound
		}
		return false, err
	}

	_, err = s.repo.Unfollow(ctx, cleanUserID, cleanTargetID)
	if err != nil {
		return false, err
	}
	if s.notifications != nil {
		s.notifications.RemoveNotification(ctx, cleanTargetID, cleanUserID, models.NotificationTypeFollow, nil, nil)
	}
	// DELETE returns current state (following: false)
	return false, nil
}

func (s *UserService) GetFollowers(ctx context.Context, targetUserID, currentUserID string, limit int, cursorStr string) (*views.UserListResponse, error) {
	cleanTargetID, cleanLimit, cursorTime, cursorID, err := ValidateGetFollowers(targetUserID, limit, cursorStr)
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

	// Fetch limit + 1 to detect hasMore
	users, err := s.repo.GetFollowers(ctx, cleanTargetID, currentUserID, cleanLimit+1, cursorTime, cursorID)
	if err != nil {
		return nil, err
	}

	hasMore := len(users) > cleanLimit
	if hasMore {
		users = users[:cleanLimit]
	}

	var data []views.PublicUserResponse
	for _, u := range users {
		data = append(data, views.PublicUserResponse{
			ID:             u.ID,
			Username:       u.Username,
			DisplayName:    u.DisplayName,
			Bio:            u.Bio,
			AvatarURL:      s.AssetURL(u.AvatarStorageKey),
			CoverColor:     u.CoverColor,
			CoverURL:       s.AssetURL(u.CoverStorageKey),
			Role:           u.Role,
			FollowerCount:  u.FollowerCount,
			FollowingCount: u.FollowingCount,
			IsFollowing:    u.IsFollowing,
			IsFollowedBy:   u.IsFollowedBy,
			CreatedAt:      u.CreatedAt.Format(time.RFC3339),
		})
	}

	var nextCursor *string
	if hasMore && len(users) > 0 {
		last := users[len(users)-1]
		if last.EdgeCreatedAt != nil {
			c := views.EncodeCursor(*last.EdgeCreatedAt, last.ID)
			nextCursor = &c
		}
	}

	return &views.UserListResponse{
		Data: data,
		Pagination: views.PaginationMeta{
			NextCursor: nextCursor,
			Limit:      cleanLimit,
			HasMore:    hasMore,
		},
	}, nil
}

func (s *UserService) GetFollowing(ctx context.Context, targetUserID, currentUserID string, limit int, cursorStr string) (*views.UserListResponse, error) {
	cleanTargetID, cleanLimit, cursorTime, cursorID, err := ValidateGetFollowing(targetUserID, limit, cursorStr)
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

	users, err := s.repo.GetFollowing(ctx, cleanTargetID, currentUserID, cleanLimit+1, cursorTime, cursorID)
	if err != nil {
		return nil, err
	}

	hasMore := len(users) > cleanLimit
	if hasMore {
		users = users[:cleanLimit]
	}

	var data []views.PublicUserResponse
	for _, u := range users {
		data = append(data, views.PublicUserResponse{
			ID:             u.ID,
			Username:       u.Username,
			DisplayName:    u.DisplayName,
			Bio:            u.Bio,
			AvatarURL:      s.AssetURL(u.AvatarStorageKey),
			CoverColor:     u.CoverColor,
			CoverURL:       s.AssetURL(u.CoverStorageKey),
			Role:           u.Role,
			FollowerCount:  u.FollowerCount,
			FollowingCount: u.FollowingCount,
			IsFollowing:    u.IsFollowing,
			IsFollowedBy:   u.IsFollowedBy,
			CreatedAt:      u.CreatedAt.Format(time.RFC3339),
		})
	}

	var nextCursor *string
	if hasMore && len(users) > 0 {
		last := users[len(users)-1]
		if last.EdgeCreatedAt != nil {
			c := views.EncodeCursor(*last.EdgeCreatedAt, last.ID)
			nextCursor = &c
		}
	}

	return &views.UserListResponse{
		Data: data,
		Pagination: views.PaginationMeta{
			NextCursor: nextCursor,
			Limit:      cleanLimit,
			HasMore:    hasMore,
		},
	}, nil
}

// DeleteMe soft-deletes the authenticated user, revokes active refresh tokens,
// and removes the user from the search index.
func (s *UserService) DeleteMe(ctx context.Context, userID string) error {
	cleanUserID, err := ValidateDeleteMe(userID)
	if err != nil {
		return err
	}

	if err := s.repo.SoftDeleteUser(ctx, cleanUserID); err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}

	runIndexHook(s.indexer, "delete user "+cleanUserID, func(idxCtx context.Context) error {
		return s.indexer.DeleteUser(idxCtx, cleanUserID)
	})
	return nil
}

// CleanupDeletedUsers permanently deletes soft-deleted users whose deleted_at
// is older than the retention window, removing their storage objects and search documents.
func (s *UserService) CleanupDeletedUsers(ctx context.Context, retention time.Duration) (int, error) {
	if retention <= 0 {
		retention = 24 * time.Hour
	}

	cutoff := time.Now().Add(-retention)
	totalDeleted := 0

	for {
		res, err := s.repo.PurgeDeletedUsers(ctx, cutoff, 100)
		if err != nil {
			return totalDeleted, err
		}
		if res == nil || len(res.DeletedUserIDs) == 0 {
			break
		}

		totalDeleted += len(res.DeletedUserIDs)

		if s.storageClient != nil && len(res.AssetsToDelete) > 0 {
			bucketKeys := make(map[string][]string)
			for _, a := range res.AssetsToDelete {
				bucketKeys[a.Bucket] = append(bucketKeys[a.Bucket], a.StorageKey)
			}
			for bucket, keys := range bucketKeys {
				if err := s.storageClient.DeleteObjects(ctx, bucket, keys); err != nil {
					log.Printf("[UserCleanup] Error deleting storage objects from bucket %s: %v", bucket, err)
				}
			}
		}

		if s.indexer != nil {
			for _, uid := range res.DeletedUserIDs {
				userID := uid
				runIndexHook(s.indexer, "delete user "+userID, func(idxCtx context.Context) error {
					return s.indexer.DeleteUser(idxCtx, userID)
				})
			}
			for _, pid := range res.DeletedPostIDs {
				postID := pid
				runIndexHook(s.indexer, "delete post "+postID, func(idxCtx context.Context) error {
					return s.indexer.DeletePost(idxCtx, postID)
				})
			}
			for _, cid := range res.DeletedCommentIDs {
				commentID := cid
				runIndexHook(s.indexer, "delete comment "+commentID, func(idxCtx context.Context) error {
					return s.indexer.DeleteComment(idxCtx, commentID)
				})
			}
		}
	}

	return totalDeleted, nil
}

// StartCleanupJob launches a background goroutine that permanently purges expired
// soft-deleted users once on startup and then on every interval tick (default 24h).
func (s *UserService) StartCleanupJob(ctx context.Context, interval, retention time.Duration) {
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	if retention <= 0 {
		retention = 24 * time.Hour
	}

	runPass := func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		count, err := s.CleanupDeletedUsers(cleanupCtx, retention)
		if err != nil {
			log.Printf("[UserCleanup] Job error: %v", err)
		} else if count > 0 {
			log.Printf("[UserCleanup] Permanently deleted %d expired soft-deleted user(s)", count)
		}
	}

	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		runPass()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runPass()
			}
		}
	}()
}

// BlockUser idempotently blocks targetUserID on behalf of currentUserID.
func (s *UserService) BlockUser(ctx context.Context, currentUserID, targetUserID string) (*views.BlockStateResponse, error) {
	cleanUserID, cleanTargetID, err := ValidateBlockUser(currentUserID, targetUserID)
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.GetUserByID(ctx, cleanTargetID); err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if _, err := s.repo.BlockUser(ctx, cleanUserID, cleanTargetID); err != nil {
		return nil, err
	}
	return &views.BlockStateResponse{Blocked: true}, nil
}

// UnblockUser idempotently unblocks targetUserID on behalf of currentUserID.
func (s *UserService) UnblockUser(ctx context.Context, currentUserID, targetUserID string) (*views.BlockStateResponse, error) {
	cleanUserID, cleanTargetID, err := ValidateUnblockUser(currentUserID, targetUserID)
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.GetUserByID(ctx, cleanTargetID); err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if _, err := s.repo.UnblockUser(ctx, cleanUserID, cleanTargetID); err != nil {
		return nil, err
	}
	return &views.BlockStateResponse{Blocked: false}, nil
}

// GetBlockedUsers returns keyset-paginated users blocked by currentUserID.
func (s *UserService) GetBlockedUsers(ctx context.Context, currentUserID string, limit int, cursorStr string) (*views.BlockedUsersListResponse, error) {
	cleanUserID, cleanLimit, cursorTime, cursorID, err := ValidateUserListPagination(currentUserID, limit, cursorStr)
	if err != nil {
		return nil, err
	}

	users, err := s.repo.GetBlockedUsers(ctx, cleanUserID, cleanLimit+1, cursorTime, cursorID)
	if err != nil {
		return nil, err
	}

	hasMore := len(users) > cleanLimit
	if hasMore {
		users = users[:cleanLimit]
	}

	data := make([]views.BlockedUserItem, 0, len(users))
	for _, u := range users {
		blockedAt := u.CreatedAt.Format(time.RFC3339)
		if u.EdgeCreatedAt != nil {
			blockedAt = u.EdgeCreatedAt.Format(time.RFC3339)
		}
		data = append(data, views.BlockedUserItem{
			ID:          u.ID,
			Username:    u.Username,
			DisplayName: u.DisplayName,
			Bio:         u.Bio,
			AvatarURL:   s.AssetURL(u.AvatarStorageKey),
			BlockedAt:   blockedAt,
		})
	}

	var nextCursor *string
	if hasMore && len(users) > 0 {
		last := users[len(users)-1]
		edgeTime := last.CreatedAt
		if last.EdgeCreatedAt != nil {
			edgeTime = *last.EdgeCreatedAt
		}
		c := views.EncodeCursor(edgeTime, last.ID)
		nextCursor = &c
	}

	return &views.BlockedUsersListResponse{
		Data: data,
		Pagination: views.PaginationMeta{
			NextCursor: nextCursor,
			Limit:      cleanLimit,
			HasMore:    hasMore,
		},
	}, nil
}

// SubmitFeedback records user (or anonymous) feedback.
func (s *UserService) SubmitFeedback(ctx context.Context, userID *string, category, message string) (*views.FeedbackResponse, error) {
	cleanUserID, cat, msg, err := ValidateSubmitFeedback(userID, category, message)
	if err != nil {
		return nil, err
	}

	item, err := s.repo.CreateFeedback(ctx, cleanUserID, cat, msg)
	if err != nil {
		return nil, err
	}

	return &views.FeedbackResponse{
		ID:        item.ID,
		UserID:    item.UserID,
		Category:  item.Category,
		Message:   item.Message,
		CreatedAt: item.CreatedAt.Format(time.RFC3339),
	}, nil
}

// GetHistory returns keyset-paginated activity history for userID.
func (s *UserService) GetHistory(ctx context.Context, userID string, limit int, cursorStr string) (*views.HistoryListResponse, error) {
	cleanUserID, cleanLimit, cursorTime, cursorID, err := ValidateUserListPagination(userID, limit, cursorStr)
	if err != nil {
		return nil, err
	}

	entries, err := s.repo.GetUserHistory(ctx, cleanUserID, cleanLimit+1, cursorTime, cursorID)
	if err != nil {
		return nil, err
	}

	hasMore := len(entries) > cleanLimit
	if hasMore {
		entries = entries[:cleanLimit]
	}

	data := make([]views.HistoryEntryView, 0, len(entries))
	for _, e := range entries {
		meta := e.Metadata
		if meta == nil {
			meta = map[string]any{}
		}
		data = append(data, views.HistoryEntryView{
			ID:                      e.ID,
			Action:                  string(e.Action),
			EntityType:              e.EntityType,
			EntityID:                e.EntityID,
			Metadata:                meta,
			PostID:                  e.TargetPostID,
			PostPreview:             truncatePreview(e.PostPreview, 140),
			CommentPreview:          truncatePreview(e.CommentPreview, 140),
			TargetAuthorUsername:    e.TargetAuthorUsername,
			TargetAuthorDisplayName: e.TargetAuthorDisplayName,
			CreatedAt:               e.CreatedAt.Format(time.RFC3339),
		})
	}

	var nextCursor *string
	if hasMore && len(entries) > 0 {
		last := entries[len(entries)-1]
		c := views.EncodeCursor(last.CreatedAt, last.ID)
		nextCursor = &c
	}

	return &views.HistoryListResponse{
		Data: data,
		Pagination: views.PaginationMeta{
			NextCursor: nextCursor,
			Limit:      cleanLimit,
			HasMore:    hasMore,
		},
	}, nil
}

// ClearHistory deletes all activity history records for userID without modifying underlying actions.
func (s *UserService) ClearHistory(ctx context.Context, userID string) error {
	cleanUserID, err := ValidateGetMe(userID)
	if err != nil {
		return err
	}
	_, err = s.repo.ClearUserHistory(ctx, cleanUserID)
	return err
}
