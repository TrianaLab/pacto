import { test, expect, type Page } from '@playwright/test';
import { openFold } from './serviceFolds';
import AxeBuilder from '@axe-core/playwright';
import { settle } from './ready';
import { DOC_ORIGIN } from './ports';

// Delivery views in a real browser, over the built WASM demo.
//
// The offline `pacto doc` export serves no delivery, and the first test proves the
// views stay out of sight there. The demo itself simulates delivery (the payments
// story, demo-delivery.spec.ts); every other test here wraps the
// engine's serve function (the one seam every API call passes, see swr.spec.ts) with a
// small delivery backend that behaves like the dashboard's: who the caller is comes from
// a persona, its Stage asks for a sign-in in the last ten minutes and only the named
// team may decide. A mutating call without the session's X-Pacto-CSRF token is refused,
// as the real guard does. The sign-in itself is a stand-in identity provider at
// /auth/login that dates the next session now and sends the browser back, exactly like
// the real redirect does.

const T = 30_000;

// One worker for the file: each test boots its own wasm engine, and nine at once on one
// machine starve each other into blank pages that prove nothing about delivery.
test.describe.configure({ mode: 'default' });

type Persona = 'carol' | 'alice' | 'dana' | 'robot' | 'local' | 'signed-out' | 'token' | 'person-token';

function installDelivery(persona: Persona): void {
  interface ServeResult { status: number; body: string; contentType: string }
  type Serve = (method: string, path: string, body: string | null, headers?: Record<string, string>) => Promise<ServeResult>;
  let real: Serve | null = null;
  const json = (status: number, v: unknown): ServeResult => ({ status, body: JSON.stringify(v), contentType: 'application/json' });
  const S = sessionStorage;
  // A person's token session signed in a moment ago, so its sign-in is fresh.
  const fresh = () => S.getItem('mock.fresh') === '1' || persona === 'person-token';
  const decided = () => S.getItem('mock.decided');
  const D1 = 'sha256:' + '1'.repeat(64);
  const D2 = 'sha256:' + '2'.repeat(64);
  // The promoter checked each Stage's applier a moment ago.
  const now = () => new Date().toISOString().replace(/\.\d+Z$/, 'Z');
  // A fresh sign-in is dated when it came back; every other one long ago.
  const signedAt = fresh() ? S.getItem('mock.fresh.at')! : '1792560000';
  const callers: Record<string, unknown> = {
    carol: { user: 'https://idp#carol', class: 'human', groups: ['team-checkout', 'system:authenticated'], authTime: signedAt },
    alice: { user: 'https://idp#alice', class: 'human', groups: ['team-payments'], authTime: '1792560000' },
    // dana is in no team, signed in a moment ago, on a cluster where owner teams do not
    // narrow who may answer: the decision is hers if she may update the workload.
    dana: { user: 'https://idp#dana', class: 'human', groups: ['system:authenticated'], authTime: String(Math.floor(Date.now() / 1000)) },
    robot: { user: 'https://idp#robot', class: 'agent', groups: ['pacto:agents'] },
    local: { user: 'kind-admin', class: 'human', groups: ['system:masters'] },
    // A sign-in link's ServiceAccount, and a person who pasted their own token.
    token: { user: 'system:serviceaccount:shop:viewer', class: 'agent', groups: ['system:serviceaccounts'] },
    'person-token': { user: 'https://idp#pat', class: 'human', groups: ['team-checkout'], authTime: String(Math.floor(Date.now() / 1000)) },
  };
  const tokenPersona = persona === 'token' || persona === 'person-token';
  // A token persona is signed out until the stand-in /auth/token accepted a token.
  // mock.ended: the session ended (expired, or signed out in another tab) while a page was open.
  const signedOut = () => persona === 'signed-out' || S.getItem('mock.ended') === '1' || (tokenPersona && !document.cookie.includes('mock-token=1'));
  const caller = callers[persona] as { groups: string[]; class: string } | undefined;
  const mayDecide = persona === 'carol' || persona === 'dana' || persona === 'person-token';
  const listing = { asOf: '2026-10-21T10:00:00Z', completeness: 'complete' };
  const plan = { intentDigest: 'sha256:intent', type: 'delivery.pacto.trianalab.io/promote', from: D1, to: D2, predicted: 'Held',
    question: 'payments 2.0.0 removes a field checkout reads. Ship it?',
    floor: { human: true, decision: 'approve', owners: ['team-checkout'], consumers: ['checkout'] },
    verdicts: [{ gate: 'pacto.diff', phase: 'pre', result: 'Unknown', citation: { classification: 'BREAKING' } }],
    order: { moveFirst: [{ service: 'checkout', version: '3.0.0', accepts: '^1.4.0', stage: { namespace: 'prod', name: 'checkout-prod' },
      candidate: { digest: 'sha256:' + '3'.repeat(64), version: '3.1.0', accepts: '>=1.4.0 <3.0.0', verifiedOn: { namespace: 'test', name: 'checkout-test' } },
      // What moveFirstMessage writes, full digest included, so the narrow check below covers it.
      message: 'checkout 3.0.0 runs in prod and accepts payments ^1.4.0, not 2.0.0. checkout 3.1.0 (sha256:333333333333) accepts it (>=1.4.0 <3.0.0) ' +
        'and was verified on test/checkout-test. Ship checkout first: promote sha256:' + '3'.repeat(64) + ' on Stage prod/checkout-prod.' }],
    unknown: ['the operational graph is partial (unresolved-reference)'] } };
  // A held change names its intent record; the local command still uses the kubeconfig.
  const intentRef = 'registry.example/records@sha256:' + '8'.repeat(64);
  const op = () => ({
    metadata: { name: 'op1', namespace: 'prod' },
    spec: { type: 'delivery.pacto.trianalab.io/promote', stage: 'payments-prod', facet: 'pointer', actor: { user: 'system:serviceaccount:agents:release-bot' }, params: { from: D1, to: D2 } },
    status: decided()
      ? { phase: 'Running', plan, approvals: [{ name: decided(), by: 'https://idp#carol', decision: 'approve', authTime: '1792560000' }] }
      : { phase: 'Held', reason: 'ApprovalRequired', question: plan.question, plan, times: { admitted: '2026-10-21T10:00:00Z' },
        intentRecord: { digest: 'sha256:' + '9'.repeat(64), ref: intentRef } },
  });

  const delivery = (method: string, route: string, body: string | null = null): ServeResult => {
    if (route === '/api/session') {
      if (tokenPersona) {
        return json(200, { mode: 'shared', login: false, tokenLogin: true, signedIn: !signedOut(),
          ...(signedOut() ? {} : { method: 'token', csrf: 't', ...(caller as object) }) });
      }
      if (signedOut()) return json(200, { mode: 'shared', login: true, signedIn: false });
      return json(200, { mode: persona === 'local' ? 'local' : 'shared', login: persona !== 'local', signedIn: true,
        csrf: 't', ...(caller as object) });
    }
    if (signedOut()) return json(401, { status: 401, code: 'LoginRequired', detail: 'sign in to use this dashboard' });
    // A sign-in link session reads the fleet only, as the dashboard's delivery API says.
    if (persona === 'token') {
      return json(403, { status: 403, code: 'SignInLinkReadsFleet', detail: 'a sign-in link reads the fleet only: sign in with your identity provider or paste your own token to see delivery' });
    }
    if (route === '/api/delivery/caller') return caller ? json(200, { ...caller, requireOwnerTeam: false, teamNarrowing: persona !== 'dana' }) : json(503, { status: 503, code: 'ClusterUnreachable', detail: 'no caller' });
    if (route === '/api/delivery/inbox') {
      const waits = !decided() && (persona === 'dana' || !!caller?.groups.includes('team-checkout'));
      return json(200, { ...listing, byEnvironment: waits ? [{ environment: 'prod', held: 1, errored: 0, frozen: 0, upstream: ['test'] }] : [], held: !waits ? [] : [{
        namespace: 'prod', name: 'op1', stage: 'payments-prod', type: 'delivery.pacto.trianalab.io/promote', from: D1, to: D2, phase: 'Held',
        question: plan.question, decision: 'approve', owners: ['team-checkout'], consumers: ['checkout'], order: plan.order }], frozen: [], errored: [] });
    }
    if (route === '/api/delivery/environments') {
      return json(200, { ...listing, environments: [{ namespace: 'prod', stage: 'payments-prod', service: 'payments', environment: 'prod',
        pointer: D1, version: '1.4.0', verified: true, failed: false, frozen: false, autoHold: false, held: decided() ? 0 : 1, candidate: D2,
        ready: 'True', actions: ['promote'], offers: [{ action: 'promote', available: true, to: D2, reason: 'promotes the candidate' }], level: 'advise', upstream: { kind: 'stage', namespace: 'test', stage: 'payments-test', environment: 'test' },
        applier: { manager: 'argocd', owner: 'Application prod/payments-prod', evidence: 'tracking annotation', state: 'Adopted', completeness: 'complete', asOf: now(),
          display: 'Argo CD (Application payments-prod, tracking annotation)' } }, { namespace: 'test', stage: 'payments-test', service: 'payments', environment: 'test',
        applier: { manager: 'helm', owner: 'Helm payments', evidence: 'release annotations', state: 'Conflict', completeness: 'complete', asOf: now(),
          display: 'Helm (release payments, release annotations)', message: 'Helm release payments owns Deployment payments, and the Stage applies through OCIRepository test/payments-test' },
        // The applier is itself the Ready reason, as the promoter writes it: ready and readyMessage carry its message.
        pointer: D1, version: '1.4.0', verified: true, failed: false, frozen: false, autoHold: false, held: 0, ready: 'False: ApplierConflict',
        readyMessage: 'Helm release payments owns Deployment payments, and the Stage applies through OCIRepository test/payments-test', actions: [], offers: [{ action: 'promote', available: false, to: D2, reason: 'the Stage observes: GitOps owns the applyRef; propose an autonomy change to advise first' }], level: 'observe',
        shadow: [{ candidate: D2, predicted: 'Held', owners: ['team-checkout'], observedAt: '2026-10-21T09:00:00Z', verification: 'Verified' },
          { candidate: D1, predicted: 'Proceeds', observedAt: '2026-10-20T09:00:00Z', verification: 'Verified' }] }],
        // The server lists the environments the way changes travel, as environmentsListed does.
        environmentNames: ['test', 'prod'], environmentTiers: { test: 'test', prod: 'prod' },
        // A hub's member plan of payments in prod (514-S6): eu-prod holds the requested
        // promote for a person there, and the confirming command for a new digest.
        members: [{ service: { name: 'payments' }, environment: 'prod', digest: D2, completeness: 'complete', asOf: now(), hidden: 0,
          placement: { clusters: [{ uid: '9f1c4e2a-3b7d-4e19-a2c5-6d8f0b1e7a34', name: 'eu-prod', evidence: 'takes requests for production' }], source: 'unconfirmed' },
          members: [{ uid: '9f1c4e2a-3b7d-4e19-a2c5-6d8f0b1e7a34', name: 'eu-prod', state: 'held', digest: D1, reason: 'the production Stage holds every promote for a person',
            next: `pacto delivery approve --intent ${intentRef} --registry registry.example/acme`, operation: 'prod/payments-req-0123456789', asOf: now() }],
          next: `pacto delivery propose --service payments --environment prod --to ${D2} --registry registry.example/acme` }] });
    }
    if (route === '/api/delivery/autonomy') {
      return json(200, { ...listing, contracted: { services: 4, uncontractedCallers: 1 }, promotionsWithoutPerson: { count: 3, of: 5, untyped: 0 },
        stages: [{ namespace: 'prod', stage: 'payments-prod', service: 'payments', environment: 'prod', level: 'advise',
          proposal: { level: 'auto-nonbreaking', evidence: ['u1', 'u2', 'u3'] } },
        { namespace: 'test', stage: 'payments-test', service: 'payments', environment: 'test', level: 'observe',
          proposal: { blockers: [{ kind: 'unlabelled-apply-ref', subject: 'payments', message: 'label the applyRef' }] },
          lastShadow: { candidate: D2, predicted: 'Held', owners: ['team-checkout'] } }],
        blockers: [{ kind: 'missing-contract', subject: 'k8s:pay/Deployment/legacy', message: 'k8s:pay/Deployment/legacy calls payments at runtime but has no contract',
          fix: { command: 'pacto init --cluster --namespace pay --out ./pacto-drafts' } },
        { kind: 'unlabelled-apply-ref', subject: 'payments', message: 'label the applyRef', stages: ['test/payments-test'] }] });
    }
    if (route === '/api/delivery/operations/prod/op1' && method === 'GET') {
      const o = op();
      const actions = o.status.phase === 'Held' && mayDecide ? ['approve', 'reject', 'cancel'] : ['cancel'];
      return json(200, { explanation: { operation: 'prod/op1', summary: 'promote payments-prod from 1.4.0 to 2.0.0', spec: o.spec,
        status: { phase: o.status.phase, reason: o.status.reason, actorClass: 'agent' }, verdicts: plan.verdicts.map((v) => ({ ...v, rerun: 'pacto delivery explain -n prod op1' })),
        stage: { name: 'payments-prod', pointer: D1 } }, operation: o, actions, decisionFreshness: 600 });
    }
    if (route === '/api/delivery/history') {
      const rec = (c: string) => 'sha256:' + c.repeat(64);
      return json(200, { ...listing, versions: { [D1]: '1.4.0', [D2]: '2.0.0' }, histories: [
        { namespace: 'prod', stage: { name: 'payments-prod', pointer: D2 }, asOf: listing.asOf, completeness: 'partial', source: 'records', verified: true,
          note: 'read from the signed records in the registry, which show problems', head: rec('c'), problemCount: 1, unreadableCount: 1,
          problems: ['seq 3 moved the Stage from ' + D1 + ', but the change before it left ' + D2 + ': something moved it with no record'],
          unreadable: [rec('d') + ': signature: signed by a key that is not trusted here'],
          entries: [
            { seq: 1, operation: 'op0', type: 'delivery.pacto.trianalab.io/promote', from: '', to: D1, actor: 'system:serviceaccount:pacto-delivery:pacto-operator-delivery', actorClass: 'controller',
              phase: 'Concluded', outcome: 'Succeeded', verification: 'Verified', finished: '2026-10-20T09:00:00Z', kind: 'operation', record: rec('a') },
            { seq: 2, operation: '', type: '', actor: '', phase: 'Concluded', kind: 'gap', reason: 'Gap: the operation with local seq 2 was gone before it was recorded',
              finished: '2026-10-20T10:00:00Z', record: rec('b') },
            { seq: 3, operation: 'op1', type: 'delivery.pacto.trianalab.io/promote', from: D1, to: D2, actor: 'https://idp#carol', actorClass: 'human', phase: 'Concluded',
              outcome: 'Succeeded', verification: 'Verified', finished: '2026-10-21T10:00:00Z', kind: 'operation', record: rec('c'), pointer: { before: D1, after: D2 } },
            { operation: 'op2', type: 'delivery.pacto.trianalab.io/promote', from: D2, to: D1, actor: 'system:serviceaccount:agents:release-bot', phase: 'Verifying' },
          ], undoOffers: { op1: { action: 'undo', available: true, reason: 'you may ask for it', operation: 'op1', to: D1 } } },
        { namespace: 'test', stage: { name: 'payments-test', pointer: D2 }, asOf: listing.asOf, completeness: 'partial', source: 'status',
          note: 'read from the Operation objects that still exist; an operation deleted from the cluster is missing',
          entries: [{ seq: 4, operation: 'op5', type: 'delivery.pacto.trianalab.io/rollback', from: D2, to: D1, actor: 'https://idp#alice', actorClass: 'human',
            phase: 'Concluded', outcome: 'Succeeded', verification: 'Verified', finished: '2026-10-21T09:00:00Z' }] },
      ] });
    }
    if (route === '/api/delivery/blame') {
      return json(200, { stage: { name: 'payments-prod', pointer: D2 }, digest: D2, asOf: listing.asOf, completeness: 'complete', source: 'records',
        note: 'the newest change that moved the Stage to ' + D2, intentReason: 'ship the fix',
        change: { operation: 'op1', type: 'delivery.pacto.trianalab.io/promote', from: D1, to: D2, actor: 'https://idp#carol', actorClass: 'human', finished: '2026-10-21T10:00:00Z' },
        approvals: [{ by: 'https://idp#dave', decision: 'approve', operation: 'u1', authTime: '1792560000' }],
        verdicts: [{ gate: 'pacto.diff', phase: 'pre', result: 'Pass' }], versions: { [D1]: '1.4.0', [D2]: '2.0.0' }, people: { 'https://idp#dave': 'Dave Lee' } });
    }
    if (route === '/api/delivery/undo') {
      return json(200, { operation: 'prod/op1', kind: 'promote', note: 'the Stage changed since, so going back to ' + D1 + ' is a promote, and every gate runs',
        plan: { ...plan, to: D1 }, command: 'pacto delivery propose -n prod --stage payments-prod --type promote --to ' + D1 + ' --reason "undo op1" --intent-digest sha256:intent',
        versions: { [D1]: '1.4.0' } });
    }
    if (route === '/api/delivery/published') return json(200, { ...listing, services: [] });
    if (route === '/api/delivery/refusals') {
      return json(200, { asOf: listing.asOf, recorded: true, completeness: 'complete',
        note: "read from each service's contract bundle repository (refused publishes; their signatures are not checked here) and delivery record stream (refused promotes, verified with the delivery trust config)", refusals: [
        { service: 'payments', version: '2.4.3', check: 'version', requiredBump: 'major', baseline: '2.4.2', reason: 'removing a field is a breaking change',
          actor: 'system:serviceaccount:agents:pay-agent', at: '2026-10-21T08:00:00Z', verified: true }] });
    }
    if (route === '/api/delivery/plan' && method === 'POST' && JSON.parse(body || '{}').type === 'delivery.pacto.trianalab.io/autonomy') {
      return json(200, { intentDigest: 'sha256:raise', type: 'delivery.pacto.trianalab.io/autonomy', from: 'advise', to: 'auto-nonbreaking', predicted: 'Held',
        question: 'raise payments-prod to auto-nonbreaking?', floor: { human: true, decision: 'approve', owners: ['team-payments'] }, verdicts: [] });
    }
    if (route === '/api/delivery/plan' && method === 'POST') return json(200, plan);
    if (route === '/api/delivery/operations/prod/op1/decision' && method === 'POST') {
      if (persona === 'local') return json(403, { status: 403, code: 'ApproveFromCLI', detail: 'decide from the command line on a local dashboard' });
      if (persona === 'dana') return json(403, { status: 403, code: 'CannotUpdateWorkload', detail: 'you cannot update deployments/payments in prod' });
      if (!fresh()) return json(401, { status: 401, code: 'FreshLoginRequired', detail: 'your login is older than 10m0s: sign in again' });
      if (!mayDecide) return json(403, { status: 403, code: 'NotYourTeam', detail: 'only [team-checkout] may answer this question' });
      S.setItem('mock.decided', 'op1-approve-x7k2');
      return json(201, { approval: 'op1-approve-x7k2', signing: 'recorder' });
    }
    return json(404, { status: 404, code: 'NotFound', detail: `no mock for ${method} ${route}` });
  };

  const wrapped: Serve = async (method, path, body, headers = {}) => {
    const route = path.split('?')[0];
    // Like the dashboard's guard (internal/authn/guard.go): with a session,
    // every mutating call under /api/ and to /auth/logout carries the
    // session's CSRF token, or it is refused.
    if ((route.startsWith('/api/') || route === '/auth/logout') && method !== 'GET' && !signedOut() && headers['x-pacto-csrf'] !== 't') {
      return json(403, { status: 403, code: 'Forbidden', detail: 'missing or wrong X-Pacto-CSRF header' });
    }
    // Like the gate: signed out, the API answers nothing but the session.
    if (signedOut() && route.startsWith('/api/') && route !== '/api/session') {
      return json(401, { status: 401, code: 'LoginRequired', detail: 'sign in to use this dashboard' });
    }
    if (route === '/api/capabilities') {
      const doc = JSON.parse((await (real as Serve)(method, path, body)).body);
      // A sign-in link session's capabilities hide Delivery and say why, as the server's do where delivery is installed.
      return json(200, { ...doc, delivery: persona !== 'token', miraURL: 'https://mira.example', auth: { hidden: false, ...(persona === 'token' ? { fleetOnly: true } : {}) } });
    }
    if (route === '/api/session' || route.startsWith('/api/delivery/')) return delivery(method, route, body);
    return (real as Serve)(method, path, body);
  };
  // The demo signs people in itself (window.__pactoSignIn); these tests cover the
  // real redirect to /auth/login instead, so the hook is kept away.
  Object.defineProperty(window, '__pactoSignIn', { configurable: true, get() { return undefined; }, set() {} });
  Object.defineProperty(window, '__pactoServe', {
    configurable: true,
    get() { return real ? wrapped : undefined; },
    set(v: Serve) { real = v; },
  });
}

/** A stand-in identity provider: a fresh login dates the next session now. */
async function fakeIdP(page: Page) {
  await page.route('**/auth/login?**', (route) => {
    const u = new URL(route.request().url());
    const ret = u.searchParams.get('return') || '/';
    const fresh = u.searchParams.get('fresh') === '1';
    return route.fulfill({ status: 200, contentType: 'text/html', body:
      `<script>${fresh ? "sessionStorage.setItem('mock.fresh','1');sessionStorage.setItem('mock.fresh.at',String(Math.floor(Date.now()/1000)));" : ''}location.replace(${JSON.stringify(ret)});</script>` });
  });
}

/** A stand-in for the dashboard's /auth/token: it accepts the link's dashboard token
 *  and a person's token, refuses a person's token posted from a link (the login-CSRF
 *  guard) and sets the session cookie. Every body it receives lands in `bodies`. */
async function tokenEndpoint(page: Page, bodies: Array<{ token?: string; link?: boolean }> = []) {
  await page.route('**/auth/token', async (route) => {
    const body = JSON.parse(route.request().postData() || '{}');
    bodies.push(body);
    if (body.token === 'person-token' && body.link) {
      return route.fulfill({ status: 401, contentType: 'text/plain',
        body: 'SignInLinkNeedsDashboardToken: a sign-in link carries only a token minted for the dashboard: paste your own token in the form instead' });
    }
    if (body.token !== 'good-token' && body.token !== 'person-token') return route.fulfill({ status: 401, contentType: 'text/plain', body: 'the cluster did not accept this token: Unauthorized' });
    return route.fulfill({ status: 204, headers: { 'Set-Cookie': 'mock-token=1; Path=/' } });
  });
  return bodies;
}

// A token whose exp has passed, as a sign-in link opened too late carries.
const EXPIRED = `h.${Buffer.from(JSON.stringify({ exp: 1700000000 })).toString('base64url')}.s`;

async function as(page: Page, persona: Persona) {
  await page.addInitScript(installDelivery, persona);
  await fakeIdP(page);
}

async function audit(page: Page, what: string) {
  await settle(page);
  const r = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze();
  expect(r.violations, `${what}: ${JSON.stringify(r.violations.map((v) => ({ id: v.id, nodes: v.nodes.map((n) => n.target) })))}`).toEqual([]);
}

test.describe('Delivery views', () => {
  test('stay out of sight where delivery is not installed', async ({ page }) => {
    await page.goto(`${DOC_ORIGIN}/#/services`);
    const nav = page.getByRole('navigation', { name: 'Primary' }).first();
    await expect(nav.getByRole('link', { name: 'Services', exact: true })).toBeVisible({ timeout: T });
    await expect(nav.getByRole('link', { name: 'Delivery' })).toHaveCount(0);
    await page.goto(`${DOC_ORIGIN}/#/delivery/inbox`);
    await expect(page.getByTestId('delivery-unavailable')).toBeVisible({ timeout: T });
  });

  test('the inbox shows what waits on my team, and the keyboard reaches the change', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/fleet');
    await page.getByRole('navigation', { name: 'Primary' }).getByRole('link', { name: 'Delivery' }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'Inbox' })).toBeVisible({ timeout: T });
    const held = page.getByTestId('inbox-held');
    await expect(held).toContainText('Breaks checkout');
    await expect(held).toContainText('team-checkout');
    await expect(held.getByRole('link', { name: 'checkout', exact: true })).toBeVisible();
    // A system: group is never one of my teams.
    await expect(page.getByTestId('inbox-answer')).toContainText('for team-checkout to decide');
    await expect(page.getByTestId('inbox-answer')).not.toContainText('system:');
    // The person by name; the opaque subject only in the copy button's tooltip.
    await expect(page.getByTestId('identity')).toContainText('Signed in as carol');
    await expect(page.getByTestId('identity')).not.toContainText('https://idp#carol');
    await expect(page.getByTestId('identity').locator('.copyable')).toHaveAttribute('title', 'https://idp#carol');
    // The figure over every page: one station, its held queue linked to the narrowed list.
    await expect(page.getByTestId('inbox-figure').getByRole('link', { name: '1 held' })).toHaveAttribute('href', '#/delivery/inbox?environment=prod');
    await audit(page, 'inbox');

    const link = held.getByRole('link', { name: /^Promote on prod\/payments-prod/ });
    await link.focus();
    await page.keyboard.press('Enter');
    await expect(page).toHaveURL(/#\/delivery\/changes\/prod\/op1$/);
    await expect(page.getByTestId('change-answer')).toContainText('It breaks checkout', { timeout: T });
    // Held before it applies: what happened would only repeat the plan, so it waits.
    // The plan's check ended Unknown, a problem, so the folded checks start open.
    await expect(page.getByTestId('change-checks')).toHaveAttribute('open', '');
    await expect(page.getByTestId('predicted-verdicts')).toBeVisible();
    await expect(page.getByTestId('actual-verdicts')).toHaveCount(0);
    // Held before it applies: the token rests on the gate, which holds it.
    await expect(page.getByTestId('change-figure').locator('[data-tok="4"] .tok')).toHaveCount(1);
    await audit(page, 'change detail');
  });

  test('a held change says which service to update first and links to it', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/changes/prod/op1');
    const section = page.getByTestId('decision-safer');
    await expect(section).toContainText('Safer: update checkout', { timeout: T });
    await expect(section.getByRole('link', { name: 'checkout, Stage prod/checkout-prod' })).toHaveAttribute('href', '#/delivery/history?namespace=prod&stage=checkout-prod');
    await expect(page.getByTestId('move-first-unknown')).toContainText('This list may be incomplete');
    const candidate = section.getByRole('link', { name: 'checkout 3.1.0, verified on test/checkout-test' });
    await candidate.focus();
    await expect(candidate).toBeFocused();
    await audit(page, 'change detail with what moves first');

    // One sentence, no full digest: on a phone it wraps instead of scrolling the page sideways.
    expect(await page.locator('body').innerText()).not.toContain('3'.repeat(64));
    await page.setViewportSize({ width: 320, height: 800 });
    for (const hash of ['#/delivery/changes/prod/op1']) {
      await page.goto('/' + hash);
      await expect(page.getByTestId('decision-safer')).toBeVisible({ timeout: T });
      // On failure the message names what runs past the edge, so a rare spill is diagnosable.
      const spill = await page.evaluate(() => {
        if ([document.documentElement, document.body].every((e) => e.scrollWidth <= e.clientWidth + 1)) return '';
        const edge = document.body.clientWidth + 1;
        return [...document.querySelectorAll('body *')].filter((el) => el.getBoundingClientRect().right > edge)
          .slice(0, 5).map((el) => `<${el.tagName.toLowerCase()} class="${el.getAttribute('class') ?? ''}"> "${(el.textContent ?? '').trim().slice(0, 30)}"`).join(' | ') || 'no element';
      });
      expect(spill, `${hash} scrolls sideways`).toBe('');
    }
  });

  test('an old sign-in is said next to the buttons, and a refused decision asks in a dialog to sign in again', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/changes/prod/op1');
    const panel = page.getByTestId('decision-panel');
    await expect(panel).toBeVisible({ timeout: T });
    // Said before anything is pressed.
    await expect(page.getByTestId('decision-stale')).toContainText('Deciding needs a sign-in in the last 10 minutes. You signed in');
    await panel.getByLabel('Note (kept with the decision)').fill('checkout 3.1 reads the new field');
    await panel.getByRole('button', { name: 'Approve' }).click();
    // Nothing leaves the page on its own: the dialog says why and offers the way.
    const dialog = page.getByRole('dialog', { name: 'Sign in again to decide' });
    await expect(dialog).toBeVisible({ timeout: T });
    await expect(page).toHaveURL(/#\/delivery\/changes\/prod\/op1$/);
    await audit(page, 'the sign-in-again dialog');
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(dialog).toHaveCount(0);
    await expect(panel.getByRole('button', { name: 'Approve' })).toBeFocused();
    await panel.getByRole('button', { name: 'Approve' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Sign in again to approve' }).click();
    await expect(page).toHaveURL(/#\/delivery\/changes\/prod\/op1$/, { timeout: T });
    await expect(page.getByTestId('decision-kept')).toContainText('Your choice was Approve', { timeout: T });
    await expect(panel.getByLabel('Note (kept with the decision)')).toHaveValue('checkout 3.1 reads the new field');
    await page.waitForTimeout(500);
    await expect(page.getByTestId('decision-recorded')).toHaveCount(0); // never sent on its own

    const confirm = panel.getByRole('button', { name: /^Confirm: Approve .* \(signed in at / });
    await expect(confirm).toBeFocused();
    await confirm.click();
    await expect(page.getByTestId('decision-recorded')).toContainText('recorded as op1-approve-x7k2');
    await page.goto('/#/delivery/inbox');
    await expect(page.getByTestId('inbox-empty')).toBeVisible({ timeout: T });
  });

  test('another team is told who may answer and gets no buttons', async ({ page }) => {
    await as(page, 'alice');
    await page.goto('/#/delivery/changes/prod/op1');
    await expect(page.getByTestId('decide-not-team')).toContainText('Only team-checkout may answer this question; you are in team-payments', { timeout: T });
    await expect(page.getByTestId('decision-panel').getByRole('button')).toHaveCount(0);
  });

  test('an agent is told agents cannot approve', async ({ page }) => {
    await as(page, 'robot');
    await page.goto('/#/delivery/changes/prod/op1');
    await expect(page.getByTestId('decide-agent')).toContainText('agents cannot approve', { timeout: T });
  });

  test('without team narrowing whoever may update the workload answers, and a person without update rights is told why', async ({ page }) => {
    await as(page, 'dana');
    await page.goto('/#/delivery/inbox');
    const held = page.getByTestId('inbox-held');
    await expect(held).toContainText('People who may update this workload may answer; asked of team-checkout', { timeout: T });
    await held.locator('a[href="#/delivery/changes/prod/op1"]').first().click();
    const panel = page.getByTestId('decision-panel');
    await expect(panel.getByTestId('decision-who')).toHaveText('You can answer.', { timeout: T });
    await panel.getByTestId('decide-reject').click();
    const refusal = page.locator('[data-testid=refusal][data-code=CannotUpdateWorkload]');
    await expect(refusal).toContainText('Only people who may update this workload decide its changes.', { timeout: T });
    await refusal.getByText('Details').click();
    await expect(refusal).toContainText('you cannot update deployments/payments in prod');
    await audit(page, 'a refused decision without update rights');
  });

  test('a local dashboard shows the command that decides', async ({ page }) => {
    await as(page, 'local');
    await page.goto('/#/delivery/changes/prod/op1');
    // The change names its intent record, yet the command uses the kubeconfig this dashboard runs with:
    // the --intent form needs --trust and --signers, which a copied line cannot carry.
    await expect(page.getByTestId('decision-panel')).toContainText('pacto delivery approve -n prod op1 --decision approve', { timeout: T });
    await expect(page.getByTestId('decision-panel')).not.toContainText('--intent');
    await expect(page.getByTestId('identity')).toContainText('Acting as kind-admin from this machine');
  });

  test('a signed-out person sees only the sign-in screen, on a delivery page and on a fleet page', async ({ page }) => {
    await as(page, 'signed-out');
    for (const hash of ['#/delivery/environments', '#/fleet/services']) {
      await page.goto(`/${hash}`);
      const screen = page.getByTestId('sign-in');
      await expect(screen).toBeVisible({ timeout: T });
      await expect(screen.getByRole('link', { name: 'Sign in with OIDC', exact: true })).toHaveAttribute('href', `/auth/login?return=${encodeURIComponent('/' + hash)}`);
      await expect(page.getByRole('navigation', { name: 'Primary' })).toHaveCount(0);
      await expect(page.getByTestId('environments-board')).toHaveCount(0);
      await expect(page.getByTestId('identity')).toHaveCount(0);
    }
    await audit(page, 'signed out');
  });

  test('a session that ends on an open page brings back the sign-in screen for the page asked for', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/inbox');
    await expect(page.getByRole('heading', { level: 1, name: 'Inbox' })).toBeVisible({ timeout: T });
    await page.evaluate(() => sessionStorage.setItem('mock.ended', '1'));
    await page.getByRole('navigation', { name: 'Delivery' }).getByRole('link', { name: 'History' }).click();
    const screen = page.getByTestId('sign-in');
    await expect(screen).toBeVisible({ timeout: T });
    await expect(screen.getByRole('link', { name: 'Sign in with OIDC', exact: true })).toHaveAttribute('href', `/auth/login?return=${encodeURIComponent('/#/delivery/history')}`);
    await expect(page.getByRole('navigation', { name: 'Primary' })).toHaveCount(0);
  });

  test('a token sign-in checks the token, then shows the fleet, and a ServiceAccount token session reads the fleet only', async ({ page }) => {
    await as(page, 'token');
    const bodies = await tokenEndpoint(page);
    await page.goto('/#/fleet/services');
    const screen = page.getByTestId('sign-in');
    await expect(screen.getByTestId('token-sign-in')).toBeVisible({ timeout: T });
    await expect(screen.getByRole('link', { name: 'Sign in with OIDC', exact: true })).toHaveCount(0);
    await expect(screen.getByRole('link', { name: 'How to get a token' })).toHaveAttribute('href', /dashboard-authentication\/#token-sign-in$/);
    await expect(screen.locator('#signin-token-hint')).toContainText('--audience pacto-dashboard');
    await screen.getByLabel('Kubernetes token').fill('wrong');
    await screen.getByRole('button', { name: 'Sign in with a token' }).click();
    await expect(screen.getByRole('alert')).toContainText('the cluster did not accept this token');
    await screen.getByLabel('Kubernetes token').fill('good-token');
    await screen.getByRole('button', { name: 'Sign in with a token' }).click();
    await expect(page.getByTestId('identity')).toContainText('Signed in with a token as', { timeout: T });
    expect(bodies.map((b) => b.link)).toEqual([undefined, undefined]);
    const nav = page.getByRole('navigation', { name: 'Primary' }).first();
    await expect(nav).toBeVisible();
    await expect(nav.getByRole('link', { name: 'Delivery' })).toHaveCount(0);
    await page.goto('/#/delivery/changes/prod/op1');
    await expect(page.getByTestId('delivery-unavailable-reason')).toContainText('A sign-in link reads the fleet only', { timeout: T });
    await expect(page.getByTestId('decide-approve')).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Retry' })).toHaveCount(0);
  });

  test('a person token session is offered the decision and it posts', async ({ page }) => {
    await as(page, 'person-token');
    await tokenEndpoint(page);
    await page.goto('/#/delivery/changes/prod/op1');
    const screen = page.getByTestId('sign-in');
    await screen.getByLabel('Kubernetes token').fill('person-token');
    await screen.getByRole('button', { name: 'Sign in with a token' }).click();
    const panel = page.getByTestId('decision-panel');
    await expect(panel).toBeVisible({ timeout: T });
    await panel.getByLabel('Note (kept with the decision)').fill('checkout 3.1 reads the new field');
    await panel.getByTestId('decide-approve').click();
    // The stand-in records an approval only for a decision POST with the session's CSRF token.
    await expect(page.getByTestId('decision-recorded')).toContainText('recorded as op1-approve-x7k2', { timeout: T });
    await expect(page.getByTestId('decision-recorded')).toContainText('The recorder signs it for you into the registry, and the promoter acts once it is there.');
  });

  test('an expired token sign-in link says so', async ({ page }) => {
    await as(page, 'token');
    const bodies = await tokenEndpoint(page);
    await page.goto(`/#token=${EXPIRED}`);
    await expect(page.getByTestId('sign-in-link-expired')).toHaveText('link expired, run the command again', { timeout: T });
    expect(page.url()).not.toContain('token=');
    expect(bodies).toEqual([]);
  });

  test('a token sign-in link signs in from the fragment', async ({ page }) => {
    await as(page, 'token');
    const bodies = await tokenEndpoint(page);
    await page.goto('/#token=good-token');
    await expect(page.getByTestId('identity')).toContainText('Signed in with a token as', { timeout: T });
    expect(bodies).toEqual([{ token: 'good-token', link: true }]);
    expect(page.url()).not.toContain('token=');
    await expect(page).toHaveURL(/#\/fleet/);
  });

  test('a token sign-in link opened in an open tab signs in', async ({ page }) => {
    await as(page, 'token');
    const bodies = await tokenEndpoint(page);
    await page.goto('/#/fleet');
    await expect(page.getByTestId('token-sign-in')).toBeVisible({ timeout: T });
    await page.evaluate(() => { location.hash = '#token=good-token'; });
    await expect(page.getByTestId('identity')).toContainText('Signed in with a token as', { timeout: T });
    expect(bodies).toEqual([{ token: 'good-token', link: true }]);
    expect(page.url()).not.toContain('token=');
  });

  test('a token sign-in link carrying a person token is refused', async ({ page }) => {
    await as(page, 'person-token');
    await tokenEndpoint(page);
    await page.goto('/#token=person-token');
    await expect(page.getByTestId('sign-in').getByRole('alert')).toContainText('SignInLinkNeedsDashboardToken', { timeout: T });
    await expect(page.getByTestId('identity')).toHaveCount(0);
    expect(page.url()).not.toContain('token=');
  });

  test('a service page opens the service in Mira beside its observed traffic', async ({ page }) => {
    await as(page, 'carol');
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto('/#/fleet/services/payments-service');
    await page.addStyleTag({ content: '*{font-family: Verdana, "DejaVu Sans", sans-serif !important}' });
    await openFold(page, 'fold-dependencies');
    const observed = page.getByTestId('service-relationships');
    const link = observed.getByRole('link', { name: 'Open in Mira' });
    await expect(link).toHaveAttribute('href', 'https://mira.example/#/traces?q=service.name%3D%22payments-service%22&range=-1h', { timeout: T });
    await expect(link).toHaveAttribute('target', '_blank');
    // The link sits under the section: its title stays on one line.
    const title = observed.getByRole('heading', { name: 'Observed traffic and differences' });
    const box = await title.boundingBox();
    const lineHeight = await title.evaluate((el) => parseFloat(getComputedStyle(el).lineHeight) || 0);
    expect(box && lineHeight && box.height < lineHeight * 1.5).toBeTruthy();
    // Only the section the link lives in: the rest of the page has suites of its own.
    const r = await new AxeBuilder({ page }).include('[data-testid="service-relationships"]').withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze();
    expect(r.violations).toEqual([]);
  });

  test('history says when it comes from signed records and when it is only partial', async ({ page }) => {
    await as(page, 'carol');
    // Every environment is one line: its newest change, how many and its problems, linked to the rest.
    await page.goto('/#/delivery/history');
    const summary = page.getByTestId('history-summary');
    await expect(summary.getByRole('row', { name: /^payments-prod in prod/ })).toContainText('2 problems', { timeout: T });
    await expect(summary.getByRole('link', { name: '4 changes on prod/payments-prod' })).toHaveAttribute('href', '#/delivery/history?namespace=prod&stage=payments-prod');
    await audit(page, 'history summary');
    await page.goto('/#/delivery/history?namespace=prod&stage=payments-prod');
    const prod = page.getByRole('region', { name: 'History of prod/payments-prod' });
    const test_ = page.getByRole('region', { name: 'History of test/payments-test' });
    await expect(prod.getByTestId('history-source')).toHaveText('From signed records, partial.', { timeout: T });
    await expect(test_.getByTestId('history-source')).toHaveText('From status, partial.');
    await expect(prod.getByTestId('history-problems')).toContainText('something moved it with no record');
    await expect(prod.getByTestId('history-unreadable')).toContainText('not trusted here');
    await expect(prod.getByRole('row', { name: /^#2 Gap/ })).toBeVisible();
    await expect(prod.getByRole('row', { name: /op2|Verifying/ }).first()).toContainText('Not recorded yet');
    await expect(prod.getByRole('cell', { name: 'cccccccccccc' })).toBeVisible();
    await expect(test_.getByRole('link', { name: 'Roll back' })).toHaveAttribute('href', '#/delivery/changes/test/op5');
    await audit(page, 'history');

    // Problems name full digests: on a phone they wrap instead of scrolling the page sideways.
    await page.setViewportSize({ width: 320, height: 800 });
    await page.goto('/#/delivery/history?namespace=prod&stage=payments-prod');
    await expect(prod.getByTestId('history-problems')).toBeVisible({ timeout: T });
    expect(await page.evaluate(() => [document.documentElement, document.body].every((e) => e.scrollWidth <= e.clientWidth + 1))).toBe(true);
  });

  test('history says who put a version there and how to undo a change, and nothing is proposed', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/history?namespace=prod&stage=payments-prod');
    const prod = page.getByRole('region', { name: 'History of prod/payments-prod' });
    await expect(prod.getByRole('row', { name: /^#3 Promote/ })).toContainText('1.4.0 → 2.0.0', { timeout: T });
    await expect(prod.getByRole('row', { name: /^#1 Promote/ })).toContainText('pacto-delivery/pacto-operator-delivery Controller');
    await prod.getByRole('button', { name: 'Who put 2.0.0 here?' }).click();
    const blame = page.getByTestId('blame-panel');
    await expect(blame).toContainText('Approve by Dave Lee', { timeout: T });
    await expect(blame.getByTestId('blame-source')).toContainText('Read from its signed record.');
    await audit(page, 'history with blame');
    await page.keyboard.press('Escape');
    await expect(blame).toHaveCount(0);
    await prod.getByRole('button', { name: 'Undo op1' }).click();
    const undo = page.getByTestId('undo-panel');
    await expect(undo.getByTestId('undo-note')).toContainText('Promote to 1.4.0.', { timeout: T });
    await expect(undo).toContainText('Nothing has been proposed.');
    await audit(page, 'history with undo');
    await undo.getByRole('button', { name: 'Plan this promote' }).click();
    await expect(undo.getByTestId('propose-panel')).toContainText('Promote prod/payments-prod: 1.4.0', { timeout: T });
    // The command carries full digests: on a phone it wraps instead of scrolling the page sideways.
    await page.setViewportSize({ width: 320, height: 800 });
    expect(await page.evaluate(() => [document.documentElement, document.body].every((e) => e.scrollWidth <= e.clientWidth + 1))).toBe(true);
  });

  test('the published view lists recently refused publishes with the bump they need', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/publish');
    const refused = page.getByTestId('refused-publishes');
    await expect(refused).toContainText('payments 2.4.3', { timeout: T });
    await expect(refused).toContainText('Needs a major version');
    await expect(refused).toContainText('By agents/pay-agent');
    await expect(refused.getByTestId('refused-note')).toContainText('Read from each service');
    await expect(refused.getByTestId('refused-note')).toContainText('refused promotes');
    await audit(page, 'published with refusals');
  });

  test('the environments board plans a promote before proposing it', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/environments');
    const board = page.getByTestId('environments-board');
    await expect(board).toContainText('1.4.0', { timeout: T });
    await expect(board).toContainText('Verified');
    await audit(page, 'environments');
    await board.getByRole('button', { name: /Promote payments in prod/ }).click();
    const panel = page.getByTestId('propose-panel');
    await expect(panel).toContainText('It would wait for a person to decide.', { timeout: T });
    await expect(panel).toContainText('Only team-checkout may answer it.');
    await page.keyboard.press('Escape');
    await expect(panel).toHaveCount(0);
  });

  test('member placement hands off the confirm command', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/environments?service=payments');
    const block = page.getByTestId('member-placement');
    // A held member opens the block and shows the command a person there approves with.
    await expect(block.getByTestId('member-detail')).toContainText('approve --intent', { timeout: T });
    await block.getByRole('button', { name: 'Confirm placement' }).click();
    await expect(block.locator('.mp-panel')).toContainText(`pacto delivery propose --service payments --environment prod --to ${'sha256:' + '2'.repeat(64)}`);
    await expect(block.locator('.mp-panel')).toContainText('Confirming signs one request per member as you');
    await audit(page, 'environments of payments with a held member');
  });

  test('each Stage names its applier, and one another manager owns warns in words', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/environments');
    const board = page.getByTestId('environments-board');
    const lines = board.getByTestId('env-applier');
    await expect(lines.filter({ hasText: 'Applier: Argo CD (Application payments-prod, tracking annotation) (as of ' })).toHaveCount(1, { timeout: T });
    const conflict = lines.filter({ hasText: 'Applier: Helm (release payments, release annotations) (as of ' });
    await expect(conflict).toHaveCount(1);
    await expect(conflict).toHaveClass(/ev-ready/);
    // The applier is the Ready reason: its message is said once, on the Cannot promote line.
    const cell = board.locator('[data-stage="test/payments-test"]');
    await expect(cell).toContainText('Cannot promote: Helm release payments owns Deployment payments');
    expect((await cell.innerText()).split('owns Deployment payments').length - 1).toBe(1);
    await audit(page, 'environments with appliers');
    await page.goto('/#/fleet/services/registry.example%252Fstory%2Fpayments');
    const rows = page.getByTestId('service-delivery-applier');
    await expect(rows.filter({ hasText: 'Applier: Argo CD (Application payments-prod, tracking annotation) (as of ' })).toHaveCount(1, { timeout: T });
    const warn = rows.filter({ hasText: 'Applier: Helm (release payments, release annotations) (as of ' });
    await expect(warn).toHaveClass(/sd-warn/);
    const row = page.getByTestId('service-delivery-row').filter({ has: warn });
    expect((await row.innerText()).split('owns Deployment payments').length - 1).toBe(1);
  });
});

test.describe('The path to autonomy', () => {
  test('shows the levels, proposes the next one through a plan and offers fixes to copy', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/environments');
    await page.getByRole('navigation', { name: 'Delivery' }).getByRole('link', { name: 'Autonomy' }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'Path to autonomy' })).toBeVisible({ timeout: T });
    await expect(page.getByTestId('autonomy-contracted')).toContainText('80%');
    await expect(page.getByTestId('autonomy-contracted')).toContainText('of the 5 services Pacto has seen');
    // This answer reports no level, so no figure draws and the metric carries the count.
    await expect(page.getByTestId('autonomy-promotions')).toContainText('3 of 5');
    await expect(page.getByTestId('autonomy-stages')).toContainText('Pacto proposes Auto non-breaking: 3 verified promotions, no incident.');
    await expect(page.getByTestId('autonomy-blockers')).toContainText('pacto init --cluster --namespace pay --out ./pacto-drafts');
    await audit(page, 'autonomy');
    await page.getByRole('button', { name: 'Propose Auto non-breaking for payments in prod' }).click();
    const panel = page.getByTestId('propose-panel');
    await expect(panel).toContainText('Level change prod/payments-prod: Auto non-breaking', { timeout: T });
    await expect(panel).toContainText('raise payments-prod to auto-nonbreaking?');
    await audit(page, 'autonomy proposal');
    await page.keyboard.press('Escape');
    await expect(panel).toHaveCount(0);
  });

  test('an observe Stage shows what Pacto would have done next to what GitOps ran', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/environments');
    const shadow = page.getByTestId('shadow');
    await expect(page.getByTestId('shadow-summary')).toContainText('advisory and unsigned', { timeout: T });
    await shadow.locator('summary').click();
    // The row follows the service's own path: payments-prod declares payments-test upstream.
    await expect(page.getByTestId('level')).toHaveText(['Observe', 'Advise']);
    await expect(shadow.getByTestId('shadow-row').first()).toContainText('hold for team-checkout');
    await expect(shadow.getByTestId('held-but-ran')).toHaveCount(1);
    await audit(page, 'environments with an observe Stage');
  });
});

test.describe('Delivery views in the dark theme', () => {
  test.use({ colorScheme: 'dark' });
  test('pass the accessibility audit', async ({ page }) => {
    await as(page, 'carol');
    await page.goto('/#/delivery/changes/prod/op1');
    await expect(page.getByTestId('decision-panel')).toBeVisible({ timeout: T });
    await audit(page, 'change detail, dark');
    await page.goto('/#/delivery/environments');
    await expect(page.getByTestId('environments-board')).toBeVisible({ timeout: T });
    await audit(page, 'environments, dark');
    await page.goto('/#/delivery/history');
    await expect(page.getByTestId('history-summary')).toBeVisible({ timeout: T });
    await audit(page, 'history summary, dark');
    await page.goto('/#/delivery/history?namespace=prod&stage=payments-prod');
    await expect(page.getByTestId('history-problems')).toBeVisible({ timeout: T });
    await audit(page, 'history, dark');
    await page.goto('/#/delivery/autonomy');
    await expect(page.getByTestId('autonomy-stages')).toBeVisible({ timeout: T });
    await audit(page, 'autonomy, dark');
  });
});
