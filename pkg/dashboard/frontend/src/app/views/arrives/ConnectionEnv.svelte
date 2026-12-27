<script lang="ts">
  import { possessive } from '../../kit/words.ts';
  // What the app receives from an offering it uses (#452 Lane M, the connection's inspector): each output key of the
  // Secret the offering publishes, injected into the workload's containers by the promoter's connection patch, under the
  // environment variable the app reads. A name typed here maps the key to what the app expects (DB_URL instead of
  // DATABASE_URL); the mapping is declared on the service's configuration (env) and published with its revision.
  import { untrack } from 'svelte';
  import { readConnection } from '../../data/builder/reads.ts';
  import { refusalOf } from '../../data/errors.ts';
  import { node, tlsVarsOn, secretName, envSuggest, tlsOf, tlsVars, tlsSnippets, tlsSecret, dnsWords, replacedBy, type Canvas, type CEdge } from './canvas.ts';
  import { copyText } from '../../ui.svelte.ts';
  import { portOf } from '../../data/prereq.ts';
  import { tokensOf } from '../../iso/geo.ts';

  // dnsHosts: the hosts the served prerequisites say need a DNS record (HostNeedsDnsRecord, pkg/prereq): the panel never
  // judges a host itself (R15-fields)
  // fam: the offering's interface family (relational, keyValue), which names the client setting a certificate turns on
  // domain: the consuming service's business domain, which the promoter's names carry (resourceName)
  // envs: every environment the service runs in, which the workload snippet's one Secret value covers (cold test 13 C3)
  let { c, edge, offering, env, envs = [], fam = '', domain = '', disabled = false, dnsHosts = [], onchange }: { c: Canvas; edge: CEdge; offering: string; env: string; envs?: readonly string[]; fam?: string; domain?: string; disabled?: boolean; dnsHosts?: readonly string[]; onchange: (m: Record<string, string>) => void } = $props();
  type Conn = Awaited<ReturnType<typeof readConnection>>;
  let conn = $state<Conn | null>(null);
  let why = $state('');
  // the claim (the service and its configuration) asks for the real Secret name the claim gets
  const svcName = $derived(node(c, edge.from)?.name ?? ''), cfgName = $derived(node(c, edge.to)?.name ?? '');
  $effect(() => { const o = offering, e = env, cl = { service: svcName, configuration: cfgName }; untrack(() => { conn = null; why = ''; readConnection(o, e, cl).then((x) => (conn = x), (err) => (why = refusalOf(err).message)); }); });
  // the Secret by its real name: the server's, else the offering's template filled with the configuration's name
  const secret = $derived(conn?.secret ? secretName(conn.secret, node(c, edge.to)?.name ?? offering) : `${possessive(offering)} connection Secret`);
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
  // (cold test 12 C2: the one TLS record Review reads too, tlsOf)
  const tls = $derived(tlsOf(c, edge.to));
  // R12-16 (RC67): when the connection is encrypted, said once from the same facts the You change part reads (the DNS
  // record and the variables the app still has to switch to), so the panel never says encrypted and without TLS at once
  const tlsSaid = (noDns: boolean, mustSwitch: boolean) => `The connection is encrypted once you deliver${noDns ? '' : ', its DNS record exists (see below)'}${mustSwitch ? ' and your app reads the TLS variables under You change; until then it connects without TLS' : ''}.`;
  // each certificate's Secret in this environment, named after its claim as the promoter names it
  let secrets = $state<Record<string, string>>({});
  $effect(() => { const ts = tls, e = env, d = domain; void Promise.all(ts.map(async (t) => [t.cert, await tlsSecret(t, e, d)] as const)).then((xs) => { secrets = Object.fromEntries(xs); }); });
  // cold test 16 B1: one snippet per environment, each with that environment's literal Secret (tlsSnippets reads tlsSecret,
  // the resolver of the line above), on a tab per environment that opens on the one this panel shows
  let snips = $state<Record<string, Awaited<ReturnType<typeof tlsSnippets>>>>({});
  let snipEnv = $state('');
  $effect(() => { const ts = tls, es = envs.length ? envs : [env], d = domain; void Promise.all(ts.map(async (t) => [t.cert, await tlsSnippets(t, varsOf(t), es, d)] as const)).then((xs) => { snips = Object.fromEntries(xs); }); });
  // one example value for each key, so the app's author knows what arrives (cold test 4 C4); a key this does not know
  // gets none rather than a made-up one
  const port = $derived(portOf(offering));
  const db = $derived((cfgName || offering).replace(/-/g, '_'));
  function example(key: string): string {
    const k = key.toLowerCase();
    if (/^(host|hostname|address)$/.test(k)) return cfgName || offering;
    if (k === 'port') return port;
    if (/^(dbname|database|db)$/.test(k)) return db;
    if (/^(user|username)$/.test(k)) return 'app';
    // cold test 16 M5: a generated value reads as one, never as a literal
    if (/password|secret|token/.test(k)) return '<generated, hidden>';
    if (/^(uri|url|dsn)$/.test(k)) return `${offering}://app:<password>@${cfgName || offering}${port ? ':' + port : ''}${/postgres|mysql|maria/.test(offering) ? '/' + db : ''}`;
    return '';
  }
  // what a certificate on the claimed block gives the app: the TLS variables and the snippet that adds them with the mount
  const varsOf = (t: (typeof tls)[number]) => tlsVars(t, { offering, fam, port, db });
  // cold test 14 C1: with a certificate on the block, the plain address variables are replaced by the TLS ones; one rule
  // (replacedBy) names which variable replaces each, read by the list and by the sentence that says to switch
  // R14-17 (RC67): the same variables the temporary environment's line reads (canvas tlsVarsOn), so the two never disagree
  const tlsVarsAll = $derived(tlsVarsOn(c, edge.to, offering, fam));
  const repl = $derived((key: string) => replacedBy(key, tlsVarsAll.map((v) => v.name)));
  const switches = $derived((conn?.keys ?? []).map((k, i) => ({ from: gets[i], to: repl(k.key) })).filter((x) => x.to));
  // the plan judges each name (the kernel refuses one that is no environment variable name)
  function set(key: string, v: string) {
    const t = v.trim();
    const m = { ...(edge.env ?? {}) };
    if (t) m[key] = t; else delete m[key];
    onchange(m);
  }
</script>

<!-- R18-47 (RC39): a long value or path breaks only after a '/', '_', '-' or '.' (geo.ts tokensOf, the drawings' one token
     rule), never mid-word: '/etc/tls/postgresql-certificate/ca.crt', never 'postgr | esql' -->
{#snippet tok(v: string)}{#each tokensOf(v) as t, i (i)}{t}<wbr />{/each}{/snippet}

<h4 class="h4">What the app receives</h4>
{#if why}<p class="more" data-cb-conn-unread>Pacto could not read what {offering} gives the app here: {why}</p>
{:else if !conn}<p class="more">Reading what {offering} gives the app…</p>
{:else if conn.unread}<p class="more" data-cb-conn-unread>{conn.unread}</p>
{:else if !conn.keys?.length}<p class="more" data-cb-conn-none title={conn.none || undefined}>{offering} passes nothing to the app: no address, user name or password arrives in its environment variables. Its owner has not said what it hands over, so the app has to find it on its own; ask the owner of {offering} how to reach it.</p>
{:else}
  <!-- cold test 15 C4: one count from the lists drawn below, split into what Pacto delivers and what the person changes -->
  <!-- the open draft's variables, a list only this page holds (the held key connection.variables): what Pacto delivers and what you add -->
  <p data-cb-conn-gets>Your app reads the environment variables below, named exactly as the container sees them{tlsVarsAll.length ? ': Pacto delivers some and you add the rest' : ''}.</p>
  <p class="h4" data-cb-conn-pacto>Pacto delivers</p>
  <!-- cold test 8 C5: each row is the variable as the process reads it, its full example and the Secret key it comes from -->
  <ul class="rows cb-vars" data-cb-conn-vars aria-label="Environment variables Pacto delivers">{#each conn.keys as k, i (k.key)}{@const ex = example(k.key)}<li data-cb-var-replaced={repl(k.key) || undefined}><code class="mono" title="The environment variable exactly as the container sees it">{@render tok(`${gets[i]}=${ex || '…'}`)}</code><span class="more">from the Secret key <code class="mono">{k.key}</code>{#if repl(k.key)}; your app switches to <code class="mono">{repl(k.key)}</code>: see You change{/if}</span></li>{/each}</ul>
  <p class="more" data-cb-conn-how>Each arrives as an environment variable in every container of the workload, read from the Secret <span class="mono" data-cb-secret>{secret}</span> in {env}. Every environment has its own Secret with its own values; the variable names stay the same in each.</p>
  <!-- cold test 8 C6: what the certificate changes, from this connection's own values, split into what Pacto does and what
       the person changes in the workload, each with its snippet -->
  <!-- cold test 8 C6, 12 C2 and C3: what the certificate changes, from the one TLS record: what Pacto does, the variables
       the connection gains, where the host resolves, and the workload change as a snippet to copy -->
  {#each tls as t (t.cert)}{@const vs = varsOf(t)}{@const sec = secrets[t.cert] ?? `${possessive(t.cert)} Secret`}{@const ss = snips[t.cert] ?? []}{@const cur = ss.find((x) => x.env === (snipEnv || env)) ?? ss[0]}<div class="callout info" data-cb-conn-tls><p>{t.cert} protects this connection for <code class="mono">{t.host}</code>. {tlsSaid(!dnsHosts.includes(t.host), switches.length > 0)}</p>
    <p class="more" data-cb-tls-dns>The host is the name the certificate is valid for.{dnsHosts.includes(t.host) ? ` ${dnsWords(t.host, t.target)}` : ''}</p>
    <p class="h4" data-cb-tls-pacto>Pacto delivers</p><ul>
      <li>The certificate for <code class="mono">{t.host}</code>{t.issuer ? `, signed by ${t.issuer}` : ''}, in the Secret <code class="mono" data-cb-tls-secret>{sec}</code> in {env}. Its key <code class="mono">ca.crt</code> is the CA file the app trusts.</li></ul>
    <p class="h4" data-cb-tls-you>You change</p>
    {#if switches.length}<p data-cb-tls-switch>Switch your app from {#each switches as x, i (x.from)}{i ? ' and ' : ''}<code class="mono">{x.from}</code> to <code class="mono">{x.to}</code>{/each}: the plain {switches.length > 1 ? 'variables connect' : 'variable connects'} without TLS.</p>{/if}
    <p class="more" data-cb-tls-vars>Pacto does not edit your workload: add {vs.length > 1 ? 'these variables' : 'this variable'} and the <code class="mono">ca.crt</code> mount at <code class="mono">{@render tok(t.mount)}</code> with the snippet below.{ss.length > 1 ? ' Each environment has its own Secret, so copy the snippet of each environment into its workload.' : ''} The password stays in its own variable.</p>
    <ul class="rows cb-vars" aria-label="TLS variables you add">{#each vs as v (v.name)}<li><code class="mono">{@render tok(`${v.name}=${v.value}`)}</code></li>{/each}</ul>
    {#if ss.length > 1}<div class="seg" role="tablist" aria-label="Snippet for each environment" data-cb-tls-envs>{#each ss as x (x.env)}<button type="button" role="tab" aria-selected={x === cur} data-cb-tls-env={x.env} onclick={() => (snipEnv = x.env)}>{x.env}</button>{/each}</div>{/if}
    {#if cur}<pre class="code cb-snip" role={ss.length > 1 ? 'tabpanel' : undefined} data-cb-tls-snippet={cur.env}>{cur.text}</pre><p><button type="button" class="btn sm" data-cb-tls-copy onclick={() => copyText(cur.text, `Copied the workload snippet for ${cur.env}`)}>Copy the snippet{ss.length > 1 ? ` for ${cur.env}` : ''}</button></p>{/if}</div>{/each}
  <details class="cb-rename" data-cb-rename open={!!Object.keys(edge.env ?? {}).length}><summary>Use other variable names</summary>
    <p class="more" data-cb-rename-why>{disabled ? 'Only a person who may change this service renames them.' : 'Only when your app reads a key under a different variable; leave a field empty to keep its name.'}</p>
    {#if todo.length && !disabled}<p><button type="button" class="btn sm" data-cb-envsuggest="1" onclick={useAll}>Use {prefix}* names</button></p>{:else if prefix && !todo.length && (conn.keys ?? []).length}<p class="more" data-cb-envsuggest-done>Every key already has its own name.</p>{/if}
    <ul class="rows cb-conn" aria-label="Environment variables the app reads">{#each conn.keys as k (k.key)}<li><label class="cb-f"><span><span class="mono">{k.key}</span>: your app reads <span class="mono">${edge.env?.[k.key] || k.env}</span></span>
      <input class="mono" value={edge.env?.[k.key] ?? ''} aria-label="Other variable name for {k.key}" data-cb-envmap={k.key} {disabled} onchange={(e) => set(k.key, e.currentTarget.value)} /></label></li>{/each}</ul>
  </details>
{/if}
