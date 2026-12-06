package routes

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/config"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/controllers"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/services"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/storage"
)

func TestSetupRouter_MethodNotAllowedAndAllowHeader(t *testing.T) {
	authCtrl := controllers.NewAuthController(&services.AuthService{}, []byte("01234567890123456789012345678901"))
	userCtrl := controllers.NewUserController(&services.UserService{})
	postCtrl := controllers.NewPostController(&services.PostService{})

	r := SetupRouter(RouterConfig{
		AuthController: authCtrl,
		UserController: userCtrl,
		PostController: postCtrl,
		JWTSecret:      []byte("01234567890123456789012345678901"),
	})

	tests := []struct {
		path      string
		wantAllow string
	}{
		{"/auth/request-code", "POST"},
		{"/auth/verify", "POST"},
		{"/auth/restore", "POST"},
		{"/auth/signup", "POST"},
		{"/auth/refresh", "POST"},
		{"/auth/logout", "POST"},
		{"/api/v1/auth/request-code", "POST"},
		{"/api/v1/auth/restore", "POST"},
		{"/me", "GET, PATCH, DELETE"},
		{"/api/v1/me", "GET, PATCH, DELETE"},
		{"/api/v1/posts/550e8400-e29b-41d4-a716-446655440010", "GET, PATCH, DELETE"},
	}

	for _, tt := range tests {
		req := httptest.NewRequest(http.MethodTrace, tt.path, nil)
		rr := httptest.NewRecorder()
		r.ServeHTTP(rr, req)

		if rr.Code != http.StatusMethodNotAllowed {
			t.Errorf("TRACE %s: expected 405, got %d", tt.path, rr.Code)
		}
		gotAllow := rr.Header().Get("Allow")
		if gotAllow != tt.wantAllow {
			t.Errorf("TRACE %s: expected Allow=%q, got %q", tt.path, tt.wantAllow, gotAllow)
		}
	}
}

func TestRequestCode_RejectsOversizedEmail(t *testing.T) {
	authCtrl := controllers.NewAuthController(&services.AuthService{}, []byte("01234567890123456789012345678901"))
	r := SetupRouter(RouterConfig{
		AuthController: authCtrl,
		JWTSecret:      []byte("01234567890123456789012345678901"),
	})

	oversized := `{"email":"0@0.com` + strings.Repeat("*", 248) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/request-code", bytes.NewBufferString(oversized))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for >254 char email, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestSignup_RejectsNullOrEmptyUsernameWith422(t *testing.T) {
	cfg := &config.Config{
		JWTSecret: []byte("01234567890123456789012345678901"),
	}
	authSvc := services.NewAuthService(nil, nil, cfg)
	authCtrl := controllers.NewAuthController(authSvc, cfg.JWTSecret)
	r := SetupRouter(RouterConfig{
		AuthController: authCtrl,
		JWTSecret:      cfg.JWTSecret,
	})

	for _, payload := range []string{
		`{"username": null, "displayName": "Alice", "birthdate": "2000-05-15"}`,
		`{"username": "", "displayName": "Alice", "birthdate": "2000-05-15"}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/signup", bytes.NewBufferString(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer dummy-signup-token")
		rr := httptest.NewRecorder()
		r.ServeHTTP(rr, req)

		if rr.Code != http.StatusUnprocessableEntity {
			t.Fatalf("payload %s: expected 422, got %d: %s", payload, rr.Code, rr.Body.String())
		}
	}
}

func TestAccountLifecycleRoutes_AuthAndValidation(t *testing.T) {
	cfg := &config.Config{
		JWTSecret: []byte("01234567890123456789012345678901"),
	}
	authSvc := services.NewAuthService(nil, nil, cfg)
	userSvc := services.NewUserService(nil, "https://storage.local")
	r := SetupRouter(RouterConfig{
		AuthController: controllers.NewAuthController(authSvc, cfg.JWTSecret),
		UserController: controllers.NewUserController(userSvc),
		JWTSecret:      cfg.JWTSecret,
	})

	// DELETE /me without auth -> 401
	for _, path := range []string{"/me", "/api/v1/me"} {
		req := httptest.NewRequest(http.MethodDelete, path, nil)
		rr := httptest.NewRecorder()
		r.ServeHTTP(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("DELETE %s without auth: expected 401, got %d", path, rr.Code)
		}
	}

	// POST /auth/restore with invalid payload -> 422
	for _, path := range []string{"/auth/restore", "/api/v1/auth/restore"} {
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(`{"email":"a@b.com","code":"12"}`))
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		r.ServeHTTP(rr, req)
		if rr.Code != http.StatusUnprocessableEntity {
			t.Fatalf("POST %s invalid code: expected 422, got %d", path, rr.Code)
		}
	}
}

func TestDocsAndLocalStorageRoutes(t *testing.T) {
	secret := []byte("01234567890123456789012345678901")
	localStore := storage.NewLocalClient(t.TempDir(), "http://example.test/storage/upload", secret)
	r := SetupRouter(RouterConfig{
		LocalStorage: localStore,
		JWTSecret:    secret,
	})

	// Swagger UI HTML
	req := httptest.NewRequest(http.MethodGet, "/docs", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "SwaggerUIBundle") {
		t.Fatalf("GET /docs: expected 200 with SwaggerUIBundle, got %d", rr.Code)
	}

	// OpenAPI YAML
	req = httptest.NewRequest(http.MethodGet, "/docs/openapi.yaml", nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "openapi: 3.1.0") {
		t.Fatalf("GET /docs/openapi.yaml: expected 200 with openapi spec, got %d", rr.Code)
	}

	// /swagger redirects to /docs
	req = httptest.NewRequest(http.MethodGet, "/swagger", nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusMovedPermanently || rr.Header().Get("Location") != "/docs" {
		t.Fatalf("GET /swagger: expected 301 -> /docs, got %d (%q)", rr.Code, rr.Header().Get("Location"))
	}

	// Local upload > 1MB (1.5MB) is allowed on /storage/upload/ (not blocked by 1MB JSON limit)
	key := "u/550e8400-e29b-41d4-a716-446655440000/large.png"
	signedURL, err := localStore.CreateSignedUploadURL(req.Context(), "media", key)
	if err != nil {
		t.Fatalf("CreateSignedUploadURL failed: %v", err)
	}
	targetPath := strings.TrimPrefix(signedURL, "http://example.test")
	payload := bytes.Repeat([]byte("x"), 1500*1024)
	putReq := httptest.NewRequest(http.MethodPut, targetPath, bytes.NewReader(payload))
	putRR := httptest.NewRecorder()
	r.ServeHTTP(putRR, putReq)
	if putRR.Code != http.StatusOK {
		t.Fatalf("PUT 1.5MB to %s: expected 200, got %d (%s)", targetPath, putRR.Code, putRR.Body.String())
	}

	// Uploaded file is served at /uploads/media/...
	getReq := httptest.NewRequest(http.MethodGet, "/uploads/media/"+key, nil)
	getRR := httptest.NewRecorder()
	r.ServeHTTP(getRR, getReq)
	if getRR.Code != http.StatusOK || getRR.Body.Len() != len(payload) {
		t.Fatalf("GET /uploads/media/%s: expected 200 with %d bytes, got %d (%d bytes)", key, len(payload), getRR.Code, getRR.Body.Len())
	}
}

func TestUserModerationFeedbackHistoryAndRepostRoutes_AuthAndValidation(t *testing.T) {
	secret := []byte("01234567890123456789012345678901")
	userSvc := services.NewUserService(nil, "https://storage.local")
	postSvc := services.NewPostService(nil, "https://storage.local")
	r := SetupRouter(RouterConfig{
		UserController: controllers.NewUserController(userSvc),
		PostController: controllers.NewPostController(postSvc),
		JWTSecret:      secret,
	})

	// Unauthenticated protected endpoints must return 401 on both root and /api/v1
	protected := []struct {
		method string
		path   string
	}{
		{http.MethodPut, "/users/550e8400-e29b-41d4-a716-446655440000/block"},
		{http.MethodDelete, "/users/550e8400-e29b-41d4-a716-446655440000/block"},
		{http.MethodGet, "/me/blocks"},
		{http.MethodGet, "/me/history"},
		{http.MethodDelete, "/me/history"},
		{http.MethodPost, "/posts/550e8400-e29b-41d4-a716-446655440000/repost"},
		{http.MethodDelete, "/posts/550e8400-e29b-41d4-a716-446655440000/repost"},
	}
	for _, ep := range protected {
		for _, prefix := range []string{"", "/api/v1"} {
			req := httptest.NewRequest(ep.method, prefix+ep.path, nil)
			rr := httptest.NewRecorder()
			r.ServeHTTP(rr, req)
			if rr.Code != http.StatusUnauthorized {
				t.Errorf("%s %s: expected 401, got %d", ep.method, prefix+ep.path, rr.Code)
			}
		}
	}

	// POST /feedback allows guest access; rejects malformed JSON (400) and invalid payload (422)
	for _, prefix := range []string{"", "/api/v1"} {
		badJSONReq := httptest.NewRequest(http.MethodPost, prefix+"/feedback", bytes.NewBufferString(`{"category":`))
		badJSONRR := httptest.NewRecorder()
		r.ServeHTTP(badJSONRR, badJSONReq)
		if badJSONRR.Code != http.StatusBadRequest {
			t.Errorf("POST %s/feedback malformed JSON: expected 400, got %d", prefix, badJSONRR.Code)
		}

		emptyReq := httptest.NewRequest(http.MethodPost, prefix+"/feedback", bytes.NewBufferString(`{"category":"   ","message":"hi"}`))
		emptyRR := httptest.NewRecorder()
		r.ServeHTTP(emptyRR, emptyReq)
		if emptyRR.Code != http.StatusUnprocessableEntity {
			t.Errorf("POST %s/feedback empty category: expected 422, got %d", prefix, emptyRR.Code)
		}
	}

	// Allow header on TRACE
	for _, tc := range []struct {
		path  string
		allow string
	}{
		{"/users/550e8400-e29b-41d4-a716-446655440000/block", "PUT, DELETE"},
		{"/me/blocks", "GET"},
		{"/me/history", "GET, DELETE"},
		{"/feedback", "POST"},
		{"/posts/550e8400-e29b-41d4-a716-446655440000/repost", "POST, DELETE"},
	} {
		req := httptest.NewRequest(http.MethodTrace, tc.path, nil)
		rr := httptest.NewRecorder()
		r.ServeHTTP(rr, req)
		if rr.Code != http.StatusMethodNotAllowed || rr.Header().Get("Allow") != tc.allow {
			t.Errorf("TRACE %s: expected 405 Allow=%q, got %d Allow=%q", tc.path, tc.allow, rr.Code, rr.Header().Get("Allow"))
		}
	}
}
