<script lang="ts">
  // The mockup's selfBanner() on Build (#600, M10b): Pacto is one more service of the platform, and its dashboard one UI
  // a team may expose. The settings version comes with the declarative platform update; until then the banner says so.
  // Exposing the UI is declared on the pacto offering: the toggle previews that declaration, the offering page applies it.
  const SLOTS = ['route', 'TLS', 'hostname', 'login'];
  let on = $state(false);
  const yaml = $derived(`expose:   # one declaration: the UI and the composite that publishes it\n  ui: Pacto dashboard\n  composite: public-ui\n  enabled: ${on}\n  needs: { ${SLOTS.map((s) => `${s}: null`).join(', ')} }\n  url: ${on ? 'set by the route and hostname slots' : 'none (cluster-internal)'}`);
</script>

<section class="card selfm compact" aria-labelledby="sm-h"><p><b id="sm-h">Pacto governs itself</b> · its settings arrive with the declarative platform update · <a href="#/settings">Settings</a></p><details class="xu-d"><summary>Expose the dashboard</summary><section class="xu" data-xu="pacto-dashboard" aria-labelledby="xu-pacto-dashboard"><h2 class="h4" id="xu-pacto-dashboard">Pacto dashboard</h2><label class="chk"><input type="checkbox" data-xuon="pacto-dashboard" bind:checked={on}> Expose the UI <span class="more">{on ? 'outside the cluster' : 'off: cluster-internal only'}</span></label>
  {#if on}<p class="xu-url"><span class="more">The URL appears once the route, TLS, hostname and login slots are filled on the pacto offering.</span> <a href="#/offerings/pacto">Open the pacto offering</a></p>{/if}<details class="lbl"><summary>Code</summary><pre class="code">{yaml}</pre></details></section></details></section>
