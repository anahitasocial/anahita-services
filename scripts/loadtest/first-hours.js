// The first hours of many new people (roadmap row 190): each signs in as
// the web app does, follows a few of the others, then reads the home feed
// and the bell, opens the notifications and now and then posts. Dev stack
// only. See docs/load-test.md.
//
//   PEOPLE    a JSON file of [number, profile id], one for each account
//             the sign-up test made (people.json)
//   VUS       how many people at once (300)
//   DURATION  how long they stay (15m), arriving over the first 2 minutes
//   FOLLOWS   how many others each follows (10)
import http from 'k6/http';
import exec from 'k6/execution';
import { check, fail, sleep } from 'k6';
import { SharedArray } from 'k6/data';
import { Counter } from 'k6/metrics';
import { API, from, signIn } from './lib.js';

const people = new SharedArray('people', () => JSON.parse(open(__ENV.PEOPLE || './people.json')));
const VUS = Number(__ENV.VUS || 300);
const FOLLOWS = Number(__ENV.FOLLOWS || 10);

export const options = {
  scenarios: {
    firstHours: {
      executor: 'ramping-vus',
      startVUs: 0,
      stages: [
        { duration: '2m', target: VUS },
        { duration: __ENV.DURATION || '13m', target: VUS },
      ],
      gracefulRampDown: '30s',
    },
  },
  thresholds: {
    'http_req_duration{name:GET /feeds/leaders/}': ['p(95)<300'],
    'http_req_duration{name:GET /notifications/}': ['p(95)<300'],
    'http_req_duration{name:GET /notifications/unread-count}': ['p(95)<300'],
    'http_req_duration{name:POST /socialgraph/:id/followers/:viewer}': ['p(95)<1000'],
    'http_req_duration{name:POST /notes/:owner_id/}': ['p(95)<1000'],
    'http_req_failed': ['rate<0.001'],
  },
};

const signInFailed = new Counter('sign_in_failed');

// Each person's own, kept from one round to the next.
let me = null;

const begin = () => {
  if (exec.vu.idInTest > people.length) {
    fail(`only ${people.length} people for ${VUS} at once`);
  }
  const [n, id] = people[exec.vu.idInTest - 1];
  const token = signIn(n);
  if (!token) {
    signInFailed.add(1);
    return null;
  }
  const headers = from(n, { Authorization: `Bearer ${token}` });
  const person = { n, id, headers };

  http.get(`${API}/oauth/userinfo`, { headers, tags: { name: 'GET /oauth/userinfo' } });

  // A few of the others, as somebody new finds people they know.
  for (let i = 0; i < FOLLOWS; i += 1) {
    const [, other] = people[Math.floor(Math.random() * people.length)];
    if (other !== id) {
      const res = http.post(`${API}/socialgraph/${other}/followers/${id}`, null, {
        headers, tags: { name: 'POST /socialgraph/:id/followers/:viewer' },
      });
      // Following somebody twice is refused, and is not a failure here.
      check(res, { 'followed': (r) => r.status < 300 || r.status === 409 });
    }
    sleep(1 + Math.random() * 2);
  }
  return person;
};

export default function () {
  if (!me) {
    me = begin();
    if (!me) {
      sleep(30);
      return;
    }
  }
  const { headers, id } = me;

  http.get(`${API}/feeds/leaders/?limit=20`, { headers, tags: { name: 'GET /feeds/leaders/' } });
  http.get(`${API}/notifications/unread-count`, {
    headers, tags: { name: 'GET /notifications/unread-count' },
  });
  if (Math.random() < 0.2) {
    http.get(`${API}/notifications/?limit=20`, { headers, tags: { name: 'GET /notifications/' } });
  }
  if (Math.random() < 0.1) {
    const res = http.post(`${API}/notes/${id}/`, {
      content: `Hello from the load test, round ${exec.vu.iterationInScenario}.`,
      access: 'registered',
    }, { headers, tags: { name: 'POST /notes/:owner_id/' } });
    check(res, { 'posted': (r) => r.status < 300 });
  }

  // Reading what came, before looking again.
  sleep(10 + Math.random() * 20);
}
