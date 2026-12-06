//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/views"
)

// TestUserModerationFeedbackHistoryAndReposts covers the full end-to-end flow for:
//  1. User blocking, paginated blocked users list, and unblocking.
//  2. Anonymous and authenticated feedback submission.
//  3. Reposts (both dedicated POST /posts/{id}/repost and POST /posts with repostedFromPostId).
//  4. Activity history tracking (like, comment, repost), automatic history removal when actions
//     are undone/deleted, and ensuring DELETE /me/history does NOT delete likes, comments, or reposts.
func TestUserModerationFeedbackHistoryAndReposts(t *testing.T) {
	env := newE2EEnv(t)
	userA := env.registerUser(t, "e2emoda")
	userB := env.registerUser(t, "e2emodb")

	// 1. User A blocks User B -> appears in GET /me/blocks -> unblocks -> removed from GET /me/blocks
	resp := env.doJSON(t, userA.Client, http.MethodPut, "/users/"+userA.UserID+"/block", userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusUnprocessableEntity, "self-block rejected")
	resp.Body.Close()

	resp = env.doJSON(t, userA.Client, http.MethodPut, "/users/"+userB.UserID+"/block", userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "PUT /users/{id}/block")
	blockState := decodeJSON[views.BlockStateResponse](t, resp)
	if !blockState.Blocked {
		t.Fatalf("expected blocked=true")
	}

	resp = env.doJSON(t, userA.Client, http.MethodGet, "/me/blocks", userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "GET /me/blocks")
	blocksList := decodeJSON[views.BlockedUsersListResponse](t, resp)
	if len(blocksList.Data) != 1 || blocksList.Data[0].ID != userB.UserID {
		t.Fatalf("expected User B in /me/blocks, got %+v", blocksList.Data)
	}

	resp = env.doJSON(t, userA.Client, http.MethodDelete, "/users/"+userB.UserID+"/block", userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "DELETE /users/{id}/block")
	unblockState := decodeJSON[views.BlockStateResponse](t, resp)
	if unblockState.Blocked {
		t.Fatalf("expected blocked=false after unblock")
	}

	resp = env.doJSON(t, userA.Client, http.MethodGet, "/me/blocks", userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "GET /me/blocks after unblock")
	blocksListAfter := decodeJSON[views.BlockedUsersListResponse](t, resp)
	if len(blocksListAfter.Data) != 0 {
		t.Fatalf("expected empty /me/blocks after unblock, got %+v", blocksListAfter.Data)
	}

	// 2. Feedback: guest and authenticated
	resp = env.doJSON(t, userA.Client, http.MethodPost, "/feedback", "", map[string]string{
		"category": "suggestion",
		"message":  "Anonymous e2e feedback",
	})
	requireStatus(t, resp, http.StatusCreated, "guest POST /feedback")
	guestFB := decodeJSON[views.FeedbackResponse](t, resp)
	if guestFB.UserID != nil {
		t.Fatalf("expected nil userId for guest feedback, got %v", *guestFB.UserID)
	}

	resp = env.doJSON(t, userA.Client, http.MethodPost, "/feedback", userA.AccessToken, map[string]string{
		"category": "bug",
		"message":  "Authenticated e2e feedback",
	})
	requireStatus(t, resp, http.StatusCreated, "authed POST /feedback")
	authFB := decodeJSON[views.FeedbackResponse](t, resp)
	if authFB.UserID == nil || *authFB.UserID != userA.UserID {
		t.Fatalf("expected userId=%s for authed feedback, got %v", userA.UserID, authFB.UserID)
	}

	// 3. User B creates a post; User A likes, comments, and reposts it
	resp = env.doJSON(t, userB.Client, http.MethodPost, "/posts", userB.AccessToken, map[string]string{
		"body": fmt.Sprintf("Original E2E post %s", newUniqueSuffix(t)),
	})
	requireStatus(t, resp, http.StatusCreated, "User B POST /posts")
	origPost := decodeJSON[views.PostResponse](t, resp)

	resp = env.doJSON(t, userA.Client, http.MethodPut, "/posts/"+origPost.ID+"/like", userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "User A PUT /posts/{id}/like")
	resp.Body.Close()

	resp = env.doJSON(t, userA.Client, http.MethodPost, "/posts/"+origPost.ID+"/comments", userA.AccessToken, map[string]string{
		"body": "E2E comment on post",
	})
	requireStatus(t, resp, http.StatusCreated, "User A POST /posts/{id}/comments")
	cmt := decodeJSON[views.CommentResponse](t, resp)

	resp = env.doJSON(t, userA.Client, http.MethodPost, "/posts/"+origPost.ID+"/repost", userA.AccessToken, map[string]string{})
	requireStatus(t, resp, http.StatusCreated, "User A POST /posts/{id}/repost")
	repost1 := decodeJSON[views.PostResponse](t, resp)
	if repost1.RepostedFromPostID == nil || *repost1.RepostedFromPostID != origPost.ID {
		t.Fatalf("expected repostedFromPostId=%s, got %v", origPost.ID, repost1.RepostedFromPostID)
	}
	if repost1.RepostedFromPost == nil || repost1.RepostedFromPost.ID != origPost.ID {
		t.Fatalf("expected hydrated repostedFromPost, got %+v", repost1.RepostedFromPost)
	}

	// Verify GET /me/history contains all 3 actions
	resp = env.doJSON(t, userA.Client, http.MethodGet, "/me/history", userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "GET /me/history (3 entries)")
	hist := decodeJSON[views.HistoryListResponse](t, resp)
	if len(hist.Data) != 3 {
		t.Fatalf("expected 3 history entries, got %d: %+v", len(hist.Data), hist.Data)
	}

	// Undo all 3 actions and verify each disappears from history
	resp = env.doJSON(t, userA.Client, http.MethodDelete, "/posts/"+origPost.ID+"/like", userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "DELETE /posts/{id}/like")
	resp.Body.Close()

	resp = env.doJSON(t, userA.Client, http.MethodDelete, "/comments/"+cmt.ID, userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusNoContent, "DELETE /comments/{id}")
	resp.Body.Close()

	resp = env.doJSON(t, userA.Client, http.MethodDelete, "/posts/"+repost1.ID, userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusNoContent, "DELETE /posts/{repostId}")
	resp.Body.Close()

	resp = env.doJSON(t, userA.Client, http.MethodGet, "/me/history", userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "GET /me/history after undoing actions")
	histAfterUndo := decodeJSON[views.HistoryListResponse](t, resp)
	if len(histAfterUndo.Data) != 0 {
		t.Fatalf("expected empty history after undoing all actions, got %+v", histAfterUndo.Data)
	}

	// 4. Re-apply like, comment, and quote repost, then clear history -> actions MUST remain intact!
	resp = env.doJSON(t, userA.Client, http.MethodPut, "/posts/"+origPost.ID+"/like", userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "re-like")
	resp.Body.Close()

	resp = env.doJSON(t, userA.Client, http.MethodPost, "/posts/"+origPost.ID+"/comments", userA.AccessToken, map[string]string{
		"body": "Persistent E2E comment",
	})
	requireStatus(t, resp, http.StatusCreated, "re-comment")
	resp.Body.Close()

	resp = env.doJSON(t, userA.Client, http.MethodPost, "/posts", userA.AccessToken, map[string]string{
		"body":               "Quote repost E2E",
		"repostedFromPostId": origPost.ID,
	})
	requireStatus(t, resp, http.StatusCreated, "quote repost via POST /posts")
	repost2 := decodeJSON[views.PostResponse](t, resp)

	resp = env.doJSON(t, userA.Client, http.MethodDelete, "/me/history", userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusNoContent, "DELETE /me/history")
	resp.Body.Close()

	resp = env.doJSON(t, userA.Client, http.MethodGet, "/me/history", userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "GET /me/history after clear")
	clearedHist := decodeJSON[views.HistoryListResponse](t, resp)
	if len(clearedHist.Data) != 0 {
		t.Fatalf("expected 0 history items after clear, got %+v", clearedHist.Data)
	}

	// Verify underlying like, comment, and repost are still intact
	resp = env.doJSON(t, userA.Client, http.MethodGet, "/posts/"+origPost.ID, userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "GET original post after clear history")
	origAfterClear := decodeJSON[views.PostResponse](t, resp)
	if origAfterClear.Liked == nil || !*origAfterClear.Liked || origAfterClear.LikeCount != 1 || origAfterClear.CommentCount != 1 || origAfterClear.ShareCount != 1 {
		t.Fatalf("expected original post counts (1,1,1) and liked=true after ClearHistory, got %+v", origAfterClear)
	}

	resp = env.doJSON(t, userA.Client, http.MethodGet, "/posts/"+repost2.ID, userA.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "GET quote repost after clear history")
	resp.Body.Close()
}
