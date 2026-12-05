// Sign-ups when many come at once (roadmap row 190): people arriving at a
// steady rate, each through the real form, from an address of their own,
// with the code from their mail. Dev stack only: it reads the codes from
// Mailpit. See docs/load-test.md.
//
//   RATE      sign-ups an hour (2000)
//   DURATION  how long (1h)
//   FIRST     the number the first person is given (0)
import http from 'k6/http';
import exec from 'k6/execution';
import { sleep } from 'k6';
import { Counter, Trend } from 'k6/metrics';
import {
  API, MAILPIT, PASSWORD, emailOf, field, from, titleOf, usernameOf,
} from './lib.js';

const RATE = Number(__ENV.RATE || 2000);
const FIRST = Number(__ENV.FIRST || 0);

export const options = {
  scenarios: {
    signups: {
      executor: 'constant-arrival-rate',
      rate: RATE,
      timeUnit: '1h',
      duration: __ENV.DURATION || '1h',
      preAllocatedVUs: 20,
      maxVUs: 200,
    },
  },
  thresholds: {
    // A read in 300 ms, a write in a second, for 95 in 100 (as row 141).
    'http_req_duration{name:GET /signup}': ['p(95)<300'],
    'http_req_duration{name:POST /signup}': ['p(95)<1000'],
    'http_req_duration{name:POST /signup/confirm}': ['p(95)<1000'],
    'http_req_failed': ['rate<0.001'],
  },
};

// What became of each sign-up, by the page it ended on.
const outcomes = {
  account: new Counter('signup_account'),
  queued: new Counter('signup_queued'),
  refused: new Counter('signup_refused'),
  noCode: new Counter('signup_no_code'),
  other: new Counter('signup_other'),
};
// From pressing Sign up to the code arriving in Mailpit.
const mailWait = new Trend('signup_mail_wait', true);

// The code mailed to person n. The dev stack sends every mail to the
// developer, with the address it was for in the subject.
const codeFor = (n) => {
  const query = encodeURIComponent(`subject:"${emailOf(n)}]"`);
  for (let tries = 0; tries < 30; tries += 1) {
    const res = http.get(`${MAILPIT}/api/v1/search?query=${query}&limit=1`, {
      tags: { name: 'mailpit' },
    });
    if (res.status === 200) {
      const message = (res.json('messages') || [])[0];
      const code = message && /(\d{6}) is your/.exec(message.Subject);
      if (code) {
        return code[1];
      }
    }
    sleep(1);
  }
  return null;
};

export function setup() {
  // Nothing is run unless the server mails its codes to Mailpit: no code
  // must ever go to a real mailbox.
  const res = http.get(`${MAILPIT}/api/v1/messages?limit=1`);
  if (res.status !== 200) {
    exec.test.abort(`Mailpit is not at ${MAILPIT}`);
  }
  if (http.get(`${API}/signup`).status !== 200) {
    exec.test.abort(`no sign-up form at ${API}/signup`);
  }
}

export default function () {
  const n = FIRST + exec.scenario.iterationInTest;
  const headers = from(n);

  const form = http.get(`${API}/signup`, { headers, tags: { name: 'GET /signup' } });
  const ticked = [...form.body.matchAll(/name="rules_ticked" value="(\d+)"/g)]
    .map((m) => `rules_ticked=${m[1]}`);

  // A person takes longer than two seconds to fill the form in.
  sleep(3 + Math.random() * 5);

  const body = [
    `csrf_token=${encodeURIComponent(field(form.body, 'csrf_token'))}`,
    `rules_version=${encodeURIComponent(field(form.body, 'rules_version'))}`,
    ...ticked,
    `username=${usernameOf(n)}`,
    `email=${encodeURIComponent(emailOf(n))}`,
    `password=${encodeURIComponent(PASSWORD)}`,
    'company_role=',
  ].join('&');
  const pressed = Date.now();
  const sent = http.post(`${API}/signup`, body, {
    headers: { ...headers, 'Content-Type': 'application/x-www-form-urlencoded' },
    tags: { name: 'POST /signup' },
  });
  if (titleOf(sent.body) !== 'Confirm your email') {
    outcomes.refused.add(1, { page: titleOf(sent.body) || String(sent.status) });
    return;
  }

  const code = codeFor(n);
  if (!code) {
    outcomes.noCode.add(1);
    if (n === FIRST) {
      exec.test.abort('the first code never reached Mailpit');
    }
    return;
  }
  mailWait.add(Date.now() - pressed);

  // Reading the mail and typing six digits.
  sleep(5 + Math.random() * 10);

  const confirmed = http.post(`${API}/signup/confirm`, {
    code,
    csrf_token: field(sent.body, 'csrf_token'),
  }, { headers, tags: { name: 'POST /signup/confirm' } });

  const title = titleOf(confirmed.body);
  if (title === 'Email confirmed') {
    outcomes.account.add(1);
  } else if (title === 'Request received') {
    outcomes.queued.add(1);
  } else {
    outcomes.other.add(1, { page: title || String(confirmed.status) });
  }
}
