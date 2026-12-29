<script lang="ts">
  import { identity } from '../../kit/human.ts';
  // The Settings version chip (#600 M16 phase 3): how the installation is governed, folded into one chip, 'Version 3 ·
  // signed by alice · History'. Opened, it says Pacto governs itself (installed by helm, its live values adopted as the
  // first signed settings declaration, every later version a change through Settings), Expose the dashboard (declared
  // on the pacto offering: the toggle previews that declaration, the offering page applies it) and the History.
  type Ver = { v: string; signer: string };
  // unread: the versions could not be read, so the chip says unknown, never "not published yet" (R14-13)
  let { version = '', gitops = false, history = [], unread = false }: { version?: string; gitops?: boolean; history?: Ver[]; unread?: boolean } = $props();
  const first = $derived(history.at(-1));
  const signer = $derived(identity(history[0]?.signer ?? ''));
  const SLOTS = ['route', 'TLS', 'hostname', 'login'];
  let on = $state(false);
  const yaml = $derived(`expose:   # one declaration: the UI and the composite that publishes it\n  ui: Pacto dashboard\n  composite: public-ui\n  enabled: ${on}\n  needs: { ${SLOTS.map((s) => `${s}: null`).join(', ')} }\n  url: ${on ? 'set by the route and hostname slots' : 'none (cluster-internal)'}`);
</script>

<details class="selfm"><summary class="chip" id="sm-h" title="{version ? `Version ${version}` : unread ? 'Settings version unknown: Pacto could not read it' : 'Settings not published yet'}{signer ? ` · signed by ${signer}` : ''}">History</summary><div class="card"><h2 class="h4">Pacto governs itself</h2><p>{#if gitops}Managed by Argo CD: settings are still published to OCI as signed declarations and the operator applies them.{:else if version}Bootstrapped with helm install · now self-managed: settings published as <span class="mono">pacto-settings version {version}</span>, signed.{:else}Bootstrapped with helm install · no settings declaration is published yet: the first change through Settings publishes version 1.{/if} Its settings are one signed declaration the operator reconciles: {version ? `version ${version} is current` : 'no version is published yet'}.</p><details class="xu-d"><summary>Expose the dashboard</summary><section class="xu" data-xu="pacto-dashboard" aria-labelledby="xu-pacto-dashboard"><h2 class="h4" id="xu-pacto-dashboard">Pacto dashboard</h2><label class="chk"><input type="checkbox" data-xuon="pacto-dashboard" bind:checked={on}> Expose the UI <span class="more">{on ? 'outside the cluster' : 'off: cluster-internal only'}</span></label>
  {#if on}<p class="xu-url"><span class="more">The URL appears once the route, TLS, hostname and login slots are filled on the pacto offering.</span> <a href="#/offerings/pacto">Open the pacto offering</a></p>{/if}<details class="lbl"><summary>Code</summary><pre class="code">{yaml}</pre></details></section></details>
  <details class="bmore"><summary>History</summary><ol class="trace"><li class="done">helm install pacto (imperative bootstrap)</li>{#if first?.v === '1'}<li class="done">self-adopted: the live values published as version {first.v}{first.signer ? `, signed by ${identity(first.signer)}` : ''}</li>{/if}{#if history.length > 1}<li class={gitops ? '' : 'cur'}>since then · changes through Settings, version {history.at(-2)?.v} to version {version}{gitops ? '; now Argo CD manages the release' : ''}</li>{:else if !first}<li class="cur">no settings declaration is published yet</li>{/if}</ol></details></div></details>
