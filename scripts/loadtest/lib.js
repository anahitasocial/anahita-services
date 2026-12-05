// What the load test's scripts share: where the server is, the address each
// person seems to come from, and signing in as the web app does.
import http from 'k6/http';
import crypto from 'k6/crypto';
import encoding from 'k6/encoding';

// The server, and Mailpit, where the dev stack's mail goes.
export const API = __ENV.API || 'http://localhost';
export const MAILPIT = __ENV.MAILPIT || 'http://localhost:8025';

// Every account the test makes shares this start and this password.
export const PREFIX = __ENV.PREFIX || 'loadtest';
export const PASSWORD = __ENV.PASSWORD || 'load-test-dev-only-2026';

export const usernameOf = (n) => `${PREFIX}${n}`;
// A hyphen, which Gmail's own addresses never have, so no real mailbox
// could ever be one of these.
export const emailOf = (n) => `${PREFIX}-${n}@gmail.com`;

// The address person n seems to come from: 198.18.0.0/15, kept for
// benchmarks (RFC 2544), one network in 512 for each person in turn, so that
// no network sends more than a few. Sent as X-Forwarded-For, which
// auth-service takes from the proxies it trusts; on the dev stack every hop
// is private, and so trusted.
export const addressOf = (n) => {
  const network = n % 512;
  const host = 1 + Math.floor(n / 512);
  return `198.${18 + Math.floor(network / 256)}.${network % 256}.${host % 255}`;
};

export const from = (n, headers = {}) => ({
  ...headers,
  'X-Forwarded-For': addressOf(n),
});

// A hidden field's value, from a page.
export const field = (body, name) => {
  const match = new RegExp(`name="${name}" value="([^"]*)"`).exec(body || '');
  return match ? match[1].replace(/&amp;/g, '&') : '';
};

// The page's title, after the server's name: what happened.
export const titleOf = (body) => {
  const match = /<title>[^<]*? - ([^<]*)<\/title>/.exec(body || '');
  return match ? match[1].trim() : '';
};

const base64url = (bytes) => encoding.b64encode(bytes, 'rawurl');

// signIn is OAuth with PKCE, as the web app does it: the authorize page, the
// sign-in form, and the code exchanged for a token. Redirects are followed
// by hand, as the last one goes to the web app.
const CLIENT = 'anahita-web';
const REDIRECT = 'http://localhost:3000/oauth/callback';
const SCOPES = 'openid profile email offline_access actors:read actors:write '
  + 'media:read media:write likes:write socialgraph:read socialgraph:write '
  + 'notifications:read';

export const signIn = (n, tags = {}) => {
  const headers = from(n);
  const verifier = base64url(crypto.randomBytes(32));
  const challenge = crypto.sha256(verifier, 'base64rawurl');
  const authorize = `${API}/oauth/authorize?response_type=code&client_id=${CLIENT}`
    + `&redirect_uri=${encodeURIComponent(REDIRECT)}&scope=${encodeURIComponent(SCOPES)}`
    + `&state=x&code_challenge=${challenge}&code_challenge_method=S256`;

  http.get(authorize, { headers, tags: { ...tags, name: 'GET /oauth/authorize' } });
  const login = http.get(`${API}/oauth/login`, { headers, tags: { ...tags, name: 'GET /oauth/login' } });
  const posted = http.post(`${API}/oauth/login`, {
    // The address: a name under 10 letters is refused as an identifier.
    identifier: emailOf(n),
    password: PASSWORD,
    csrf_token: field(login.body, 'csrf_token'),
  }, { headers, redirects: 0, tags: { ...tags, name: 'POST /oauth/login' } });
  if (posted.status >= 400) {
    return null;
  }

  // On to authorize again, which now sends the code to the web app.
  let next = authorize;
  for (let hop = 0; hop < 5; hop += 1) {
    const res = http.get(next, { headers, redirects: 0, tags: { ...tags, name: 'GET /oauth/authorize' } });
    const location = res.headers.Location || '';
    if (location.startsWith(REDIRECT)) {
      const code = /[?&]code=([^&]+)/.exec(location);
      if (!code) {
        return null;
      }
      const token = http.post(`${API}/oauth/token`, {
        grant_type: 'authorization_code',
        client_id: CLIENT,
        code: decodeURIComponent(code[1]),
        redirect_uri: REDIRECT,
        code_verifier: verifier,
      }, { headers, tags: { ...tags, name: 'POST /oauth/token' } });
      return token.status === 200 ? token.json('access_token') : null;
    }
    if (!location) {
      return null;
    }
    next = location.startsWith('http') ? location : `${API}${location}`;
  }
  return null;
};
