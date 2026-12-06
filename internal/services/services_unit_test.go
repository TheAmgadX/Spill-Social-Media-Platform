package services_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/auth"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/config"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/elasticsearch"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/mailer"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/models"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/services"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/storage"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/views"
	"github.com/google/uuid"
)

// ---------------------------------------------------------------------------
// Fakes & Mocks
// ---------------------------------------------------------------------------

type FakeAuthRepo struct {
	mu           sync.Mutex
	codes        map[string]*models.LoginCode
	users        map[string]*models.User // by ID
	usersByEmail map[string]*models.User
	usersByName  map[string]*models.User
	tokens       map[string]*models.RefreshToken // by token_hash
	revokedUsers map[string]bool
	lastCreated  time.Time
}

func newFakeAuthRepo() *FakeAuthRepo {
	return &FakeAuthRepo{
		codes:        make(map[string]*models.LoginCode),
		users:        make(map[string]*models.User),
		usersByEmail: make(map[string]*models.User),
		usersByName:  make(map[string]*models.User),
		tokens:       make(map[string]*models.RefreshToken),
		revokedUsers: make(map[string]bool),
	}
}

func (f *FakeAuthRepo) CheckLoginCodeCooldown(ctx context.Context, email string, cooldown time.Duration) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.codes {
		if strings.EqualFold(c.Email, email) && c.ConsumedAt == nil {
			if time.Since(c.CreatedAt) < cooldown {
				return true, nil
			}
		}
	}
	return false, nil
}

func (f *FakeAuthRepo) CreateLoginCode(ctx context.Context, email, codeHash string, expiresAt time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := uuid.NewString()
	f.codes[id] = &models.LoginCode{
		ID:        id,
		Email:     email,
		CodeHash:  codeHash,
		Attempts:  0,
		ExpiresAt: expiresAt,
		CreatedAt: time.Now(),
	}
	f.lastCreated = time.Now()
	return nil
}

func (f *FakeAuthRepo) GetLatestActiveCode(ctx context.Context, email string) (*models.LoginCode, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var latest *models.LoginCode
	for _, c := range f.codes {
		if strings.EqualFold(c.Email, email) && c.ConsumedAt == nil && c.ExpiresAt.After(time.Now()) {
			if latest == nil || c.CreatedAt.After(latest.CreatedAt) {
				latest = c
			}
		}
	}
	if latest == nil {
		return nil, models.ErrNotFound
	}
	return latest, nil
}

func (f *FakeAuthRepo) IncrementAttempts(ctx context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c, ok := f.codes[id]; ok {
		c.Attempts++
		return nil
	}
	return models.ErrNotFound
}

func (f *FakeAuthRepo) MarkCodeConsumed(ctx context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c, ok := f.codes[id]; ok {
		now := time.Now()
		c.ConsumedAt = &now
		return nil
	}
	return models.ErrNotFound
}

func (f *FakeAuthRepo) FindUserByEmail(ctx context.Context, email string) (*models.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u, ok := f.usersByEmail[strings.ToLower(email)]; ok {
		return u, nil
	}
	return nil, models.ErrNotFound
}

func (f *FakeAuthRepo) FindUserByID(ctx context.Context, id string) (*models.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u, ok := f.users[id]; ok && u.DeletedAt == nil {
		return u, nil
	}
	return nil, models.ErrNotFound
}

func (f *FakeAuthRepo) RestoreUser(ctx context.Context, id string) (*models.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u, ok := f.users[id]; ok {
		u.DeletedAt = nil
		return u, nil
	}
	return nil, models.ErrNotFound
}

func (f *FakeAuthRepo) IsUsernameTaken(ctx context.Context, username string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.usersByName[strings.ToLower(username)]
	return ok, nil
}

func (f *FakeAuthRepo) CreateUser(ctx context.Context, username, email, displayName string, birthdate time.Time, role string) (*models.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.usersByName[strings.ToLower(username)]; ok {
		return nil, models.ErrUsernameTaken
	}
	if _, ok := f.usersByEmail[strings.ToLower(email)]; ok {
		return nil, models.ErrEmailRegistered
	}
	u := &models.User{
		ID:          uuid.NewString(),
		Username:    username,
		Email:       email,
		DisplayName: displayName,
		Birthdate:   birthdate,
		Role:        role,
		CreatedAt:   time.Now(),
	}
	f.users[u.ID] = u
	f.usersByEmail[strings.ToLower(email)] = u
	f.usersByName[strings.ToLower(username)] = u
	return u, nil
}

func (f *FakeAuthRepo) CreateRefreshToken(ctx context.Context, userID, tokenHash string, userAgent *string, expiresAt time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokens[tokenHash] = &models.RefreshToken{
		ID:        uuid.NewString(),
		UserID:    userID,
		TokenHash: tokenHash,
		UserAgent: userAgent,
		ExpiresAt: expiresAt,
		CreatedAt: time.Now(),
	}
	return nil
}

func (f *FakeAuthRepo) FindRefreshTokenByHash(ctx context.Context, tokenHash string) (*models.RefreshToken, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if t, ok := f.tokens[tokenHash]; ok {
		return t, nil
	}
	return nil, models.ErrNotFound
}

func (f *FakeAuthRepo) RotateRefreshToken(ctx context.Context, oldTokenID, userID, newTokenHash string, userAgent *string, expiresAt time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, t := range f.tokens {
		if t.ID == oldTokenID {
			now := time.Now()
			t.RevokedAt = &now
			break
		}
	}
	f.tokens[newTokenHash] = &models.RefreshToken{
		ID:        uuid.NewString(),
		UserID:    userID,
		TokenHash: newTokenHash,
		UserAgent: userAgent,
		ExpiresAt: expiresAt,
		CreatedAt: time.Now(),
	}
	return nil
}

func (f *FakeAuthRepo) RevokeAllUserRefreshTokens(ctx context.Context, userID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revokedUsers[userID] = true
	now := time.Now()
	for _, t := range f.tokens {
		if t.UserID == userID {
			t.RevokedAt = &now
		}
	}
	return nil
}

func (f *FakeAuthRepo) RevokeRefreshTokenByHash(ctx context.Context, tokenHash string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if t, ok := f.tokens[tokenHash]; ok {
		now := time.Now()
		t.RevokedAt = &now
		return nil
	}
	return nil
}

type FakeUserRepo struct {
	mu          sync.Mutex
	users       map[string]*models.UserDetail
	followers   map[string]map[string]time.Time // followeeID -> followerID -> createdAt
	blocks      map[string]map[string]time.Time // blockerID -> blockedID -> createdAt
	feedbacks   []*models.FeedbackItem
	history     []*models.HistoryItem
	purgedCalls int
	purgeQueue  []*models.PurgeUsersResult
	purgeErr    error
	softDelErr  error
}

func newFakeUserRepo() *FakeUserRepo {
	return &FakeUserRepo{
		users:     make(map[string]*models.UserDetail),
		followers: make(map[string]map[string]time.Time),
		blocks:    make(map[string]map[string]time.Time),
	}
}

func (f *FakeUserRepo) GetUserByUsername(ctx context.Context, username string) (*models.UserDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if strings.EqualFold(u.Username, username) && u.DeletedAt == nil {
			return u, nil
		}
	}
	return nil, models.ErrNotFound
}

func (f *FakeUserRepo) GetUserByID(ctx context.Context, id string) (*models.UserDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u, ok := f.users[id]; ok && u.DeletedAt == nil {
		return u, nil
	}
	return nil, models.ErrNotFound
}

func (f *FakeUserRepo) UpdateUserProfile(ctx context.Context, params models.UpdateUserProfileParams) (*models.UserDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.users[params.ID]
	if !ok || u.DeletedAt != nil {
		return nil, models.ErrNotFound
	}
	if params.DisplayName != nil {
		u.DisplayName = *params.DisplayName
	}
	if params.Bio != nil {
		u.Bio = params.Bio
	}
	if params.Username != nil {
		for otherID, other := range f.users {
			if otherID != params.ID && other.DeletedAt == nil && strings.EqualFold(other.Username, *params.Username) {
				return nil, models.ErrUsernameTaken
			}
		}
		u.Username = *params.Username
	}
	if params.CoverColor != nil {
		u.CoverColor = params.CoverColor
	}
	if params.ClearAvatar {
		u.AvatarAssetID = nil
		u.AvatarStorageKey = nil
	} else if params.AvatarAssetID != nil {
		u.AvatarAssetID = params.AvatarAssetID
		k := "u/" + params.ID + "/" + *params.AvatarAssetID + ".png"
		u.AvatarStorageKey = &k
	}
	if params.ClearCover {
		u.CoverAssetID = nil
		u.CoverStorageKey = nil
	} else if params.CoverAssetID != nil {
		u.CoverAssetID = params.CoverAssetID
		k := "u/" + params.ID + "/" + *params.CoverAssetID + ".png"
		u.CoverStorageKey = &k
	}
	return u, nil
}

func (f *FakeUserRepo) Follow(ctx context.Context, followerID, followeeID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.followers[followeeID] == nil {
		f.followers[followeeID] = make(map[string]time.Time)
	}
	if _, ok := f.followers[followeeID][followerID]; ok {
		return false, nil
	}
	f.followers[followeeID][followerID] = time.Now()
	if u, ok := f.users[followeeID]; ok {
		u.FollowerCount++
	}
	if u, ok := f.users[followerID]; ok {
		u.FollowingCount++
	}
	return true, nil
}

func (f *FakeUserRepo) Unfollow(ctx context.Context, followerID, followeeID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.followers[followeeID] != nil {
		if _, ok := f.followers[followeeID][followerID]; ok {
			delete(f.followers[followeeID], followerID)
			if u, ok := f.users[followeeID]; ok {
				u.FollowerCount = max(0, u.FollowerCount-1)
			}
			if u, ok := f.users[followerID]; ok {
				u.FollowingCount = max(0, u.FollowingCount-1)
			}
			return true, nil
		}
	}
	return false, nil
}

func (f *FakeUserRepo) hasFollowEdgeLocked(followerID, followeeID string) bool {
	if followerID == "" || followeeID == "" {
		return false
	}
	if m, ok := f.followers[followeeID]; ok {
		_, exists := m[followerID]
		return exists
	}
	return false
}

func (f *FakeUserRepo) GetFollowers(ctx context.Context, followeeID, currentUserID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.UserDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var res []*models.UserDetail
	if m, ok := f.followers[followeeID]; ok {
		for fID, t := range m {
			if u, ok := f.users[fID]; ok {
				uCopy := *u
				uCopy.EdgeCreatedAt = &t
				uCopy.IsFollowing = f.hasFollowEdgeLocked(currentUserID, u.ID)
				uCopy.IsFollowedBy = f.hasFollowEdgeLocked(u.ID, currentUserID)
				res = append(res, &uCopy)
				if len(res) >= limit {
					break
				}
			}
		}
	}
	return res, nil
}

func (f *FakeUserRepo) GetFollowing(ctx context.Context, followerID, currentUserID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.UserDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var res []*models.UserDetail
	for fID, m := range f.followers {
		if t, ok := m[followerID]; ok {
			if u, ok := f.users[fID]; ok {
				uCopy := *u
				uCopy.EdgeCreatedAt = &t
				uCopy.IsFollowing = f.hasFollowEdgeLocked(currentUserID, u.ID)
				uCopy.IsFollowedBy = f.hasFollowEdgeLocked(u.ID, currentUserID)
				res = append(res, &uCopy)
				if len(res) >= limit {
					break
				}
			}
		}
	}
	return res, nil
}

func (f *FakeUserRepo) SoftDeleteUser(ctx context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.softDelErr != nil {
		return f.softDelErr
	}
	u, ok := f.users[id]
	if !ok || u.DeletedAt != nil {
		return models.ErrNotFound
	}
	now := time.Now()
	u.DeletedAt = &now
	return nil
}

func (f *FakeUserRepo) PurgeDeletedUsers(ctx context.Context, cutoff time.Time, limit int) (*models.PurgeUsersResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.purgedCalls++
	if f.purgeErr != nil {
		return nil, f.purgeErr
	}
	if len(f.purgeQueue) > 0 {
		res := f.purgeQueue[0]
		f.purgeQueue = f.purgeQueue[1:]
		return res, nil
	}
	res := &models.PurgeUsersResult{}
	for id, u := range f.users {
		if u.DeletedAt != nil && !u.DeletedAt.After(cutoff) {
			res.DeletedUserIDs = append(res.DeletedUserIDs, id)
			delete(f.users, id)
			if len(res.DeletedUserIDs) >= limit {
				break
			}
		}
	}
	return res, nil
}

func (f *FakeUserRepo) BlockUser(ctx context.Context, blockerID, blockedID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if blockerID == blockedID {
		return false, fmt.Errorf("cannot block yourself")
	}
	if f.blocks[blockerID] == nil {
		f.blocks[blockerID] = make(map[string]time.Time)
	}
	if _, exists := f.blocks[blockerID][blockedID]; exists {
		return false, nil
	}
	f.blocks[blockerID][blockedID] = time.Now()
	return true, nil
}

func (f *FakeUserRepo) UnblockUser(ctx context.Context, blockerID, blockedID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.blocks[blockerID] == nil {
		return false, nil
	}
	if _, exists := f.blocks[blockerID][blockedID]; !exists {
		return false, nil
	}
	delete(f.blocks[blockerID], blockedID)
	return true, nil
}

func (f *FakeUserRepo) GetBlockedUsers(ctx context.Context, blockerID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.UserDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var res []*models.UserDetail
	for blockedID, t := range f.blocks[blockerID] {
		u, ok := f.users[blockedID]
		if !ok || u.DeletedAt != nil {
			continue
		}
		if cursorTime != nil && cursorID != "" {
			if t.After(*cursorTime) || (t.Equal(*cursorTime) && blockedID >= cursorID) {
				continue
			}
		}
		uCopy := *u
		tCopy := t
		uCopy.EdgeCreatedAt = &tCopy
		res = append(res, &uCopy)
		if len(res) >= limit {
			break
		}
	}
	return res, nil
}

func (f *FakeUserRepo) CreateFeedback(ctx context.Context, userID *string, category, message string) (*models.FeedbackItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	item := &models.FeedbackItem{
		ID:        uuid.NewString(),
		UserID:    userID,
		Category:  category,
		Message:   message,
		CreatedAt: time.Now(),
	}
	f.feedbacks = append(f.feedbacks, item)
	return item, nil
}

func (f *FakeUserRepo) AddHistory(ctx context.Context, userID string, action models.HistoryAction, entityType, entityID *string, metadata map[string]any) (*models.HistoryItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !action.IsValid() {
		return nil, fmt.Errorf("invalid history action: %q", action)
	}
	if metadata == nil {
		metadata = map[string]any{}
	}
	item := &models.HistoryItem{
		ID:         uuid.NewString(),
		UserID:     userID,
		Action:     action,
		EntityType: entityType,
		EntityID:   entityID,
		Metadata:   metadata,
		CreatedAt:  time.Now(),
	}
	f.history = append(f.history, item)
	return item, nil
}

func (f *FakeUserRepo) DeleteHistoryByActionEntity(ctx context.Context, userID string, action models.HistoryAction, entityType, entityID string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !action.IsValid() {
		return 0, fmt.Errorf("invalid history action: %q", action)
	}
	var kept []*models.HistoryItem
	var removed int64
	for _, h := range f.history {
		matchEntityType := h.EntityType != nil && *h.EntityType == entityType
		matchEntityID := h.EntityID != nil && *h.EntityID == entityID
		if h.UserID == userID && h.Action == action && matchEntityType && matchEntityID {
			removed++
			continue
		}
		kept = append(kept, h)
	}
	f.history = kept
	return removed, nil
}

func (f *FakeUserRepo) GetUserHistory(ctx context.Context, userID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.HistoryItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var res []*models.HistoryItem
	for i := len(f.history) - 1; i >= 0; i-- {
		h := f.history[i]
		if h.UserID != userID {
			continue
		}
		if cursorTime != nil && cursorID != "" {
			if h.CreatedAt.After(*cursorTime) || (h.CreatedAt.Equal(*cursorTime) && h.ID >= cursorID) {
				continue
			}
		}
		res = append(res, h)
		if len(res) >= limit {
			break
		}
	}
	return res, nil
}

func (f *FakeUserRepo) ClearUserHistory(ctx context.Context, userID string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var kept []*models.HistoryItem
	var removed int64
	for _, h := range f.history {
		if h.UserID == userID {
			removed++
			continue
		}
		kept = append(kept, h)
	}
	f.history = kept
	return removed, nil
}

type FakePostRepo struct {
	mu      sync.Mutex
	posts   map[string]*models.PostDetail
	users   map[string]*models.UserDetail
	likes   map[string]map[string]bool // postID -> userID -> true
	shares  map[string]*models.Share
	hidden  map[string]map[string]time.Time // userID -> postID -> hiddenAt
	history []*models.HistoryItem
}

func newFakePostRepo() *FakePostRepo {
	return &FakePostRepo{
		posts:  make(map[string]*models.PostDetail),
		users:  make(map[string]*models.UserDetail),
		likes:  make(map[string]map[string]bool),
		shares: make(map[string]*models.Share),
		hidden: make(map[string]map[string]time.Time),
	}
}

func (f *FakePostRepo) GetUserByID(ctx context.Context, id string) (*models.UserDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u, ok := f.users[id]; ok {
		return u, nil
	}
	return nil, models.ErrNotFound
}

func (f *FakePostRepo) CreatePost(ctx context.Context, authorID, body string, assetIDs []string) (*models.PostDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := uuid.NewString()
	p := &models.PostDetail{
		Post: models.Post{
			ID:        id,
			AuthorID:  authorID,
			Body:      body,
			CreatedAt: time.Now(),
		},
		Assets: []models.PostAssetInfo{},
	}
	for i, aid := range assetIDs {
		p.Assets = append(p.Assets, models.PostAssetInfo{
			ID:         aid,
			StorageKey: "u/" + authorID + "/" + aid + ".png",
			MimeType:   "image/png",
			SizeBytes:  1024,
			Status:     "ready",
			Position:   i,
		})
	}
	f.posts[id] = p
	return p, nil
}

func (f *FakePostRepo) CreateRepost(ctx context.Context, authorID, originalPostID, body string, assetIDs []string) (*models.PostDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	orig, ok := f.posts[originalPostID]
	if !ok || orig.DeletedAt != nil {
		return nil, models.ErrNotFound
	}
	id := uuid.NewString()
	origIDCopy := originalPostID
	origCopy := *orig
	p := &models.PostDetail{
		Post: models.Post{
			ID:                 id,
			AuthorID:           authorID,
			Body:               body,
			RepostedFromPostID: &origIDCopy,
			CreatedAt:          time.Now(),
		},
		Assets:           []models.PostAssetInfo{},
		RepostedFromPost: &origCopy,
	}
	for i, aid := range assetIDs {
		p.Assets = append(p.Assets, models.PostAssetInfo{
			ID:         aid,
			StorageKey: "u/" + authorID + "/" + aid + ".png",
			MimeType:   "image/png",
			SizeBytes:  1024,
			Status:     "ready",
			Position:   i,
		})
	}
	orig.ShareCount++
	f.posts[id] = p
	return p, nil
}

func (f *FakePostRepo) GetPostByID(ctx context.Context, id string, currentUserID *string) (*models.PostDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.posts[id]
	if !ok || p.DeletedAt != nil {
		return nil, models.ErrNotFound
	}
	pCopy := *p
	if currentUserID != nil && f.likes[id] != nil && f.likes[id][*currentUserID] {
		liked := true
		pCopy.Liked = &liked
	}
	return &pCopy, nil
}

func (f *FakePostRepo) GetDeletedPostByID(ctx context.Context, id string) (*models.PostDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.posts[id]
	if !ok || p.DeletedAt == nil {
		return nil, models.ErrNotFound
	}
	pCopy := *p
	return &pCopy, nil
}

func (f *FakePostRepo) RestorePost(ctx context.Context, id string, currentUserID *string) (*models.PostDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.posts[id]
	if !ok || p.DeletedAt == nil {
		return nil, models.ErrNotFound
	}
	p.DeletedAt = nil
	pCopy := *p
	if currentUserID != nil && f.likes[id] != nil && f.likes[id][*currentUserID] {
		liked := true
		pCopy.Liked = &liked
	}
	return &pCopy, nil
}

func (f *FakePostRepo) GetDeletedPostsByUser(ctx context.Context, userID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.PostDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var res []*models.PostDetail
	for _, p := range f.posts {
		if p.AuthorID == userID && p.DeletedAt != nil {
			pCopy := *p
			res = append(res, &pCopy)
			if len(res) >= limit {
				break
			}
		}
	}
	return res, nil
}

func (f *FakePostRepo) HidePost(ctx context.Context, userID, postID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.hidden[userID] == nil {
		f.hidden[userID] = make(map[string]time.Time)
	}
	if _, exists := f.hidden[userID][postID]; !exists {
		f.hidden[userID][postID] = time.Now()
	}
	return nil
}

func (f *FakePostRepo) UnhidePost(ctx context.Context, userID, postID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.hidden[userID] != nil {
		delete(f.hidden[userID], postID)
	}
	return nil
}

func (f *FakePostRepo) GetHiddenPosts(ctx context.Context, userID string, limit int, cursorTime *time.Time, cursorPostID string) ([]*models.PostDetail, []time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var posts []*models.PostDetail
	var times []time.Time
	for postID, hiddenAt := range f.hidden[userID] {
		p, ok := f.posts[postID]
		if !ok || p.DeletedAt != nil {
			continue
		}
		pCopy := *p
		posts = append(posts, &pCopy)
		times = append(times, hiddenAt)
		if len(posts) >= limit {
			break
		}
	}
	return posts, times, nil
}

func (f *FakePostRepo) UpdatePost(ctx context.Context, id, body string) (*models.Post, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.posts[id]
	if !ok || p.DeletedAt != nil {
		return nil, models.ErrNotFound
	}
	p.Body = body
	now := time.Now()
	p.EditedAt = &now
	return &p.Post, nil
}

func (f *FakePostRepo) SoftDeletePost(ctx context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.posts[id]
	if !ok || p.DeletedAt != nil {
		return models.ErrNotFound
	}
	now := time.Now()
	p.DeletedAt = &now
	if p.RepostedFromPostID != nil {
		if orig, ok := f.posts[*p.RepostedFromPostID]; ok {
			orig.ShareCount = max(0, orig.ShareCount-1)
		}
	}
	return nil
}

func (f *FakePostRepo) SoftDeleteRepostsByUserAndOriginalPost(ctx context.Context, userID, originalPostID string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	var ids []string
	for _, p := range f.posts {
		if p.AuthorID == userID && p.DeletedAt == nil && p.RepostedFromPostID != nil && *p.RepostedFromPostID == originalPostID {
			p.DeletedAt = &now
			ids = append(ids, p.ID)
			if orig, ok := f.posts[originalPostID]; ok {
				orig.ShareCount = max(0, orig.ShareCount-1)
			}
		}
	}
	return ids, nil
}

func (f *FakePostRepo) GetFeed(ctx context.Context, userID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.PostDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var res []*models.PostDetail
	for _, p := range f.posts {
		if p.DeletedAt == nil {
			if f.hidden[userID] != nil {
				if _, isHidden := f.hidden[userID][p.ID]; isHidden {
					continue
				}
			}
			res = append(res, p)
			if len(res) >= limit {
				break
			}
		}
	}
	return res, nil
}

func (f *FakePostRepo) GetUserPosts(ctx context.Context, targetUserID string, currentUserID *string, limit int, cursorTime *time.Time, cursorID string) ([]*models.PostDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var res []*models.PostDetail
	for _, p := range f.posts {
		if p.AuthorID == targetUserID && p.DeletedAt == nil {
			res = append(res, p)
			if len(res) >= limit {
				break
			}
		}
	}
	return res, nil
}

func (f *FakePostRepo) LikePost(ctx context.Context, userID, postID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.likes[postID] == nil {
		f.likes[postID] = make(map[string]bool)
	}
	if f.likes[postID][userID] {
		return false, nil
	}
	f.likes[postID][userID] = true
	if p, ok := f.posts[postID]; ok {
		p.LikeCount++
	}
	return true, nil
}

func (f *FakePostRepo) UnlikePost(ctx context.Context, userID, postID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.likes[postID] != nil && f.likes[postID][userID] {
		delete(f.likes[postID], userID)
		if p, ok := f.posts[postID]; ok {
			p.LikeCount = max(0, p.LikeCount-1)
		}
		return true, nil
	}
	return false, nil
}

func (f *FakePostRepo) CreateShare(ctx context.Context, userID, postID string, quote *string) (*models.Share, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := &models.Share{
		ID:        uuid.NewString(),
		UserID:    userID,
		PostID:    postID,
		Quote:     quote,
		CreatedAt: time.Now(),
	}
	f.shares[s.ID] = s
	if p, ok := f.posts[postID]; ok {
		p.ShareCount++
	}
	return s, nil
}

func (f *FakePostRepo) AddHistory(ctx context.Context, userID string, action models.HistoryAction, entityType, entityID *string, metadata map[string]any) (*models.HistoryItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !action.IsValid() {
		return nil, fmt.Errorf("invalid history action: %q", action)
	}
	if metadata == nil {
		metadata = map[string]any{}
	}
	item := &models.HistoryItem{
		ID:         uuid.NewString(),
		UserID:     userID,
		Action:     action,
		EntityType: entityType,
		EntityID:   entityID,
		Metadata:   metadata,
		CreatedAt:  time.Now(),
	}
	f.history = append(f.history, item)
	return item, nil
}

func (f *FakePostRepo) DeleteHistoryByActionEntity(ctx context.Context, userID string, action models.HistoryAction, entityType, entityID string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !action.IsValid() {
		return 0, fmt.Errorf("invalid history action: %q", action)
	}
	var kept []*models.HistoryItem
	var removed int64
	for _, h := range f.history {
		matchEntityType := h.EntityType != nil && *h.EntityType == entityType
		matchEntityID := h.EntityID != nil && *h.EntityID == entityID
		if h.UserID == userID && h.Action == action && matchEntityType && matchEntityID {
			removed++
			continue
		}
		kept = append(kept, h)
	}
	f.history = kept
	return removed, nil
}

type FakeCommentRepo struct {
	mu       sync.Mutex
	comments map[string]*models.CommentDetail
	posts    map[string]*models.PostDetail
	history  []*models.HistoryItem
}

func newFakeCommentRepo() *FakeCommentRepo {
	return &FakeCommentRepo{
		comments: make(map[string]*models.CommentDetail),
		posts:    make(map[string]*models.PostDetail),
	}
}

func (f *FakeCommentRepo) GetPostByID(ctx context.Context, id string, currentUserID *string) (*models.PostDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p, ok := f.posts[id]; ok && p.DeletedAt == nil {
		return p, nil
	}
	return nil, models.ErrNotFound
}

func (f *FakeCommentRepo) CreateComment(ctx context.Context, postID, authorID, body string) (*models.CommentDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := &models.CommentDetail{
		Comment: models.Comment{
			ID:        uuid.NewString(),
			PostID:    postID,
			AuthorID:  authorID,
			Body:      body,
			CreatedAt: time.Now(),
		},
	}
	f.comments[c.ID] = c
	if p, ok := f.posts[postID]; ok {
		p.CommentCount++
	}
	return c, nil
}

func (f *FakeCommentRepo) GetCommentByID(ctx context.Context, id string) (*models.Comment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c, ok := f.comments[id]; ok {
		return &c.Comment, nil
	}
	return nil, models.ErrNotFound
}

func (f *FakeCommentRepo) GetCommentsByPostID(ctx context.Context, postID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.CommentDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var res []*models.CommentDetail
	for _, c := range f.comments {
		if c.PostID == postID && c.DeletedAt == nil {
			res = append(res, c)
			if len(res) >= limit {
				break
			}
		}
	}
	return res, nil
}

func (f *FakeCommentRepo) SoftDeleteComment(ctx context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c, ok := f.comments[id]; ok && c.DeletedAt == nil {
		now := time.Now()
		c.DeletedAt = &now
		if p, ok := f.posts[c.PostID]; ok {
			p.CommentCount = max(0, p.CommentCount-1)
		}
		return nil
	}
	return models.ErrNotFound
}

func (f *FakeCommentRepo) AddHistory(ctx context.Context, userID string, action models.HistoryAction, entityType, entityID *string, metadata map[string]any) (*models.HistoryItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !action.IsValid() {
		return nil, fmt.Errorf("invalid history action: %q", action)
	}
	if metadata == nil {
		metadata = map[string]any{}
	}
	item := &models.HistoryItem{
		ID:         uuid.NewString(),
		UserID:     userID,
		Action:     action,
		EntityType: entityType,
		EntityID:   entityID,
		Metadata:   metadata,
		CreatedAt:  time.Now(),
	}
	f.history = append(f.history, item)
	return item, nil
}

func (f *FakeCommentRepo) DeleteHistoryByActionEntity(ctx context.Context, userID string, action models.HistoryAction, entityType, entityID string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !action.IsValid() {
		return 0, fmt.Errorf("invalid history action: %q", action)
	}
	var kept []*models.HistoryItem
	var removed int64
	for _, h := range f.history {
		matchEntityType := h.EntityType != nil && *h.EntityType == entityType
		matchEntityID := h.EntityID != nil && *h.EntityID == entityID
		if h.UserID == userID && h.Action == action && matchEntityType && matchEntityID {
			removed++
			continue
		}
		kept = append(kept, h)
	}
	f.history = kept
	return removed, nil
}

type FakeAssetRepo struct {
	mu     sync.Mutex
	assets map[string]*models.Asset
}

func newFakeAssetRepo() *FakeAssetRepo {
	return &FakeAssetRepo{assets: make(map[string]*models.Asset)}
}

func (f *FakeAssetRepo) CreateAsset(ctx context.Context, id, ownerID, kind, bucket, storageKey, mimeType string, sizeBytes int64) (*models.Asset, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := &models.Asset{
		ID:              id,
		OwnerID:         ownerID,
		Kind:            kind,
		StorageBucket:   bucket,
		StorageKey:      storageKey,
		MimeType:        mimeType,
		SizeBytes:       sizeBytes,
		Status:          "pending",
		UploadExpiresAt: time.Now().Add(1 * time.Hour),
		CreatedAt:       time.Now(),
	}
	f.assets[id] = a
	return a, nil
}

func (f *FakeAssetRepo) GetAssetByID(ctx context.Context, id string) (*models.Asset, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if a, ok := f.assets[id]; ok {
		return a, nil
	}
	return nil, models.ErrNotFound
}

func (f *FakeAssetRepo) CompleteAsset(ctx context.Context, id string) (*models.Asset, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if a, ok := f.assets[id]; ok {
		a.Status = "ready"
		now := time.Now()
		a.CompletedAt = &now
		return a, nil
	}
	return nil, models.ErrNotFound
}

func (f *FakeAssetRepo) GetExpiredPendingAssets(ctx context.Context) ([]*models.Asset, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var res []*models.Asset
	for _, a := range f.assets {
		if a.Status == "pending" && a.UploadExpiresAt.Before(time.Now()) {
			res = append(res, a)
		}
	}
	return res, nil
}

func (f *FakeAssetRepo) DeleteAssets(ctx context.Context, ids []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, id := range ids {
		delete(f.assets, id)
	}
	return nil
}

type FakeSearchRepo struct {
	users    []*models.UserDetail
	posts    []*models.PostDetail
	comments []*models.CommentDetail
}

func (f *FakeSearchRepo) SearchUsers(ctx context.Context, q string, limit, offset int) ([]*models.UserDetail, error) {
	return f.users, nil
}

func (f *FakeSearchRepo) SearchPosts(ctx context.Context, q string, currentUserID *string, limit, offset int) ([]*models.PostDetail, error) {
	return f.posts, nil
}

func (f *FakeSearchRepo) SearchComments(ctx context.Context, q string, limit, offset int) ([]*models.CommentDetail, error) {
	return f.comments, nil
}

func (f *FakeSearchRepo) GetPostsByIDs(ctx context.Context, ids []string, currentUserID *string) ([]*models.PostDetail, error) {
	byID := make(map[string]*models.PostDetail, len(f.posts))
	for _, p := range f.posts {
		byID[p.ID] = p
	}
	var out []*models.PostDetail
	for _, id := range ids {
		if p, ok := byID[id]; ok {
			out = append(out, p)
		}
	}
	return out, nil
}

func (f *FakeSearchRepo) GetUsersByIDs(ctx context.Context, ids []string) ([]*models.UserDetail, error) {
	byID := make(map[string]*models.UserDetail, len(f.users))
	for _, u := range f.users {
		byID[u.ID] = u
	}
	var out []*models.UserDetail
	for _, id := range ids {
		if u, ok := byID[id]; ok {
			out = append(out, u)
		}
	}
	return out, nil
}

func (f *FakeSearchRepo) GetCommentsByIDs(ctx context.Context, ids []string) ([]*models.CommentDetail, error) {
	byID := make(map[string]*models.CommentDetail, len(f.comments))
	for _, c := range f.comments {
		byID[c.ID] = c
	}
	var out []*models.CommentDetail
	for _, id := range ids {
		if c, ok := byID[id]; ok {
			out = append(out, c)
		}
	}
	return out, nil
}

type MockStorageClient struct {
	mu      sync.Mutex
	objects map[string]int64
	signErr error
}

func newMockStorageClient() *MockStorageClient {
	return &MockStorageClient{objects: make(map[string]int64)}
}

func (m *MockStorageClient) CreateSignedUploadURL(ctx context.Context, bucket, objectKey string) (string, error) {
	if m.signErr != nil {
		return "", m.signErr
	}
	return "https://storage.local/upload/" + bucket + "/" + objectKey, nil
}

func (m *MockStorageClient) VerifyObject(ctx context.Context, bucket, objectKey string, expectedSize int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	size, ok := m.objects[objectKey]
	if !ok {
		return storage.ErrObjectNotFound
	}
	if size != expectedSize {
		return storage.ErrSizeMismatch
	}
	return nil
}

func (m *MockStorageClient) DeleteObjects(ctx context.Context, bucket string, objectKeys []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, k := range objectKeys {
		delete(m.objects, k)
	}
	return nil
}

func testConfig() *config.Config {
	return &config.Config{
		JWTSecret:         []byte("12345678901234567890123456789012"),
		JWTIssuer:         "test-api",
		AccessTokenTTL:    15 * time.Minute,
		RefreshTokenTTL:   720 * time.Hour,
		SignupTokenTTL:    10 * time.Minute,
		OTPHMACKey:        []byte("12345678901234567890123456789012"),
		OTPTTL:            10 * time.Minute,
		OTPResendCooldown: 60 * time.Second,
		OTPMaxAttempts:    5,
	}
}

// ---------------------------------------------------------------------------
// 1. Ownership Rules Tests
// ---------------------------------------------------------------------------

func TestService_OwnershipRules(t *testing.T) {
	ctx := context.Background()

	t.Run("PostService_UpdatePost_Ownership", func(t *testing.T) {
		repo := newFakePostRepo()
		svc := services.NewPostService(repo, "https://storage.local")

		authorID := uuid.NewString()
		adminID := uuid.NewString()
		intruderID := uuid.NewString()

		post, _ := repo.CreatePost(ctx, authorID, "Initial body", nil)

		tests := []struct {
			name        string
			userID      string
			role        string
			expectError error
		}{
			{"Author can edit", authorID, "user", nil},
			{"Admin can edit", adminID, "admin", nil},
			{"Non-author non-admin cannot edit", intruderID, "user", services.ErrForbidden},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, err := svc.UpdatePost(ctx, post.ID, tt.userID, tt.role, "Updated body")
				if !errors.Is(err, tt.expectError) {
					t.Errorf("expected error %v, got %v", tt.expectError, err)
				}
			})
		}
	})

	t.Run("PostService_DeletePost_Ownership", func(t *testing.T) {
		authorID := uuid.NewString()
		adminID := uuid.NewString()
		intruderID := uuid.NewString()

		tests := []struct {
			name        string
			userID      string
			role        string
			expectError error
		}{
			{"Author can delete", authorID, "user", nil},
			{"Admin can delete", adminID, "admin", nil},
			{"Non-author cannot delete", intruderID, "user", services.ErrForbidden},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				repo := newFakePostRepo()
				svc := services.NewPostService(repo, "https://storage.local")
				post, _ := repo.CreatePost(ctx, authorID, "Post to delete", nil)

				err := svc.DeletePost(ctx, post.ID, tt.userID, tt.role)
				if !errors.Is(err, tt.expectError) {
					t.Errorf("expected error %v, got %v", tt.expectError, err)
				}
			})
		}
	})

	t.Run("CommentService_DeleteComment_Ownership", func(t *testing.T) {
		postID := uuid.NewString()
		commenterID := uuid.NewString()
		adminID := uuid.NewString()
		otherUserID := uuid.NewString()

		tests := []struct {
			name        string
			userID      string
			role        string
			expectError error
		}{
			{"Author can delete comment", commenterID, "user", nil},
			{"Admin can delete comment", adminID, "admin", nil},
			{"Non-author cannot delete comment", otherUserID, "user", services.ErrForbidden},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				repo := newFakeCommentRepo()
				svc := services.NewCommentService(repo, "https://storage.local")
				comm, _ := repo.CreateComment(ctx, postID, commenterID, "Nice post")

				err := svc.DeleteComment(ctx, comm.ID, tt.userID, tt.role)
				if !errors.Is(err, tt.expectError) {
					t.Errorf("expected error %v, got %v", tt.expectError, err)
				}
			})
		}
	})

	t.Run("AssetService_CompleteAsset_Ownership", func(t *testing.T) {
		assetID := uuid.NewString()
		ownerID := uuid.NewString()
		adminID := uuid.NewString()
		intruderID := uuid.NewString()

		tests := []struct {
			name        string
			userID      string
			role        string
			expectError error
		}{
			{"Owner can complete asset", ownerID, "user", nil},
			{"Admin can complete asset", adminID, "admin", nil},
			{"Non-owner non-admin cannot complete asset", intruderID, "user", services.ErrForbidden},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				repo := newFakeAssetRepo()
				store := newMockStorageClient()
				svc := services.NewAssetService(repo, store, "media", "https://storage.local")

				asset, _ := repo.CreateAsset(ctx, assetID, ownerID, "post_image", "media", fmt.Sprintf("u/%s/%s.png", ownerID, assetID), "image/png", 1024)
				store.objects[asset.StorageKey] = 1024

				_, err := svc.CompleteAsset(ctx, asset.ID, tt.userID, tt.role)
				if !errors.Is(err, tt.expectError) {
					t.Errorf("expected error %v, got %v", tt.expectError, err)
				}
			})
		}
	})
}

// ---------------------------------------------------------------------------
// 2. OTP Attempt Limits Tests
// ---------------------------------------------------------------------------

func TestAuthService_OTPAttemptLimits(t *testing.T) {
	cfg := testConfig()
	ctx := context.Background()

	tests := []struct {
		name          string
		attemptsPrior int
		expectError   error
	}{
		{"Attempt 1 with wrong code fails with ErrInvalidCredentials", 0, services.ErrInvalidCredentials},
		{"Attempt 3 with wrong code fails with ErrInvalidCredentials", 2, services.ErrInvalidCredentials},
		{"Attempt 4 with wrong code fails with ErrInvalidCredentials", 3, services.ErrInvalidCredentials},
		{"Attempt 5 (reaching limit) fails with ErrInvalidCredentials", 4, services.ErrInvalidCredentials},
		{"Attempt 6 (exceeding limit) fails with ErrTooManyAttempts", 5, services.ErrTooManyAttempts},
		{"Attempt 7 (already blocked) fails with ErrTooManyAttempts", 6, services.ErrTooManyAttempts},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeAuthRepo()
			mockMail := mailer.NewMockMailer()
			svc := services.NewAuthService(repo, mockMail, cfg)

			email := "user@example.com"
			codeHash := auth.HashOTP("123456", cfg.OTPHMACKey)
			_ = repo.CreateLoginCode(ctx, email, codeHash, time.Now().Add(10*time.Minute))
			activeCode, _ := repo.GetLatestActiveCode(ctx, email)
			activeCode.Attempts = int16(tt.attemptsPrior)

			_, err := svc.VerifyCode(ctx, email, "999999", "agent")
			if !errors.Is(err, tt.expectError) {
				t.Errorf("for %d prior attempts: expected %v, got %v", tt.attemptsPrior, tt.expectError, err)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 3. Request Cooldown Tests
// ---------------------------------------------------------------------------

func TestAuthService_RequestCooldown(t *testing.T) {
	cfg := testConfig()
	ctx := context.Background()

	tests := []struct {
		name               string
		hasRecentCode      bool
		expectedEmailsSent int
	}{
		{
			name:               "First request sends email",
			hasRecentCode:      false,
			expectedEmailsSent: 1,
		},
		{
			name:               "Second request within cooldown is dropped silently",
			hasRecentCode:      true,
			expectedEmailsSent: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeAuthRepo()
			mockMail := mailer.NewMockMailer()
			svc := services.NewAuthService(repo, mockMail, cfg)

			email := "cool@example.com"
			if tt.hasRecentCode {
				_ = repo.CreateLoginCode(ctx, email, "somehash", time.Now().Add(10*time.Minute))
			}

			err := svc.RequestCode(ctx, email)
			if err != nil {
				t.Fatalf("RequestCode returned error: %v", err)
			}

			if len(mockMail.SentMessages) != tt.expectedEmailsSent {
				t.Errorf("expected %d sent messages, got %d", tt.expectedEmailsSent, len(mockMail.SentMessages))
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 4. Age Validation Tests (>= 13 years old)
// ---------------------------------------------------------------------------

func TestAuthService_AgeValidation(t *testing.T) {
	cfg := testConfig()
	ctx := context.Background()

	now := time.Now()
	thirteenYearsAgo := now.AddDate(-13, 0, 0).Format("2006-01-02")
	twentyYearsAgo := now.AddDate(-20, 0, 0).Format("2006-01-02")
	twelveYearsAgo := now.AddDate(-12, 0, 0).Format("2006-01-02")
	fiveYearsAgo := now.AddDate(-5, 0, 0).Format("2006-01-02")

	tests := []struct {
		name        string
		birthdate   string
		expectError error
	}{
		{"Exactly 13 years old succeeds", thirteenYearsAgo, nil},
		{"20 years old succeeds", twentyYearsAgo, nil},
		{"12 years old fails with ErrUnderage", twelveYearsAgo, services.ErrUnderage},
		{"5 years old fails with ErrUnderage", fiveYearsAgo, services.ErrUnderage},
		{"Invalid date format fails", "not-a-date", services.ErrInvalidBirthdate},
		{"Bad format month fails", "2010/05/05", services.ErrInvalidBirthdate},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeAuthRepo()
			mockMail := mailer.NewMockMailer()
			svc := services.NewAuthService(repo, mockMail, cfg)

			signupToken, _ := auth.GenerateSignupToken("newuser@example.com", cfg.JWTSecret, cfg.JWTIssuer, 10*time.Minute)

			_, _, err := svc.Signup(ctx, signupToken, "valid_user", "Valid Name", tt.birthdate, "agent")
			if !errors.Is(err, tt.expectError) {
				t.Errorf("for birthdate %s: expected %v, got %v", tt.birthdate, tt.expectError, err)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 5. Username Rules Tests (3-20 chars, ^[a-z0-9_]{3,20}$)
// ---------------------------------------------------------------------------

func TestAuthService_UsernameRules(t *testing.T) {
	cfg := testConfig()
	ctx := context.Background()

	tests := []struct {
		name        string
		username    string
		expectError error
	}{
		{"Valid standard username", "johndoe", nil},
		{"Valid with numbers and underscores", "john_123", nil},
		{"Valid minimum 3 chars", "abc", nil},
		{"Valid maximum 20 chars", "abcdefghijklmnopqrst", nil},
		{"Too short (2 chars)", "ab", services.ErrInvalidUsername},
		{"Too long (21 chars)", "abcdefghijklmnopqrstu", services.ErrInvalidUsername},
		{"Contains uppercase letters", "JohnDoe", services.ErrInvalidUsername},
		{"Contains hyphen", "john-doe", services.ErrInvalidUsername},
		{"Contains space", "john doe", services.ErrInvalidUsername},
		{"Contains special characters", "john@doe", services.ErrInvalidUsername},
		{"Contains dots", "john.doe", services.ErrInvalidUsername},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeAuthRepo()
			mockMail := mailer.NewMockMailer()
			svc := services.NewAuthService(repo, mockMail, cfg)

			signupToken, _ := auth.GenerateSignupToken("newuser@example.com", cfg.JWTSecret, cfg.JWTIssuer, 10*time.Minute)

			_, _, err := svc.Signup(ctx, signupToken, tt.username, "Valid Name", "2000-01-01", "agent")
			if !errors.Is(err, tt.expectError) {
				t.Errorf("for username %s: expected error %v, got %v", tt.username, tt.expectError, err)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 6. Refresh Token Reuse Detection Tests
// ---------------------------------------------------------------------------

func TestAuthService_RefreshTokenReuseDetection(t *testing.T) {
	cfg := testConfig()
	ctx := context.Background()

	t.Run("Reusing rotated token revokes all user sessions", func(t *testing.T) {
		repo := newFakeAuthRepo()
		mockMail := mailer.NewMockMailer()
		svc := services.NewAuthService(repo, mockMail, cfg)

		u, _ := repo.CreateUser(ctx, "refreshtest", "refresh@example.com", "Refresh Test", time.Date(1995, 1, 1, 0, 0, 0, 0, time.UTC), "user")

		rawToken, _ := auth.GenerateRefreshToken()
		tokenHash := auth.HashRefreshToken(rawToken)
		_ = repo.CreateRefreshToken(ctx, u.ID, tokenHash, nil, time.Now().Add(30*24*time.Hour))

		tokens1, err := svc.RefreshToken(ctx, rawToken, "agent-1")
		if err != nil {
			t.Fatalf("first refresh failed: %v", err)
		}

		_, err = svc.RefreshToken(ctx, rawToken, "agent-hacker")
		if !errors.Is(err, services.ErrTokenRevoked) {
			t.Fatalf("expected ErrTokenRevoked on reuse, got %v", err)
		}

		if !repo.revokedUsers[u.ID] {
			t.Errorf("expected RevokeAllUserRefreshTokens to be called on token reuse")
		}

		_, err = svc.RefreshToken(ctx, tokens1.RefreshToken, "agent-1")
		if !errors.Is(err, services.ErrTokenRevoked) {
			t.Errorf("expected new token to also be revoked after reuse incident, got %v", err)
		}
	})

	t.Run("Expired refresh token fails", func(t *testing.T) {
		repo := newFakeAuthRepo()
		mockMail := mailer.NewMockMailer()
		svc := services.NewAuthService(repo, mockMail, cfg)

		u, _ := repo.CreateUser(ctx, "expireduser", "exp@example.com", "Exp User", time.Date(1995, 1, 1, 0, 0, 0, 0, time.UTC), "user")

		rawToken, _ := auth.GenerateRefreshToken()
		tokenHash := auth.HashRefreshToken(rawToken)
		_ = repo.CreateRefreshToken(ctx, u.ID, tokenHash, nil, time.Now().Add(-1*time.Hour))

		_, err := svc.RefreshToken(ctx, rawToken, "agent")
		if !errors.Is(err, services.ErrTokenExpired) {
			t.Fatalf("expected ErrTokenExpired, got %v", err)
		}
	})
}

// ---------------------------------------------------------------------------
// 7. Additional Service Rules & Edge Cases (High Coverage)
// ---------------------------------------------------------------------------

func TestServices_AdditionalRules(t *testing.T) {
	ctx := context.Background()

	t.Run("PostService_Creation_Validation", func(t *testing.T) {
		repo := newFakePostRepo()
		svc := services.NewPostService(repo, "https://storage.local")
		authorID := uuid.NewString()
		assetID := uuid.NewString()

		_, err := svc.CreatePost(ctx, authorID, "   ", []string{})
		if !errors.Is(err, services.ErrValidation) {
			t.Errorf("expected ErrValidation on empty body and no images, got %v", err)
		}

		longBody := strings.Repeat("a", 2001)
		_, err = svc.CreatePost(ctx, authorID, longBody, nil)
		if !errors.Is(err, services.ErrValidation) {
			t.Errorf("expected ErrValidation on body > 2000 chars, got %v", err)
		}

		p, err := svc.CreatePost(ctx, authorID, "", []string{assetID})
		if err != nil || p == nil {
			t.Fatalf("expected success with asset only, got %v", err)
		}
	})

	t.Run("PostService_SharePost_Validation", func(t *testing.T) {
		repo := newFakePostRepo()
		svc := services.NewPostService(repo, "https://storage.local")
		authorID := uuid.NewString()
		userID := uuid.NewString()
		nonExistentID := uuid.NewString()
		p, _ := repo.CreatePost(ctx, authorID, "Post to share", nil)

		longQuote := strings.Repeat("q", 501)
		_, err := svc.SharePost(ctx, userID, p.ID, &longQuote)
		if !errors.Is(err, services.ErrValidation) {
			t.Errorf("expected ErrValidation on quote > 500, got %v", err)
		}

		quote := "Nice"
		_, err = svc.SharePost(ctx, userID, nonExistentID, &quote)
		if !errors.Is(err, services.ErrNotFound) {
			t.Errorf("expected ErrNotFound on nonexistent post share, got %v", err)
		}

		sh, err := svc.SharePost(ctx, userID, p.ID, &quote)
		if err != nil || sh == nil {
			t.Fatalf("expected valid share, got %v", err)
		}
	})

	t.Run("UserService_Follow_SelfFollow", func(t *testing.T) {
		repo := newFakeUserRepo()
		svc := services.NewUserService(repo, "https://storage.local")
		userID := uuid.NewString()

		_, err := svc.FollowUser(ctx, userID, userID)
		if !errors.Is(err, services.ErrSelfFollow) {
			t.Errorf("expected ErrSelfFollow, got %v", err)
		}
	})

	t.Run("AssetService_Validation", func(t *testing.T) {
		repo := newFakeAssetRepo()
		store := newMockStorageClient()
		svc := services.NewAssetService(repo, store, "media", "https://storage.local")
		ownerID := uuid.NewString()

		_, _, err := svc.CreateAsset(ctx, ownerID, "post_image", "image/png", 5242881)
		if !errors.Is(err, services.ErrPayloadTooLarge) {
			t.Errorf("expected ErrPayloadTooLarge, got %v", err)
		}

		_, _, err = svc.CreateAsset(ctx, ownerID, "post_image", "image/png", 0)
		if !errors.Is(err, services.ErrValidation) {
			t.Errorf("expected ErrValidation on size < 1, got %v", err)
		}

		_, _, err = svc.CreateAsset(ctx, ownerID, "post_image", "image/gif", 1024)
		if !errors.Is(err, services.ErrValidation) {
			t.Errorf("expected ErrValidation on invalid mime, got %v", err)
		}

		_, _, err = svc.CreateAsset(ctx, ownerID, "invalid_kind", "image/png", 1024)
		if !errors.Is(err, services.ErrValidation) {
			t.Errorf("expected ErrValidation on invalid kind, got %v", err)
		}
	})

	t.Run("SearchService_Validation", func(t *testing.T) {
		repo := &FakeSearchRepo{}
		svc := services.NewSearchService(repo, "https://storage.local")

		_, err := svc.Search(ctx, "", "posts", nil, 20, "")
		if !errors.Is(err, services.ErrValidation) {
			t.Errorf("expected ErrValidation on empty q, got %v", err)
		}

		_, err = svc.Search(ctx, strings.Repeat("x", 201), "posts", nil, 20, "")
		if !errors.Is(err, services.ErrValidation) {
			t.Errorf("expected ErrValidation on q > 200, got %v", err)
		}

		_, err = svc.Search(ctx, "query", "unknown", nil, 20, "")
		if !errors.Is(err, services.ErrValidation) {
			t.Errorf("expected ErrValidation on invalid type, got %v", err)
		}
	})
}

// ---------------------------------------------------------------------------
// 8. Full Coverage Suite for UserService, PostService, CommentService, etc.
// ---------------------------------------------------------------------------

func TestUserService_FullSuite(t *testing.T) {
	ctx := context.Background()
	repo := newFakeUserRepo()
	svc := services.NewUserService(repo, "https://storage.local")

	u1ID := uuid.NewString()
	u2ID := uuid.NewString()
	aid := uuid.NewString()
	nonExistentID := uuid.NewString()

	u1 := &models.UserDetail{
		ID:             u1ID,
		Username:       "alice",
		Email:          "alice@example.com",
		DisplayName:    "Alice",
		Birthdate:      time.Date(1995, 1, 1, 0, 0, 0, 0, time.UTC),
		Role:           "user",
		FollowerCount:  10,
		FollowingCount: 5,
		CreatedAt:      time.Now(),
	}
	u2 := &models.UserDetail{
		ID:          u2ID,
		Username:    "bob",
		Email:       "bob@example.com",
		DisplayName: "Bob",
		Birthdate:   time.Date(1998, 2, 2, 0, 0, 0, 0, time.UTC),
		Role:        "user",
		CreatedAt:   time.Now(),
	}
	repo.users[u1ID] = u1
	repo.users[u2ID] = u2

	p, err := svc.GetProfile(ctx, "alice")
	if err != nil || p.Username != "alice" {
		t.Fatalf("failed GetProfile: %v", err)
	}
	_, err = svc.GetProfile(ctx, "nonexistent")
	if !errors.Is(err, services.ErrNotFound) {
		t.Errorf("expected ErrNotFound for nonexistent user, got %v", err)
	}

	me, err := svc.GetMe(ctx, u1ID)
	if err != nil || me.Email != "alice@example.com" {
		t.Fatalf("failed GetMe: %v", err)
	}
	_, err = svc.GetMe(ctx, nonExistentID)
	if !errors.Is(err, services.ErrNotFound) {
		t.Errorf("expected ErrNotFound for nonexistent me, got %v", err)
	}

	longName := strings.Repeat("n", 51)
	_, err = svc.UpdateMe(ctx, u1ID, &longName, nil, false)
	if !errors.Is(err, services.ErrValidation) {
		t.Errorf("expected ErrValidation on long displayName, got %v", err)
	}
	emptyName := ""
	_, err = svc.UpdateMe(ctx, u1ID, &emptyName, nil, false)
	if !errors.Is(err, services.ErrValidation) {
		t.Errorf("expected ErrValidation on empty displayName, got %v", err)
	}
	newName := "Alice New"
	updated, err := svc.UpdateMe(ctx, u1ID, &newName, &aid, false)
	if err != nil || updated.DisplayName != "Alice New" {
		t.Fatalf("failed UpdateMe: %v", err)
	}
	cleared, err := svc.UpdateMe(ctx, u1ID, nil, nil, true)
	if err != nil || cleared.AvatarURL != nil {
		t.Fatalf("failed clearing avatar: %v", err)
	}

	_, err = svc.FollowUser(ctx, u1ID, nonExistentID)
	if !errors.Is(err, services.ErrNotFound) {
		t.Errorf("expected ErrNotFound following nonexistent user, got %v", err)
	}
	ok, err := svc.FollowUser(ctx, u1ID, u2ID)
	if err != nil || !ok {
		t.Fatalf("failed follow user: %v", err)
	}

	_, err = svc.UnfollowUser(ctx, u1ID, nonExistentID)
	if !errors.Is(err, services.ErrNotFound) {
		t.Errorf("expected ErrNotFound unfollowing nonexistent user, got %v", err)
	}
	ok, err = svc.UnfollowUser(ctx, u1ID, u2ID)
	if err != nil || ok {
		t.Fatalf("failed unfollow user: %v", err)
	}

	_, _ = svc.FollowUser(ctx, u1ID, u2ID)

	fList, err := svc.GetFollowers(ctx, u2ID, u1ID, 10, "")
	if err != nil || len(fList.Data) == 0 {
		t.Fatalf("failed GetFollowers: %v", err)
	}
	_, err = svc.GetFollowers(ctx, nonExistentID, u1ID, 10, "")
	if !errors.Is(err, services.ErrNotFound) {
		t.Errorf("expected ErrNotFound on GetFollowers for nonexistent user, got %v", err)
	}
	_, err = svc.GetFollowers(ctx, u2ID, u1ID, 10, "invalid-cursor-encoding")
	if !errors.Is(err, services.ErrValidation) {
		t.Errorf("expected ErrValidation on invalid cursor, got %v", err)
	}

	followingList, err := svc.GetFollowing(ctx, u1ID, u1ID, 10, "")
	if err != nil || len(followingList.Data) == 0 {
		t.Fatalf("failed GetFollowing: %v", err)
	}
	_, err = svc.GetFollowing(ctx, nonExistentID, u1ID, 10, "")
	if !errors.Is(err, services.ErrNotFound) {
		t.Errorf("expected ErrNotFound on GetFollowing for nonexistent user, got %v", err)
	}
	_, err = svc.GetFollowing(ctx, u1ID, u1ID, 10, "invalid-cursor-encoding")
	if !errors.Is(err, services.ErrValidation) {
		t.Errorf("expected ErrValidation on invalid cursor, got %v", err)
	}
}

func TestPostService_FullSuite(t *testing.T) {
	ctx := context.Background()
	repo := newFakePostRepo()
	svc := services.NewPostService(repo, "https://storage.local")

	authorID := uuid.NewString()
	asset1 := uuid.NewString()
	asset2 := uuid.NewString()
	nonExistentID := uuid.NewString()
	likerID := uuid.NewString()

	u := &models.UserDetail{ID: authorID, Username: "auth", DisplayName: "Auth User"}
	repo.users[authorID] = u

	p, err := svc.CreatePost(ctx, authorID, "Valid post body", []string{asset1, asset2})
	if err != nil || p == nil {
		t.Fatalf("failed CreatePost: %v", err)
	}

	gp, err := svc.GetPost(ctx, p.ID, nil)
	if err != nil || gp.ID != p.ID {
		t.Fatalf("failed GetPost: %v", err)
	}
	_, err = svc.GetPost(ctx, nonExistentID, nil)
	if !errors.Is(err, services.ErrNotFound) {
		t.Errorf("expected ErrNotFound on nonexistent GetPost, got %v", err)
	}

	_, err = svc.UpdatePost(ctx, p.ID, authorID, "user", "")
	if !errors.Is(err, services.ErrValidation) {
		t.Errorf("expected ErrValidation on empty post update, got %v", err)
	}
	_, err = svc.UpdatePost(ctx, p.ID, authorID, "user", strings.Repeat("x", 2001))
	if !errors.Is(err, services.ErrValidation) {
		t.Errorf("expected ErrValidation on post update > 2000 chars, got %v", err)
	}
	up, err := svc.UpdatePost(ctx, p.ID, authorID, "user", "Valid update")
	if err != nil || up.Body != "Valid update" {
		t.Fatalf("failed valid UpdatePost: %v", err)
	}

	liked, err := svc.LikePost(ctx, likerID, p.ID)
	if err != nil || !liked {
		t.Fatalf("failed LikePost: %v", err)
	}
	_, err = svc.LikePost(ctx, likerID, nonExistentID)
	if !errors.Is(err, services.ErrNotFound) {
		t.Errorf("expected ErrNotFound on liking nonexistent post, got %v", err)
	}

	unliked, err := svc.UnlikePost(ctx, likerID, p.ID)
	if err != nil || unliked {
		t.Fatalf("failed UnlikePost: %v", err)
	}
	_, err = svc.UnlikePost(ctx, likerID, nonExistentID)
	if !errors.Is(err, services.ErrNotFound) {
		t.Errorf("expected ErrNotFound on unliking nonexistent post, got %v", err)
	}

	feed, err := svc.GetFeed(ctx, authorID, 10, "")
	if err != nil || len(feed.Data) == 0 {
		t.Fatalf("failed GetFeed: %v", err)
	}
	_, err = svc.GetFeed(ctx, authorID, 10, "bad-cursor")
	if !errors.Is(err, services.ErrValidation) {
		t.Errorf("expected ErrValidation on bad feed cursor, got %v", err)
	}

	uPosts, err := svc.GetUserPosts(ctx, authorID, nil, 10, "")
	if err != nil || len(uPosts.Data) == 0 {
		t.Fatalf("failed GetUserPosts: %v", err)
	}
	_, err = svc.GetUserPosts(ctx, nonExistentID, nil, 10, "")
	if !errors.Is(err, services.ErrNotFound) {
		t.Errorf("expected ErrNotFound on GetUserPosts for nonexistent user, got %v", err)
	}
	_, err = svc.GetUserPosts(ctx, authorID, nil, 10, "bad-cursor")
	if !errors.Is(err, services.ErrValidation) {
		t.Errorf("expected ErrValidation on bad user posts cursor, got %v", err)
	}
}

func TestPostService_DeletedPosts_Restore_And_HiddenPosts(t *testing.T) {
	ctx := context.Background()
	repo := newFakePostRepo()
	svc := services.NewPostService(repo, "https://storage.local")

	authorID := uuid.NewString()
	otherUserID := uuid.NewString()
	adminID := uuid.NewString()

	p1, err := svc.CreatePost(ctx, authorID, "Post 1", nil)
	if err != nil {
		t.Fatalf("CreatePost failed: %v", err)
	}
	p2, err := svc.CreatePost(ctx, authorID, "Post 2 to delete", nil)
	if err != nil {
		t.Fatalf("CreatePost failed: %v", err)
	}

	if err := svc.DeletePost(ctx, p2.ID, authorID, "user"); err != nil {
		t.Fatalf("DeletePost failed: %v", err)
	}

	if _, err := svc.GetPost(ctx, p2.ID, nil); !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for deleted post, got %v", err)
	}

	delList, err := svc.GetDeletedPosts(ctx, authorID, 20, "")
	if err != nil {
		t.Fatalf("GetDeletedPosts failed: %v", err)
	}
	if len(delList.Data) != 1 || delList.Data[0].ID != p2.ID {
		t.Fatalf("expected deleted post %s in list, got %+v", p2.ID, delList.Data)
	}

	if _, err := svc.RestorePost(ctx, p2.ID, otherUserID, "user"); !errors.Is(err, services.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for non-owner restore, got %v", err)
	}

	restored, err := svc.RestorePost(ctx, p2.ID, authorID, "user")
	if err != nil || restored.ID != p2.ID {
		t.Fatalf("RestorePost failed: %v", err)
	}
	if _, err := svc.GetPost(ctx, p2.ID, nil); err != nil {
		t.Fatalf("expected restored post to be visible via GetPost, got %v", err)
	}

	if err := svc.DeletePost(ctx, p2.ID, authorID, "user"); err != nil {
		t.Fatalf("DeletePost failed: %v", err)
	}
	if _, err := svc.RestorePost(ctx, p2.ID, adminID, "admin"); err != nil {
		t.Fatalf("RestorePost as admin failed: %v", err)
	}

	if err := svc.HidePost(ctx, otherUserID, p1.ID); err != nil {
		t.Fatalf("HidePost failed: %v", err)
	}
	feed, err := svc.GetFeed(ctx, otherUserID, 20, "")
	if err != nil {
		t.Fatalf("GetFeed failed: %v", err)
	}
	for _, item := range feed.Data {
		if item.ID == p1.ID {
			t.Fatalf("expected hidden post %s to be excluded from feed", p1.ID)
		}
	}

	hiddenList, err := svc.GetHiddenPosts(ctx, otherUserID, 20, "")
	if err != nil || len(hiddenList.Data) != 1 || hiddenList.Data[0].ID != p1.ID {
		t.Fatalf("expected hidden post %s in GetHiddenPosts, got %+v err=%v", p1.ID, hiddenList.Data, err)
	}

	if err := svc.UnhidePost(ctx, otherUserID, p1.ID); err != nil {
		t.Fatalf("UnhidePost failed: %v", err)
	}
	hiddenAfter, err := svc.GetHiddenPosts(ctx, otherUserID, 20, "")
	if err != nil || len(hiddenAfter.Data) != 0 {
		t.Fatalf("expected 0 hidden posts after UnhidePost, got %+v err=%v", hiddenAfter.Data, err)
	}
}

func TestCommentService_FullSuite(t *testing.T) {
	ctx := context.Background()
	repo := newFakeCommentRepo()
	svc := services.NewCommentService(repo, "https://storage.local")

	postID := uuid.NewString()
	authorID := uuid.NewString()
	userID := uuid.NewString()
	nonExistentPostID := uuid.NewString()
	nonExistentCommentID := uuid.NewString()

	post := &models.PostDetail{
		Post: models.Post{
			ID:        postID,
			AuthorID:  authorID,
			Body:      "Post for comments",
			CreatedAt: time.Now(),
		},
	}
	repo.posts[postID] = post

	_, err := svc.CreateComment(ctx, userID, postID, "")
	if !errors.Is(err, services.ErrValidation) {
		t.Errorf("expected ErrValidation on empty comment body, got %v", err)
	}
	_, err = svc.CreateComment(ctx, userID, postID, strings.Repeat("c", 1001))
	if !errors.Is(err, services.ErrValidation) {
		t.Errorf("expected ErrValidation on comment body > 1000, got %v", err)
	}
	_, err = svc.CreateComment(ctx, userID, nonExistentPostID, "Valid comment")
	if !errors.Is(err, services.ErrNotFound) {
		t.Errorf("expected ErrNotFound on nonexistent post comment, got %v", err)
	}

	c, err := svc.CreateComment(ctx, userID, postID, "Valid comment")
	if err != nil || c.Body != "Valid comment" {
		t.Fatalf("failed CreateComment: %v", err)
	}

	cList, err := svc.GetComments(ctx, postID, 10, "")
	if err != nil || len(cList.Data) == 0 {
		t.Fatalf("failed GetComments: %v", err)
	}
	_, err = svc.GetComments(ctx, nonExistentPostID, 10, "")
	if !errors.Is(err, services.ErrNotFound) {
		t.Errorf("expected ErrNotFound on GetComments nonexistent post, got %v", err)
	}
	_, err = svc.GetComments(ctx, postID, 10, "bad-cursor")
	if !errors.Is(err, services.ErrValidation) {
		t.Errorf("expected ErrValidation on bad comment cursor, got %v", err)
	}

	err = svc.DeleteComment(ctx, nonExistentCommentID, userID, "user")
	if !errors.Is(err, services.ErrNotFound) {
		t.Errorf("expected ErrNotFound on deleting nonexistent comment, got %v", err)
	}
	err = svc.DeleteComment(ctx, c.ID, userID, "user")
	if err != nil {
		t.Fatalf("failed DeleteComment: %v", err)
	}
	err = svc.DeleteComment(ctx, c.ID, userID, "user")
	if !errors.Is(err, services.ErrNotFound) {
		t.Errorf("expected ErrNotFound on already deleted comment, got %v", err)
	}
}

func TestAssetService_FullSuite(t *testing.T) {
	ctx := context.Background()
	repo := newFakeAssetRepo()
	store := newMockStorageClient()
	svc := services.NewAssetService(repo, store, "media", "https://storage.local")

	userID := uuid.NewString()
	nonExistentAssetID := uuid.NewString()
	expiredAssetID := uuid.NewString()

	id1, url1, err := svc.CreateAsset(ctx, userID, "post_image", "image/jpeg", 2048)
	if err != nil || id1 == "" || url1 == "" {
		t.Fatalf("failed CreateAsset jpeg: %v", err)
	}
	id2, url2, err := svc.CreateAsset(ctx, userID, "avatar", "image/webp", 4096)
	if err != nil || id2 == "" || url2 == "" {
		t.Fatalf("failed CreateAsset webp: %v", err)
	}

	_, err = svc.CompleteAsset(ctx, nonExistentAssetID, userID, "user")
	if !errors.Is(err, services.ErrNotFound) {
		t.Errorf("expected ErrNotFound completing nonexistent asset, got %v", err)
	}

	_, err = svc.CompleteAsset(ctx, id1, userID, "user")
	if !errors.Is(err, services.ErrValidation) {
		t.Errorf("expected ErrValidation when storage object missing, got %v", err)
	}

	asset1, _ := repo.GetAssetByID(ctx, id1)
	store.objects[asset1.StorageKey] = 1000
	_, err = svc.CompleteAsset(ctx, id1, userID, "user")
	if !errors.Is(err, services.ErrValidation) {
		t.Errorf("expected ErrValidation on size mismatch, got %v", err)
	}

	store.objects[asset1.StorageKey] = 2048
	publicURL, err := svc.CompleteAsset(ctx, id1, userID, "user")
	if err != nil || publicURL == "" {
		t.Fatalf("failed valid CompleteAsset: %v", err)
	}

	_, err = svc.CompleteAsset(ctx, id1, userID, "user")
	if !errors.Is(err, services.ErrAlreadyReady) {
		t.Errorf("expected ErrAlreadyReady on already completed asset, got %v", err)
	}

	expiredAsset, _ := repo.CreateAsset(ctx, expiredAssetID, userID, "post_image", "media", fmt.Sprintf("u/%s/expired.png", userID), "image/png", 500)
	expiredAsset.UploadExpiresAt = time.Now().Add(-2 * time.Hour)
	store.objects[expiredAsset.StorageKey] = 500

	count, err := svc.CleanupExpiredAssets(ctx)
	if err != nil || count == 0 {
		t.Fatalf("failed CleanupExpiredAssets: %v (count=%d)", err, count)
	}

	// Sign URL failure rolls back pending asset row and trailing slashes are normalized
	failStore := newMockStorageClient()
	failStore.signErr = errors.New("storage unreachable")
	failSvc := services.NewAssetService(repo, failStore, "media", "https://storage.local///")
	if _, _, err := failSvc.CreateAsset(ctx, userID, "avatar", "image/png", 1024); err == nil {
		t.Fatal("expected error when CreateSignedUploadURL fails")
	}
	if len(repo.assets) != 2 {
		t.Errorf("expected failed CreateAsset to clean up pending row, got %d assets", len(repo.assets))
	}
	normSvc := services.NewAssetService(repo, store, "media", "https://storage.local///")
	normID, _, err := normSvc.CreateAsset(ctx, userID, "avatar", "image/png", 2048)
	if err != nil {
		t.Fatalf("normSvc.CreateAsset failed: %v", err)
	}
	normAsset, _ := repo.GetAssetByID(ctx, normID)
	store.objects[normAsset.StorageKey] = 2048
	normURL, err := normSvc.CompleteAsset(ctx, normID, userID, "user")
	if err != nil {
		t.Fatalf("normSvc.CompleteAsset failed: %v", err)
	}
	expectedPrefix := "https://storage.local/u/"
	if !strings.HasPrefix(normURL, expectedPrefix) {
		t.Errorf("expected normalized URL starting with %q, got %q", expectedPrefix, normURL)
	}
}

func TestSearchService_FullSuite(t *testing.T) {
	ctx := context.Background()
	repo := &FakeSearchRepo{
		users: []*models.UserDetail{
			{ID: "u1", Username: "searchalice", DisplayName: "Search Alice"},
		},
		posts: []*models.PostDetail{
			{Post: models.Post{ID: "p1", AuthorID: "u1", Body: "Search post content"}},
		},
		comments: []*models.CommentDetail{
			{Comment: models.Comment{ID: "c1", PostID: "p1", AuthorID: "u1", Body: "Search comment body"}},
		},
	}
	svc := services.NewSearchService(repo, "https://storage.local")

	resU, err := svc.Search(ctx, "alice", "users", nil, 10, "")
	if err != nil || resU == nil {
		t.Fatalf("failed search users: %v", err)
	}

	resP, err := svc.Search(ctx, "content", "posts", nil, 10, "0")
	if err != nil || resP == nil {
		t.Fatalf("failed search posts: %v", err)
	}

	resC, err := svc.Search(ctx, "body", "comments", nil, 10, "MA==")
	if err != nil || resC == nil {
		t.Fatalf("failed search comments: %v", err)
	}
}

func TestAuthService_Logout(t *testing.T) {
	cfg := testConfig()
	ctx := context.Background()
	repo := newFakeAuthRepo()
	mockMail := mailer.NewMockMailer()
	svc := services.NewAuthService(repo, mockMail, cfg)

	rawToken, _ := auth.GenerateRefreshToken()
	tokenHash := auth.HashRefreshToken(rawToken)
	_ = repo.CreateRefreshToken(ctx, "user-1", tokenHash, nil, time.Now().Add(10*time.Hour))

	err := svc.Logout(ctx, rawToken)
	if err != nil {
		t.Fatalf("failed Logout: %v", err)
	}
	tRecord, _ := repo.FindRefreshTokenByHash(ctx, tokenHash)
	if tRecord.RevokedAt == nil {
		t.Errorf("expected token to be revoked on logout")
	}
}

func TestServices_TargetedBranchCoverage(t *testing.T) {
	ctx := context.Background()

	t.Run("AssetService_StartCleanupJob", func(t *testing.T) {
		repo := newFakeAssetRepo()
		store := newMockStorageClient()
		svc := services.NewAssetService(repo, store, "media", "https://storage.local")

		jobCtx, cancel := context.WithCancel(context.Background())
		svc.StartCleanupJob(jobCtx, 10*time.Millisecond)
		time.Sleep(25 * time.Millisecond)
		cancel()
	})

	t.Run("AuthService_VerifyCode_ExistingAndNew", func(t *testing.T) {
		cfg := testConfig()
		repo := newFakeAuthRepo()
		mockMail := mailer.NewMockMailer()
		svc := services.NewAuthService(repo, mockMail, cfg)

		email := "exist@example.com"
		code := "123456"
		codeHash := auth.HashOTP(code, cfg.OTPHMACKey)
		_ = repo.CreateLoginCode(ctx, email, codeHash, time.Now().Add(10*time.Minute))

		resNew, err := svc.VerifyCode(ctx, email, code, "test-agent")
		if err != nil || !resNew.IsNewUser || resNew.SignupToken == "" {
			t.Fatalf("failed new user verify code: %v", err)
		}

		_ = repo.CreateLoginCode(ctx, email, codeHash, time.Now().Add(10*time.Minute))
		_, _ = repo.CreateUser(ctx, "existuser", email, "Exist User", time.Date(1995, 1, 1, 0, 0, 0, 0, time.UTC), "user")

		resExist, err := svc.VerifyCode(ctx, email, code, "test-agent")
		if err != nil || resExist.IsNewUser || resExist.AccessToken == "" || resExist.RefreshToken == "" {
			t.Fatalf("failed existing user verify code: %v", err)
		}
	})

	t.Run("PostService_TriggerError_And_Pagination", func(t *testing.T) {
		repo := newFakePostRepo()
		svc := services.NewPostService(repo, "https://storage.local")
		authorID := uuid.NewString()

		for i := 0; i < 5; i++ {
			p, _ := repo.CreatePost(ctx, authorID, "Body", nil)
			p.AuthorAvatarStorageKey = new(string)
			*p.AuthorAvatarStorageKey = fmt.Sprintf("u/%s/avatar.png", authorID)
		}

		feed, err := svc.GetFeed(ctx, authorID, 2, "")
		if err != nil || !feed.Pagination.HasMore || feed.Pagination.NextCursor == nil {
			t.Fatalf("expected hasMore and nextCursor on feed, got %+v", feed)
		}

		repo.users[authorID] = &models.UserDetail{ID: authorID}
		uPosts, err := svc.GetUserPosts(ctx, authorID, nil, 2, "")
		if err != nil || !uPosts.Pagination.HasMore || uPosts.Pagination.NextCursor == nil {
			t.Fatalf("expected hasMore and nextCursor on user posts, got %+v", uPosts)
		}
	})

	t.Run("CommentService_Pagination_And_Avatar", func(t *testing.T) {
		repo := newFakeCommentRepo()
		svc := services.NewCommentService(repo, "https://storage.local")
		postID := uuid.NewString()
		authorID := uuid.NewString()
		repo.posts[postID] = &models.PostDetail{Post: models.Post{ID: postID}}

		for i := 0; i < 4; i++ {
			c, _ := repo.CreateComment(ctx, postID, authorID, "Body")
			c.AuthorAvatarStorageKey = new(string)
			*c.AuthorAvatarStorageKey = fmt.Sprintf("u/%s/avatar.png", authorID)
		}

		cList, err := svc.GetComments(ctx, postID, 2, "")
		if err != nil || !cList.Pagination.HasMore || cList.Pagination.NextCursor == nil {
			t.Fatalf("expected hasMore and nextCursor on comments, got %+v", cList)
		}
	})

	t.Run("UserService_Pagination_NextCursor", func(t *testing.T) {
		repo := newFakeUserRepo()
		svc := services.NewUserService(repo, "https://storage.local")

		targetID := uuid.NewString()
		repo.users[targetID] = &models.UserDetail{ID: targetID}
		var firstFollower string
		for i := 0; i < 4; i++ {
			uid := uuid.NewString()
			if i == 0 {
				firstFollower = uid
			}
			repo.users[uid] = &models.UserDetail{ID: uid, Username: fmt.Sprintf("follower%d", i)}
			_, _ = repo.Follow(ctx, uid, targetID)
		}

		fList, err := svc.GetFollowers(ctx, targetID, "", 2, "")
		if err != nil || !fList.Pagination.HasMore || fList.Pagination.NextCursor == nil {
			t.Fatalf("expected hasMore and nextCursor on followers, got %+v", fList)
		}

		followingList, err := svc.GetFollowing(ctx, firstFollower, "", 1, "")
		if err != nil || followingList == nil {
			t.Fatalf("failed GetFollowing: %v", err)
		}
	})

	t.Run("SearchService_Pagination_NextCursor", func(t *testing.T) {
		repo := &FakeSearchRepo{
			users: []*models.UserDetail{
				{ID: "u1", Username: "u1", AvatarStorageKey: new(string)},
				{ID: "u2", Username: "u2"},
				{ID: "u3", Username: "u3"},
			},
			posts: []*models.PostDetail{
				{Post: models.Post{ID: "p1", AuthorID: "u1"}, AuthorAvatarStorageKey: new(string), Assets: []models.PostAssetInfo{{ID: "a1", StorageKey: "k1"}}},
				{Post: models.Post{ID: "p2", AuthorID: "u1"}},
				{Post: models.Post{ID: "p3", AuthorID: "u1"}},
			},
			comments: []*models.CommentDetail{
				{Comment: models.Comment{ID: "c1", PostID: "p1", AuthorID: "u1"}, AuthorAvatarStorageKey: new(string)},
				{Comment: models.Comment{ID: "c2", PostID: "p1", AuthorID: "u1"}},
				{Comment: models.Comment{ID: "c3", PostID: "p1", AuthorID: "u1"}},
			},
		}
		svc := services.NewSearchService(repo, "https://storage.local")

		sU, err := svc.Search(ctx, "u", "users", nil, 2, "0")
		if err != nil || !sU.Pagination.HasMore || sU.Pagination.NextCursor == nil {
			t.Fatalf("expected nextCursor on users search, got %+v", sU)
		}

		sP, err := svc.Search(ctx, "p", "posts", nil, 2, "0")
		if err != nil || !sP.Pagination.HasMore || sP.Pagination.NextCursor == nil {
			t.Fatalf("expected nextCursor on posts search, got %+v", sP)
		}

		sC, err := svc.Search(ctx, "c", "comments", nil, 2, "0")
		if err != nil || !sC.Pagination.HasMore || sC.Pagination.NextCursor == nil {
			t.Fatalf("expected nextCursor on comments search, got %+v", sC)
		}
	})

	t.Run("SearchService_WithElasticsearch", func(t *testing.T) {
		esServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/spill_posts/_search":
				_, _ = w.Write([]byte(`{"hits":{"hits":[{"_id":"p2"},{"_id":"p1"}]}}`))
			case "/spill_users/_search":
				_, _ = w.Write([]byte(`{"hits":{"hits":[{"_id":"u1"}]}}`))
			case "/spill_comments/_search":
				_, _ = w.Write([]byte(`{"hits":{"hits":[{"_id":"c1"}]}}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer esServer.Close()

		repo := &FakeSearchRepo{
			users: []*models.UserDetail{
				{ID: "u1", Username: "amgad_dev", DisplayName: "Amgad Emara", CreatedAt: time.Now()},
			},
			posts: []*models.PostDetail{
				{Post: models.Post{ID: "p1", AuthorID: "u1", Body: "First post", CreatedAt: time.Now()}, AuthorUsername: "amgad_dev", AuthorCreatedAt: time.Now()},
				{Post: models.Post{ID: "p2", AuthorID: "u1", Body: "Elasticsearch rank 1", CreatedAt: time.Now()}, AuthorUsername: "amgad_dev", AuthorCreatedAt: time.Now()},
			},
			comments: []*models.CommentDetail{
				{Comment: models.Comment{ID: "c1", PostID: "p1", AuthorID: "u1", Body: "Great post", CreatedAt: time.Now()}, AuthorUsername: "amgad_dev", AuthorCreatedAt: time.Now()},
			},
		}

		esClient := elasticsearch.NewClient(esServer.URL, "", "spill", false)
		svc := services.NewSearchServiceWithEngine(repo, "https://storage.local", esClient)

		resP, err := svc.Search(ctx, "elasticsearch", "posts", nil, 10, "")
		if err != nil {
			t.Fatalf("ES posts search failed: %v", err)
		}
		postsData, ok := resP.Data.([]views.PostResponse)
		if !ok || len(postsData) != 2 || postsData[0].ID != "p2" {
			t.Fatalf("expected [p2 p1] preserving ES ranking, got %+v", resP.Data)
		}

		resU, err := svc.Search(ctx, "amg", "users", nil, 10, "")
		if err != nil {
			t.Fatalf("ES users search failed: %v", err)
		}
		usersData, ok := resU.Data.([]views.PublicUserResponse)
		if !ok || len(usersData) != 1 || usersData[0].ID != "u1" {
			t.Fatalf("expected [u1], got %+v", resU.Data)
		}

		resC, err := svc.Search(ctx, "great", "comments", nil, 10, "")
		if err != nil {
			t.Fatalf("ES comments search failed: %v", err)
		}
		commentsData, ok := resC.Data.([]views.CommentResponse)
		if !ok || len(commentsData) != 1 || commentsData[0].ID != "c1" {
			t.Fatalf("expected [c1], got %+v", resC.Data)
		}
	})
}

type fakeSearchIndexer struct {
	mu              sync.Mutex
	indexedUsers    []string
	deletedUsers    []string
	deletedPosts    []string
	deletedComments []string
}

func (f *fakeSearchIndexer) IndexPost(ctx context.Context, id, body string) error { return nil }
func (f *fakeSearchIndexer) DeletePost(ctx context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletedPosts = append(f.deletedPosts, id)
	return nil
}
func (f *fakeSearchIndexer) IndexUser(ctx context.Context, id, username, displayName string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.indexedUsers = append(f.indexedUsers, id)
	return nil
}
func (f *fakeSearchIndexer) DeleteUser(ctx context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletedUsers = append(f.deletedUsers, id)
	return nil
}
func (f *fakeSearchIndexer) IndexComment(ctx context.Context, id, postID, body string) error {
	return nil
}
func (f *fakeSearchIndexer) DeleteComment(ctx context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletedComments = append(f.deletedComments, id)
	return nil
}

type fakeStorageClient struct {
	mu           sync.Mutex
	deletedCalls map[string][]string
	deleteErr    error
}

func (f *fakeStorageClient) CreateSignedUploadURL(ctx context.Context, bucket, objectKey string) (string, error) {
	return "", nil
}
func (f *fakeStorageClient) VerifyObject(ctx context.Context, bucket, objectKey string, expectedSize int64) error {
	return nil
}
func (f *fakeStorageClient) DeleteObjects(ctx context.Context, bucket string, objectKeys []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.deletedCalls == nil {
		f.deletedCalls = make(map[string][]string)
	}
	f.deletedCalls[bucket] = append(f.deletedCalls[bucket], objectKeys...)
	return f.deleteErr
}

func extractOTP(body string) string {
	for _, w := range strings.Fields(body) {
		if len(w) == 6 {
			allDigits := true
			for _, ch := range w {
				if ch < '0' || ch > '9' {
					allDigits = false
					break
				}
			}
			if allDigits {
				return w
			}
		}
	}
	return ""
}

func TestAuthService_RestoreAccount_Unit(t *testing.T) {
	ctx := context.Background()
	cfg := &config.Config{
		JWTSecret:         []byte("01234567890123456789012345678901"),
		JWTIssuer:         "test-issuer",
		AccessTokenTTL:    15 * time.Minute,
		RefreshTokenTTL:   24 * time.Hour,
		SignupTokenTTL:    10 * time.Minute,
		OTPHMACKey:        []byte("abcdefabcdefabcdefabcdefabcdefab"),
		OTPTTL:            10 * time.Minute,
		OTPResendCooldown: 60 * time.Second,
		OTPMaxAttempts:    5,
	}

	t.Run("SoftDeletedUser_BlockedOnVerify_And_RestoredOnRestore", func(t *testing.T) {
		repo := newFakeAuthRepo()
		mockMail := mailer.NewMockMailer()
		indexer := &fakeSearchIndexer{}
		svc := services.NewAuthService(repo, mockMail, cfg)
		svc.SetIndexer(indexer)

		email := "softdel@example.com"
		u, err := repo.CreateUser(ctx, "softdel", email, "Soft Deleted", time.Date(1995, 2, 2, 0, 0, 0, 0, time.UTC), "user")
		if err != nil {
			t.Fatalf("CreateUser failed: %v", err)
		}
		delTime := time.Now().Add(-2 * time.Hour)
		u.DeletedAt = &delTime

		if err := svc.RequestCode(ctx, email); err != nil {
			t.Fatalf("RequestCode failed: %v", err)
		}
		code := extractOTP(mockMail.SentMessages[len(mockMail.SentMessages)-1].Body)
		if _, err := svc.VerifyCode(ctx, email, code, "ua"); !errors.Is(err, services.ErrAccountDeleted) {
			t.Fatalf("expected ErrAccountDeleted on VerifyCode, got %v", err)
		}

		repo.codes = make(map[string]*models.LoginCode)
		if err := svc.RequestCode(ctx, email); err != nil {
			t.Fatalf("RequestCode failed: %v", err)
		}
		if _, err := svc.RestoreAccount(ctx, email, "000000", "ua"); !errors.Is(err, services.ErrInvalidCredentials) {
			t.Fatalf("expected ErrInvalidCredentials for wrong code, got %v", err)
		}

		code2 := extractOTP(mockMail.SentMessages[len(mockMail.SentMessages)-1].Body)
		res, err := svc.RestoreAccount(ctx, email, code2, "ua")
		if err != nil {
			t.Fatalf("RestoreAccount failed: %v", err)
		}
		if res.IsNewUser || res.AccessToken == "" || res.RefreshToken == "" || res.User == nil {
			t.Fatalf("expected valid login tokens on RestoreAccount, got %+v", res)
		}
		if u.DeletedAt != nil {
			t.Fatalf("expected user DeletedAt to be cleared after restore")
		}
		if len(indexer.indexedUsers) != 1 || indexer.indexedUsers[0] != u.ID {
			t.Fatalf("expected restored user to be indexed in ES, got %v", indexer.indexedUsers)
		}
	})

	t.Run("RestoreAccount_ActiveUser_NonExistent_And_Lockout", func(t *testing.T) {
		repo := newFakeAuthRepo()
		mockMail := mailer.NewMockMailer()
		svc := services.NewAuthService(repo, mockMail, cfg)

		email := "active@example.com"
		_, _ = repo.CreateUser(ctx, "activeuser", email, "Active", time.Date(1995, 2, 2, 0, 0, 0, 0, time.UTC), "user")
		_ = svc.RequestCode(ctx, email)
		code := extractOTP(mockMail.SentMessages[len(mockMail.SentMessages)-1].Body)
		res, err := svc.RestoreAccount(ctx, email, code, "ua")
		if err != nil || res.AccessToken == "" || res.RefreshToken == "" {
			t.Fatalf("expected active user RestoreAccount to succeed as login, got res=%+v err=%v", res, err)
		}

		missingEmail := "missing@example.com"
		_ = svc.RequestCode(ctx, missingEmail)
		codeMissing := extractOTP(mockMail.SentMessages[len(mockMail.SentMessages)-1].Body)
		if _, err := svc.RestoreAccount(ctx, missingEmail, codeMissing, "ua"); !errors.Is(err, services.ErrNotFound) {
			t.Fatalf("expected ErrNotFound for missing user on RestoreAccount, got %v", err)
		}

		if _, err := svc.RestoreAccount(ctx, missingEmail, codeMissing, "ua"); !errors.Is(err, services.ErrInvalidCredentials) {
			t.Fatalf("expected ErrInvalidCredentials for consumed code, got %v", err)
		}

		_ = svc.RequestCode(ctx, email)
		for _, c := range repo.codes {
			if c.ConsumedAt == nil {
				c.Attempts = int16(cfg.OTPMaxAttempts)
			}
		}
		if _, err := svc.RestoreAccount(ctx, email, "123456", "ua"); !errors.Is(err, services.ErrTooManyAttempts) {
			t.Fatalf("expected ErrTooManyAttempts, got %v", err)
		}
	})

	t.Run("RestoreAccount_RepoErrorPropagation", func(t *testing.T) {
		repo := &errInjectingAuthRepo{FakeAuthRepo: newFakeAuthRepo()}
		mockMail := mailer.NewMockMailer()
		svc := services.NewAuthService(repo, mockMail, cfg)

		email := "err_restore@example.com"
		u, _ := repo.CreateUser(ctx, "errrest", email, "Err Restore", time.Date(1995, 2, 2, 0, 0, 0, 0, time.UTC), "user")
		delTime := time.Now().Add(-1 * time.Hour)
		u.DeletedAt = &delTime

		_ = svc.RequestCode(ctx, email)
		code := extractOTP(mockMail.SentMessages[len(mockMail.SentMessages)-1].Body)
		repo.findByEmailErr = errors.New("db select error")
		if _, err := svc.RestoreAccount(ctx, email, code, "ua"); err == nil || !strings.Contains(err.Error(), "db select error") {
			t.Fatalf("expected db select error, got %v", err)
		}
		repo.findByEmailErr = nil

		repo.codes = make(map[string]*models.LoginCode)
		_ = svc.RequestCode(ctx, email)
		code2 := extractOTP(mockMail.SentMessages[len(mockMail.SentMessages)-1].Body)
		repo.restoreErr = models.ErrNotFound
		if _, err := svc.RestoreAccount(ctx, email, code2, "ua"); !errors.Is(err, services.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}

		repo.codes = make(map[string]*models.LoginCode)
		_ = svc.RequestCode(ctx, email)
		code3 := extractOTP(mockMail.SentMessages[len(mockMail.SentMessages)-1].Body)
		repo.restoreErr = errors.New("db update error")
		if _, err := svc.RestoreAccount(ctx, email, code3, "ua"); err == nil || !strings.Contains(err.Error(), "db update error") {
			t.Fatalf("expected db update error, got %v", err)
		}
	})
}

type errInjectingAuthRepo struct {
	*FakeAuthRepo
	findByEmailErr error
	restoreErr     error
}

func (e *errInjectingAuthRepo) FindUserByEmail(ctx context.Context, email string) (*models.User, error) {
	if e.findByEmailErr != nil {
		return nil, e.findByEmailErr
	}
	return e.FakeAuthRepo.FindUserByEmail(ctx, email)
}

func (e *errInjectingAuthRepo) RestoreUser(ctx context.Context, id string) (*models.User, error) {
	if e.restoreErr != nil {
		return nil, e.restoreErr
	}
	return e.FakeAuthRepo.RestoreUser(ctx, id)
}

func TestUserService_DeleteMeAndCleanup_Unit(t *testing.T) {
	ctx := context.Background()

	t.Run("DeleteMe_Success_NotFound_And_Validation", func(t *testing.T) {
		repo := newFakeUserRepo()
		indexer := &fakeSearchIndexer{}
		svc := services.NewUserService(repo, "https://storage.local")
		svc.SetIndexer(indexer)

		uid := uuid.NewString()
		repo.users[uid] = &models.UserDetail{ID: uid, Username: "delme", DisplayName: "Delete Me"}

		if err := svc.DeleteMe(ctx, "bad-uuid"); !errors.Is(err, services.ErrValidation) {
			t.Fatalf("expected ErrValidation, got %v", err)
		}

		if err := svc.DeleteMe(ctx, uid); err != nil {
			t.Fatalf("DeleteMe failed: %v", err)
		}
		if repo.users[uid].DeletedAt == nil {
			t.Fatalf("expected DeletedAt to be set on soft delete")
		}
		if len(indexer.deletedUsers) != 1 || indexer.deletedUsers[0] != uid {
			t.Fatalf("expected ES DeleteUser for %s, got %v", uid, indexer.deletedUsers)
		}

		if err := svc.DeleteMe(ctx, uid); !errors.Is(err, services.ErrNotFound) {
			t.Fatalf("expected ErrNotFound on second DeleteMe, got %v", err)
		}

		repo.softDelErr = errors.New("db failure")
		if err := svc.DeleteMe(ctx, uid); err == nil || !strings.Contains(err.Error(), "db failure") {
			t.Fatalf("expected db failure error, got %v", err)
		}
	})

	t.Run("CleanupDeletedUsers_MultiBatch_Storage_And_ES", func(t *testing.T) {
		repo := newFakeUserRepo()
		storageClient := &fakeStorageClient{}
		indexer := &fakeSearchIndexer{}
		svc := services.NewUserService(repo, "https://storage.local")
		svc.SetStorageClient(storageClient)
		svc.SetIndexer(indexer)

		repo.purgeQueue = []*models.PurgeUsersResult{
			{
				DeletedUserIDs:    []string{"u1", "u2"},
				DeletedPostIDs:    []string{"p1"},
				DeletedCommentIDs: []string{"c1"},
				AssetsToDelete: []models.AssetObjectRef{
					{Bucket: "media", StorageKey: "u/u1/a1.png"},
					{Bucket: "media", StorageKey: "u/u2/a2.jpg"},
				},
			},
			{
				DeletedUserIDs: []string{},
			},
		}

		count, err := svc.CleanupDeletedUsers(ctx, 0)
		if err != nil {
			t.Fatalf("CleanupDeletedUsers failed: %v", err)
		}
		if count != 2 {
			t.Fatalf("expected 2 deleted users, got %d", count)
		}
		if len(storageClient.deletedCalls["media"]) != 2 {
			t.Fatalf("expected 2 storage keys deleted, got %v", storageClient.deletedCalls)
		}
		if len(indexer.deletedUsers) != 2 || len(indexer.deletedPosts) != 1 || len(indexer.deletedComments) != 1 {
			t.Fatalf("expected ES deletes (2 users, 1 post, 1 comment), got users=%v posts=%v comments=%v",
				indexer.deletedUsers, indexer.deletedPosts, indexer.deletedComments)
		}

		storageClient.deleteErr = errors.New("storage down")
		repo.purgeQueue = []*models.PurgeUsersResult{
			{
				DeletedUserIDs: []string{"u3"},
				AssetsToDelete: []models.AssetObjectRef{{Bucket: "media", StorageKey: "u/u3/a3.png"}},
			},
			{},
		}
		count, err = svc.CleanupDeletedUsers(ctx, 24*time.Hour)
		if err != nil || count != 1 {
			t.Fatalf("expected cleanup to succeed despite storage error, got count=%d err=%v", count, err)
		}

		repo.purgeErr = errors.New("purge boom")
		if _, err := svc.CleanupDeletedUsers(ctx, 24*time.Hour); err == nil || !strings.Contains(err.Error(), "purge boom") {
			t.Fatalf("expected purge boom error, got %v", err)
		}
	})

	t.Run("StartCleanupJob_RunsAndStops", func(t *testing.T) {
		repo := newFakeUserRepo()
		uid := uuid.NewString()
		expired := time.Now().Add(-48 * time.Hour)
		repo.users[uid] = &models.UserDetail{ID: uid, Username: "expired", DeletedAt: &expired}

		svc := services.NewUserService(repo, "https://storage.local")
		jobCtx, cancel := context.WithCancel(context.Background())
		defer cancel()

		svc.StartCleanupJob(jobCtx, 15*time.Millisecond, 24*time.Hour)

		deadline := time.Now().Add(500 * time.Millisecond)
		for time.Now().Before(deadline) {
			repo.mu.Lock()
			_, stillThere := repo.users[uid]
			calls := repo.purgedCalls
			repo.mu.Unlock()
			if !stillThere && calls >= 2 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}

		repo.mu.Lock()
		_, stillThere := repo.users[uid]
		repo.mu.Unlock()
		if stillThere {
			t.Fatalf("expected StartCleanupJob to purge expired user")
		}
		cancel()

		errRepo := newFakeUserRepo()
		errRepo.purgeErr = errors.New("scheduled error")
		errSvc := services.NewUserService(errRepo, "https://storage.local")
		errCtx, errCancel := context.WithCancel(context.Background())
		errSvc.StartCleanupJob(errCtx, 0, 0)
		deadline2 := time.Now().Add(300 * time.Millisecond)
		for time.Now().Before(deadline2) {
			errRepo.mu.Lock()
			calls := errRepo.purgedCalls
			errRepo.mu.Unlock()
			if calls >= 1 {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		errCancel()
	})
}

func TestUserService_BlocksFeedbackAndHistory(t *testing.T) {
	ctx := context.Background()
	repo := newFakeUserRepo()
	aliceID := uuid.NewString()
	bobID := uuid.NewString()
	charlieID := uuid.NewString()

	repo.users[aliceID] = &models.UserDetail{ID: aliceID, Username: "alice", DisplayName: "Alice", Role: "user", CreatedAt: time.Now()}
	repo.users[bobID] = &models.UserDetail{ID: bobID, Username: "bob", DisplayName: "Bob", Role: "user", CreatedAt: time.Now()}
	repo.users[charlieID] = &models.UserDetail{ID: charlieID, Username: "charlie", DisplayName: "Charlie", Role: "user", CreatedAt: time.Now()}

	svc := services.NewUserService(repo, "https://storage.local")

	// Self-block rejected
	if _, err := svc.BlockUser(ctx, aliceID, aliceID); !errors.Is(err, services.ErrValidation) {
		t.Fatalf("expected ErrValidation on self-block, got %v", err)
	}
	// Missing target returns ErrNotFound
	if _, err := svc.BlockUser(ctx, aliceID, uuid.NewString()); !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("expected ErrNotFound blocking missing user, got %v", err)
	}

	// Idempotent block
	res, err := svc.BlockUser(ctx, aliceID, bobID)
	if err != nil || !res.Blocked {
		t.Fatalf("BlockUser failed: res=%+v err=%v", res, err)
	}
	res, err = svc.BlockUser(ctx, aliceID, bobID)
	if err != nil || !res.Blocked {
		t.Fatalf("idempotent BlockUser failed: res=%+v err=%v", res, err)
	}

	// List blocked users
	list, err := svc.GetBlockedUsers(ctx, aliceID, 10, "")
	if err != nil || len(list.Data) != 1 || list.Data[0].ID != bobID {
		t.Fatalf("expected [bob] in blocked users, got %+v err=%v", list, err)
	}

	// Unblock user
	unblockRes, err := svc.UnblockUser(ctx, aliceID, bobID)
	if err != nil || unblockRes.Blocked {
		t.Fatalf("UnblockUser failed: res=%+v err=%v", unblockRes, err)
	}
	listAfter, err := svc.GetBlockedUsers(ctx, aliceID, 10, "")
	if err != nil || len(listAfter.Data) != 0 {
		t.Fatalf("expected empty blocked users after unblock, got %+v err=%v", listAfter, err)
	}

	// Feedback: anonymous + authenticated
	guestFB, err := svc.SubmitFeedback(ctx, nil, " bug ", " Something broke ")
	if err != nil || guestFB.UserID != nil || guestFB.Category != "bug" || guestFB.Message != "Something broke" {
		t.Fatalf("unexpected guest feedback: %+v err=%v", guestFB, err)
	}
	authedFB, err := svc.SubmitFeedback(ctx, &aliceID, "feature", "Add dark mode")
	if err != nil || authedFB.UserID == nil || *authedFB.UserID != aliceID {
		t.Fatalf("unexpected authed feedback: %+v err=%v", authedFB, err)
	}

	// History enum validation & listing/clearing
	if models.HistoryAction("follow").IsValid() {
		t.Fatalf("expected 'follow' to be an invalid HistoryAction")
	}
	for _, valid := range []models.HistoryAction{models.HistoryActionLike, models.HistoryActionComment, models.HistoryActionRepost} {
		if !valid.IsValid() {
			t.Fatalf("expected %q to be valid HistoryAction", valid)
		}
	}

	postType := "post"
	entityID := uuid.NewString()
	if _, err := repo.AddHistory(ctx, aliceID, models.HistoryAction("invalid"), &postType, &entityID, nil); err == nil {
		t.Fatalf("expected AddHistory to reject invalid action")
	}
	if _, err := repo.AddHistory(ctx, aliceID, models.HistoryActionLike, &postType, &entityID, map[string]any{"postId": entityID}); err != nil {
		t.Fatalf("AddHistory like failed: %v", err)
	}
	if _, err := repo.AddHistory(ctx, bobID, models.HistoryActionLike, &postType, &entityID, nil); err != nil {
		t.Fatalf("AddHistory bob failed: %v", err)
	}

	hist, err := svc.GetHistory(ctx, aliceID, 20, "")
	if err != nil || len(hist.Data) != 1 || hist.Data[0].Action != "like" {
		t.Fatalf("expected 1 history item for alice, got %+v err=%v", hist, err)
	}
	if err := svc.ClearHistory(ctx, aliceID); err != nil {
		t.Fatalf("ClearHistory failed: %v", err)
	}
	histAfter, err := svc.GetHistory(ctx, aliceID, 20, "")
	if err != nil || len(histAfter.Data) != 0 {
		t.Fatalf("expected 0 history items for alice after clear, got %+v err=%v", histAfter, err)
	}
	bobHist, err := svc.GetHistory(ctx, bobID, 20, "")
	if err != nil || len(bobHist.Data) != 1 {
		t.Fatalf("expected bob's history to remain untouched, got %+v err=%v", bobHist, err)
	}
}

func TestPostAndCommentService_HistoryTrackingAndReposts(t *testing.T) {
	ctx := context.Background()
	postRepo := newFakePostRepo()
	commentRepo := newFakeCommentRepo()
	postSvc := services.NewPostService(postRepo, "https://storage.local")
	commentSvc := services.NewCommentService(commentRepo, "https://storage.local")

	authorID := uuid.NewString()
	actorID := uuid.NewString()
	orig, err := postSvc.CreatePost(ctx, authorID, "Original post", nil)
	if err != nil {
		t.Fatalf("CreatePost failed: %v", err)
	}
	commentRepo.posts[orig.ID] = postRepo.posts[orig.ID]

	// 1. Like adds 'like' history once; duplicate Like does not duplicate history; Unlike removes it
	if _, err := postSvc.LikePost(ctx, actorID, orig.ID); err != nil {
		t.Fatalf("LikePost failed: %v", err)
	}
	if _, err := postSvc.LikePost(ctx, actorID, orig.ID); err != nil {
		t.Fatalf("duplicate LikePost failed: %v", err)
	}
	if len(postRepo.history) != 1 || postRepo.history[0].Action != models.HistoryActionLike {
		t.Fatalf("expected 1 'like' history record, got %+v", postRepo.history)
	}
	if _, err := postSvc.UnlikePost(ctx, actorID, orig.ID); err != nil {
		t.Fatalf("UnlikePost failed: %v", err)
	}
	if len(postRepo.history) != 0 {
		t.Fatalf("expected 'like' history to be removed on UnlikePost, got %+v", postRepo.history)
	}

	// 2. Comment adds 'comment' history; deleting comment removes author's 'comment' history (even when admin deletes)
	cmt, err := commentSvc.CreateComment(ctx, actorID, orig.ID, "Nice post!")
	if err != nil {
		t.Fatalf("CreateComment failed: %v", err)
	}
	if len(commentRepo.history) != 1 || commentRepo.history[0].Action != models.HistoryActionComment || *commentRepo.history[0].EntityID != cmt.ID {
		t.Fatalf("expected 1 'comment' history record, got %+v", commentRepo.history)
	}
	adminID := uuid.NewString()
	if err := commentSvc.DeleteComment(ctx, cmt.ID, adminID, "admin"); err != nil {
		t.Fatalf("DeleteComment as admin failed: %v", err)
	}
	if len(commentRepo.history) != 0 {
		t.Fatalf("expected 'comment' history removed on DeleteComment, got %+v", commentRepo.history)
	}

	// 3. Repost creates a new post with RepostedFromPostID, increments ShareCount, and tracks 'repost' history
	repost1, err := postSvc.RepostPost(ctx, actorID, orig.ID, "", nil)
	if err != nil {
		t.Fatalf("RepostPost failed: %v", err)
	}
	if repost1.RepostedFromPostID == nil || *repost1.RepostedFromPostID != orig.ID {
		t.Fatalf("expected repostedFromPostId=%s, got %v", orig.ID, repost1.RepostedFromPostID)
	}
	if repost1.RepostedFromPost == nil || repost1.RepostedFromPost.ID != orig.ID {
		t.Fatalf("expected hydrated RepostedFromPost, got %+v", repost1.RepostedFromPost)
	}
	if postRepo.posts[orig.ID].ShareCount != 1 {
		t.Fatalf("expected original post shareCount=1, got %d", postRepo.posts[orig.ID].ShareCount)
	}
	if len(postRepo.history) != 1 || postRepo.history[0].Action != models.HistoryActionRepost || *postRepo.history[0].EntityID != repost1.ID {
		t.Fatalf("expected 1 'repost' history record, got %+v", postRepo.history)
	}

	// DeletePost on repost removes 'repost' history & decrements ShareCount
	if err := postSvc.DeletePost(ctx, repost1.ID, actorID, "user"); err != nil {
		t.Fatalf("DeletePost on repost failed: %v", err)
	}
	if len(postRepo.history) != 0 {
		t.Fatalf("expected 'repost' history removed on DeletePost, got %+v", postRepo.history)
	}
	if postRepo.posts[orig.ID].ShareCount != 0 {
		t.Fatalf("expected original post shareCount=0 after repost delete, got %d", postRepo.posts[orig.ID].ShareCount)
	}

	// DeleteRepost removes user's repost(s) of original post and removes 'repost' history
	repost2, err := postSvc.RepostPost(ctx, actorID, orig.ID, "Quote!", nil)
	if err != nil {
		t.Fatalf("second RepostPost failed: %v", err)
	}
	if len(postRepo.history) != 1 || postRepo.posts[orig.ID].ShareCount != 1 {
		t.Fatalf("expected 1 repost history and shareCount=1")
	}
	if err := postSvc.DeleteRepost(ctx, actorID, orig.ID); err != nil {
		t.Fatalf("DeleteRepost failed: %v", err)
	}
	if len(postRepo.history) != 0 || postRepo.posts[orig.ID].ShareCount != 0 {
		t.Fatalf("expected 0 repost history and shareCount=0 after DeleteRepost, got hist=%d share=%d", len(postRepo.history), postRepo.posts[orig.ID].ShareCount)
	}
	if _, err := postSvc.GetPost(ctx, repost2.ID, nil); !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("expected deleted repost2 to return ErrNotFound, got %v", err)
	}
}
