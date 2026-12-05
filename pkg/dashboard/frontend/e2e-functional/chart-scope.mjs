// Used by crawl.mjs and asym.mjs on mock-controls.json before they compare.
// Settings shows only the rows the operator chart carries (maintainer, D-202): the mockup's rows whose key the chart does
// not carry (log level and format, vulnerability threshold and scan freshness, registry retention, request limits, the
// operator's CPU and memory, dashboard replicas, the OpenCost currency, the CI version, the identity-provider groups and
// owner-policy toggles, Backstage) and the Advanced and Security groups that hold only them are dropped from the checks;
// the chart carries one OIDC issuer (dashboard.auth.oidc.issuerURL), a text field, not the mockup's list of issuers
const NOT_IN_CHART = /^(select:(\* version in CI|Backstage token|Log format|Log level|Scan freshness|Severity threshold)|text:(Dashboard replicas|Keep superseded versions for in days|Operator CPU in millicores|Operator memory in Mi|Requests per minute per \* in per min|OpenCost on .*: currency)|text:Add to OIDC issuers|toggle:(Backstage|Identity provider groups|Owner policy)|button:(Add to oidc issuers|Remove https:\/\/\*|AdvancedResources, replicas and logging|SecurityWhich vulnerabilities count and how fres))/;
export function dropNotInChart(MOCK) {
  for (const rk of Object.keys(MOCK)) if (/^(settings|x-settings-breakglass)@/.test(rk)) for (const k of Object.keys(MOCK[rk])) if (NOT_IN_CHART.test(k)) delete MOCK[rk][k];
  return MOCK;
}
