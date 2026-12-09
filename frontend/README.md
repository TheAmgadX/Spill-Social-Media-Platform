# Spill frontend

The frontend is an independent React, Vite, and TypeScript application. It only calls the existing Spill API; it does not add or change backend routes.

## Run locally

```powershell
cd frontend
npm install
npm run dev
```

Copy `.env.example` to `.env.local` to override the local defaults. By default, the browser calls `/api/v1` on the Vite origin. Vite proxies that prefix to `http://localhost:8080`, strips `/api/v1` for the backend (which also mounts the routes at root), and rewrites the refresh cookie path to `/api/v1/auth`. This keeps API fetches same-origin during local development.

Environment variables:

- `VITE_API_BASE_URL` — API base URL used by the browser; defaults to `/api/v1`.
- `VITE_API_PROXY_TARGET` — local Vite proxy target; defaults to `http://localhost:8080`.

For deployments, set `VITE_API_BASE_URL` to the API base URL. A cross-origin deployment needs credentialed CORS for the exact frontend origin and the required request headers/methods. The backend sets the refresh cookie path to `/auth`; a proxy serving it under `/api/v1` must rewrite the cookie path accordingly. A genuinely cross-site setup also needs a cookie policy that permits that deployment; the current cookie is `SameSite=Strict`.

## API behavior and known boundaries

- Access tokens are held in memory. Protected calls send them as Bearer tokens. Refresh uses a shared in-flight promise, rotates once, and retries an unauthorized API request at most once.
- Home displays the followed-user feed and the current user’s posts as separate independently paginated streams. Their cursors are not combined, and the UI does not claim a globally consistent ordering.
- `POST /posts` accepts text, images, or both; image-only posts submit an empty body with one or more uploaded asset IDs. A post with neither text nor images is rejected by the frontend.
- Share creates a share and optional quote through `POST /posts/{id}/share`. The current API has no share-list, share-history, shared-feed, or undo-share endpoint; the frontend does not fabricate those features.
- Profile follow state is derived from the available paginated follower/following lists when the API does not include a relationship flag. Follow/unfollow changes and displayed counts are applied only after the API confirms the resulting state.
- Image upload follows the API flow: create asset, PUT the file to the returned presigned URL, then complete the asset. The uploader sends the file MIME type as `Content-Type` and does not send API cookies or Bearer credentials to object storage. The signing implementation does not pass a content-type constraint when generating the URL. Successful browser uploads still depend on the live storage CORS policy and signed URL behavior; validate against the configured storage before treating deployment uploads as verified.
- The API contract is inconsistent about comment length. The frontend does not impose a character limit; it reports the API’s validation error.
- The profile editor can persist display name and profile photo through `PATCH /me`. Username, Bio, and cover controls remain visible, but the current `PATCH /me` contract does not persist those fields; public profile responses also do not currently include Bio.

The current backend router does not expose endpoints for deleted-post listing/restoration, hiding/unhiding posts, block management, activity history/clearing, or feedback submission. Their existing account-management controls report request failures or explain the missing feedback endpoint; they must not be treated as working API features until backend support is added.

## Commands

```powershell
npm test
npm run lint
npm run build
```

`npm run build` runs the TypeScript project checks before producing the Vite production bundle.
