//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/views"
)

// TestAccountDeleteRestoreAndPermanentPurge covers the full user deletion & restoration lifecycle:
// 1. User A creates avatar/post assets, posts, comments on User B's post, likes User B's post, shares User B's post, and follows User B.
// 2. User A calls DELETE /me -> soft-deleted (204), refresh_token cookie cleared, refresh token revoked.
// 3. While soft-deleted: GET /me, GET /users/{username}, GET /posts/{id}, GET /posts/{id}/comments, GET /search hide User A and their content.
// 4. POST /auth/verify for soft-deleted User A fails with 403 Forbidden.
// 5. POST /auth/restore with OTP restores User A (200) and issues fresh tokens; profile, posts, and comments reappear.
// 6. User A calls DELETE /me again -> daily cleanup job runs before 24h (User A kept), then after 24h:
//   - User A, their posts, comments, shares, follows, assets, storage objects, login_codes, and refresh_tokens are permanently deleted.
//   - User A's LIKE on User B's post and User B's post like_count ARE PRESERVED.
//   - POST /auth/restore after permanent deletion returns 404 Not Found.
func TestAccountDeleteRestoreAndPermanentPurge(t *testing.T) {
	env := newE2EEnv(t)
	ctx := context.Background()

	userA := env.registerUser(t, "dela")
	userB := env.registerUser(t, "delb")

	// User A uploads and completes a post image asset
	resp := env.doJSON(t, userA.Client, http.MethodPost, "/assets", userA.AccessToken, map[string]any{
		"kind":      "post_image",
		"mimeType":  "image/png",
		"sizeBytes": 4,
	})
	requireStatus(t, resp, http.StatusCreated, "POST /assets for User A")
	createAssetRes := decodeJSON[views.CreateAssetResponse](t, resp)

	// Upload 4 bytes matching sizeBytes=4
	resp = env.doRawPut(t, createAssetRes.PresignedPutURL, []byte("abcd"))
	requireStatus(t, resp, http.StatusOK, "PUT signed upload URL")
	_ = readBodyString(t, resp)

	resp = env.doJSON(t, userA.Client, http.MethodPost, "/assets/"+createAssetRes.AssetID+"/complete", userA.AccessToken, map[string]any{})
	requireStatus(t, resp, http.StatusOK, "POST /assets/{id}/complete")
	_ = readBodyString(t, resp)

	// User A creates a post with that image
	resp = env.doJSON(t, userA.Client, http.MethodPost, "/posts", userA.AccessToken, map[string]any{
		"body":     "User A temporary post e2e_purge_kw",
		"assetIds": []string{createAssetRes.AssetID},
	})
	requireStatus(t, resp, http.StatusCreated, "POST /posts User A")
	postA := decodeJSON[views.PostResponse](t, resp)

	// User B creates a surviving post
	resp = env.doJSON(t, userB.Client, http.MethodPost, "/posts", userB.AccessToken, map[string]any{
		"body": "User B surviving post",
	})
	requireStatus(t, resp, http.StatusCreated, "POST /posts User B")
	postB := decodeJSON[views.PostResponse](t, resp)

	// User A likes, comments on, and shares User B's post, and follows User B
	resp = env.doJSON(t, userA.Client, http.MethodPut, "/posts/"+postB.ID+"/like", userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "PUT like User B post")
	_ = readBodyString(t, resp)

	resp = env.doJSON(t, userA.Client, http.MethodPost, "/posts/"+postB.ID+"/comments", userA.AccessToken, map[string]string{
		"body": "User A comment on User B post",
	})
	requireStatus(t, resp, http.StatusCreated, "POST comment on User B post")
	_ = readBodyString(t, resp)

	resp = env.doJSON(t, userA.Client, http.MethodPost, "/posts/"+postB.ID+"/share", userA.AccessToken, map[string]string{
		"quote": "Sharing B",
	})
	requireStatus(t, resp, http.StatusCreated, "POST share User B post")
	_ = readBodyString(t, resp)

	resp = env.doJSON(t, userA.Client, http.MethodPut, "/users/"+userB.UserID+"/follow", userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "PUT follow User B")
	_ = readBodyString(t, resp)

	// 1. User A soft-deletes account via DELETE /me
	resp = env.doJSON(t, userA.Client, http.MethodDelete, "/me", userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusNoContent, "DELETE /me")
	_ = readBodyString(t, resp)

	// 2. While soft-deleted: profile, /me, refresh, postA, comment on postB, and search hide User A
	resp = env.doJSON(t, userA.Client, http.MethodGet, "/me", userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusNotFound, "GET /me while soft-deleted")
	_ = readBodyString(t, resp)

	resp = env.doJSON(t, userB.Client, http.MethodGet, "/users/"+userA.Username, "", nil)
	requireStatus(t, resp, http.StatusNotFound, "GET /users/{username} while soft-deleted")
	_ = readBodyString(t, resp)

	resp = env.doJSON(t, userB.Client, http.MethodGet, "/posts/"+postA.ID, "", nil)
	requireStatus(t, resp, http.StatusNotFound, "GET /posts/{id} of soft-deleted user")
	_ = readBodyString(t, resp)

	resp = env.doJSON(t, userB.Client, http.MethodGet, "/posts/"+postB.ID+"/comments", "", nil)
	requireStatus(t, resp, http.StatusOK, "GET comments on postB while User A soft-deleted")
	commentsWhileDeleted := decodeJSON[views.CommentListResponse](t, resp)
	if len(commentsWhileDeleted.Data) != 0 {
		t.Fatalf("expected 0 visible comments from soft-deleted User A, got %d", len(commentsWhileDeleted.Data))
	}

	// Search and followers list must also hide soft-deleted User A and their posts/comments
	resp = env.doJSON(t, userB.Client, http.MethodGet, "/search?type=users&q="+userA.Username, "", nil)
	requireStatus(t, resp, http.StatusOK, "GET /search users while User A soft-deleted")
	searchUsersDeleted := decodeJSON[views.SearchResponse](t, resp)
	if items, ok := searchUsersDeleted.Data.([]any); !ok || len(items) != 0 {
		t.Fatalf("expected 0 search users while User A soft-deleted, got %+v", searchUsersDeleted.Data)
	}

	resp = env.doJSON(t, userB.Client, http.MethodGet, "/search?type=posts&q=e2e_purge_kw", "", nil)
	requireStatus(t, resp, http.StatusOK, "GET /search posts while User A soft-deleted")
	searchPostsDeleted := decodeJSON[views.SearchResponse](t, resp)
	if items, ok := searchPostsDeleted.Data.([]any); !ok || len(items) != 0 {
		t.Fatalf("expected 0 search posts while User A soft-deleted, got %+v", searchPostsDeleted.Data)
	}

	resp = env.doJSON(t, userB.Client, http.MethodGet, "/users/"+userB.UserID+"/followers", "", nil)
	requireStatus(t, resp, http.StatusOK, "GET followers of User B while User A soft-deleted")
	followersWhileDeleted := decodeJSON[views.UserListResponse](t, resp)
	if len(followersWhileDeleted.Data) != 0 {
		t.Fatalf("expected 0 visible followers while User A soft-deleted, got %d", len(followersWhileDeleted.Data))
	}

	resp = env.doJSON(t, userA.Client, http.MethodPost, "/auth/refresh", "", map[string]string{
		"refreshToken": userA.RefreshToken,
	})
	requireStatus(t, resp, http.StatusUnauthorized, "POST /auth/refresh after soft delete")
	_ = readBodyString(t, resp)

	// 3. Clear OTP cooldown in DB for deterministic E2E OTP testing, request code, verify -> 403
	if _, err := env.pool.Exec(ctx, `DELETE FROM public.login_codes WHERE email = $1`, userA.Email); err != nil {
		t.Fatalf("failed clearing login_codes: %v", err)
	}
	resp = env.doJSON(t, userA.Client, http.MethodPost, "/auth/request-code", "", map[string]string{"email": userA.Email})
	requireStatus(t, resp, http.StatusAccepted, "request-code for soft-deleted User A")
	_ = readBodyString(t, resp)

	otp1 := env.mailer.latestOTP(t, userA.Email)
	resp = env.doJSON(t, userA.Client, http.MethodPost, "/auth/verify", "", map[string]string{
		"email": userA.Email,
		"code":  otp1,
	})
	requireStatus(t, resp, http.StatusForbidden, "POST /auth/verify while soft-deleted")
	_ = readBodyString(t, resp)

	// 4. Request new OTP and call POST /auth/restore -> 200 OK
	if _, err := env.pool.Exec(ctx, `DELETE FROM public.login_codes WHERE email = $1`, userA.Email); err != nil {
		t.Fatalf("failed clearing login_codes: %v", err)
	}
	resp = env.doJSON(t, userA.Client, http.MethodPost, "/auth/request-code", "", map[string]string{"email": userA.Email})
	requireStatus(t, resp, http.StatusAccepted, "request-code for restore")
	_ = readBodyString(t, resp)

	otp2 := env.mailer.latestOTP(t, userA.Email)
	resp = env.doJSON(t, userA.Client, http.MethodPost, "/auth/restore", "", map[string]string{
		"email": userA.Email,
		"code":  otp2,
	})
	requireStatus(t, resp, http.StatusOK, "POST /auth/restore")
	restoreRes := decodeJSON[views.VerifyCodeResponse](t, resp)
	if restoreRes.Action != "login" || restoreRes.AccessToken == "" || restoreRes.RefreshToken == "" {
		t.Fatalf("expected login tokens on restore, got %+v", restoreRes)
	}
	userA.AccessToken = restoreRes.AccessToken
	userA.RefreshToken = restoreRes.RefreshToken

	// Profile, posts, and comments are visible again
	resp = env.doJSON(t, userA.Client, http.MethodGet, "/me", userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "GET /me after restore")
	_ = readBodyString(t, resp)

	resp = env.doJSON(t, userB.Client, http.MethodGet, "/posts/"+postA.ID, "", nil)
	requireStatus(t, resp, http.StatusOK, "GET postA after restore")
	_ = readBodyString(t, resp)

	resp = env.doJSON(t, userB.Client, http.MethodGet, "/posts/"+postB.ID+"/comments", "", nil)
	requireStatus(t, resp, http.StatusOK, "GET comments on postB after restore")
	commentsRestored := decodeJSON[views.CommentListResponse](t, resp)
	if len(commentsRestored.Data) != 1 {
		t.Fatalf("expected 1 comment after restore, got %d", len(commentsRestored.Data))
	}

	resp = env.doJSON(t, userB.Client, http.MethodGet, "/search?type=posts&q=e2e_purge_kw", "", nil)
	requireStatus(t, resp, http.StatusOK, "GET /search posts after restore")
	searchPostsRestored := decodeJSON[views.SearchResponse](t, resp)
	if items, ok := searchPostsRestored.Data.([]any); !ok || len(items) != 1 {
		t.Fatalf("expected 1 search post after restore, got %+v", searchPostsRestored.Data)
	}

	resp = env.doJSON(t, userB.Client, http.MethodGet, "/users/"+userB.UserID+"/followers", "", nil)
	requireStatus(t, resp, http.StatusOK, "GET followers of User B after restore")
	followersRestored := decodeJSON[views.UserListResponse](t, resp)
	if len(followersRestored.Data) != 1 {
		t.Fatalf("expected 1 visible follower after restore, got %d", len(followersRestored.Data))
	}

	// 5. Soft-delete User A again -> before 24h cleanup does nothing -> after 24h permanent purge runs
	resp = env.doJSON(t, userA.Client, http.MethodDelete, "/me", userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusNoContent, "second DELETE /me")
	_ = readBodyString(t, resp)

	purgedEarly, err := env.userService.CleanupDeletedUsers(ctx, 24*time.Hour)
	if err != nil {
		t.Fatalf("CleanupDeletedUsers (early) failed: %v", err)
	}
	if purgedEarly != 0 {
		t.Fatalf("expected 0 users purged before 24h, got %d", purgedEarly)
	}

	// Simulate 25 hours having elapsed since soft delete
	if _, err := env.pool.Exec(ctx, `UPDATE public.users SET deleted_at = now() - interval '25 hours' WHERE id = $1`, userA.UserID); err != nil {
		t.Fatalf("failed backdating deleted_at: %v", err)
	}

	purgedCount, err := env.userService.CleanupDeletedUsers(ctx, 24*time.Hour)
	if err != nil {
		t.Fatalf("CleanupDeletedUsers failed: %v", err)
	}
	if purgedCount != 1 {
		t.Fatalf("expected 1 user permanently purged, got %d", purgedCount)
	}

	// Verify storage object was deleted from stub storage
	env.storageServer.mu.Lock()
	remainingObjects := len(env.storageServer.objects)
	env.storageServer.mu.Unlock()
	if remainingObjects != 0 {
		t.Errorf("expected 0 remaining storage objects for purged user, got %d", remainingObjects)
	}

	// Verify User B's surviving post STILL has likeCount=1, while commentCount=0 and shareCount=0
	resp = env.doJSON(t, userB.Client, http.MethodGet, "/posts/"+postB.ID, userB.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "GET postB after permanent purge")
	postBAfter := decodeJSON[views.PostResponse](t, resp)
	if postBAfter.LikeCount != 1 || postBAfter.CommentCount != 0 || postBAfter.ShareCount != 0 {
		t.Fatalf("expected postB counters like=1, comment=0, share=0 after purge; got like=%d, comment=%d, share=%d",
			postBAfter.LikeCount, postBAfter.CommentCount, postBAfter.ShareCount)
	}

	// Verify User B's followerCount returned to 0
	resp = env.doJSON(t, userB.Client, http.MethodGet, "/users/"+userB.Username, "", nil)
	requireStatus(t, resp, http.StatusOK, "GET User B after permanent purge")
	userBProfile := decodeJSON[views.PublicUserResponse](t, resp)
	if userBProfile.FollowerCount != 0 {
		t.Errorf("expected User B followerCount=0 after purge, got %d", userBProfile.FollowerCount)
	}

	// Verify POST /auth/restore after permanent deletion returns 404 Not Found
	if _, err := env.pool.Exec(ctx, `DELETE FROM public.login_codes WHERE email = $1`, userA.Email); err != nil {
		t.Fatalf("failed clearing login_codes: %v", err)
	}
	resp = env.doJSON(t, userA.Client, http.MethodPost, "/auth/request-code", "", map[string]string{"email": userA.Email})
	requireStatus(t, resp, http.StatusAccepted, "request-code after permanent purge")
	_ = readBodyString(t, resp)

	otp3 := env.mailer.latestOTP(t, userA.Email)
	resp = env.doJSON(t, userA.Client, http.MethodPost, "/auth/restore", "", map[string]string{
		"email": userA.Email,
		"code":  otp3,
	})
	requireStatus(t, resp, http.StatusNotFound, "POST /auth/restore after permanent purge")
	_ = readBodyString(t, resp)

	_ = fmt.Sprintf("verified %s", postB.ID)
}
