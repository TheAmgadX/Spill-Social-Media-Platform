package services_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/models"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/services"
	"github.com/google/uuid"
)

type callCountingUserRepo struct {
	*FakeUserRepo
	getByIDCalls    int
	getByNameCalls  int
	updateCalls     int
	followCalls     int
	unfollowCalls   int
	isFollowCalls   int
	followersCalls  int
	followingCalls  int
	softDeleteCalls int
	purgeCalls      int
	blockCalls      int
	unblockCalls    int
	blocksListCalls int
	feedbackCalls   int
	historyCalls    int
	clearHistCalls  int
}

func newCallCountingUserRepo() *callCountingUserRepo {
	return &callCountingUserRepo{
		FakeUserRepo: newFakeUserRepo(),
	}
}

func (c *callCountingUserRepo) GetUserByID(ctx context.Context, id string) (*models.UserDetail, error) {
	c.getByIDCalls++
	return c.FakeUserRepo.GetUserByID(ctx, id)
}

func (c *callCountingUserRepo) GetUserByUsername(ctx context.Context, username string) (*models.UserDetail, error) {
	c.getByNameCalls++
	return c.FakeUserRepo.GetUserByUsername(ctx, username)
}

func (c *callCountingUserRepo) UpdateUserProfile(ctx context.Context, params models.UpdateUserProfileParams) (*models.UserDetail, error) {
	c.updateCalls++
	return c.FakeUserRepo.UpdateUserProfile(ctx, params)
}

func (c *callCountingUserRepo) Follow(ctx context.Context, followerID, followeeID string) (bool, error) {
	c.followCalls++
	return c.FakeUserRepo.Follow(ctx, followerID, followeeID)
}

func (c *callCountingUserRepo) Unfollow(ctx context.Context, followerID, followeeID string) (bool, error) {
	c.unfollowCalls++
	return c.FakeUserRepo.Unfollow(ctx, followerID, followeeID)
}

func (c *callCountingUserRepo) GetFollowers(ctx context.Context, followeeID, currentUserID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.UserDetail, error) {
	c.followersCalls++
	return c.FakeUserRepo.GetFollowers(ctx, followeeID, currentUserID, limit, cursorTime, cursorID)
}

func (c *callCountingUserRepo) GetFollowing(ctx context.Context, followerID, currentUserID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.UserDetail, error) {
	c.followingCalls++
	return c.FakeUserRepo.GetFollowing(ctx, followerID, currentUserID, limit, cursorTime, cursorID)
}

func (c *callCountingUserRepo) SoftDeleteUser(ctx context.Context, id string) error {
	c.softDeleteCalls++
	return c.FakeUserRepo.SoftDeleteUser(ctx, id)
}

func (c *callCountingUserRepo) PurgeDeletedUsers(ctx context.Context, cutoff time.Time, limit int) (*models.PurgeUsersResult, error) {
	c.purgeCalls++
	return c.FakeUserRepo.PurgeDeletedUsers(ctx, cutoff, limit)
}

func (c *callCountingUserRepo) BlockUser(ctx context.Context, blockerID, blockedID string) (bool, error) {
	c.blockCalls++
	return c.FakeUserRepo.BlockUser(ctx, blockerID, blockedID)
}

func (c *callCountingUserRepo) UnblockUser(ctx context.Context, blockerID, blockedID string) (bool, error) {
	c.unblockCalls++
	return c.FakeUserRepo.UnblockUser(ctx, blockerID, blockedID)
}

func (c *callCountingUserRepo) GetBlockedUsers(ctx context.Context, blockerID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.UserDetail, error) {
	c.blocksListCalls++
	return c.FakeUserRepo.GetBlockedUsers(ctx, blockerID, limit, cursorTime, cursorID)
}

func (c *callCountingUserRepo) CreateFeedback(ctx context.Context, userID *string, category, message string) (*models.FeedbackItem, error) {
	c.feedbackCalls++
	return c.FakeUserRepo.CreateFeedback(ctx, userID, category, message)
}

func (c *callCountingUserRepo) GetUserHistory(ctx context.Context, userID string, limit int, cursorTime *time.Time, cursorID string) ([]*models.HistoryItem, error) {
	c.historyCalls++
	return c.FakeUserRepo.GetUserHistory(ctx, userID, limit, cursorTime, cursorID)
}

func (c *callCountingUserRepo) ClearUserHistory(ctx context.Context, userID string) (int64, error) {
	c.clearHistCalls++
	return c.FakeUserRepo.ClearUserHistory(ctx, userID)
}

func TestUserService_ValidateGetProfileAndGetMe(t *testing.T) {
	t.Run("ValidateGetProfile", func(t *testing.T) {
		tests := []struct {
			name     string
			username string
			wantErr  bool
		}{
			{"Valid standard username", "alice", false},
			{"Valid username with digits and underscores", "bob_123_test", false},
			{"Valid 3 char minimum boundary", "abc", false},
			{"Valid 20 char maximum boundary", "abcdefghijklmnopqrst", false},
			{"Too short (2 chars)", "ab", true},
			{"Too long (21 chars)", "abcdefghijklmnopqrstu", true},
			{"Contains uppercase letters", "Alice", true},
			{"Contains hyphens", "alice-bob", true},
			{"Contains special symbols", "alice@world", true},
			{"Contains null byte", "ali\x00ce", true},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, err := services.ValidateGetProfile(tt.username)
				if (err != nil) != tt.wantErr {
					t.Errorf("ValidateGetProfile() error = %v, wantErr %v", err, tt.wantErr)
				}
			})
		}
	})

	t.Run("ValidateGetMe", func(t *testing.T) {
		validID := uuid.NewString()

		tests := []struct {
			name    string
			userID  string
			wantErr bool
		}{
			{"Valid UUID", validID, false},
			{"Malformed UUID", "not-a-uuid", true},
			{"Nil UUID", "00000000-0000-0000-0000-000000000000", true},
			{"Empty UUID", "", true},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, err := services.ValidateGetMe(tt.userID)
				if (err != nil) != tt.wantErr {
					t.Errorf("ValidateGetMe() error = %v, wantErr %v", err, tt.wantErr)
				}
			})
		}
	})
}

func TestUserService_ValidateUpdateMe(t *testing.T) {
	validUser := uuid.NewString()
	validAsset := uuid.NewString()

	tests := []struct {
		name          string
		userID        string
		displayName   *string
		avatarAssetID *string
		clearAvatar   bool
		wantErr       bool
	}{
		{"Valid display name only", validUser, stringPtr("New Name"), nil, false, false},
		{"Valid avatar asset ID only", validUser, nil, &validAsset, false, false},
		{"Valid clear avatar only", validUser, nil, nil, true, false},
		{"Valid display name and avatar ID", validUser, stringPtr("New Name"), &validAsset, false, false},
		{"Valid Arabic display name", validUser, stringPtr("اسم عربي جديد"), nil, false, false},
		{"Valid emoji display name", validUser, stringPtr("Cool Guy 😎"), nil, false, false},
		{"No fields provided (no-op update)", validUser, nil, nil, false, true},
		{"Both avatarAssetID and clearAvatar set", validUser, nil, &validAsset, true, true},
		{"Malformed userID", "not-a-uuid", stringPtr("Name"), nil, false, true},
		{"Nil userID", "00000000-0000-0000-0000-000000000000", stringPtr("Name"), nil, false, true},
		{"Invalid empty display name", validUser, stringPtr(""), nil, false, true},
		{"Invalid whitespace display name", validUser, stringPtr("   \t  "), nil, false, true},
		{"Display name > 50 runes", validUser, stringPtr(strings.Repeat("D", 51)), nil, false, true},
		{"Display name with newline", validUser, stringPtr("User\nName"), nil, false, true},
		{"Display name with null byte", validUser, stringPtr("User\x00Name"), nil, false, true},
		{"Malformed avatarAssetID", validUser, nil, stringPtr("not-a-uuid"), false, true},
		{"Nil avatarAssetID", validUser, nil, stringPtr("00000000-0000-0000-0000-000000000000"), false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, _, _, err := services.ValidateUpdateMe(tt.userID, tt.displayName, tt.avatarAssetID, tt.clearAvatar)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateUpdateMe() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestUserService_ValidateUpdateMeInput(t *testing.T) {
	validUser := uuid.NewString()
	validAsset := uuid.NewString()

	tests := []struct {
		name    string
		input   services.UpdateMeInput
		wantErr bool
	}{
		{
			name:    "Valid username update",
			input:   services.UpdateMeInput{UserID: validUser, Username: stringPtr("new_handle_99")},
			wantErr: false,
		},
		{
			name:    "Invalid username uppercase",
			input:   services.UpdateMeInput{UserID: validUser, Username: stringPtr("BadHandle")},
			wantErr: true,
		},
		{
			name:    "Valid bio update",
			input:   services.UpdateMeInput{UserID: validUser, Bio: stringPtr("Building cool stuff in Go.")},
			wantErr: false,
		},
		{
			name:    "Valid clear bio",
			input:   services.UpdateMeInput{UserID: validUser, ClearBio: true},
			wantErr: false,
		},
		{
			name:    "Bio > 250 runes",
			input:   services.UpdateMeInput{UserID: validUser, Bio: stringPtr(strings.Repeat("a", 251))},
			wantErr: true,
		},
		{
			name:    "Conflicting bio and clearBio",
			input:   services.UpdateMeInput{UserID: validUser, Bio: stringPtr("hi"), ClearBio: true},
			wantErr: true,
		},
		{
			name:    "Valid coverColor hex",
			input:   services.UpdateMeInput{UserID: validUser, CoverColor: stringPtr("#1DA1F2")},
			wantErr: false,
		},
		{
			name:    "Invalid coverColor missing hash",
			input:   services.UpdateMeInput{UserID: validUser, CoverColor: stringPtr("1DA1F2")},
			wantErr: true,
		},
		{
			name:    "Valid coverAssetId",
			input:   services.UpdateMeInput{UserID: validUser, CoverAssetID: &validAsset},
			wantErr: false,
		},
		{
			name:    "Conflicting coverColor and coverAssetId",
			input:   services.UpdateMeInput{UserID: validUser, CoverColor: stringPtr("#123456"), CoverAssetID: &validAsset},
			wantErr: true,
		},
		{
			name:    "Valid clearCover",
			input:   services.UpdateMeInput{UserID: validUser, ClearCover: true},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := services.ValidateUpdateMeInput(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateUpdateMeInput() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestUserService_ValidateFollowAndUnfollow(t *testing.T) {
	actorID := uuid.NewString()
	targetID := uuid.NewString()

	t.Run("ValidateFollowUser", func(t *testing.T) {
		tests := []struct {
			name      string
			currentID string
			targetID  string
			wantErr   bool
			errType   error
		}{
			{"Valid follow distinct users", actorID, targetID, false, nil},
			{"Self-follow rejected", actorID, actorID, true, services.ErrSelfFollow},
			{"Malformed currentID", "not-a-uuid", targetID, true, services.ErrValidation},
			{"Nil currentID", "00000000-0000-0000-0000-000000000000", targetID, true, services.ErrValidation},
			{"Malformed targetID", actorID, "not-a-uuid", true, services.ErrValidation},
			{"Nil targetID", actorID, "00000000-0000-0000-0000-000000000000", true, services.ErrValidation},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, _, err := services.ValidateFollowUser(tt.currentID, tt.targetID)
				if (err != nil) != tt.wantErr {
					t.Fatalf("ValidateFollowUser() error = %v, wantErr %v", err, tt.wantErr)
				}
				if tt.errType != nil && !errors.Is(err, tt.errType) {
					t.Errorf("expected error %v, got %v", tt.errType, err)
				}
			})
		}
	})

	t.Run("ValidateUnfollowUser", func(t *testing.T) {
		tests := []struct {
			name      string
			currentID string
			targetID  string
			wantErr   bool
			errType   error
		}{
			{"Valid unfollow distinct users", actorID, targetID, false, nil},
			{"Self-unfollow rejected", actorID, actorID, true, services.ErrSelfFollow},
			{"Malformed currentID", "not-a-uuid", targetID, true, services.ErrValidation},
			{"Malformed targetID", actorID, "not-a-uuid", true, services.ErrValidation},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, _, err := services.ValidateUnfollowUser(tt.currentID, tt.targetID)
				if (err != nil) != tt.wantErr {
					t.Fatalf("ValidateUnfollowUser() error = %v, wantErr %v", err, tt.wantErr)
				}
				if tt.errType != nil && !errors.Is(err, tt.errType) {
					t.Errorf("expected error %v, got %v", tt.errType, err)
				}
			})
		}
	})
}

func TestUserService_ValidateFollowersAndFollowing(t *testing.T) {
	validTarget := uuid.NewString()

	tests := []struct {
		name    string
		target  string
		limit   int
		cursor  string
		wantErr bool
	}{
		{"Valid pagination parameters", validTarget, 20, "", false},
		{"Valid limit boundary 1", validTarget, 1, "", false},
		{"Valid limit boundary 100", validTarget, 100, "", false},
		{"Malformed target user ID", "not-a-uuid", 20, "", true},
		{"Limit < 1", validTarget, 0, "", true},
		{"Limit > 100", validTarget, 101, "", true},
		{"Invalid cursor format", validTarget, 20, "invalid-cursor-data", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, _, _, err1 := services.ValidateGetFollowers(tt.target, tt.limit, tt.cursor)
			if (err1 != nil) != tt.wantErr {
				t.Errorf("ValidateGetFollowers() error = %v, wantErr %v", err1, tt.wantErr)
			}
			_, _, _, _, err2 := services.ValidateGetFollowing(tt.target, tt.limit, tt.cursor)
			if (err2 != nil) != tt.wantErr {
				t.Errorf("ValidateGetFollowing() error = %v, wantErr %v", err2, tt.wantErr)
			}
		})
	}
}

func TestUserService_FollowRelationshipFlags(t *testing.T) {
	ctx := context.Background()
	repo := newFakeUserRepo()
	svc := services.NewUserService(repo, "https://storage.local")

	viewerID := uuid.NewString()
	targetID := uuid.NewString()
	mutualID := uuid.NewString()
	oneWayFollowerID := uuid.NewString()

	repo.users[viewerID] = &models.UserDetail{ID: viewerID, Username: "viewer"}
	repo.users[targetID] = &models.UserDetail{ID: targetID, Username: "target"}
	repo.users[mutualID] = &models.UserDetail{ID: mutualID, Username: "mutual"}
	repo.users[oneWayFollowerID] = &models.UserDetail{ID: oneWayFollowerID, Username: "fan_only"}

	// Setup relationships:
	// viewer -> target (viewer follows target)
	// viewer -> mutual AND mutual -> viewer (mutual follow)
	// oneWayFollower -> viewer (follows viewer, viewer does NOT follow back)
	_, _ = svc.FollowUser(ctx, viewerID, targetID)
	_, _ = svc.FollowUser(ctx, viewerID, mutualID)
	_, _ = svc.FollowUser(ctx, mutualID, viewerID)
	_, _ = svc.FollowUser(ctx, oneWayFollowerID, viewerID)

	// viewer's followers include mutual (is_following=true, is_followed_by=true)
	// and fan_only (is_following=false, is_followed_by=true).
	followersRes, err := svc.GetFollowers(ctx, viewerID, viewerID, 20, "")
	if err != nil {
		t.Fatalf("GetFollowers failed: %v", err)
	}
	flagsByID := make(map[string][2]bool)
	for _, u := range followersRes.Data {
		flagsByID[u.ID] = [2]bool{u.IsFollowing, u.IsFollowedBy}
	}
	if flagsByID[mutualID] != [2]bool{true, true} {
		t.Fatalf("expected mutual flags [true true], got %v", flagsByID[mutualID])
	}
	if flagsByID[oneWayFollowerID] != [2]bool{false, true} {
		t.Fatalf("expected oneWayFollower flags [false true], got %v", flagsByID[oneWayFollowerID])
	}

	// viewer's following includes target (is_following=true, is_followed_by=false)
	// and mutual (is_following=true, is_followed_by=true).
	followingRes, err := svc.GetFollowing(ctx, viewerID, viewerID, 20, "")
	if err != nil {
		t.Fatalf("GetFollowing failed: %v", err)
	}
	followingFlagsByID := make(map[string][2]bool)
	for _, u := range followingRes.Data {
		followingFlagsByID[u.ID] = [2]bool{u.IsFollowing, u.IsFollowedBy}
	}
	if followingFlagsByID[targetID] != [2]bool{true, false} {
		t.Fatalf("expected target flags [true false], got %v", followingFlagsByID[targetID])
	}
	if followingFlagsByID[mutualID] != [2]bool{true, true} {
		t.Fatalf("expected mutual flags [true true], got %v", followingFlagsByID[mutualID])
	}
}

func TestUserService_FailFastZeroRepoCalls(t *testing.T) {
	repo := newCallCountingUserRepo()
	svc := services.NewUserService(repo, "https://storage.local")
	ctx := context.Background()

	// 1. GetProfile invalid username -> 0 repo calls and returns ErrNotFound
	_, err := svc.GetProfile(ctx, "in")
	if !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if repo.getByNameCalls != 0 {
		t.Errorf("expected 0 repo getByName calls, got %d", repo.getByNameCalls)
	}

	// 2. GetMe invalid userID -> 0 repo calls
	_, err = svc.GetMe(ctx, "invalid-user-uuid")
	if !errors.Is(err, services.ErrValidation) {
		t.Fatalf("expected ErrValidation, got %v", err)
	}
	if repo.getByIDCalls != 0 {
		t.Errorf("expected 0 repo getByID calls, got %d", repo.getByIDCalls)
	}

	// 3. UpdateMe empty update -> 0 repo calls
	_, err = svc.UpdateMe(ctx, uuid.NewString(), nil, nil, false)
	if !errors.Is(err, services.ErrValidation) {
		t.Fatalf("expected ErrValidation on empty update, got %v", err)
	}
	if repo.updateCalls != 0 {
		t.Errorf("expected 0 repo update calls, got %d", repo.updateCalls)
	}

	// 4. FollowUser self-follow -> 0 repo calls
	selfID := uuid.NewString()
	_, err = svc.FollowUser(ctx, selfID, selfID)
	if !errors.Is(err, services.ErrSelfFollow) {
		t.Fatalf("expected ErrSelfFollow, got %v", err)
	}
	if repo.followCalls != 0 || repo.isFollowCalls != 0 {
		t.Errorf("expected 0 repo calls on self-follow, got follow=%d isFollow=%d", repo.followCalls, repo.isFollowCalls)
	}

	// 5. UnfollowUser self-unfollow -> 0 repo calls
	_, err = svc.UnfollowUser(ctx, selfID, selfID)
	if !errors.Is(err, services.ErrSelfFollow) {
		t.Fatalf("expected ErrSelfFollow, got %v", err)
	}
	if repo.unfollowCalls != 0 || repo.isFollowCalls != 0 {
		t.Errorf("expected 0 repo calls on self-unfollow, got unfollow=%d isFollow=%d", repo.unfollowCalls, repo.isFollowCalls)
	}

	// 6. GetFollowers invalid target -> 0 repo calls
	_, err = svc.GetFollowers(ctx, "invalid-uuid", "", 20, "")
	if !errors.Is(err, services.ErrValidation) {
		t.Fatalf("expected ErrValidation on invalid target in GetFollowers, got %v", err)
	}
	if repo.followersCalls != 0 {
		t.Errorf("expected 0 repo followers calls, got %d", repo.followersCalls)
	}

	// 7. GetFollowing invalid target -> 0 repo calls
	_, err = svc.GetFollowing(ctx, "invalid-uuid", "", 20, "")
	if !errors.Is(err, services.ErrValidation) {
		t.Fatalf("expected ErrValidation on invalid target in GetFollowing, got %v", err)
	}
	if repo.followingCalls != 0 {
		t.Errorf("expected 0 repo following calls, got %d", repo.followingCalls)
	}

	// 8. DeleteMe invalid userID -> 0 repo calls
	err = svc.DeleteMe(ctx, "invalid-user-uuid")
	if !errors.Is(err, services.ErrValidation) {
		t.Fatalf("expected ErrValidation on invalid userID in DeleteMe, got %v", err)
	}
	if repo.softDeleteCalls != 0 {
		t.Errorf("expected 0 repo softDelete calls, got %d", repo.softDeleteCalls)
	}

	// ValidateDeleteMe directly
	if _, err := services.ValidateDeleteMe("not-a-uuid"); !errors.Is(err, services.ErrValidation) {
		t.Errorf("expected ErrValidation from ValidateDeleteMe, got %v", err)
	}
	validID := uuid.NewString()
	if got, err := services.ValidateDeleteMe(validID); err != nil || got != validID {
		t.Errorf("expected ValidateDeleteMe(%q) to succeed, got %q, %v", validID, got, err)
	}

	// 9. BlockUser self-block & invalid UUID -> 0 repo calls
	if _, err := svc.BlockUser(ctx, selfID, selfID); !errors.Is(err, services.ErrValidation) {
		t.Fatalf("expected ErrValidation on self-block, got %v", err)
	}
	if _, err := svc.BlockUser(ctx, "bad-uuid", selfID); !errors.Is(err, services.ErrValidation) {
		t.Fatalf("expected ErrValidation on bad blocker uuid, got %v", err)
	}
	if _, err := svc.UnblockUser(ctx, selfID, "bad-uuid"); !errors.Is(err, services.ErrValidation) {
		t.Fatalf("expected ErrValidation on bad unblock target uuid, got %v", err)
	}
	if repo.blockCalls != 0 || repo.unblockCalls != 0 {
		t.Errorf("expected 0 repo block/unblock calls on invalid input, got block=%d unblock=%d", repo.blockCalls, repo.unblockCalls)
	}

	// 10. GetBlockedUsers & GetHistory invalid cursor/uuid -> 0 repo calls
	if _, err := svc.GetBlockedUsers(ctx, selfID, 20, "not-a-valid-cursor"); !errors.Is(err, services.ErrValidation) {
		t.Fatalf("expected ErrValidation on invalid blocks cursor, got %v", err)
	}
	if _, err := svc.GetHistory(ctx, selfID, 20, "not-a-valid-cursor"); !errors.Is(err, services.ErrValidation) {
		t.Fatalf("expected ErrValidation on invalid history cursor, got %v", err)
	}
	if err := svc.ClearHistory(ctx, "bad-uuid"); !errors.Is(err, services.ErrValidation) {
		t.Fatalf("expected ErrValidation on invalid clear history uuid, got %v", err)
	}
	if repo.blocksListCalls != 0 || repo.historyCalls != 0 || repo.clearHistCalls != 0 {
		t.Errorf("expected 0 repo list/clear calls on invalid input")
	}

	// 11. SubmitFeedback invalid payloads -> 0 repo calls
	badUID := "not-a-uuid"
	for _, tc := range []struct {
		name string
		uid  *string
		cat  string
		msg  string
	}{
		{"empty category", nil, "   ", "valid message"},
		{"category > 50 runes", nil, strings.Repeat("c", 51), "valid message"},
		{"category control char", nil, "bug\nreport", "valid message"},
		{"empty message", nil, "bug", "   \t\n  "},
		{"message > 2000 runes", nil, "bug", strings.Repeat("m", 2001)},
		{"message null byte", nil, "bug", "bad\x00msg"},
		{"invalid user uuid", &badUID, "bug", "valid message"},
	} {
		if _, err := svc.SubmitFeedback(ctx, tc.uid, tc.cat, tc.msg); !errors.Is(err, services.ErrValidation) {
			t.Errorf("%s: expected ErrValidation, got %v", tc.name, err)
		}
	}
	if repo.feedbackCalls != 0 {
		t.Errorf("expected 0 repo feedback calls on invalid input, got %d", repo.feedbackCalls)
	}
}
