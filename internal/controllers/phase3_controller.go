package controllers

import (
	"encoding/json"
	"net/http"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/middleware"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/services"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/views"
	"github.com/gorilla/mux"
)

type Phase3Controller struct {
	svc *services.Phase3Service
}

func NewPhase3Controller(svc *services.Phase3Service) *Phase3Controller {
	return &Phase3Controller{svc: svc}
}

func (c *Phase3Controller) BlockUser(w http.ResponseWriter, r *http.Request) {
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
	res, err := c.svc.BlockUser(r.Context(), uid, targetID)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (c *Phase3Controller) UnblockUser(w http.ResponseWriter, r *http.Request) {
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
	res, err := c.svc.UnblockUser(r.Context(), uid, targetID)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (c *Phase3Controller) GetBlockedUsers(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r.Context())
	if uid == "" {
		views.WriteProblem(w, r, http.StatusUnauthorized, "Authentication required.")
		return
	}
	limit := parseLimit(r, 20, 50)
	cursor := r.URL.Query().Get("cursor")
	res, err := c.svc.GetBlockedUsers(r.Context(), uid, limit, cursor)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (c *Phase3Controller) CreateFeedback(w http.ResponseWriter, r *http.Request) {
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
	res, err := c.svc.SubmitFeedback(r.Context(), uidPtr, body.Category, body.Message)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (c *Phase3Controller) GetHistory(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r.Context())
	if uid == "" {
		views.WriteProblem(w, r, http.StatusUnauthorized, "Authentication required.")
		return
	}
	limit := parseLimit(r, 20, 50)
	cursor := r.URL.Query().Get("cursor")
	res, err := c.svc.GetHistory(r.Context(), uid, limit, cursor)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (c *Phase3Controller) ClearHistory(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r.Context())
	if uid == "" {
		views.WriteProblem(w, r, http.StatusUnauthorized, "Authentication required.")
		return
	}
	if err := c.svc.ClearHistory(r.Context(), uid); err != nil {
		handleServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
