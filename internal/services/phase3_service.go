package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/models"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/views"
	"github.com/google/uuid"
)

type Phase3Repository interface {
	GetUserByID(ctx context.Context, id string) (*models.UserDetail, error)
	BlockUser(ctx context.Context, blockerID, blockedID string) (bool, error)
	UnblockUser(ctx context.Context, blockerID, blockedID string) (bool, error)
	GetBlockedUsers(ctx context.Context, blockerID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.UserDetail, error)
	CreateFeedback(ctx context.Context, userID *string, category, message string) (*models.FeedbackItem, error)
	GetUserHistory(ctx context.Context, userID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.HistoryItem, error)
	ClearUserHistory(ctx context.Context, userID string) (int64, error)
}

type Phase3Service struct {
	repo                 Phase3Repository
	storagePublicBaseURL string
}

func NewPhase3Service(repo Phase3Repository, storagePublicBaseURL string) *Phase3Service {
	return &Phase3Service{
		repo:                 repo,
		storagePublicBaseURL: storagePublicBaseURL,
	}
}

func (s *Phase3Service) assetURL(storageKey *string) *string {
	if storageKey == nil || *storageKey == "" {
		return nil
	}
	u := fmt.Sprintf("%s/%s", strings.TrimRight(s.storagePublicBaseURL, "/"), *storageKey)
	return &u
}

func parseP3LimitAndCursor(limit int, cursorStr string) (int, *time.Time, string, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	if strings.TrimSpace(cursorStr) == "" {
		return limit, nil, "", nil
	}
	t, id, err := views.DecodeCursor(cursorStr)
	if err != nil {
		return 0, nil, "", fmt.Errorf("%w: invalid cursor", ErrValidation)
	}
	if _, err := uuid.Parse(id); err != nil {
		return 0, nil, "", fmt.Errorf("%w: invalid cursor id", ErrValidation)
	}
	return limit, &t, id, nil
}

func (s *Phase3Service) BlockUser(ctx context.Context, currentUserID, targetUserID string) (*views.BlockStateResponse, error) {
	if _, err := uuid.Parse(currentUserID); err != nil {
		return nil, fmt.Errorf("%w: invalid current user id", ErrValidation)
	}
	if _, err := uuid.Parse(targetUserID); err != nil {
		return nil, fmt.Errorf("%w: invalid target user id", ErrValidation)
	}
	if currentUserID == targetUserID {
		return nil, fmt.Errorf("%w: cannot block yourself", ErrValidation)
	}
	if _, err := s.repo.GetUserByID(ctx, targetUserID); err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if _, err := s.repo.BlockUser(ctx, currentUserID, targetUserID); err != nil {
		return nil, err
	}
	return &views.BlockStateResponse{Blocked: true}, nil
}

func (s *Phase3Service) UnblockUser(ctx context.Context, currentUserID, targetUserID string) (*views.BlockStateResponse, error) {
	if _, err := uuid.Parse(currentUserID); err != nil {
		return nil, fmt.Errorf("%w: invalid current user id", ErrValidation)
	}
	if _, err := uuid.Parse(targetUserID); err != nil {
		return nil, fmt.Errorf("%w: invalid target user id", ErrValidation)
	}
	if _, err := s.repo.GetUserByID(ctx, targetUserID); err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if _, err := s.repo.UnblockUser(ctx, currentUserID, targetUserID); err != nil {
		return nil, err
	}
	return &views.BlockStateResponse{Blocked: false}, nil
}

func (s *Phase3Service) GetBlockedUsers(ctx context.Context, currentUserID string, limit int, cursorStr string) (*views.BlockedUsersListResponse, error) {
	if _, err := uuid.Parse(currentUserID); err != nil {
		return nil, fmt.Errorf("%w: invalid user id", ErrValidation)
	}
	cleanLimit, cursorTime, cursorID, err := parseP3LimitAndCursor(limit, cursorStr)
	if err != nil {
		return nil, err
	}

	users, err := s.repo.GetBlockedUsers(ctx, currentUserID, cleanLimit+1, cursorTime, cursorID)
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
			AvatarURL:   s.assetURL(u.AvatarStorageKey),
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

func (s *Phase3Service) SubmitFeedback(ctx context.Context, userID *string, category, message string) (*views.FeedbackResponse, error) {
	cat := strings.TrimSpace(category)
	msg := strings.TrimSpace(message)
	if cat == "" || len(cat) > 50 {
		return nil, fmt.Errorf("%w: category must be between 1 and 50 characters", ErrValidation)
	}
	if msg == "" || len(msg) > 2000 {
		return nil, fmt.Errorf("%w: message must be between 1 and 2000 characters", ErrValidation)
	}

	var cleanUserID *string
	if userID != nil && *userID != "" {
		if _, err := uuid.Parse(*userID); err != nil {
			return nil, fmt.Errorf("%w: invalid user id", ErrValidation)
		}
		idCopy := *userID
		cleanUserID = &idCopy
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

func (s *Phase3Service) GetHistory(ctx context.Context, userID string, limit int, cursorStr string) (*views.HistoryListResponse, error) {
	if _, err := uuid.Parse(userID); err != nil {
		return nil, fmt.Errorf("%w: invalid user id", ErrValidation)
	}
	cleanLimit, cursorTime, cursorID, err := parseP3LimitAndCursor(limit, cursorStr)
	if err != nil {
		return nil, err
	}

	entries, err := s.repo.GetUserHistory(ctx, userID, cleanLimit+1, cursorTime, cursorID)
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
			ID:         e.ID,
			Action:     e.Action,
			EntityType: e.EntityType,
			EntityID:   e.EntityID,
			Metadata:   meta,
			CreatedAt:  e.CreatedAt.Format(time.RFC3339),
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

func (s *Phase3Service) ClearHistory(ctx context.Context, userID string) error {
	if _, err := uuid.Parse(userID); err != nil {
		return fmt.Errorf("%w: invalid user id", ErrValidation)
	}
	_, err := s.repo.ClearUserHistory(ctx, userID)
	return err
}
