// PER-ENDPOINT STRESS TEST: steps up target req/s using open-loop constant-arrival-rate
// over 30s (default) or 60s to find each endpoint's max healthy req/s and crash point.
//
// Run:
//   k6 run -e ENDPOINT=feed stress-endpoint.js
//   k6 run -e ENDPOINT=create_post -e DURATION_SEC=60 -e RPS_STEPS=10,25,50,100,200,400 stress-endpoint.js
import http from 'k6/http';
import exec from 'k6/execution';
import { check } from 'k6';
import { Counter, Rate, Trend } from 'k6/metrics';
import { BASE_URL, ROOT_URL, json, loadSampleComments, loadSamplePosts, loadUsers, makeToken, SAMPLE_USERS } from './common.js';

const ENDPOINT = __ENV.ENDPOINT || 'feed';
const DURATION_SEC = Math.max(6, parseInt(__ENV.DURATION_SEC || '30', 10));

const WRITE_ENDPOINTS = {
  request_code: true,
  verify_wrong: true,
  refresh_no_cookie: true,
  patch_me: true,
  follow: true,
  unfollow: true,
  block_user: true,
  unblock_user: true,
  feedback: true,
  create_post: true,
  update_post: true,
  delete_post: true,
  restore_post: true,
  hide_post: true,
  unhide_post: true,
  repost: true,
  like: true,
  unlike: true,
  share: true,
  create_comment: true,
  delete_comment: true,
  mark_all_read: true,
};

const DEFAULT_READ_STEPS = '50,150,400,800,1500,2500';
const DEFAULT_WRITE_STEPS = '10,25,50,100,250,500';
const rawSteps = __ENV.RPS_STEPS || (WRITE_ENDPOINTS[ENDPOINT] ? DEFAULT_WRITE_STEPS : DEFAULT_READ_STEPS);
const RPS_STEPS = rawSteps
  .split(',')
  .map(function (s) {
    return parseInt(s.trim(), 10);
  })
  .filter(function (n) {
    return !isNaN(n) && n > 0;
  });

if (RPS_STEPS.length === 0) {
  throw new Error('RPS_STEPS must contain at least one positive integer.');
}

const STEP_DURATION_SEC = Math.max(1, Math.floor(DURATION_SEC / RPS_STEPS.length));
const MAX_STEP_RPS = Math.max.apply(null, RPS_STEPS);
const MAX_VUS = parseInt(__ENV.MAX_VUS || String(Math.min(3000, Math.max(200, MAX_STEP_RPS * 2))), 10);
const PREALLOCATED_VUS = Math.min(MAX_VUS, parseInt(__ENV.PREALLOCATED_VUS || String(Math.min(150, MAX_VUS)), 10));
const MAX_ERROR_RATE = parseFloat(__ENV.MAX_ERROR_RATE || '0.01');
const CRASH_ERROR_RATE = parseFloat(__ENV.CRASH_ERROR_RATE || '0.30');
const ABORT_ON_CRASH = (__ENV.ABORT_ON_CRASH || '1') === '1';
const RESULT_FILE = __ENV.RESULT_FILE || '';

// Cumulative non-overlapping iteration offsets per step so destructive endpoints never reuse IDs.
const STEP_OFFSETS = [];
let runningOffset = 0;
for (let i = 0; i < RPS_STEPS.length; i += 1) {
  STEP_OFFSETS.push(runningOffset);
  runningOffset += RPS_STEPS[i] * STEP_DURATION_SEC + 200;
}

const DEFAULT_SLO_MS = parseFloat(__ENV.SLO_P95_MS || (WRITE_ENDPOINTS[ENDPOINT] ? '1000' : '500'));

const ENDPOINT_CONFIG = {
  // System
  root: { needsUsers: false, needsPosts: false, needsComments: false, expect: [200] },
  health: { needsUsers: false, needsPosts: false, needsComments: false, expect: [200] },
  metrics: { needsUsers: false, needsPosts: false, needsComments: false, expect: [200] },
  // Auth
  request_code: { needsUsers: true, needsPosts: false, needsComments: false, expect: [202] },
  verify_wrong: { needsUsers: true, needsPosts: false, needsComments: false, expect: [401, 422] },
  refresh_no_cookie: { needsUsers: false, needsPosts: false, needsComments: false, expect: [401, 422] },
  // Users & Social
  get_profile: { needsUsers: true, needsPosts: false, needsComments: false, expect: [200] },
  get_me: { needsUsers: true, needsPosts: false, needsComments: false, expect: [200] },
  patch_me: { needsUsers: true, needsPosts: false, needsComments: false, expect: [200] },
  followers: { needsUsers: true, needsPosts: false, needsComments: false, expect: [200] },
  following: { needsUsers: true, needsPosts: false, needsComments: false, expect: [200] },
  follow: { needsUsers: true, needsPosts: false, needsComments: false, expect: [200] },
  unfollow: { needsUsers: true, needsPosts: false, needsComments: false, expect: [200] },
  block_user: { needsUsers: true, needsPosts: false, needsComments: false, expect: [200] },
  unblock_user: { needsUsers: true, needsPosts: false, needsComments: false, expect: [200] },
  blocked_list: { needsUsers: true, needsPosts: false, needsComments: false, expect: [200] },
  history: { needsUsers: true, needsPosts: false, needsComments: false, expect: [200] },
  feedback: { needsUsers: true, needsPosts: false, needsComments: false, expect: [201] },
  // Feed & Posts
  feed: { needsUsers: true, needsPosts: false, needsComments: false, expect: [200] },
  user_posts: { needsUsers: true, needsPosts: false, needsComments: false, expect: [200] },
  get_post: { needsUsers: true, needsPosts: true, needsComments: false, expect: [200] },
  create_post: { needsUsers: true, needsPosts: false, needsComments: false, expect: [201] },
  update_post: { needsUsers: true, needsPosts: true, needsComments: false, expect: [200] },
  delete_post: { needsUsers: true, needsPosts: true, needsComments: false, expect: [204] },
  restore_post: { needsUsers: true, needsPosts: true, needsComments: false, expect: [200] },
  hide_post: { needsUsers: true, needsPosts: true, needsComments: false, expect: [204] },
  unhide_post: { needsUsers: true, needsPosts: true, needsComments: false, expect: [204] },
  hidden_posts: { needsUsers: true, needsPosts: false, needsComments: false, expect: [200] },
  deleted_posts: { needsUsers: true, needsPosts: false, needsComments: false, expect: [200] },
  repost: { needsUsers: true, needsPosts: true, needsComments: false, expect: [201] },
  // Interactions & Comments
  like: { needsUsers: true, needsPosts: true, needsComments: false, expect: [200] },
  unlike: { needsUsers: true, needsPosts: true, needsComments: false, expect: [200] },
  share: { needsUsers: true, needsPosts: true, needsComments: false, expect: [201] },
  list_comments: { needsUsers: true, needsPosts: true, needsComments: false, expect: [200] },
  create_comment: { needsUsers: true, needsPosts: true, needsComments: false, expect: [201] },
  delete_comment: { needsUsers: true, needsPosts: true, needsComments: true, expect: [204] },
  // Search
  search_users: { needsUsers: false, needsPosts: false, needsComments: false, expect: [200] },
  search_posts: { needsUsers: false, needsPosts: false, needsComments: false, expect: [200] },
  search_comments: { needsUsers: false, needsPosts: false, needsComments: false, expect: [200] },
  // Notifications
  notifications: { needsUsers: true, needsPosts: false, needsComments: false, expect: [200] },
  unread_count: { needsUsers: true, needsPosts: false, needsComments: false, expect: [200] },
  mark_all_read: { needsUsers: true, needsPosts: false, needsComments: false, expect: [200] },
};

if (!ENDPOINT_CONFIG[ENDPOINT]) {
  throw new Error('Unknown ENDPOINT "' + ENDPOINT + '". Supported: ' + Object.keys(ENDPOINT_CONFIG).join(', '));
}

const stepReqs = [];
const stepFail = [];
const stepCrash = [];
const stepDur = [];
const scenarios = {};
const thresholds = {};

for (let i = 0; i < RPS_STEPS.length; i += 1) {
  const rps = RPS_STEPS[i];
  const scName = 'step_' + i;
  stepReqs.push(new Counter('step_' + i + '_reqs'));
  stepFail.push(new Rate('step_' + i + '_fail'));
  stepCrash.push(new Rate('step_' + i + '_crash'));
  stepDur.push(new Trend('step_' + i + '_duration', true));

  scenarios[scName] = {
    executor: 'constant-arrival-rate',
    rate: rps,
    timeUnit: '1s',
    duration: STEP_DURATION_SEC + 's',
    startTime: i * STEP_DURATION_SEC + 's',
    preAllocatedVUs: Math.min(MAX_VUS, Math.max(10, Math.min(PREALLOCATED_VUS, rps))),
    maxVUs: MAX_VUS,
    gracefulStop: '2s',
    exec: 'runStep',
  };

  thresholds['dropped_iterations{scenario:' + scName + '}'] = ['count>=0'];
  if (ABORT_ON_CRASH) {
    thresholds['step_' + i + '_crash'] = [
      { threshold: 'rate<' + CRASH_ERROR_RATE, abortOnFail: true, delayAbortEval: (i * STEP_DURATION_SEC + 2) + 's' },
    ];
  }
}

export const options = {
  setupTimeout: '180s',
  scenarios: scenarios,
  thresholds: thresholds,
};

export function setup() {
  const cfg = ENDPOINT_CONFIG[ENDPOINT];
  const users = cfg.needsUsers ? loadUsers(SAMPLE_USERS) : [];
  let posts = [];
  let comments = [];

  if (cfg.needsPosts) {
    const postTarget =
      ENDPOINT === 'delete_post' || ENDPOINT === 'restore_post'
        ? Math.max(10000, runningOffset)
        : cfg.needsComments
          ? 3000
          : 1000;
    posts = loadSamplePosts(users, postTarget);
    if (posts.length === 0) {
      throw new Error('No seeded posts found for ENDPOINT=' + ENDPOINT);
    }
  }

  if (ENDPOINT === 'restore_post') {
    const adminToken = makeToken(users[0].id, 'admin');
    const toDelete = posts.slice(0, Math.min(posts.length, runningOffset));
    const batchSize = 50;
    for (let offset = 0; offset < toDelete.length; offset += batchSize) {
      const slice = toDelete.slice(offset, offset + batchSize);
      http.batch(
        slice.map(function (p) {
          return [
            'DELETE',
            BASE_URL + '/posts/' + p.id,
            null,
            { headers: { Authorization: 'Bearer ' + adminToken }, tags: { endpoint: 'setup' } },
          ];
        }),
      );
    }
    posts = toDelete;
  }

  if (cfg.needsComments) {
    comments = loadSampleComments(posts, Math.max(12000, runningOffset));
    if (comments.length === 0) {
      throw new Error('No seeded comments found for ENDPOINT=' + ENDPOINT);
    }
  }

  return { users: users, posts: posts, comments: comments };
}

function buildRequest(data, stepIdx, globalIter) {
  const users = data.users;
  const posts = data.posts;
  const comments = data.comments;
  const uIdx = users.length > 0 ? globalIter % users.length : 0;
  const oIdx = users.length > 1 ? (globalIter + 1 + Math.floor(globalIter / users.length)) % users.length : 0;
  const me = users[uIdx];
  const other = users[oIdx === uIdx && users.length > 1 ? (oIdx + 1) % users.length : oIdx];
  const post = posts.length > 0 ? posts[globalIter % posts.length] : null;
  const comment = comments.length > 0 ? comments[globalIter % comments.length] : null;

  switch (ENDPOINT) {
    case 'root':
      return { method: 'GET', path: '/', root: true };
    case 'health':
      return { method: 'GET', path: '/health', root: true };
    case 'metrics':
      return { method: 'GET', path: '/metrics', root: true };
    case 'request_code':
      return { method: 'POST', path: '/auth/request-code', body: { email: me.username + '@example.com' } };
    case 'verify_wrong':
      return { method: 'POST', path: '/auth/verify', body: { email: me.username + '@example.com', code: '000000' } };
    case 'refresh_no_cookie':
      return { method: 'POST', path: '/auth/refresh', body: {} };
    case 'get_profile':
      return { method: 'GET', path: '/users/' + other.username };
    case 'get_me':
      return { method: 'GET', path: '/me', token: makeToken(me.id) };
    case 'patch_me':
      return {
        method: 'PATCH',
        path: '/me',
        token: makeToken(me.id),
        body: { displayName: 'Stress User ' + (globalIter % 1000), bio: 'k6 stress bio ' + globalIter },
      };
    case 'followers':
      return { method: 'GET', path: '/users/' + other.id + '/followers?limit=20', token: makeToken(me.id) };
    case 'following':
      return { method: 'GET', path: '/users/' + other.id + '/following?limit=20', token: makeToken(me.id) };
    case 'follow':
      return { method: 'PUT', path: '/users/' + other.id + '/follow', token: makeToken(me.id) };
    case 'unfollow':
      return { method: 'DELETE', path: '/users/' + other.id + '/follow', token: makeToken(me.id) };
    case 'block_user':
      return { method: 'PUT', path: '/users/' + other.id + '/block', token: makeToken(me.id) };
    case 'unblock_user':
      return { method: 'DELETE', path: '/users/' + other.id + '/block', token: makeToken(me.id) };
    case 'blocked_list':
      return { method: 'GET', path: '/me/blocks?limit=20', token: makeToken(me.id) };
    case 'history':
      return { method: 'GET', path: '/me/history?limit=20', token: makeToken(me.id) };
    case 'feedback':
      return {
        method: 'POST',
        path: '/feedback',
        token: makeToken(me.id),
        body: { category: 'k6-stress', message: 'Stress feedback #' + globalIter },
      };
    case 'feed':
      return { method: 'GET', path: '/feed?limit=20', token: makeToken(me.id) };
    case 'user_posts':
      return { method: 'GET', path: '/users/' + other.id + '/posts?limit=20' };
    case 'get_post':
      return { method: 'GET', path: '/posts/' + post.id };
    case 'create_post':
      return {
        method: 'POST',
        path: '/posts',
        token: makeToken(me.id),
        body: { body: 'k6 stress post s' + stepIdx + '-i' + globalIter },
      };
    case 'update_post':
      return {
        method: 'PATCH',
        path: '/posts/' + post.id,
        token: makeToken(me.id, 'admin'),
        body: { body: 'k6 updated post #' + globalIter },
      };
    case 'delete_post':
      return { method: 'DELETE', path: '/posts/' + post.id, token: makeToken(me.id, 'admin') };
    case 'restore_post':
      return { method: 'POST', path: '/posts/' + post.id + '/restore', token: makeToken(me.id, 'admin'), body: {} };
    case 'hide_post':
      return { method: 'POST', path: '/posts/' + post.id + '/hide', token: makeToken(me.id), body: {} };
    case 'unhide_post':
      return { method: 'DELETE', path: '/posts/' + post.id + '/hide', token: makeToken(me.id) };
    case 'hidden_posts':
      return { method: 'GET', path: '/me/hidden-posts?limit=20', token: makeToken(me.id) };
    case 'deleted_posts':
      return { method: 'GET', path: '/me/deleted-posts?limit=20', token: makeToken(me.id) };
    case 'repost':
      return { method: 'POST', path: '/posts/' + post.id + '/repost', token: makeToken(me.id), body: {} };
    case 'like':
      return { method: 'PUT', path: '/posts/' + post.id + '/like', token: makeToken(me.id) };
    case 'unlike':
      return { method: 'DELETE', path: '/posts/' + post.id + '/like', token: makeToken(me.id) };
    case 'share':
      return {
        method: 'POST',
        path: '/posts/' + post.id + '/share',
        token: makeToken(me.id),
        body: { quote: 'k6 stress share #' + (globalIter % 100) },
      };
    case 'list_comments':
      return { method: 'GET', path: '/posts/' + post.id + '/comments?limit=20' };
    case 'create_comment':
      return {
        method: 'POST',
        path: '/posts/' + post.id + '/comments',
        token: makeToken(me.id),
        body: { body: 'k6 stress comment #' + globalIter },
      };
    case 'delete_comment':
      return { method: 'DELETE', path: '/comments/' + comment.id, token: makeToken(me.id, 'admin') };
    case 'search_users':
      return { method: 'GET', path: '/search?q=user_00&type=users&limit=20' };
    case 'search_posts':
      return { method: 'GET', path: '/search?q=pagination&type=posts&limit=20' };
    case 'search_comments':
      return { method: 'GET', path: '/search?q=verified&type=comments&limit=20' };
    case 'notifications':
      return { method: 'GET', path: '/notifications?limit=20', token: makeToken(me.id) };
    case 'unread_count':
      return { method: 'GET', path: '/notifications/unread-count', token: makeToken(me.id) };
    case 'mark_all_read':
      return { method: 'POST', path: '/notifications/mark-all-read', token: makeToken(me.id), body: {} };
    default:
      throw new Error('Unhandled ENDPOINT: ' + ENDPOINT);
  }
}

export function runStep(data) {
  const scName = exec.scenario.name;
  const stepIdx = parseInt(scName.replace('step_', ''), 10);
  // Cumulative non-overlapping offset across steps prevents reusing destructive IDs across steps.
  const globalIter = STEP_OFFSETS[stepIdx] + exec.scenario.iterationInTest;
  const cfg = ENDPOINT_CONFIG[ENDPOINT];
  const reqSpec = buildRequest(data, stepIdx, globalIter);

  const url = (reqSpec.root ? ROOT_URL : BASE_URL) + reqSpec.path;
  const headers = { Accept: 'application/json' };
  if (reqSpec.body !== undefined) headers['Content-Type'] = 'application/json';
  if (reqSpec.token) headers.Authorization = 'Bearer ' + reqSpec.token;

  const res = http.request(
    reqSpec.method,
    url,
    reqSpec.body !== undefined ? JSON.stringify(reqSpec.body) : null,
    {
      headers: headers,
      tags: { endpoint: ENDPOINT, step: String(RPS_STEPS[stepIdx]) },
      responseCallback: http.expectedStatuses.apply(null, cfg.expect),
      timeout: '15s',
    },
  );

  const ok = cfg.expect.indexOf(res.status) !== -1;
  const crashed = res.status === 0 || res.status >= 500;

  stepReqs[stepIdx].add(1);
  stepFail[stepIdx].add(ok ? 0 : 1);
  stepCrash[stepIdx].add(crashed ? 1 : 0);
  stepDur[stepIdx].add(res.timings.duration);

  const checks = {};
  checks[ENDPOINT + ' returns ' + cfg.expect.join(' or ')] = function () {
    return ok;
  };
  check(res, checks, { endpoint: ENDPOINT });
}

function metricNum(metrics, key, prop) {
  if (!metrics[key] || !metrics[key].values) return 0;
  const v = metrics[key].values[prop];
  return typeof v === 'number' ? v : 0;
}

export function handleSummary(data) {
  const metrics = data.metrics || {};
  const stepsSummary = [];
  let maxHealthyRps = 0;
  let maxHealthyStep = null;
  let breakingRps = null;
  let crashRps = null;

  for (let i = 0; i < RPS_STEPS.length; i += 1) {
    const targetRps = RPS_STEPS[i];
    const reqs = metricNum(metrics, 'step_' + i + '_reqs', 'count');
    const failRate = metricNum(metrics, 'step_' + i + '_fail', 'rate');
    const crashRate = metricNum(metrics, 'step_' + i + '_crash', 'rate');
    const p50 = metricNum(metrics, 'step_' + i + '_duration', 'med');
    const p95 = metricNum(metrics, 'step_' + i + '_duration', 'p(95)');
    const avg = metricNum(metrics, 'step_' + i + '_duration', 'avg');
    const max = metricNum(metrics, 'step_' + i + '_duration', 'max');
    const dropped = metricNum(metrics, 'dropped_iterations{scenario:step_' + i + '}', 'count');
    const actualRps = STEP_DURATION_SEC > 0 ? reqs / STEP_DURATION_SEC : 0;
    const ran = reqs > 0 || dropped > 0;

    const healthy =
      ran &&
      failRate <= MAX_ERROR_RATE &&
      crashRate === 0 &&
      p95 <= DEFAULT_SLO_MS &&
      actualRps >= targetRps * 0.85 &&
      dropped <= Math.max(2, targetRps * STEP_DURATION_SEC * 0.05);

    const crashed = ran && (crashRate >= 0.05 || (reqs === 0 && dropped > 0));

    if (ran && healthy && breakingRps === null) {
      maxHealthyRps = targetRps;
      maxHealthyStep = {
        target_rps: targetRps,
        actual_rps: Number(actualRps.toFixed(2)),
        med_ms: Number(p50.toFixed(2)),
        p95_ms: Number(p95.toFixed(2)),
        max_ms: Number(max.toFixed(2)),
        fail_rate: Number(failRate.toFixed(4)),
      };
    } else if (ran && !healthy && breakingRps === null) {
      breakingRps = targetRps;
    }
    if (crashed && crashRps === null) {
      crashRps = targetRps;
    }

    stepsSummary.push({
      step: i,
      target_rps: targetRps,
      duration_sec: STEP_DURATION_SEC,
      ran: ran,
      requests: reqs,
      actual_rps: Number(actualRps.toFixed(2)),
      dropped_iterations: dropped,
      fail_rate: Number(failRate.toFixed(4)),
      crash_rate: Number(crashRate.toFixed(4)),
      avg_ms: Number(avg.toFixed(2)),
      med_ms: Number(p50.toFixed(2)),
      p95_ms: Number(p95.toFixed(2)),
      max_ms: Number(max.toFixed(2)),
      healthy: healthy,
      crashed: crashed,
    });
  }

  const report = {
    endpoint: ENDPOINT,
    duration_sec: DURATION_SEC,
    step_duration_sec: STEP_DURATION_SEC,
    slo_p95_ms: DEFAULT_SLO_MS,
    max_error_rate: MAX_ERROR_RATE,
    max_healthy_rps: maxHealthyRps,
    max_healthy_details: maxHealthyStep,
    breaking_rps: breakingRps,
    crash_rps: crashRps,
    total_requests: metricNum(metrics, 'http_reqs', 'count'),
    total_failed_rate: Number(metricNum(metrics, 'http_req_failed', 'rate').toFixed(4)),
    steps: stepsSummary,
  };

  const lines = [
    '',
    '=== Endpoint Stress Summary: ' + ENDPOINT + ' (' + DURATION_SEC + 's) ===',
    'SLO: p(95) <= ' + DEFAULT_SLO_MS + 'ms, error <= ' + (MAX_ERROR_RATE * 100).toFixed(1) + '%',
    'Max Healthy RPS : ' + maxHealthyRps + (maxHealthyStep ? ' (actual ' + maxHealthyStep.actual_rps + ' req/s, p95=' + maxHealthyStep.p95_ms + 'ms)' : ''),
    'Breaking RPS    : ' + (breakingRps !== null ? breakingRps : 'not reached (<= ' + MAX_STEP_RPS + ')'),
    'Crash RPS       : ' + (crashRps !== null ? crashRps : 'not reached (<= ' + MAX_STEP_RPS + ')'),
    '',
    'Step | Target | Actual | Reqs  | Drops | Err%   | Crash% | p95(ms) | Status',
    '-----+--------+--------+-------+-------+--------+--------+---------+--------',
  ];

  for (let i = 0; i < stepsSummary.length; i += 1) {
    const s = stepsSummary[i];
    const st = !s.ran ? 'SKIPPED' : s.crashed ? 'CRASH' : s.healthy ? 'OK' : 'DEGRADED';
    lines.push(
      String(s.step).padStart(4) + ' | ' +
      String(s.target_rps).padStart(6) + ' | ' +
      String(s.actual_rps).padStart(6) + ' | ' +
      String(s.requests).padStart(5) + ' | ' +
      String(s.dropped_iterations).padStart(5) + ' | ' +
      (s.fail_rate * 100).toFixed(2).padStart(6) + ' | ' +
      (s.crash_rate * 100).toFixed(2).padStart(6) + ' | ' +
      String(s.p95_ms).padStart(7) + ' | ' +
      st,
    );
  }
  lines.push('');

  const out = { stdout: lines.join('\n') };
  if (RESULT_FILE) {
    out[RESULT_FILE] = JSON.stringify(report, null, 2);
  }
  return out;
}
