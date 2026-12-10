// Shared helpers for the Spill k6 tests.
import http from 'k6/http';
import { check } from 'k6';
import crypto from 'k6/crypto';
import encoding from 'k6/encoding';

export const BASE_URL = (__ENV.BASE_URL || 'http://localhost:8080/api/v1').replace(/\/+$/, '');
export const ROOT_URL = (__ENV.ROOT_URL || 'http://localhost:8080').replace(/\/+$/, '');
// Same default that docker-compose.yml uses for the API container.
const JWT_SECRET = __ENV.JWT_SECRET || 'dev-only-jwt-secret-key-must-be-at-least-32-chars!!';
const JWT_ISSUER = __ENV.JWT_ISSUER || 'spill-api';
// How many seeded users (alice, bob, eman, admin, user_00005, ..., user_01000) to load.
export const SAMPLE_USERS = parseInt(__ENV.SAMPLE_USERS || '1000', 10);

function base64url(text) {
  return encoding.b64encode(text, 'rawurl');
}

// Builds an access token the same way internal/auth/tokens.go does (HS256, sub + role + iss + iat + exp).
export function makeToken(userId, role) {
  const now = Math.floor(Date.now() / 1000);
  const header = base64url(JSON.stringify({ alg: 'HS256', typ: 'JWT' }));
  const payload = base64url(
    JSON.stringify({ sub: userId, role: role || 'user', iss: JWT_ISSUER, iat: now, exp: now + 7200 }),
  );
  const signature = crypto.hmac('sha256', JWT_SECRET, header + '.' + payload, 'base64rawurl');
  return header + '.' + payload + '.' + signature;
}

// One API call. Every request is tagged with its endpoint name so k6 reports it separately.
// opts: { endpoint, token, body, root, expect: [status codes], tags: {} }
export function call(method, path, opts) {
  const url = (opts.root ? ROOT_URL : BASE_URL) + path;
  const headers = { Accept: 'application/json' };
  if (opts.body !== undefined) headers['Content-Type'] = 'application/json';
  if (opts.token) headers.Authorization = 'Bearer ' + opts.token;
  const expected = opts.expect || [200];

  const tags = Object.assign({ endpoint: opts.endpoint }, opts.tags || {});
  const res = http.request(method, url, opts.body !== undefined ? JSON.stringify(opts.body) : null, {
    headers: headers,
    tags: tags,
    responseCallback: http.expectedStatuses.apply(null, expected),
  });
  const label = opts.endpoint + ' returns ' + expected.join(' or ');
  const checks = {};
  checks[label] = function (r) {
    return expected.indexOf(r.status) !== -1;
  };
  check(res, checks, { endpoint: opts.endpoint });
  return res;
}

export function json(res) {
  try {
    return res.json();
  } catch (e) {
    return null;
  }
}

// Looks up real seeded users in parallel batches via GET /users/{username}.
// Loads user_00005..user_<N> (plus alice, bob, eman, admin when count >= 4), stopping early if seeded range ends.
export function loadUsers(count) {
  const target = Math.max(2, count || SAMPLE_USERS);
  const usernames = [];
  const fixed = ['alice', 'bob', 'eman', 'admin'];
  for (let i = 5; i <= target; i += 1) {
    usernames.push('user_' + String(i).padStart(5, '0'));
  }
  for (let i = 0; i < fixed.length && usernames.length < target; i += 1) {
    usernames.push(fixed[i]);
  }

  const users = [];
  const batchSize = 50;
  for (let offset = 0; offset < usernames.length; offset += batchSize) {
    const slice = usernames.slice(offset, offset + batchSize);
    const reqs = slice.map(function (uname) {
      return ['GET', BASE_URL + '/users/' + uname, null, { tags: { endpoint: 'setup' } }];
    });
    const responses = http.batch(reqs);
    let foundInBatch = 0;
    for (let j = 0; j < responses.length; j += 1) {
      const res = responses[j];
      if (res.status === 200) {
        const user = json(res);
        if (user && user.id) {
          users.push({ id: user.id, username: user.username, role: user.role || 'user' });
          foundInBatch += 1;
        }
      }
    }
    if (foundInBatch === 0 && offset > 0) {
      break;
    }
  }

  if (users.length < 2) {
    throw new Error(
      'Could not find the seeded users (user_00005, user_00006, ...). Seed the database first: go run ./cmd/seed/main.go -users 1000 -reset',
    );
  }
  return users;
}

// Fetches a pool of seeded post IDs across users in parallel batches during setup().
export function loadSamplePosts(users, maxPosts) {
  const limit = maxPosts || 500;
  const posts = [];
  const batchSize = 25;
  for (let offset = 0; offset < users.length && posts.length < limit; offset += batchSize) {
    const slice = users.slice(offset, offset + batchSize);
    const reqs = slice.map(function (u) {
      return ['GET', BASE_URL + '/users/' + u.id + '/posts?limit=50', null, { tags: { endpoint: 'setup' } }];
    });
    const responses = http.batch(reqs);
    for (let i = 0; i < responses.length && posts.length < limit; i += 1) {
      if (responses[i].status === 200) {
        const body = json(responses[i]);
        if (body && Array.isArray(body.data)) {
          for (let k = 0; k < body.data.length && posts.length < limit; k += 1) {
            const p = body.data[k];
            if (p && p.id) {
              posts.push({ id: p.id, authorId: p.authorId || slice[i].id });
            }
          }
        }
      }
    }
  }
  return posts;
}

// Fetches a pool of seeded comment IDs across sample posts in parallel batches during setup().
export function loadSampleComments(posts, maxComments) {
  const limit = maxComments || 500;
  const comments = [];
  const batchSize = 25;
  for (let offset = 0; offset < posts.length && comments.length < limit; offset += batchSize) {
    const slice = posts.slice(offset, offset + batchSize);
    const reqs = slice.map(function (p) {
      return ['GET', BASE_URL + '/posts/' + p.id + '/comments?limit=50', null, { tags: { endpoint: 'setup' } }];
    });
    const responses = http.batch(reqs);
    for (let i = 0; i < responses.length && comments.length < limit; i += 1) {
      if (responses[i].status === 200) {
        const body = json(responses[i]);
        if (body && Array.isArray(body.data)) {
          for (let k = 0; k < body.data.length && comments.length < limit; k += 1) {
            const c = body.data[k];
            if (c && c.id) {
              comments.push({ id: c.id, postId: slice[i].id, authorId: c.authorId });
            }
          }
        }
      }
    }
  }
  return comments;
}
