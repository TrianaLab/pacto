<script lang="ts">
  // The mockup's selfBanner() on Build (#600, M10b): Pacto is one more service of the platform, and its dashboard one UI
  // a team may expose. Its settings are the installation's chart values, read on the Settings page.
  // Exposing the UI is declared on the pacto offering: the toggle previews that declaration, the offering page applies it.
  // On Settings (settings) it is the full card: how the installation is governed (the settings declaration's version),
  // then the same Expose the dashboard and the History of how Pacto came to govern itself: installed by helm, its live
  // values adopted as the first signed settings declaration, every later version a change through Settings.
  type Ver = { v: string; signer: string };
  let { settings = false, version = '', gitops = false, history = [] }: { settings?: boolean; version?: string; gitops?: boolean; history?: Ver[] } = $props();
  const first = $derived(history.at(-1));
  const SLOTS = ['route', 'TLS', 'hostname', 'login'];
  let on = $state(false);
  const yaml = $derived(`expose:   # one declaration: the UI and the composite that publishes it\n  ui: Pacto dashboard\n  composite: public-ui\n  enabled: ${on}\n  needs: { ${SLOTS.map((s) => `${s}: null`).join(', ')} }\n  url: ${on ? 'set by the route and hostname slots' : 'none (cluster-internal)'}`);
</script>

<section class="card selfm" class:compact={!settings} aria-labelledby="sm-h">{#if settings}<h2 class="h4" id="sm-h">Pacto governs itself</h2><p>{#if gitops}Managed by Argo CD: changes are shown as code to commit.{:else if version}Bootstrapped with helm install · now self-managed: settings published as <span class="mono">pacto-settings version {version}</span>, signed.{:else}Bootstrapped with helm install · no settings declaration is published yet: the first change through Settings publishes version 1.{/if} Its settings are one signed declaration the operator reconciles: {version ? `version ${version} is current` : 'no version is published yet'}.</p>{:else}<p><b id="sm-h">Pacto governs itself</b> · its settings are the chart values of this installation · <a href="#/settings">Settings</a></p>{/if}<details class="xu-d"><summary>Expose the dashboard</summary><section class="xu" data-xu="pacto-dashboard" aria-labelledby="xu-pacto-dashboard"><h2 class="h4" id="xu-pacto-dashboard">Pacto dashboard</h2><label class="chk"><input type="checkbox" data-xuon="pacto-dashboard" bind:checked={on}> Expose the UI <span class="more">{on ? 'outside the cluster' : 'off: cluster-internal only'}</span></label>
  {#if on}<p class="xu-url"><span class="more">The URL appears once the route, TLS, hostname and login slots are filled on the pacto offering.</span> <a href="#/offerings/pacto">Open the pacto offering</a></p>{/if}<details class="lbl"><summary>Code</summary><pre class="code">{yaml}</pre></details></section></details>
  {#if settings}<details class="bmore"><summary>History</summary><ol class="trace"><li class="done">helm install pacto (imperative bootstrap)</li>{#if first?.v === '1'}<li class="done">self-adopted: the live values published as version {first.v}{first.signer ? `, signed by ${first.signer}` : ''}</li>{/if}{#if history.length > 1}<li class={gitops ? '' : 'cur'}>since then · changes through Settings, version {history.at(-2)?.v} to version {version}{gitops ? '; now Argo CD manages the release' : ''}</li>{:else if !first}<li class="cur">no settings declaration is published yet</li>{/if}</ol></details>{/if}</section>
