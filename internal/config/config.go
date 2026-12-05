package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv                 string
	HTTPPort               string
	DatabaseURL            string
	MigrationDatabaseURL   string
	StorageProvider        string
	StorageLocalDir        string
	StorageUploadBaseURL   string
	StorageBucket          string
	StoragePublicBaseURL   string
	SupabaseURL            string
	SupabaseServiceRoleKey string

	// Auth & Security
	JWTSecret         []byte
	JWTIssuer         string
	AccessTokenTTL    time.Duration
	RefreshTokenTTL   time.Duration
	SignupTokenTTL    time.Duration
	OTPHMACKey        []byte
	OTPTTL            time.Duration
	OTPResendCooldown time.Duration
	OTPMaxAttempts    int

	// Mailer
	Mailer       string
	SMTPHost     string
	SMTPPort     string
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string

	// Elasticsearch (optional; when empty, search falls back to PostgreSQL full-text search)
	ElasticsearchURL            string
	ElasticsearchAPIKey         string
	ElasticsearchIndexPrefix    string
	ElasticsearchRefreshOnWrite bool

	// Account lifecycle cleanup
	UserRetentionPeriod time.Duration
	UserCleanupInterval time.Duration
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}

	migURL := os.Getenv("MIGRATION_DATABASE_URL")
	if migURL == "" {
		migURL = dbURL
	}

	port := os.Getenv("HTTP_PORT")
	if port == "" {
		port = "8080"
	}

	appEnv := os.Getenv("APP_ENV")
	if appEnv == "" {
		appEnv = "development"
	}

	// JWT Secret: must be at least 32 bytes
	jwtSecretStr := os.Getenv("JWT_SECRET")
	if len(jwtSecretStr) < 32 {
		return nil, fmt.Errorf("JWT_SECRET must be at least 32 bytes (got %d)", len(jwtSecretStr))
	}
	jwtSecret := []byte(jwtSecretStr)

	// OTP HMAC Key: must be at least 32 bytes
	otpHmacStr := os.Getenv("OTP_HMAC_KEY")
	if len(otpHmacStr) < 32 {
		return nil, fmt.Errorf("OTP_HMAC_KEY must be at least 32 bytes (got %d)", len(otpHmacStr))
	}
	otpHmacKey := []byte(otpHmacStr)

	jwtIssuer := os.Getenv("JWT_ISSUER")
	if jwtIssuer == "" {
		jwtIssuer = "social-api"
	}

	accessTokenTTL := parseDurationEnv("ACCESS_TOKEN_TTL", 15*time.Minute)
	refreshTokenTTL := parseDurationEnv("REFRESH_TOKEN_TTL", 720*time.Hour) // 30 days
	signupTokenTTL := parseDurationEnv("SIGNUP_TOKEN_TTL", 10*time.Minute)
	otpTTL := parseDurationEnv("OTP_TTL", 10*time.Minute)
	otpCooldown := parseDurationEnv("OTP_RESEND_COOLDOWN", 60*time.Second)

	otpMaxAttempts := parseIntEnv("OTP_MAX_ATTEMPTS", 5)

	mailerType := os.Getenv("MAILER")
	if mailerType == "" {
		mailerType = "mailpit"
	}

	smtpPort := os.Getenv("SMTP_PORT")
	if smtpPort == "" {
		smtpPort = "587"
	}

	smtpFrom := os.Getenv("SMTP_FROM")
	if smtpFrom == "" {
		smtpFrom = "noreply@spill.local"
	}

	storageBucket := os.Getenv("STORAGE_BUCKET")
	if storageBucket == "" {
		storageBucket = "media"
	}

	supabaseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("SUPABASE_URL")), "/")
	supabaseServiceRoleKey := strings.TrimSpace(os.Getenv("SUPABASE_SERVICE_ROLE_KEY"))

	storageProvider := strings.ToLower(strings.TrimSpace(os.Getenv("STORAGE_PROVIDER")))
	switch storageProvider {
	case "":
		if supabaseURL != "" && supabaseServiceRoleKey != "" {
			storageProvider = "supabase"
		} else {
			storageProvider = "local"
		}
	case "local", "supabase":
	default:
		return nil, fmt.Errorf("STORAGE_PROVIDER must be 'local' or 'supabase' (got %q)", storageProvider)
	}

	if storageProvider == "supabase" && (supabaseURL == "" || supabaseServiceRoleKey == "") {
		return nil, fmt.Errorf("SUPABASE_URL and SUPABASE_SERVICE_ROLE_KEY are required when STORAGE_PROVIDER=supabase")
	}

	storageLocalDir := strings.TrimSpace(os.Getenv("STORAGE_LOCAL_DIR"))
	if storageLocalDir == "" {
		storageLocalDir = "./uploads"
	}

	storagePublicBaseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("STORAGE_PUBLIC_BASE_URL")), "/")
	if storagePublicBaseURL == "" {
		if storageProvider == "supabase" && supabaseURL != "" {
			storagePublicBaseURL = fmt.Sprintf("%s/storage/v1/object/public/%s", supabaseURL, storageBucket)
		} else {
			storagePublicBaseURL = fmt.Sprintf("http://localhost:%s/uploads/%s", port, storageBucket)
		}
	}

	storageUploadBaseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("STORAGE_UPLOAD_BASE_URL")), "/")
	if storageUploadBaseURL == "" {
		storageUploadBaseURL = deriveUploadBaseURL(storagePublicBaseURL, port)
	}

	esIndexPrefix := os.Getenv("ELASTICSEARCH_INDEX_PREFIX")
	if esIndexPrefix == "" {
		esIndexPrefix = "spill"
	}
	esRefreshOnWrite := appEnv != "production"
	if rawRefresh := os.Getenv("ELASTICSEARCH_REFRESH_ON_WRITE"); rawRefresh != "" {
		if parsed, err := strconv.ParseBool(rawRefresh); err == nil {
			esRefreshOnWrite = parsed
		}
	}

	return &Config{
		AppEnv:                      appEnv,
		HTTPPort:                    port,
		DatabaseURL:                 dbURL,
		MigrationDatabaseURL:        migURL,
		StorageProvider:             storageProvider,
		StorageLocalDir:             storageLocalDir,
		StorageUploadBaseURL:        storageUploadBaseURL,
		StorageBucket:               storageBucket,
		StoragePublicBaseURL:        storagePublicBaseURL,
		SupabaseURL:                 supabaseURL,
		SupabaseServiceRoleKey:      supabaseServiceRoleKey,
		JWTSecret:                   jwtSecret,
		JWTIssuer:                   jwtIssuer,
		AccessTokenTTL:              accessTokenTTL,
		RefreshTokenTTL:             refreshTokenTTL,
		SignupTokenTTL:              signupTokenTTL,
		OTPHMACKey:                  otpHmacKey,
		OTPTTL:                      otpTTL,
		OTPResendCooldown:           otpCooldown,
		OTPMaxAttempts:              otpMaxAttempts,
		Mailer:                      mailerType,
		SMTPHost:                    os.Getenv("SMTP_HOST"),
		SMTPPort:                    smtpPort,
		SMTPUsername:                os.Getenv("SMTP_USERNAME"),
		SMTPPassword:                os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:                    smtpFrom,
		ElasticsearchURL:            os.Getenv("ELASTICSEARCH_URL"),
		ElasticsearchAPIKey:         os.Getenv("ELASTICSEARCH_API_KEY"),
		ElasticsearchIndexPrefix:    esIndexPrefix,
		ElasticsearchRefreshOnWrite: esRefreshOnWrite,
		UserRetentionPeriod:         parseDurationEnv("USER_RETENTION_PERIOD", 24*time.Hour),
		UserCleanupInterval:         parseDurationEnv("USER_CLEANUP_INTERVAL", 24*time.Hour),
	}, nil
}

func parseDurationEnv(key string, fallback time.Duration) time.Duration {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	d, err := time.ParseDuration(val)
	if err != nil {
		return fallback
	}
	return d
}

func parseIntEnv(key string, fallback int) int {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	i, err := strconv.Atoi(val)
	if err != nil {
		return fallback
	}
	return i
}

func deriveUploadBaseURL(storagePublicBaseURL, port string) string {
	if parsed, err := url.Parse(storagePublicBaseURL); err == nil && parsed.Scheme != "" && parsed.Host != "" {
		return fmt.Sprintf("%s://%s/storage/upload", parsed.Scheme, parsed.Host)
	}
	return fmt.Sprintf("http://localhost:%s/storage/upload", port)
}
