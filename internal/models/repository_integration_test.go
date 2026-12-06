package models_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/models"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/testhelper"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type dbFixture struct {
	superPool *pgxpool.Pool
	appPool   *pgxpool.Pool
	anonPool  *pgxpool.Pool
	repo      *models.Repository
	ctx       context.Context
}

func setupDB(t *testing.T) *dbFixture {
	ctx := context.Background()
	superConn, appConn, anonConn, err := testhelper.SetupTestDB(ctx)
	if err != nil {
		t.Fatalf("failed to setup test database: %v", err)
	}

	superPool, err := pgxpool.New(ctx, superConn)
	if err != nil {
		t.Fatalf("failed to connect to super db: %v", err)
	}

	appPool, err := pgxpool.New(ctx, appConn)
	if err != nil {
		t.Fatalf("failed to connect to app db: %v", err)
	}

	anonPool, err := pgxpool.New(ctx, anonConn)
	if err != nil {
		t.Fatalf("failed to connect to anon db: %v", err)
	}

	repo := models.NewRepository(appPool)

	t.Cleanup(func() {
		anonPool.Close()
		appPool.Close()
		superPool.Close()
	})

	return &dbFixture{
		superPool: superPool,
		appPool:   appPool,
		anonPool:  anonPool,
		repo:      repo,
		ctx:       ctx,
	}
}

func makeTestUser(t *testing.T, f *dbFixture, prefix string) *models.User {
	uid := uuid.New().String()[:8]
	username := fmt.Sprintf("%s_%s", prefix, uid)
	email := fmt.Sprintf("%s_%s@test.com", prefix, uid)
	u, err := f.repo.CreateUser(f.ctx, username, email, "Test "+prefix, time.Date(1995, 1, 1, 0, 0, 0, 0, time.UTC), "user")
	if err != nil {
		t.Fatalf("failed to make test user %s: %v", prefix, err)
	}
	return u
}

// ---------------------------------------------------------------------------
// Acceptance Criteria: Database rule tests
// ---------------------------------------------------------------------------

// 1. A duplicate like does not change like_count.
func TestDBRule_DuplicateLikeDoesNotChangeLikeCount(t *testing.T) {
	f := setupDB(t)

	author := makeTestUser(t, f, "aut1")
	liker := makeTestUser(t, f, "lik1")

	p, err := f.repo.CreatePost(f.ctx, author.ID, "Post for duplicate like test", nil)
	if err != nil {
		t.Fatalf("failed to create post: %v", err)
	}

	// Initial like
	liked, err := f.repo.LikePost(f.ctx, liker.ID, p.ID)
	if err != nil || !liked {
		t.Fatalf("expected first like to succeed, got liked=%v, err=%v", liked, err)
	}

	var count1 int
	err = f.appPool.QueryRow(f.ctx, "SELECT like_count FROM public.posts WHERE id = $1", p.ID).Scan(&count1)
	if err != nil || count1 != 1 {
		t.Fatalf("expected like_count=1 after first like, got %d (err: %v)", count1, err)
	}

	// Duplicate like
	liked2, err := f.repo.LikePost(f.ctx, liker.ID, p.ID)
	if err != nil {
		t.Fatalf("duplicate like returned unexpected err: %v", err)
	}
	if liked2 {
		t.Errorf("expected duplicate like to return liked=false")
	}

	var count2 int
	err = f.appPool.QueryRow(f.ctx, "SELECT like_count FROM public.posts WHERE id = $1", p.ID).Scan(&count2)
	if err != nil || count2 != 1 {
		t.Fatalf("expected like_count to remain 1, got %d (err: %v)", count2, err)
	}
}

// 2. Deleting a like decrements like_count, never below zero.
func TestDBRule_DeletingLikeDecrementsLikeCountNeverBelowZero(t *testing.T) {
	f := setupDB(t)

	author := makeTestUser(t, f, "aut2")
	liker := makeTestUser(t, f, "lik2")

	p, err := f.repo.CreatePost(f.ctx, author.ID, "Post for delete like test", nil)
	if err != nil {
		t.Fatalf("failed to create post: %v", err)
	}

	// Like then unlike
	_, _ = f.repo.LikePost(f.ctx, liker.ID, p.ID)
	unliked, err := f.repo.UnlikePost(f.ctx, liker.ID, p.ID)
	if err != nil || !unliked {
		t.Fatalf("failed to unlike: %v", err)
	}

	var count int
	_ = f.appPool.QueryRow(f.ctx, "SELECT like_count FROM public.posts WHERE id = $1", p.ID).Scan(&count)
	if count != 0 {
		t.Fatalf("expected like_count=0 after delete, got %d", count)
	}

	// Unlike again when no like exists
	unliked2, err := f.repo.UnlikePost(f.ctx, liker.ID, p.ID)
	if err != nil || unliked2 {
		t.Fatalf("expected unliked2=false, got %v, err=%v", unliked2, err)
	}

	// Direct delete statement simulation to test trigger 'greatest(like_count - 1, 0)'
	_, _ = f.superPool.Exec(f.ctx, "DELETE FROM public.likes WHERE post_id = $1", p.ID)
	_ = f.appPool.QueryRow(f.ctx, "SELECT like_count FROM public.posts WHERE id = $1", p.ID).Scan(&count)
	if count < 0 {
		t.Fatalf("like_count fell below zero: %d", count)
	}
}

// 3. Soft-deleting a comment decrements comment_count, and restoring it increments it again.
func TestDBRule_SoftDeletingCommentDecrementsAndRestoringIncrements(t *testing.T) {
	f := setupDB(t)

	author := makeTestUser(t, f, "caut")
	p, err := f.repo.CreatePost(f.ctx, author.ID, "Post for comment count rule", nil)
	if err != nil {
		t.Fatalf("failed to create post: %v", err)
	}

	c, err := f.repo.CreateComment(f.ctx, p.ID, author.ID, "Comment 1")
	if err != nil {
		t.Fatalf("failed to create comment: %v", err)
	}

	var count1 int
	_ = f.appPool.QueryRow(f.ctx, "SELECT comment_count FROM public.posts WHERE id = $1", p.ID).Scan(&count1)
	if count1 != 1 {
		t.Fatalf("expected comment_count=1 after insert, got %d", count1)
	}

	// Soft delete comment
	if err := f.repo.SoftDeleteComment(f.ctx, c.ID); err != nil {
		t.Fatalf("failed to soft delete comment: %v", err)
	}

	var count2 int
	_ = f.appPool.QueryRow(f.ctx, "SELECT comment_count FROM public.posts WHERE id = $1", p.ID).Scan(&count2)
	if count2 != 0 {
		t.Fatalf("expected comment_count=0 after soft delete, got %d", count2)
	}

	// Restore comment by setting deleted_at = NULL
	_, err = f.appPool.Exec(f.ctx, "UPDATE public.comments SET deleted_at = NULL WHERE id = $1", c.ID)
	if err != nil {
		t.Fatalf("failed to restore comment: %v", err)
	}

	var count3 int
	_ = f.appPool.QueryRow(f.ctx, "SELECT comment_count FROM public.posts WHERE id = $1", p.ID).Scan(&count3)
	if count3 != 1 {
		t.Fatalf("expected comment_count=1 after restoration, got %d", count3)
	}
}

// 4. A share can be inserted only once per user and post.
func TestDBRule_ShareInsertedOnlyOncePerUserAndPost(t *testing.T) {
	f := setupDB(t)

	author := makeTestUser(t, f, "shaut")
	sharer := makeTestUser(t, f, "shuser")

	p, err := f.repo.CreatePost(f.ctx, author.ID, "Post for share unique rule", nil)
	if err != nil {
		t.Fatalf("failed to create post: %v", err)
	}

	// 1. Direct insertion to test the DB unique constraint shares_user_post_unique
	_, err = f.appPool.Exec(f.ctx, "INSERT INTO public.shares (id, user_id, post_id, quote) VALUES ($1, $2, $3, $4)",
		uuid.New().String(), sharer.ID, p.ID, "First share")
	if err != nil {
		t.Fatalf("expected first share insert to succeed: %v", err)
	}

	// Second insert must fail with unique constraint violation
	_, err = f.appPool.Exec(f.ctx, "INSERT INTO public.shares (id, user_id, post_id, quote) VALUES ($1, $2, $3, $4)",
		uuid.New().String(), sharer.ID, p.ID, "Duplicate share")
	if err == nil {
		t.Fatalf("expected duplicate share insert to fail with unique constraint, but it succeeded")
	}
	if !strings.Contains(err.Error(), "shares_user_post_unique") {
		t.Errorf("expected error to mention 'shares_user_post_unique', got: %v", err)
	}
}

// 5. Attaching a fifth image to a post fails.
func TestDBRule_AttachingFifthImageFails(t *testing.T) {
	f := setupDB(t)

	author := makeTestUser(t, f, "imguser")
	p, err := f.repo.CreatePost(f.ctx, author.ID, "Post for 5 images rule", nil)
	if err != nil {
		t.Fatalf("failed to create post: %v", err)
	}

	// Create and complete 5 assets for author
	var assetIDs []string
	for i := 0; i < 5; i++ {
		key := fmt.Sprintf("u/%s/img_%d.jpg", author.ID, i)
		a, err := f.repo.CreateAsset(f.ctx, uuid.New().String(), author.ID, "post_image", "media", key, "image/jpeg", 1024)
		if err != nil {
			t.Fatalf("failed to create asset: %v", err)
		}
		_, err = f.repo.CompleteAsset(f.ctx, a.ID)
		if err != nil {
			t.Fatalf("failed to complete asset: %v", err)
		}
		assetIDs = append(assetIDs, a.ID)
	}

	// Attach 4 images: should succeed
	for i := 0; i < 4; i++ {
		_, err = f.appPool.Exec(f.ctx, "INSERT INTO public.post_assets (post_id, asset_id, position) VALUES ($1, $2, $3)", p.ID, assetIDs[i], i)
		if err != nil {
			t.Fatalf("attaching image %d failed: %v", i+1, err)
		}
	}

	// Attach 5th image: must fail by trigger
	_, err = f.appPool.Exec(f.ctx, "INSERT INTO public.post_assets (post_id, asset_id, position) VALUES ($1, $2, $3)", p.ID, assetIDs[4], 4)
	if err == nil {
		t.Fatalf("expected 5th image attachment to fail, but it succeeded")
	}
	if !strings.Contains(err.Error(), "already has 4 images") {
		t.Errorf("expected trigger error message to mention 'already has 4 images', got: %v", err)
	}
}

// 6. Attaching another user's asset to a post fails.
func TestDBRule_AttachingAnotherUsersAssetFails(t *testing.T) {
	f := setupDB(t)

	user1 := makeTestUser(t, f, "u1asset")
	user2 := makeTestUser(t, f, "u2asset")

	p, err := f.repo.CreatePost(f.ctx, user1.ID, "Post by user 1", nil)
	if err != nil {
		t.Fatalf("failed to create post: %v", err)
	}

	// User2's asset
	key := fmt.Sprintf("u/%s/other.jpg", user2.ID)
	a, err := f.repo.CreateAsset(f.ctx, uuid.New().String(), user2.ID, "post_image", "media", key, "image/jpeg", 1024)
	if err != nil {
		t.Fatalf("failed to create asset: %v", err)
	}
	_, err = f.repo.CompleteAsset(f.ctx, a.ID)
	if err != nil {
		t.Fatalf("failed to complete asset: %v", err)
	}

	// Attach User2's asset to User1's post
	_, err = f.appPool.Exec(f.ctx, "INSERT INTO public.post_assets (post_id, asset_id, position) VALUES ($1, $2, 0)", p.ID, a.ID)
	if err == nil {
		t.Fatalf("expected attaching another user's asset to fail, but it succeeded")
	}
	if !strings.Contains(err.Error(), "not owned by the post author") {
		t.Errorf("expected error to mention 'not owned by the post author', got: %v", err)
	}
}

// 7. Attaching an avatar asset as a post image fails.
func TestDBRule_AttachingAvatarAssetAsPostImageFails(t *testing.T) {
	f := setupDB(t)

	user := makeTestUser(t, f, "uavatar")
	p, err := f.repo.CreatePost(f.ctx, user.ID, "Post by user", nil)
	if err != nil {
		t.Fatalf("failed to create post: %v", err)
	}

	// User creates an avatar asset (kind = 'avatar')
	key := fmt.Sprintf("u/%s/avatar.png", user.ID)
	a, err := f.repo.CreateAsset(f.ctx, uuid.New().String(), user.ID, "avatar", "media", key, "image/png", 2048)
	if err != nil {
		t.Fatalf("failed to create asset: %v", err)
	}
	_, err = f.repo.CompleteAsset(f.ctx, a.ID)
	if err != nil {
		t.Fatalf("failed to complete asset: %v", err)
	}

	// Attempt to attach avatar asset as post image
	_, err = f.appPool.Exec(f.ctx, "INSERT INTO public.post_assets (post_id, asset_id, position) VALUES ($1, $2, 0)", p.ID, a.ID)
	if err == nil {
		t.Fatalf("expected attaching avatar asset to post to fail, but it succeeded")
	}
	if !strings.Contains(err.Error(), "must be a ready post_image") {
		t.Errorf("expected error to mention 'must be a ready post_image', got: %v", err)
	}
}

// 8. A user cannot follow themselves.
func TestDBRule_UserCannotFollowThemselves(t *testing.T) {
	f := setupDB(t)

	user := makeTestUser(t, f, "selfuser")

	// Attempt self-follow via SQL
	_, err := f.appPool.Exec(f.ctx, "INSERT INTO public.follows (follower_id, followee_id) VALUES ($1, $1)", user.ID)
	if err == nil {
		t.Fatalf("expected self-follow to fail check constraint, but it succeeded")
	}
	if !strings.Contains(err.Error(), "no_self_follow") {
		t.Errorf("expected check constraint error 'no_self_follow', got: %v", err)
	}

	// Also via repo method
	_, err = f.repo.Follow(f.ctx, user.ID, user.ID)
	if err == nil {
		t.Fatalf("expected repo.Follow self-follow to fail, but got nil")
	}
}

// 9. An anon connection cannot read public.users.
func TestDBRule_AnonCannotReadPublicUsers(t *testing.T) {
	f := setupDB(t)

	// Create user as api_app
	u := makeTestUser(t, f, "anoncheck")

	// api_app can read public.users
	var countApp int
	err := f.appPool.QueryRow(f.ctx, "SELECT count(*) FROM public.users WHERE id = $1", u.ID).Scan(&countApp)
	if err != nil || countApp != 1 {
		t.Fatalf("api_app failed to read user: count=%d, err=%v", countApp, err)
	}

	// anon connects and attempts to read public.users
	var countAnon int
	err = f.anonPool.QueryRow(f.ctx, "SELECT count(*) FROM public.users WHERE id = $1", u.ID).Scan(&countAnon)
	// Due to RLS, anon gets 0 rows (count=0) without error or permission denied
	if countAnon != 0 {
		t.Fatalf("RLS breach: anon was able to read %d rows from public.users", countAnon)
	}
}

// ---------------------------------------------------------------------------
// Additional Repository Integration Tests (Users, Posts, Search, Auth, Assets)
// ---------------------------------------------------------------------------

func TestRepository_UserLifecycle(t *testing.T) {
	f := setupDB(t)

	u := makeTestUser(t, f, "lifecycle")

	// Find by email
	byEmail, err := f.repo.FindUserByEmail(f.ctx, u.Email)
	if err != nil || byEmail.ID != u.ID {
		t.Fatalf("FindUserByEmail failed: %v", err)
	}

	// Find by ID
	byID, err := f.repo.FindUserByID(f.ctx, u.ID)
	if err != nil || byID.Username != u.Username {
		t.Fatalf("FindUserByID failed: %v", err)
	}

	// Get by username
	byName, err := f.repo.GetUserByUsername(f.ctx, u.Username)
	if err != nil || byName.ID != u.ID {
		t.Fatalf("GetUserByUsername failed: %v", err)
	}

	// IsUsernameTaken
	taken, err := f.repo.IsUsernameTaken(f.ctx, u.Username)
	if err != nil || !taken {
		t.Fatalf("expected username to be taken: %v", err)
	}

	// Update user profile
	newName := "New Name"
	updated, err := f.repo.UpdateUserProfile(f.ctx, models.UpdateUserProfileParams{
		ID:          u.ID,
		DisplayName: &newName,
	})
	if err != nil || updated.DisplayName != newName {
		t.Fatalf("UpdateUserProfile failed: %v", err)
	}

	// Create a valid avatar asset for user
	avatarKey := fmt.Sprintf("u/%s/avatar.png", u.ID)
	avatarAsset, err := f.repo.CreateAsset(f.ctx, uuid.New().String(), u.ID, "avatar", "media", avatarKey, "image/png", 2048)
	if err != nil {
		t.Fatalf("CreateAsset failed: %v", err)
	}
	_, err = f.repo.CompleteAsset(f.ctx, avatarAsset.ID)
	if err != nil {
		t.Fatalf("CompleteAsset failed: %v", err)
	}

	// Update user profile with valid ready avatar
	updatedAvatar, err := f.repo.UpdateUserProfile(f.ctx, models.UpdateUserProfileParams{
		ID:            u.ID,
		AvatarAssetID: &avatarAsset.ID,
	})
	if err != nil || updatedAvatar.AvatarAssetID == nil || *updatedAvatar.AvatarAssetID != avatarAsset.ID {
		t.Fatalf("UpdateUserProfile with valid avatar failed: %v", err)
	}

	// Clear avatar
	clearedAvatar, err := f.repo.UpdateUserProfile(f.ctx, models.UpdateUserProfileParams{
		ID:          u.ID,
		ClearAvatar: true,
	})
	if err != nil || clearedAvatar.AvatarAssetID != nil {
		t.Fatalf("UpdateUserProfile clear avatar failed: %v", err)
	}

	// Attempt setting another user's asset as avatar -> trigger must reject
	otherUser := makeTestUser(t, f, "otheravatar")
	otherKey := fmt.Sprintf("u/%s/avatar.png", otherUser.ID)
	otherAsset, err := f.repo.CreateAsset(f.ctx, uuid.New().String(), otherUser.ID, "avatar", "media", otherKey, "image/png", 2048)
	if err != nil {
		t.Fatalf("CreateAsset failed: %v", err)
	}
	_, _ = f.repo.CompleteAsset(f.ctx, otherAsset.ID)

	_, err = f.repo.UpdateUserProfile(f.ctx, models.UpdateUserProfileParams{
		ID:            u.ID,
		AvatarAssetID: &otherAsset.ID,
	})
	if err == nil || !strings.Contains(err.Error(), "trigger validation error") {
		t.Fatalf("expected trigger validation error when using another user's asset as avatar, got: %v", err)
	}
}

func TestRepository_FollowLifecycle(t *testing.T) {
	f := setupDB(t)

	u1 := makeTestUser(t, f, "flw1")
	u2 := makeTestUser(t, f, "flw2")

	// Follow
	followed, err := f.repo.Follow(f.ctx, u1.ID, u2.ID)
	if err != nil || !followed {
		t.Fatalf("Follow failed: %v", err)
	}

	// Duplicate follow
	followed2, err := f.repo.Follow(f.ctx, u1.ID, u2.ID)
	if err != nil || followed2 {
		t.Fatalf("Duplicate follow should return false: %v", err)
	}

	// Check followers / following
	followers, err := f.repo.GetFollowers(f.ctx, u2.ID, u1.ID, 10, nil, "")
	if err != nil || len(followers) != 1 || followers[0].ID != u1.ID {
		t.Fatalf("GetFollowers failed: %v", err)
	}

	following, err := f.repo.GetFollowing(f.ctx, u1.ID, u1.ID, 10, nil, "")
	if err != nil || len(following) != 1 || following[0].ID != u2.ID {
		t.Fatalf("GetFollowing failed: %v", err)
	}

	// Test cursor pagination for followers & following
	cursorTime := followers[0].CreatedAt
	cursorID := followers[0].ID
	pagedFollowers, err := f.repo.GetFollowers(f.ctx, u2.ID, u1.ID, 10, &cursorTime, cursorID)
	if err != nil {
		t.Fatalf("GetFollowers with cursor failed: %v", err)
	}
	if len(pagedFollowers) != 0 {
		t.Errorf("expected 0 followers after last item cursor, got %d", len(pagedFollowers))
	}

	fCursorTime := following[0].CreatedAt
	fCursorID := following[0].ID
	pagedFollowing, err := f.repo.GetFollowing(f.ctx, u1.ID, u1.ID, 10, &fCursorTime, fCursorID)
	if err != nil {
		t.Fatalf("GetFollowing with cursor failed: %v", err)
	}
	if len(pagedFollowing) != 0 {
		t.Errorf("expected 0 following after last item cursor, got %d", len(pagedFollowing))
	}

	// Unfollow
	unfollowed, err := f.repo.Unfollow(f.ctx, u1.ID, u2.ID)
	if err != nil || !unfollowed {
		t.Fatalf("Unfollow failed: %v", err)
	}
}

func TestRepository_PostAndCommentLifecycle(t *testing.T) {
	f := setupDB(t)

	author := makeTestUser(t, f, "pclifecycle")

	// Create post
	p, err := f.repo.CreatePost(f.ctx, author.ID, "Post Lifecycle Body", nil)
	if err != nil {
		t.Fatalf("CreatePost failed: %v", err)
	}

	// Get post by ID
	pDetail, err := f.repo.GetPostByID(f.ctx, p.ID, &author.ID)
	if err != nil || pDetail.Body != "Post Lifecycle Body" {
		t.Fatalf("GetPostByID failed: %v", err)
	}

	// Update post
	upd, err := f.repo.UpdatePost(f.ctx, p.ID, "Updated Body")
	if err != nil || upd.Body != "Updated Body" {
		t.Fatalf("UpdatePost failed: %v", err)
	}

	// Comments
	c, err := f.repo.CreateComment(f.ctx, p.ID, author.ID, "Comment Body")
	if err != nil {
		t.Fatalf("CreateComment failed: %v", err)
	}

	cDetail, err := f.repo.GetCommentByID(f.ctx, c.ID)
	if err != nil || cDetail.Body != "Comment Body" {
		t.Fatalf("GetCommentByID failed: %v", err)
	}

	cList, err := f.repo.GetCommentsByPostID(f.ctx, p.ID, 10, nil, "")
	if err != nil || len(cList) != 1 {
		t.Fatalf("GetCommentsByPostID failed: %v", err)
	}

	// Soft delete comment
	if err := f.repo.SoftDeleteComment(f.ctx, c.ID); err != nil {
		t.Fatalf("SoftDeleteComment failed: %v", err)
	}

	// Soft delete post
	if err := f.repo.SoftDeletePost(f.ctx, p.ID); err != nil {
		t.Fatalf("SoftDeletePost failed: %v", err)
	}
}

func TestRepository_AssetLifecycle(t *testing.T) {
	f := setupDB(t)

	user := makeTestUser(t, f, "assetuser")

	key := fmt.Sprintf("u/%s/photo.jpg", user.ID)
	a, err := f.repo.CreateAsset(f.ctx, uuid.New().String(), user.ID, "post_image", "media", key, "image/jpeg", 5000)
	if err != nil {
		t.Fatalf("CreateAsset failed: %v", err)
	}

	// GetAssetByID
	got, err := f.repo.GetAssetByID(f.ctx, a.ID)
	if err != nil || got.Status != "pending" {
		t.Fatalf("GetAssetByID failed: %v", err)
	}

	// CompleteAsset
	completed, err := f.repo.CompleteAsset(f.ctx, a.ID)
	if err != nil || completed.Status != "ready" {
		t.Fatalf("CompleteAsset failed: %v", err)
	}

	// DeleteAssets
	if err := f.repo.DeleteAssets(f.ctx, []string{a.ID}); err != nil {
		t.Fatalf("DeleteAssets failed: %v", err)
	}

	// Test GetExpiredPendingAssets
	expiredKey := fmt.Sprintf("u/%s/expired.jpg", user.ID)
	expiredID := uuid.New().String()
	_, err = f.appPool.Exec(f.ctx, `
		INSERT INTO public.assets (id, owner_id, kind, storage_bucket, storage_key, mime_type, size_bytes, status, upload_expires_at, created_at)
		VALUES ($1, $2, 'post_image', 'media', $3, 'image/jpeg', 1000, 'pending', now() - interval '1 hour', now() - interval '2 hours');
	`, expiredID, user.ID, expiredKey)
	if err != nil {
		t.Fatalf("failed to insert expired pending asset: %v", err)
	}

	expiredAssets, err := f.repo.GetExpiredPendingAssets(f.ctx)
	if err != nil {
		t.Fatalf("GetExpiredPendingAssets failed: %v", err)
	}
	foundExpired := false
	for _, ea := range expiredAssets {
		if ea.ID == expiredID {
			foundExpired = true
			break
		}
	}
	if !foundExpired {
		t.Fatalf("expected to find expired asset %s in GetExpiredPendingAssets results", expiredID)
	}

	// Clean up expired asset
	if err := f.repo.DeleteAssets(f.ctx, []string{expiredID}); err != nil {
		t.Fatalf("DeleteAssets on expired asset failed: %v", err)
	}
}

func TestRepository_AuthLifecycle(t *testing.T) {
	f := setupDB(t)

	email := "auth_test@example.com"
	codeHash := fmt.Sprintf("%x", sha256.Sum256([]byte("code_seed_1")))

	// CreateLoginCode
	err := f.repo.CreateLoginCode(f.ctx, email, codeHash, time.Now().Add(10*time.Minute))
	if err != nil {
		t.Fatalf("CreateLoginCode failed: %v", err)
	}

	// CheckLoginCodeCooldown
	inCooldown, err := f.repo.CheckLoginCodeCooldown(f.ctx, email, 60*time.Second)
	if err != nil || !inCooldown {
		t.Fatalf("expected cooldown=true, got %v (err: %v)", inCooldown, err)
	}

	// GetLatestActiveCode
	code, err := f.repo.GetLatestActiveCode(f.ctx, email)
	if err != nil || code.CodeHash != codeHash {
		t.Fatalf("GetLatestActiveCode failed: %v", err)
	}

	// IncrementAttempts
	if err := f.repo.IncrementAttempts(f.ctx, code.ID); err != nil {
		t.Fatalf("IncrementAttempts failed: %v", err)
	}

	// MarkCodeConsumed
	if err := f.repo.MarkCodeConsumed(f.ctx, code.ID); err != nil {
		t.Fatalf("MarkCodeConsumed failed: %v", err)
	}

	// Refresh token operations
	u := makeTestUser(t, f, "refauth")
	tokenHash := fmt.Sprintf("%x", sha256.Sum256([]byte("refresh_token_1")))
	err = f.repo.CreateRefreshToken(f.ctx, u.ID, tokenHash, nil, time.Now().Add(24*time.Hour))
	if err != nil {
		t.Fatalf("CreateRefreshToken failed: %v", err)
	}

	rt, err := f.repo.FindRefreshTokenByHash(f.ctx, tokenHash)
	if err != nil || rt.UserID != u.ID {
		t.Fatalf("FindRefreshTokenByHash failed: %v", err)
	}

	// Rotate
	newTokenHash := fmt.Sprintf("%x", sha256.Sum256([]byte("refresh_token_2")))
	err = f.repo.RotateRefreshToken(f.ctx, rt.ID, u.ID, newTokenHash, nil, time.Now().Add(24*time.Hour))
	if err != nil {
		t.Fatalf("RotateRefreshToken failed: %v", err)
	}

	// RevokeAll
	if err := f.repo.RevokeAllUserRefreshTokens(f.ctx, u.ID); err != nil {
		t.Fatalf("RevokeAllUserRefreshTokens failed: %v", err)
	}

	// RevokeRefreshTokenByHash
	singleTokenHash := fmt.Sprintf("%x", sha256.Sum256([]byte("single_refresh_token")))
	err = f.repo.CreateRefreshToken(f.ctx, u.ID, singleTokenHash, nil, time.Now().Add(24*time.Hour))
	if err != nil {
		t.Fatalf("CreateRefreshToken failed: %v", err)
	}

	if err := f.repo.RevokeRefreshTokenByHash(f.ctx, singleTokenHash); err != nil {
		t.Fatalf("RevokeRefreshTokenByHash failed: %v", err)
	}

	revokedRT, err := f.repo.FindRefreshTokenByHash(f.ctx, singleTokenHash)
	if err != nil {
		t.Fatalf("FindRefreshTokenByHash failed: %v", err)
	}
	if revokedRT.RevokedAt == nil {
		t.Fatal("expected RevokedAt to be set after RevokeRefreshTokenByHash, got nil")
	}
}

func TestRepository_UserSoftDeleteRestoreAndPermanentPurge(t *testing.T) {
	f := setupDB(t)

	userA := makeTestUser(t, f, "purge_a")
	userB := makeTestUser(t, f, "purge_b")
	userC := makeTestUser(t, f, "purge_c")

	// Setup login code & refresh token for userA
	codeHash := fmt.Sprintf("%x", sha256.Sum256([]byte("purge_otp")))
	if err := f.repo.CreateLoginCode(f.ctx, userA.Email, codeHash, time.Now().Add(10*time.Minute)); err != nil {
		t.Fatalf("CreateLoginCode failed: %v", err)
	}
	rtHash := fmt.Sprintf("%x", sha256.Sum256([]byte("purge_rt")))
	if err := f.repo.CreateRefreshToken(f.ctx, userA.ID, rtHash, nil, time.Now().Add(24*time.Hour)); err != nil {
		t.Fatalf("CreateRefreshToken failed: %v", err)
	}

	// Setup avatar + post image asset + post by userA
	avatarKey := fmt.Sprintf("u/%s/avatar.png", userA.ID)
	avatarAsset, err := f.repo.CreateAsset(f.ctx, uuid.NewString(), userA.ID, "avatar", "media", avatarKey, "image/png", 1024)
	if err != nil {
		t.Fatalf("CreateAsset avatar failed: %v", err)
	}
	_, _ = f.repo.CompleteAsset(f.ctx, avatarAsset.ID)
	if _, err := f.repo.UpdateUserProfile(f.ctx, models.UpdateUserProfileParams{
		ID:            userA.ID,
		AvatarAssetID: &avatarAsset.ID,
	}); err != nil {
		t.Fatalf("UpdateUserProfile avatar failed: %v", err)
	}

	imgKey := fmt.Sprintf("u/%s/post_img.jpg", userA.ID)
	imgAsset, err := f.repo.CreateAsset(f.ctx, uuid.NewString(), userA.ID, "post_image", "media", imgKey, "image/jpeg", 2048)
	if err != nil {
		t.Fatalf("CreateAsset post_image failed: %v", err)
	}
	_, _ = f.repo.CompleteAsset(f.ctx, imgAsset.ID)

	postA, err := f.repo.CreatePost(f.ctx, userA.ID, "UserA post with image", []string{imgAsset.ID})
	if err != nil {
		t.Fatalf("CreatePost userA failed: %v", err)
	}

	// userB creates a post; userA likes, comments on, and shares userB's post
	postB, err := f.repo.CreatePost(f.ctx, userB.ID, "UserB surviving post", nil)
	if err != nil {
		t.Fatalf("CreatePost userB failed: %v", err)
	}
	if _, err := f.repo.LikePost(f.ctx, userA.ID, postB.ID); err != nil {
		t.Fatalf("LikePost failed: %v", err)
	}
	commentAB, err := f.repo.CreateComment(f.ctx, postB.ID, userA.ID, "UserA comment on postB")
	if err != nil {
		t.Fatalf("CreateComment userA on postB failed: %v", err)
	}
	if _, err := f.repo.CreateShare(f.ctx, userA.ID, postB.ID, nil); err != nil {
		t.Fatalf("CreateShare userA on postB failed: %v", err)
	}

	// userB also comments and likes userA's post
	commentBA, err := f.repo.CreateComment(f.ctx, postA.ID, userB.ID, "UserB comment on postA")
	if err != nil {
		t.Fatalf("CreateComment userB on postA failed: %v", err)
	}
	if _, err := f.repo.LikePost(f.ctx, userB.ID, postA.ID); err != nil {
		t.Fatalf("LikePost userB on postA failed: %v", err)
	}

	// Follows: userA -> userB, userC -> userA
	_, _ = f.repo.Follow(f.ctx, userA.ID, userB.ID)
	_, _ = f.repo.Follow(f.ctx, userC.ID, userA.ID)

	// 1. Soft delete userA
	if err := f.repo.SoftDeleteUser(f.ctx, userA.ID); err != nil {
		t.Fatalf("SoftDeleteUser failed: %v", err)
	}
	if err := f.repo.SoftDeleteUser(f.ctx, userA.ID); err != models.ErrNotFound {
		t.Fatalf("expected ErrNotFound on second SoftDeleteUser, got %v", err)
	}

	// Verify refresh token revoked
	rtAfterDel, _ := f.repo.FindRefreshTokenByHash(f.ctx, rtHash)
	if rtAfterDel.RevokedAt == nil {
		t.Fatalf("expected refresh token to be revoked on soft delete")
	}

	// Verify userA is hidden from active lookups & content queries, but reserved by email/username
	if _, err := f.repo.FindUserByID(f.ctx, userA.ID); err != models.ErrNotFound {
		t.Errorf("expected FindUserByID to return ErrNotFound for soft-deleted user, got %v", err)
	}
	if _, err := f.repo.GetUserByID(f.ctx, userA.ID); err != models.ErrNotFound {
		t.Errorf("expected GetUserByID to return ErrNotFound for soft-deleted user, got %v", err)
	}
	if _, err := f.repo.GetUserByUsername(f.ctx, userA.Username); err != models.ErrNotFound {
		t.Errorf("expected GetUserByUsername to return ErrNotFound for soft-deleted user, got %v", err)
	}
	if _, err := f.repo.GetPostByID(f.ctx, postA.ID, nil); err != models.ErrNotFound {
		t.Errorf("expected soft-deleted user's post to be hidden, got %v", err)
	}
	if _, err := f.repo.CreatePost(f.ctx, userA.ID, "Should fail while soft-deleted", nil); err == nil {
		t.Errorf("expected CreatePost by soft-deleted user to fail")
	}
	if followersB, err := f.repo.GetFollowers(f.ctx, userB.ID, userC.ID, 10, nil, ""); err != nil || len(followersB) != 0 {
		t.Errorf("expected GetFollowers to exclude soft-deleted userA, got %d (err=%v)", len(followersB), err)
	}
	if followingC, err := f.repo.GetFollowing(f.ctx, userC.ID, userC.ID, 10, nil, ""); err != nil || len(followingC) != 0 {
		t.Errorf("expected GetFollowing to exclude soft-deleted userA, got %d (err=%v)", len(followingC), err)
	}
	if feedC, err := f.repo.GetFeed(f.ctx, userC.ID, 10, nil, ""); err != nil || len(feedC) != 0 {
		t.Errorf("expected GetFeed to exclude soft-deleted userA's posts, got %d (err=%v)", len(feedC), err)
	}
	if postsA, err := f.repo.GetUserPosts(f.ctx, userA.ID, nil, 10, nil, ""); err != nil || len(postsA) != 0 {
		t.Errorf("expected GetUserPosts to exclude soft-deleted userA's posts, got %d (err=%v)", len(postsA), err)
	}
	if usersSearch, err := f.repo.SearchUsers(f.ctx, userA.Username, 10, 0); err != nil || len(usersSearch) != 0 {
		t.Errorf("expected SearchUsers to exclude soft-deleted userA, got %d (err=%v)", len(usersSearch), err)
	}
	if postsSearch, err := f.repo.SearchPosts(f.ctx, "UserA", nil, 10, 0); err != nil {
		t.Errorf("SearchPosts failed: %v", err)
	} else {
		for _, ps := range postsSearch {
			if ps.ID == postA.ID {
				t.Errorf("SearchPosts should exclude soft-deleted userA's post")
			}
		}
	}
	if commentsSearch, err := f.repo.SearchComments(f.ctx, "UserA", 10, 0); err != nil {
		t.Errorf("SearchComments failed: %v", err)
	} else {
		for _, cs := range commentsSearch {
			if cs.ID == commentAB.ID {
				t.Errorf("SearchComments should exclude soft-deleted userA's comment")
			}
		}
	}
	if usersByID, err := f.repo.GetUsersByIDs(f.ctx, []string{userA.ID, userB.ID}); err != nil || len(usersByID) != 1 || usersByID[0].ID != userB.ID {
		t.Errorf("expected GetUsersByIDs to return only active userB, got %+v (err=%v)", usersByID, err)
	}
	if postsByID, err := f.repo.GetPostsByIDs(f.ctx, []string{postA.ID, postB.ID}, nil); err != nil || len(postsByID) != 1 || postsByID[0].ID != postB.ID {
		t.Errorf("expected GetPostsByIDs to return only active postB, got %+v (err=%v)", postsByID, err)
	}
	if commentsByID, err := f.repo.GetCommentsByIDs(f.ctx, []string{commentAB.ID, commentBA.ID}); err != nil || len(commentsByID) != 1 || commentsByID[0].ID != commentBA.ID {
		t.Errorf("expected GetCommentsByIDs to return only active userB's comment, got %+v (err=%v)", commentsByID, err)
	}
	if indexedUsers, err := f.repo.ListUsersForIndex(f.ctx); err != nil {
		t.Errorf("ListUsersForIndex failed: %v", err)
	} else {
		for _, iu := range indexedUsers {
			if iu.ID == userA.ID {
				t.Errorf("ListUsersForIndex should not include soft-deleted userA")
			}
		}
	}
	if indexedPosts, err := f.repo.ListPostsForIndex(f.ctx); err != nil {
		t.Errorf("ListPostsForIndex failed: %v", err)
	} else {
		for _, ip := range indexedPosts {
			if ip.ID == postA.ID {
				t.Errorf("ListPostsForIndex should not include soft-deleted userA's post")
			}
		}
	}
	if indexedComments, err := f.repo.ListCommentsForIndex(f.ctx); err != nil {
		t.Errorf("ListCommentsForIndex failed: %v", err)
	} else {
		for _, ic := range indexedComments {
			if ic.ID == commentAB.ID {
				t.Errorf("ListCommentsForIndex should not include soft-deleted userA's comment")
			}
		}
	}
	commentsOnB, err := f.repo.GetCommentsByPostID(f.ctx, postB.ID, 10, nil, "")
	if err != nil || len(commentsOnB) != 0 {
		t.Errorf("expected soft-deleted user's comment on postB to be hidden, got %d (err=%v)", len(commentsOnB), err)
	}
	taken, _ := f.repo.IsUsernameTaken(f.ctx, userA.Username)
	if !taken {
		t.Errorf("expected username to remain reserved during soft-delete grace period")
	}
	foundByEmail, err := f.repo.FindUserByEmail(f.ctx, userA.Email)
	if err != nil || foundByEmail.DeletedAt == nil {
		t.Fatalf("expected FindUserByEmail to return soft-deleted user with DeletedAt set, got %+v err=%v", foundByEmail, err)
	}

	// 2. Restore userA
	restored, err := f.repo.RestoreUser(f.ctx, userA.ID)
	if err != nil || restored.DeletedAt != nil {
		t.Fatalf("RestoreUser failed: %+v, err=%v", restored, err)
	}
	if _, err := f.repo.GetPostByID(f.ctx, postA.ID, nil); err != nil {
		t.Errorf("expected userA's post to be visible again after restore: %v", err)
	}
	if usersByID, err := f.repo.GetUsersByIDs(f.ctx, []string{userA.ID}); err != nil || len(usersByID) != 1 {
		t.Errorf("expected GetUsersByIDs to return restored userA, got %+v (err=%v)", usersByID, err)
	}
	if postsByID, err := f.repo.GetPostsByIDs(f.ctx, []string{postA.ID}, nil); err != nil || len(postsByID) != 1 {
		t.Errorf("expected GetPostsByIDs to return restored postA, got %+v (err=%v)", postsByID, err)
	}
	if commentsByID, err := f.repo.GetCommentsByIDs(f.ctx, []string{commentAB.ID}); err != nil || len(commentsByID) != 1 {
		t.Errorf("expected GetCommentsByIDs to return restored commentAB, got %+v (err=%v)", commentsByID, err)
	}
	if usersSearch, err := f.repo.SearchUsers(f.ctx, userA.Username, 10, 0); err != nil || len(usersSearch) != 1 {
		t.Errorf("expected SearchUsers to return restored userA, got %+v (err=%v)", usersSearch, err)
	}
	if followersB, err := f.repo.GetFollowers(f.ctx, userB.ID, userC.ID, 10, nil, ""); err != nil || len(followersB) != 1 {
		t.Errorf("expected GetFollowers to include restored userA, got %d (err=%v)", len(followersB), err)
	}
	commentsOnB, err = f.repo.GetCommentsByPostID(f.ctx, postB.ID, 10, nil, "")
	if err != nil || len(commentsOnB) != 1 || commentsOnB[0].ID != commentAB.ID {
		t.Errorf("expected userA's comment on postB to be visible again after restore, got %+v err=%v", commentsOnB, err)
	}

	// 3. Soft delete again and verify PurgeDeletedUsers respects 24h cutoff
	if err := f.repo.SoftDeleteUser(f.ctx, userA.ID); err != nil {
		t.Fatalf("second SoftDeleteUser failed: %v", err)
	}
	resTooEarly, err := f.repo.PurgeDeletedUsers(f.ctx, time.Now().Add(-24*time.Hour), 100)
	if err != nil || len(resTooEarly.DeletedUserIDs) != 0 {
		t.Fatalf("expected 0 users purged before 24h elapsed, got %+v err=%v", resTooEarly, err)
	}

	// Move userA's deleted_at back 25 hours to simulate 1 day elapsed
	if _, err := f.superPool.Exec(f.ctx, `UPDATE public.users SET deleted_at = now() - interval '25 hours' WHERE id = $1`, userA.ID); err != nil {
		t.Fatalf("failed updating deleted_at: %v", err)
	}

	purgeRes, err := f.repo.PurgeDeletedUsers(f.ctx, time.Now().Add(-24*time.Hour), 100)
	if err != nil {
		t.Fatalf("PurgeDeletedUsers failed: %v", err)
	}
	if len(purgeRes.DeletedUserIDs) != 1 || purgeRes.DeletedUserIDs[0] != userA.ID {
		t.Fatalf("expected DeletedUserIDs=[%s], got %v", userA.ID, purgeRes.DeletedUserIDs)
	}
	if len(purgeRes.DeletedPostIDs) != 1 || purgeRes.DeletedPostIDs[0] != postA.ID {
		t.Errorf("expected DeletedPostIDs=[%s], got %v", postA.ID, purgeRes.DeletedPostIDs)
	}
	if len(purgeRes.DeletedCommentIDs) != 2 {
		t.Errorf("expected 2 DeletedCommentIDs (including %s and %s), got %v", commentAB.ID, commentBA.ID, purgeRes.DeletedCommentIDs)
	}
	if len(purgeRes.AssetsToDelete) != 2 {
		t.Errorf("expected 2 AssetsToDelete, got %v", purgeRes.AssetsToDelete)
	}

	// Verify userA and all owned records are permanently deleted
	var count int
	_ = f.appPool.QueryRow(f.ctx, `SELECT count(*) FROM public.users WHERE id = $1`, userA.ID).Scan(&count)
	if count != 0 {
		t.Errorf("expected userA row deleted, got %d", count)
	}
	_ = f.appPool.QueryRow(f.ctx, `SELECT count(*) FROM public.posts WHERE author_id = $1`, userA.ID).Scan(&count)
	if count != 0 {
		t.Errorf("expected userA posts deleted, got %d", count)
	}
	_ = f.appPool.QueryRow(f.ctx, `SELECT count(*) FROM public.comments WHERE author_id = $1`, userA.ID).Scan(&count)
	if count != 0 {
		t.Errorf("expected userA comments deleted, got %d", count)
	}
	_ = f.appPool.QueryRow(f.ctx, `SELECT count(*) FROM public.shares WHERE user_id = $1`, userA.ID).Scan(&count)
	if count != 0 {
		t.Errorf("expected userA shares deleted, got %d", count)
	}
	_ = f.appPool.QueryRow(f.ctx, `SELECT count(*) FROM public.follows WHERE follower_id = $1 OR followee_id = $1`, userA.ID).Scan(&count)
	if count != 0 {
		t.Errorf("expected userA follows deleted, got %d", count)
	}
	_ = f.appPool.QueryRow(f.ctx, `SELECT count(*) FROM public.assets WHERE owner_id = $1`, userA.ID).Scan(&count)
	if count != 0 {
		t.Errorf("expected userA assets deleted, got %d", count)
	}
	_ = f.appPool.QueryRow(f.ctx, `SELECT count(*) FROM public.login_codes WHERE email = $1`, userA.Email).Scan(&count)
	if count != 0 {
		t.Errorf("expected userA login_codes deleted, got %d", count)
	}

	// CRITICAL REQUIREMENT CHECK:
	// Likes FROM userA on other posts MUST be preserved, AND postB.like_count MUST remain 1,
	// while postB.comment_count and postB.share_count decremented to 0.
	var likesFromAOnB int
	_ = f.appPool.QueryRow(f.ctx, `SELECT count(*) FROM public.likes WHERE user_id = $1 AND post_id = $2`, userA.ID, postB.ID).Scan(&likesFromAOnB)
	if likesFromAOnB != 1 {
		t.Fatalf("expected userA's like on postB to be PRESERVED, got count=%d", likesFromAOnB)
	}

	var likeCountB, commentCountB, shareCountB int
	err = f.appPool.QueryRow(f.ctx, `SELECT like_count, comment_count, share_count FROM public.posts WHERE id = $1`, postB.ID).Scan(&likeCountB, &commentCountB, &shareCountB)
	if err != nil {
		t.Fatalf("failed querying postB counters: %v", err)
	}
	if likeCountB != 1 || commentCountB != 0 || shareCountB != 0 {
		t.Fatalf("unexpected postB counters after purge: like=%d (want 1), comment=%d (want 0), share=%d (want 0)", likeCountB, commentCountB, shareCountB)
	}

	// Follow counters on userB and userC must be decremented back to 0
	var bFollowers, cFollowing int
	_ = f.appPool.QueryRow(f.ctx, `SELECT follower_count FROM public.users WHERE id = $1`, userB.ID).Scan(&bFollowers)
	_ = f.appPool.QueryRow(f.ctx, `SELECT following_count FROM public.users WHERE id = $1`, userC.ID).Scan(&cFollowing)
	if bFollowers != 0 || cFollowing != 0 {
		t.Errorf("expected userB follower_count=0 and userC following_count=0, got %d and %d", bFollowers, cFollowing)
	}
}

func TestIntegration_BlocksFeedbackHistoryEnumAndReposts(t *testing.T) {
	f := setupDB(t)

	userA := makeTestUser(t, f, "blka")
	userB := makeTestUser(t, f, "blkb")
	userC := makeTestUser(t, f, "blkc")

	// 1. BlockUser (self-block rejected, idempotent insert, pagination, unblock)
	if _, err := f.repo.BlockUser(f.ctx, userA.ID, userA.ID); err == nil {
		t.Fatalf("expected self-block to fail")
	}
	// Verify DB check constraint directly as well
	if _, err := f.appPool.Exec(f.ctx, `INSERT INTO public.blocks (blocker_id, blocked_id) VALUES ($1, $1)`, userA.ID); err == nil {
		t.Fatalf("expected no_self_block DB constraint to reject self-block")
	}

	inserted, err := f.repo.BlockUser(f.ctx, userA.ID, userB.ID)
	if err != nil || !inserted {
		t.Fatalf("BlockUser(A->B) failed: inserted=%v err=%v", inserted, err)
	}
	inserted2, err := f.repo.BlockUser(f.ctx, userA.ID, userB.ID)
	if err != nil || inserted2 {
		t.Fatalf("duplicate BlockUser(A->B) expected inserted=false, got %v err=%v", inserted2, err)
	}
	time.Sleep(15 * time.Millisecond)
	if _, err := f.repo.BlockUser(f.ctx, userA.ID, userC.ID); err != nil {
		t.Fatalf("BlockUser(A->C) failed: %v", err)
	}

	page1, err := f.repo.GetBlockedUsers(f.ctx, userA.ID, 1, nil, "")
	if err != nil || len(page1) != 1 || page1[0].ID != userC.ID {
		t.Fatalf("expected page1=[C], got %+v err=%v", page1, err)
	}
	page2, err := f.repo.GetBlockedUsers(f.ctx, userA.ID, 10, page1[0].EdgeCreatedAt, page1[0].ID)
	if err != nil || len(page2) != 1 || page2[0].ID != userB.ID {
		t.Fatalf("expected page2=[B], got %+v err=%v", page2, err)
	}

	unblocked, err := f.repo.UnblockUser(f.ctx, userA.ID, userB.ID)
	if err != nil || !unblocked {
		t.Fatalf("UnblockUser(A->B) failed: unblocked=%v err=%v", unblocked, err)
	}

	// 2. Feedback (authenticated + anonymous + DB check constraint)
	fbAnon, err := f.repo.CreateFeedback(f.ctx, nil, "bug", "Anon feedback")
	if err != nil || fbAnon.UserID != nil {
		t.Fatalf("CreateFeedback anon failed: %+v err=%v", fbAnon, err)
	}
	fbAuthed, err := f.repo.CreateFeedback(f.ctx, &userA.ID, "feature", "Dark mode")
	if err != nil || fbAuthed.UserID == nil || *fbAuthed.UserID != userA.ID {
		t.Fatalf("CreateFeedback authed failed: %+v err=%v", fbAuthed, err)
	}

	// 3. History enum enforcement + Add/Get/DeleteByActionEntity/Clear
	if _, err := f.appPool.Exec(f.ctx, `INSERT INTO public.user_history (user_id, action) VALUES ($1::uuid, 'follow'::public.history_action)`, userA.ID); err == nil {
		t.Fatalf("expected DB enum public.history_action to reject 'follow'")
	}
	if _, err := f.repo.AddHistory(f.ctx, userA.ID, models.HistoryAction("follow"), nil, nil, nil); err == nil {
		t.Fatalf("expected AddHistory to reject invalid enum value")
	}

	postB, err := f.repo.CreatePost(f.ctx, userB.ID, "Original post by B", nil)
	if err != nil {
		t.Fatalf("CreatePost failed: %v", err)
	}
	postType := "post"
	if _, err := f.repo.AddHistory(f.ctx, userA.ID, models.HistoryActionLike, &postType, &postB.ID, map[string]any{"postId": postB.ID}); err != nil {
		t.Fatalf("AddHistory(like) failed: %v", err)
	}
	time.Sleep(15 * time.Millisecond)

	// 4. Reposts (creates a new post with reposted_from_post_id, updates share_count via trigger, supports keyset & soft delete)
	repost, err := f.repo.CreateRepost(f.ctx, userA.ID, postB.ID, "Quote repost", nil)
	if err != nil {
		t.Fatalf("CreateRepost failed: %v", err)
	}
	if repost.RepostedFromPostID == nil || *repost.RepostedFromPostID != postB.ID {
		t.Fatalf("expected reposted_from_post_id=%s, got %v", postB.ID, repost.RepostedFromPostID)
	}
	if repost.RepostedFromPost == nil || repost.RepostedFromPost.ID != postB.ID {
		t.Fatalf("expected hydrated RepostedFromPost=%s, got %+v", postB.ID, repost.RepostedFromPost)
	}
	var shareCount int
	_ = f.appPool.QueryRow(f.ctx, `SELECT share_count FROM public.posts WHERE id = $1`, postB.ID).Scan(&shareCount)
	if shareCount != 1 {
		t.Fatalf("expected share_count=1 after CreateRepost, got %d", shareCount)
	}

	if _, err := f.repo.AddHistory(f.ctx, userA.ID, models.HistoryActionRepost, &postType, &repost.ID, map[string]any{"repostedFromPostId": postB.ID}); err != nil {
		t.Fatalf("AddHistory(repost) failed: %v", err)
	}

	// Pagination on GetUserHistory
	hPage1, err := f.repo.GetUserHistory(f.ctx, userA.ID, 1, nil, "")
	if err != nil || len(hPage1) != 1 || hPage1[0].Action != models.HistoryActionRepost {
		t.Fatalf("expected hPage1=[repost], got %+v err=%v", hPage1, err)
	}
	hPage2, err := f.repo.GetUserHistory(f.ctx, userA.ID, 10, &hPage1[0].CreatedAt, hPage1[0].ID)
	if err != nil || len(hPage2) != 1 || hPage2[0].Action != models.HistoryActionLike {
		t.Fatalf("expected hPage2=[like], got %+v err=%v", hPage2, err)
	}

	// SoftDeleteRepostsByUserAndOriginalPost decrements share_count
	deletedIDs, err := f.repo.SoftDeleteRepostsByUserAndOriginalPost(f.ctx, userA.ID, postB.ID)
	if err != nil || len(deletedIDs) != 1 || deletedIDs[0] != repost.ID {
		t.Fatalf("SoftDeleteRepostsByUserAndOriginalPost failed: ids=%v err=%v", deletedIDs, err)
	}
	_ = f.appPool.QueryRow(f.ctx, `SELECT share_count FROM public.posts WHERE id = $1`, postB.ID).Scan(&shareCount)
	if shareCount != 0 {
		t.Fatalf("expected share_count=0 after soft-deleting repost, got %d", shareCount)
	}

	// DeleteHistoryByActionEntity deletes only matching action/entity
	removed, err := f.repo.DeleteHistoryByActionEntity(f.ctx, userA.ID, models.HistoryActionRepost, "post", repost.ID)
	if err != nil || removed != 1 {
		t.Fatalf("expected DeleteHistoryByActionEntity to remove 1 row, got %d err=%v", removed, err)
	}
	cleared, err := f.repo.ClearUserHistory(f.ctx, userA.ID)
	if err != nil || cleared != 1 {
		t.Fatalf("expected ClearUserHistory to remove remaining 1 row, got %d err=%v", cleared, err)
	}
}
