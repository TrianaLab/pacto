<script lang="ts">
  import { heldFigure } from '../../data/facts.registry.ts';
  import { figAttrs } from '../../data/figures.ts';
  import { traceTone } from '../../data/ax/delivery.ts';
  import Calm from '../../kit/Calm.svelte';
  // dlvPublished(): every published version, who signed it and where it runs, and the publishes and
  // promotes Pacto refused.
  import DlvHead from './DlvHead.svelte';
  import Pager from '../../kit/Pager.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Station from '../../kit/Station.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Table from '../../kit/Table.svelte';
  import Cli from '../../kit/Cli.svelte';
  import { detailHref, fmt, plural, classWords } from '../../kit/kit.ts';
  import { sigOf } from '../../kit/vocab.ts';
  import Sw from '../../kit/Sw.svelte';
  import { whereRuns } from './delivery.ts';
  import { copyText } from '../../ui.svelte.ts';
  import { PUB_PER, pullRef, type DeliveryPublished } from '../../data/delivery.ts';
  import type { Route } from '../../router.ts';
  import type { CodeSpec } from '../../ui.svelte.ts';
  import NextStep from '../../kit/NextStep.svelte';
  import { attention, nextOf } from '../../data/attention.svelte.ts';
  type Refusal = { service: string; version?: string; reason?: string; code?: string; stage?: string };
  let { P, refused, code = null, route, teams = null }: { P: DeliveryPublished; refused: Refusal[] | null; code?: CodeSpec | null; route: Route; teams?: string[] | null } = $props();
  type V = { _muted?: boolean; svc: string; ver: string; sig: string; where: string[]; digest: string; ref: string };
  const rows = $derived((P.services ?? []).filter((s) => s.versions?.length).map((s): V => { const v = s.versions![0]; return { svc: s.service, ver: v.version ?? '', sig: v.signature, where: whereRuns(s.versions!), digest: v.digest, ref: pullRef(v.repository ?? '', v.version ?? '', v.digest) || v.digest }; }));
  const c = $derived(P.counts);
  // what happens next to a version an environment does not run yet (cold test 5 rule b): the one model the builder's
  // publish result and the service page read (nextOf), for a version a decision waits on or an older one runs somewhere
  const A = $derived(attention());
  const nextFor = (v: V) => (A?.decide.some((d) => d.svc === v.svc && d.ver === v.ver) || v.where.some((w) => w.endsWith(')')) ? nextOf(A, v.svc, v.ver) : null);
  // the server pages by service; a page past the end reads the last one
  const per = $derived(P.page?.limit || PUB_PER);
  const pg = $derived(P.page ? Math.floor(P.page.offset / per) + 1 : 1);
  // a refusal as a person reads it: the digest is 'this artifact' and the command it points at stays in the tooltip
  const plainReason = (x: string) => x.replace(/sha256:[0-9a-f]+/g, 'this artifact').replace(/:? see pacto .*$/, '');
</script>

<DlvHead cur="published" purpose="Every published version, who signed it and where it runs." asOf={P.asOf} {code} {teams} />
<Fig question="Can every version be traced to its build?" key={false}><div class="flow"><Station name="published" sub="{plural(c.versions, 'version')} of {plural(c.services, 'service')}" state="ok" /><span class="arrow"></span><Station name="signed bundle" sub="{fmt(c.signed)} verified · {fmt(c.unsigned)} unsigned{c.unknown ? ` · ${fmt(c.unknown)} unknown` : ''}" state={traceTone(c)} /><span class="arrow"></span><Station name="running" sub="{plural(c.running, 'service')} on a Stage" state="ok" /></div></Fig>
<section class="sec" aria-labelledby="pb-h"><h2 id="pb-h">Newest versions <span class="more" {...figAttrs('delivery.published')}>{P.page?.total ?? heldFigure('delivery.published', rows).total}</span></h2><div class="card"><ol class="hl3" aria-label="versions">{#each rows as v (v.svc)}{@const nx = nextFor(v)}<li><span class="t1"><a href={detailHref('svc', v.svc)}>{v.svc} {v.ver}</a></span><span class="s"><Sw status={sigOf(v.sig)[0]} word={sigOf(v.sig)[1]} /> · {v.where.length ? `in ${v.where.join(', ')}` : 'not running on a Stage'}</span>{#if nx}<NextStep n={nx} />{/if}{#if v.digest}<span class="s"><button type="button" class="btn sm" data-copy={v.ref} title={v.ref} aria-label="Copy digest {v.ref}" onclick={() => copyText(v.ref, 'Copied')}>Copy digest</button></span>{/if}</li>{/each}</ol><Pager k="pbp" n={P.page?.total ?? rows.length} {per} p={pg} label="services" /></div></section>
<section class="sec" aria-labelledby="pr-h"><h2 id="pr-h">Refused</h2>{#if refused === null}<p class="more">Pacto could not read the refusals: unknown, not none.</p>{:else if refused.length}<div class="cards">{#each refused.slice(0, 12) as r, i (i)}<article class="dcard err"><h3>{r.service}{r.version ? ' ' + r.version : ''}</h3><p title={r.reason || undefined}>{classWords(plainReason(r.reason || r.code || ''))}</p></article>{/each}</div>{:else}<Calm>Pacto refused no publish here.</Calm>{/if}</section>
<Tv n={rows.length}><Table cols={[{ l: 'Version', w: '40%', v: (v: V) => `${v.svc} ${v.ver}` }, { l: 'Where', w: '25%', v: (v: V) => v.where.join(', ') }, { l: 'Digest', w: '35%', v: (v: V) => v.digest }]} rows={rows} page={+(route.query.get('page') || 1)} label="Published" /></Tv>
<Cli s="pacto delivery lifecycle" mcp="pacto_delivery_lifecycle" />
