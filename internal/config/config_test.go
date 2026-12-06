package config_test

import (
	"os"
	"testing"
	"time"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/config"
)

func TestConfig_Load_MissingDatabaseURL(t *testing.T) {
	// Temporarily clear environment
	origDB := os.Getenv("DATABASE_URL")
	defer os.Setenv("DATABASE_URL", origDB)
	os.Unsetenv("DATABASE_URL")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error when DATABASE_URL is missing, got nil")
	}
}

func TestConfig_Load_ShortJWTSecret(t *testing.T) {
	origDB := os.Getenv("DATABASE_URL")
	origJWT := os.Getenv("JWT_SECRET")
	defer func() {
		os.Setenv("DATABASE_URL", origDB)
		os.Setenv("JWT_SECRET", origJWT)
	}()

	os.Setenv("DATABASE_URL", "postgres://localhost:5432/test")
	os.Setenv("JWT_SECRET", "too-short") // < 32 bytes

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error when JWT_SECRET is < 32 bytes, got nil")
	}
}

func TestConfig_Load_ShortOTPHMACKey(t *testing.T) {
	origDB := os.Getenv("DATABASE_URL")
	origJWT := os.Getenv("JWT_SECRET")
	origHMAC := os.Getenv("OTP_HMAC_KEY")
	defer func() {
		os.Setenv("DATABASE_URL", origDB)
		os.Setenv("JWT_SECRET", origJWT)
		os.Setenv("OTP_HMAC_KEY", origHMAC)
	}()

	os.Setenv("DATABASE_URL", "postgres://localhost:5432/test")
	os.Setenv("JWT_SECRET", "12345678901234567890123456789012") // 32 bytes
	os.Setenv("OTP_HMAC_KEY", "short")                          // < 32 bytes

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error when OTP_HMAC_KEY is < 32 bytes, got nil")
	}
}

func TestConfig_Load_SuccessWithDefaults(t *testing.T) {
	origDB := os.Getenv("DATABASE_URL")
	origMigDB := os.Getenv("MIGRATION_DATABASE_URL")
	origJWT := os.Getenv("JWT_SECRET")
	origHMAC := os.Getenv("OTP_HMAC_KEY")
	origPort := os.Getenv("HTTP_PORT")
	origEnv := os.Getenv("APP_ENV")
	origIssuer := os.Getenv("JWT_ISSUER")
	origMailer := os.Getenv("MAILER")
	origSMTPPort := os.Getenv("SMTP_PORT")
	defer func() {
		os.Setenv("DATABASE_URL", origDB)
		os.Setenv("MIGRATION_DATABASE_URL", origMigDB)
		os.Setenv("JWT_SECRET", origJWT)
		os.Setenv("OTP_HMAC_KEY", origHMAC)
		os.Setenv("HTTP_PORT", origPort)
		os.Setenv("APP_ENV", origEnv)
		os.Setenv("JWT_ISSUER", origIssuer)
		os.Setenv("MAILER", origMailer)
		os.Setenv("SMTP_PORT", origSMTPPort)
	}()

	os.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/spill_db")
	os.Unsetenv("MIGRATION_DATABASE_URL")
	os.Setenv("JWT_SECRET", "abcdefghijklmnopqrstuvwxyz123456")   // 32 bytes
	os.Setenv("OTP_HMAC_KEY", "1234567890abcdefghijklmnopqrstuv") // 32 bytes
	os.Unsetenv("HTTP_PORT")
	os.Unsetenv("APP_ENV")
	os.Unsetenv("JWT_ISSUER")
	os.Unsetenv("MAILER")
	os.Unsetenv("SMTP_PORT")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error loading valid config: %v", err)
	}

	if cfg.HTTPPort != "8080" {
		t.Errorf("expected default HTTPPort '8080', got '%s'", cfg.HTTPPort)
	}
	if cfg.AppEnv != "development" {
		t.Errorf("expected default AppEnv 'development', got '%s'", cfg.AppEnv)
	}
	if cfg.MigrationDatabaseURL != cfg.DatabaseURL {
		t.Errorf("expected MigrationDatabaseURL to default to DatabaseURL, got '%s'", cfg.MigrationDatabaseURL)
	}
	if cfg.JWTIssuer != "social-api" {
		t.Errorf("expected default JWTIssuer 'social-api', got '%s'", cfg.JWTIssuer)
	}
	if cfg.Mailer != "mailpit" {
		t.Errorf("expected default Mailer 'mailpit', got '%s'", cfg.Mailer)
	}
	if cfg.SMTPPort != "587" {
		t.Errorf("expected default SMTPPort '587', got '%s'", cfg.SMTPPort)
	}
	if cfg.AccessTokenTTL != 15*time.Minute {
		t.Errorf("expected default AccessTokenTTL 15m, got %v", cfg.AccessTokenTTL)
	}
	if cfg.OTPMaxAttempts != 5 {
		t.Errorf("expected default OTPMaxAttempts 5, got %d", cfg.OTPMaxAttempts)
	}
	if cfg.UserRetentionPeriod != 24*time.Hour {
		t.Errorf("expected default UserRetentionPeriod 24h, got %v", cfg.UserRetentionPeriod)
	}
	if cfg.UserCleanupInterval != 24*time.Hour {
		t.Errorf("expected default UserCleanupInterval 24h, got %v", cfg.UserCleanupInterval)
	}
}

func TestConfig_Load_CustomValuesAndInvalidParsing(t *testing.T) {
	origDB := os.Getenv("DATABASE_URL")
	origJWT := os.Getenv("JWT_SECRET")
	origHMAC := os.Getenv("OTP_HMAC_KEY")
	origAccessTTL := os.Getenv("ACCESS_TOKEN_TTL")
	origOTPAttempts := os.Getenv("OTP_MAX_ATTEMPTS")
	defer func() {
		os.Setenv("DATABASE_URL", origDB)
		os.Setenv("JWT_SECRET", origJWT)
		os.Setenv("OTP_HMAC_KEY", origHMAC)
		os.Setenv("ACCESS_TOKEN_TTL", origAccessTTL)
		os.Setenv("OTP_MAX_ATTEMPTS", origOTPAttempts)
	}()

	os.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/spill_db")
	os.Setenv("JWT_SECRET", "abcdefghijklmnopqrstuvwxyz123456")
	os.Setenv("OTP_HMAC_KEY", "1234567890abcdefghijklmnopqrstuv")

	// Set invalid duration and invalid int to test graceful fallback
	os.Setenv("ACCESS_TOKEN_TTL", "invalid-duration-value")
	os.Setenv("OTP_MAX_ATTEMPTS", "invalid-int-value")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error loading config: %v", err)
	}

	// Should fall back to default duration
	if cfg.AccessTokenTTL != 15*time.Minute {
		t.Errorf("expected fallback AccessTokenTTL 15m, got %v", cfg.AccessTokenTTL)
	}
	// Should fall back to default int
	if cfg.OTPMaxAttempts != 5 {
		t.Errorf("expected fallback OTPMaxAttempts 5, got %d", cfg.OTPMaxAttempts)
	}

	// Now set valid custom values
	os.Setenv("ACCESS_TOKEN_TTL", "30m")
	os.Setenv("OTP_MAX_ATTEMPTS", "3")

	cfgCustom, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error loading custom config: %v", err)
	}

	if cfgCustom.AccessTokenTTL != 30*time.Minute {
		t.Errorf("expected custom AccessTokenTTL 30m, got %v", cfgCustom.AccessTokenTTL)
	}
	if cfgCustom.OTPMaxAttempts != 3 {
		t.Errorf("expected custom OTPMaxAttempts 3, got %d", cfgCustom.OTPMaxAttempts)
	}

	origRetention := os.Getenv("USER_RETENTION_PERIOD")
	origInterval := os.Getenv("USER_CLEANUP_INTERVAL")
	defer func() {
		os.Setenv("USER_RETENTION_PERIOD", origRetention)
		os.Setenv("USER_CLEANUP_INTERVAL", origInterval)
	}()
	os.Setenv("USER_RETENTION_PERIOD", "48h")
	os.Setenv("USER_CLEANUP_INTERVAL", "12h")
	cfgUserLifecycle, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error loading custom user lifecycle config: %v", err)
	}
	if cfgUserLifecycle.UserRetentionPeriod != 48*time.Hour {
		t.Errorf("expected UserRetentionPeriod 48h, got %v", cfgUserLifecycle.UserRetentionPeriod)
	}
	if cfgUserLifecycle.UserCleanupInterval != 12*time.Hour {
		t.Errorf("expected UserCleanupInterval 12h, got %v", cfgUserLifecycle.UserCleanupInterval)
	}
}

func TestConfig_Load_StorageProviders(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/spill_db")
	t.Setenv("JWT_SECRET", "abcdefghijklmnopqrstuvwxyz123456")
	t.Setenv("OTP_HMAC_KEY", "1234567890abcdefghijklmnopqrstuv")

	// Auto-detects local when Supabase env vars are empty
	t.Setenv("STORAGE_PROVIDER", "")
	t.Setenv("STORAGE_LOCAL_DIR", "")
	t.Setenv("STORAGE_BUCKET", "")
	t.Setenv("STORAGE_PUBLIC_BASE_URL", "")
	t.Setenv("STORAGE_UPLOAD_BASE_URL", "")
	t.Setenv("SUPABASE_URL", "")
	t.Setenv("SUPABASE_SERVICE_ROLE_KEY", "")

	cfgLocal, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error loading local config: %v", err)
	}
	if cfgLocal.StorageProvider != "local" {
		t.Errorf("expected StorageProvider 'local', got %q", cfgLocal.StorageProvider)
	}
	if cfgLocal.StorageLocalDir != "./uploads" {
		t.Errorf("expected StorageLocalDir './uploads', got %q", cfgLocal.StorageLocalDir)
	}
	if cfgLocal.StoragePublicBaseURL != "http://localhost:8080/uploads/media" {
		t.Errorf("expected StoragePublicBaseURL 'http://localhost:8080/uploads/media', got %q", cfgLocal.StoragePublicBaseURL)
	}
	if cfgLocal.StorageUploadBaseURL != "http://localhost:8080/storage/upload" {
		t.Errorf("expected StorageUploadBaseURL 'http://localhost:8080/storage/upload', got %q", cfgLocal.StorageUploadBaseURL)
	}

	// Explicit supabase without credentials fails
	t.Setenv("STORAGE_PROVIDER", "supabase")
	if _, err := config.Load(); err == nil {
		t.Fatal("expected error when STORAGE_PROVIDER=supabase without credentials")
	}

	// Invalid provider fails
	t.Setenv("STORAGE_PROVIDER", "invalid-driver")
	if _, err := config.Load(); err == nil {
		t.Fatal("expected error for invalid STORAGE_PROVIDER")
	}

	// Explicit supabase with credentials succeeds and computes public base URL
	t.Setenv("STORAGE_PROVIDER", "supabase")
	t.Setenv("SUPABASE_URL", "https://proj.supabase.co/")
	t.Setenv("SUPABASE_SERVICE_ROLE_KEY", "service-role-key")
	cfgSupa, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error loading supabase config: %v", err)
	}
	if cfgSupa.StorageProvider != "supabase" {
		t.Errorf("expected StorageProvider 'supabase', got %q", cfgSupa.StorageProvider)
	}
	if cfgSupa.StoragePublicBaseURL != "https://proj.supabase.co/storage/v1/object/public/media" {
		t.Errorf("unexpected supabase StoragePublicBaseURL: %q", cfgSupa.StoragePublicBaseURL)
	}
}
