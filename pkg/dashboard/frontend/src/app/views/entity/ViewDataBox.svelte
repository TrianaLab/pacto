<script module lang="ts">
  // how often the page reads itself again while something it shows is moving
  export const REFRESH_MS = 5000;
  // how long the page follows an operation it wrote before it leaves it to its record
  export const FOLLOW_MS = 120000;
  // where an operation the page follows stands: its record just showed (seen), it showed and left or a newer run landed (done)
  export const followed = (seen: boolean, here: boolean, grew: boolean): 'seen' | 'done' | '' => (here && !seen ? 'seen' : (seen && !here) || grew ? 'done' : '');
  // cold test 15 M2: the toast once it is done, replacing the one that said it is running
  export const doneWords = (type: string, box: string, env: string) => `${type === 'backup' ? 'Backup' : 'Restore'} of ${box}${env ? ` in ${env}` : ''} is done.`;
</script>

<script lang="ts">
  import { sinceText } from '../../../lib/format.ts';
  import Ago from '../../kit/Ago.svelte';
  import { messageOfRow } from '../../data/factRows.ts';
  import { fact } from '../../data/fact.svelte.ts';
  import { wordOf } from '../../data/states.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { boxOf } from '../../data/write.ts';
  import { untrack } from 'svelte';
  import { toast } from '../../ui.svelte.ts';
  import { approvalLine, teamsOf } from '../../data/approvalRule.ts';
  // #/services/<service>/data/<configuration>, a data box's page (#452 Lane M item 9): one configuration of a service
  // that holds state (PostgreSQL, a bucket, a volume). Its Backups section shows only when a backup policy is attached to
  // it and its offering says what it can restore: the runs (succeeded or failed), the range you can return to, Back up now
  // and Restore…, which open those delivery operations here, on the box's Stage, with only what the offering supports
  // (?op=restore opens the restore once: the palette's Restore lands here). A box with no policy shows one quiet Add a
  // backup link to the canvas, and nothing else about backups.
  import PageHeader from '../../PageHeader.svelte';
  import { envName } from '../../data/envName.svelte.ts';
  import Metrics from '../../kit/Metrics.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import OpsGroup, { OP_WRITTEN } from './OpsGroup.svelte';
  import Act from '../../kit/Act.svelte';
  import Empty from '../../kit/Empty.svelte';
  import Calm from '../../kit/Calm.svelte';
  import LoadError from '../../kit/LoadError.svelte';
  import { failureOf } from '../../data/errors.ts';
  import { requestMoving, opHeld, runOk, runProblem, runUnreported, runArrives } from '../../data/delivery.ts';
  import { attention, deliverHref } from '../../data/attention.svelte.ts';
  import { session } from '../../../lib/session.svelte.ts';
  import { may } from '../../data/facts.ts';
  import { objRef, door } from '../../kit/acting.ts';
  import { plural, withQ, addDataHref, localStamp, decisionHref, andList, toneGlyph, personWord } from '../../kit/kit.ts';
  import { cronWords } from '../../kit/cron.ts';
  import { BACKUP_GLOSSARY } from '../../kit/vocab.ts';
  import { showsBackups, addBackupHref, bucketHref, runsIn, perEnvironment, recoveryOf, restoreChoices, opBlocked, runsOf, backupKind, NO_PIT, boxWord, storeStatus, type DataBox } from '../../data/delivery.ts';
  import type { Route } from '../../router.ts';

  let { route, box = null }: { route: Route; box?: DataBox | null } = $props();
  const [, svc = '', , name = ''] = $derived(route.seg);
  const env = $derived(route.query.get('env') || box?.env || box?.envs[0] || box?.backups?.environment || '');
  // where it stands in each environment comes from the one rule (boxRun, cold test 15 C2), said as a sentence start
  const cap = (w: string) => w.charAt(0).toUpperCase() + w.slice(1);
  const runs = $derived(box ? runsOf(box) : []);
  const live = $derived(perEnvironment((box?.status?.provisioning ?? []).filter((p) => !p.entry || p.entry === name)));
  const where = $derived(box ? runsIn(box) : []);
  // cold test 11 C12: a destructive action never picks an environment for the person: with several, Back up now and
  // Restore wait until one is chosen, and the chosen one shows as selected
  const picked = $derived(route.query.get('env') || (where.length > 1 ? '' : env));
  const b = $derived(box?.backups ?? null);
  // R8-15 (RC51): the backup configuration that backs this box up (nightly for database): a Back up now asked here waits
  // on this box (data/write.ts boxOf), and its signed record, about that configuration, is listed in this box's Audit section
  const bconf = $derived(b?.policy?.configuration ?? '');
  $effect(() => boxOf(svc, bconf, name));
  // R13-01 (RC85): every action here is asked of the data box itself (kit/acting.ts ObjRef); the server reads its owner
  // (its service's), so Back up now, Restore, OpsGroup's dialog and its send ask one answer, never an owner this page read
  const ref = $derived(objRef('databox', `${svc}/${name}`));
  const fmtT = (t?: string) => localStamp(t);
  const RESTORE: Record<string, string> = { snapshot: 'a snapshot', pointInTime: 'a point in time', namespace: 'the whole namespace' };
  // Restore brings this box back; Back up now runs the policy attached to it (the backup configuration it names)
  let ops = $state<ReturnType<typeof OpsGroup>>();
  // R6-11 (RC51): the failures since the newest success and the backups kept, served (pkg/facts databox.*, over the
  // backups read this page draws), never tallied from its runs
  const bo = $derived({ object: `${svc}/${name}@${b?.environment || env}` });
  const FS = $derived(fact('databox.failedSinceSuccess', bo)), KP = $derived(fact('databox.backupsKept', bo));
  // the version that adds the box is published and not delivered where it would run: nothing to back up or restore there yet
  const nd = $derived(b?.notDelivered ?? null);
  const ndEnv = $derived(b?.environment || env);
  // cold test 12 C9: Back up now and Restore wait for the one availability check every entry point reads (opBlocked)
  // cold test 17 M5: Restore… with nothing to restore from is disabled with that reason, never a dialog with no choice
  const blockOf = (op: 'restore' | 'backup') => (box ? opBlocked({ svc, box: name, where: where.length ? where : box.envs, env: picked || (where.length ? '' : ndEnv), backups: b, op }) || (op === 'restore' && b && !choice.from ? choice.why : '') : '');
  // cold test 12 B1 and C8: what a restore can start from, read from the one recovery record and the backups it lists
  const rv = $derived(recoveryOf(b?.range));
  const kept = $derived(KP.state === 'known' ? KP.total : null);
  const choice = $derived(restoreChoices(name, b?.runs ?? [], b?.range));
  // cold test 14 C6: what it restores from in the glossary's words; a point in time it cannot reach yet is said apart, with its fix
  const from = $derived((b?.restore ?? []).filter((x) => x !== 'pointInTime' || rv.kind === 'moments'));
  const pitFix = $derived((b?.restore ?? []).includes('pointInTime') && rv.kind !== 'moments');
  // a request that ended without running stays listed with how it ended (cold test 12 B3)
  const ended = $derived(b?.ended ?? []);
  const heading = $derived(b?.policy ? `${b.policy.configuration}${b.policy.schedule ? `: ${cronWords(b.policy.schedule)}` : ''}${b.policy.retention ? `, kept ${b.policy.retention.replace(/^(\d+)d$/, (_, n: string) => plural(+n, 'day'))}` : ''}` : '');
  // cold test 7 B1: a restore or backup asked for and not done shows here, read from its operation record (the record
  // To decide and the Audit log read), with who is asked when it waits for a person
  const asked = $derived(b?.pending ?? []);
  // cold test 11 C10: a backup asked for is a run of the list, waiting or running, until it is done and becomes a backup
  // a restore can start from; the restores asked for stay listed apart
  const askedBackups = $derived(asked.filter((x) => x.type === 'backup'));
  const askedRestores = $derived(asked.filter((x) => x.type !== 'backup'));
  // the page reads itself again while something it shows is still moving (an operation asked for, a database not ready),
  // so nobody reloads to see it finish (cold test 11 C10); it stops once everything shown has settled
  // cold test 14 C7: an operation written from this page is followed until it is done: until its record shows, the runs list
  // says it was sent; once it showed and left the list (or a newer run lands), it is done; after FOLLOW_MS the page stops
  // and the record link stays the way to it
  let written = $state<{ name: string; type: string; seen: boolean; at: number; runs: number } | null>(null);
  $effect(() => {
    const on = (e: Event) => { const d = (e as CustomEvent<{ name: string; type: string; undone?: boolean }>).detail; written = d.undone ? null : { name: d.name, type: d.type, seen: false, at: Date.now(), runs: untrack(() => b?.runs?.length ?? 0) }; };
    window.addEventListener(OP_WRITTEN, on);
    return () => window.removeEventListener(OP_WRITTEN, on);
  });
  $effect(() => {
    const w = written; if (!w) return;
    const here = asked.some((x) => x.name === w.name), grew = (b?.runs?.length ?? 0) > w.runs;
    // cold test 15 M2: once it is done its toast says so, replacing the one that said it is running
    untrack(() => { const f = followed(w.seen, here, grew); if (f === 'seen') written = { ...w, seen: true }; else if (f === 'done') { written = null; toast(doneWords(w.type, name, picked || env), 5000); } });
  });
  const sent = $derived(written && !written.seen && !asked.some((x) => x.name === written!.name) ? written : null);
  const moving = $derived(!!written || asked.length > 0 || live.some(requestMoving));
  $effect(() => {
    if (!moving) return;
    const t = setInterval(() => { if (written && Date.now() - written.at > FOLLOW_MS) written = null; window.dispatchEvent(new CustomEvent('pacto:refresh', { detail: { host: true } })); }, REFRESH_MS);
    return () => clearInterval(t);
  });
  // who approves a pending request, from the one approval rule (cold test 10 B5)
  const waitsOn = (x: { by?: string; owners?: string[] | null }) => `waits until ${approvalLine(teamsOf(x.owners), { asker: personWord(x.by, session.data?.user) || 'the person who asked' })}`;
</script>

<Crumb parts={[['Home', '#/'], [svc, `#/services/${encodeURIComponent(svc)}`], [name]]} />
{#if !box}
  <PageHeader title={name} />
  <Empty title="No database yet on {svc}" why="{svc} keeps no data called {name}, or Pacto could not read what it keeps. Back up and Restore need a database that is published and delivered." act={door(may({ ref: objRef('service', svc), verb: 'edit' })) ? { label: 'Add data', href: addDataHref(svc) } : null} data-db-none={name} />
{:else}
  <PageHeader title={name} purpose="{box.offering} that {svc} uses{where.length ? `, in ${andList(where.map(envName))}` : ''}." />
  <section class="card db-what" aria-labelledby="db-what-h"><h2 class="h4" id="db-what-h">What it is</h2>
    <p>A <a href="#/offerings/{encodeURIComponent(box.offering)}">{box.offering}</a> that <a href="#/services/{encodeURIComponent(svc)}">{svc}</a> asked for.</p>
    {#if runs.length}<ul class="rows" data-db-status>{#each runs as p (p.env)}{@const bw = runUnreported(p.run) && p.env === b?.environment ? boxWord(b) : null}{@const ss = runUnreported(p.run) && p.env === b?.environment && b?.policy ? storeStatus(b) : null}<!-- R18-54/55: with no provider report, a box under a backup policy reads by its backup here as on its service's Data section -->{@const w = bw?.[0] === 'ok' ? bw : ss?.status ? [ss.tone, cap(ss.status)] : [p.run.tone, cap(p.run.words)]}<li data-db-env-status={p.env} data-db-run-phase={p.run.phase}><span class="t1">In {p.env}</span><span class="r"><span class="g g-{w[0]}" aria-hidden="true">{toneGlyph(w[0])}</span> {w[1]}</span><span class="s">{#if runArrives(p.run)}Nothing of it runs in {p.env} until then{:else if p.secret}{svc} receives its connection details in the Secret <span class="mono">{p.secret}</span>{:else}{svc} receives its connection details once its provider reports it{/if}{p.reason && runProblem(p.run) ? ` · ${p.reason}` : ''}</span></li>{/each}</ul>
    {:else}<p class="more" data-db-status-none>{box.status === null ? 'Pacto could not read what its provider reports, so whether it is ready is unknown.' : `Its provider reports nothing yet: whether it is ready, and the connection details ${svc} receives, are unknown until it does.`}</p>{/if}
    {#if box.attached?.length}<p data-db-attached>Attached to it: {#each box.attached as a, i (a.name)}{i ? ', ' : ''}<a href="#/offerings/{encodeURIComponent(a.offering)}">{a.name}</a>{a.name !== a.offering ? ` (${a.offering})` : ''}{/each}.</p>{:else}<Calm data-db-attached="">Nothing is attached to it.</Calm>{/if}</section>
  {#if showsBackups(b)}
    <section class="card db-bk" aria-labelledby="db-bk-h" data-db-backups="1"><h2 class="h4" id="db-bk-h">Backups <span class="more">{heading}</span></h2>
      {#if nd}<p class="callout" data-db-notdelivered>{svc} {nd.version} adds {name}; {ndEnv} runs {svc} {nd.running}, which does not have {name} yet. Back up now and Restore act on what runs. <a href={deliverHref(attention(), svc, nd.version, ndEnv)} data-db-deliver="1">Deliver {nd.version} to {ndEnv} first</a></p>{/if}
      <!-- R5-13 (RC60): runs Pacto could not read are unknown: the section says so and never claims there is no backup -->
      {#if b!.unread}<LoadError f={failureOf(new Error(`Pacto could not read the backups of ${name}, so its runs and what it can return to are unknown: ${b!.unread}`))} retry={() => window.dispatchEvent(new CustomEvent('pacto:refresh', { detail: { host: true } }))} data-db-unread="1" />
      {:else if b!.range}<!-- the window a restore picks a moment in: its stamps are the field's bounds, read exactly (a history of the box), one click away --><details class="md"><summary>What you can return to</summary><p data-db-range data-history>{rv.words}</p></details>{:else if !nd}<p class="more" data-db-range-none>Nothing to return to yet: no backup has finished, and {NO_PIT}.</p>{/if}
      <!-- R17-10 (RC99): a restore on its way (held for its Undo window, or written and not read back yet) is listed at once -->
      {#if askedRestores.length || (sent?.type === 'restore')}<ul class="rows" data-db-asked aria-label="Asked for, not done yet">{#if sent?.type === 'restore'}<li data-db-asked-op="sent" role="status"><span class="g g-wait" aria-hidden="true">{toneGlyph('wait')}</span> <span class="t1">Restore asked for by you now</span> <span class="more">{sent.name ? 'sent, Pacto is reading its record' : 'sent: Undo in the notice takes it back'}</span></li>{/if}{#each askedRestores as x (x.name)}<li data-db-asked-op={x.type}><span class="g g-wait" aria-hidden="true">○</span> <a href={decisionHref(x.namespace, x.name)}>{x.type === 'restore' ? 'Restore' : 'Backup'} asked for{x.by ? ` by ${personWord(x.by, session.data?.user)}` : ''}{x.created ? ` ${sinceText(x.created)}` : ''}</a> <span class="more">{opHeld(x) ? waitsOn(x) : 'running'}</span>{#if opHeld(x)} <a class="btn sm" data-db-withdraw={x.name} href={decisionHref(x.namespace, x.name)}>Withdraw on its record</a>{/if}</li>{/each}</ul>{/if}
      {#if ended.length}<ul class="rows" data-db-ended aria-label="Asked for, ended without running">{#each ended as x (x.name)}<li data-db-ended-op={x.outcome}><span class="g g-unknown" aria-hidden="true">–</span> <a href={decisionHref(x.namespace, x.name)}>{x.type === 'restore' ? 'Restore' : 'Back up now'} asked for{x.by ? ` by ${personWord(x.by, session.data?.user)}` : ''}{x.created ? ` ${sinceText(x.created)}` : ''}</a> <span class="more">{wordOf('opEnded.outcome', x.outcome)}{x.finished ? ` ${sinceText(x.finished)}` : ''}{x.reason ? `: ${x.reason}` : ''}</span></li>{/each}</ul>{/if}
      <ol class="rows db-runs" aria-label="Backup runs">{#if sent?.type === 'backup'}<li data-db-run="sent" role="status"><span class="g g-wait" aria-hidden="true">{toneGlyph('wait')}</span> <span class="t1">now</span> <span class="more">Back up now: {sent.name ? 'sent, Pacto is reading its record' : 'sent: Undo in the notice takes it back'}</span></li>{/if}{#each askedBackups as x (x.name)}<li data-db-run="pending"><span class="g g-wait" aria-hidden="true">○</span> <span class="t1">{#if x.created}<Ago at={x.created} />{:else}now{/if}</span> <a class="more" href={decisionHref(x.namespace, x.name)}>Back up now{x.by ? ` by ${personWord(x.by, session.data?.user)}` : ''}, {opHeld(x) ? waitsOn(x) : 'running'}</a></li>{/each}{#each b!.runs ?? [] as r (r.name + r.at)}<li data-db-run={r.status}><span class="g {runOk(r) ? 'g-ok' : 'g-err'}" aria-hidden="true">{runOk(r) ? '✓' : '✕'}</span> <span class="t1"><Ago at={r.at} /></span> <span class="more">{backupKind(r.kind)} {r.name}{r.reason ? `: ${r.reason}` : ''}</span></li>{:else}{#if !askedBackups.length && sent?.type !== 'backup' && !b?.unread}<li class="more" data-db-run-none>Pacto read no backup run of {name} yet: Back up now runs the first.</li>{/if}{/each}</ol>
      <!-- round 3 W13 (RC21): a failed run says why, as its record names it, and the step that follows: run it again, else the
           offering's owners, who run its adapter -->
      {#if FS.state !== 'known' && FS.state !== 'loading'}<p class="more" data-db-failed-unknown>Whether a backup failed since the last success is unknown: Pacto cannot tell.</p>{:else if FS.state === 'known' && FS.total}{@const last = FS.rows[0] ? messageOfRow(FS.rows[0]) : ''}<p class="callout warn" data-db-failed title={last ? `The last: ${last}` : undefined}><FactFig f={FS} /> failed. {#if b!.policy && env}<span data-db-failed-next>Back up now, below, runs it again</span>; if it fails again, <a href="#/offerings/{encodeURIComponent(box?.offering ?? name)}">its offering</a> names who runs it.{:else}<a href="#/offerings/{encodeURIComponent(box?.offering ?? name)}" data-db-failed-next>Its offering</a> names who runs it.{/if}</p>{/if}
      {#if where.length > 1}<p class="actions" data-db-envs>Act in {#each where as e (e)}<Act action="local" class="btn sm" href={withQ(`#/services/${encodeURIComponent(svc)}/data/${encodeURIComponent(name)}`, { env: e })} aria-current={e === picked ? 'true' : undefined} data-db-env={e}>{e}</Act>{/each}</p>{/if}
      <p class="actions">{#if env}<OpsGroup bind:this={ops} {svc} env={picked} box={name} backup={b!.policy?.configuration ?? ''} />{#if b!.policy}<Act action={{ op: 'backup', ref, what: name, off: blockOf('backup') }} class="btn" whyId="db-why" whyShared onclick={() => ops?.openOp('backup')} data-db-backup-now="1">Back up now</Act>{:else}<a class="btn" href={addBackupHref(svc, name, env)} data-db-addbackup="1">Add a backup</a>{/if}<Act action={{ op: 'restore', ref, what: name, off: blockOf('restore') }} class="btn" aria-haspopup="dialog" whyId="db-why" onclick={() => ops?.openOp('restore')} data-db-restore="1">Restore…</Act>{:else}<span class="more">{svc} runs in no environment yet: back up and restore act on what runs.</span>{/if}</p>
      <p class="more" data-db-restore-from>{#if from.length}Restores from {#each from as x, i (x)}{i ? (i === from.length - 1 ? ' or ' : ', ') : ''}{#if x === 'snapshot'}a backup ({#if KP.state === 'known' && !KP.total}none has finished yet{:else}<FactFig f={KP} /> kept{/if}){:else if x === 'pointInTime'}{#if choice.pit}a point in time{:else}a point in time ({rv.pitWhy}){/if}{:else}{RESTORE[x] ?? x}{/if}{/each}.{/if}{#if pitFix} {BACKUP_GLOSSARY} <a href={bucketHref(svc, name, env)} data-db-pit-fix>Set a backup bucket on {name}</a>.{/if}</p>
    </section>
  {:else if b?.unread}<p class="more" data-db-unread>Pacto could not read the backups of {name}: {b.unread}</p>
  {:else}<p class="more" data-db-nopolicy><a href={addBackupHref(svc, name, env)} data-db-addbackup="1">Add a backup</a></p>{/if}
  <!-- the same Metrics and Audit log sections every view embeds (unified audit round 1, U14, RC13): its service's records
       in its environment, each opening Metrics or the Audit log filtered to it -->
  <!-- R12-03 (RC13): the figures count this data box's own runs (its configuration, the runs its Backups section lists), never its backup policy's name, which no configuration carries -->
  <!-- R11-08 (RC33): the box's events in every environment unless the person chose one (?env=), never the first one it runs in -->
  <Metrics service={svc} {env} kind="data" box={name} label="{name} of {svc}" /><AuditSection objs={bconf && bconf !== name ? [`${svc}/${name}`, `${svc}/${bconf}`] : [`${svc}/${name}`]} env={route.query.get('env') ?? ''} ref="data/{svc}/{name}" label="{name} of {svc}" read />
{/if}
