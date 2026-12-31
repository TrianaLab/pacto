// The raw forms (unified audit RC22): the one list of machine strings no person reads as copy. The render-time humanizer
// (kit/post.ts) runs on every text that holds one of them, humanText (kit/human.ts) words each, the vitest detector
// (raw-text.detector.test.ts) holds humanText over every form's sample, every served fixture string and every component's
// text, and the browser detectors (vqa-detect.js raw-id, injected by paths-lib.mjs) scan every route's visible text for
// them. A new raw form is added here once, with a sample, and every one of those reads it.
// No imports and no types beyond erasable ones: node runs this file as it is (paths-lib.mjs).
export type RawForm = { name: string; re: RegExp; sample: string };
export const RAW_FORMS: RawForm[] = [
  { name: 'query string', re: /(?<![\w/?#=&%.-])[a-z][\w.]*=[^\s&,;]*&[a-z][\w.]*=/, sample: 'The map sets block=check&group=platform&type=check' },
  // a digest whole or cut short (sha256:a4877853cf5a…): a person reads the revision's name; the digest is the one id
  // component's (kit/Identifier.svelte), which the browser detector reads apart (vqa-detect.js raw-id)
  { name: 'digest', re: /\bsha256:[0-9a-f]{6,}/, sample: `Approve sha256:${'b'.repeat(64)} and mfa-service@sha256:2ba7ad2a13ac…` },
  { name: 'k8s principal', re: /\bsystem:serviceaccount:/, sample: 'Run as system:serviceaccount:agents:pay-agent' },
  { name: 'prefixed identity', re: /\b(?:oidc|email|user):[^\s]/, sample: 'Signed by oidc:bob@example.com' },
  { name: 'freeze object name', re: /\b[a-z][\w-]*-(?:freeze|pause)-[0-9a-f]+:\s/, sample: 'payments-freeze-61: frozen by bob@example.com: it fails over' },
  { name: 'UPPER_SNAKE enum', re: /\b[A-Z][A-Z0-9]+(?:_[A-Z0-9]+)+\b/, sample: 'the change is POTENTIAL_BREAKING' },
  { name: 'doubled label', re: /\b([A-Za-z][a-z]{2,}(?: [a-z]+)?) \1\b/, sample: 'Ask to revoke agent access agent access authoring' },
  { name: 'percent-encoding', re: /%[0-9A-Fa-f]{2}/, sample: 'Waiting on gate%3Avuln%2Fprod' },
  { name: 'media type', re: /application\/vnd\./, sample: 'stored as application/vnd.pacto.bundle.v1+tar' },
  { name: 'API path', re: /(?:^|[\s("'])\/api\//, sample: 'Read "/' + 'api/delivery/environments"' }, // built from parts: a sample a person reads, never a backend address
  { name: 'field path', re: /\w\[name=/, sample: 'Pacto changes interfaces[name=http].type to grpc' },
  { name: 'indexed field path', re: /\b(?:interfaces|dependencies|configurations|policies|environments|gates|stages|values)\[\d+\]/, sample: 'not valid at configurations[2].values' },
  // a block's value path (values.sizes, environments[prod].values.storageGi, spec.url): every block check words its
  // refusal by the path for the CLI and MCP ("The field values.sizes rises"); a person reads the field's name. A file
  // (values.yaml) is no path
  { name: 'value path', re: /(?<![\w./:@#-])(?:(?:environments|adapters)\[[^\]\s]+\]\.|adapters\.[a-z0-9-]+\.)?(?:values|adapterValues|spec)\.(?!(?:ya?ml|json|md|txt|tgz)\b)[A-Za-z_][\w-]*/, sample: 'The field values.sizes rises: 0% covers no more than 0% before it' },
  { name: 'contract key', re: /\bowner\.team\b/, sample: 'Set owner.team first' },
  { name: 'CI signer', re: /\brepo:[^\s]+:ref:/, sample: 'Signed by repo:acme/payments:ref:refs/heads/main' },
  { name: 'gate key', re: /\bgates? (?:vuln|person|waves|soak)\b|\b(?:vuln|person|waves|soak) gate\b/, sample: 'Waiting on gate vuln and the soak gate' },
  { name: 'ticket id', re: /\b(?:unified audit|cold test)\b|\bR\d{1,2}-\d{1,3}\b|\bRC\d{1,3}\b/, sample: 'the one resolver (unified audit R14-34) both read' },
  { name: 'blocker code', re: /(?:^|[:.;(]\s*)(?:no|needs|missing|undeclared|unlabelled)-[a-z]+(?:-[a-z]+)*:\s/, sample: 'The failing verdict: no-record-store: the recorder is not writing' },
  { name: 'operation type key', re: /\b[a-z]+\.pacto\.trianalab\.io\/[a-z]/, sample: 'a delivery.pacto.trianalab.io/rollback ended' },
  { name: 'workload key', re: /\b[a-z0-9-]+\/(?:Deployment|StatefulSet|DaemonSet|CronJob|Job|Pod|ReplicaSet)\/[a-z0-9]/, sample: 'Called by receipts and shop/Deployment/legacy-billing' },
  { name: 'schema message', re: /\bexpected (?:length|number|required property|value|string|array|object|boolean|integer)\b/, sample: 'reason: expected length >= 1' },
  { name: 'key placeholder', re: /\.<[a-z][A-Za-z]*>/, sample: 'Adapter fields go under extensions.<adapterKey>' },
  // the R16-14 classes: a field shown by its key instead of its label (a dotted key with a camelCase step, a camelCase key
  // in a sentence), a version tag spelled with what happened to it, a state word said twice, an object named by its
  // namespace/name key, and a gate block named by the name a form made up for it
  { name: 'field key', re: /(?<![\w./:@#&=-])(?:[a-z]+[A-Z][a-zA-Z]*\.[a-z][a-zA-Z]*|[a-z][a-zA-Z]*\.[a-z]+[A-Z][a-zA-Z]*)(?![\w/@&=-]|\.\w)|(?<![\w./:@#&='"-])[a-z]+(?:[A-Z][a-z0-9]+)+(?![\w/@&='"-]|\.\w)/, sample: 'Set acceptVulnerability.reason, then minApprovers' },
  { name: 'tag plus action', re: /\b\d+\.\d+\.\d+-[a-z]+(?:ed|drew)-\d+\b/, sample: 'The Audit log records 1.2.0-accepted-2' },
  { name: 'doubled state word', re: new RegExp(`\\b(?:${['unknown', 'known', 'loading', 'unavailable', 'pending', 'stale', 'held'].map((w) => `[${w[0].toUpperCase()}${w[0]}]${w.slice(1)}[:,]?\\s+${w}`).join('|')})\\b`), sample: 'Unknown: unknown: several environments have no one figure' }, // no flags: the browser copy reads the source alone
  { name: 'namespaced object key', re: /\b(?:Application|Kustomization|HelmRelease|OCIRepository|GitRepository)\s+[a-z0-9][a-z0-9-]*\/[a-z0-9][a-z0-9.-]*/, sample: 'Argo CD (Application prod/payments, tracking annotation)' },
  { name: 'made-up gate name', re: /\b(?:approval|readiness|impact|window|progressive|runtime|policy|external)-into-[a-z0-9]/, sample: 'Gate window-into-prod on main' },
  { name: 'draft tag', re: /\b(?:draft-\d+-[a-z]+-\d+|\d+\.\d+\.\d+-(?:asked|saved|accepted|requested)-\d+)\b/, sample: 'Contracts: draft-1-saved-4 and 0.1.0-asked-3' },
  { name: 'CLI command', re: /(?<![\w/.-])pacto (?:block|cluster|ci|delivery|fleet|publish|init|validate|login) [a-z]/, sample: 'not valid: pacto fleet get http-route, then plan again' },
];
// rawFormIn: the first raw form s holds, or null; the post-processor's trigger and every detector's test
export const rawFormIn = (s: string): RawForm | null => RAW_FORMS.find((f) => f.re.test(s)) ?? null;
