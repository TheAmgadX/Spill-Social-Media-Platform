//go:build e2e

package e2e

import (
	"bytes"
	"io"
	"net/http"
	"testing"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/assets"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/views"
	"github.com/google/uuid"
)

// TestAssetUploadAndPostLifecycle covers Journey 2:
// POST /assets -> PUT to presignedPutUrl -> POST /assets/{id}/complete ->
// POST /posts with assetIds -> GET /posts/{id} (verify asset attached) ->
// PATCH /posts/{id} -> DELETE /posts/{id} -> GET /posts/{id} returns 404.
func TestAssetUploadAndPostLifecycle(t *testing.T) {
	env := newE2EEnv(t)
	user := env.registerUser(t, "j2")

	payload := bytes.Repeat([]byte{0x89, 0x50, 0x4E, 0x47}, 32) // 128 bytes

	// 1. POST /assets
	resp := env.doJSON(t, user.Client, http.MethodPost, "/assets", user.AccessToken, map[string]any{
		"mimeType":  "image/png",
		"sizeBytes": len(payload),
		"kind":      "post_image",
	})
	requireStatus(t, resp, http.StatusCreated, "POST /assets")
	createAssetRes := decodeJSON[views.CreateAssetResponse](t, resp)
	if createAssetRes.AssetID == "" || createAssetRes.PresignedPutURL == "" {
		t.Fatalf("expected non-empty assetId and presignedPutUrl, got %+v", createAssetRes)
	}

	// 2. Upload object bytes to the issued presignedPutUrl (stubbed Supabase Storage server)
	putReq, err := http.NewRequest(http.MethodPut, createAssetRes.PresignedPutURL, bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("failed to construct PUT request to presigned URL: %v", err)
	}
	putReq.Header.Set("Content-Type", "image/png")
	putResp, err := user.Client.Do(putReq)
	if err != nil {
		t.Fatalf("PUT to presigned URL failed: %v", err)
	}
	requireStatus(t, putResp, http.StatusOK, "PUT presignedPutUrl")
	_ = readBodyString(t, putResp)

	// 3. POST /assets/{id}/complete
	resp = env.doJSON(t, user.Client, http.MethodPost, "/assets/"+createAssetRes.AssetID+"/complete", user.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "POST /assets/{id}/complete")
	completeRes := decodeJSON[views.CompleteAssetResponse](t, resp)
	if completeRes.AssetID != createAssetRes.AssetID || completeRes.URL == "" {
		t.Fatalf("unexpected complete asset response: %+v", completeRes)
	}

	// 4. POST /posts with assetIds
	initialBody := "E2E Journey 2 post with PNG attachment"
	resp = env.doJSON(t, user.Client, http.MethodPost, "/posts", user.AccessToken, map[string]any{
		"body":     initialBody,
		"assetIds": []string{createAssetRes.AssetID},
	})
	requireStatus(t, resp, http.StatusCreated, "POST /posts")
	createdPost := decodeJSON[views.PostResponse](t, resp)
	if createdPost.ID == "" || createdPost.Body != initialBody {
		t.Fatalf("unexpected created post: %+v", createdPost)
	}
	if len(createdPost.Assets) != 1 || createdPost.Assets[0].ID != createAssetRes.AssetID {
		t.Fatalf("expected 1 attached asset %s on created post, got %+v", createAssetRes.AssetID, createdPost.Assets)
	}

	// 5. GET /posts/{id} and verify asset is attached
	resp = env.doJSON(t, user.Client, http.MethodGet, "/posts/"+createdPost.ID, user.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "GET /posts/{id}")
	fetchedPost := decodeJSON[views.PostResponse](t, resp)
	if fetchedPost.ID != createdPost.ID || fetchedPost.Body != initialBody {
		t.Fatalf("unexpected fetched post: %+v", fetchedPost)
	}
	if len(fetchedPost.Assets) != 1 {
		t.Fatalf("expected 1 asset on GET /posts/{id}, got %d", len(fetchedPost.Assets))
	}
	attached := fetchedPost.Assets[0]
	if attached.ID != createAssetRes.AssetID ||
		attached.URL != completeRes.URL ||
		attached.MimeType != "image/png" ||
		attached.SizeBytes != int64(len(payload)) ||
		attached.Status != "ready" {
		t.Fatalf("unexpected attached asset details: %+v (expected url=%q)", attached, completeRes.URL)
	}

	// 6. PATCH /posts/{id}
	updatedBody := "E2E Journey 2 updated post body"
	resp = env.doJSON(t, user.Client, http.MethodPatch, "/posts/"+createdPost.ID, user.AccessToken, map[string]string{
		"body": updatedBody,
	})
	requireStatus(t, resp, http.StatusOK, "PATCH /posts/{id}")
	updatedPost := decodeJSON[views.PostResponse](t, resp)
	if updatedPost.Body != updatedBody {
		t.Fatalf("expected updated body %q, got %q", updatedBody, updatedPost.Body)
	}
	if len(updatedPost.Assets) != 1 || updatedPost.Assets[0].ID != createAssetRes.AssetID {
		t.Fatalf("expected asset to remain attached after PATCH, got %+v", updatedPost.Assets)
	}

	// 7. DELETE /posts/{id}
	resp = env.doJSON(t, user.Client, http.MethodDelete, "/posts/"+createdPost.ID, user.AccessToken, nil)
	requireStatus(t, resp, http.StatusNoContent, "DELETE /posts/{id}")
	_ = readBodyString(t, resp)

	// 8. Verify GET /posts/{id} returns 404 afterward
	resp = env.doJSON(t, user.Client, http.MethodGet, "/posts/"+createdPost.ID, user.AccessToken, nil)
	requireStatus(t, resp, http.StatusNotFound, "GET /posts/{id} after delete")
	_ = readBodyString(t, resp)
}

// TestUserAvatarUploadWithLocalStorage exercises the complete user avatar flow
// against the built-in local storage provider:
// POST /assets (kind=avatar) -> PUT presignedPutUrl -> POST /assets/{id}/complete ->
// PATCH /me (avatarAssetId) -> GET /me & GET /users/{username} -> GET avatarUrl.
func TestUserAvatarUploadWithLocalStorage(t *testing.T) {
	env := newLocalStorageE2EEnv(t)
	user := env.registerUser(t, "avatar")

	payload := assets.DefaultSeedImage

	// 1. Create avatar asset
	resp := env.doJSON(t, user.Client, http.MethodPost, "/assets", user.AccessToken, map[string]any{
		"mimeType":  "image/png",
		"sizeBytes": len(payload),
		"kind":      "avatar",
	})
	requireStatus(t, resp, http.StatusCreated, "POST /assets (avatar)")
	createRes := decodeJSON[views.CreateAssetResponse](t, resp)

	// 2. Upload PNG bytes to local presignedPutUrl
	putResp := env.doRawPut(t, createRes.PresignedPutURL, payload)
	requireStatus(t, putResp, http.StatusOK, "PUT local presignedPutUrl")
	_ = readBodyString(t, putResp)

	// 3. Complete asset
	resp = env.doJSON(t, user.Client, http.MethodPost, "/assets/"+createRes.AssetID+"/complete", user.AccessToken, nil)
	requireStatus(t, resp, http.StatusOK, "POST /assets/{id}/complete (avatar)")
	completeRes := decodeJSON[views.CompleteAssetResponse](t, resp)
	if completeRes.URL == "" {
		t.Fatalf("expected non-empty avatar URL from CompleteAsset")
	}

	// 4. Attach avatar to user profile via PATCH /me
	resp = env.doJSON(t, user.Client, http.MethodPatch, "/me", user.AccessToken, map[string]any{
		"avatarAssetId": createRes.AssetID,
	})
	requireStatus(t, resp, http.StatusOK, "PATCH /me (avatarAssetId)")
	meUpdated := decodeJSON[views.PrivateUserResponse](t, resp)
	if meUpdated.AvatarURL == nil || *meUpdated.AvatarURL != completeRes.URL {
		t.Fatalf("expected PATCH /me avatarUrl=%q, got %v", completeRes.URL, meUpdated.AvatarURL)
	}

	// 5. Verify GET /users/{username} exposes avatarUrl and fetching it returns the exact image bytes
	resp = env.doJSON(t, user.Client, http.MethodGet, "/users/"+user.Username, "", nil)
	requireStatus(t, resp, http.StatusOK, "GET /users/{username}")
	profile := decodeJSON[views.PublicUserResponse](t, resp)
	if profile.AvatarURL == nil || *profile.AvatarURL != completeRes.URL {
		t.Fatalf("expected public profile avatarUrl=%q, got %v", completeRes.URL, profile.AvatarURL)
	}

	imgResp, err := user.Client.Get(*profile.AvatarURL)
	if err != nil {
		t.Fatalf("GET %s failed: %v", *profile.AvatarURL, err)
	}
	defer imgResp.Body.Close()
	if imgResp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: expected 200, got %d", *profile.AvatarURL, imgResp.StatusCode)
	}
	gotBytes, err := io.ReadAll(imgResp.Body)
	if err != nil {
		t.Fatalf("failed reading avatar image body: %v", err)
	}
	if !bytes.Equal(gotBytes, payload) {
		t.Fatalf("downloaded avatar bytes (%d) do not match uploaded PNG (%d)", len(gotBytes), len(payload))
	}
}

// TestPostImageAndCoverUploadWithLocalStorage exercises post_image upload, post attachment,
// and coverAssetId attachment/clearing against the built-in local storage provider.
func TestPostImageAndCoverUploadWithLocalStorage(t *testing.T) {
	env := newLocalStorageE2EEnv(t)
	user := env.registerUser(t, "postimg")
	payload := assets.DefaultSeedImage

	uploadLocalPostImage := func() views.CompleteAssetResponse {
		resp := env.doJSON(t, user.Client, http.MethodPost, "/assets", user.AccessToken, map[string]any{
			"mimeType":  "image/png",
			"sizeBytes": len(payload),
			"kind":      "post_image",
		})
		requireStatus(t, resp, http.StatusCreated, "POST /assets (post_image)")
		createRes := decodeJSON[views.CreateAssetResponse](t, resp)

		putResp := env.doRawPut(t, createRes.PresignedPutURL, payload)
		requireStatus(t, putResp, http.StatusOK, "PUT local presignedPutUrl (post_image)")
		_ = readBodyString(t, putResp)

		resp = env.doJSON(t, user.Client, http.MethodPost, "/assets/"+createRes.AssetID+"/complete", user.AccessToken, nil)
		requireStatus(t, resp, http.StatusOK, "POST /assets/{id}/complete (post_image)")
		completeRes := decodeJSON[views.CompleteAssetResponse](t, resp)
		if completeRes.URL == "" {
			t.Fatalf("expected non-empty URL from CompleteAsset")
		}
		return completeRes
	}

	// 1. Upload post_image and attach to a post
	postAsset := uploadLocalPostImage()
	resp := env.doJSON(t, user.Client, http.MethodPost, "/posts", user.AccessToken, map[string]any{
		"body":     "Local storage post image test",
		"assetIds": []string{postAsset.AssetID},
	})
	requireStatus(t, resp, http.StatusCreated, "POST /posts (local post_image)")
	createdPost := decodeJSON[views.PostResponse](t, resp)
	if len(createdPost.Assets) != 1 || createdPost.Assets[0].URL != postAsset.URL {
		t.Fatalf("unexpected post assets: %+v (want url=%q)", createdPost.Assets, postAsset.URL)
	}

	// Verify GET /uploads/... serves the exact post image bytes
	imgResp, err := user.Client.Get(createdPost.Assets[0].URL)
	if err != nil {
		t.Fatalf("GET %s failed: %v", createdPost.Assets[0].URL, err)
	}
	gotBytes, err := io.ReadAll(imgResp.Body)
	imgResp.Body.Close()
	if err != nil || imgResp.StatusCode != http.StatusOK || !bytes.Equal(gotBytes, payload) {
		t.Fatalf("GET %s: status=%d len=%d err=%v", createdPost.Assets[0].URL, imgResp.StatusCode, len(gotBytes), err)
	}

	// 2. Upload a second post_image and attach as user coverAssetId via PATCH /me
	coverAsset := uploadLocalPostImage()
	resp = env.doJSON(t, user.Client, http.MethodPatch, "/me", user.AccessToken, map[string]any{
		"coverAssetId": coverAsset.AssetID,
	})
	requireStatus(t, resp, http.StatusOK, "PATCH /me (coverAssetId)")
	meUpdated := decodeJSON[views.PrivateUserResponse](t, resp)
	if meUpdated.CoverURL == nil || *meUpdated.CoverURL != coverAsset.URL {
		t.Fatalf("expected coverUrl=%q, got %v", coverAsset.URL, meUpdated.CoverURL)
	}

	// Verify GET /users/{username} exposes coverUrl and fetching it returns exact PNG bytes
	resp = env.doJSON(t, user.Client, http.MethodGet, "/users/"+user.Username, "", nil)
	requireStatus(t, resp, http.StatusOK, "GET /users/{username}")
	profile := decodeJSON[views.PublicUserResponse](t, resp)
	if profile.CoverURL == nil || *profile.CoverURL != coverAsset.URL {
		t.Fatalf("expected public coverUrl=%q, got %v", coverAsset.URL, profile.CoverURL)
	}
	coverResp, err := user.Client.Get(*profile.CoverURL)
	if err != nil {
		t.Fatalf("GET %s failed: %v", *profile.CoverURL, err)
	}
	coverBytes, err := io.ReadAll(coverResp.Body)
	coverResp.Body.Close()
	if err != nil || coverResp.StatusCode != http.StatusOK || !bytes.Equal(coverBytes, payload) {
		t.Fatalf("GET %s: status=%d len=%d err=%v", *profile.CoverURL, coverResp.StatusCode, len(coverBytes), err)
	}

	// 3. Nonexistent coverAssetId must return 422 (not 500)
	resp = env.doJSON(t, user.Client, http.MethodPatch, "/me", user.AccessToken, map[string]any{
		"coverAssetId": uuid.NewString(),
	})
	requireStatus(t, resp, http.StatusUnprocessableEntity, "PATCH /me (nonexistent coverAssetId)")
	_ = readBodyString(t, resp)

	// 4. Clear coverAssetId with null
	resp = env.doJSON(t, user.Client, http.MethodPatch, "/me", user.AccessToken, map[string]any{
		"coverAssetId": nil,
	})
	requireStatus(t, resp, http.StatusOK, "PATCH /me (clear coverAssetId)")
	meCleared := decodeJSON[views.PrivateUserResponse](t, resp)
	if meCleared.CoverURL != nil {
		t.Fatalf("expected coverUrl=nil after clear, got %v", *meCleared.CoverURL)
	}
}
