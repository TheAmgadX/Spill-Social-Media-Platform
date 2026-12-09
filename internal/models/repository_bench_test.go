package models_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/models"
	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/testhelper"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type benchFixture struct {
	superPool *pgxpool.Pool
	appPool   *pgxpool.Pool
	repo      *models.Repository
	ctx       context.Context
	viewer    *models.User
	authors   []*models.User
	posts     []*models.PostDetail
}

func setupBenchFixture(b *testing.B, numAuthors, postsPerAuthor int) *benchFixture {
	b.Helper()
	ctx := context.Background()

	superConn, appConn, _, err := testhelper.SetupTestDB(ctx)
	if err != nil {
		b.Fatalf("failed to setup test database: %v", err)
	}

	superPool, err := pgxpool.New(ctx, superConn)
	if err != nil {
		b.Fatalf("failed to connect to super db: %v", err)
	}

	appPool, err := pgxpool.New(ctx, appConn)
	if err != nil {
		b.Fatalf("failed to connect to app db: %v", err)
	}

	repo := models.NewRepository(appPool)

	b.Cleanup(func() {
		appPool.Close()
		superPool.Close()
	})

	runID := uuid.New().String()[:8]
	viewer := createBenchUser(b, ctx, repo, fmt.Sprintf("bviewer%s", runID))

	authors := make([]*models.User, 0, numAuthors)
	allPosts := make([]*models.PostDetail, 0, numAuthors*postsPerAuthor)

	for i := 0; i < numAuthors; i++ {
		author := createBenchUser(b, ctx, repo, fmt.Sprintf("bauth%s%d", runID, i))
		authors = append(authors, author)

		if _, err := repo.Follow(ctx, viewer.ID, author.ID); err != nil {
			b.Fatalf("failed to seed follow: %v", err)
		}

		for j := 0; j < postsPerAuthor; j++ {
			body := fmt.Sprintf("Benchmark spill post %d by author %d about distributed systems and databases (%s)", j, i, runID)
			p, err := repo.CreatePost(ctx, author.ID, body, nil)
			if err != nil {
				b.Fatalf("failed to seed post: %v", err)
			}
			allPosts = append(allPosts, p)

			// Seed a couple of comments on early posts for comment read benchmarks
			if j < 3 {
				if _, err := repo.CreateComment(ctx, p.ID, viewer.ID, fmt.Sprintf("Benchmark comment %d on post %s", j, p.ID)); err != nil {
					b.Fatalf("failed to seed comment: %v", err)
				}
			}
		}
	}

	// Seed likes on a subset of posts
	for idx, p := range allPosts {
		if idx%2 == 0 {
			if _, err := repo.LikePost(ctx, viewer.ID, p.ID); err != nil {
				b.Fatalf("failed to seed like: %v", err)
			}
		}
	}

	// Refresh planner statistics after bulk seeding
	if _, err := superPool.Exec(ctx, "ANALYZE;"); err != nil {
		b.Fatalf("failed to ANALYZE: %v", err)
	}

	return &benchFixture{

		superPool: superPool,
		appPool:   appPool,
		repo:      repo,
		ctx:       ctx,
		viewer:    viewer,
		authors:   authors,
		posts:     allPosts,
	}
}

func createBenchUser(b *testing.B, ctx context.Context, repo *models.Repository, prefix string) *models.User {
	b.Helper()
	uid := uuid.New().String()[:8]
	username := fmt.Sprintf("u%s", uid[:6])
	email := fmt.Sprintf("%s_%s@bench.local", prefix, uid)
	u, err := repo.CreateUser(ctx, username, email, "Bench "+prefix, time.Date(1998, 5, 10, 0, 0, 0, 0, time.UTC), "user")
	if err != nil {
		b.Fatalf("failed to create bench user %s: %v", username, err)
	}
	return u
}

func BenchmarkRepository_Reads(b *testing.B) {
	f := setupBenchFixture(b, 20, 25) // 20 followed authors, 500 posts

	b.Run("GetFeed_FirstPage", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			items, err := f.repo.GetFeed(f.ctx, f.viewer.ID, 20, nil, "")
			if err != nil {
				b.Fatal(err)
			}
			if len(items) == 0 {
				b.Fatal("expected non-empty feed")
			}
		}
	})

	b.Run("GetFeed_KeysetPage", func(b *testing.B) {
		firstPage, err := f.repo.GetFeed(f.ctx, f.viewer.ID, 20, nil, "")
		if err != nil || len(firstPage) < 20 {
			b.Fatalf("failed to seed keyset cursor: len=%d err=%v", len(firstPage), err)
		}
		last := firstPage[len(firstPage)-1]
		cursorTime := last.CreatedAt
		cursorID := last.ID

		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, err := f.repo.GetFeed(f.ctx, f.viewer.ID, 20, &cursorTime, cursorID)
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("GetUserPosts", func(b *testing.B) {
		targetID := f.authors[0].ID
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, err := f.repo.GetUserPosts(f.ctx, targetID, &f.viewer.ID, 20, nil, "")
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("GetPostByID", func(b *testing.B) {
		postID := f.posts[0].ID
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, err := f.repo.GetPostByID(f.ctx, postID, &f.viewer.ID)
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("GetCommentsByPostID", func(b *testing.B) {
		postID := f.posts[0].ID
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, err := f.repo.GetCommentsByPostID(f.ctx, postID, 20, nil, "")
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("GetFollowers", func(b *testing.B) {
		followeeID := f.authors[0].ID
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, err := f.repo.GetFollowers(f.ctx, followeeID, f.viewer.ID, 20, nil, "")
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("SearchPosts", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, err := f.repo.SearchPosts(f.ctx, "distributed", &f.viewer.ID, 20, 0)
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("SearchUsers", func(b *testing.B) {
		prefix := f.authors[0].Username
		if len(prefix) > 10 {
			prefix = prefix[:10]
		}

		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, err := f.repo.SearchUsers(f.ctx, prefix, 20, 0)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkRepository_Writes(b *testing.B) {
	f := setupBenchFixture(b, 5, 5)

	b.Run("CreatePost", func(b *testing.B) {
		authorID := f.authors[0].ID
		var createdIDs []string

		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			p, err := f.repo.CreatePost(f.ctx, authorID, "Benchmark post write", nil)
			if err != nil {
				b.Fatal(err)
			}
			b.StopTimer()
			createdIDs = append(createdIDs, p.ID)
			b.StartTimer()
		}
		b.StopTimer()

		if len(createdIDs) > 0 {
			_, _ = f.superPool.Exec(f.ctx, "DELETE FROM public.posts WHERE id = ANY($1::uuid[])", createdIDs)
		}
	})

	b.Run("LikeAndUnlikePost", func(b *testing.B) {
		postID := f.posts[len(f.posts)-1].ID
		likerID := f.viewer.ID

		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if _, err := f.repo.LikePost(f.ctx, likerID, postID); err != nil {
				b.Fatal(err)
			}
			if _, err := f.repo.UnlikePost(f.ctx, likerID, postID); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("CreateAndSoftDeleteComment", func(b *testing.B) {
		postID := f.posts[0].ID
		authorID := f.viewer.ID

		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			c, err := f.repo.CreateComment(f.ctx, postID, authorID, "Benchmark comment")
			if err != nil {
				b.Fatal(err)
			}
			if err := f.repo.SoftDeleteComment(f.ctx, c.ID); err != nil {
				b.Fatal(err)
			}
		}
		b.StopTimer()
		_, _ = f.superPool.Exec(f.ctx, "DELETE FROM public.comments WHERE post_id = $1::uuid AND body = 'Benchmark comment'", postID)
	})
}
