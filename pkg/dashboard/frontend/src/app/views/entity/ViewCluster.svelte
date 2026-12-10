<script lang="ts">
  import Fold from '../../kit/Fold.svelte';
  import PageHeader from '../../PageHeader.svelte';
  // viewCluster: what Pacto sees in one cluster, who reports it and what it hosts.
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus from '../../kit/Focus.svelte';
  import St from '../../kit/St.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import Copyable from '../../kit/Copyable.svelte';
  import EntCause from '../../kit/EntCause.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  import { approveCommand, removeCommand } from '../../../lib/clusters.ts';
  import { plural, fmt, asOfText } from '../../kit/kit.ts';
  import { evidenceOf, type ClusterModel } from '../../data/api/entity.ts';
  let { m }: { m: ClusterModel } = $props();
  const tone = $derived(m.state === 'pending' ? 'unknown' : m.status === 'available' ? 'ok' : m.status === 'partial' ? 'warn' : 'unknown');
  const word = $derived(m.state === 'pending' ? 'Pending approval' : m.status === 'available' ? 'Available' : m.status === 'partial' ? 'Partial' : 'Unreachable');
  const srcTone = (st: string) => (st === 'available' ? 'ok' : st === 'unavailable' ? 'unknown' : 'warn');
  const err = $derived(m.services.filter((s) => s.state === 'err').length), warn = $derived(m.services.filter((s) => s.state === 'warn').length);
  const worst = $derived((m.services.find((s) => s.state === 'err') ?? m.services.find((s) => s.state === 'warn'))?.name);
  // Re-approve and Remove (#600 M13c2): a member's state is its own signed snapshot, so each is a person's signed decision
  // at a shell prompt (agents never approve); the dialog hands off the exact command and Pacto reads the record it writes.
  let act = $state<'approve' | 'remove'>('approve');
  const decide = (a: 'approve' | 'remove') => { act = a; openDialog({ kind: 'custom', label: `${a === 'remove' ? 'Remove' : 'Re-approve'} ${m.name}`, body: decision }); };
  const spec = $derived({
    center: { label: m.name, sub: m.role === 'hub' ? 'hub' : `member · ${m.status}`, tone, ent: 'cl:' + m.name },
    lt: 'Reported by', rt: 'Hosts',
    left: [{ label: m.role === 'hub' ? 'kubernetes reader' : 'member channel', sub: m.asOf ? `as of ${asOfText(m.asOf)}` : 'no snapshot yet', tone, edge: { label: m.status === 'available' ? 'live' : 'no live channel', style: (m.status === 'available' ? 'solid' : 'dot') as 'solid' | 'dot' } },
      ...(m.srcs ?? []).map((x) => ({ label: x.label, sub: x.kind, tone: srcTone(x.status), ent: 'src:' + x.id, href: '#/sources/' + encodeURIComponent(x.id), edge: { label: 'reads', style: 'dash' as const } }))],
    // the hosted services' mark opens the worst of them
    right: [{ label: plural(m.servicesTotal, 'service'), sub: `✕ ${err} ▲ ${warn}`, tone: err ? 'err' : warn ? 'warn' : 'ok', pk: worst ? 'checks:' + worst : undefined, href: `#/services?ctx=cl:${encodeURIComponent(m.name)}`, edge: { label: 'runs' } }],
  });
</script>

<Crumb parts={[['Data sources', '#/sources'], ['Clusters', '#/sources'], [m.name]]} />
<PageHeader title={m.name} asOf={m.meta.asOf || m.asOf} code={m.code}>{#snippet status()}<St s={tone} label={word} />{/snippet}{#snippet sub()}{m.role}{/snippet}{#snippet actions()}{#if m.join}<button type="button" class="btn" data-clact="approve" onclick={() => decide('approve')}>Re-approve</button><button type="button" class="btn ph-del" data-clact="remove" onclick={() => decide('remove')}>Remove</button>{/if}{#if m.srcs?.length}<EntCause kind="source" keys={m.srcs.map((x) => x.id)} />{/if}{/snippet}</PageHeader>
{#snippet decision()}{#if m.join}<h2 tabindex="-1">{act === 'remove' ? 'Remove' : 'Re-approve'} {m.name}</h2><p>{act === 'remove' ? `Removing signs a record as you: Pacto stops reading ${m.name}, and what only it showed becomes unknown. The environments placed on it lose that target.` : `Approving again signs a record as you, for a member whose key rotated or whose group mapping changed. Check that the key matches the member's own snapshotKeyID before you run it.`}</p><dl class="kv"><dt>Command</dt><dd><Copyable full={act === 'remove' ? removeCommand(m.join.uid, m.join.repo) : approveCommand(m.join.uid, m.name, m.join.keyID, m.join.repo)} /></dd>{#if act === 'approve'}<dt>Group mapping</dt><dd><Copyable full="pacto cluster map-groups {m.join.uid}" /></dd>{/if}</dl><p class="more">A person runs it; agents never approve. Pacto reads the record on its next snapshot.</p><div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>{/if}{/snippet}
<div data-live="cluster-lead"><Fig question="What does Pacto see in {m.name}?" answer="{plural(m.servicesTotal, 'service')} run here.{m.environments.length ? ` Environments: ${m.environments.join(', ')}.` : ''}"><Focus {spec} /></Fig></div>
<div class="folds"><Fold title="Coverage by kind of evidence">{#snippet summary()}{m.srcs == null ? 'unknown' : m.srcs.length ? evidenceOf(m.srcs.map((x) => x.kind)).join(', ') : 'no source reports it'}{/snippet}<div data-live="coverage">{#if m.srcs?.length}<ul class="rows">{#each m.srcs as x (x.id)}<li><span class="t1"><a href={'#/sources/' + encodeURIComponent(x.id)}>{x.label}</a></span><span class="s">{x.kind} · <St s={srcTone(x.status)} label={x.status} /> · last successful sync {x.lastSuccessfulSync ? asOfText(x.lastSuccessfulSync) : 'never'}</span></li>{/each}</ul>{:else}<p class="more">{m.srcs == null ? `Pacto could not read which sources report ${m.name}: unknown, not none.` : `No source reports ${m.name} yet, so what runs there is unknown.`}</p>{/if}</div></Fold></div>
<AuditSection {...m.aud} ref="cluster/{m.name}" />
