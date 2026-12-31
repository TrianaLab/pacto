// Smoke test: load the built app.wasm in Node and exercise the in-wasm API the
// same way boot.js does in the browser. Verifies the engine end-to-end without
// a browser. Run after `make build` (or via `make smoke`).
import { readFile } from "node:fs/promises";

// Node provides globalThis.crypto (used by the Go runtime) already.
const wasmExec = await readFile("dist/wasm_exec.js", "utf8");
new Function(wasmExec)(); // defines globalThis.Go

const go = new globalThis.Go();
const { instance } = await WebAssembly.instantiate(await readFile("dist/app.wasm"), go.importObject);

let ready;
const readyP = new Promise((r) => (ready = r));
globalThis.__pactoOnReady = () => ready();
go.run(instance); // parks on select{}; do not await
await readyP;

const call = (method, path, body = null) => globalThis.__pactoServe(method, path, body);
const json = (res) => JSON.parse(res.body);

// Compare dotted numeric versions so "1.9.0" sorts before "1.10.0", and return 0
// on equality so ties are consistent. Fixture versions are plain semver-shaped
// strings, so a non-numeric component just counts as 0 instead of throwing.
const byVersion = (a, b) => {
  const x = String(a.version ?? "").split(".");
  const y = String(b.version ?? "").split(".");
  for (let i = 0; i < Math.max(x.length, y.length); i++) {
    const d = (parseInt(x[i], 10) || 0) - (parseInt(y[i], 10) || 0);
    if (d !== 0) return d;
  }
  return 0;
};

let failures = 0;
const check = (name, cond, detail) => {
  console.log(`${cond ? "PASS" : "FAIL"}  ${name}${detail ? "  — " + detail : ""}`);
  if (!cond) failures++;
};

check("GET /health 200", call("GET", "/health").status === 200);

// Source health is served off the fleet snapshot, so assert the CONTRACT the UI
// reads rather than the exact source list a detector happens to produce. An empty
// list is a FAILURE, not a pass: the nav renders one pill per source, and every
// pill prints "type: reason", so a blank reason is a dangling colon on screen.
const srcs = json(call("GET", "/api/sources"));
const srcList = Array.isArray(srcs.sources) ? srcs.sources : [];
check("GET /api/sources keeps its shape",
  srcList.length >= 1 && typeof srcs.discovering === "boolean"
    && srcList.every((s) => typeof s.type === "string" && s.type !== ""
      && typeof s.enabled === "boolean"
      && typeof s.reason === "string" && s.reason !== ""),
  `${srcList.length} sources`);

// ── Operational graph (fleet) + impact + capabilities ──
// The demo wires SetFleetProvider/SetImpactProvider/SetObservedAvailable, so
// every new endpoint the redesigned dashboard calls must answer for real.
const caps = json(call("GET", "/api/capabilities"));
check("capabilities: fleet+impact+observed enabled", caps.fleet === true && caps.impact === true && caps.observed === true, JSON.stringify(caps));
const inst = caps.installation || {};
check("capabilities: installation names the default profile and every part its source",
  JSON.stringify((inst.profile || {}).value) === JSON.stringify(["govern"])
    && ["profile", "registry", "delivery", "provisioning", "clusters", "mcp"].every((p) => typeof (inst[p] || {}).source === "string" && inst[p].source !== ""),
  JSON.stringify(inst));

const snap = json(call("GET", "/api/fleet/snapshot"));
const svcCount = Object.keys(snap.services || {}).length;
check("fleet snapshot has all demo services", svcCount >= 7, `${svcCount} services`);
check("fleet snapshot has a snapshotId", typeof snap.snapshotId === "string" && snap.snapshotId.length > 0);
check("fleet snapshot has operational targets", Object.keys(snap.targets || {}).length >= 7);
// The demo organization catalog joins two consumers' "model" on one external system.
const sharedExternals = Object.values(snap.externals || {}).filter((e) => (e.consumers || []).length >= 2);
check("an external system joins two consumers", sharedExternals.length >= 1, sharedExternals.map((e) => e.key).join(","));
// A deliberately-unavailable secondary source makes the snapshot partial.
check("fleet snapshot is partial (an unavailable source is surfaced)",
  snap.completeness !== "complete" && (snap.sources || []).some((s) => s.status === "unavailable"),
  `completeness=${snap.completeness}`);

// The Backstage route refuses with 503 while a source is unavailable, so
// Backstage keeps the entities it has instead of orphaning that source's. The
// demo fleet deliberately holds the unreachable edge-cluster, so this is the
// honest answer the shipped artifact gives; the 200 path is pinned on the host
// (TestDemoServesBackstageEntities) over a fleet whose sources are all whole.
const backstage = call("GET", "/api/backstage/entities");
check("GET /api/backstage/entities refuses while edge-cluster is unavailable",
  backstage.status === 503 && backstage.contentType.startsWith("text/plain")
    && backstage.body.includes("source edge-cluster is unavailable") && !backstage.body.includes("apiVersion:"),
  `${backstage.status} ${backstage.contentType}`);

const search = json(call("GET", "/api/fleet/services?text=payments"));
check("fleet search finds payments-service", (search.services || []).some((s) => s.name === "payments-service"));
const hit = (search.services || []).find((s) => s.name === "payments-service");
check("fleet search hit carries a domain-qualified key", hit && typeof hit.key === "string" && hit.key.length > 0, hit && hit.key);

const detail = json(call("GET", "/api/fleet/service?key=payments-service"));
check("fleet service detail has revisions + targets", detail.service && (detail.revisions || []).length >= 1 && (detail.targets || []).length >= 1);

const related = json(call("GET", "/api/fleet/related?kind=service&key=payments-service"));
check("fleet related answers payments-service with its owner, consumers and completeness",
  related.owner && related.lists && related.lists.consumers && related.meta && related.meta.completeness,
  JSON.stringify(related).slice(0, 200));

const fgraph = json(call("GET", "/api/fleet/services/payments-service/graph?direction=dependents&transitive=true"));
check("fleet graph traverses from payments-service", fgraph.root === "payments-service");

const fstatus = json(call("GET", "/api/fleet/status"));
check("fleet status surfaces the non-compliant orders target",
  (fstatus.items || []).some((i) => i.name.includes("orders-service") || i.code === "NON_COMPLIANT"));

// notification-worker calls api.twilio.com and no contract declares it: the
// catalog classifies the callee, so the twilio external exists from traces alone.
const twilio = json(call("GET", "/api/fleet/entities/external?key=twilio"));
const twilioSources = (twilio.external && twilio.external.external && twilio.external.external.sources) || [];
check("the observed-only twilio external answers with an observed source and no other",
  twilioSources.length > 0 && twilioSources.every((s) => s.kind === "observed"), JSON.stringify(twilioSources).slice(0, 200));

// A pick a target detail key from the snapshot and fetch it.
const someTargetKey = Object.keys(snap.targets || {})[0];
const tdetail = json(call("GET", `/api/fleet/target?key=${encodeURIComponent(someTargetKey)}`));
check("fleet target detail resolves by key", tdetail.target && tdetail.target.key === someTargetKey, someTargetKey);

// The recorded kernel finding the target page renders as "seen by: Kubernetes + kernel"
// (collectorLabel in the frontend maps the collector k8s-observer+ebpf to that label).
// Several targets carry an INTERFACE_ABSENT finding; the kernel-recorded one is among them, wherever the map puts it.
const absentKeys = Object.keys(snap.targets || {}).filter((k) => JSON.stringify(snap.targets[k]).includes("INTERFACE_ABSENT"));
const kernelKey = absentKeys.find((k) => JSON.stringify(json(call("GET", `/api/fleet/target?key=${encodeURIComponent(k)}`))).includes('"k8s-observer+ebpf"'));
check("a recorded INTERFACE_ABSENT finding cites collector k8s-observer+ebpf", !!kernelKey, absentKeys.join(", "));

// Impact: payments-service's oldest revision against its newest, resolved
// entirely from embedded bundles, no OCI. Uses the same published snapshot the
// graph serves. The pair is named from what was actually diffed -- the label
// used to read "1.0.0 → 2.0.0" while the code took the newest revision, so it
// had been reporting a comparison it never ran.
const payRevs = (detail.revisions || []).slice().sort(byVersion);
// Guarded so a detail response without revisions fails as this check rather than
// as a TypeError that takes the rest of the run down with it.
check("payments-service detail carries revisions to compare", payRevs.length >= 2, `${payRevs.length}`);
const oldRev = payRevs[0] || {};
const newRev = payRevs[payRevs.length - 1] || {};
const impRes = call("GET", `/api/fleet/impact?old=${encodeURIComponent(oldRev.resolvedRef)}&new=${encodeURIComponent(newRev.resolvedRef)}&includeObserved=false`);
check("impact 200", impRes.status === 200, `status ${impRes.status}`);
const imp = json(impRes);
check("impact result binds the published snapshot (section 2.2)", imp.snapshotId === snap.snapshotId, `${imp.snapshotId} vs ${snap.snapshotId}`);
check(`impact ${oldRev.version}→${newRev.version} is BREAKING`, imp.classification === "BREAKING", imp.classification);
check("impact has affected consumers (direct + transitive)", (imp.consumers || []).length >= 1);

// Observed: include-observed surfaces the audit-log shadow consumer that declares
// no dependency on payments-service.
const impObs = json(call("GET", `/api/fleet/impact?old=${encodeURIComponent(oldRev.resolvedRef)}&new=${encodeURIComponent(newRev.resolvedRef)}&includeObserved=true`));
check("include-observed surfaces the audit-log shadow consumer",
  (impObs.consumers || []).some((c) => c.service === "audit-log"),
  (impObs.consumers || []).map((c) => c.service).join(","));

// What if redis becomes unavailable: the engine answers an event from the same POST the
// Change analysis page sends. redis has required and optional dependents, so both the
// breaks and the may-degrade effect must appear, and an event gate never blocks.
const evRes = call("POST", "/api/fleet/impact", JSON.stringify({ serviceKey: "redis", event: "unavailable", limit: 50 }));
check("event impact 200", evRes.status === 200, `status ${evRes.status}`);
const ev = evRes.status === 200 ? json(evRes) : {};
const effects = new Set(((ev.consumers || {}).items || []).map((c) => c.effect));
check("redis unavailable has a breaks and a may-degrade consumer", effects.has("breaks") && effects.has("may-degrade"), [...effects].join(","));
check("redis unavailable never gates blocked", ev.gate !== "blocked", ev.gate);

// Readiness showcase, read off the newest revision in the fleet service detail --
// the same revision the service page lands on. payments-service 2.1.1 declares a
// readiness block that fails its gate (a stale ai-evals check drops the score to
// 70 < 80); orders-service 1.2.0 declares an all-current block that passes. The
// revision embeds readiness.Result, whose keys are camelCase since v4.
check("payments newest revision exposes readiness", newRev.readiness != null, newRev.version);
check("payments readiness Score 70", newRev.readiness && newRev.readiness.score === 70, newRev.readiness && `score ${newRev.readiness.score}`);
check("payments readiness gate FAIL", newRev.readiness && newRev.readiness.passing === false);

const ordRevs = (json(call("GET", "/api/fleet/service?key=orders-service")).revisions || [])
  .slice().sort(byVersion);
const ordRev = ordRevs[ordRevs.length - 1] || {};
check("orders newest revision readiness passes", ordRev.readiness && ordRev.readiness.passing === true,
  ordRev.readiness && `score ${ordRev.readiness.score}`);

// ── Product API: the demo must be RICH through the paths the product UI uses ──
// The product UI never reads the raw snapshot above; it reads these endpoints. A
// demo that is rich in the snapshot and thin here shows an empty product, so the
// richness is asserted where the user actually sees it.
const ov = json(call("GET", "/api/fleet/overview"));
// A field the overview no longer serves fails loudly here, never as an undefined compared as a figure.
const ovs = new Proxy(ov.summary || {}, { get: (o, k) => { if (typeof k === "string" && !(k in o)) throw new Error(`the overview summary serves no ${k}`); return o[k]; } });
// The overview carries no service count of its own: services are the fact services.declared (pkg/facts).
const declared = () => (json(call("GET", "/api/facts?keys=services.declared")).facts || [])[0]?.total;
check("product overview reports the full estate", declared() >= 7 && ovs.targets >= 8, `${declared()} services / ${ovs.targets} targets`);
// Every posture bar needs more than one non-zero bucket or it renders as one block.
check("compliance is a real distribution", ovs.compliantTargets > 0 && ovs.nonCompliantTargets > 0 && ovs.unknownTargets > 0,
  `${ovs.compliantTargets}/${ovs.nonCompliantTargets}/${ovs.unknownTargets}`);
check("revision-match certainty is a real distribution", ovs.exactTargetLinks > 0 && ovs.inferredTargetLinks > 0 && ovs.unresolvedTargetLinks > 0,
  `exact=${ovs.exactTargetLinks} inferred=${ovs.inferredTargetLinks} unresolved=${ovs.unresolvedTargetLinks}`);
check("evidence freshness partitions the population (fresh / stale / never observed)",
  ovs.evidence && ovs.evidence.withEvidence + ovs.evidence.withoutEvidence === ovs.targets
    && ovs.evidence.stale > 0 && ovs.evidence.withoutEvidence > 0,
  ovs.evidence && `${ovs.evidence.withEvidence}+${ovs.evidence.withoutEvidence} of ${ovs.targets}, ${ovs.evidence.stale} stale`);
const oh = ovs.operationalHealth || {};
check("operational health shows failing apart from unknown", oh.unavailable > 0 && oh.unknown > 0,
  `failing=${oh.unavailable} unknown=${oh.unknown}`);
check("operational health partitions the targets",
  oh.available + oh.degraded + oh.unavailable + oh.unknown + oh.notObserved === ovs.targets, JSON.stringify(oh));
const k = ovs.knowledge || { gaps: {} };
check("knowledge gaps are a partition", k.described + k.withGaps + k.unknown === k.services && k.gaps.noSummary > 0,
  `${k.described}+${k.withGaps}+${k.unknown} of ${k.services}, noSummary=${k.gaps.noSummary}`);
// Every page of the attention list, so the lead tile is checked against the
// whole list it opens rather than its first page.
const allAttention = [];
for (let off = 0; off != null;) {
  const p = json(call("GET", `/api/fleet/attention?limit=200&offset=${off}`));
  allAttention.push(...(p.items || []));
  off = p.nextOffset;
}
const attnServices = new Set(allAttention.map((i) => i.service).filter(Boolean));
check("the lead tile counts the services in its list", attnServices.size === ovs.servicesNeedingAttention,
  `${attnServices.size} distinct services in ${allAttention.length} items, tile ${ovs.servicesNeedingAttention}`);
check("source health shows available, partial and unavailable",
  ovs.degradedSources > 0 && ovs.unavailableSources > 0, `degraded=${ovs.degradedSources} unavailable=${ovs.unavailableSources}`);

const entity = (kind, key) => json(call("GET", `/api/fleet/entities/${kind}?key=${encodeURIComponent(key)}`));
const svcKey = hit.key;
const psvc = entity("service", svcKey).service || {};
check("service detail runs in more than one scope", (psvc.deployments || {}).total >= 2, `${(psvc.deployments || {}).total} targets`);
check("service summary carries every posture dimension",
  psvc.summary && psvc.summary.compliance && psvc.summary.links && psvc.summary.evidence);

// The target page is the runtime inspector: labels and observed runtime are the
// two things only a collector can supply, and the page is empty without them.
// The demo is a hub with members, so a target key may start with its cluster.
const prodTarget = (psvc.deployments.items || []).find((t) => /(^|\/)prod\//.test(t.key));
const ptgt = entity("target", prodTarget.key).target || {};
check("target detail carries observed runtime", (ptgt.observedRuntime || {}).total >= 2, `${(ptgt.observedRuntime || {}).total} values`);
check("target detail carries labels", (ptgt.labels || {}).total >= 2, `${(ptgt.labels || {}).total} labels`);
check("target is corroborated by two collectors", (ptgt.sources || {}).total >= 2, ((ptgt.sources || {}).items || []).join(","));
check("target identity is an EXACT digest match", ptgt.identity && ptgt.identity.identityClass === "exact", ptgt.identity && ptgt.identity.identityClass);

// The owner of a service that is actually running: an owner with nothing deployed
// legitimately has an empty posture, and asserting against one would prove nothing.
const own = entity("owner", psvc.ownership.ref.key).owner || {};
check("owner detail carries a complete-population summary",
  own.summary && own.summary.services >= 1 && own.summary.targets >= 1,
  own.summary && `${own.summary.services} services / ${own.summary.targets} targets`);

// ── Behavior (pactoVersion 2.2) and environments (2.3) ──
// inventory-service is the provider the behavior features hang off: its
// consumers cover every guarantee status, its 2.1.0 retires one interface past
// its sunset and one before it, and 3.0.0 stops promising a guarantee
// fulfillment-service requires while fulfillment-service runs in prod.
const invRevs = (json(call("GET", "/api/fleet/service?key=inventory-service")).revisions || []);
const invRev = (v) => invRevs.find((r) => r.version === v) || {};
const invRels = ((entity("service", "inventory-service").service || {}).relationships || {}).items || [];
const gStatus = new Set(invRels.map((e) => e.guaranteeStatus).filter(Boolean));
check("inventory consumers are met, refused and not verified", ["met", "unmet", "unknown"].every((s) => gStatus.has(s)), [...gStatus].join(","));
const sunsets = new Set(invRels.flatMap((e) => (e.deprecatedInterfaces || []).map((d) => d.sunset)));
check("its consumers see one interface past sunset and one before it", sunsets.has("2026-01-01") && sunsets.has("2031-06-01"), [...sunsets].join(","));
const inv3 = (entity("revision", invRev("3.0.0").key).revision || {}).interfaces || {};
check("inventory 3.0.0 declares a compatibilityEpoch", (inv3.items || []).some((i) => i.compatibilityEpoch >= 1));
const invImp = json(call("GET", `/api/fleet/impact?old=${encodeURIComponent(invRev("2.1.0").resolvedRef)}&new=${encodeURIComponent(invRev("3.0.0").resolvedRef)}&includeObserved=false`));
check("inventory 2.1.0→3.0.0 refuses fulfillment-service and is blocked",
  invImp.gate === "blocked" && (invImp.consumers || []).some((c) => c.service === "fulfillment-service" && (c.unmet || []).length > 0), invImp.gate);
const sfRev = (json(call("GET", "/api/fleet/service?key=storefront-web")).revisions || []).find((r) => r.version === "1.2.0") || {};
const sfEnvs = ((entity("revision", sfRev.key).revision || {}).environments || {}).items || [];
check("storefront-web 1.2.0 environments pass, fail at a line and stay unverified",
  sfEnvs.map((e) => e.status).join(",") === "pass,fail,unverified" && sfEnvs[1].findings.items[0].line > 0,
  sfEnvs.map((e) => `${e.name}=${e.status}`).join(","));

const attn = json(call("GET", "/api/fleet/attention"));
const sevs = new Set((attn.items || []).map((i) => i.severity));
check("attention spans more than one severity", sevs.size >= 2, [...sevs].join(","));


// ── Delivery: the payments story, simulated (source_delivery.go) ──
// The real dashboard handlers over the tab's simulated delivery: the session is
// signed in, a breaking change is held for the two teams whose ranges it breaks,
// the consumer that moves first shrinks the question to one team and only a
// person on that team may decide.
check("capabilities: delivery enabled", json(call("GET", "/api/capabilities")).delivery === true);
const sess = json(call("GET", "/api/session"));
check("session: signed in as pay-agent", sess.signedIn === true && sess.user === "system:serviceaccount:agents:pay-agent", JSON.stringify(sess));
const rows = json(call("GET", "/api/delivery/environments")).environments || [];
const cand = (svc) => (rows.find((r) => r.environment === "prod" && r.service === svc) || {}).candidate;
const noPrincipal = call("POST", "/api/delivery/operations", JSON.stringify({ namespace: "prod", stage: "payments", to: cand("payments") }));
check("pay-agent must name the person it acts for", noPrincipal.status === 403 && json(noPrincipal).code === "NoPrincipal", noPrincipal.status);
const held = json(call("POST", "/api/delivery/operations", JSON.stringify({ namespace: "prod", stage: "payments", to: cand("payments"), onBehalfOf: "dana@example.com" })));
check("payments 3.0.0 is held for checkout and orders",
  held.operation?.status?.phase === "Held" && /Asked of: checkout, orders/.test(held.operation.status.question), held.operation?.status?.question);
check("pay-agent's change records how it was classified", held.operation?.status?.actorClassifiedBy === "service-account", held.operation?.status?.actorClassifiedBy);
call("POST", "/api/delivery/operations", JSON.stringify({ namespace: "prod", stage: "checkout", to: cand("checkout"), onBehalfOf: "dana@example.com" }));
const opPath = `/api/delivery/operations/prod/${held.operation?.metadata?.name}`;
let question = "";
for (let i = 0; i < 40 && !/Asked of: orders$/.test(question); i++) {
  await new Promise((r) => setTimeout(r, 250)); // the simulated promoter moves every 1.5 s
  question = json(call("GET", opPath)).operation?.status?.question || "";
}
check("after checkout moves first, only orders is asked", /Asked of: orders$/.test(question), question);
check("pay-agent may not decide", call("POST", `${opPath}/decision`, JSON.stringify({ decision: "approve" })).status === 403);
globalThis.__pactoPersona("carol", false);
check("carol approves with the sign-in she has", call("POST", `${opPath}/decision`, JSON.stringify({ decision: "approve" })).status === 201);
// Her approval keeps how she was classified and what let her decide, checked
// with her own credentials, so the record it becomes carries them.
const carolsApproval = (json(call("GET", opPath)).operation?.status?.approvals || []).find((a) => a.decision === "approve") || {};
check("carol's approval records her classification and access",
  carolsApproval.classifiedBy === "user" && /^update /.test(carolsApproval.access || "")
    && carolsApproval.accessSource === "self-subject-access-review" && !!carolsApproval.accessAt, JSON.stringify(carolsApproval));
// both lists page (25 rows by default, at most 200): read the widest page
const hist = json(call("GET", "/api/delivery/history?limit=200")).histories || [];
check("history has a verified stream and one with problems",
  hist.some((h) => h.verified && h.completeness === "complete")
    // Without a Stage the summary counts problems instead of listing them.
    && hist.some((h) => (h.problemCount || 0) > 0 && (h.unreadableCount || 0) > 0));
check("the refused 2.4.3 is listed", (json(call("GET", "/api/delivery/refusals")).refusals || []).some((r) => r.version === "2.4.3" && r.requiredBump === "major"));
const ladder = json(call("GET", "/api/delivery/autonomy?limit=200")).stages || [];
const level = (ns, st) => ladder.find((s) => s.namespace === ns && s.stage === st) || {};
check("fraud observes, and Pacto noted it would have shipped 1.0.0",
  level("test", "fraud").level === "observe" && level("test", "fraud").lastShadow?.predicted === "Proceeds" && level("test", "fraud").proposal?.level === "advise");
check("payments in prod stepped down after B2's failure", level("prod", "payments").level === "auto-nonbreaking");
const env241 = json(call("GET", "/api/delivery/operations/prod/payments-promote-6")).operation?.status || {};
const envVerdict = (env241.verdicts || []).find((v) => v.gate === "pacto.environment");
check("prod held payments 2.4.1 for team payments: it declares no prod environment",
  env241.outcome === "Rejected" && /declares no environment prod/.test(envVerdict?.message || ""), envVerdict?.message);
const evals = (json(call("GET", "/api/delivery/operations/test/pay-agent-promote-17")).operation?.status?.verdicts || []).find((v) => v.gate === "evals");
check("pay-agent 1.1.0 failed evals its runner signed", evals?.result === "Fail" && evals.citation?.runner === "story-evals" && !!evals.citation?.runnerBundle, JSON.stringify(evals?.citation?.runner));
// A sequential owner handover is a change, never a dispute: payments-service 2.1.0
// moved from team/payments to payments-team and 2.1.3 to payments. No service has
// two owners (R13-08): every revision of orders-service that runs names commerce-team.
const payChanges = json(call("GET", "/api/fleet/entities/service?key=payments-service")).service?.changes?.items || [];
const ownerConflicts = (snap.limitations || []).filter((l) => l.code === "OWNER_CONFLICT").map((l) => l.message);
const ownerChangeAt = (v) => payChanges.some((e) => e.kind === "owner" && e.change === "changed" && e.revision?.version === v);
check("payments-service 2.1.0 and 2.1.3 are owner changes and no service has two owners",
  ownerChangeAt("2.1.0") && ownerChangeAt("2.1.3") && ownerConflicts.length === 0, ownerConflicts.join("; "));
// A change's time comes only from delivery records, read when asked (reached):
// the story payments service reached its Stages by signed records. test/payments
// records a gap (seq 6), so its earliest move read may not be its first: the
// answer is partial and names that Stage, never "read".
const storyPayments = "/api/fleet/entities/service?key=registry.pacto.demo%252Fstory%2Fpayments";
const reached = json(call("GET", storyPayments + "&reached=true")).service?.changes || {};
const unread = json(call("GET", storyPayments)).service?.changes || {};
check("story payments changes carry reached times from records, partial over the test/payments gap",
  reached.times === "partial" && (reached.timesUnreadable || []).some((u) => /^test\/payments: earlier moves may be missing/.test(u))
    && (reached.items || []).some((e) => (e.reached || []).some((r) => !!r.record)),
  `times=${reached.times} unreadable=${JSON.stringify(reached.timesUnreadable)}`);
check("without reached no delivery is read and the changes are the same",
  unread.times === "not-read" && unread.total === reached.total && !(unread.items || []).some((e) => e.reached), `times=${unread.times} total=${unread.total}/${reached.total}`);
// What each Stage ran at a past time comes only from signed records (at): the
// Stage that moved after T still ran its older revision at T, and a Stage with
// no record before T is unknown.
const storyQ = "service=payments&domain=registry.pacto.demo%2Fstory";
const storyMoves = (json(call("GET", `/api/delivery/history?${storyQ}`)).histories || []).map((s) => {
  const one = json(call("GET", `/api/delivery/history?namespace=${s.namespace}&stage=${s.stage.name}`)).histories[0];
  const moves = one.entries.filter((e) => e.pointer?.after && e.outcome === "Succeeded" && e.record && (e.applied || e.finished))
    .map((e) => ({ at: Date.parse(e.applied || e.finished), to: e.pointer.after })).sort((a, b) => a.at - b.at);
  return { key: `${s.namespace}/${s.stage.name}`, verified: !!one.verified, complete: one.completeness === "complete", moves };
});
const moved = storyMoves.find((s) => s.moves.length >= 2);
const atT = moved && new Date((moved.moves[0].at + moved.moves[1].at) / 2).toISOString().replace(/\.\d+Z$/, "Z");
const atAnswer = moved ? json(call("GET", `/api/delivery/history?${storyQ}&at=${atT}`)).at || {} : {};
const atOf = (key) => (atAnswer.stages || []).find((s) => `${s.namespace}/${s.stage}` === key) || {};
const movedAt = moved ? atOf(moved.key) : {};
check("at T the Stage that moved after T still ran its older revision",
  !!moved && movedAt.digest === moved.moves[0].to && movedAt.state === (moved.verified && moved.complete ? "known" : "partial")
    && (moved.verified || /signature not checked/.test(movedAt.reason || "")), `${moved?.key} at ${atT}: ${movedAt.state} ${movedAt.reason || ""}`);
// Before every Stage's first record no Stage has one, whatever order the story's
// Stages first moved in (they may all start at the story's first publish).
const firstMove = Math.min(...storyMoves.flatMap((s) => s.moves.map((m) => m.at)));
const beforeT = Number.isFinite(firstMove) ? new Date(firstMove - 60000).toISOString().replace(/\.\d+Z$/, "Z") : "";
const before = beforeT ? json(call("GET", `/api/delivery/history?${storyQ}&at=${beforeT}`)).at || {} : {};
const beforeOf = (key) => (before.stages || []).find((s) => `${s.namespace}/${s.stage}` === key) || {};
check("at T a Stage with no record before T is unknown",
  storyMoves.length > 0 && storyMoves.every((s) => beforeOf(s.key).state === "unknown" && !beforeOf(s.key).digest),
  `${beforeT}: ` + storyMoves.map((s) => `${s.key}=${beforeOf(s.key).state}`).join(","));
check("an at answer with an unknown Stage is partial", before.completeness === "partial", before.completeness);

// ── Metrics (#493): the story's run records, generated in the tab, no registry ──
check("capabilities: stats enabled", caps.stats === true, JSON.stringify(caps.stats));
const statsRes = call("GET", "/api/stats");
const st = statsRes.status === 200 ? json(statsRes) : {};
check("GET /api/stats 200 with records, unsigned statistics and completeness",
  statsRes.status === 200 && st.recordsRead > 0 && st.provenance === "unsigned statistics" && typeof st.completeness === "string" && st.completeness !== "",
  `status=${statsRes.status} recordsRead=${st.recordsRead} provenance=${st.provenance} completeness=${st.completeness}`);
// The trend's newest coverage point is the page's "now" value and the fact
// services.declared: all three come from the demo's one fleet query.
const ovServices = declared();
check("the newest coverage point counts the declared services (services.declared)",
  typeof ovServices === "number" && st.coverage?.services === ovServices && st.coverageNow?.services === ovServices,
  `coverage=${st.coverage?.services} coverageNow=${st.coverageNow?.services} services.declared=${ovServices}`);

// ── Environments built from offerings (#633): no new bundle ──
const pr482 = entity("environment", "pr-482").environment || {};
check("pr-482 is an environment entity declared on environment-vcluster, Ready and joined",
  pr482.offering?.key === "environment-vcluster" && pr482.provisioning?.phase === "Ready" && pr482.join === "joined" && pr482.running === 2,
  `offering=${pr482.offering?.key} phase=${pr482.provisioning?.phase} join=${pr482.join} running=${pr482.running}`);
const cloudTargets = ((entity("offering", "environment-cloud").offering || {}).targets || {}).items || [];
const targetOf = (n) => cloudTargets.find((t) => t.name === n) || {};
check("environment-cloud's prod-eu target is unavailable with ProviderConfigMissing and dev-eu available",
  targetOf("prod-eu").state === "unavailable" && targetOf("prod-eu").code === "ProviderConfigMissing" && targetOf("dev-eu").state === "available",
  cloudTargets.map((t) => `${t.name}=${t.state}`).join(","));
const delRes = call("GET", "/api/delivery/operations/pacto-system/pr-301-provision-7f3c1");
const del = delRes.status === 200 ? (json(delRes).operation || {}) : {};
check("the delete of pr-301 waits for a person with EnvironmentDeleteNeedsPerson",
  del.status?.phase === "Held" && (del.status?.verdicts || []).some((v) => v.citation?.code === "EnvironmentDeleteNeedsPerson"),
  `status=${delRes.status} phase=${del.status?.phase}`);

// The engine survives every read the API offers (the maintainer saw "Go program has already exited" in the tab): each
// GET operation is called bare and with the dashboard's usual parameters; a panic answers 500 and is reported on the
// console, so none may be reported, and the engine still answers afterwards.
{
  const spec = JSON.parse(await readFile("../../pkg/dashboard/frontend/src/lib/generated/openapi.json", "utf8"));
  const panics = [];
  const err0 = console.error;
  console.error = (...a) => { const m = a.join(" "); if (/panicked/.test(m)) panics.push(m.split("\n")[0]); else err0(...a); };
  let exited = "";
  const fill = (p) => p.replace("{name}", "payments-service").replace("{version}", "2.1.0").replace("{kind}", "service").replace("{id}", "alice@example.com").replace("{namespace}", "pacto-system").replace("{name}", "x");
  const extra = ["?kind=service&key=payments-service", "?scope=teams&teams=team:payments", "?text=pay&limit=5", "?groupBy=team", "?service=payments-service"];
  for (const [path, ops] of Object.entries(spec.paths)) {
    if (!ops.get) continue;
    for (const q of ["", ...extra]) {
      try { call("GET", fill(path) + q); } catch (e) { exited ||= String(e); }
    }
  }
  console.error = err0;
  check("no API read panics the engine", panics.length === 0, panics.slice(0, 5).join(" | "));
  let health = 0;
  try { health = call("GET", "/health").status; } catch (e) { exited ||= String(e); }
  check("the engine still answers after every read", !exited && health === 200, exited || `health=${health}`);
}

// ── The agent's world (source_story.go): every boot runs all
// three of the agent's requests, so every link into the dashboard shows them ──
// The story's own events: the seeded history of the same services reads alongside them.
const STORY_ACTOR = "agent:refunds-agent on behalf of alice@example.com";
const storyEv = (json(call("GET", "/api/audit?object=payments-api,refunds-worker&limit=50")).events || []).slice().reverse().filter((e) => e.actor === STORY_ACTOR);
check("every boot runs the agent's three requests",
  JSON.stringify(storyEv.map((e) => `${e.object} ${e.action}`)) === JSON.stringify(["payments-api proposed", "payments-api refused", "payments-api published", "payments-api signed",
    "refunds-worker published", "refunds-worker signed", "refunds-worker requested", "refunds-worker refused"]),
  storyEv.map((e) => `${e.object} ${e.action}`).join(","));
const proposedEv = storyEv.find((e) => e.action === "proposed") || {};
const proposedRef = `oci://${proposedEv.registry}/${proposedEv.repository}@${proposedEv.digest}`;
const apiRevs = json(call("GET", "/api/fleet/service?key=payments-api")).revisions || [];
const api420 = apiRevs.find((r) => r.version === "4.2.0") || {};
const req1 = json(call("GET", `/api/fleet/impact?old=${encodeURIComponent(api420.resolvedRef)}&new=${encodeURIComponent(proposedRef)}&includeObserved=true`));
const req1Blocking = (req1.consumers || []).filter((c) => c.compatibilityVerdict === "incompatible").map((c) => c.service).sort();
check("request 1: the proposed 5.0.0 is blocked by checkout-api and support-portal, ledger-sync unknown",
  req1.gate === "blocked" && JSON.stringify(req1Blocking) === JSON.stringify(["checkout-api", "support-portal"])
    && (req1.consumers || []).some((c) => c.service === "ledger-sync" && c.compatibilityVerdict === "unknown"), `${req1.gate} ${req1Blocking}`);
check("request 2: payments-api 4.3.0 joined the fleet", apiRevs.some((r) => r.version === "4.3.0"), apiRevs.map((r) => r.version).join(","));
// Change analysis reads the proposal through POST /api/fleet/impact, which carries the refusals.
const req1Post = json(call("POST", "/api/fleet/impact", JSON.stringify({ fromRevisionKey: api420.key, toRef: proposedRef, includeObserved: true })));
check("request 1: the proposal's refused entry cites the impact answer's first code",
  (storyEv.find((e) => e.object === "payments-api" && e.action === "refused") || {}).code === ((req1Post.refusals || [])[0] || {}).code
    && req1Post.refusals[0].code === "DependencyRangeBroken" && req1Post.refusalsTotal === 2, JSON.stringify(req1Post.refusals || req1Post).slice(0, 200));
const refusedEv = storyEv.find((e) => e.object === "refunds-worker" && e.action === "refused") || {};
check("request 3: the agent's refused approval is recorded about refunds-worker 0.2.0",
  refusedEv.object === "refunds-worker" && refusedEv.subject === (storyEv.find((e) => e.object === "refunds-worker" && e.action === "published") || {}).digest,
  JSON.stringify(refusedEv).slice(0, 200));

console.log(failures === 0 ? "\nALL CHECKS PASSED" : `\n${failures} CHECK(S) FAILED`);
process.exit(failures === 0 ? 0 : 1);
