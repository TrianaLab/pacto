// The mockup's entity names mapped to the demo organization's (examples/demo). Against the real build (REAL=1, see env.mjs)
// data-bound jobs open demo-named routes: vqa-routes.mjs derives REAL_ROUTES through real(), and parity-map.yaml's
// `dashboard:` column is the same translation of each `mock:` hash. A job that still holds a literal mockup name is listed
// under `names:` in jobs.yaml; it reads N or real() once its area is ported.
//
// Keys are whole path or query tokens of a mockup hash, longest first, so 'invoices' never rewrites 'invoices-x'.
// Versions travel with their service: shipping-quote-3 4.0.0 is shipping-rates 2.0.0 (a major step in both).
export const N = {
  // services
  'invoices': 'payments-service',
  'payments-reconciler-2': 'orders-service',
  'legacy-billing': 'legacy-billing', // inferred workload; a name lookup, not its k8s: key
  'shipping-quote-3': 'shipping-rates',
  '4.0.0': '2.0.0',
  '3.3.16': '1.1.0',
  // externals
  'stripe': 'stripe',
  'github-2': 'parcel-carrier',
  // repositories
  'github.com/acme/analytics-batch': 'github.com/trianalab/payments-service',
  // owners, people, domains
  'payments-edge': 'payments',
  'sven.T': 'james.wilson', // the demo's one named person: payments' DRI
  'shipping': 'payments',
  // clusters and targets
  'eu-prod': 'eu-prod',
  'us-west': 'staging-west',
  'hub': '5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11',
  'team-billing': 'prod',
  // offerings and golden paths: the mockup's inferred kafka-topic is the demo's inferred s3-bucket (the offering waiting for
  // review); its declared starter offerings bucket and queue and its second card set are the demo's other declared ones
  'postgresql': 'postgresql',
  'dns-record': 'shared-config', // the mockup's offering no service requests (deletable): the demo's shared-config
  'kafka-topic': 's3-bucket',
  'bucket': 'objectstore',
  'queue': 'redis',
  'opensearch': 'security-scanning',
  'go-http-postgres': 'http-service',
  // delivery
  'promote-billing': 'pay-agent-promote-22', // the demo's held promote alice may decide (examples/demo/source_delivery.go agentRegions)
  'raise-payments': 'pay-agent-promote-21',
  'production': 'prod-us',
  // vulnerabilities
  'CVE-2026-48213': 'CVE-2026-48213',
};

const KEYS = Object.keys(N).sort((a, b) => b.length - a.length).map((k) => k.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'));
// a token sits between path, query or range separators: / ? & = : %3A and the '..' of a compare range
const RE = new RegExp(`(?<=^|[/?&=:]|\\.\\.|%3A)(${KEYS.join('|')})(?=$|[/?&=#]|\\.\\.|%3A)`, 'g');

// real('#/services/invoices/contract') is '#/services/payments-service/contract'
export const real = (hash) => hash.replace(RE, (k) => N[k]);
