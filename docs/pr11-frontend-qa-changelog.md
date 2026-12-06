# Spill API — Frontend & QA Guide (PR #11 + `dev` Sync)

This document summarizes all new endpoints, schema updates, behavioral changes, and QA test scenarios introduced in **PR #11 (`devops` branch)** (including the `dev` sync for Swagger UI and local asset storage).

> **Interactive Docs:** Start the server and open `GET /docs` (or `/swagger`) for Swagger UI, or fetch `GET /docs/openapi.yaml`.  
> **Route Prefixes:** Every API route is available at both `/{path}` and `/api/v1/{path}` (e.g., `/me/history` and `/api/v1/me/history`).

---

## 1. Quick Endpoint Summary

| Area | Method & Path | Auth | Success | Notes |
| --- | --- | --- | --- | --- |
| **Profile** | `PATCH /me` | Required | `200` | Now supports `username`, `bio`, `coverColor`, `coverAssetId` (and `null` to clear) |
| **Follow Flags** | `GET /users/{id}/followers` | Optional | `200` | Adds `is_following` and `is_followed_by` relative to authenticated viewer |
| **Follow Flags** | `GET /users/{id}/following` | Optional | `200` | Adds `is_following` and `is_followed_by` relative to authenticated viewer |
| **Deleted Posts** | `GET /me/deleted-posts` | Required | `200` | Keyset-paginated soft-deleted posts authored by caller |
| **Restore Post** | `POST /posts/{id}/restore` | Required | `200` | Restores soft-deleted post (author or `admin`) |
| **Hide Post** | `POST /posts/{id}/hide` | Required | `204` | Idempotently hides post from caller's `GET /feed` |
| **Unhide Post** | `DELETE /posts/{id}/hide` | Required | `204` | Idempotently unhides post |
| **Hidden Posts** | `GET /me/hidden-posts` | Required | `200` | Keyset-paginated posts hidden by caller |
| **Repost** | `POST /posts/{id}/repost` | Required | `201` | Creates a new post referencing `{id}`; records `repost` history |
| **Unrepost** | `DELETE /posts/{id}/repost` | Required | `204` | Soft-deletes caller's active repost(s) of `{id}`; removes `repost` history |
| **Create Post** | `POST /posts` | Required | `201` | Now also accepts optional `repostedFromPostId` |
| **Block User** | `PUT /users/{id}/block` | Required | `200` | Idempotently blocks user `{id}` (`{"blocked": true}`) |
| **Unblock User** | `DELETE /users/{id}/block` | Required | `200` | Idempotently unblocks user `{id}` (`{"blocked": false}`) |
| **Blocked List** | `GET /me/blocks` | Required | `200` | Keyset-paginated list of blocked users |
| **Feedback** | `POST /feedback` | Optional | `201` | Guest or authenticated feedback submission |
| **History List** | `GET /me/history` | Required | `200` | Keyset-paginated activity log (`like`, `comment`, `repost` only) |
| **Clear History** | `DELETE /me/history` | Required | `204` | Deletes history entries only; does **not** remove likes, comments, or reposts |
| **API Docs** | `GET /docs`, `GET /docs/openapi.yaml`, `GET /swagger` | Public | `200` / `301` | Embedded Swagger UI + OpenAPI 3.1 spec |
| **Local Storage** | `PUT /storage/upload/...`, `GET /uploads/...` | Signed / Public | `200` | Active when `STORAGE_PROVIDER=local` |

---

## 2. Detailed API Changes

### 2.1 Profile Enhancements (`PATCH /me`, `GET /me`, `GET /users/{username}`, Followers/Following)

#### `PATCH /me`
Supports updating additional profile fields (both camelCase and snake_case keys are accepted on input):
- `username`: string (`^[a-z0-9_]{3,20}$`); returns `409 Conflict` if already taken.
- `displayName` / `display_name`: string (1–50 runes).
- `bio`: string (0–250 runes, no null bytes) **or `null`** to clear `bio`.
- `coverColor` / `cover_color`: hex string `#RRGGBB` **or `null`** to clear cover.
- `coverAssetId` / `cover_asset_id`: UUID string **or `null`** to clear cover.
- `avatarAssetId` / `avatar_asset_id`: UUID string **or `null`** to clear avatar.

**Mutual-exclusion rules (`422 Unprocessable Entity`):**
- Cannot send `bio` + `null` conflict, or `coverColor` + `coverAssetId` together, or `coverColor`/`coverAssetId` + `null` simultaneously.
- Setting `coverColor` automatically clears `coverAssetId` in DB, and setting `coverAssetId` automatically clears `coverColor`.

**Updated `PublicUserResponse` / `PrivateUserResponse` fields:**
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "username": "alice_dev",
  "displayName": "Alice",
  "bio": "Backend & Go engineer",
  "avatarUrl": "https://.../avatar.png",
  "coverColor": "#1DA1F2",
  "coverUrl": null,
  "role": "user",
  "followerCount": 12,
  "followingCount": 8,
  "is_following": true,
  "is_followed_by": false,
  "createdAt": "2026-10-01T12:00:00Z"
}
```
> **Frontend Note:** Note the snake_case keys `is_following` and `is_followed_by` on `PublicUserResponse` (populated when authenticated on `GET /users/{id}/followers` and `GET /users/{id}/following`; `false` when anonymous). `GET /me` (`PrivateUserResponse`) additionally includes `email` and `birthdate`.

---

### 2.2 Soft-Deleted & Hidden Posts

#### `GET /me/deleted-posts` (Auth Required)
- Query params: `limit` (default `20`, max `50`), `cursor`.
- Response (`200`): `PostListResponse` (`data: PostResponse[]`, `pagination`).

#### `POST /posts/{id}/restore` (Auth Required)
- Restores a soft-deleted post.
- **Permissions:** Post author or `admin` (`403` otherwise, `404` if post doesn't exist or isn't deleted).
- Response (`200`): `PostResponse`.

#### `POST /posts/{id}/hide` & `DELETE /posts/{id}/hide` (Auth Required)
- Idempotently hides or unhides an active post from the caller's `GET /feed`.
- Returns `204 No Content` (`404` if post doesn't exist or is soft-deleted).

#### `GET /me/hidden-posts` (Auth Required)
- Query params: `limit` (default `20`, max `50`), `cursor`.
- Response (`200`): `PostListResponse` ordered by hide timestamp descending.

---

### 2.3 Reposts (`reposted_from_post_id`)

Reposting creates a **new post** in `posts` with `repostedFromPostId` pointing to the original post, increments the original post's `shareCount` via DB trigger, and adds a `repost` entry to `GET /me/history`.

#### `POST /posts/{id}/repost` (Auth Required)
- **Request Body (optional):**
  - Empty body or `{}` is valid for a plain repost (`body` defaults to `""`).
  - Optional `body` (up to 2000 Unicode runes) and `assetIds` (up to 4 ready `post_image` UUIDs owned by caller) for a quote repost.
- **Alternative:** `POST /posts` also accepts `"repostedFromPostId": "<uuid>"` in its JSON body (when provided, `body` and `assetIds` are optional).
- **Response (`201 Created`):** `PostResponse`:
  ```json
  {
    "id": "b1601aa5-ceac-41b0-b200-229645c0d3ea",
    "authorId": "550e8400-e29b-41d4-a716-446655440000",
    "author": { "...": "..." },
    "body": "Worth reading!",
    "assets": [],
    "repostedFromPostId": "11111111-1111-4111-8111-111111111101",
    "repostedFromPost": {
      "id": "11111111-1111-4111-8111-111111111101",
      "authorId": "...",
      "body": "Original post text",
      "likeCount": 3,
      "commentCount": 1,
      "shareCount": 1,
      "liked": false,
      "createdAt": "2026-12-01T10:00:00Z"
    },
    "likeCount": 0,
    "commentCount": 0,
    "shareCount": 0,
    "liked": false,
    "createdAt": "2026-12-06T12:00:00Z"
  }
  ```
  > **Note:** Regular (non-repost) posts omit `repostedFromPostId` and `repostedFromPost`. `repostedFromPost` is hydrated 1 level deep when the original post is active (not soft-deleted).

#### `DELETE /posts/{id}/repost` (Auth Required)
- Soft-deletes the authenticated caller's active repost(s) referencing original post `{id}`.
- Decrements the original post's `shareCount` and removes the corresponding `repost` record(s) from `GET /me/history`.
- Response: `204 No Content` (`404` if `{id}` does not exist and caller has no active repost for it).
- **Also:** Deleting a repost directly via `DELETE /posts/{repostPostId}` likewise decrements the original post's `shareCount` and removes the `repost` entry from `GET /me/history`.

---

### 2.4 User Blocking

#### `PUT /users/{id}/block` (Auth Required)
- Idempotently blocks user `{id}`.
- Self-blocking returns `422 Unprocessable Entity`. Missing/soft-deleted target returns `404 Not Found`.
- Response (`200 OK`):
  ```json
  { "blocked": true }
  ```

#### `DELETE /users/{id}/block` (Auth Required)
- Idempotently unblocks user `{id}`. Missing/soft-deleted target returns `404 Not Found`.
- Response (`200 OK`):
  ```json
  { "blocked": false }
  ```

#### `GET /me/blocks` (Auth Required)
- Query params: `limit` (default `20`, max `50`), `cursor`.
- Response (`200 OK`):
  ```json
  {
    "data": [
      {
        "id": "550e8400-e29b-41d4-a716-446655440099",
        "username": "bob_dev",
        "displayName": "Bob",
        "bio": null,
        "avatarUrl": null,
        "blockedAt": "2026-12-06T12:00:00Z"
      }
    ],
    "pagination": {
      "nextCursor": null,
      "limit": 20,
      "hasMore": false
    }
  }
  ```

---

### 2.5 User Feedback

#### `POST /feedback` (Optional Auth)
- Allows both **anonymous guests** (no `Authorization` header) and **authenticated users** (`Bearer <token>`).
- **Request Body:**
  ```json
  {
    "category": "bug",
    "message": "Feed pagination works smoothly after latest update."
  }
  ```
  - `category`: trimmed length `1–50` runes, no control characters (`422` otherwise).
  - `message`: trimmed length `1–2000` runes, `\t`/`\n`/`\r` allowed, no null bytes/other control chars (`422` otherwise).
- **Response (`201 Created`):**
  ```json
  {
    "id": "550e8400-e29b-41d4-a716-446655440123",
    "userId": "550e8400-e29b-41d4-a716-446655440000",
    "category": "bug",
    "message": "Feed pagination works smoothly after latest update.",
    "createdAt": "2026-12-06T12:00:00Z"
  }
  ```
  > For anonymous callers, `userId` is omitted.

---

### 2.6 User Activity History

Only three action types are tracked (enforced by PostgreSQL enum `public.history_action` and Go enum `models.HistoryAction`):
- `"like"` (`entityType: "post"`, `entityId: <likedPostID>`, `metadata: { "postId": "<likedPostID>" }`)
- `"comment"` (`entityType: "comment"`, `entityId: <commentID>`, `metadata: { "postId": "<postID>" }`)
- `"repost"` (`entityType: "post"`, `entityId: <newRepostPostID>`, `metadata: { "repostedFromPostId": "<originalPostID>" }`)

**Important Synchronization Rules:**
1. **Adding an action records history:**
   - `PUT /posts/{id}/like` records `like` (idempotently: repeated `PUT` when already liked does **not** create duplicate history rows).
   - `POST /posts/{id}/comments` records `comment`.
   - `POST /posts/{id}/repost` (or `POST /posts` with `repostedFromPostId`) records `repost`.
2. **Removing/undoing an action deletes its history entry:**
   - `DELETE /posts/{id}/like` removes the `like` row **and** deletes the matching `like` history record.
   - `DELETE /comments/{id}` soft-deletes the comment **and** deletes the comment author's matching `comment` history record (even when deleted by an `admin`).
   - `DELETE /posts/{id}/repost` or `DELETE /posts/{repostPostId}` soft-deletes the repost **and** deletes the matching `repost` history record.
3. **Clearing history does NOT undo actions:**
   - `DELETE /me/history` deletes **only** `user_history` rows for the caller. Existing likes, comments, and reposts remain active and untouched.

#### `GET /me/history` (Auth Required)
- Query params: `limit` (default `20`, max `50`), `cursor`.
- Ordered newest-first (`created_at DESC, id DESC`).
- Response (`200 OK`):
  ```json
  {
    "data": [
      {
        "id": "770e8400-e29b-41d4-a716-446655440001",
        "action": "repost",
        "entityType": "post",
        "entityId": "b1601aa5-ceac-41b0-b200-229645c0d3ea",
        "metadata": {
          "repostedFromPostId": "11111111-1111-4111-8111-111111111101"
        },
        "createdAt": "2026-12-06T12:05:00Z"
      }
    ],
    "pagination": {
      "nextCursor": null,
      "limit": 20,
      "hasMore": false
    }
  }
  ```

#### `DELETE /me/history` (Auth Required)
- Clears all activity history for the authenticated caller.
- Response: `204 No Content`.

---

## 3. Frontend Integration Notes

- **Empty list serialization:** `GET /me/blocks`, `GET /me/history`, `GET /me/deleted-posts`, `GET /me/hidden-posts`, and `GET /feed` return `"data": []` (empty array) when empty. Still normalize `data ?? []` defensively across older endpoints (`GET /users/{id}/followers`, `GET /posts/{id}/comments`).
- **Clearing fields on `PATCH /me`:** Send explicit `null` (e.g., `{"bio": null}`, `{"coverColor": null}`, `{"avatarAssetId": null}`) to clear; omitting a field leaves it unchanged.
- **Rendering Reposts:** Check `post.repostedFromPostId`:
  - If `repostedFromPost` is present, render the embedded original post card (and optional `post.body` commentary if non-empty).
  - If `repostedFromPostId` is present but `repostedFromPost` is omitted/null, the original post was deleted — display a placeholder such as *"Original post unavailable"*.
- **Unreposting:** Call either `DELETE /posts/{originalPostId}/repost` (to remove all your reposts of that post) or `DELETE /posts/{repostPostId}` (to delete one specific quote repost).

---

## 4. QA / Testing Checklist

### Profile & Follow Flags
- [ ] `PATCH /me` updates `username` (`200`), returns `409` on duplicate username, `422` on invalid format.
- [ ] `PATCH /me` updates `bio`, `coverColor`, `coverAssetId`, and clears them with `null` (`200`).
- [ ] `PATCH /me` rejects setting `coverColor` and `coverAssetId` together (`422`).
- [ ] `GET /users/{id}/followers` & `/following` return `is_following` / `is_followed_by` accurately for authenticated callers and `false` for anonymous callers.

### Deleted & Hidden Posts
- [ ] `DELETE /posts/{id}` moves post to `GET /me/deleted-posts`; `POST /posts/{id}/restore` restores it (`200`) and non-author non-admin gets `403`.
- [ ] `POST /posts/{id}/hide` excludes post from `GET /feed` and adds it to `GET /me/hidden-posts`; `DELETE /posts/{id}/hide` restores it to `GET /feed`.

### Reposts
- [ ] `POST /posts/{id}/repost` with `{}` creates a new post with `repostedFromPostId == id`, `body == ""`, hydrated `repostedFromPost`, and increments original `shareCount` by `1`.
- [ ] `POST /posts/{id}/repost` with `{"body": "Quote"}` and `POST /posts` with `{"body": "Quote", "repostedFromPostId": id}` both succeed (`201`).
- [ ] `DELETE /posts/{id}/repost` and `DELETE /posts/{repostId}` both soft-delete the repost (`GET /posts/{repostId}` -> `404`), decrement original `shareCount`, and remove the `repost` history entry.
- [ ] Reposting a non-existent or soft-deleted post returns `404`; invalid UUID returns `422`.

### Blocking
- [ ] `PUT /users/{id}/block` is idempotent (`200 {"blocked": true}`); self-block returns `422`; missing user returns `404`.
- [ ] `GET /me/blocks` paginates with `cursor` & `limit` (max `50`); unauthenticated returns `401`.
- [ ] `DELETE /users/{id}/block` returns `200 {"blocked": false}` and removes user from `GET /me/blocks`.

### Feedback
- [ ] `POST /feedback` without auth returns `201` with `userId` omitted; with auth returns `201` with `userId` populated.
- [ ] `POST /feedback` rejects malformed JSON (`400`), empty/whitespace `category` or `message` (`422`), `category` > 50 runes (`422`), `message` > 2000 runes (`422`).

### History
- [ ] `GET /me/history` only records `like`, `comment`, and `repost` actions (never follow, block, hide, etc.).
- [ ] Repeated `PUT /posts/{id}/like` creates only **one** `like` history record.
- [ ] `DELETE /posts/{id}/like` removes `like` from both `likes` and `GET /me/history`.
- [ ] `DELETE /comments/{id}` (by author or `admin`) removes `comment` from the comment author's `GET /me/history`.
- [ ] `DELETE /posts/{id}/repost` and `DELETE /posts/{repostId}` remove `repost` from `GET /me/history`.
- [ ] `DELETE /me/history` returns `204`, empties `GET /me/history`, and **preserves** all existing likes (`liked: true`, `likeCount`), comments, and reposts (`shareCount`, active repost posts).
- [ ] Unliking a post *after* `DELETE /me/history` succeeds cleanly (`200 {"liked": false}`).
