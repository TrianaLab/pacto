<script lang="ts" module>
  // The SETUP entries for the sources that read through a cloud identity (SRC_SETUP): the reader's namespace and
  // ServiceAccount, the policy or role it needs on each cloud, and the checks that say the setup holds.
  type Setup = { tool: string; ns: string; sa: string; aws: string; gcp: string; az: string; install?: [string, string][]; checks: string[] };
  export const SRC_SETUP: Record<string, Setup> = {
    oci: { tool: 'registry', ns: 'pacto-system', sa: 'pacto', aws: 'pacto-ecr-push', gcp: 'roles/artifactregistry.writer', az: 'AcrPush', checks: ['credentials found', 'push allowed'] },
    tfstate: { tool: 'Terraform state backend', ns: 'pacto-system', sa: 'pacto-tfstate', aws: 'pacto-tfstate-read', gcp: 'roles/storage.objectViewer', az: 'Storage Blob Data Reader', checks: ['credentials found', 'state bucket readable'] },
    cloud: { tool: 'cloud inventory', ns: 'pacto-system', sa: 'pacto-inventory', aws: 'pacto-resource-explorer-read', gcp: 'roles/cloudasset.viewer', az: 'Reader', checks: ['credentials found', 'every region readable'] },
    opencost: { tool: 'OpenCost', ns: 'opencost', sa: 'opencost', aws: 'opencost-cost-report-read', gcp: 'roles/billing.viewer', az: 'Cost Management Reader', install: [['Install OpenCost', 'helm install opencost oci://ghcr.io/opencost/charts/opencost -n opencost --create-namespace']], checks: ['OpenCost answers /allocation', 'Prometheus reachable', 'cloud costs readable'] },
  };
  const PROVS: [string, string][] = [['aws', 'AWS'], ['gcp', 'Google Cloud'], ['azure', 'Azure'], ['generic', 'Generic']];
  // setupSteps(): only the commands for one provider, federated identity unless an admin allowed static keys.
  // account is the cloud account the source reads (its endpoint's provider:account), a placeholder when it names another
  // cloud; point is the plan that points the source block at the identity.
  export function setupSteps(c: Setup, prov: string, stat: boolean, account: string, project: string, point: string, cluster = ''): [string, string][] {
    const tell: [string, string] = ['Point the block at it', point];
    const ins = c.install ?? [];
    if (prov === 'generic') return [...ins, ['Create the Secret', `kubectl -n ${c.ns} create secret generic ${c.sa}-credentials --from-file=credentials=./credentials.json`], tell];
    if (stat) return [...ins, ['Create the Secret with a static key', `kubectl -n ${c.ns} create secret generic ${c.sa}-static --from-literal=key-id="$KEY_ID" --from-literal=secret="$KEY_SECRET"`], tell];
    if (prov === 'aws') return [...ins, ['Create the IAM role', `eksctl create iamserviceaccount --cluster ${cluster || '$EKS_CLUSTER'} --namespace ${c.ns} --name ${c.sa} --attach-policy-arn arn:aws:iam::${account}:policy/${c.aws} --approve`], tell];
    if (prov === 'gcp') return [...ins, ['Bind workload identity', `gcloud iam service-accounts add-iam-policy-binding ${c.sa}@${project}.iam.gserviceaccount.com --role roles/iam.workloadIdentityUser --member "serviceAccount:${project}.svc.id.goog[${c.ns}/${c.sa}]"`], ['Grant the role', `gcloud projects add-iam-policy-binding ${project} --member "serviceAccount:${c.sa}@${project}.iam.gserviceaccount.com" --role ${c.gcp}`], tell];
    return [...ins, ['Create the federated credential', `az identity federated-credential create --name ${c.sa} --identity-name pacto-${c.sa} --resource-group platform --issuer "$AKS_OIDC_ISSUER" --subject system:serviceaccount:${c.ns}:${c.sa}`], ['Grant the role', `az role assignment create --assignee "$IDENTITY_CLIENT_ID" --role "${c.az}" --scope "$SCOPE_ID"`], tell];
  }
</script>

<script lang="ts">
  // setupPanel() on Connect a data source: how the source's reader gets its cloud identity. One provider at
  // a time, each command with its own Copy, an agent prompt with the same steps; federated identity is the default and
  // static keys an option an admin allows, marked as a risk. Whether a check holds is unknown until Pacto reads the source.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { promptOf } from '../../kit/prompts.ts';
  import { copyText } from '../../ui.svelte.ts';
  // cluster: the cluster Pacto runs on, by its real name (R8-16: never a name that exists nowhere), else a placeholder
  // onpick: the provider tab names the cloud the source reads, so the host writes its prefix into the account (R9-07)
  let { kind, ep, point, cluster = '', onpick }: { kind: string; ep: string; point: string; cluster?: string; onpick?: (prov: string) => void } = $props();
  const c = $derived(SRC_SETUP[kind]);
  // R8-16 (RC05): the endpoint's own cloud (aws:<account>) decides the provider, so the commands and the block always name
  // the same cloud; only an endpoint that names none leaves the pick to the reader, remembered
  const epProv = $derived(({ aws: 'aws', gcp: 'gcp', azure: 'azure' } as Record<string, string>)[ep.split(':')[0]] ?? '');
  let picked = $state((() => { try { return localStorage.getItem('pacto-setup-prov') ?? ''; } catch { return ''; } })());
  const prov = $derived(epProv || picked || 'aws');
  let stat = $state((() => { try { return sessionStorage.getItem('pacto-setup-static') === '1'; } catch { return false; } })());
  const acc = $derived(ep.startsWith(prov + ':') ? ep.slice(prov.length + 1) : '');
  const steps = $derived(c ? setupSteps(c, prov, stat && prov !== 'generic', prov === 'aws' && acc ? acc : '$ACCOUNT_ID', prov === 'gcp' && acc ? acc : '$PROJECT_ID', point, cluster) : []);
  // R10-15 (RC05): the page offers one way to finish, Review and publish: the panel lists what to prepare first, never
  // the plan command a second time (the agent prompt keeps it: an agent finishes from a terminal)
  const before = $derived(steps.filter(([, cmd]) => cmd !== point));
  const provName = $derived(PROVS.find((x) => x[0] === prov)?.[1] ?? prov);
  const spec = $derived(promptOf({ kind: 'setup', name: `${c?.tool} on ${provName}`, goal: `Set up ${c?.tool} on ${provName} with ${stat && prov !== 'generic' ? 'a static key' : 'federated identity'}`, ev: steps.map(([t, x]) => `${t}: ${x}`), codes: [], cmd: steps.at(-1)?.[1] ?? '', mcp: 'pacto_block_plan', steps: ['Check what is missing with the live check.', 'Run only the commands for this provider, in order.', 'Stop before granting wider roles than listed; a person approves IAM changes.'] }));
  const pick = (p: string) => { picked = p; onpick?.(p); try { localStorage.setItem('pacto-setup-prov', p); } catch { /* storage off: this page only */ } };
  const setStat = (v: boolean) => { stat = v; try { sessionStorage.setItem('pacto-setup-static', v ? '1' : ''); } catch { /* storage off */ } };
</script>

{#if c}
  <section class="card setup" data-setup={kind} aria-labelledby="su-{kind}"><div class="su-h"><h2 class="h4" id="su-{kind}">Set up · {c.tool}</h2><span class="seg" role="group" aria-label="Provider">{#each PROVS as [id, l] (id)}<button type="button" class="segb" data-su-prov={id} aria-pressed={id === prov} disabled={!!epProv && id !== epProv && (!onpick || id === 'generic')} aria-describedby={epProv ? `su-why-${kind}` : undefined} onclick={() => pick(id)}>{l}</button>{/each}</span></div>
    {#if epProv}<p class="more" id="su-why-{kind}" data-su-why title={onpick ? 'To read another cloud, pick its tab: the account above takes its prefix. Generic is for an account typed with no cloud prefix.' : `To read another cloud, type its account above (${PROVS.filter(([id]) => id !== epProv && id !== 'generic').map(([id]) => `${id}:…`).join(' or ')}).`}>The account <span class="mono">{ep}</span> is a {provName} account, so these are the {provName} steps.</p>{/if}
    {#if prov !== 'generic'}<label class="su-static"><input type="checkbox" data-su-static checked={stat} onchange={(e) => setStat(e.currentTarget.checked)}> Static keys <span class="tag warn"><span aria-hidden="true">▲</span> risk · allowed by admin</span></label>{/if}
    <ol class="su-steps">{#each before as [t, cmd] (t)}<li><span class="t1">{t}</span><div class="su-cmd"><pre class="code">{cmd}</pre><button type="button" class="btn sm" data-su-copy aria-label="Copy: {t}" onclick={() => copyText(cmd, 'Copied the command')}>Copy</button></div></li>{/each}</ol><p class="more" data-su-then>Then Review and publish below connects it.</p>
    <p class="su-check" role="status">{#each c.checks as t, i (t)}{#if i}<span aria-hidden="true">·</span>{/if}<span><span class="g g-unknown" aria-hidden="true">?</span>{t}: waiting</span>{/each}</p><div class="actions"><AgentPrompt {spec} /></div></section>
{/if}
