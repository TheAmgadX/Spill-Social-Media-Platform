package views

type BlockStateResponse struct {
	Blocked bool `json:"blocked"`
}

type BlockedUserItem struct {
	ID          string  `json:"id"`
	Username    string  `json:"username"`
	DisplayName string  `json:"displayName"`
	Bio         *string `json:"bio"`
	AvatarURL   *string `json:"avatarUrl"`
	BlockedAt   string  `json:"blockedAt"`
}

type BlockedUsersListResponse struct {
	Data       []BlockedUserItem `json:"data"`
	Pagination PaginationMeta    `json:"pagination"`
}

type FeedbackResponse struct {
	ID        string  `json:"id"`
	UserID    *string `json:"userId,omitempty"`
	Category  string  `json:"category"`
	Message   string  `json:"message"`
	CreatedAt string  `json:"createdAt"`
}

type HistoryEntryView struct {
	ID         string         `json:"id"`
	Action     string         `json:"action"`
	EntityType *string        `json:"entityType,omitempty"`
	EntityID   *string        `json:"entityId,omitempty"`
	Metadata   map[string]any `json:"metadata"`
	CreatedAt  string         `json:"createdAt"`
}

type HistoryListResponse struct {
	Data       []HistoryEntryView `json:"data"`
	Pagination PaginationMeta     `json:"pagination"`
}
