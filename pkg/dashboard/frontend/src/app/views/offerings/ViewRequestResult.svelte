<script lang="ts">
  import { possessive } from '../../kit/words.ts';
  import { provRows, failedOf, requestWord } from '../../data/flows/request.ts';
  // #/offerings/requests/<service>.<offering> (#600 M16 phase 10): a request's result, read from the fleet each time the
  // page draws. Requested, Approved (the service's contract reads it), Creating (until its provider reports the resource
  // Ready) and Ready, then the resource's name and the Secret its keys are in, as the provider's signed report names them:
  // until it does, each is unknown, never guessed. A request that waits as a draft names who approves it.
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import NotFound from '../../kit/NotFound.svelte';
  import { detailHref } from '../../kit/kit.ts';
  import { objectAuditHref } from '../../data/ax/events.ts';
  import { REQUEST_STATES, requestAt, producesSecret, familyOf, type RequestStatus, boxesOf, routesOf, loadIso } from '../../data/flows/reads.ts';
  import type { Route } from '../../router.ts';
  import { routeWords } from '../arrives/canvas.ts';

  let { svc, offering, st, route }: { svc: string; offering: string; st: RequestStatus | null; route: Route } = $props();
  const ref = $derived(route.query.get('ref') ?? '');
  const draft = $derived(route.query.get('draft') === '1');
  // whether its offering's family produces a connection Secret (read from the catalog); true until read
  let secret = $state(true);
  $effect(() => { const o = offering; let on = true; secret = true; void familyOf(o).then((f) => { if (on) secret = producesSecret(f); }, () => {}); return () => { on = false; }; });
  const failed = $derived(failedOf(st));
  // the version that asks for it: the one the publish named (?ref), else (a reload, a link) the service's newest published one
  let me = $state<{ version?: string; undelivered?: string } | null>(null);
  $effect(() => { const s = svc; let on = true; me = null; void loadIso(s).then((m) => { if (on) me = m; }, () => {}); return () => { on = false; }; });
  // R17-02 (rule 7, oneword): the request's state word is the one requestWord says on the Requests list and the service's page
  const at = $derived(requestAt(draft, !!ref && !draft, st, !!me?.undelivered));
  const version = $derived(ref.match(/:([^:@/]+)(@|$)/)?.[1] || me?.undelivered || me?.version || '');
  // Creating says what it waits for (r4 M8): the provider's own reason, else the version not delivered yet, else the provider
  const waits = $derived(st?.provisioning.find((p) => p.reason)?.reason || (me?.undelivered ? `it waits until ${svc} ${me.undelivered} is delivered: the provider creates it in each environment that runs that version` : 'the provider creates it in each environment that runs it'));
  // one row per resource: a service that both depends on the offering and configures it reads the same resource twice
  const rows = $derived(provRows(st));
  // C8 (cold test 3): a configuration with a host or a shared gateway says where it answers, the gateway it goes through and
  // whether that gateway's owner must accept it, in the builder review's words; read from the service's published revision
  let addr = $state<string[]>([]);
  $effect(() => {
    const s = svc, o = offering; let on = true; addr = [];
    void boxesOf(s).then(async (cs) => {
      const rs = (cs ?? []).filter((c) => c.offering === o && (c.values.host || c.gateway)); if (!rs.length) return;
      const facts = async (n: string) => { const m = await loadIso(n); return { owner: m?.team ?? '', envs: m?.stages ?? [] }; };
      // each environment's address as the server serves it (pkg/prereq RoutesOf, R15-fields), none while unread
      const me = await facts(s), routes = (await routesOf(s).catch(() => null)) ?? [];
      const hosts = (c: (typeof rs)[number]) => { const r = routes.find((x) => x.route === c.name); return r && Object.keys(r.byEnv).length ? me.envs.map((env) => ({ env, host: r.byEnv[env] ?? '' })) : ''; };
      const out = await Promise.all(rs.map(async (c) => routeWords(c.name, c.values, c.gateway ? await facts(c.gateway) : undefined, { name: s, envs: me.envs }, hosts(c))));
      if (on) addr = out;
    }, () => {});
    return () => { on = false; };
  });
</script>

{#if !svc || !offering}
  <NotFound kind="Request" name={route.seg[2] ?? ''} back={['Offerings', '#/offerings']} />
{:else}
  <!-- R6-24: a request is the service's, listed under Your requests; the offering is what it asks for, never its parent -->
  <Crumb parts={[['Offerings', '#/offerings'], ['Your requests', '#/offerings/requests'], [`${offering} for ${svc}`]]} />
  <PageHeader title="{offering} for {svc}{route.query.get('settings') === '1' ? ': changing settings' : ''}" verdict={failed ? `Problem: ${failed.reason || 'the provider could not create it'}.` : REQUEST_STATES[at] === 'Ready' ? 'Ready to use.' : draft && at === 0 ? `Waiting for ${st?.owner || 'team platform'} to approve it in Review.` : st === null ? "Pacto could not read the request's state, so it is unknown." : at === 2 ? `Creating: ${waits}. Pacto shows Ready once the provider reports it.` : at === 1 && st?.claim === 'requested' ? `Claimed, not created: ${svc} claims ${offering}, and its provider has not started creating it.` : at === 1 ? `Published in ${svc} ${me?.undelivered}: it is created once that version is approved into an environment and delivered there.` : 'Requested.'} />
  <div data-rq-status><ol class="del-steps rq-steps" aria-label="Request" data-rq-at={REQUEST_STATES[at]} data-state-of="request:{svc}/{offering}" data-state-word={requestWord(at, st).word.split(', step ')[0]}>{#each REQUEST_STATES as s, i (s)}<li aria-current={i === at ? 'step' : undefined} class={i < at ? 'done' : ''}>{s}</li>{/each}</ol>
  <dl class="kv rq-facts">{#each rows as p, i (i)}{#if p?.environment}<dt>Environment</dt><dd>{p.environment}</dd>{/if}<dt>Name</dt><dd class:mono={!!p?.externalRef} data-rq-name>{p?.externalRef || 'unknown until the provider creates it'}</dd>{#if secret}<dt>Secret</dt><dd class:mono={!!p?.secret} data-rq-secret>{p?.secret || 'unknown until the provider reports it'}</dd>{/if}{/each}{#if version}<dt>Revision</dt><dd>version {version} of {possessive(svc)} contract</dd>{/if}</dl></div>
  {#each addr as a (a)}<p data-rq-route>{a}</p>{/each}
  <p class="actions"><a class="btn primary" href={detailHref('svc', svc)} data-rq-open="1">Open {svc}</a><a class="btn" href={objectAuditHref(svc, { digest: ref.match(/@(sha256:[0-9a-f]+)/)?.[1] })} data-rq-audit="1">See in Audit log</a></p>
{/if}
