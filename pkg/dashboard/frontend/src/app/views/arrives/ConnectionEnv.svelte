<script lang="ts">
  // What the app receives from an offering it uses (#452 Lane M, the connection's inspector): each output key of the
  // Secret the offering publishes, injected into the workload's containers by the promoter's connection patch, under the
  // environment variable the app reads. A name typed here maps the key to what the app expects (DB_URL instead of
  // DATABASE_URL); the mapping is declared on the service's configuration (env) and published with its revision.
  import { untrack } from 'svelte';
  import { api } from '../../../lib/api.ts';
  import { refusalOf } from '../../data/errors.ts';
  import { node, secretName, envSuggest, type Canvas, type CEdge } from './canvas.ts';

  let { c, edge, offering, env, disabled = false, onchange }: { c: Canvas; edge: CEdge; offering: string; env: string; disabled?: boolean; onchange: (m: Record<string, string>) => void } = $props();
  type Conn = Awaited<ReturnType<typeof api.blockConnection>>;
  let conn = $state<Conn | null>(null);
  let why = $state('');
  // the claim (the service and its configuration) asks for the real Secret name the claim gets
  const svcName = $derived(node(c, edge.from)?.name ?? ''), cfgName = $derived(node(c, edge.to)?.name ?? '');
  $effect(() => { const o = offering, e = env, cl = { service: svcName, configuration: cfgName }; untrack(() => { conn = null; why = ''; api.blockConnection(o, e, cl).then((x) => (conn = x), (err) => (why = refusalOf(err).message)); }); });
  // the Secret by its real name: the server's, else the offering's template filled with the configuration's name
  const secret = $derived(conn?.secret ? secretName(conn.secret, node(c, edge.to)?.name ?? offering) : `${offering}'s connection Secret`);
  // cold test 2 M2: a key that arrives under a bare lower-case name (uri) gets a prefixed suggestion (POSTGRESQL_URI)
  const plain = (n: string) => /^[A-Z][A-Z0-9_]*$/.test(n) && n.includes('_');
  const sugg = (k: { key: string; env: string }) => (plain(k.env) ? '' : envSuggest(cfgName || offering, k.key));
  const todo = $derived((conn?.keys ?? []).filter((k) => sugg(k) && !edge.env?.[k.key]));
  const useAll = () => onchange({ ...(edge.env ?? {}), ...Object.fromEntries(todo.map((k) => [k.key, sugg(k)])) });
  // the plan judges each name (the kernel refuses one that is no environment variable name)
  function set(key: string, v: string) {
    const t = v.trim();
    const m = { ...(edge.env ?? {}) };
    if (t) m[key] = t; else delete m[key];
    onchange(m);
  }
</script>

<h4 class="h4">What the app receives</h4>
{#if why}<p class="more" data-cb-conn-unread>Pacto could not read what {offering} gives the app here: {why}</p>
{:else if !conn}<p class="more">Reading what {offering} gives the app…</p>
{:else if conn.unread}<p class="more" data-cb-conn-unread>{conn.unread}</p>
{:else if !conn.keys?.length}<p class="more" data-cb-conn-none title={conn.none || undefined}>{offering} passes nothing to the app: no address, user name or password arrives in its environment variables. Its owner has not said what it hands over, so the app has to find it on its own; ask the owner of {offering} how to reach it.</p>
{:else}
  <p class="more" data-cb-conn-how>Each key arrives as an environment variable in every container of the workload, read from the Secret <span class="mono" data-cb-secret>{secret}</span> in {env}. Every environment has its own Secret with its own values; the variable names stay the same in each.</p>
  <ul class="rows cb-conn" aria-label="Environment variables the app reads">{#each conn.keys as k (k.key)}<li><label class="cb-f"><span><span class="mono">{k.key}</span>: your app reads <span class="mono">${edge.env?.[k.key] || k.env}</span></span>
    <input class="mono" value={edge.env?.[k.key] ?? ''} placeholder={sugg(k) ? `e.g. ${sugg(k)}` : 'Other name (optional)'} aria-label="Other variable name for {k.key} (optional)" data-cb-envmap={k.key} {disabled} onchange={(e) => set(k.key, e.currentTarget.value)} /></label></li>{/each}</ul>
  {#if todo.length && !disabled}<p><button type="button" class="btn sm" data-cb-envsuggest="1" onclick={useAll}>Use {todo.map(sugg).join(', ')}</button></p>{/if}
  <p class="more">Type another name only when your app reads that key under a different variable.</p>
{/if}
