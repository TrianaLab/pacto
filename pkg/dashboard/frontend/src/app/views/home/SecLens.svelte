<script lang="ts">
  import { advisoryOfRow, exceptionOfRow } from '../../data/factRows.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import Calm from '../../kit/Calm.svelte';
  import FactList from '../../kit/FactList.svelte';
  import { fact } from '../../data/facts.registry.ts';
  import { homeScope } from '../../data/shell/home.ts';
  import { figAttrs } from '../../data/figures.ts';
  // secLens() (#600 M15l): what the Security lens lists under its mode bar, the one block it adds to Home. Every open
  // advisory a running revision carries, worst first, each opening its page; then the exceptions in force, the soonest
  // to expire first, each opening the advisory's exception drawer on its own exception. ?exc=<service> keeps one
  // service's exceptions (the service page's count links here) and ?exc=soon the ones that expire within 7 days. RC12:
  // each list is the rows of the fact its heading draws (kit/FactList), paged on the server, and each row carries what it
  // draws (severity, package, expiry, signer: pkg/facts advisoryRows, exceptionRows), so no row is dressed from the home
  // read's first 100 and none past it draws blank.
  import { plural, withQ } from '../../kit/kit.ts';
  import { SECW } from '../../kit/vocab.ts';
  let { base, asOf = '', exc = '' }: { base: string; asOf?: string; exc?: string } = $props();
  const SOON = 7;
  const days = (d: string) => Math.ceil((Date.parse(d) - (Date.parse(asOf) || Date.now())) / 864e5);
  // the served facts of the address's scope (pkg/facts): each heading and the list under it read one answer
  const FA = $derived(fact('security.advisories', homeScope()));
  // the exceptions the filter keeps: those expiring within 7 days (security.expiringSoon) or one service's
  const excKey = $derived(exc === 'soon' ? 'security.expiringSoon' : 'security.exceptions');
  const excAt = $derived(exc && exc !== 'soon' ? { ...homeScope(), service: exc } : homeScope());
  const FE = $derived(fact(excKey, excAt));
  const FS = $derived(fact('security.expiringSoon', homeScope()));
  const vHref = (id: string, o: Record<string, string> = {}) => withQ('#/vulnerabilities/' + encodeURIComponent(id), o);
  const fHref = (v: string) => withQ(base, { exc: v });
</script>

<section class="sec sec-lens" id="sec-list" aria-labelledby="sec-adv-h">
  <h2 class="h4" id="sec-adv-h">Open advisories <span class="more"><span {...figAttrs('security.advisories')}><FactFig f={FA} many={'advisories'} /></span> in the running revisions</span></h2>
  <FactList k="security.advisories" at={homeScope()} per={50} page="advp" label="Open advisories">{#snippet row(r)}{@const a = advisoryOfRow(r)}<li data-secadv={a.id}><span class="t1"><a href={vHref(a.id)}>{a.id}</a>{a.package ? ` in ${a.package}` : ''}</span><span class="r"><span class="sev-b sev-{a.severity}">{a.severity}</span></span><span class="s">{a.services == null ? 'services unknown' : plural(a.services, 'service')}{a.productionKnown && a.production != null ? `, ${a.production} in production` : ', production unknown'}</span></li>{/snippet}{#snippet none()}<Calm>No running revision carries an open advisory Pacto can read.</Calm>{/snippet}</FactList>
  <h2 class="h4" id="sec-exc-h">Exceptions in force <span class="more"><span {...figAttrs(excKey)}><FactFig f={FE} /></span>{#if !exc} · <FactFig f={FS} bare /> {SECW.expires} within {SOON} days{/if}</span></h2>
  <!-- R10-26 (RC63): a filter chip is a toggle button (aria-pressed) that writes the page state, never a link marked current -->
  <p class="chips" role="group" aria-label="Filter the exceptions"><!-- R17-21: a filter chip not picked is a choice, never struck through, and it says how many it would keep (0 included) -->
  <button type="button" class="chip filt" aria-pressed={!exc} onclick={() => (location.hash = fHref(''))}>All</button><button type="button" class="chip filt" aria-pressed={exc === 'soon'} onclick={() => (location.hash = fHref('soon'))} data-excsoon>Expires within {SOON} days · <FactFig f={fact('security.expiringSoon', homeScope())} bare /></button>{#if exc && exc !== 'soon'}<button type="button" class="chip" aria-pressed="true" aria-label="Stop showing only {exc}" onclick={() => (location.hash = fHref(''))}>{exc} ×</button>{/if}</p>
  <FactList k={excKey} at={excAt} per={50} page="excp" label="Exceptions in force">{#snippet row(key)}{@const e = exceptionOfRow(key)}<li data-secexc={e.svc}><span class="t1"><a href={vHref(e.id, { do: 'exception', exc: 'update:' + e.svc })}>{e.id}</a> on {e.svc}{e.version ? ` ${e.version}` : ''}</span><span class="r">{SECW.expires} {e.expires.slice(0, 10)}{days(e.expires) <= SOON ? ` (in ${plural(Math.max(0, days(e.expires)), 'day')})` : ''}</span><span class="s">signed by {e.signer}{e.reason ? ` · ${e.reason}` : ''}</span></li>{/snippet}{#snippet none()}<Calm>{exc ? 'No exception in force matches this filter.' : 'No exception is in force on a running revision.'}</Calm>{/snippet}</FactList>
</section>
