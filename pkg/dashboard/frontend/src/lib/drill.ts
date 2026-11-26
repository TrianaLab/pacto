/**
 * The problem drill (#600 D4): one problem explained on one zoomable canvas, in to its
 * origin and out to its impact, with a breadcrumb. This module turns a problem (an
 * attention item) and the details of the entities it touches into levels; the overlay
 * draws each level with the shared FocusFigure. The URL carries the problem and the
 * path: `?drill=<id>&dp=<level,level>`.
 *
 * ponytail: the levels read the attention item and the entity details that exist
 * today. GET /api/fleet/related (510-S10, R-3) and the promotion readiness gate (R-8)
 * are not served yet, so the provider of a range comes from the item's label and the
 * promotions a readiness gap blocks stay unknown; swap the source here when they land.
 */

export type Tone = 'ok' | 'warn' | 'err' | 'unknown' | 'neutral' | 'accent';
export type Story = 'range' | 'undeclared' | 'runtime' | 'readiness' | 'gap' | 'cluster' | 'outage' | 'other';

export interface Ref { kind?: string; key: string; label?: string; href?: string; businessDomain?: string; status?: string }
export interface Preview { total?: number; items?: Ref[] | null }
export interface DrillItem {
  entity: Ref;
  service?: string;
  label: string;
  severity: string;
  code: string;
  category: string;
  summary: string;
  reason: string;
  nextStep?: string;
  nextAction?: { verb?: string; cli?: string } | null;
  caller?: Ref | null;
  check?: string;
}
export interface DrillFinding { code: string; message: string; contractPath?: string; severity?: string }
export interface DrillInput {
  item: DrillItem;
  /** The detail of the service the problem belongs to, when it has one. */
  service?: {
    entity: Ref;
    domain?: string;
    ownership?: { ref?: Ref | null } | null;
    dependents?: Preview;
    dependencies?: Preview;
    currentRevision?: Ref | null;
  } | null;
  /** The detail of the problem's own entity when it is no service (target, revision, source, external). */
  subject?: {
    findings?: { total?: number; items?: DrillFinding[] | null };
    entities?: Preview;
    health?: string;
    consumers?: { service: Ref }[] | null;
  } | null;
  /** True when the snapshot behind the answers is incomplete: a missing item is unknown. */
  partial: boolean;
}

export interface DrillNode { label: string; sub?: string; tone?: Tone; href?: string; ent?: string; problem?: { reason: string; href: string } }
export interface DrillSide { title: string; nodes: DrillNode[]; total?: number }
export interface DrillLevel {
  id: string;
  crumb: string;
  /** The question the level answers. */
  title: string;
  /** The answer in words: the level is complete without its drawing. */
  answer: string;
  center: { label: string; sub?: string; tone?: Tone };
  left?: DrillSide | null;
  right?: DrillSide | null;
}
export interface DrillModel {
  story: Story;
  /** One sentence: what is wrong. */
  headline: string;
  /** From the fleet in to the origin, in order. */
  chain: DrillLevel[];
  /** The index in chain the drill opens at. */
  start: number;
  /** Out to what the problem affects. */
  impact: DrillLevel;
  /** What fixes it, or who to contact. */
  action: { nextStep?: string; nextAction?: DrillItem['nextAction']; accept?: { key: string; name: string }; contact?: Ref };
}

const SEP = '~';

/** drillId names one problem in the URL: its code, its entity and its service. */
export function drillId(it: Pick<DrillItem, 'code' | 'entity' | 'service'>): string {
  return [it.code, it.entity.kind ?? '', it.entity.key, it.service ?? ''].join(SEP);
}

/** parseDrillId reads drillId back; null when it is no drill id. */
export function parseDrillId(id: string): { code: string; kind: string; key: string; service: string } | null {
  const p = id.split(SEP);
  if (p.length < 4 || !p[0] || !p[2]) return null;
  // A key may hold the separator: everything between the kind and the service is the key.
  return { code: p[0], kind: p[1], key: p.slice(2, -1).join(SEP), service: p[p.length - 1] };
}

/** storyOf is the story a problem tells, from its category and the kind of its entity. */
export function storyOf(it: Pick<DrillItem, 'category' | 'entity'>): Story {
  switch (it.category) {
    case 'out-of-range': return 'range';
    case 'undeclared': return 'undeclared';
    case 'readiness': return 'readiness';
    case 'knowledge': return 'gap';
    case 'cluster': return 'cluster';
  }
  if (it.entity.kind === 'target') return 'runtime';
  if (it.entity.kind === 'source') return 'cluster';
  if (it.entity.kind === 'external') return 'outage';
  return 'other';
}

const KIND_PLURAL: Record<string, string> = {
  service: 'services', revision: 'revisions', target: 'targets', owner: 'owners', source: 'sources',
  domain: 'domains', offering: 'offerings', external: 'externals',
};
const hrefOf = (r: Ref | null | undefined): string =>
  !r ? '' : r.href ? `#${r.href.replace(/^#?\/?/, '/')}` : `#/fleet/${KIND_PLURAL[r.kind ?? 'service'] ?? 'services'}/${encodeURIComponent(r.key)}`;
const toneOf = (severity: string): Tone => (severity === 'error' ? 'err' : severity === 'warning' ? 'warn' : 'unknown');
const refNode = (r: Ref, extra: Partial<DrillNode> = {}): DrillNode => ({ label: r.label || r.key, href: hrefOf(r), ent: `${r.kind ?? 'service'}:${r.key}`, ...extra });
const side = (title: string, p: Preview | null | undefined, extra: Partial<DrillNode> = {}): DrillSide => ({
  title, nodes: (p?.items ?? []).map((r) => refNode(r, extra)), total: p?.total ?? p?.items?.length ?? 0,
});

/**
 * known counts what a list shows in words, saying unknown when the answer behind it is
 * partial or cut: a missing item is never "none".
 */
export function known(n: number, total: number, partial: boolean, noun: string): string {
  const words = `${n} ${noun}${n === 1 ? '' : 's'}`;
  if (total > n) return `${words} shown of ${total}`;
  if (partial) return n ? `${words} Pacto sees; others are unknown because the snapshot is incomplete` : `Unknown: the snapshot is incomplete, so Pacto cannot say there are none`;
  return n ? words : `No ${noun}s`;
}

/** The levels every story starts with: the fleet, the domain when known, the service. */
function frame(inp: DrillInput, tone: Tone): DrillLevel[] {
  const s = inp.service;
  const svcName = s?.entity.label || s?.entity.key || inp.item.service || inp.item.entity.label || inp.item.entity.key;
  const domain = s?.entity.businessDomain || s?.domain || inp.item.entity.businessDomain || '';
  const svc: DrillNode = { label: svcName, tone, href: s ? hrefOf(s.entity) : hrefOf(inp.item.entity), ent: s ? `service:${s.entity.key}` : undefined };
  const out: DrillLevel[] = [];
  const domNode: DrillNode = { label: domain, sub: 'domain', tone, href: `#/fleet/domains/${encodeURIComponent(domain)}`, ent: `domain:${domain}` };
  out.push({
    id: 'fleet', crumb: 'Fleet', title: 'Where in the fleet is it?',
    answer: domain ? `It sits in the ${domain} domain.` : `It sits in ${svcName}; no contract names its domain.`,
    center: { label: 'Fleet', tone: 'accent' }, right: { title: 'Where the problem is', nodes: [domain ? domNode : svc] },
  });
  if (domain) {
    out.push({
      id: 'domain', crumb: `${domain} domain`, title: `Which ${domain} service carries it?`, answer: `${svcName} carries it.`,
      center: { label: domain, sub: 'domain', tone }, right: { title: 'Service', nodes: [svc] },
    });
  }
  if (s) {
    const cons = s.dependents?.items?.length ?? 0;
    out.push({
      id: 'service', crumb: svcName, title: `What is around ${svcName}?`,
      answer: `${known(cons, s.dependents?.total ?? cons, inp.partial, 'consumer')}; ${s.dependencies?.total ?? s.dependencies?.items?.length ?? 0} declared dependencies.`,
      center: { label: svcName, sub: s.ownership?.ref?.label, tone },
      left: side(`Calls ${svcName}`, s.dependents), right: side(`${svcName} calls`, s.dependencies),
    });
  }
  return out;
}

/** The provider a range or undeclared-call item names: "a depends on b", "a calls b". */
export function otherEnd(label: string, verb: 'depends on' | 'calls'): string {
  const i = label.indexOf(` ${verb} `);
  return i === -1 ? '' : label.slice(i + verb.length + 2);
}

function origin(story: Story, inp: DrillInput, tone: Tone): DrillLevel[] {
  const it = inp.item;
  const svcName = inp.service?.entity.label || it.service || it.entity.label || it.entity.key;
  const rev = inp.service?.currentRevision ?? (it.entity.kind === 'revision' ? it.entity : null);
  const revNode = (sub: string): DrillNode => (rev ? refNode(rev, { sub }) : { label: `${svcName}'s contract`, sub });
  switch (story) {
    case 'range': {
      const to = otherEnd(it.label, 'depends on');
      return [
        { id: 'dependency', crumb: `dependency ${to}`, title: `Why does ${to} not fit?`, answer: it.reason,
          center: { label: `${svcName} → ${to}`, sub: 'declared dependency', tone },
          left: { title: 'Declared in', nodes: [revNode('the contract')] },
          right: { title: 'Provider', nodes: to ? [{ label: to, href: `#/fleet/services/${encodeURIComponent(to)}`, ent: `service:${to}`, tone: 'neutral' }] : [] } },
        { id: 'field', crumb: 'contract field', title: 'Where does the contract say it?', answer: `dependencies[].compatibility in ${rev?.label || `${svcName}'s contract`} names the accepted range.`,
          center: { label: 'dependencies[].compatibility', sub: rev?.label, tone }, right: { title: 'Contract', nodes: [revNode('open the contract')] } },
      ];
    }
    case 'undeclared': {
      const caller = it.caller?.label || it.label.split(' calls ')[0];
      const to = otherEnd(it.label, 'calls');
      return [
        { id: 'call', crumb: `call ${caller} → ${to}`, title: 'Which call is not in a contract?', answer: it.reason,
          center: { label: `${caller} → ${to}`, sub: 'observed call, not in the contract', tone },
          left: { title: 'Caller', nodes: [it.caller ? refNode(it.caller) : { label: caller }] },
          right: { title: 'Called', nodes: to ? [{ label: to, href: `#/fleet/services/${encodeURIComponent(to)}`, ent: `service:${to}` }] : [] } },
        { id: 'contract', crumb: 'contract', title: 'What would declare it?', answer: it.nextStep || it.reason,
          center: { label: 'dependencies', sub: `${caller}'s contract`, tone }, right: { title: 'Contract', nodes: [revNode('declares no such dependency')] } },
      ];
    }
    case 'runtime': {
      const f = inp.subject?.findings?.items ?? [];
      const target: DrillLevel = {
        id: 'target', crumb: it.entity.label || it.entity.key, title: `What did Pacto find on ${it.entity.label || it.entity.key}?`,
        answer: f.length ? `${known(f.length, inp.subject?.findings?.total ?? f.length, false, 'finding')}. ${it.reason}.` : it.reason,
        center: { label: it.entity.label || it.entity.key, sub: it.summary, tone },
        right: { title: 'Findings', nodes: f.map((x) => ({ label: x.code, sub: x.message, tone: toneOf(x.severity ?? it.severity) })), total: inp.subject?.findings?.total },
      };
      if (!f.length) return [target];
      return [target, {
        id: 'finding', crumb: f[0].code, title: 'Which contract path does it contradict?', answer: f[0].message,
        center: { label: f[0].contractPath || 'the contract', sub: f[0].code, tone }, right: { title: 'Contract', nodes: [revNode('the declared value')] },
      }];
    }
    case 'readiness': {
      const check = it.check || '';
      return [
        { id: 'check', crumb: check ? `check ${check}` : 'readiness', title: 'Which readiness check fails?', answer: it.reason,
          center: { label: rev?.label || svcName, sub: 'readiness', tone },
          right: { title: 'Check to evidence', nodes: check ? [{ label: check, sub: 'earns no full credit', tone }] : [] } },
        { id: 'evidence', crumb: 'evidence', title: 'What evidence would fix it?', answer: it.nextStep || it.reason,
          center: { label: check ? `readiness.checks ${check}` : 'readiness', sub: rev?.label, tone }, right: { title: 'Contract', nodes: [revNode('open the readiness section')] } },
      ];
    }
    case 'gap':
      return [{ id: 'section', crumb: 'section', title: 'What does the contract leave out?', answer: `${it.summary}: ${it.reason}.`,
        center: { label: it.summary, sub: it.code, tone }, right: { title: 'Contract', nodes: [revNode('open the contract')] } }];
    case 'cluster': {
      const e = inp.subject?.entities;
      return [{ id: 'source', crumb: it.entity.label || it.entity.key, title: `What does ${it.entity.label || it.entity.key} report?`, answer: it.reason,
        center: { label: it.entity.label || it.entity.key, sub: inp.subject?.health || it.summary, tone }, right: side('What it reports', e) }];
    }
    case 'outage': {
      const cons = inp.subject?.consumers ?? [];
      return [{ id: 'external', crumb: it.entity.label || it.entity.key, title: `What is wrong with ${it.entity.label || it.entity.key}?`, answer: it.reason,
        center: { label: it.entity.label || it.entity.key, sub: it.summary, tone },
        left: { title: 'Consumers', nodes: cons.map((c) => refNode(c.service)) } }];
    }
  }
  return [{ id: 'origin', crumb: it.entity.label || it.entity.key, title: it.summary, answer: it.reason,
    center: { label: it.entity.label || it.entity.key, sub: it.code, tone }, right: { title: 'Open', nodes: [refNode(it.entity)] } }];
}

function impact(story: Story, inp: DrillInput, tone: Tone): DrillLevel {
  const it = inp.item;
  const label = inp.service?.entity.label || it.entity.label || it.entity.key;
  if (story === 'readiness') {
    return { id: 'impact', crumb: 'impact', title: 'Which promotions does it block?',
      answer: 'Unknown: Pacto does not read the promotion readiness gate yet, so the promotions this holds back are unknown.',
      center: { label, sub: it.summary, tone }, right: side(`Calls ${label}`, inp.service?.dependents) };
  }
  if (story === 'cluster') {
    const e = inp.subject?.entities;
    const n = e?.items?.length ?? 0;
    return { id: 'impact', crumb: 'impact', title: 'Which answers turned unknown?', answer: `${known(n, e?.total ?? n, inp.partial, 'answer')} from this source count as unknown, never as fine.`,
      center: { label, sub: it.summary, tone }, right: side('Read through it', e, { tone: 'unknown' }) };
  }
  if (story === 'outage') {
    const cons = inp.subject?.consumers ?? [];
    return { id: 'impact', crumb: 'impact', title: `Who feels ${label} failing?`, answer: `${known(cons.length, cons.length, inp.partial, 'consumer')} call it directly.`,
      center: { label, sub: it.summary, tone }, right: { title: 'Consumers', nodes: cons.map((c) => refNode(c.service, { tone: 'unknown' })) } };
  }
  const d = inp.service?.dependents;
  const n = d?.items?.length ?? 0;
  return { id: 'impact', crumb: 'impact', title: `Who does it reach beyond ${label}?`, answer: `${known(n, d?.total ?? n, inp.partial, 'consumer')} call ${label}.`,
    center: { label, sub: it.summary, tone }, right: side(`Calls ${label}`, d) };
}

/** buildDrill lays out one problem's levels, in and out. */
export function buildDrill(inp: DrillInput): DrillModel {
  const it = inp.item;
  const story = storyOf(it);
  const tone = toneOf(it.severity);
  const head = frame(inp, tone);
  const chain = [...head, ...origin(story, inp, tone)];
  const svcName = inp.service?.entity.label || it.service || '';
  return {
    story,
    headline: `${it.label}: ${it.reason}`,
    chain,
    // Open at the last level before the origin: the context is on screen, one zoom from the cause.
    start: Math.max(0, head.length - 1),
    impact: impact(story, inp, tone),
    action: {
      nextStep: it.nextStep,
      nextAction: it.nextAction,
      accept: story === 'range' && inp.service ? { key: inp.service.entity.key, name: svcName } : undefined,
      contact: inp.service?.ownership?.ref ?? undefined,
    },
  };
}

/** The ids of a path along the model: a prefix of the chain, optionally ending in impact. */
export function drillPath(m: DrillModel, dp: string): string[] {
  const ids = m.chain.map((l) => l.id);
  const want = dp ? dp.split(',') : ids.slice(0, m.start + 1);
  const out: string[] = [];
  for (const id of want) {
    if (id === 'impact') { out.push(id); break; }
    if (ids[out.length] !== id) break;
    out.push(id);
  }
  return out.length ? out : ids.slice(0, m.start + 1);
}

/** levelAt is the level a path ends on. */
export function levelAt(m: DrillModel, path: string[]): DrillLevel {
  const last = path[path.length - 1];
  return last === 'impact' ? m.impact : m.chain.find((l) => l.id === last) ?? m.chain[0];
}

/** zoomIn is the path one level closer to the origin, or null at the origin or on the impact. */
export function zoomIn(m: DrillModel, path: string[]): string[] | null {
  if (path[path.length - 1] === 'impact' || path.length >= m.chain.length) return null;
  return [...path, m.chain[path.length].id];
}

/** showImpact is the path out to what the problem affects from where the reader is. */
export function showImpact(path: string[]): string[] {
  return path[path.length - 1] === 'impact' ? path : [...path, 'impact'];
}

/** stepBack is the path one level out, or null when the drill closes. */
export function stepBack(path: string[]): string[] | null {
  return path.length > 1 ? path.slice(0, -1) : null;
}
