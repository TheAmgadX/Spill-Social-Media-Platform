// LOAD TEST: many users at the same time (90% readers, 10% writers), ramping up to PEAK users.
// Run:  k6 run --summary-export=load-results.json load.js            (PEAK=100 by default)
//       k6 run -e PEAK=1000 load.js                                    (1000 concurrent users simulation)
//       k6 run -e PEAK=200 load.js                                     (medium)
//       k6 run -e PEAK=20 load.js                                      (light, for a first try)
import { sleep } from 'k6';
import { call, json, loadSamplePosts, loadUsers, makeToken, SAMPLE_USERS } from './common.js';

const PEAK = parseInt(__ENV.PEAK || '100', 10);
const WRITER_SHARE = parseFloat(__ENV.WRITER_SHARE || '0.1');
const HOLD_DURATION = __ENV.HOLD_DURATION || '2m';
const RAMP_STEP = __ENV.RAMP_STEP || '30s';
const RAMP_PEAK = __ENV.RAMP_PEAK || '1m';

function stages(peak) {
  const p = Math.max(1, peak);
  return [
    { duration: RAMP_STEP, target: Math.max(1, Math.ceil(p * 0.25)) },
    { duration: RAMP_PEAK, target: Math.max(1, Math.ceil(p * 0.5)) },
    { duration: RAMP_PEAK, target: p },
    { duration: HOLD_DURATION, target: p },
    { duration: RAMP_STEP, target: 0 },
  ];
}

export const options = {
  setupTimeout: '120s',
  scenarios: {
    readers: { executor: 'ramping-vus', startVUs: 0, stages: stages(Math.ceil(PEAK * (1 - WRITER_SHARE))), gracefulRampDown: '10s', exec: 'readers' },
    writers: { executor: 'ramping-vus', startVUs: 0, stages: stages(Math.max(1, Math.floor(PEAK * WRITER_SHARE))), gracefulRampDown: '10s', exec: 'writers' },
  },
  thresholds: {
    http_req_failed: ['rate<0.01'],
    checks: ['rate>0.99'],
    http_req_duration: ['p(95)<1000'],
    'http_req_duration{endpoint:feed}': ['p(95)<800'],
    'http_req_duration{endpoint:get_profile}': ['p(95)<500'],
    'http_req_duration{endpoint:user_posts}': ['p(95)<800'],
    'http_req_duration{endpoint:get_post}': ['p(95)<500'],
    'http_req_duration{endpoint:list_comments}': ['p(95)<800'],
    'http_req_duration{endpoint:followers}': ['p(95)<800'],
    'http_req_duration{endpoint:following}': ['p(95)<800'],
    'http_req_duration{endpoint:notifications}': ['p(95)<800'],
    'http_req_duration{endpoint:unread_count}': ['p(95)<500'],
    'http_req_duration{endpoint:search_users}': ['p(95)<1000'],
    'http_req_duration{endpoint:search_posts}': ['p(95)<1000'],
    'http_req_duration{endpoint:create_post}': ['p(95)<1000'],
    'http_req_duration{endpoint:like}': ['p(95)<800'],
    'http_req_duration{endpoint:create_comment}': ['p(95)<1000'],
    'http_req_duration{endpoint:share}': ['p(95)<1000'],
  },
};

export function setup() {
  const users = loadUsers(SAMPLE_USERS);
  const posts = loadSamplePosts(users, 400);
  return { users: users, posts: posts };
}

function pick(list) {
  return list[Math.floor(Math.random() * list.length)];
}

export function readers(data) {
  const users = data.users;
  const me = users[(__VU + __ITER) % users.length];
  const other = pick(users);
  const token = makeToken(me.id);
  const roll = Math.random();

  if (roll > 0.92) {
    const list = pick([
      ['history', '/me/history?limit=20'],
      ['hidden_posts', '/me/hidden-posts?limit=20'],
      ['deleted_posts', '/me/deleted-posts?limit=20'],
      ['blocked_list', '/me/blocks?limit=20'],
    ]);
    call('GET', list[1], { endpoint: list[0], token: token });
  } else if (roll > 0.85) {
    call('GET', '/notifications/unread-count', { endpoint: 'unread_count', token: token });
    call('GET', '/notifications?limit=20', { endpoint: 'notifications', token: token });
  } else if (roll < 0.35) {
    call('GET', '/feed?limit=20', { endpoint: 'feed', token: token });
  } else if (roll < 0.55) {
    call('GET', '/users/' + other.username, { endpoint: 'get_profile' });
    call('GET', '/users/' + other.id + '/posts?limit=20', { endpoint: 'user_posts' });
  } else if (roll < 0.7) {
    const type = pick(['users', 'posts', 'comments']);
    const q = type === 'users' ? 'user_00' : type === 'posts' ? 'pagination' : 'verified';
    call('GET', '/search?q=' + q + '&type=' + type + '&limit=20', { endpoint: 'search_' + type });
  } else if (roll < 0.85) {
    let targetPost = data.posts.length > 0 ? pick(data.posts) : null;
    if (!targetPost) {
      const feed = json(call('GET', '/feed?limit=20', { endpoint: 'feed', token: token }));
      if (feed && feed.data && feed.data.length > 0) {
        targetPost = pick(feed.data);
      }
    }
    if (targetPost) {
      call('GET', '/posts/' + targetPost.id, { endpoint: 'get_post' });
      call('GET', '/posts/' + targetPost.id + '/comments?limit=20', { endpoint: 'list_comments' });
    }
  } else {
    call('GET', '/users/' + other.id + '/followers?limit=20', { endpoint: 'followers', token: token });
    call('GET', '/users/' + other.id + '/following?limit=20', { endpoint: 'following', token: token });
  }
  sleep(0.5 + Math.random());
}

export function writers(data) {
  const users = data.users;
  const me = users[(__VU + __ITER) % users.length];
  const other = users[(__VU + __ITER + 1) % users.length];
  const token = makeToken(me.id);

  const post = json(call('POST', '/posts', { endpoint: 'create_post', token: token, body: { body: 'k6 load post ' + __VU + '-' + __ITER }, expect: [201] }));
  if (post && post.id) {
    call('PUT', '/posts/' + post.id + '/like', { endpoint: 'like', token: token });
    const comment = json(call('POST', '/posts/' + post.id + '/comments', { endpoint: 'create_comment', token: token, body: { body: 'k6 load comment' }, expect: [201] }));
    if (Math.random() < 0.3) {
      call('POST', '/posts/' + post.id + '/share', { endpoint: 'share', token: token, body: { quote: 'k6 load share' }, expect: [201] });
    }
    if (Math.random() < 0.2) {
      call('PUT', '/users/' + other.id + '/follow', { endpoint: 'follow', token: token });
      call('DELETE', '/users/' + other.id + '/follow', { endpoint: 'unfollow', token: token });
    }
    if (Math.random() < 0.3) {
      call('POST', '/posts/' + post.id + '/hide', { endpoint: 'hide_post', token: token, body: {}, expect: [204] });
      call('DELETE', '/posts/' + post.id + '/hide', { endpoint: 'unhide_post', token: token, expect: [204] });
    }
    if (Math.random() < 0.3) {
      call('POST', '/posts/' + post.id + '/repost', { endpoint: 'repost', token: token, body: {}, expect: [201] });
      call('DELETE', '/posts/' + post.id + '/repost', { endpoint: 'unrepost', token: token, expect: [204] });
    }
    if (comment && comment.id) {
      call('DELETE', '/comments/' + comment.id, { endpoint: 'delete_comment', token: token, expect: [204] });
    }
    call('DELETE', '/posts/' + post.id, { endpoint: 'delete_post', token: token, expect: [204] });
  }
  if (Math.random() < 0.1) {
    call('POST', '/feedback', { endpoint: 'feedback', token: token, body: { category: 'k6', message: 'Load test feedback' }, expect: [201] });
  }
  sleep(1 + Math.random());
}
