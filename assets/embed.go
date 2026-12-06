package assets

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
)

// DefaultSeedImage is the shared PNG image used for all seeded user avatars and post attachments.
//
//go:embed seed/default-image.png
var DefaultSeedImage []byte

// DefaultSeedImageSHA256 returns the lowercase hex SHA-256 digest of DefaultSeedImage.
func DefaultSeedImageSHA256() string {
	sum := sha256.Sum256(DefaultSeedImage)
	return hex.EncodeToString(sum[:])
}
