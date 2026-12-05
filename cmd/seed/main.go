package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/assets"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()

	defaultUsers := 100
	if envUsers := os.Getenv("SEED_USERS"); envUsers != "" {
		if parsed, err := strconv.Atoi(envUsers); err == nil && parsed > 0 {
			defaultUsers = parsed
		}
	}

	usersTarget := flag.Int("users", defaultUsers, "Total number of users to seed (e.g. 100, 1000, 10000)")
	resetSeed := flag.Bool("reset", false, "Reset seeded data before seeding the requested user count")
	flag.Parse()

	if *usersTarget < 4 {
		log.Fatalf("-users must be at least 4 (got %d)", *usersTarget)
	}

	migURL := os.Getenv("MIGRATION_DATABASE_URL")
	if migURL == "" {
		log.Fatalf("MIGRATION_DATABASE_URL environment variable is not set")
	}

	seedBytes, err := os.ReadFile("scripts/seed.sql")
	if err != nil {
		log.Fatalf("failed to read scripts/seed.sql: %v", err)
	}

	renderedSQL := strings.ReplaceAll(string(seedBytes), "$1::int", strconv.Itoa(*usersTarget))
	renderedSQL = strings.ReplaceAll(renderedSQL, "$1", strconv.Itoa(*usersTarget))

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	conn, err := pgx.Connect(ctx, migURL)
	if err != nil {
		log.Fatalf("failed to connect with MIGRATION_DATABASE_URL: %v", err)
	}
	defer conn.Close(ctx)

	var currentUser string
	if err := conn.QueryRow(ctx, "SELECT current_user").Scan(&currentUser); err != nil {
		log.Fatalf("failed to get current user: %v", err)
	}
	log.Printf("Connected for seeding as user: %s (target users: %d, reset: %v)", currentUser, *usersTarget, *resetSeed)
	if currentUser == "api_app" {
		log.Fatalf("dev seed must run with MIGRATION_DATABASE_URL (e.g. postgres), not api_app")
	}

	start := time.Now()
	tx, err := conn.Begin(ctx)
	if err != nil {
		log.Fatalf("failed to begin seed transaction: %v", err)
	}
	defer tx.Rollback(ctx)

	if *resetSeed {
		resetSQL := `
TRUNCATE TABLE
  public.post_assets,
  public.comments,
  public.likes,
  public.shares,
  public.follows,
  public.posts,
  public.login_codes,
  public.refresh_tokens,
  public.assets,
  public.users
RESTART IDENTITY CASCADE;
`
		if _, err := tx.Exec(ctx, resetSQL); err != nil {
			log.Fatalf("failed to reset tables before seeding: %v", err)
		}
		log.Printf("Tables truncated cleanly prior to seeding")
	}

	if _, err := tx.Exec(ctx, renderedSQL); err != nil {
		log.Fatalf("failed to execute seed script: %v", err)
	}

	if err := tx.Commit(ctx); err != nil {
		log.Fatalf("failed to commit seed transaction: %v", err)
	}
	log.Printf("Seed transaction committed in %s", time.Since(start).Round(time.Millisecond))

	seededFiles, err := syncSeedImagesToStorage(ctx, conn)
	if err != nil {
		log.Fatalf("failed to sync seeded images to storage: %v", err)
	}
	log.Printf("Seeded shared image (%d bytes) across %d asset object(s)", len(assets.DefaultSeedImage), seededFiles)

	var usersCount, assetsCount, postsCount, postAssetsCount, commentsCount, likesCount, sharesCount, followsCount, loginCodesCount, refreshTokensCount int
	err = conn.QueryRow(ctx, `
SELECT
  (SELECT count(*) FROM public.users),
  (SELECT count(*) FROM public.assets),
  (SELECT count(*) FROM public.posts WHERE deleted_at IS NULL),
  (SELECT count(*) FROM public.post_assets),
  (SELECT count(*) FROM public.comments WHERE deleted_at IS NULL),
  (SELECT count(*) FROM public.likes),
  (SELECT count(*) FROM public.shares),
  (SELECT count(*) FROM public.follows),
  (SELECT count(*) FROM public.login_codes),
  (SELECT count(*) FROM public.refresh_tokens)
`).Scan(
		&usersCount, &assetsCount, &postsCount, &postAssetsCount,
		&commentsCount, &likesCount, &sharesCount, &followsCount,
		&loginCodesCount, &refreshTokensCount,
	)
	if err != nil {
		log.Fatalf("failed to query seeded counts: %v", err)
	}

	log.Printf(
		"Database counts -> users: %d, assets: %d, posts: %d, post_assets: %d, comments: %d, likes: %d, shares: %d, follows: %d, login_codes: %d, refresh_tokens: %d",
		usersCount, assetsCount, postsCount, postAssetsCount,
		commentsCount, likesCount, sharesCount, followsCount,
		loginCodesCount, refreshTokensCount,
	)
	fmt.Printf("Seed completed successfully for %d users.\n", *usersTarget)
}

func syncSeedImagesToStorage(ctx context.Context, conn *pgx.Conn) (int, error) {
	seedSHA := assets.DefaultSeedImageSHA256()
	rows, err := conn.Query(ctx, `SELECT storage_bucket, storage_key FROM public.assets WHERE sha256 = $1;`, seedSHA)
	if err != nil {
		return 0, fmt.Errorf("failed to query seeded assets: %w", err)
	}
	defer rows.Close()

	type assetRef struct {
		bucket string
		key    string
	}
	var refs []assetRef
	for rows.Next() {
		var r assetRef
		if err := rows.Scan(&r.bucket, &r.key); err != nil {
			return 0, fmt.Errorf("failed to scan seeded asset: %w", err)
		}
		refs = append(refs, r)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	provider := strings.ToLower(strings.TrimSpace(os.Getenv("STORAGE_PROVIDER")))
	supabaseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("SUPABASE_URL")), "/")
	serviceKey := strings.TrimSpace(os.Getenv("SUPABASE_SERVICE_ROLE_KEY"))
	if provider == "" && supabaseURL != "" && serviceKey != "" {
		provider = "supabase"
	}

	if provider == "supabase" {
		client := &http.Client{Timeout: 15 * time.Second}
		for _, ref := range refs {
			endpoint := fmt.Sprintf("%s/storage/v1/object/%s/%s", supabaseURL, ref.bucket, ref.key)
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(assets.DefaultSeedImage))
			if err != nil {
				return 0, err
			}
			req.Header.Set("Authorization", "Bearer "+serviceKey)
			req.Header.Set("apikey", serviceKey)
			req.Header.Set("Content-Type", "image/png")
			req.Header.Set("x-upsert", "true")

			resp, err := client.Do(req)
			if err != nil {
				return 0, fmt.Errorf("supabase upload failed for %s: %w", ref.key, err)
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
				return 0, fmt.Errorf("supabase upload %s returned %d: %s", ref.key, resp.StatusCode, string(body))
			}
		}
		return len(refs), nil
	}

	localDir := strings.TrimSpace(os.Getenv("STORAGE_LOCAL_DIR"))
	if localDir == "" {
		localDir = "./uploads"
	}
	localClient := storage.NewLocalClient(localDir, "", nil)
	expectedSize := int64(len(assets.DefaultSeedImage))

	written := 0
	for _, ref := range refs {
		targetPath := filepath.Join(localDir, ref.bucket, filepath.FromSlash(ref.key))
		if info, err := os.Stat(targetPath); err == nil && !info.IsDir() && info.Size() == expectedSize {
			written++
			continue
		}
		if err := localClient.PutObject(ref.bucket, ref.key, assets.DefaultSeedImage); err != nil {
			return written, err
		}
		written++
	}
	return written, nil
}
