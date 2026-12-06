package controllers

import (
	"encoding/json"
	"net/http"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/middleware"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/services"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/views"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

type UserController struct {
	userService *services.UserService
}

func NewUserController(userService *services.UserService) *UserController {
	return &UserController{userService: userService}
}

// GetProfile handles GET /users/{username}
func (c *UserController) GetProfile(w http.ResponseWriter, r *http.Request) {
	username := mux.Vars(r)["username"]
	if username == "" {
		views.WriteProblem(w, r, http.StatusBadRequest, "Username parameter is required.")
		return
	}

	res, err := c.userService.GetProfile(r.Context(), username)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, res)
}

// GetMe handles GET /me
func (c *UserController) GetMe(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	if userID == "" {
		views.WriteProblem(w, r, http.StatusUnauthorized, "Authentication required.")
		return
	}

	res, err := c.userService.GetMe(r.Context(), userID)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, res)
}

// UpdateMe handles PATCH /me
func (c *UserController) UpdateMe(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	if userID == "" {
		views.WriteProblem(w, r, http.StatusUnauthorized, "Authentication required.")
		return
	}

	var raw map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		views.WriteProblem(w, r, http.StatusBadRequest, "Invalid JSON request body.")
		return
	}

	var input services.UpdateMeInput
	input.UserID = userID

	if val, ok := raw["username"]; ok {
		var uname string
		if err := json.Unmarshal(val, &uname); err != nil {
			views.WriteProblem(w, r, http.StatusUnprocessableEntity, "username must be a string.")
			return
		}
		input.Username = &uname
	}

	if val, ok := raw["displayName"]; ok {
		var dn string
		if err := json.Unmarshal(val, &dn); err != nil {
			views.WriteProblem(w, r, http.StatusUnprocessableEntity, "displayName must be a string.")
			return
		}
		input.DisplayName = &dn
	} else if val, ok := raw["display_name"]; ok {
		var dn string
		if err := json.Unmarshal(val, &dn); err != nil {
			views.WriteProblem(w, r, http.StatusUnprocessableEntity, "display_name must be a string.")
			return
		}
		input.DisplayName = &dn
	}

	if bioVal, hasBio := raw["bio"]; hasBio {
		if string(bioVal) == "null" {
			input.ClearBio = true
		} else {
			var b string
			if err := json.Unmarshal(bioVal, &b); err != nil {
				views.WriteProblem(w, r, http.StatusUnprocessableEntity, "bio must be a string or null.")
				return
			}
			input.Bio = &b
		}
	}

	coverColorVal, hasCoverColor := raw["coverColor"]
	if !hasCoverColor {
		coverColorVal, hasCoverColor = raw["cover_color"]
	}
	if hasCoverColor {
		if string(coverColorVal) == "null" {
			input.ClearCover = true
		} else {
			var cc string
			if err := json.Unmarshal(coverColorVal, &cc); err != nil {
				views.WriteProblem(w, r, http.StatusUnprocessableEntity, "coverColor must be a string or null.")
				return
			}
			input.CoverColor = &cc
		}
	}

	coverAssetVal, hasCoverAsset := raw["coverAssetId"]
	if !hasCoverAsset {
		coverAssetVal, hasCoverAsset = raw["cover_asset_id"]
	}
	if hasCoverAsset {
		if string(coverAssetVal) == "null" {
			input.ClearCover = true
		} else {
			var id string
			if err := json.Unmarshal(coverAssetVal, &id); err != nil {
				views.WriteProblem(w, r, http.StatusUnprocessableEntity, "coverAssetId must be a valid UUID string or null.")
				return
			}
			if _, err := uuid.Parse(id); err != nil {
				views.WriteProblem(w, r, http.StatusUnprocessableEntity, "coverAssetId must be a valid UUID format.")
				return
			}
			input.CoverAssetID = &id
		}
	}

	avatarVal, hasAvatar := raw["avatarAssetId"]
	if !hasAvatar {
		avatarVal, hasAvatar = raw["avatar_asset_id"]
	}
	if hasAvatar {
		if string(avatarVal) == "null" {
			input.ClearAvatar = true
		} else {
			var id string
			if err := json.Unmarshal(avatarVal, &id); err != nil {
				views.WriteProblem(w, r, http.StatusUnprocessableEntity, "avatarAssetId must be a valid UUID string or null.")
				return
			}
			if _, err := uuid.Parse(id); err != nil {
				views.WriteProblem(w, r, http.StatusUnprocessableEntity, "avatarAssetId must be a valid UUID format.")
				return
			}
			input.AvatarAssetID = &id
		}
	}

	res, err := c.userService.UpdateMeWithInput(r.Context(), input)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, res)
}

// DeleteMe handles DELETE /me
func (c *UserController) DeleteMe(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	if userID == "" {
		views.WriteProblem(w, r, http.StatusUnauthorized, "Authentication required.")
		return
	}

	if err := c.userService.DeleteMe(r.Context(), userID); err != nil {
		handleServiceError(w, r, err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    "",
		Path:     "/auth",
		MaxAge:   -1,
		HttpOnly: true,
	})

	w.WriteHeader(http.StatusNoContent)
}

// Follow handles PUT /users/{id}/follow
func (c *UserController) Follow(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	if userID == "" {
		views.WriteProblem(w, r, http.StatusUnauthorized, "Authentication required.")
		return
	}

	targetID := mux.Vars(r)["id"]
	if targetID == "" {
		views.WriteProblem(w, r, http.StatusBadRequest, "User ID parameter is required.")
		return
	}

	following, err := c.userService.FollowUser(r.Context(), userID, targetID)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, views.FollowStateResponse{Following: following})
}

// Unfollow handles DELETE /users/{id}/follow
func (c *UserController) Unfollow(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	if userID == "" {
		views.WriteProblem(w, r, http.StatusUnauthorized, "Authentication required.")
		return
	}

	targetID := mux.Vars(r)["id"]
	if targetID == "" {
		views.WriteProblem(w, r, http.StatusBadRequest, "User ID parameter is required.")
		return
	}

	following, err := c.userService.UnfollowUser(r.Context(), userID, targetID)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, views.FollowStateResponse{Following: following})
}

// GetFollowers handles GET /users/{id}/followers
func (c *UserController) GetFollowers(w http.ResponseWriter, r *http.Request) {
	targetID := mux.Vars(r)["id"]
	if targetID == "" {
		views.WriteProblem(w, r, http.StatusBadRequest, "User ID parameter is required.")
		return
	}

	currentUserID := middleware.GetUserID(r.Context())
	limit := parseLimit(r, 20, 50)
	cursor := r.URL.Query().Get("cursor")

	res, err := c.userService.GetFollowers(r.Context(), targetID, currentUserID, limit, cursor)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, res)
}

// GetFollowing handles GET /users/{id}/following
func (c *UserController) GetFollowing(w http.ResponseWriter, r *http.Request) {
	targetID := mux.Vars(r)["id"]
	if targetID == "" {
		views.WriteProblem(w, r, http.StatusBadRequest, "User ID parameter is required.")
		return
	}

	currentUserID := middleware.GetUserID(r.Context())
	limit := parseLimit(r, 20, 50)
	cursor := r.URL.Query().Get("cursor")

	res, err := c.userService.GetFollowing(r.Context(), targetID, currentUserID, limit, cursor)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, res)
}

// BlockUser handles PUT /users/{id}/block
func (c *UserController) BlockUser(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r.Context())
	if uid == "" {
		views.WriteProblem(w, r, http.StatusUnauthorized, "Authentication required.")
		return
	}
	targetID := mux.Vars(r)["id"]
	if targetID == "" {
		views.WriteProblem(w, r, http.StatusBadRequest, "User ID parameter is required.")
		return
	}
	res, err := c.userService.BlockUser(r.Context(), uid, targetID)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// UnblockUser handles DELETE /users/{id}/block
func (c *UserController) UnblockUser(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r.Context())
	if uid == "" {
		views.WriteProblem(w, r, http.StatusUnauthorized, "Authentication required.")
		return
	}
	targetID := mux.Vars(r)["id"]
	if targetID == "" {
		views.WriteProblem(w, r, http.StatusBadRequest, "User ID parameter is required.")
		return
	}
	res, err := c.userService.UnblockUser(r.Context(), uid, targetID)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// GetBlockedUsers handles GET /me/blocks
func (c *UserController) GetBlockedUsers(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r.Context())
	if uid == "" {
		views.WriteProblem(w, r, http.StatusUnauthorized, "Authentication required.")
		return
	}
	limit := parseLimit(r, 20, 50)
	cursor := r.URL.Query().Get("cursor")
	res, err := c.userService.GetBlockedUsers(r.Context(), uid, limit, cursor)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// CreateFeedback handles POST /feedback
func (c *UserController) CreateFeedback(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Category string `json:"category"`
		Message  string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		views.WriteProblem(w, r, http.StatusBadRequest, "Invalid JSON request body.")
		return
	}
	var uidPtr *string
	if uid := middleware.GetUserID(r.Context()); uid != "" {
		uidPtr = &uid
	}
	res, err := c.userService.SubmitFeedback(r.Context(), uidPtr, body.Category, body.Message)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

// GetHistory handles GET /me/history
func (c *UserController) GetHistory(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r.Context())
	if uid == "" {
		views.WriteProblem(w, r, http.StatusUnauthorized, "Authentication required.")
		return
	}
	limit := parseLimit(r, 20, 50)
	cursor := r.URL.Query().Get("cursor")
	res, err := c.userService.GetHistory(r.Context(), uid, limit, cursor)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// ClearHistory handles DELETE /me/history
func (c *UserController) ClearHistory(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r.Context())
	if uid == "" {
		views.WriteProblem(w, r, http.StatusUnauthorized, "Authentication required.")
		return
	}
	if err := c.userService.ClearHistory(r.Context(), uid); err != nil {
		handleServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
