<script lang="ts">
  import { newestSaid } from '../data/facts.registry.ts';
  import { figAttrs } from '../data/figures.ts';
import { regsDown } from '../data/facts.ts';
  import { chainObjs, readAuditAbout, type AuditPage } from '../data/ax/reads.ts';
  // audSection() (frontend-01): a page's compact Audit log section about its objects only, an embedded Timeline (#600 M16): the newest three
  // events of get-audit (data/api/audit.ts readAuditAbout, read by the page's load), with its newest object's chain and the command folded
  // under one disclosure, so the section stays quiet beside the page (maintainer feedback 5, 2026-12-16). The
  // server answers within the viewer's view, so what a role may not read is a hidden count; a registry that did not
  // answer makes the answer partial, and an answer Pacto could not read says unknown, never none.
  // ref: what the section is about as the CLI names it (pacto fleet audit --object <ref>); it also names the heading, so
  // two sections on one page keep their own. env: one environment (Delivery). match: a digest or name@version.
  // home: where every event's object lives when the page knows it. fold: in a zoom card the section folds, so the card
  // keeps its size until the reader opens it. page undefined: still reading. read: a zoom card's section, which reads its
  // own (a live refresh keeps the answer on screen until the new one lands; another object or environment starts empty).
  import Cli from './Cli.svelte';
  import Fold from './Fold.svelte';
  import Timeline from './Timeline.svelte';
  import ChainOne from './ChainOne.svelte';
  import { plural, withQ } from './kit.ts';
  import { drill } from './drill.ts';
  import { latest } from './resource.svelte.ts';
  import { sectionSubject, eventsAbout, scopeChip, readFrom } from '../data/ax/events.ts';
  import { sectionAuditHref, auditKeys } from '../data/auditKeys.ts';
  let { page: given, objs, ref, label = objs[0] ?? ref, env = '', match = '', home = '', fold = false, read = false }: { page?: AuditPage | null; objs: string[]; ref: string; label?: string; env?: string; match?: string; home?: string; fold?: boolean; read?: boolean } = $props();
  const own = latest(() => (read ? readAuditAbout(objs, { env, match }) : null), () => `${objs.join(',')}\n${env}\n${match}`);
  const page = $derived(read ? own.value : given);
  // R6-16 (RC33): only the events about this exact object (data/ax/events.ts), never every service the page mentions; a
  // filtered answer counts what it keeps, a group's (team, domain, cluster) its members' events as the server counts them
  const subj = $derived(sectionSubject(ref, env, objs));
  const vis = $derived(eventsAbout(page?.events ?? [], subj, objs));
  const n = $derived(subj.group ? page?.total ?? vis.length : vis.length);
  const L = $derived(vis.slice(0, 3));
  const down = $derived(regsDown(page?.registries).map((r) => r.registry));
  const sub = $derived(n ? `${plural(n, 'event')} about ${label}${newestSaid(n, L)}` : `about ${label}`);
  const cmd = $derived(`pacto fleet audit --object ${ref}`);
  const hid = $derived('audm-' + ref.replace(/[^A-Za-z0-9_-]+/g, '-'));
  // Open in Audit log is the drill of the one pattern: the log opens on this filter and offers the way back here
  // a group's log opens as one scope (scope= names it, one chip on the log), never one chip per member (R6-16)
  // R11-08 (RC33): the log opens filtered to this object only: never an environment the person did not choose there (a data
  // box's first environment read "0 events" for events recorded with no environment)
  const href = $derived(sectionAuditHref(objs, { match, scope: subj.group && !subj.members ? scopeChip(subj, label) : '' }, label));
  // R5-17 (RC51): what waits on this object (sent and not read back yet, or waiting for a person) heads its section with
  // pending wording until its record lands in the log, from the one write path's registry
  import { pendingOps, pendingSaid } from '../data/facts.ts';
  const waiting = $derived([...new Map(auditKeys(ref).flatMap((k) => pendingOps(k)).map((p) => [p.id, p])).values()]);
</script>

{#snippet body()}
  {#if waiting.length}<ul class="rows aud-pending" aria-label="Not in the log yet">{#each waiting as p (p.id)}<li data-aud-pending={p.op}><span class="tag">pending</span> <span class="more">{pendingSaid(p)}</span></li>{/each}</ul>{/if}
  {#if page === undefined}<p class="more">Reading the Audit log…</p>
  {:else if page === null}<p class="more">Pacto could not read the Audit log, so events about {label} are unknown.</p>
  {:else if L.length}<Timeline events={L} mini {home} back={label} label="Events about {label}" />
  {:else}<p class="more">No event about {label} in the connected registries yet.</p>{/if}
  {#if page && readFrom(subj, objs, page.total, vis.length)}<p class="more" data-aud-read {...figAttrs('audit.events', ref)} data-fig-value={vis.length}>{readFrom(subj, objs, page.total, vis.length)}</p>{/if}
  {#if page?.hidden}<p class="more aud-hid" {...figAttrs('audit.hidden', ref)} data-fig-value={page.hidden}>{plural(page.hidden, 'event')} about {label} hidden: your role may not read them.</p>{/if}
  {#if down.length}<p class="more">{down.join(', ')} did not answer: events stored there are unknown.</p>{/if}
  <p class="more"><a {href}>Open in Audit log</a></p>
  {@const c = page ? chainObjs(page.events ?? [])[0] : undefined}
  <details class="aud-more"><summary>{c?.subj.length ? 'Chain and command' : 'Command'}</summary>{#if page && c?.subj.length}<div class="ch aud-mchain"><ChainOne mini filtered o={c} max={3} window={!!page.next} /></div>{/if}<Cli s={cmd} mcp={`pacto_fleet_audit {object: "${ref}"${env ? `, env: "${env}"` : ''}}`} /></details>
{/snippet}
{#if fold}<section class="aud-mini aud-fold" aria-label="Audit log" aria-busy={page === undefined} data-aud-ref={ref} data-aud-cmd={cmd}><Fold title="Audit log" summary={sub}>{@render body()}</Fold></section>
{:else}<section class="sec aud-mini" aria-labelledby={hid} aria-busy={page === undefined} data-aud-ref={ref} data-aud-cmd={cmd}><h2 class="h4" id={hid}>Audit log <span class="more">{sub}</span></h2>{@render body()}</section>{/if}
