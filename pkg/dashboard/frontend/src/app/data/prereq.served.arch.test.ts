// R15-fields: what a service's blocks need that Pacto does not make, the versions a service accepts, the connection Secret a
// data block gives the workload and a block that keeps no backup are the server's findings (pkg/prereq on the plan of a
// service change and GET /api/fleet/prerequisites; the plan's notes). So are the values those findings stand on: the
// variables a certificate gives the app and the example of each key (pkg/prereq TLSOf and Example on GET
// /api/block/connection), where a service answers through a gateway (pkg/prereq AddressesOf on GET /api/fleet/gateway-fit)
// and whether a route's address answers, with its words (pkg/prereq RoutesOf on GET /api/fleet/prerequisites), a gateway's
// certificates and base domains (pkg/prereq GatewayOf on GET /api/fleet/gateway-fit), the host a certificate suggests (pkg/prereq
// CertHost on GET /api/block/host-suggestion) and each finding's environments, served as a list (Finding.envs).
// The builder and the service page computed each on the client (data/prereq.ts tlsPrefix, tlsVars, portOf, hostFor,
// hostsByRule, routeSaid, waitsOn and answersIn; ConnectionEnv's example), so a person read values no server stood behind
// and the CLI and MCP never saw. These rules find that work by its role, never by a name: a finding built as an object
// literal with a code the server answers (read from the server's own catalogs), an environment variable name or TLS URI
// built from strings, a host built from labels and an environment or base domain, a ports table or family rule by an
// offering's name, a route's answer words, and a per-environment reading of whether a block's address waits.
// Every .ts and .svelte under src/app (scripts and template expressions); tests, typetests and testkits left out. ARCH_SRC
// points it at another checkout (the pre-fix tree).
import { it, expect } from 'vitest';
import ts from 'typescript';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { sources, lineOf, parsed, SRC } from '../arch.testkit.ts';

const skip = (rel: string) => !rel.startsWith('app/') || /\.(test|typetest|testkit)\.ts$/.test(rel);
let parsedOnce: ReturnType<typeof sources> | undefined;
const files = () => (parsedOnce ??= sources(skip));
const repo = join(SRC, '..', '..', '..', '..');
const read = (p: string) => readFileSync(join(repo, p), 'utf8');
// the codes the server answers as findings: every warning note of the refusal catalog (the plan's prerequisites and notes)
// and every finding code with words (pkg/finding)
const SERVED = new Set([
  ...[...read('pkg/refusal/catalog.go').matchAll(/\{Code: (\w+), Family: FamilyInfo, Warning: true/g)].map((m) => m[1]),
  ...[...read('pkg/finding/codes.go').matchAll(/Code = "([A-Z0-9_]+)"/g)].map((m) => m[1]),
  ...[...read('pkg/finding/words.go').matchAll(/"([A-Z0-9_]+)\|/g)].map((m) => m[1]),
]);

// a code literal: { code: 'NoBackup' } builds a finding the server answers
function builtFindings(sf: ts.SourceFile): string[] {
  const out: string[] = [];
  const visit = (n: ts.Node): void => {
    if (ts.isPropertyAssignment(n) && ts.isObjectLiteralExpression(n.parent) && (ts.isIdentifier(n.name) || ts.isStringLiteral(n.name)) && n.name.text === 'code' &&
      ts.isStringLiteralLike(n.initializer) && SERVED.has(n.initializer.text)) out.push(lineOf(sf, n));
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return out;
}

// an environment variable name piece: POSTGRESQL_, _TLS_URI, SSLROOTCERT
const NAME_PIECE = /^(?:_?[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+_?|_[A-Z][A-Z0-9]*|[A-Z][A-Z0-9]*_|[A-Z]{8,}[A-Z0-9]*)$/;
// a TLS connection string or mount built here
const TLS_TEXT = /sslmode=|sslrootcert=|rediss:\/\/|\/etc\/tls\//;
// a route's answer, in words
const ANSWER_WORDS = /route configured|address does not answer|does not answer yet|trusted only inside the platform:|trusted by browsers and outside clients/;
// an issuer's kind read from its name (validation.InternalIssuer)
const ISSUER_KIND = /internal\|private|private\|cluster|letsencrypt|public\|/;
// an environment or a base domain, as a host part
const HOST_PART = /^(env|environment|envName|base|baseDomain|domain)$/i;
// a data offering family named by its offering's name
const FAMILY = /^\^?\(?(?:postgres|mysql|maria|redis|valkey|cache|kafka|nats|rabbit|amqp)(?:\|(?:postgres|mysql|maria|redis|valkey|cache|kafka|nats|rabbit|amqp))*\)?$/;
const lastName = (e: ts.Expression): string => (ts.isIdentifier(e) ? e.text : ts.isPropertyAccessExpression(e) ? e.name.text : ts.isElementAccessExpression(e) ? lastName(e.expression) : ts.isParenthesizedExpression(e) ? lastName(e.expression) : '');
const textOf = (n: ts.Node): string => (ts.isStringLiteralLike(n) ? n.text : ts.isTemplateExpression(n) ? [n.head.text, ...n.templateSpans.map((s) => s.literal.text)].join('') : '');
// call chain receivers: a.replace(x, '_').replace(y, '').toUpperCase() holds the replace with '_'
const chainHasSnake = (e: ts.Expression): boolean => {
  for (let x: ts.Expression = e; ;) {
    if (ts.isCallExpression(x) && ts.isPropertyAccessExpression(x.expression)) {
      if (x.expression.name.text === 'replace' && x.arguments[1] && ts.isStringLiteralLike(x.arguments[1]) && x.arguments[1].text === '_') return true;
      x = x.expression.expression;
    } else if (ts.isParenthesizedExpression(x)) x = x.expression;
    else return false;
  }
};

// fromDomain: an identifier a declaration in its file reads from a domain (const d = domains.find(...))
// fromDomain: e names a variable read from a domain. The declaration it reads is the one in scope at e (the nearest
// enclosing block, function or file that declares its name), never one of the same name in another function: a builder
// field key `${i}.${f}` in a template is no host because an effect elsewhere declares const f = followDomain
const fromDomain = (e: ts.Expression): boolean => {
  if (!ts.isIdentifier(e)) return false;
  for (let s: ts.Node | undefined = e.parent; s; s = s.parent) {
    let decl: ts.VariableDeclaration | ts.ParameterDeclaration | undefined;
    const own = (n: ts.Node): void => {
      if (decl) return;
      if ((ts.isVariableDeclaration(n) || ts.isParameter(n)) && ts.isIdentifier(n.name) && n.name.text === e.text) { decl = n; return; }
      if (n !== s && (ts.isFunctionLike(n) || ts.isBlock(n) || ts.isSourceFile(n))) return;
      ts.forEachChild(n, own);
    };
    own(s);
    if (decl) return ts.isVariableDeclaration(decl) && !!decl.initializer && /domain/i.test(decl.initializer.getText());
  }
  return false;
};
// derived: every value a prerequisite stands on, computed here, by its role
function derived(sf: ts.SourceFile): string[] {
  const out: string[] = [];
  const at = (role: string, n: ts.Node) => out.push(`${role} ${lineOf(sf, n)}`);
  const visit = (n: ts.Node): void => {
    if (ts.isTemplateExpression(n)) {
      const lits = [n.head.text, ...n.templateSpans.map((s) => s.literal.text)];
      if (lits.some((l) => NAME_PIECE.test(l))) at('env-name', n);
      if (n.templateSpans.length >= 2 && lits[0] === '' && lits.at(-1) === '' && lits.slice(1, -1).every((l) => l === '.') && n.templateSpans.some((s) => HOST_PART.test(lastName(s.expression)) || fromDomain(s.expression))) at('host', n);
    }
    if (ts.isBinaryExpression(n) && n.operatorToken.kind === ts.SyntaxKind.PlusToken && [n.left, n.right].some((x) => ts.isStringLiteral(x) && NAME_PIECE.test(x.text))) at('env-name', n);
    if (ts.isCallExpression(n) && ts.isPropertyAccessExpression(n.expression) && n.expression.name.text === 'toUpperCase' && chainHasSnake(n.expression.expression)) at('env-name', n);
    if ((ts.isStringLiteralLike(n) || ts.isTemplateExpression(n)) && !ts.isImportDeclaration(n.parent)) {
      const t = textOf(n);
      if (TLS_TEXT.test(t)) at('tls-value', n);
      if (ANSWER_WORDS.test(t)) at('answer-words', n);
    }
    if (ts.isCallExpression(n) && ts.isPropertyAccessExpression(n.expression) && n.expression.name.text === 'includes' && /\.split\(\s*['"]\.['"]\s*\)$/.test(n.expression.expression.getText(sf))) at('host', n);
    if (ts.isRegularExpressionLiteral(n) && FAMILY.test(n.text.slice(1, n.text.lastIndexOf('/')))) at('offering-family', n);
    // a base domain read from a wildcard host ('*.apps.io' to 'apps.io'), the gateway's read (pkg/prereq GatewayOf)
    if (ts.isCallExpression(n) && ts.isPropertyAccessExpression(n.expression) && n.expression.name.text === 'startsWith' && n.arguments[0] && ts.isStringLiteralLike(n.arguments[0]) && n.arguments[0].text === '*.') at('base-domain', n);
    if (ts.isRegularExpressionLiteral(n) && n.text.includes('\\*\\.')) at('base-domain', n);
    // a wildcard host recognised here: the server serves each address with wildcards left out
    if (ts.isCallExpression(n) && ts.isPropertyAccessExpression(n.expression) && n.expression.name.text === 'startsWith' && n.arguments[0] && ts.isStringLiteralLike(n.arguments[0]) && n.arguments[0].text === '*' && lastName(n.expression.expression) === 'host') at('wildcard', n);
    // a certificate recognised by its values (a host and an issuer): the server says which blocks are (CertificatesOf)
    if (ts.isBinaryExpression(n) && n.operatorToken.kind === ts.SyntaxKind.AmpersandAmpersandToken && [lastName(n.left), lastName(n.right)].sort().join() === 'host,issuer') at('certificate', n);
    // hosts read from a revision's placement differences: the server reads its values files (RoutesOf)
    if (ts.isPropertyAccessExpression(n) && n.name.text === 'differences' && lastName(n.expression) === 'placement') at('differences', n);
    if (ts.isRegularExpressionLiteral(n) && ISSUER_KIND.test(n.text)) at('issuer-kind', n);
    // a finding's environments split here: the server serves them as a list (Finding.envs)
    if (ts.isCallExpression(n) && ts.isPropertyAccessExpression(n.expression) && n.expression.name.text === 'split' && ts.isPropertyAccessExpression(n.expression.expression) && n.expression.expression.name.text === 'env') at('env-list', n);
    if (ts.isArrayLiteralExpression(n) && n.elements.length === 2 && n.elements.some((e) => ts.isRegularExpressionLiteral(e) && FAMILY.test(e.text.slice(1, e.text.lastIndexOf('/')))) && n.elements.some((e) => (ts.isStringLiteral(e) || ts.isNumericLiteral(e)) && /^\d{4,5}$/.test(e.text))) at('port-table', n);
    // a block's finding read per environment: the function that compares a finding's block also splits its environments
    if (ts.isBinaryExpression(n) && n.operatorToken.kind === ts.SyntaxKind.EqualsEqualsEqualsToken && ts.isPropertyAccessExpression(n.left) && n.left.name.text === 'block') {
      let f: ts.Node = n.parent;
      while (!ts.isSourceFile(f) && !ts.isFunctionLike(f)) f = f.parent;
      if (!ts.isSourceFile(f) && /\.env\b[^;]*\.split\(\s*['"],['"]\s*\)/.test(f.getText(sf))) at('answers', f);
    }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return out;
}

it('no module under src/app builds a finding the server answers', { timeout: 60000 }, () => {
  expect(SERVED.has('NoBackup') && SERVED.has('GatewayNotRunning') && SERVED.has('PROVISIONING_NONCONFORMANT'), 'the server\'s catalogs read').toBe(true);
  const found = files().flatMap(({ sf }) => builtFindings(sf));
  expect(found, 'a finding the server answers, built on the client: read it from the plan or GET /api/fleet/prerequisites (data/served.ts fromServer)').toEqual([]);
});

it('no module under src/app computes a value a prerequisite stands on', () => {
  const found = files().flatMap(({ sf }) => derived(sf));
  expect(found, 'a prerequisite value computed on the client: read the served one (GET /api/block/connection tls and keys[].example, GET /api/fleet/gateway-fit addresses, certs and domains, GET /api/block/host-suggestion, GET /api/fleet/prerequisites routes and every finding envs list and certificates, GET /api/block/host-suggestion issuer and issuers)').toEqual([]);
});

// the probe: data/prereq.ts and ConnectionEnv.svelte before R15-fields (80988d04aa), quoted, fire every role
it('the rules fire on the pre-fix client copies', () => {
  const pre = `
const PORTS: [RegExp, string][] = [[/postgres/, '5432'], [/mysql|maria/, '3306'], [/redis|valkey|cache/, '6379'], [/kafka/, '9092'], [/nats/, '4222'], [/rabbit|amqp/, '5672']];
const famOf = (offering: string) => (/postgres|mysql|maria/.test(offering) ? 'relational' : /redis|valkey|cache/.test(offering) ? 'keyValue' : '');
const tlsPrefix = (target: string) => \`\${target.replace(/[^A-Za-z0-9]+/g, '_').replace(/^_|_$/g, '').toUpperCase()}_\`;
export const tlsRecord = (app: string, cert: string, host: string, issuer: string, target: string): Tls => ({ cert, host, issuer, mount: \`/etc/tls/\${cert}/ca.crt\`, app, target, prefix: tlsPrefix(target) });
export function tlsVars(x: Tls, o: { offering: string; fam?: string; port?: string; db?: string; user?: string }): { name: string; value: string }[] {
  const uri = fam === 'relational' ? \`\${o.offering}://\${o.user ?? 'app'}@\${at}/\${db}?sslmode=verify-full&sslrootcert=\${x.mount}\` : fam === 'keyValue' ? \`rediss://\${at}\` : '';
  return [{ name: \`\${x.prefix}SSLROOTCERT\`, value: x.mount }, ...(uri ? [{ name: \`\${x.prefix}TLS_URI\`, value: uri }] : [])];
}
export const hostFor = (label: string, env: string, base: string, perEnv = true) => (!base ? '' : !perEnv || base.split('.').includes(env) ? \`\${label}.\${base}\` : \`\${label}.\${env}.\${base}\`);
export function routeSaid(ps: readonly Prereq[], route: string, env = ''): string {
  const w = waitsOn(ps, route, env);
  return w ? \`route configured, \${w}, address does not answer\` : '';
}
export const waitsOn = (ps: readonly Prereq[], route: string, env = '') =>
  [...new Set(ps.filter((p) => openPrereq(p) && p.block === route && (!env || !p.env || p.env.split(',').includes(env))).map((p) => p.short))].join(', ');
export const answersIn = (ps: readonly Prereq[], route: string, env: string) => !ps.some((p) => openPrereq(p) && p.block === route && (!p.env || p.env.split(',').includes(env)));
const s = { code: 'NoBackup', text: 'x' };`;
  const hits = derived(parsed('app/data/prereq.ts', pre));
  for (const role of ['port-table', 'offering-family', 'env-name', 'tls-value', 'host', 'answer-words', 'answers']) expect(hits.some((h) => h.startsWith(role + ' ')), role).toBe(true);
  expect(hits.filter((h) => h.startsWith('answers ')), 'waitsOn and answersIn').toHaveLength(2);
  expect(hits.filter((h) => h.startsWith('host ')), 'the host template and its environment test').toHaveLength(3);
  expect(builtFindings(parsed('app/x.ts', pre))).toHaveLength(1);
  // the name a template reads is the one in scope: a same-named domain variable inside another function is not it
  const scoped = `
$effect(() => { const f = followDomain; });
const key = (i: number, f: string) => \`\${i}.\${f}\`;
const near = () => { const f = baseDomain(); return \`\${i}.\${f}\`; };`;
  expect(derived(parsed('app/x.svelte', scoped)).filter((h) => h.startsWith('host ')), 'only the template whose f is read from a domain').toHaveLength(1);
  // ConnectionEnv's example value and the builder's prefixed name suggestion (canvas envSuggest)
  const ce = `
const ex = (k: string) => (/^(uri|url|dsn)$/.test(k) ? \`\${offering}://app:<password>@\${cfgName || offering}\${port ? ':' + port : ''}\${/postgres|mysql|maria/.test(offering) ? '/' + db : ''}\` : '');
const up = (s: string) => s.replace(/[^A-Za-z0-9]+/g, '_').replace(/^_|_$/g, '').toUpperCase();
const sugg = (p: string, k: string) => p + '_' + k;`;
  const ch = derived(parsed('app/views/arrives/ConnectionEnv.svelte', ce));
  expect(ch.filter((h) => h.startsWith('offering-family '))).toHaveLength(1);
  expect(ch.filter((h) => h.startsWith('env-name '))).toHaveLength(1);
  // canvas hostSuggest, databox domainsFrom and the service page's per-environment to-dos before R15-fields (604239f661)
  const more = `
export function hostSuggest(c: Canvas, target: CNode, scope: string, domains: readonly string[], issuer = ''): string {
  const d = domains.find((x) => !x.includes('*'));
  const outside = d ? (target.kind === 'service' ? \`\${target.name}.\${d}\` : \`\${target.name}.\${scope}.\${d}\`) : '';
}
const WILD = /"host(?:name)?":"\\*\\.([^"]+)"/;
const once = Object.fromEntries(cfgs.map((x) => [x.name, Object.entries(x.values).find(([k, v]) => /host(name)?$/i.test(k) && v.startsWith('*.'))?.[1].slice(2) ?? '']));
const todos = (e: string) => openSaid(prereqs.filter((p) => !p.env || p.env.split(',').includes(e)));`;
  const mh = derived(parsed('app/views/arrives/canvas.ts', more));
  expect(mh.filter((h) => h.startsWith('host ')), 'both certificate host templates').toHaveLength(2);
  expect(mh.filter((h) => h.startsWith('base-domain ')), 'the wildcard regex and the wildcard read').toHaveLength(2);
  expect(mh.filter((h) => h.startsWith('env-list ')), 'the per-environment split').toHaveLength(1);
  // databox waitingIn and routeHosts, the service page's certificates and wildcard and canvas issuerHint and defaultIssuer
  // before R15-fields (24c3039e72)
  const last = `
const certs = (boxes ?? []).filter((b) => b.values.host && b.values.issuer).flatMap((b) => b);
const diffsOf = (d: unknown): Diff[] => (d as { service?: { placement?: { differences?: Diff[] } } } | null)?.service?.placement?.differences ?? [];
const host = x.byEnv[r.env] || (x.host.startsWith('*') ? '' : x.host);
const INTERNAL = /internal|private|cluster/i, PUBLIC = /public|letsencrypt|acme/i;
export const issuerHint = (name: string) => INTERNAL.test(name) ? 'trusted only inside the platform: for connections between blocks in the cluster, such as an app to its database'
  : PUBLIC.test(name) ? 'trusted by browsers and outside clients: for a host people open from the internet' : 'an issuer your platform team allows: ask it which one fits';`;
  const lh = derived(parsed('app/data/api/databox.ts', last));
  for (const [role, n] of [['certificate', 1], ['differences', 1], ['wildcard', 1], ['issuer-kind', 2], ['answer-words', 2]] as const) expect(lh.filter((h) => h.startsWith(role + ' ')), role).toHaveLength(n);
});
