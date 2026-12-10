// PERFORMANCE TEST: one user calls every endpoint, many times, and we measure how fast each one answers.
// Run:  k6 run --summary-export=performance-results.json performance.js
import { sleep } from 'k6';
import { call, json, loadUsers, makeToken, SAMPLE_USERS } from './common.js';

const ITERATIONS = parseInt(__ENV.ITERATIONS || '20', 10);
// Creating an upload needs Supabase storage, which is not configured locally, so it is off by default.
// Turn it on with:  k6 run -e INCLUDE_ASSETS=1 performance.js
const INCLUDE_ASSETS = __ENV.INCLUDE_ASSETS === '1';

// endpoint name -> allowed 95th percentile in milliseconds
const LIMITS = {
  root: 300, health: 300, metrics: 500,
  request_code: 1500, verify_wrong: 500, refresh_no_cookie: 500, logout: 500,
  get_profile: 500, get_me: 500, patch_me: 700, followers: 700, following: 700, follow: 700, unfollow: 700,
  user_posts: 700, feed: 700, search_users: 1000, search_posts: 1000, search_comments: 1000,
  create_post: 800, get_post: 500, update_post: 700, like: 700, unlike: 700, share: 800,
  create_comment: 800, list_comments: 700, delete_comment: 700, delete_post: 700,
  hide_post: 700, hidden_posts: 700, unhide_post: 700, deleted_posts: 700, restore_post: 1500,
  repost: 1500, unrepost: 1500, block_user: 700, blocked_list: 700, unblock_user: 700,
  feedback: 700, history: 700, clear_history: 700, docs_spec: 500,
};
if (INCLUDE_ASSETS) LIMITS.create_asset = 800;

const thresholds = { http_req_failed: ['rate<0.01'], checks: ['rate>0.99'] };
Object.keys(LIMITS).forEach(function (name) {
  thresholds['http_req_duration{endpoint:' + name + '}'] = ['p(95)<' + LIMITS[name]];
});

export const options = {
  scenarios: {
    performance: { executor: 'per-vu-iterations', vus: 1, iterations: ITERATIONS, maxDuration: '20m' },
  },
  thresholds: thresholds,
};

export function setup() {
  return { users: loadUsers(SAMPLE_USERS) };
}

export default function (data) {
  const users = data.users;
  const me = users[__ITER % users.length];
  const other = users[(__ITER + 1) % users.length];
  const token = makeToken(me.id);
  const email = me.username + '@example.com';

  // --- system ---
  call('GET', '/', { endpoint: 'root', root: true });
  call('GET', '/health', { endpoint: 'health', root: true });
  call('GET', '/metrics', { endpoint: 'metrics', root: true });
  call('GET', '/docs/openapi.yaml', { endpoint: 'docs_spec', root: true });

  // --- auth (only the parts that need no real email code) ---
  if (__ITER % 4 === 0) {
    call('POST', '/auth/request-code', { endpoint: 'request_code', body: { email: email }, expect: [202] });
  }
  call('POST', '/auth/verify', { endpoint: 'verify_wrong', body: { email: email, code: '000000' }, expect: [401, 422] });
  call('POST', '/auth/refresh', { endpoint: 'refresh_no_cookie', body: {}, expect: [401, 422] });

  // --- users ---
  call('GET', '/users/' + other.username, { endpoint: 'get_profile' });
  call('GET', '/me', { endpoint: 'get_me', token: token });
  call('PATCH', '/me', { endpoint: 'patch_me', token: token, body: { displayName: 'Perf User ' + __ITER, bio: 'k6 bio ' + __ITER } });
  call('GET', '/users/' + me.id + '/followers?limit=20', { endpoint: 'followers', token: token });
  call('GET', '/users/' + me.id + '/following?limit=20', { endpoint: 'following', token: token });
  call('PUT', '/users/' + other.id + '/follow', { endpoint: 'follow', token: token });
  call('DELETE', '/users/' + other.id + '/follow', { endpoint: 'unfollow', token: token });

  // --- feed and search ---
  call('GET', '/users/' + other.id + '/posts?limit=20', { endpoint: 'user_posts' });
  call('GET', '/feed?limit=20', { endpoint: 'feed', token: token });
  call('GET', '/search?q=user_0000&type=users&limit=20', { endpoint: 'search_users' });
  call('GET', '/search?q=pagination&type=posts&limit=20', { endpoint: 'search_posts' });
  call('GET', '/search?q=verified&type=comments&limit=20', { endpoint: 'search_comments' });

  // --- posts, likes, shares, comments ---
  const created = call('POST', '/posts', { endpoint: 'create_post', token: token, body: { body: 'k6 performance post ' + __VU + '-' + __ITER }, expect: [201] });
  const post = json(created);
  if (post && post.id) {
    call('GET', '/posts/' + post.id, { endpoint: 'get_post' });
    call('PATCH', '/posts/' + post.id, { endpoint: 'update_post', token: token, body: { body: 'edited by k6 ' + __ITER } });
    call('PUT', '/posts/' + post.id + '/like', { endpoint: 'like', token: token });
    call('DELETE', '/posts/' + post.id + '/like', { endpoint: 'unlike', token: token });
    call('POST', '/posts/' + post.id + '/share', { endpoint: 'share', token: token, body: { quote: 'k6 share' }, expect: [201] });
    const commented = call('POST', '/posts/' + post.id + '/comments', { endpoint: 'create_comment', token: token, body: { body: 'k6 comment ' + __ITER }, expect: [201] });
    const comment = json(commented);
    call('GET', '/posts/' + post.id + '/comments?limit=20', { endpoint: 'list_comments' });
    if (comment && comment.id) {
      call('DELETE', '/comments/' + comment.id, { endpoint: 'delete_comment', token: token, expect: [204] });
    }
    call('POST', '/posts/' + post.id + '/hide', { endpoint: 'hide_post', token: token, body: {}, expect: [204] });
    call('GET', '/me/hidden-posts?limit=20', { endpoint: 'hidden_posts', token: token });
    call('DELETE', '/posts/' + post.id + '/hide', { endpoint: 'unhide_post', token: token, expect: [204] });
    call('POST', '/posts/' + post.id + '/repost', { endpoint: 'repost', token: token, body: {}, expect: [201] });
    call('DELETE', '/posts/' + post.id + '/repost', { endpoint: 'unrepost', token: token, expect: [204] });
    call('DELETE', '/posts/' + post.id, { endpoint: 'delete_post', token: token, expect: [204] });
    call('GET', '/me/deleted-posts?limit=20', { endpoint: 'deleted_posts', token: token });
    call('POST', '/posts/' + post.id + '/restore', { endpoint: 'restore_post', token: token, body: {}, expect: [200] });
    call('DELETE', '/posts/' + post.id, { endpoint: 'cleanup_post', token: token, expect: [204] });
  }

  // --- blocking (blocks and then unblocks the neighbouring seeded user) ---
  call('PUT', '/users/' + other.id + '/block', { endpoint: 'block_user', token: token });
  call('GET', '/me/blocks?limit=20', { endpoint: 'blocked_list', token: token });
  call('DELETE', '/users/' + other.id + '/block', { endpoint: 'unblock_user', token: token });

  // --- feedback and history ---
  call('POST', '/feedback', { endpoint: 'feedback', token: token, body: { category: 'k6', message: 'Performance test feedback ' + __ITER }, expect: [201] });
  call('GET', '/me/history?limit=20', { endpoint: 'history', token: token });
  call('DELETE', '/me/history', { endpoint: 'clear_history', token: token, expect: [204] });

  // --- assets (off by default: needs Supabase storage) ---
  if (INCLUDE_ASSETS) {
    call('POST', '/assets', { endpoint: 'create_asset', token: token, body: { mimeType: 'image/png', sizeBytes: 1024, kind: 'avatar' }, expect: [201] });
  }

  // logout is last because it revokes this user's refresh tokens
  call('POST', '/auth/logout', { endpoint: 'logout', token: token, body: {}, expect: [204, 401] });

  sleep(0.2);
}
