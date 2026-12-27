<script lang="ts">
  // ExportChart: Settings' Export as chart, the form. pacto export helm reads every cluster with the caller's own kubeconfig,
  // which the dashboard does not hold, so the form writes that command (the agent runs the same) instead of a chart.
  import { copyText } from '../../ui.svelte.ts';
  import { FieldCheck, ruleCheck } from '../../kit/fieldCheck.svelte.ts';
  import { validation, required, form } from '../../kit/validation.ts';
  let { clusters }: { clusters: string[] | null } = $props();
  let xscope = $state('all'), xto = $state('folder'), xrepo = $state(''), xtried = $state(false), xsaid = $state('');
  const xcmd = $derived(`pacto export helm ${xto === 'oci' ? `--push ${xrepo}` : '-o pacto-installation'}${xscope === 'all' ? '' : ` --context ${xscope} --cluster ${xscope}`}`);
  // R15-forms (RC05): where the chart is pushed is judged by the server's chartRepo rule (POST /api/field-check), the rule
  // pacto export helm --push applies, as it is typed; the form only says it is missing
  const xc = new FieldCheck(() => (xto === 'oci' && xrepo.trim() ? ruleCheck('chartRepo', 'the chart', xrepo, 'repo') : null));
  const xv = $derived(validation([required('repo', xrepo, 'the OCI repository to push to', xto === 'oci'), ...xc.rules]));
  const xcode = $derived(xc.at('repo')[0]?.code ?? (xv.of('repo') ? 'ParameterRequired' : ''));
  const xpGo = () => {
    xtried = true;
    xsaid = xv.ok ? xcmd : '';
    if (xv.ok) copyText(xcmd, 'pacto export helm copied: run it where your kubeconfig reaches the clusters');
  };
</script>

<h3 class="h4" id="xp-h">Export as chart</h3><p class="more">Renders everything Pacto installed and governs as a Helm chart you can install again. A Pacto that starts against a cluster installed from it adopts those objects, so its diff is empty.</p>
<div class="form xp-f" role="group" aria-labelledby="xp-h" use:form={xv}><label class="fld"><span>Scope</span><select data-field="scope" bind:value={xscope}><option value="all">Whole installation</option>{#each clusters ?? [] as c (c)}<option value={c}>Cluster {c}</option>{/each}</select></label>
  <fieldset class="fld"><legend>Target</legend><label class="chk"><input type="radio" name="xp-to" bind:group={xto} value="folder"> Download a folder</label><label class="chk"><input type="radio" name="xp-to" bind:group={xto} value="oci"> Push to an OCI repository</label></fieldset>
  {#if xto === 'oci'}<label class="fld xp-repo"><span>OCI repository</span><input bind:value={xrepo} placeholder="oci://registry.example.com/platform/pacto-install" autocomplete="off" spellcheck="false" aria-invalid={xv.invalid('repo', xtried)} aria-describedby="xp-repo-h xp-repo-e"><small id="xp-repo-h">Signed like every Pacto artifact, versioned by the installation revision and recorded in the Audit log</small>{#if xtried && xv.of('repo')}<p class="ferr" id="xp-repo-e" data-code={xcode}><b>{xcode}</b> {xv.of('repo')}</p>{/if}</label>{/if}</div>
<h4 class="h4">What the chart holds</h4><p class="more">Which objects carry Pacto's ownership labels in {xscope === 'all' ? 'the installation' : xscope} is unknown until the export reads them.</p>
<p class="callout info">Secrets are exported as references, never values: each one becomes a secret store path or a value the installer supplies.</p>
<div class="actions"><button type="button" class="btn primary" data-xp-go="1" onclick={xpGo}>{xto === 'oci' ? 'Push the chart' : 'Download the chart'}</button></div>{#if xsaid}<p class="more" role="status">The export reads each cluster with your own credentials, so it runs where your kubeconfig reaches them: <span class="mono">{xsaid}</span></p>{/if}
