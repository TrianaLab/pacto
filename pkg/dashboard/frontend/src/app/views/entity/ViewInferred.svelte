<script lang="ts">
  import { whyText } from '../../data/errors.ts';
  import PageHeader from '../../PageHeader.svelte';
  // The mockup's viewInferred: a service nobody declared. What Pacto saw on the left, what a contract would say on the
  // right, then Declare this service (the server's plan: sign as yourself, or save a draft for its owner) and its drafts.
  // Nothing is accepted until a person signs; a range nobody proposes stays unknown.
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus from '../../kit/Focus.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Fold from '../../kit/Fold.svelte';
  import OpsGroup from './OpsGroup.svelte';
  import SecSection from './SecSection.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import type { DelItem } from '../../kit/del.ts';
  import { detailHref, q } from '../../kit/kit.ts';
  import { toast, openDialog, closeDialog } from '../../ui.svelte.ts';
  import { api, ApiError } from '../../../lib/api.ts';
  import { forget } from '../../data/core.ts';
  import { targetParts, type InferredModel } from '../../data/api/entity.ts';
  let { m }: { m: InferredModel } = $props();

  // Accept on a draft loads that draft's plan into Declare this service; Declare then signs it
  let loaded = $state<{ tag: string; digest: string; plan: NonNullable<NonNullable<InferredModel['declare']>['plan']> } | null>(null);
  const plan = $derived(loaded?.plan ?? m.declare?.plan);
  const version = $derived(plan?.version || '0.1.0');
  let accept = $state<Record<string, boolean>>({});
  const on = (f: InferredModel['fields'][number]) => accept[f.path] ?? f.accepted;
  const spec = $derived({
    center: { label: m.name, sub: `${version} proposed`, tone: 'inferred', ent: 'svc:' + m.name },
    lt: 'What Pacto saw', rt: 'What the contract would say',
    left: [...m.seen.map((x) => ({ label: x.label, sub: x.sub, tone: x.how === 'observed' ? 'ok' : 'inferred', ent: 'src:' + x.src, href: x.src ? detailHref('src', x.src) : undefined, edge: { label: x.how, style: (x.how === 'observed' ? 'solid' : 'dash') as 'solid' | 'dash' } })),
      ...m.sources.filter((s) => !m.seen.some((x) => x.src === s.key)).map((s) => ({ label: s.label, sub: s.status, tone: s.status === 'available' ? 'ok' : 'inferred', ent: 'src:' + s.key, href: detailHref('src', s.key), edge: { label: 'observed', style: 'solid' as const } }))],
    right: m.fields.map((f) => ({ label: `${f.path}: ${f.value}`, sub: `${f.accepted ? 'proposed' : 'kept unknown'} · ${f.source}`, tone: f.accepted ? 'ok' : 'unknown', pk: f.accepted ? undefined : `gap:${m.name}`, edge: { label: f.accepted ? 'proposes' : 'unknown', style: (f.accepted ? 'solid' : 'dash') as 'solid' | 'dash' } })),
  });
  const n = $derived(spec.left.length);
  // the mockup's "3 waiting · one from an agent, unsigned": how many wait, and the unsigned ones by who asked
  const draftsSum = $derived.by(() => {
    const D = m.declare?.drafts ?? [], u = D.filter((d) => !d.signed), ag = u.filter((d) => d.asker.class === 'agent').length;
    const k = (x: number) => (x === 1 ? 'one' : String(x));
    return `${m.declare?.draftsTotal ?? 0} waiting${u.length ? ` · ${k(u.length)}${ag === u.length ? ` from ${ag === 1 ? 'an agent' : 'agents'}` : ''}, unsigned` : ''}`;
  });
  // the mockup's Withdraw draft: with the drafts open, the newest draft can be withdrawn; the workload stays inferred
  const dels = $derived.by<DelItem[]>(() => {
    const d = m.declare?.drafts?.[0];
    if (!q().get('drafts') || !d?.digest) return [];
    const act = async () => {
      const r = await api.fleetDeclareAccept({ serviceKey: m.key, intentDigest: plan?.intentDigest || d.digest!, mode: 'withdraw', fromDraft: { tag: d.tag, digest: d.digest! } });
      if (r.refusal) throw new ApiError(422, r.refusal.message || 'Pacto refused the withdrawal', r.refusal.code);
      return `Withdrew ${d.tag}. ${m.name} stays inferred.`;
    };
    return [{ key: `withdraw:${d.tag}`, label: 'Withdraw draft', verb: 'Withdraw', kind: 'declaration draft', name: `${m.name} ${d.tag}`, uses: ['the draft closes; the running workload stays inferred'], usesLabel: 'Impact', act }];
  });
  // Declare signs as the person (their fresh login) or saves a draft; the server refuses what it cannot do and says why.
  async function load(d: { tag: string; digest: string }) {
    try {
      const a = await api.fleetDeclare({ serviceKey: m.key, fromDraft: d, accept: m.fields.filter(on).map((f) => f.accept) });
      if (a.refusal || !a.plan) return toast(a.refusal?.message || `Pacto has no plan for ${d.tag}`);
      loaded = { ...d, plan: a.plan };
      const notes = (a.plan.notes ?? []).filter((x) => x.startsWith('requested by the draft')).length;
      // the plan loads into Declare this service, which opens where it is: the page stays (the mockup's toast)
      toast(`Loaded the plan of ${d.tag}${notes ? `: ${notes === 1 ? '1 requested range is' : notes + ' requested ranges are'} listed above Declare` : ''}.`);
    } catch (e) {
      toast(whyText(e));
    }
  }
  // Edit a draft (#600 M13c2): a saved draft is immutable, so Edit loads it into Declare this service and Save draft saves
  // the change as a new draft, then withdraws the one it supersedes
  let editing = $state<{ tag: string; digest: string } | null>(null);
  async function editDraft(d: { tag: string; digest: string }) { await load(d); if (loaded?.tag === d.tag) editing = d; }
  // the declaration plans then signs (two reads): the buttons say so while it runs, and a second click waits
  let busy = $state<'' | 'sign' | 'draft'>('');
  async function declare(mode: 'sign' | 'draft') {
    if (!plan || busy) return;
    busy = mode;
    const accept = m.fields.filter(on).map((f) => f.accept);
    const fromDraft = mode === 'sign' && loaded ? { tag: loaded.tag, digest: loaded.digest } : undefined;
    try {
      // the page's plan was read with no range accepted: the intent is the plan read again with the ranges the person
      // keeps on screen (and, accepting a draft, that draft's own texts)
      const d = await api.fleetDeclare({ serviceKey: m.key, accept, ...(fromDraft ? { fromDraft } : {}) });
      if (d.refusal || !d.plan) return toast(d.refusal?.message || `Pacto has no plan for ${fromDraft?.tag ?? m.name}`);
      const intentDigest = d.plan.intentDigest;
      const r = await api.fleetDeclareAccept({ serviceKey: m.key, intentDigest, mode, accept, ...(fromDraft ? { fromDraft } : {}) });
      if (r.refusal) return toast(r.refusal.message || 'Pacto refused the declaration');
      let superseded = '';
      if (mode === 'draft' && editing) {
        const w = await api.fleetDeclareAccept({ serviceKey: m.key, intentDigest, mode: 'withdraw', fromDraft: editing });
        superseded = w.refusal ? ` ${editing.tag} stays open: ${w.refusal.message || w.refusal.code}` : ` It supersedes ${editing.tag}, now withdrawn.`;
      }
      forget();
      loaded = null; editing = null;
      window.dispatchEvent(new Event('pacto:refresh'));
      toast(r.draft ? `Saved ${r.tag || 'a draft'}. The owner sees it under Drafts.${superseded}` : `Declared ${m.name} ${version}${r.published ? ': ' + r.published : ''}`);
    } catch (e) {
      toast(whyText(e));
    } finally {
      busy = '';
    }
  }
</script>

<Crumb parts={[[m.name]]} />
{#snippet confirmDlg()}<h2 tabindex="-1">Declare {m.name} {version}?</h2><h3 class="h4">What will happen</h3><ul class="rows"><li><span class="t1">Pacto signs the contract as you and publishes {m.name} {version}{loaded ? `, accepting ${loaded.tag}` : ''}</span></li><li><span class="t1">{m.fields.filter(on).length} of {m.fields.length} proposed fields are accepted; the rest stay unknown</span></li></ul><p class="more">This signs a record as you; a later version supersedes it.</p><div class="actions"><button type="button" class="btn primary" onclick={() => { closeDialog(); void declare('sign'); }}>Declare {m.name}</button><button type="button" class="btn" data-dclose="1">Cancel</button></div>{/snippet}
<PageHeader title={m.name} bdi hClass="inferred-h" asOf={m.meta.asOf} code={m.code}>{#snippet status()}<span class="st unk"><i></i>Inferred</span>{/snippet}{#snippet sub()}no contract describes it{/snippet}{#snippet actions()}<a class="btn" data-tour="declare-it" href="#/services/{encodeURIComponent(m.name)}?declare=1">Declare it</a><DelMenu items={dels} />{/snippet}</PageHeader>
<Fig tour="inferred" question="What did Pacto see, and what would a contract say?" answer="{n === 1 ? 'One source points' : `${n} sources point`} at a service nobody declared. Nothing is accepted until a person signs."><Focus {spec} /></Fig>
<Fold data-tour="declare" title="Declare this service" summary="publish a contract as yourself, or save a draft for its owner" open={q().get('declare') === '1' || !!loaded}>
  {#if plan}<div class="cards">{#each m.fields as f (f.path)}<label class="dcard {on(f) ? '' : 'muted'}"><span style="display:flex;gap:8px;align-items:center"><input type="checkbox" checked={on(f)} aria-label="Accept {f.path}" onchange={(e) => (accept[f.path] = e.currentTarget.checked)}><b class="mono">{f.path}</b></span><p>{f.value}</p><p class="more">{on(f) ? 'from' : 'keep unknown:'} {f.source}</p></label>{/each}</div>
    <div class="actions"><button class="btn primary big" type="button" disabled={!!busy || m.declare?.signing.mode !== 'fresh-login'} onclick={() => openDialog({ kind: 'custom', label: `Declare ${m.name}`, body: confirmDlg })}>{busy === 'sign' ? `Declaring ${m.name} ${version}…` : `Declare ${m.name} ${version}`}</button><button class="btn" type="button" data-tour="declare-draft" disabled={!!busy || !m.declare?.write.available} title={m.declare?.write.reason} onclick={() => declare('draft')}>{busy === 'draft' ? 'Saving draft…' : 'Save draft'}</button></div>
    {#if loaded}<p class="more">Declare accepts {loaded.tag}{(loaded.plan.notes ?? []).length ? ': ' + (loaded.plan.notes ?? []).join('; ') : ''}.</p>{/if}
    {#if m.declare?.signing.mode !== 'fresh-login' && m.declare?.signing.reason}<p class="more">You cannot sign here: {m.declare.signing.reason}. Save a draft for its owner, or run the command.</p>{/if}
    {#if m.declare?.prCli}<p class="more" style="margin:0">Open a pull request with your own Git token from your machine: <span class="mono">{m.declare.prCli}</span></p>{/if}
  {:else}<div class="empty"><b>Pacto has no declaration plan for {m.name}</b>The plan reads the running workload; try again when its source answers.</div>{/if}
</Fold>
<Fold data-tour="drafts" title="Drafts" summary={draftsSum} open={!!q().get('drafts')}>
  {#if m.declare?.drafts?.length}<div class="cards">{#each m.declare.drafts as d (d.tag)}<div class="dcard {d.signed ? '' : 'muted'}"><h3>{d.tag}</h3><p>{[d.asker.subject || d.onBehalfOf || 'an unnamed proposer', d.requested?.length ? d.requested.join(', ') : 'no range requested', ...(d.signed ? [] : ['asserted by the proposer, unsigned'])].join(' · ')}</p><div class="actions"><button class="btn" type="button" aria-pressed={loaded?.tag === d.tag} onclick={() => load({ tag: d.tag, digest: d.digest ?? '' })} disabled={!d.digest}>Accept</button><button class="btn" type="button" data-draftedit={d.tag} aria-pressed={editing?.tag === d.tag} onclick={() => editDraft({ tag: d.tag, digest: d.digest ?? '' })} disabled={!d.digest}>Edit</button></div></div>{/each}</div>
  {:else}<p class="calm">{m.declare?.noDraft || 'No draft waits for this service.'}</p>{/if}
</Fold>
<SecSection name={m.name} sbom={null} inferred />
<AuditSection {...m.aud} ref="service/{m.name}" />
<Cli s={m.declare?.command || `pacto block plan service --start workload:${m.name}`} mcp={/^pacto block publish /.test(m.declare?.command ?? '') ? 'pacto_block_publish' : 'pacto_block_plan'} />
<OpsGroup svc={m.name} consumers={m.consumers} ns={m.key.startsWith('k8s:') ? targetParts(decodeURIComponent(m.key.slice(4))).ns : ''} />
