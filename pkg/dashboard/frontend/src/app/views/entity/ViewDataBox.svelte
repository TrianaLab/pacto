<script lang="ts">
  // #/services/<service>/data/<configuration>, a data box's page (#452 Lane M item 9): one configuration of a service
  // that holds state (PostgreSQL, a bucket, a volume). Its Backups section shows only when a backup policy is attached to
  // it and its offering says what it can restore: the runs (succeeded or failed), the range you can return to, Back up now
  // and Restore…, which open those delivery operations here, on the box's Stage, with only what the offering supports
  // (?op=restore opens the restore once: the palette's Restore lands here). A box with no policy shows one quiet Add a
  // backup link to the canvas, and nothing else about backups.
  import PageHeader from '../../PageHeader.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import OpsGroup from './OpsGroup.svelte';
  import { plural, withQ } from '../../kit/kit.ts';
  import { cronWords } from '../../kit/cron.ts';
  import { showsBackups, addBackupHref, type DataBox } from '../../data/api/databox.ts';
  import type { Route } from '../../router.ts';

  let { route, box = null }: { route: Route; box?: DataBox | null } = $props();
  const [, svc = '', , name = ''] = $derived(route.seg);
  const env = $derived(route.query.get('env') || box?.envs[0] || box?.backups?.environment || '');
  const b = $derived(box?.backups ?? null);
  const fmtT = (t?: string) => (t ? new Date(t).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' }) : '');
  const RESTORE: Record<string, string> = { snapshot: 'a snapshot', pointInTime: 'a point in time', namespace: 'the whole namespace' };
  // Restore brings this box back; Back up now runs the policy attached to it (the backup configuration it names)
  let ops = $state<ReturnType<typeof OpsGroup>>();
  const failed = $derived((b?.runs ?? []).filter((r) => r.status === 'failed').length);
  // the version that adds the box is published and not delivered where it would run: nothing to back up or restore there yet
  const nd = $derived(b?.notDelivered ?? null);
  const ndEnv = $derived(b?.environment || env);
  const heading = $derived(b?.policy ? `${b.policy.configuration}${b.policy.schedule ? `: ${cronWords(b.policy.schedule)}` : ''}${b.policy.retention ? `, kept ${b.policy.retention.replace(/^(\d+)d$/, (_, n: string) => plural(+n, 'day'))}` : ''}` : '');
</script>

<Crumb parts={[['Home', '#/'], [svc, `#/services/${encodeURIComponent(svc)}`], [name]]} />
{#if !box}
  <PageHeader title={name} />
  <div class="empty"><b>Nothing called {name} on {svc}</b>The current revision of {svc} names no configuration {name}, or Pacto could not read it.</div>
{:else}
  <PageHeader title={name} purpose="{box.offering} that {svc} uses{box.envs.length ? `, in ${box.envs.join(', ')}` : ''}." />
  <section class="card db-what" aria-labelledby="db-what-h"><h2 class="h4" id="db-what-h">What it is</h2>
    <p><a href="#/offerings/{encodeURIComponent(box.offering)}">{box.offering}</a>, claimed by <a href="#/services/{encodeURIComponent(svc)}">{svc}</a> as its configuration {name}.</p></section>
  {#if showsBackups(b)}
    <section class="card db-bk" aria-labelledby="db-bk-h" data-db-backups="1"><h2 class="h4" id="db-bk-h">Backups <span class="more">{heading}</span></h2>
      {#if nd}<p class="callout" data-db-notdelivered>{svc} {nd.version} adds {name}; {ndEnv} runs {svc} {nd.running}, which does not have {name} yet. Back up now and Restore act on what runs. <a href="#/stages/{encodeURIComponent(svc)}/{encodeURIComponent(ndEnv)}" data-db-deliver="1">Deliver {nd.version} to {ndEnv} first</a></p>{/if}
      {#if b!.range}<p data-db-range>You can return to any moment from {fmtT(b!.range.from) || 'the oldest backup'} to {fmtT(b!.range.to) || 'now'}.</p>{/if}
      <ol class="rows db-runs" aria-label="Backup runs">{#each b!.runs ?? [] as r (r.name + r.at)}<li data-db-run={r.status}><span class="g {r.status === 'succeeded' ? 'g-ok' : 'g-err'}" aria-hidden="true">{r.status === 'succeeded' ? '✓' : '✕'}</span> <span class="t1">{fmtT(r.at)}</span> <span class="more">{r.kind ? `${r.kind} ` : ''}{r.name}{r.reason ? `: ${r.reason}` : ''}</span></li>{:else}<li class="more">No run yet.</li>{/each}</ol>
      {#if failed}<p class="callout warn">{plural(failed, 'run')} failed.</p>{/if}
      {#if box.envs.length > 1}<p class="actions" data-db-envs>Act in {#each box.envs as e (e)}<a class="btn sm" href={withQ(`#/services/${encodeURIComponent(svc)}/data/${encodeURIComponent(name)}`, { env: e })} aria-current={e === ndEnv ? 'page' : undefined} data-db-env={e}>{e}</a>{/each}</p>{/if}
      <p class="actions">{#if env}<OpsGroup bind:this={ops} {svc} {env} box={name} backup={b!.policy!.configuration} /><button type="button" class="btn" disabled={!!nd} title={nd ? `Deliver ${nd.version} to ${ndEnv} first` : undefined} onclick={() => ops?.openOp('backup')} data-db-backup-now="1">Back up now</button><button type="button" class="btn" aria-haspopup="dialog" disabled={!!nd} title={nd ? `Deliver ${nd.version} to ${ndEnv} first` : undefined} onclick={() => ops?.openOp('restore')} data-db-restore="1">Restore…</button>{#if nd}<span class="more" data-db-why>Both wait until {svc} {nd.version} runs in {ndEnv}.</span>{/if}{:else}<span class="more">{svc} runs in no environment yet: back up and restore act on what runs.</span>{/if}</p>
      <p class="more" data-db-restore-from>Restores from {b!.restore!.map((x) => RESTORE[x] ?? x).join(', ')}.</p>
    </section>
  {:else if b?.unread}<p class="more" data-db-unread>Pacto could not read the backups of {name}: {b.unread}</p>
  {:else}<p class="more" data-db-nopolicy><a href={addBackupHref(svc, name, env)} data-db-addbackup="1">Add a backup</a></p>{/if}
{/if}
