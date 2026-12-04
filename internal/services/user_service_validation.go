package services

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

type UpdateMeInput struct {
	UserID        string
	Username      *string
	DisplayName   *string
	Bio           *string
	ClearBio      bool
	CoverColor    *string
	CoverAssetID  *string
	ClearCover    bool
	AvatarAssetID *string
	ClearAvatar   bool
}

// ValidateGetProfile validates username format for profile lookup.
// If the username format is invalid, ErrNotFound is returned so that non-existent/malformed
// user profiles fail fast with HTTP 404 per OpenAPI specification without touching the repository.
func ValidateGetProfile(username string) (string, error) {
	cleanUsername, err := ValidateUsernameFormat(username)
	if err != nil {
		return "", ErrNotFound
	}
	return cleanUsername, nil
}

// ValidateGetMe validates the current user ID.
func ValidateGetMe(userID string) (string, error) {
	if err := ValidateUUID(userID, "userID"); err != nil {
		return "", err
	}
	return userID, nil
}

// ValidateDeleteMe validates the current user ID for account soft deletion.
func ValidateDeleteMe(userID string) (string, error) {
	if err := ValidateUUID(userID, "userID"); err != nil {
		return "", err
	}
	return userID, nil
}

// ValidateUpdateMe validates user profile updates ensuring optional fields are properly bounded
// and at least one mutable field is supplied.
func ValidateUpdateMe(userID string, displayName *string, avatarAssetID *string, clearAvatar bool) (string, *string, *string, bool, error) {
	cleaned, err := ValidateUpdateMeInput(UpdateMeInput{
		UserID:        userID,
		DisplayName:   displayName,
		AvatarAssetID: avatarAssetID,
		ClearAvatar:   clearAvatar,
	})
	if err != nil {
		return "", nil, nil, false, err
	}
	return cleaned.UserID, cleaned.DisplayName, cleaned.AvatarAssetID, cleaned.ClearAvatar, nil
}

func isValidHexColor(s string) bool {
	if !strings.HasPrefix(s, "#") {
		return false
	}
	hexPart := s[1:]
	if len(hexPart) != 6 {
		return false
	}
	for i := 0; i < len(hexPart); i++ {
		c := hexPart[i]
		isDigit := c >= '0' && c <= '9'
		isLower := c >= 'a' && c <= 'f'
		isUpper := c >= 'A' && c <= 'F'
		if !isDigit && !isLower && !isUpper {
			return false
		}
	}
	return true
}

// ValidateUpdateMeInput validates extended profile update parameters.
func ValidateUpdateMeInput(in UpdateMeInput) (UpdateMeInput, error) {
	if err := ValidateUUID(in.UserID, "userID"); err != nil {
		return UpdateMeInput{}, err
	}

	hasAny := in.Username != nil ||
		in.DisplayName != nil ||
		in.Bio != nil ||
		in.ClearBio ||
		in.CoverColor != nil ||
		in.CoverAssetID != nil ||
		in.ClearCover ||
		in.AvatarAssetID != nil ||
		in.ClearAvatar

	if !hasAny {
		return UpdateMeInput{}, fmt.Errorf("%w: at least one field must be provided for update", ErrValidation)
	}

	if in.AvatarAssetID != nil && in.ClearAvatar {
		return UpdateMeInput{}, fmt.Errorf("%w: cannot set avatarAssetId and clearAvatar simultaneously", ErrValidation)
	}

	if in.Bio != nil && in.ClearBio {
		return UpdateMeInput{}, fmt.Errorf("%w: cannot set bio and clearBio simultaneously", ErrValidation)
	}

	if in.ClearCover && (in.CoverColor != nil || in.CoverAssetID != nil) {
		return UpdateMeInput{}, fmt.Errorf("%w: cannot set cover fields and clearCover simultaneously", ErrValidation)
	}

	if in.CoverColor != nil && in.CoverAssetID != nil {
		return UpdateMeInput{}, fmt.Errorf("%w: cannot set coverColor and coverAssetId simultaneously", ErrValidation)
	}

	var out UpdateMeInput
	out.UserID = in.UserID
	out.ClearBio = in.ClearBio
	out.ClearCover = in.ClearCover
	out.ClearAvatar = in.ClearAvatar

	if in.Username != nil {
		uname, err := ValidateUsernameFormat(*in.Username)
		if err != nil {
			return UpdateMeInput{}, err
		}
		out.Username = &uname
	}

	if in.DisplayName != nil {
		dn, err := ValidateDisplayName(*in.DisplayName)
		if err != nil {
			return UpdateMeInput{}, err
		}
		out.DisplayName = &dn
	}

	if in.Bio != nil {
		if strings.ContainsRune(*in.Bio, '\x00') {
			return UpdateMeInput{}, fmt.Errorf("%w: bio must not contain null bytes", ErrValidation)
		}
		if utf8.RuneCountInString(*in.Bio) > 250 {
			return UpdateMeInput{}, fmt.Errorf("%w: bio must be at most 250 characters", ErrValidation)
		}
		bioVal := *in.Bio
		out.Bio = &bioVal
	}

	if in.CoverColor != nil {
		cc := strings.TrimSpace(*in.CoverColor)
		if !isValidHexColor(cc) {
			return UpdateMeInput{}, fmt.Errorf("%w: coverColor must be a valid hex color (#RRGGBB)", ErrValidation)
		}
		out.CoverColor = &cc
	}

	if in.CoverAssetID != nil {
		if err := ValidateUUID(*in.CoverAssetID, "coverAssetId"); err != nil {
			return UpdateMeInput{}, err
		}
		cid := *in.CoverAssetID
		out.CoverAssetID = &cid
	}

	if in.AvatarAssetID != nil {
		if err := ValidateUUID(*in.AvatarAssetID, "avatarAssetId"); err != nil {
			return UpdateMeInput{}, err
		}
		aid := *in.AvatarAssetID
		out.AvatarAssetID = &aid
	}

	return out, nil
}

// ValidateFollowUser validates actor and target IDs, explicitly rejecting self-follow.
func ValidateFollowUser(currentUserID, targetUserID string) (string, string, error) {
	if err := ValidateUUID(currentUserID, "currentUserID"); err != nil {
		return "", "", err
	}
	if err := ValidateUUID(targetUserID, "targetUserID"); err != nil {
		return "", "", err
	}
	if currentUserID == targetUserID {
		return "", "", ErrSelfFollow
	}
	return currentUserID, targetUserID, nil
}

// ValidateUnfollowUser validates actor and target IDs, explicitly rejecting self-unfollow.
func ValidateUnfollowUser(currentUserID, targetUserID string) (string, string, error) {
	if err := ValidateUUID(currentUserID, "currentUserID"); err != nil {
		return "", "", err
	}
	if err := ValidateUUID(targetUserID, "targetUserID"); err != nil {
		return "", "", err
	}
	if currentUserID == targetUserID {
		return "", "", ErrSelfFollow
	}
	return currentUserID, targetUserID, nil
}

// ValidateGetFollowers validates target user ID and pagination parameters.
func ValidateGetFollowers(targetUserID string, limit int, cursorStr string) (string, int, *time.Time, string, error) {
	if err := ValidateUUID(targetUserID, "targetUserID"); err != nil {
		return "", 0, nil, "", err
	}
	limit, cursorTime, cursorID, err := ValidatePagination(limit, cursorStr, 100)
	if err != nil {
		return "", 0, nil, "", err
	}
	return targetUserID, limit, cursorTime, cursorID, nil
}

// ValidateGetFollowing validates target user ID and pagination parameters.
func ValidateGetFollowing(targetUserID string, limit int, cursorStr string) (string, int, *time.Time, string, error) {
	if err := ValidateUUID(targetUserID, "targetUserID"); err != nil {
		return "", 0, nil, "", err
	}
	limit, cursorTime, cursorID, err := ValidatePagination(limit, cursorStr, 100)
	if err != nil {
		return "", 0, nil, "", err
	}
	return targetUserID, limit, cursorTime, cursorID, nil
}
