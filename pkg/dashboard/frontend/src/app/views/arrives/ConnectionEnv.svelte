<script lang="ts">
  // What the app receives from an offering it uses (#452 Lane M, the connection's inspector): each output key of the
  // Secret the offering publishes, injected into the workload's containers by the promoter's connection patch, under the
  // environment variable the app reads. A name typed here maps the key to what the app expects (DB_URL instead of
  // DATABASE_URL); the mapping is declared on the service's configuration (env) and published with its revision.
  import { untrack } from 'svelte';
  import { api } from '../../../lib/api.ts';
  import { refusalOf } from '../../data/errors.ts';
  import { node, secretName, envSuggest, type Canvas, type CEdge } from './canvas.ts';

  // fam: the offering's interface family (relational, keyValue), which names the client setting a certificate turns on
  let { c, edge, offering, env, fam = '', disabled = false, onchange }: { c: Canvas; edge: CEdge; offering: string; env: string; fam?: string; disabled?: boolean; onchange: (m: Record<string, string>) => void } = $props();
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
  // cold test 11 C3: a connection drawn here reads its keys under names prefixed by its block (POSTGRESQL_URI) from the
  // start, so two blocks never give the app the same bare uri; a published one keeps the names its app already reads
  let prefixed = false;
  $effect(() => { if (conn && !prefixed && !edge.pub && !edge.env && !disabled && todo.length) { prefixed = true; untrack(useAll); } });
  // the bulk rename says its pattern once (POSTGRESQL_*), never every name it writes
  const prefix = $derived(envSuggest(cfgName || offering, 'x').slice(0, -1));
  // the names the app reads, each under its new name when it has one
  const gets = $derived((conn?.keys ?? []).map((k) => edge.env?.[k.key] || k.env));
  // cold test 3 C4: what attaches to the claimed block and names a host (a certificate, whatever its offering is called)
  // changes the connection: it is encrypted, for that host, signed by its issuer
  const tls = $derived(c.edges.filter((e) => e.kind === 'attach' && e.to === edge.to).map((e) => node(c, e.from)).filter((n) => n?.values?.host));
  // one example value for each key, so the app's author knows what arrives (cold test 4 C4); a key this does not know
  // gets none rather than a made-up one
  // ponytail: by the key's name; an example in the offering's outputs when a catalog declares one
  const PORTS: [RegExp, string][] = [[/postgres/, '5432'], [/mysql|maria/, '3306'], [/redis|valkey|cache/, '6379'], [/kafka/, '9092'], [/nats/, '4222'], [/rabbit|amqp/, '5672']];
  const port = $derived(PORTS.find(([re]) => re.test(offering))?.[1] ?? '');
  const db = $derived((cfgName || offering).replace(/-/g, '_'));
  function example(key: string): string {
    const k = key.toLowerCase();
    if (/^(host|hostname|address)$/.test(k)) return cfgName || offering;
    if (k === 'port') return port;
    if (/^(dbname|database|db)$/.test(k)) return db;
    if (/^(user|username)$/.test(k)) return 'app';
    if (/password|secret|token/.test(k)) return 'a generated password';
    if (/^(uri|url|dsn)$/.test(k)) return `${offering}://app:…@${cfgName || offering}${port ? ':' + port : ''}${/postgres|mysql|maria/.test(offering) ? '/' + db : ''}`;
    return '';
  }
  // what a certificate on the claimed block changes for the app: the client setting that checks the server, by family
  const CLIENT: Record<string, string> = { relational: 'sslmode=verify-full', keyValue: 'tls=true' };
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
  <p data-cb-conn-gets>Your app gets {gets.length} environment {gets.length > 1 ? 'variables' : 'variable'}, named exactly as the container sees them, each with an example value:</p>
  <!-- cold test 8 C5: each row is the variable as the process reads it, its full example and the Secret key it comes from -->
  <ul class="rows cb-vars" data-cb-conn-vars aria-label="Environment variables the app reads">{#each conn.keys as k, i (k.key)}{@const ex = example(k.key)}<li><code class="mono" title="The environment variable exactly as the container sees it">{gets[i]}={ex || '…'}</code><span class="more">from the Secret key <code class="mono">{k.key}</code></span></li>{/each}</ul>
  <p class="more" data-cb-conn-how>Each arrives as an environment variable in every container of the workload, read from the Secret <span class="mono" data-cb-secret>{secret}</span> in {env}. Every environment has its own Secret with its own values; the variable names stay the same in each.</p>
  <!-- cold test 8 C6: what the certificate changes, from this connection's own values, split into what Pacto does and what
       the person changes in the workload, each with its snippet -->
  {#each tls as t (t!.id)}{@const host = t!.values!.host}{@const mount = `/etc/tls/${t!.name}/ca.crt`}<div class="callout info" data-cb-conn-tls><p>{t!.name} protects this connection for <code class="mono">{host}</code>. Once you publish, the connection is encrypted.</p>
    <p class="h4" data-cb-tls-pacto>Pacto does this</p><ul>
      <li>Issues the certificate for <code class="mono">{host}</code>{t!.values!.issuer ? `, signed by ${t!.values!.issuer}` : ''}, into the Secret <code class="mono">{t!.name}-tls</code> in {env}. Its key <code class="mono">ca.crt</code> is the CA file the app trusts.</li>
      <li>Keeps the variables above as they are: <code class="mono">{gets[(conn.keys ?? []).findIndex((k) => /^(host|hostname|address)$/i.test(k.key))] ?? 'host'}</code> still reads <code class="mono">{cfgName || offering}</code>, the name inside the cluster.</li></ul>
    <p class="h4" data-cb-tls-you>You change your workload</p><ul>
      <li>Mount the key <code class="mono">ca.crt</code> of the Secret <code class="mono">{t!.name}-tls</code> at <code class="mono">{mount}</code>.</li>
      <li>Connect to <code class="mono">{host}</code> with the client setting that checks the server certificate{CLIENT[fam] ? ':' : '.'}{#if CLIENT[fam]} <code class="mono cb-ex" data-cb-tls-snippet>{fam === 'relational' ? `${offering}://app:…@${host}${port ? ':' + port : ''}/${db}?${CLIENT[fam]}&sslrootcert=${mount}` : `${host}${port ? ':' + port : ''} ${CLIENT[fam]}`}</code>{/if}</li></ul></div>{/each}
  <details class="cb-rename" data-cb-rename open={!!Object.keys(edge.env ?? {}).length}><summary>Use other variable names</summary>
    <p class="more" data-cb-rename-why>{disabled ? 'Only a person who may change this service renames them.' : 'Only when your app reads a key under a different variable; leave a field empty to keep its name.'}</p>
    {#if todo.length && !disabled}<p><button type="button" class="btn sm" data-cb-envsuggest="1" onclick={useAll}>Use {prefix}* names</button></p>{:else if prefix && !todo.length && (conn.keys ?? []).some(sugg)}<p class="more" data-cb-envsuggest-done>Every key already has its own name.</p>{/if}
    <ul class="rows cb-conn" aria-label="Environment variables the app reads">{#each conn.keys as k (k.key)}<li><label class="cb-f"><span><span class="mono">{k.key}</span>: your app reads <span class="mono">${edge.env?.[k.key] || k.env}</span></span>
      <input class="mono" value={edge.env?.[k.key] ?? ''} aria-label="Other variable name for {k.key}" data-cb-envmap={k.key} {disabled} onchange={(e) => set(k.key, e.currentTarget.value)} /></label></li>{/each}</ul>
  </details>
{/if}
