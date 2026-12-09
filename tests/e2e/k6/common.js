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
// How many seeded users (user_00005, user_00006, ...) the test logs in as.
export const SAMPLE_USERS = parseInt(__ENV.SAMPLE_USERS || '60', 10);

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
// opts: { endpoint, token, body, root, expect: [status codes] }
export function call(method, path, opts) {
  const url = (opts.root ? ROOT_URL : BASE_URL) + path;
  const headers = { Accept: 'application/json' };
  if (opts.body !== undefined) headers['Content-Type'] = 'application/json';
  if (opts.token) headers.Authorization = 'Bearer ' + opts.token;
  const expected = opts.expect || [200];

  const res = http.request(method, url, opts.body !== undefined ? JSON.stringify(opts.body) : null, {
    headers: headers,
    tags: { endpoint: opts.endpoint },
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

// Looks up real user ids through the public profile endpoint (usernames are user_00005, user_00006, ...).
export function loadUsers(count) {
  const users = [];
  for (let i = 0; i < count; i += 1) {
    const username = 'user_' + String(5 + i).padStart(5, '0');
    const res = http.get(BASE_URL + '/users/' + username, { tags: { endpoint: 'setup' } });
    if (res.status === 200) {
      const user = res.json();
      users.push({ id: user.id, username: user.username });
    }
  }
  if (users.length < 2) {
    throw new Error(
      'Could not find the seeded users (user_00005, user_00006, ...). Seed the database first: go run ./cmd/seed/main.go -users 1000 -reset',
    );
  }
  return users;
}
