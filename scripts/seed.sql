-- Parameterized, idempotent database seeder across ALL public tables.
-- Placeholders replaced safely by cmd/seed/main.go:
--   __USERS__                  : target total users (minimum 4)
--   __POSTS_PER_USER__         : posts per user (e.g., 10 or 100)
--   __LIKES_PER_POST__         : target likes per post (capped safely at total users)
--   __COMMENTS_PER_POST__      : comments per post
--   __SHARES_PER_USER__        : shares per user (capped safely at total posts)
--   __FOLLOWS_PER_USER__       : follows per user (capped safely at total users - 1)
--   __NOTIFICATIONS_PER_USER__ : sample notifications per user
-- Run with MIGRATION_DATABASE_URL (never with api_app).

-- 1. Core demo users (4 fixed accounts)
INSERT INTO public.users (id, username, email, display_name, birthdate, role)
VALUES
  ('11111111-1111-4111-8111-111111111101', 'admin', 'admin@example.com', 'System Admin', '1990-01-01', 'admin'),
  ('11111111-1111-4111-8111-111111111102', 'alice', 'alice@example.com', 'Alice Smith',  '1995-05-15', 'user'),
  ('11111111-1111-4111-8111-111111111103', 'bob',   'bob@example.com',   'Bob Jones',    '1998-08-20', 'user'),
  ('11111111-1111-4111-8111-111111111104', 'eman',  'eman@example.com',  'Eman Aggan',   '2004-02-04', 'user')
ON CONFLICT (id) DO NOTHING;

-- 2. Dynamic generated users from 5 up to __USERS__
INSERT INTO public.users (id, username, email, display_name, birthdate, role)
SELECT
  extensions.uuid_generate_v5('6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid, 'spill-user-' || g),
  'user_' || lpad(g::text, 5, '0'),
  'user_' || lpad(g::text, 5, '0') || '@example.com',
  'Demo User ' || lpad(g::text, 5, '0'),
  (date '1991-01-01' + ((g * 37) % 4000)),
  'user'
FROM generate_series(5, GREATEST(__USERS__::int, 4)) AS g
ON CONFLICT (id) DO NOTHING;

-- 3. Assets: Avatar assets (1 ready avatar for each of the first __USERS__ users)
WITH target_users AS (
  SELECT id, row_number() OVER (ORDER BY id) AS rn
  FROM public.users
  LIMIT __USERS__::int
)
INSERT INTO public.assets (
  id, owner_id, kind, storage_bucket, storage_key, original_filename,
  mime_type, size_bytes, width_px, height_px, sha256, status, completed_at
)
SELECT
  extensions.uuid_generate_v5('6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid, 'spill-avatar-asset-' || u.id::text),
  u.id,
  'avatar',
  'media',
  'u/' || u.id::text || '/' || extensions.uuid_generate_v5('6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid, 'spill-avatar-file-' || u.id::text)::text || '.png',
  'default-image.png',
  'image/png',
  3003,
  256,
  256,
  'c55d803d303303d23adac21f73d6fbac03bb34ad3f6405e229529fd47b7dfa32',
  'ready',
  now()
FROM target_users u
ON CONFLICT (id) DO UPDATE
SET storage_bucket    = EXCLUDED.storage_bucket,
    storage_key       = EXCLUDED.storage_key,
    original_filename = EXCLUDED.original_filename,
    mime_type         = EXCLUDED.mime_type,
    size_bytes        = EXCLUDED.size_bytes,
    width_px          = EXCLUDED.width_px,
    height_px         = EXCLUDED.height_px,
    sha256            = EXCLUDED.sha256;

-- Attach ready avatars to users (satisfies trg_users_avatar_guard)
WITH target_users AS (
  SELECT id
  FROM public.users
  LIMIT __USERS__::int
)
UPDATE public.users usr
SET avatar_asset_id = extensions.uuid_generate_v5('6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid, 'spill-avatar-asset-' || u.id::text)
FROM target_users u
WHERE usr.id = u.id
  AND usr.avatar_asset_id IS NULL;

-- 4. Assets: Post image assets (1 ready post_image per user for the first __USERS__ users)
WITH target_users AS (
  SELECT id, row_number() OVER (ORDER BY id) AS rn
  FROM public.users
  LIMIT __USERS__::int
)
INSERT INTO public.assets (
  id, owner_id, kind, storage_bucket, storage_key, original_filename,
  mime_type, size_bytes, width_px, height_px, sha256, status, completed_at
)
SELECT
  extensions.uuid_generate_v5('6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid, 'spill-post-asset-' || u.id::text),
  u.id,
  'post_image',
  'media',
  'u/' || u.id::text || '/' || extensions.uuid_generate_v5('6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid, 'spill-post-file-' || u.id::text)::text || '.png',
  'default-image.png',
  'image/png',
  3003,
  256,
  256,
  'c55d803d303303d23adac21f73d6fbac03bb34ad3f6405e229529fd47b7dfa32',
  'ready',
  now()
FROM target_users u
ON CONFLICT (id) DO UPDATE
SET storage_bucket    = EXCLUDED.storage_bucket,
    storage_key       = EXCLUDED.storage_key,
    original_filename = EXCLUDED.original_filename,
    mime_type         = EXCLUDED.mime_type,
    size_bytes        = EXCLUDED.size_bytes,
    width_px          = EXCLUDED.width_px,
    height_px         = EXCLUDED.height_px,
    sha256            = EXCLUDED.sha256;

-- 5. Follows (__FOLLOWS_PER_USER__ follows per user; trg_follows_counter updates counts)
WITH target_users AS (
  SELECT id, row_number() OVER (ORDER BY id) AS rn, count(*) OVER () AS total
  FROM public.users
  LIMIT __USERS__::int
),
follow_offsets AS (
  SELECT generate_series(1, LEAST(GREATEST(__FOLLOWS_PER_USER__::int, 0), GREATEST((SELECT total FROM target_users LIMIT 1) - 1, 0))) AS off
)
INSERT INTO public.follows (follower_id, followee_id)
SELECT u1.id, u2.id
FROM target_users u1
CROSS JOIN follow_offsets fo
JOIN target_users u2
  ON u2.rn = (((u1.rn + fo.off - 1) % u1.total) + 1)
WHERE u1.id <> u2.id
ON CONFLICT (follower_id, followee_id) DO NOTHING;

-- 6. Posts (__POSTS_PER_USER__ posts per user -> total_users * __POSTS_PER_USER__)
WITH target_users AS (
  SELECT id, username, row_number() OVER (ORDER BY id) AS rn, count(*) OVER () AS total
  FROM public.users
  LIMIT __USERS__::int
),
topics AS (
  SELECT ARRAY[
    'Building scalable REST APIs in Go with PostgreSQL 16 and GIN inverted indexes.',
    'Docker Compose, structured slog JSON logging, and Prometheus metrics for observability.',
    'Passwordless OTP authentication with HMAC-SHA256 hashes and refresh token rotation.',
    'Keyset pagination feeds beat OFFSET pagination on large social media timelines.',
    'Database triggers keep like_count, comment_count, share_count, and follower_count consistent.',
    'Performance testing and EXPLAIN ANALYZE plans verify index-only and GIN bitmap scans.'
  ] AS arr
),
post_plan AS (
  SELECT
    u.id AS author_id,
    u.username,
    u.rn AS user_rn,
    u.total AS total_users,
    p_idx,
    row_number() OVER (ORDER BY u.rn, p_idx) AS global_post_num
  FROM target_users u
  CROSS JOIN generate_series(1, GREATEST(__POSTS_PER_USER__::int, 1)) AS p_idx
)
INSERT INTO public.posts (id, author_id, body, created_at)
SELECT
  extensions.uuid_generate_v5('6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid, 'spill-post-' || pp.global_post_num),
  pp.author_id,
  'Post #' || pp.global_post_num || ' (u' || pp.user_rn || '-p' || pp.p_idx || ') by @' || pp.username || ': ' || t.arr[((pp.global_post_num - 1) % array_length(t.arr, 1)) + 1],
  now() - ((pp.total_users * GREATEST(__POSTS_PER_USER__::int, 1) - pp.global_post_num) * interval '5 seconds')
FROM post_plan pp
CROSS JOIN topics t
ON CONFLICT (id) DO NOTHING;

-- 7. Post Assets (attach each user's own ready post_image to their first seeded post)
WITH target_users AS (
  SELECT id, row_number() OVER (ORDER BY id) AS rn
  FROM public.users
  LIMIT __USERS__::int
)
INSERT INTO public.post_assets (post_id, asset_id, position)
SELECT
  p.id,
  a.id,
  0
FROM target_users u
JOIN public.posts p
  ON p.id = extensions.uuid_generate_v5('6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid, 'spill-post-' || (((u.rn - 1) * GREATEST(__POSTS_PER_USER__::int, 1)) + 1))
 AND p.author_id = u.id
JOIN public.assets a
  ON a.id = extensions.uuid_generate_v5('6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid, 'spill-post-asset-' || u.id::text)
 AND a.owner_id = u.id
ON CONFLICT DO NOTHING;

-- 8. Comments (__COMMENTS_PER_POST__ comments per post across seeded posts)
WITH target_users AS (
  SELECT id, row_number() OVER (ORDER BY id) AS rn, count(*) OVER () AS total
  FROM public.users
  LIMIT __USERS__::int
),
post_pool AS (
  SELECT
    g AS post_num,
    extensions.uuid_generate_v5('6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid, 'spill-post-' || g) AS post_id,
    (SELECT total FROM target_users LIMIT 1) AS total_users
  FROM generate_series(1, GREATEST(__USERS__::int, 4) * GREATEST(__COMMENTS_PER_POST__::int, 0) * 0 + GREATEST(__USERS__::int, 4) * GREATEST(__POSTS_PER_USER__::int, 1)) AS g
),
comment_plan AS (
  SELECT
    pp.post_num,
    pp.post_id,
    pp.total_users,
    c_idx,
    row_number() OVER (ORDER BY pp.post_num, c_idx) AS global_comment_num
  FROM post_pool pp
  CROSS JOIN generate_series(1, GREATEST(__COMMENTS_PER_POST__::int, 0)) AS c_idx
)
INSERT INTO public.comments (id, post_id, author_id, body, created_at)
SELECT
  extensions.uuid_generate_v5('6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid, 'spill-comment-' || cp.global_comment_num),
  cp.post_id,
  u.id,
  'Comment #' || cp.global_comment_num || ' on post #' || cp.post_num || ': Verified GIN index and feed latency.',
  now() - ((cp.total_users * GREATEST(__POSTS_PER_USER__::int, 1) * GREATEST(__COMMENTS_PER_POST__::int, 1) - cp.global_comment_num) * interval '2 seconds')
FROM comment_plan cp
JOIN target_users u ON u.rn = ((cp.global_comment_num + cp.post_num) % cp.total_users) + 1
ON CONFLICT (id) DO NOTHING;

-- 9. Likes (__LIKES_PER_POST__ unique likes per post, safely capped at total users)
WITH target_users AS (
  SELECT id, row_number() OVER (ORDER BY id) AS rn, count(*) OVER () AS total
  FROM public.users
  LIMIT __USERS__::int
),
post_pool AS (
  SELECT
    g AS post_num,
    extensions.uuid_generate_v5('6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid, 'spill-post-' || g) AS post_id,
    (SELECT total FROM target_users LIMIT 1) AS total_users
  FROM generate_series(1, GREATEST(__USERS__::int, 4) * GREATEST(__POSTS_PER_USER__::int, 1)) AS g
),
like_plan AS (
  SELECT
    pp.post_num,
    pp.post_id,
    pp.total_users,
    l_idx
  FROM post_pool pp
  CROSS JOIN generate_series(1, LEAST(GREATEST(__LIKES_PER_POST__::int, 0), (SELECT total FROM target_users LIMIT 1))) AS l_idx
)
INSERT INTO public.likes (user_id, post_id)
SELECT DISTINCT ON (u.id, lp.post_id)
  u.id,
  lp.post_id
FROM like_plan lp
JOIN target_users u ON u.rn = (((lp.post_num + lp.l_idx - 1) % lp.total_users) + 1)
ORDER BY u.id, lp.post_id
ON CONFLICT (user_id, post_id) DO NOTHING;

-- 10. Shares (__SHARES_PER_USER__ shares per user; trg_shares_counter updates share_count)
WITH target_users AS (
  SELECT id, row_number() OVER (ORDER BY id) AS rn, count(*) OVER () AS total
  FROM public.users
  LIMIT __USERS__::int
),
share_plan AS (
  SELECT
    u.id AS user_id,
    u.rn AS user_rn,
    u.total AS total_users,
    s_idx,
    (u.total * GREATEST(__POSTS_PER_USER__::int, 1)) AS total_posts
  FROM target_users u
  CROSS JOIN generate_series(
    1,
    LEAST(
      GREATEST(__SHARES_PER_USER__::int, 0),
      GREATEST(u.total * GREATEST(__POSTS_PER_USER__::int, 1), 0)
    )
  ) AS s_idx
)
INSERT INTO public.shares (id, user_id, post_id, quote)
SELECT
  extensions.uuid_generate_v5('6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid, 'spill-share-' || sp.user_id::text || '-' || sp.s_idx),
  sp.user_id,
  extensions.uuid_generate_v5(
    '6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid,
    'spill-post-' || ((((sp.user_rn - 1) * GREATEST(__POSTS_PER_USER__::int, 1) + sp.s_idx - 1) % sp.total_posts) + 1)
  ),
  'Sharing post #' || sp.user_rn || '-' || sp.s_idx || ' — benchmarking Spill at scale.'
FROM share_plan sp
ON CONFLICT (user_id, post_id) DO NOTHING;

-- 11. Notifications (__NOTIFICATIONS_PER_USER__ notifications per user)
WITH target_users AS (
  SELECT id, row_number() OVER (ORDER BY id) AS rn, count(*) OVER () AS total
  FROM public.users
  LIMIT __USERS__::int
),
notif_plan AS (
  SELECT
    u.id AS user_id,
    u.rn AS user_rn,
    u.total AS total_users,
    n_idx
  FROM target_users u
  CROSS JOIN generate_series(1, GREATEST(__NOTIFICATIONS_PER_USER__::int, 0)) AS n_idx
  WHERE u.total > 1
)
INSERT INTO public.notifications (id, user_id, actor_id, type, post_id, read_at, created_at)
SELECT
  extensions.uuid_generate_v5('6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid, 'spill-notif-' || np.user_id::text || '-' || np.n_idx),
  np.user_id,
  actor.id,
  (ARRAY['like', 'comment', 'repost', 'follow'])[((np.n_idx - 1) % 4) + 1]::public.notification_type,
  CASE
    WHEN ((np.n_idx - 1) % 4) = 3 THEN NULL
    ELSE extensions.uuid_generate_v5('6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid, 'spill-post-' || (((np.user_rn - 1) * GREATEST(__POSTS_PER_USER__::int, 1)) + 1))
  END,
  CASE WHEN np.n_idx % 2 = 0 THEN now() ELSE NULL END,
  now() - (np.n_idx * interval '1 minute')
FROM notif_plan np
JOIN target_users actor
  ON actor.rn = ((np.user_rn + np.n_idx - 1) % np.total_users) + 1
WHERE actor.id <> np.user_id
ON CONFLICT (id) DO NOTHING;

-- 11. Login Codes (1 sample consumed OTP record per user)
WITH target_users AS (
  SELECT email, row_number() OVER (ORDER BY id) AS rn
  FROM public.users
  LIMIT __USERS__::int
)
INSERT INTO public.login_codes (id, email, code_hash, attempts, expires_at, consumed_at, created_at)
SELECT
  extensions.uuid_generate_v5('6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid, 'spill-otp-' || u.rn),
  u.email,
  encode(extensions.digest('seed-otp-' || u.rn, 'sha256'), 'hex'),
  1,
  now() + interval '10 minutes',
  now(),
  now() - interval '1 minute'
FROM target_users u
ON CONFLICT (id) DO NOTHING;

-- 12. Refresh Tokens (1 sample token record per user)
WITH target_users AS (
  SELECT id, row_number() OVER (ORDER BY id) AS rn
  FROM public.users
  LIMIT __USERS__::int
)
INSERT INTO public.refresh_tokens (id, user_id, token_hash, user_agent, expires_at, last_used_at)
SELECT
  extensions.uuid_generate_v5('6ba7b810-9dad-11d1-80b4-00c04fd430c8'::uuid, 'spill-refresh-' || u.id::text),
  u.id,
  encode(extensions.digest('seed-refresh-' || u.id::text, 'sha256'), 'hex'),
  'SpillSeedCLI/1.0',
  now() + interval '30 days',
  now()
FROM target_users u
ON CONFLICT (id) DO NOTHING;