import { type Page } from '@playwright/test';

// The small delivery backend delivery.spec.ts and safe-actions.spec.ts share: it wraps the
// WASM engine's serve function (the one seam every API call passes) and behaves like the
// dashboard's own: who the caller is comes from a persona, its Stage asks for a sign-in in
// the last ten minutes and only the named team may decide. The sign-in is a stand-in
// identity provider at /auth/login that dates the next session now.

export type Persona = 'carol' | 'alice' | 'dana' | 'robot' | 'local' | 'signed-out' | 'token' | 'person-token';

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
export async function fakeIdP(page: Page) {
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
export async function tokenEndpoint(page: Page, bodies: Array<{ token?: string; link?: boolean }> = []) {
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


export async function as(page: Page, persona: Persona) {
  await page.addInitScript(installDelivery, persona);
  await fakeIdP(page);
}

