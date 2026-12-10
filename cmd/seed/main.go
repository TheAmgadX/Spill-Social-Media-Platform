package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/assets"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/elasticsearch"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

func envIntOrDefault(key string, fallback int) int {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(val)
	if err != nil {
		return fallback
	}
	return parsed
}

func main() {
	_ = godotenv.Load()

	defaultUsers := envIntOrDefault("SEED_USERS", 100)
	defaultPostsPerUser := envIntOrDefault("SEED_POSTS_PER_USER", 100)
	defaultLikesPerPost := envIntOrDefault("SEED_LIKES_PER_POST", 10)
	defaultCommentsPerPost := envIntOrDefault("SEED_COMMENTS_PER_POST", 5)
	defaultSharesPerUser := envIntOrDefault("SEED_SHARES_PER_USER", 5)
	defaultFollowsPerUser := envIntOrDefault("SEED_FOLLOWS_PER_USER", 5)
	defaultNotificationsPerUser := envIntOrDefault("SEED_NOTIFICATIONS_PER_USER", 5)

	usersTarget := flag.Int("users", defaultUsers, "Total number of users to seed (e.g. 100, 1000, 10000)")
	postsPerUser := flag.Int("posts-per-user", defaultPostsPerUser, "Number of posts per user (e.g. 100)")
	likesPerPost := flag.Int("likes-per-post", defaultLikesPerPost, "Number of likes per post (e.g. 10)")
	commentsPerPost := flag.Int("comments-per-post", defaultCommentsPerPost, "Number of comments per post (e.g. 5)")
	sharesPerUser := flag.Int("shares-per-user", defaultSharesPerUser, "Number of shares per user (e.g. 5)")
	followsPerUser := flag.Int("follows-per-user", defaultFollowsPerUser, "Number of follows per user (e.g. 5)")
	notificationsPerUser := flag.Int("notifications-per-user", defaultNotificationsPerUser, "Number of notifications per user (e.g. 5)")
	resetSeed := flag.Bool("reset", false, "Reset seeded tables before seeding")
	cleanOnly := flag.Bool("clean", false, "Remove all seeded/test data from database, local uploads, and Elasticsearch without re-seeding")
	flag.Parse()

	if !*cleanOnly {
		if *usersTarget < 4 {
			log.Fatalf("-users must be at least 4 (got %d)", *usersTarget)
		}
		if *postsPerUser < 1 {
			log.Fatalf("-posts-per-user must be at least 1 (got %d)", *postsPerUser)
		}
		if *likesPerPost < 0 {
			log.Fatalf("-likes-per-post cannot be negative (got %d)", *likesPerPost)
		}
		if *commentsPerPost < 0 {
			log.Fatalf("-comments-per-post cannot be negative (got %d)", *commentsPerPost)
		}
		if *sharesPerUser < 0 {
			log.Fatalf("-shares-per-user cannot be negative (got %d)", *sharesPerUser)
		}
		if *followsPerUser < 0 {
			log.Fatalf("-follows-per-user cannot be negative (got %d)", *followsPerUser)
		}
		if *notificationsPerUser < 0 {
			log.Fatalf("-notifications-per-user cannot be negative (got %d)", *notificationsPerUser)
		}
	}

	migURL := os.Getenv("MIGRATION_DATABASE_URL")
	if migURL == "" {
		log.Fatalf("MIGRATION_DATABASE_URL environment variable is not set")
	}
	migURL = resolveDockerHostFallback(migURL, "postgres", "localhost")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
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
	if currentUser == "api_app" {
		log.Fatalf("dev seed must run with MIGRATION_DATABASE_URL (e.g. postgres), not api_app")
	}

	if *cleanOnly {
		log.Printf("Connected as '%s' | cleaning all seeded and test data...", currentUser)
		if err := cleanAllData(ctx, conn); err != nil {
			log.Fatalf("cleanup failed: %v", err)
		}
		fmt.Printf("Cleanup completed successfully.\n")
		return
	}

	seedBytes, err := os.ReadFile("scripts/seed.sql")
	if err != nil {
		log.Fatalf("failed to read scripts/seed.sql: %v", err)
	}

	replacer := strings.NewReplacer(
		"__USERS__", strconv.Itoa(*usersTarget),
		"__POSTS_PER_USER__", strconv.Itoa(*postsPerUser),
		"__LIKES_PER_POST__", strconv.Itoa(*likesPerPost),
		"__COMMENTS_PER_POST__", strconv.Itoa(*commentsPerPost),
		"__SHARES_PER_USER__", strconv.Itoa(*sharesPerUser),
		"__FOLLOWS_PER_USER__", strconv.Itoa(*followsPerUser),
		"__NOTIFICATIONS_PER_USER__", strconv.Itoa(*notificationsPerUser),
	)
	renderedSQL := replacer.Replace(string(seedBytes))

	log.Printf(
		"Connected as '%s' | users=%d, posts_per_user=%d, likes_per_post=%d, comments_per_post=%d, shares_per_user=%d, follows_per_user=%d, notifications_per_user=%d, reset=%v",
		currentUser, *usersTarget, *postsPerUser, *likesPerPost, *commentsPerPost, *sharesPerUser, *followsPerUser, *notificationsPerUser, *resetSeed,
	)

	start := time.Now()
	tx, err := conn.Begin(ctx)
	if err != nil {
		log.Fatalf("failed to begin seed transaction: %v", err)
	}
	defer tx.Rollback(ctx)

	if *resetSeed {
		if _, err := tx.Exec(ctx, truncateAllSQL); err != nil {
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

	if err := syncSeedToElasticsearch(ctx, conn, *resetSeed); err != nil {
		log.Printf("Warning: Elasticsearch seed sync skipped/partial: %v", err)
	}

	logDatabaseCounts(ctx, conn)
	fmt.Printf("Seed completed successfully.\n")
}

const truncateAllSQL = `
TRUNCATE TABLE
  public.notifications,
  public.user_history,
  public.feedback,
  public.blocks,
  public.hidden_posts,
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

func cleanAllData(ctx context.Context, conn *pgx.Conn) error {
	// Collect local asset paths before truncating so we can remove seeded files from disk.
	removedAssets, err := cleanupLocalSeedAssets(ctx, conn)
	if err != nil {
		log.Printf("Warning: local asset cleanup skipped/partial: %v", err)
	}

	if _, err := conn.Exec(ctx, truncateAllSQL); err != nil {
		return fmt.Errorf("failed to truncate database tables: %w", err)
	}
	log.Printf("All public tables truncated cleanly (removed %d local asset file(s))", removedAssets)

	if err := cleanupElasticsearchIndexes(ctx); err != nil {
		log.Printf("Warning: Elasticsearch cleanup skipped/partial: %v", err)
	}
	logDatabaseCounts(ctx, conn)
	return nil
}

func cleanupLocalSeedAssets(ctx context.Context, conn *pgx.Conn) (int, error) {
	provider := strings.ToLower(strings.TrimSpace(os.Getenv("STORAGE_PROVIDER")))
	if provider == "supabase" {
		return 0, nil
	}
	localDir := strings.TrimSpace(os.Getenv("STORAGE_LOCAL_DIR"))
	if localDir == "" {
		localDir = "./uploads"
	}

	rows, err := conn.Query(ctx, `SELECT storage_bucket, storage_key FROM public.assets;`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	removed := 0
	buckets := map[string]struct{}{}
	for rows.Next() {
		var bucket, key string
		if err := rows.Scan(&bucket, &key); err != nil {
			return removed, err
		}
		buckets[bucket] = struct{}{}
		targetPath := filepath.Join(localDir, bucket, filepath.FromSlash(key))
		if err := os.Remove(targetPath); err == nil {
			removed++
		}
	}
	if err := rows.Err(); err != nil {
		return removed, err
	}

	for bucket := range buckets {
		uDir := filepath.Join(localDir, bucket, "u")
		_ = os.RemoveAll(uDir)
	}
	return removed, nil
}

func resolveDockerHostFallback(rawURL, dockerHost, localHost string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || !strings.EqualFold(parsed.Hostname(), dockerHost) {
		return rawURL
	}
	if _, lookupErr := net.LookupHost(dockerHost); lookupErr == nil {
		return rawURL
	}
	if port := parsed.Port(); port != "" {
		parsed.Host = net.JoinHostPort(localHost, port)
	} else {
		parsed.Host = localHost
	}
	log.Printf("Host %q not resolvable outside Docker; falling back to %q", dockerHost, localHost)
	return parsed.String()
}

func elasticsearchConfigFromEnv() (string, string, string) {
	esURL := strings.TrimRight(strings.TrimSpace(os.Getenv("ELASTICSEARCH_URL")), "/")
	if esURL == "" {
		return "", "", ""
	}
	esURL = resolveDockerHostFallback(esURL, "elasticsearch", "localhost")
	prefix := strings.TrimSpace(os.Getenv("ELASTICSEARCH_INDEX_PREFIX"))
	if prefix == "" {
		prefix = "spill"
	}
	apiKey := strings.TrimSpace(os.Getenv("ELASTICSEARCH_API_KEY"))
	return esURL, apiKey, prefix
}

func cleanupElasticsearchIndexes(ctx context.Context) error {
	esURL, apiKey, prefix := elasticsearchConfigFromEnv()
	if esURL == "" {
		return nil
	}
	client := &http.Client{Timeout: 10 * time.Second}

	for _, suffix := range []string{"posts", "users", "comments"} {
		idx := prefix + "_" + suffix
		req, err := http.NewRequestWithContext(ctx, http.MethodDelete, esURL+"/"+idx, nil)
		if err != nil {
			return err
		}
		if apiKey != "" {
			req.Header.Set("Authorization", "ApiKey "+apiKey)
		}
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("failed deleting ES index %s: %w", idx, err)
		}
		resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			log.Printf("Deleted Elasticsearch index %s", idx)
		}
	}

	esClient := elasticsearch.NewClient(esURL, apiKey, prefix, false)
	if err := esClient.EnsureIndexes(ctx); err != nil {
		return fmt.Errorf("failed recreating empty ES indexes: %w", err)
	}
	return nil
}

func syncSeedToElasticsearch(ctx context.Context, conn *pgx.Conn, resetFirst bool) error {
	esURL, apiKey, prefix := elasticsearchConfigFromEnv()
	if esURL == "" {
		return nil
	}
	if resetFirst {
		if err := cleanupElasticsearchIndexes(ctx); err != nil {
			return err
		}
	}

	esClient := elasticsearch.NewClient(esURL, apiKey, prefix, false)
	if err := esClient.EnsureIndexes(ctx); err != nil {
		return err
	}

	const batchSize = 2000

	userRows, err := conn.Query(ctx, `SELECT id, username, display_name FROM public.users WHERE deleted_at IS NULL;`)
	if err != nil {
		return err
	}
	var userBatch []elasticsearch.UserDoc
	userTotal := 0
	for userRows.Next() {
		var d elasticsearch.UserDoc
		if err := userRows.Scan(&d.ID, &d.Username, &d.DisplayName); err != nil {
			userRows.Close()
			return err
		}
		userBatch = append(userBatch, d)
		if len(userBatch) >= batchSize {
			if err := esClient.BulkIndexUsers(ctx, userBatch); err != nil {
				userRows.Close()
				return err
			}
			userTotal += len(userBatch)
			userBatch = userBatch[:0]
		}
	}
	userRows.Close()
	if len(userBatch) > 0 {
		if err := esClient.BulkIndexUsers(ctx, userBatch); err != nil {
			return err
		}
		userTotal += len(userBatch)
	}

	postRows, err := conn.Query(ctx, `
SELECT p.id, p.body
FROM public.posts p
JOIN public.users u ON u.id = p.author_id
WHERE p.deleted_at IS NULL AND u.deleted_at IS NULL;`)
	if err != nil {
		return err
	}
	var postBatch []elasticsearch.PostDoc
	postTotal := 0
	for postRows.Next() {
		var d elasticsearch.PostDoc
		if err := postRows.Scan(&d.ID, &d.Body); err != nil {
			postRows.Close()
			return err
		}
		postBatch = append(postBatch, d)
		if len(postBatch) >= batchSize {
			if err := esClient.BulkIndexPosts(ctx, postBatch); err != nil {
				postRows.Close()
				return err
			}
			postTotal += len(postBatch)
			postBatch = postBatch[:0]
		}
	}
	postRows.Close()
	if len(postBatch) > 0 {
		if err := esClient.BulkIndexPosts(ctx, postBatch); err != nil {
			return err
		}
		postTotal += len(postBatch)
	}

	commentRows, err := conn.Query(ctx, `
SELECT c.id, c.post_id, c.body
FROM public.comments c
JOIN public.posts p ON p.id = c.post_id
JOIN public.users u ON u.id = c.author_id
WHERE c.deleted_at IS NULL AND p.deleted_at IS NULL AND u.deleted_at IS NULL;`)
	if err != nil {
		return err
	}
	var commentBatch []elasticsearch.CommentDoc
	commentTotal := 0
	for commentRows.Next() {
		var d elasticsearch.CommentDoc
		if err := commentRows.Scan(&d.ID, &d.PostID, &d.Body); err != nil {
			commentRows.Close()
			return err
		}
		commentBatch = append(commentBatch, d)
		if len(commentBatch) >= batchSize {
			if err := esClient.BulkIndexComments(ctx, commentBatch); err != nil {
				commentRows.Close()
				return err
			}
			commentTotal += len(commentBatch)
			commentBatch = commentBatch[:0]
		}
	}
	commentRows.Close()
	if len(commentBatch) > 0 {
		if err := esClient.BulkIndexComments(ctx, commentBatch); err != nil {
			return err
		}
		commentTotal += len(commentBatch)
	}

	// Refresh indexes once after bulk load so search tests immediately return results.
	httpClient := &http.Client{Timeout: 10 * time.Second}
	for _, suffix := range []string{"posts", "users", "comments"} {
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, esURL+"/"+prefix+"_"+suffix+"/_refresh", nil)
		if apiKey != "" {
			req.Header.Set("Authorization", "ApiKey "+apiKey)
		}
		if resp, err := httpClient.Do(req); err == nil {
			resp.Body.Close()
		}
	}

	log.Printf("Indexed seeded data into Elasticsearch (users=%d, posts=%d, comments=%d)", userTotal, postTotal, commentTotal)
	return nil
}

func logDatabaseCounts(ctx context.Context, conn *pgx.Conn) {
	var usersCount, assetsCount, postsCount, postAssetsCount, commentsCount, likesCount, sharesCount, followsCount, notificationsCount, loginCodesCount, refreshTokensCount int
	err := conn.QueryRow(ctx, `
SELECT
  (SELECT count(*) FROM public.users),
  (SELECT count(*) FROM public.assets),
  (SELECT count(*) FROM public.posts WHERE deleted_at IS NULL),
  (SELECT count(*) FROM public.post_assets),
  (SELECT count(*) FROM public.comments WHERE deleted_at IS NULL),
  (SELECT count(*) FROM public.likes),
  (SELECT count(*) FROM public.shares),
  (SELECT count(*) FROM public.follows),
  (SELECT count(*) FROM public.notifications),
  (SELECT count(*) FROM public.login_codes),
  (SELECT count(*) FROM public.refresh_tokens)
`).Scan(
		&usersCount, &assetsCount, &postsCount, &postAssetsCount,
		&commentsCount, &likesCount, &sharesCount, &followsCount,
		&notificationsCount, &loginCodesCount, &refreshTokensCount,
	)
	if err != nil {
		log.Fatalf("failed to query database counts: %v", err)
	}

	log.Printf(
		"Database counts -> users: %d, assets: %d, posts: %d, post_assets: %d, comments: %d, likes: %d, shares: %d, follows: %d, notifications: %d, login_codes: %d, refresh_tokens: %d",
		usersCount, assetsCount, postsCount, postAssetsCount,
		commentsCount, likesCount, sharesCount, followsCount,
		notificationsCount, loginCodesCount, refreshTokensCount,
	)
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
