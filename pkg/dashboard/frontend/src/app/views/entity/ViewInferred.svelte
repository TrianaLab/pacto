<script lang="ts">
  import { identity } from '../../kit/human.ts';
  import { toneOf } from '../../data/states.ts';
  import LoadError from '../../kit/LoadError.svelte';
import { seenTone } from '../../data/facts.ts';
  import Calm from '../../kit/Calm.svelte';
  import Cli from '../../kit/Cli.svelte';
  import { tick } from 'svelte';
  import TodoRail from '../../kit/TodoRail.svelte';
  import PageHeader from '../../PageHeader.svelte';
  // viewInferred: a service nobody declared (Found running), titled by its workload name, its one primary Describe it in a
  // contract, which adopts its running workload in Build a service (D3). What Pacto saw on the left, what a contract would
  // say on the right, then the drafts someone saved for it: Accept or Edit on a draft opens Declare this service (the
  // fields a source proposes, picked one by one, then the one Declare dialog: the server's plan, signed as yourself or
  // saved as a draft for its owner). Nothing is accepted until a person signs; a range nobody proposes stays unknown.
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus from '../../kit/Focus.svelte';
  import Fold from '../../kit/Fold.svelte';
  import OpsGroup from './OpsGroup.svelte';
  import SecSection from './SecSection.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import type { DelItem } from '../../kit/del.ts';
  import { mayWithdraw, objRef, door, writeDoor } from '../../kit/acting.ts';
  import Act from '../../kit/Act.svelte';
  import { detailHref, q } from '../../kit/kit.ts';
  import Declare, { withdrawDraft, type DraftRef } from '../../kit/Declare.svelte';
  import { ApiError } from '../../data/shell/session.ts';
  import { targetParts, declareHref, type InferredModel } from '../../data/shell/entity.ts';
  import { fieldState, cannotSignWhy } from '../../data/status.ts';
  let { m }: { m: InferredModel } = $props();

  let loaded = $state<DraftRef | null>(null), editing = $state<DraftRef | null>(null);
  const plan = $derived(m.declare?.plan);
  const version = $derived(plan?.version || '0.1.0');
  let accept = $state<Record<string, boolean>>({});
  const on = (f: InferredModel['fields'][number]) => accept[f.path] ?? f.accepted;
  // a field reads by its last name and value (payments-service: ^2.1.0), its whole path in the line under it, so the drawing
  // beside the rail keeps every value whole
  const spec = $derived({
    center: { label: m.name, sub: `${version} proposed`, tone: 'inferred', ent: 'svc:' + m.name },
    lt: 'What Pacto saw', rt: 'What the contract would say',
    left: [...m.seen.map((x) => ({ label: x.label, sub: x.sub, tone: toneOf('evidence.provenance', x.how), ent: 'src:' + x.src, href: x.src ? detailHref('src', x.src) : undefined, edge: { label: x.how, style: (x.how === 'observed' ? 'solid' : 'dash') as 'solid' | 'dash' } })),
      ...m.sources.filter((s) => !m.seen.some((x) => x.src === s.key)).map((s) => ({ label: s.label, sub: s.status, tone: seenTone(s.status), ent: 'src:' + s.key, href: detailHref('src', s.key), edge: { label: 'observed', style: 'solid' as const } }))],
    right: m.fields.map((f) => { const st = fieldState(f.accepted); return { label: `${f.path.split('.').pop()}: ${f.value}`, sub: `${f.path} · ${st.word} · ${f.source}`, tone: st.tone, pk: f.accepted ? undefined : `gap:${m.name}`, edge: { label: st.edge, style: st.style } }; }),
  });
  // the "3 waiting · one from an agent, unsigned": how many wait, and the unsigned ones by who asked
  const draftsSum = $derived.by(() => {
    // the server's total of drafts waiting (draftsTotal); which of them are unsigned and from an agent, in words
    const D = m.declare?.drafts ?? [], u = D.filter((d) => !d.signed), agents = u.length > 0 && u.every((d) => d.asker.class === 'agent');
    // how many wait is the drafts list's own (its pager): the summary says whether, and whose
    return `${(m.declare?.draftsTotal ?? 0) ? 'waiting' : 'none waiting'}${u.length ? ` · ${u.length === D.length ? 'all' : 'some'}${agents ? ' from agents' : ''}, unsigned` : ''}`;
  });
  // the Withdraw draft: with the drafts open, the newest draft the reader may withdraw (the one author rule, kit/del.ts
  // mayDel: its author, or the team that owns the service for a draft an agent proposed); the workload stays inferred
  type Drafted = NonNullable<NonNullable<typeof m.declare>['drafts']>[number];
  const byOf = (d: Drafted) => (d.asker.class === 'agent' ? `agent:${d.asker.subject || d.onBehalfOf || 'unsigned'}` : d.asker.subject || d.onBehalfOf || '');
  const ref = $derived(objRef('service', m.name));
  const dels = $derived.by<DelItem[]>(() => {
    if (!q().get('drafts')) return [];
    // RC85: a draft whose answer still loads is kept: DelMenu draws its Withdraw busy until the answer lands, never dropped
    const d = (m.declare?.drafts ?? []).find((x) => x.digest && door(mayWithdraw({ ref }, byOf(x))));
    if (!d?.digest) return [];
    const act = async () => {
      const no = await withdrawDraft(m.key, plan?.intentDigest || d.digest!, { tag: d.tag, digest: d.digest! });
      if (no) throw new ApiError(422, no.message || 'Pacto refused the withdrawal', no.code);
      return `Withdrew ${d.tag}. ${m.name} stays inferred.`;
    };
    return [{ key: `withdraw:${d.tag}`, label: 'Withdraw draft', verb: 'Withdraw', kind: 'declaration draft', name: `${m.name} ${d.tag}`, uses: ['the draft closes; the running workload stays inferred'], usesLabel: 'Impact', act, by: byOf(d), ref }];
  });
  // Accept on a draft opens Declare with that draft (its own texts and requested ranges in the plan); Edit marks a draft
  // that Declare's saved draft supersedes (#600 M13c2: a saved draft is immutable, so the change is a new draft and the
  // edited one is withdrawn)
  let dlg = $state<ReturnType<typeof Declare>>();
  async function acceptDraft(d: DraftRef) { loaded = d; editing = null; await tick(); dlg?.open(); }
  function editDraft(d: DraftRef) { editing = editing?.tag === d.tag ? null : d; loaded = null; }
</script>

<Crumb parts={[[m.name]]} />
<PageHeader title={m.name} bdi hClass="inferred-h" asOf={m.meta.asOf} code={m.code} {dels}>{#snippet status()}<span class="st unk" data-inferred-state><i></i>Inferred: found running, no contract describes it yet</span>{/snippet}{#snippet primary()}<a class="btn primary" href={declareHref(m)} data-declare-door>Describe it in a contract</a>{/snippet}</PageHeader>
<TodoRail of={{ name: m.name, scope: { service: m.name }, keep: (x) => x.svc === m.name }}>{#snippet acts()}<OpsGroup svc={m.name} ns={m.key.startsWith('k8s:') ? targetParts(decodeURIComponent(m.key.slice(4))).ns : ''} />{/snippet}{#snippet drawing()}<Fig question="What did Pacto see, and what would a contract say?" answer="{spec.left.length > 1 ? 'The sources on the left point' : 'One source points'} at a service nobody declared. Nothing is accepted until a person signs."><Focus {spec} /></Fig>{/snippet}</TodoRail>
<!-- the declaration's entry is Build a service (D3): this fold reviews a draft, so only Accept or Edit on one opens it -->
{#if loaded || editing}<Fold data-declare-fold="1" title="Declare this service" summary="publish a contract as yourself, or save a draft for its owner" open>
  {#if plan}<ul class="cards">{#each m.fields as f (f.path)}<li><label class="dcard {on(f) ? '' : 'muted'}"><span style="display:flex;gap:8px;align-items:center"><input type="checkbox" checked={on(f)} aria-label="Accept {f.path}" onchange={(e) => (accept[f.path] = e.currentTarget.checked)}><b class="mono">{f.path}</b></span><p>{f.value}</p><p class="more">{on(f) ? 'from' : 'keep unknown:'} {f.source}</p></label></li>{/each}</ul>
    <div class="actions"><Declare bind:this={dlg} serviceKey={m.key} name={m.name} kind="service" accept={m.fields.filter(on).map((f) => f.accept)} fromDraft={loaded} supersedes={editing} primary /></div>
    {#if loaded}<p class="more">Declare accepts {loaded.tag}.</p>{:else if editing}<p class="more">Declare saves a new draft that supersedes {editing.tag}.</p>{/if}
    {#if cannotSignWhy(m.declare?.signing)}<p class="more">You cannot sign here: {cannotSignWhy(m.declare?.signing)}. Save a draft for its owner, or run the command.</p>{/if}
    {#if m.declare?.prCli}<p class="more" style="margin:0">Open a pull request with your own Git token from your machine:</p><Cli s={m.declare.prCli} />{/if}
  {:else}<LoadError f={{ kind: 'failed', text: `Pacto has no declaration plan for ${m.name}: the plan reads the running workload, which did not answer.`, act: 'Try again' }} retry={() => location.reload()} />{/if}
</Fold>{/if}
<Fold title="Drafts" summary={draftsSum} open={!!q().get('drafts')}>
  {#if m.declare?.drafts?.length}<ul class="cards">{#each m.declare.drafts as d (d.tag)}<li class="dcard {d.signed ? '' : 'muted'}"><h3>{d.tag}{#if !d.signed}{' '}<span class="chip muted" title="Asserted by the proposer, unsigned">unsigned</span>{/if}</h3><p class="more">{identity(d.asker.subject || d.onBehalfOf || '') || 'an unnamed proposer'}{d.requested?.length ? ` · ${d.requested.join(', ')}` : ''}</p><div class="actions"><Act action={writeDoor({ ref, verb: 'publish', what: `${d.tag} of ${m.name}` })} class="btn" type="button" aria-pressed={loaded?.tag === d.tag} why={d.digest ? '' : 'Pacto has not read this draft\'s digest, so it cannot open it.'} onclick={() => acceptDraft({ tag: d.tag, digest: d.digest ?? '' })}>Accept</Act><button class="btn" type="button" data-draftedit={d.tag} aria-pressed={editing?.tag === d.tag} onclick={() => editDraft({ tag: d.tag, digest: d.digest ?? '' })} disabled={!d.digest}>Edit</button></div></li>{/each}</ul>
  {:else}<Calm>{m.declare?.noDraft || 'No draft waits for this service.'}</Calm>{/if}
</Fold>
<SecSection name={m.name} sbom={null} inferred />
<AuditSection {...m.aud} ref="service/{m.name}" />
