// Used by crawl.mjs and asym.mjs on controls-baseline.json before they compare.
// Settings shows only the rows the operator chart carries (maintainer, D-202): the baseline's rows whose key the chart does
// not carry (log level and format, vulnerability threshold and scan freshness, registry retention, request limits, the
// operator's CPU and memory, dashboard replicas, the OpenCost currency, the CI version, the identity-provider groups and
// owner-policy toggles, Backstage) and the Advanced and Security groups that hold only them are dropped from the checks
const NOT_IN_CHART = /^(select:(\* version in CI|Backstage token|Log format|Log level|Scan freshness|Severity threshold)|text:(Dashboard replicas|Keep superseded versions for in days|Operator CPU in millicores|Operator memory in Mi|Requests per minute per \* in per min|OpenCost on .*: currency)|toggle:(Backstage|Identity provider groups|Owner policy)|button:(AdvancedResources, replicas and logging|SecurityWhich vulnerabilities count and how fres))/;
// The rows the chart carries in another shape are checked in the chart's: one OIDC issuer (dashboard.auth.oidc.issuerURL),
// a text field where the baseline edits a list of chips, and the trusted root (declare.trustedRoot), a trusted_root.json the
// chart takes as text where the baseline picks from a select. The drift line's Fix names the value of the drifted key, the
// baseline's a log format the chart does not carry ("json"): only the Fix of a key the chart carries is checked.
const AS_CHART = [[/^text:Add to OIDC issuers$/, 'text:OIDC issuer'], [/^select:Trusted root$/, 'text:Trusted root'], [/^button:(Add to oidc issuers|Remove https:\/\/\*)$/, null], [/^button:(Agent prompt: )?Fix: \* json\b/, null]];
export function dropNotInChart(MOCK) {
  for (const rk of Object.keys(MOCK)) if (/^(settings|x-settings-breakglass)@/.test(rk)) for (const k of Object.keys(MOCK[rk])) {
    if (NOT_IN_CHART.test(k)) { delete MOCK[rk][k]; continue; }
    const as = AS_CHART.find(([re]) => re.test(k));
    if (!as) continue;
    if (as[1]) MOCK[rk][as[1]] = { ...MOCK[rk][k], kind: as[1].split(':')[0] };
    delete MOCK[rk][k];
  }
  return MOCK;
}
