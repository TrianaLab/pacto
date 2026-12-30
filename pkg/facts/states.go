package facts

import "github.com/trianalab/pacto/v5/pkg/fleet"

// The server's state words (convergence round 2: domain state comes from the
// server). What a state word of a record Pacto serves means for the
// dashboard (an operation's Held, a gate result's accepted, a data box's
// Ready) is decided here once: its tone (ok, warn, err, wait, partial), the
// word it reads as and the flags it carries (held, done, ready...). The
// dashboard reads this table (pkg/dashboard TestStatesMirror writes its copy,
// frontend/src/lib/generated/states.json) and never compares a record's state
// word itself. A value not listed means nothing; "" is a record that names no
// value and "*" any value not listed.

// Meaning is what one state word means: its tone, the word it reads as, the
// flags it carries and, for a dimension a list is ordered by, its rank (1 is
// the worst; 0 is no rank).
type Meaning struct {
	Tone string   `json:"tone,omitempty"`
	Word string   `json:"word,omitempty"`
	Is   []string `json:"is,omitempty"`
	Rank int      `json:"rank,omitempty"`
}

// m is a meaning with flags is.
func m(tone, word string, is ...string) Meaning { return Meaning{Tone: tone, Word: word, Is: is} }

// ranked is x ordered at n among its field's values, 1 the worst.
func (x Meaning) ranked(n int) Meaning { x.Rank = n; return x }

// States is every served state word by record field, then value.
var States = map[string]map[string]Meaning{
	// a data box's request and run, by its provider's phase
	"provisioning.phase": {
		"Ready": m("ok", "", "ready"), "Problem": m("err", "", "problem"), "Failed": m("err", "", "problem", "failed"),
		"Provisioning": m("wait", "", "moving"), "Requested": m("wait", "", "moving"), "Deleting": m("wait", "", "moving"),
		"Creating": m("wait", ""), "unreported": m("wait", "", "unreported"),
	},
	"backupRun.status": {"succeeded": m("ok", "", "succeeded")},
	// a delivery operation: its phase while it runs and its outcome once it concludes
	// R11-26 (RC50): each phase's word is how an operation's toast says it (a concluded one says its outcome's word)
	"operation.phase": {
		"Pending": m("", "is requested"), "Held": m("", "waits for an approval", "held"),
		"Running": m("", "is running", "running"), "Verifying": m("", "is running", "running"),
		"Concluded": m("", "is done", "concluded"),
	},
	"operation.outcome": {
		"": m("", "moving"), "Succeeded": m("ok", "done", "done"), "Cancelled": m("", "failed", "withdrawn"), "*": m("err", "failed"),
	},
	// a gate of a step evaluation, a plan's verdict and a gate on the platform map
	"gate.result": {
		"pass": m("ok", "", "passed", "pass"), "accepted": m("ok", "", "passed"), "fail": m("err", "", "failed"),
		"waiting": m("", "", "waiting"), "notrun": m("", "unknown", "notrun"),
		// a check the Stage does not run: its evidence is not observable here, never a pass and never a failure (drawn hollow)
		"nothere": m("", "none", "nothere"),
		// a gate Pacto cannot judge (the vulnerability gate's unknown): never a pass
		"unknown": m("unknown", "unknown"),
	},
	"verdict.result": {"Pass": m("ok", "✓ passed", "passes"), "Fail": m("err", "✕ failed", "fails"), "Unknown": m("", "? unknown")},
	"gate.state":     {"holding": m("", "", "holding"), "unknown": m("", "", "unknown")},
	// a gate on a ladder step as a checklist row's state (clear passes, holding fails)
	"ladderGate.state": {"clear": m("", "pass"), "holding": m("", "fail"), "*": m("", "unknown"), "": m("", "unknown")},
	// a Stage and a change moving on a ladder
	"stage.state":        {"paused": m("", "", "holds"), "frozen": m("", "", "holds")},
	"moving.state":       {"waiting": m("", "", "waiting")},
	"history.outcome":    {"Superseded": m("", "", "superseded")},
	"publishStep.status": {"published": m("ok", "", "published")},
	// the sources Pacto reads, the registries of the Audit log, a repository's CI plan
	// how much a source's egress or resources row read (fleet SourceRow.coverage): a row that names none is its source
	"source.coverage": {"complete": m("ok", ""), "partial": m("warn", ""), "unavailable": m("unknown", ""), "*": m("unknown", ""), "": m("ok", "")},
	// a source's status, and its tone on its cards (one key, RC06 debt 2): available is fine, unavailable or unread is
	// unknown, partial or stale warns
	"source.status": {
		"available": m("ok", "", "available"), "partial": m("warn", ""), "stale": m("warn", "", "stale"), "unavailable": m("unknown", ""), "": m("unknown", ""), "*": m("warn", ""),
	},
	"registry.state": {"read": m("ok", "", "read"), "unknown": m("", "", "unknown")},
	// a repository's CI plan, and a run record's gate verdict (one field, one key, RC06 debt 2): clear passes, blocked
	// refuses, anything else is unknown, never checked
	"ciPlan.state": {
		"clear": m("ok", "checked"), "blocked": m("err", "blocked"), "unverified": m("unknown", "unverified"), "none": m("unknown", "no CI run", "norun"),
		"unknown": m("unknown", "unknown"), "*": m("unknown", "unknown"), "": m("unknown", "unknown"),
	},
	// what calls Pacto in a repository's CI (fleet RepositoryFacts.caller): no CI run warns
	"repo.caller": {
		"old": m("", "CI on an old version (pacto-actions)"), "workflow": m("", "CI from its own workflow"), "none": m("warn", "No CI run", "norun"),
		"*": m("", "CI unknown"), "": m("", "CI unknown"),
	},
	// RC06 debt 2: the words of every served field a page used to word in a table of its own
	// a Pacto mode (InstallDetail.level): what it does, beside its name
	// who applies a producer's manifests at each level of Pacto
	"producer.applies": {
		"platform": m("", "the producer installer applies it once a person publishes"), "govern": m("", "a person applies the manifests with the cluster's own credentials"),
		"*": m("", "Pacto writes nothing; an agent follows the prompt"),
	},
	"pacto.level": {
		"observe": m("", "Pacto reads and checks"), "govern": m("", "Pacto also gates promotions and checks conformance"),
		"platform": m("", "Pacto also serves offerings and installs producers"),
	},
	// a backup's kind, in words: anything unlisted is a backup
	"backup.kind": {
		"VolumeSnapshot": m("", "volume snapshot"), "Backup.velero.io": m("", "objects backup"), "Backup.postgresql.cnpg.io": m("", "database backup"),
		"*": m("", "backup"), "": m("", "backup"),
	},
	// an SBOM's format by name
	"sbom.format": {"spdx": m("", "SPDX"), "cyclonedx": m("", "CycloneDX")},
	// why a revision has no vulnerability answer (AffectedItem.reason); none named is no evidence
	"vuln.reason": {
		"noSbom": m("", "no SBOM"), "notScanned": m("", "not scanned"), "scanTooOld": m("", "scan too old"), "evidenceUnsigned": m("", "evidence unsigned"),
		"evidenceUnreadable": m("", "evidence unreadable"), "sbomTooLarge": m("", "SBOM too large"), "versionUnreadable": m("", "version unreadable"),
		"indexIncomplete": m("", "index incomplete"), "": m("", "no evidence"),
	},
	// a recorded decision, as its outcome reads
	"decision.recorded": {"reject": m("", "Rejected"), "approve": m("", "Approved"), "accept-unknown": m("", "Unknown accepted")},
	// an entity's kind as a search hit names it; the kinds the map does not draw open their own page
	"entity.kind": {
		"service": m("", "Service"), "external": m("", "External system"), "owner": m("", "Team"), "domain": m("", "Domain"),
		"offering": m("", "Offering", "ownPage"), "interface": m("", "Interface", "ownPage"), "adapter": m("", "Adapter", "ownPage"), "repository": m("", "Repository", "ownPage"),
	},
	// a status part by its name (StatusPart.name), as its check reads
	"statusPart.name": {"contract": m("", "Contract valid"), "runtime": m("", "Runtime conforms"), "deps": m("", "Dependencies fit"), "health": m("", "Health")},
	// how a change entered a revision (ChangeEvent.change), before its version
	"change.step": {"added": m("", "added in"), "removed": m("", "removed in"), "modified": m("", "changed in"), "*": m("", "changed in"), "": m("", "changed in")},
	// the same step as the verb a list of a change's fields leads with (adds dependencies: payments)
	"change.verb": {"added": m("", "adds"), "removed": m("", "removes"), "*": m("", "changes"), "": m("", "changes")},
	// a data box action a person asks for
	"provision.ask": {"restore": m("", "Ask for restore"), "backup": m("", "Ask for a backup")},
	// where a team membership is read from (MeTeam.why)
	"team.via": {
		"contract-dri": m("", "declared in contracts"), "contract-contact": m("", "declared in contracts"), "owner-policy": m("", "owner policy"),
		"idp": m("", "identity provider group"), "backstage": m("", "Backstage"),
	},
	// a contract section the fleet misses most, by its name
	"completeness.name": {"interfaces": m("", "interface documents"), "configuration": m("", "configuration schema")},
	// how a piece of evidence names an external system (fleet ExternalSource.provenance): inferred is drawn as inferred
	"evidence.provenance": {"declared": m("ok", ""), "observed": m("ok", ""), "inferred": m("inferred", "", "inferred"), "*": m("unknown", ""), "": m("unknown", "")},
	// a provenance marker: its letter and what it says (an unread provenance is unknown, never declared)
	"provenance.mark": {"declared": m("", "D"), "accepted": m("", "A"), "attested": m("", "T"), "inferred": m("", "I"), "observed": m("", "O"), "*": m("", "?"), "": m("", "?")},
	"provenance.said": {
		"declared": m("", "Declared in pacto.yaml"), "accepted": m("", "Accepted: a person signed a proposed value"), "attested": m("", "Attested: a signed report from a producer"),
		"inferred": m("", "Inferred: read from the workload or a catalog; never clears a gate"), "observed": m("", "Observed by a source"),
		"*": m("", "Provenance unknown: Pacto reads no source for it"), "": m("", "Provenance unknown: Pacto reads no source for it"),
	},
	// a producer's state on one member cluster (a source's producers)
	"producerCluster.state": {"missing": m("", "", "missing")},
	// clusters, services, their compliance, conformance and vulnerabilities
	"cluster.state": {"approved": m("ok", "", "joined"), "removed": m("", "", "removed")},
	"service.state": {"err": m("err", "", "problem"), "warn": m("warn", "", "problem"), "inferred": m("", "", "inferred")},
	// a compliance status the API returns: the tone a glyph takes and the word a reader sees. NotEvaluated and Reference
	// are not judged, so they never read compliant; anything else reads unknown
	"compliance.status": {
		"Compliant": m("ok", "compliant"), "NonCompliant": m("err", "not compliant", "drifts"), "Invalid": m("err", "invalid"), "Warning": m("warn", "warning", "drifts"),
		"Unknown": m("unknown", "unknown"), "Reference": m("reference", "not judged"), "NotEvaluated": m("reference", "not evaluated"), "*": m("unknown", "unknown"), "": m("unknown", "unknown"),
	},
	"conformance.state": {"conformant": m("ok", "conformant", "passes"), "notConformant": m("err", "not conformant", "fails"), "*": m("unknown", "conformance unknown"), "": m("unknown", "conformance unknown")},
	"security.status":   {"scanned": m("ok", "", "scanned"), "unknown": m("", "", "unknown")},
	"affected.status": {
		"notFound": m("", "", "notfound"), "unknown": m("", "", "unknown").ranked(3), "notAffected": m("ok", "", "vex").ranked(2),
		"underInvestigation": m("warn", "", "investigating", "open"), "affected": m("err", "", "open", "affected").ranked(1),
	},
	// a preview's boxes
	"previewBox.state": {"ready": m("ok", "ready", "ready"), "failed": m("err", "failed", "failed"), "provisioning": m("", "starting"), "unknown": m("", "not reported yet")},
	// who reads: how the dashboard identifies people, and how a declaration is signed
	"session.mode": {"shared": m("", "", "shared")},
	"signing.mode": {"fresh-login": m("", "", "signs")},
	// a gate kind on a step of a planned platform map (pkg/dashboard MapStepGate): what Add a gate says of a kind already there
	"mapStepGate.state": {
		"asked": m("wait", "Already sent for review: it waits for team platform, not published yet."), "added": m("wait", "Already in your draft: not sent yet."),
		"published": m("", "Already on this step: one of each kind per step."),
	},
	// a vulnerability scan: one that answered is fine, any other state (too old, failed, none) warns
	"scan.status": {"scanned": m("ok", ""), "*": m("warn", ""), "": m("warn", "")},
	// a data source as the inferred view reads it: one that answered observed it, any other inferred it
	"seen.status": {"available": m("ok", ""), "*": m("inferred", ""), "": m("inferred", "")},
	// a producer on one member cluster, and its health word
	"member.state": {
		"installed": m("ok", "installed"), "missing": m("warn", "missing, needed"), "*": m("unknown", "not read"), "": m("unknown", "not read"),
	},
	"memberHealth.state": {"installed": m("", "healthy"), "missing": m("", "missing, needed"), "*": m("", "not read"), "": m("", "not read")},
	// an event's signature verdict: whether its signer is a trusted publisher, and how the chain and the record card read it
	"signer.verdict": {
		"verified": m("ok", "yes", "named", "signedOk"), "untrusted": m("warn", "no: this signer is not in the trusted publishers (Settings)", "named", "untrusted", "bad"),
		"unsigned": m("warn", "not applicable", "none", "unsigned"), "invalid": m("err", "Unknown", "bad"), "*": m("", "Unknown"), "": m("", "Unknown"),
	},
	"chain.badge": {
		"verified": m("", "verified", "tag", "signedOk"), "unsigned": m("", "unsigned: no signature referrer", "tag"),
		"invalid":   m("", "broken link: the signature does not match the content", "break"),
		"untrusted": m("", "signed by a signer that is not a trusted publisher", "break"),
	},
	// a contract's provenance signature
	"signature.status": {"verified": m("ok", ""), "unverified": m("err", "")},
	// an environment's values check (EnvironmentResult.status), one key for its one field: an unverified value set is a
	// missing observation (warn), and a status this table does not list is unknown, never a failure
	"environment.status": {
		"pass": m("ok", "valid"), "fail": m("err", "", "findings"), "unverified": m("warn", "unverified"), "skip": m("unknown", "skipped"),
		"*": m("unknown", "state unknown"), "": m("unknown", "state unknown"),
	},
	// an acceptance record counts when verified or counted; an accepted break only when counted
	"acceptance.state":    {"counted": m("ok", ""), "verified": m("ok", ""), "*": m("err", ""), "": m("err", "")},
	"acceptedBreak.state": {"counted": m("ok", ""), "*": m("err", ""), "": m("err", "")},
	// how a repository is known (RepositoryFacts.provenance), as its page's mark tip and line say it: a provenance this
	// table does not list is unknown, never inferred
	"repository.provenance": {
		"attested": m("", "Attested: a verified CI certificate names this repository as the source of a published version."),
		"inferred": m("", "Inferred: only a pacto.inferred.yaml names this repository. Inferred never clears a gate."),
		"*":        m("", "Provenance unknown: Pacto reads no source for it"), "": m("", "Provenance unknown: Pacto reads no source for it"),
	},
	"repository.provenanceLine": {
		"attested": m("", "attested by a signed report"), "inferred": m("", "inferred from what Pacto read"),
		"*": m("", "provenance unknown"), "": m("", "provenance unknown"),
	},
	// what a fleet map group counts (MapGroup.kind): external systems in the external group, services in every other
	"mapGroup.unit": {"external": m("", "external system"), "*": m("", "service"), "": m("", "service")},
	// what a partial answer (ProductMeta.completeness) leaves unknown, said after the answer: an impact read, the
	// changes a service's history lists, and the history's chip
	"impact.completeness":  {"partial": m("", "Partial answer: a consumer Pacto cannot see is unknown.")},
	"history.completeness": {"partial": m("", "Pacto holds only some revisions, so a change it does not list is unknown.")},
	"history.chip":         {"partial": m("", "partial")},
	// what runs on a Stage when its blame read (DeliveryBlame.completeness) is partial and names no digest: a decision's Running now
	"blame.completeness": {"partial": m("", "unknown (Pacto's read of this Stage is partial)")},
	// a validation stage of a contract check (ValidationStage.status)
	"checkStage.status": {"pass": m("ok", "passed"), "skip": m("unknown", "skipped"), "fail": m("err", "failed"), "*": m("err", "failed"), "": m("err", "failed")},
	// a compared change's classification as its chip's tone
	// a revision compare's completeness (RevisionCompare.completeness): a partial compare of a change that does not break
	// reads unknown, never compatible
	"compare.completeness":  {"partial": m("unknown", "unknown")},
	"change.classification": {"BREAKING": m("del", "breaking", "breaks"), "POTENTIAL_BREAKING": m("warn", "potentially breaking"), "NON_BREAKING": m("", "non-breaking")},
	// what a change's classification means for what is published, said after who it affects
	"change.consequence": {
		"NON_BREAKING": m("", "Nothing that is published breaks."), "BREAKING": m("", "It breaks what is published: the services that use it need a change too."),
		"*": m("", "It may break what is published."),
	},
	// a temporary environment's readiness when its phase names no word ("" unread)
	"preview.ready": {"true": m("", "ready"), "false": m("", "starting"), "": m("", "state unknown")},
	// one of Pacto's own Stages: verified, or not verified yet
	"pactoStage.verified": {"true": m("ok", "verified"), "false": m("unknown", "not verified yet")},
	// a claim's provider version against the range the service accepts (Dep.rangeStatus)
	"range.status": {"in-range": m("ok", "", "inside"), "out-of-range": m("warn", "", "outside")},
	// the line to a claimed provider as its range reads: outside warns, unknown is unknown, inside or unread draws plain
	"range.edge": {"in-range": m("none", ""), "out-of-range": m("warn", ""), "unknown": m("unknown", ""), "*": m("none", ""), "": m("none", "")},
	// a declared claim's range verdict (fleet DeclaredClaim.RangeStatus): its word, and which side of the range it reads
	"claim.rangeStatus": {"satisfied": m("", "fits", "inRange"), "unsatisfied": m("", "does not fit", "outOfRange"), "*": m("", "fit unknown"), "": m("", "fit unknown")},
	// a promotion History lists, by its outcome
	"promotion.outcome": {
		"verified": m("ok", "", "verified"), "unverified": m("warn", ""), "failed": m("err", ""), "refused": m("err", ""), "*": m("unknown", ""), "": m("unknown", ""),
	},
	// a consumer's lane in a change's impact: its compatibility verdict, or what an event does to it (breaks or not)
	"consumer.compatibilityVerdict": {"incompatible": m("inc", ""), "compatible": m("ok", ""), "*": m("unk", ""), "": m("unk", "")},
	// what an event does to a consumer, every value the API serves (impact AffectedConsumer.effect): its lane and its word;
	// breaks and attention (an external system it uses changed) are the ones a reader acts on
	"consumer.effect": {
		"breaks": m("inc", "Breaks", "hits"), "may-degrade": m("unk", "May degrade"), "attention": m("unk", "Problem", "hits"), "unknown": m("unk", "Unknown"),
		"*": m("unk", "Unknown"), "": m("unk", "Unknown"),
	},
	// a station of a change's path where it is now, by the change's word (operation.outcome's, or waiting)
	"station.state": {"failed": m("err", ""), "done": m("ok", ""), "waiting": m("wait", ""), "*": m("run", ""), "": m("run", "")},
	// a revision on a service's history by its class
	"revision.class": {"breaking": m("err", ""), "held": m("warn", ""), "unknown": m("unknown", ""), "potential": m("unknown", ""), "*": m("ok", ""), "": m("ok", "")},
	// where an affected revision runs, on the vulnerability ring: in production is a problem, anywhere else a warning
	"affected.where": {"production": m("err", ""), "*": m("warn", ""), "": m("warn", "")},
	// R15-fields: whether an environment is production is the server's one predicate (fleet.ProductionEnvironment): a
	// tier the environments answer serves (environmentTiers) and a name production goes by on its own read as production
	"environment.tier": {"prod": m("", "production", "production"), "test": m("", "test"), "dev": m("", "development")},
	"environment.name": productionNames(),
	// an environment's canonical name (fleet.CanonicalEnvironment: prod is production), so a page names one environment once
	"environment.canonical": canonicalNames(),
	// a contract section's completeness (declared, missing) and a capability's check by its producer
	"completeness.section": {"missing": m("warn", "", "gap"), "declared": m("ok", "")},
	"capability.check":     {"covered": m("ok", "covered"), "failing": m("err", "reported absent"), "*": m("unknown", "unknown"), "": m("unknown", "unknown")},
	// a readiness claim's status as the contract declares it (R17-09: the contract page lists each claim a next step lands on)
	"readiness.claim": {"done": m("ok", "evidence given"), "partial": m("warn", "partial evidence"), "deferred": m("unknown", "deferred"), "*": m("err", "no evidence yet"), "": m("err", "no evidence yet")},
	// a gate row of a checklist that is neither passed nor failed: accepted past (unknown) and not run on this Stage (pending)
	"checkRow.state": {"accepted": m("unknown", "?"), "none": m("unknown", "○")},
	// RC06: every state word the dashboard words, tones or draws a glyph for is here, so no page keeps its own table.
	// a status tone itself, as a reader sees it: its glyph, its word in a sentence, its compliance word and the palette
	// colour a drawing strokes it in (an unlisted tone draws as unknown, never ok)
	"tone.glyph": {
		"ok": m("ok", "✓"), "warn": m("warn", "▲"), "err": m("err", "✕"), "unknown": m("unknown", "?"), "reference": m("reference", "i"),
		"inferred": m("inferred", "◌"), "external": m("", "○"), "wait": m("wait", "⧗"), "pending": m("", "○"), "run": m("", "↻"),
	},
	"tone.said": {
		"err": m("err", "problem"), "warn": m("warn", "warning"), "unknown": m("unknown", "unknown"), "ok": m("ok", "fine"),
		"inferred": m("inferred", "inferred"), "reference": m("reference", "not judged"),
	},
	"tone.palette": {
		"ok": m("ok", "ok"), "warn": m("warn", "warn"), "err": m("err", "err"), "unknown": m("unknown", "neutral"), "inferred": m("inferred", "neutral"),
		"reference": m("reference", "info"), "accent": m("", "accent"), "none": m("", "edge"), "": m("", "edge"), "*": m("unknown", "neutral"),
		// a flow's mark on the changes page: information and the accent
		"info": m("", "info"), "acc": m("", "accent"),
	},
	// a service's list state (its compliance tone) in words: Reference reads Not judged; anything unlisted reads Unknown
	"compliance.tone": {
		"err": m("err", "Not compliant"), "warn": m("warn", "Warning"), "unknown": m("unknown", "Unknown"), "ok": m("ok", "Compliant"),
		"reference": m("reference", "Not judged"), "inferred": m("inferred", "Inferred"), "*": m("unknown", "Unknown"), "": m("unknown", "Unknown"),
	},
	// a status chip (kit/St): its class and its label
	"tone.chip": {
		"ok": m("ok", "Compliant"), "warn": m("warn", "Warning"), "err": m("err", "Not compliant"), "unknown": m("unk", "Unknown"), "reference": m("info", "Reference"),
		"external": m("info", "External"), "*": m("unk", ""), "": m("unk", ""),
	},
	// a status word as a glyph's tone (kit/Sw): anything unlisted reads unknown, never ok
	"status.word": {
		"ok": m("ok", ""), "verified": m("ok", ""), "done": m("ok", ""), "in-range": m("ok", ""), "pass": m("ok", ""), "warn": m("warn", ""), "warning": m("warn", ""),
		"partial": m("warn", ""), "expired": m("warn", ""), "err": m("err", ""), "error": m("err", ""), "unverified": m("err", ""), "out-of-range": m("err", ""),
		"not-done": m("err", ""), "unresolved": m("err", ""), "fail": m("err", ""), "unknown": m("unknown", ""), "unsigned": m("unknown", ""), "deferred": m("unknown", ""),
		"skip": m("unknown", ""), "*": m("unknown", ""), "": m("unknown", ""),
	},
	// a status tone, worst first (a data box, a dimension of the status strip, a finding): an unlisted tone ranks as
	// unknown, before ok and never as it
	"tone.rank": {
		"err": m("err", "").ranked(1), "warn": m("warn", "").ranked(2), "wait": m("wait", "").ranked(3), "*": m("unknown", "").ranked(4), "ok": m("ok", "").ranked(5),
	},
	// a Stage row as the place it runs, by its one state (delivery.StageState): paused, failed and frozen hold it, unknown is
	// never counted as current, every other state runs
	"target.state": {
		"paused": m("warn", "paused", "held"), "failed": m("warn", "its last change failed", "held"), "frozen": m("warn", "frozen", "held"),
		"unknown": m("unknown", "unknown: never counted as current", "unknown"),
	},
	// a place's mark (target.state's held, unknown, else current) as a summary counts it: a change held at a gate waits
	"place.mark": {"held": m("wait", "waiting"), "current": m("ok", "current"), "unknown": m("unknown", "unknown"), "*": m("unknown", "unknown")},
	// a change moving on the map, as its token: verifying runs, waiting waits, anything else moves
	"movingToken.state": {"verifying": m("", "running"), "waiting": m("wait", "waiting"), "moving": m("", "moving"), "*": m("", "moving"), "": m("", "moving")},
	// a wave of a promote plan
	"wave.state": {"verified": m("ok", "✓ verified"), "failed": m("err", "✕ failed"), "pending": m("wait", "⧗ pending"), "*": m("unknown", "? unknown"), "": m("unknown", "? unknown")},
	// a gate's state on a ladder step, as a fact line and as a checklist row's tri-state
	"ladderGate.said": {"clear": m("ok", "✓ clear"), "holding": m("wait", "⧗ holding"), "*": m("unknown", "? unknown"), "": m("unknown", "? unknown")},
	"ladderGate.tri":  {"clear": m("", "OK"), "holding": m("", "Problem"), "*": m("", "Can't tell"), "": m("", "Can't tell")},
	// an offering's availability in one environment
	"offeringEnv.state": {
		"available": m("ok", "available"), "degraded": m("warn", "degraded"), "unavailable": m("err", "unavailable"), "unknown": m("unknown", "unknown"),
		"*": m("unknown", "unknown"), "": m("unknown", "unknown"),
	},
	// a drawing's model state: its word, tooltip tone, badge glyph and order (worst first), and a gate's word on a ladder
	"isoNode.state": {
		"ok": m("ok", "OK", "fine").ranked(4), "attention": m("warn", "Problem").ranked(2), "unknown": m("neutral", "Unknown").ranked(3), "breaking": m("err", "Breaking").ranked(1),
		"*": m("neutral", "Unknown").ranked(3), "": m("neutral", "Unknown").ranked(3),
	},
	"isoNode.glyph": {"attention": m("warn", "▲"), "unknown": m("unknown", "?"), "breaking": m("err", "✕")},
	"isoGate.state": {"ok": m("ok", "open", "open"), "attention": m("warn", "closed"), "breaking": m("err", "failed"), "*": m("unknown", "state unknown"), "": m("unknown", "state unknown")},
	// a change's readiness to send for review, its tri-state and the sentence a sending change reads
	"readiness.state": {
		"blocked": m("err", "Problem"), "warn": m("warn", "Warning"), "ok": m("ok", "OK"), "*": m("unknown", "Can't tell"), "": m("unknown", "Can't tell"),
	},
	"readiness.sends": {
		"blocked": m("err", "Not ready to send for review: fix the problems listed here first."),
		"warn":    m("warn", "You can send it for review, but read the warnings listed here first."),
		"ok":      m("ok", "Ready to send for review: Pacto checked the change and found no problem."),
		"*":       m("unknown", "Pacto cannot tell yet whether it is ready to send for review."),
	},
	// a version of a service (service.versionStates): where it runs and whether it is published; next is the candidate the
	// Changes tab opens on (B7: running in production → next)
	"versionState.state": {
		"running": m("ok", "", "runs", "published"), "unpublished": m("warn", "no revision of it is published", "runs"), "next": m("wait", "published, not running yet", "next", "published"),
		"older": m("unknown", "published, runs nowhere", "published"), "*": m("unknown", "Pacto cannot tell where it runs"), "": m("unknown", "Pacto cannot tell where it runs"),
	},
	// RC06: a status tone in the words of each place that names it: a dimension's three-word verdict, a check's
	// result, a finding's kind, a drill's group; an unlisted tone reads Can't tell, never OK
	"tone.tri":     {"ok": m("ok", "OK"), "warn": m("warn", "Problem"), "err": m("err", "Problem"), "unknown": m("unknown", "Can't tell"), "*": m("unknown", "Can't tell"), "": m("unknown", "Can't tell")},
	"tone.check":   {"err": m("err", "Fails"), "warn": m("warn", "Warns"), "unknown": m("unknown", "Can't tell"), "ok": m("ok", "Passes"), "*": m("unknown", "Can't tell")},
	"tone.finding": {"err": m("err", "Problem"), "warn": m("warn", "Warning"), "unknown": m("unknown", "Can't tell"), "ok": m("ok", "Suggestion"), "*": m("unknown", "Can't tell")},
	"tone.verdict": {"err": m("err", "Fail"), "warn": m("warn", "Warn"), "unknown": m("unknown", "Can't tell"), "ok": m("ok", "Pass"), "*": m("unknown", "Can't tell")},
	// a page tone and a step's tone as a drawing's four states (its tone field): anything unlisted is unknown, never ok
	"tone.iso": {
		"err": m("breaking", ""), "warn": m("attention", ""), "unknown": m("unknown", ""), "inferred": m("unknown", ""), "none": m("unknown", ""), "ok": m("ok", ""),
		// accent: a centre that claims no status of its own (a person, the fleet) draws as a reference does, never "?"
		"reference": m("ok", ""), "run": m("ok", ""), "accent": m("ok", ""), "*": m("unknown", ""), "": m("unknown", ""),
	},
	"stepTone.iso": {"warn": m("attention", ""), "wait": m("attention", ""), "unknown": m("unknown", ""), "ok": m("ok", ""), "*": m("unknown", ""), "": m("unknown", "")},
	// a finding's severity as the fleet map and a drill order and mark it: worst first, its glyph
	"severity.rank":  {"error": m("err", "").ranked(1), "warning": m("warn", "").ranked(2), "info": m("", "").ranked(3)},
	"severity.glyph": {"error": m("", "✕"), "warning": m("", "▲"), "info": m("", "i")},
	// a block on the service builder's drawing: its drawn state (tone), the tooltip's words and its mark
	"builderBlock.state": {
		"err": m("breaking", "Pacto refuses it: select it to see why"), "ok": m("ok", "Runs here"), "wait": m("unknown", "Published, not running here yet"), "draft": m("unknown", "Not published yet"),
		"*": m("unknown", ""), "": m("unknown", ""),
	},
	"builderBlock.glyph": {"wait": m("", "⧗"), "draft": m("", "", "none")},
	// how an Audit log event's operation ended, when it did not succeed (quiet: a success or a record that names none)
	"audit.outcome": {
		"": m("", "", "quiet"), "Succeeded": m("", "", "quiet"), "Witnessed": m("", "", "quiet"), "Failed": m("", "failed"), "Errored": m("", "errored"), "Cancelled": m("", "cancelled"),
		"Rejected": m("", "refused"), "Expired": m("", "expired"), "Superseded": m("", "superseded"),
	},
	// an adapter's conformance proof, as an option of the dropdown and as the How it is built row says it
	"conformance.choice": {"conformant": m("", "proven"), "notConformant": m("", "not proven: its test failed"), "*": m("", "not proven yet"), "": m("", "not proven yet")},
	"conformance.row": {
		"conformant": m("", "Proven to provide the interface"), "notConformant": m("", "Not proven: its conformance test failed"),
		"*": m("", "Not proven yet: Pacto reads no conformance proof for it"), "": m("", "Not proven yet: Pacto reads no conformance proof for it"),
	},
	// a data box's operation asked for that ended without running, by its outcome
	"opEnded.outcome": {
		"Superseded": m("", "replaced"), "Expired": m("", "expired"), "Cancelled": m("", "withdrawn"), "Rejected": m("", "refused"), "Failed": m("", "failed"), "Errored": m("", "failed"),
		"*": m("", "ended"), "": m("", "ended"),
	},
	// which source judges a signer (the trust read's ruleSource)
	"trust.ruleSource": {
		"rule": m("", "the installation's publisher rule"), "policy": m("", "the signed publisher policy"), "none": m("", "none: only a person's pin accepts a signer"),
		"unknown": m("", "unknown: Pacto could not read the publisher trust config"),
	},
	// a decision's gates as its state says them: waiting, moving, done or failed
	"decisionGates.state": {
		"waiting": m("", "the same list appears in the confirm step"), "moving": m("", "as Pacto checks them while it moves"), "done": m("", "as they stood when it moved"),
		"failed": m("", "as they stood when it ended"),
	},
	// an attention item's category in words (every category the server sends; an unlisted one reads its own name)
	"attention.category": {
		"non-compliant": m("err", "Not compliant"), "unknown": m("unknown", "Compliance unknown"), "stale": m("", "Stale evidence"), "invalid": m("err", "Invalid contract"),
		"cross-environment": m("", "Call across environments"), "health": m("", "Health check failing"), "provisioning": m("", "Resource provisioning"),
		"readiness": m("", "Readiness gate"), "unresolved": m("", "Unresolved revision"), "out-of-range": m("", "Version out of range"), "lifecycle": m("", "Deprecated provider"),
		"undeclared": m("", "Undeclared dependency"), "golden-path": m("", "Golden path running"), "knowledge": m("", "Knowledge gap"), "unowned": m("", "No declared owner"),
		"cluster": m("", "Member cluster"), "adoption": m("", "No CI connected"), "vulnerability": m("", "Open vulnerability"),
	},
	// the family an attention category's cause is told under (the drill's heading and its fix)
	"attention.family": {
		"lifecycle": m("", "lifecycle"), "out-of-range": m("", "range"), "undeclared": m("", "range"), "unresolved": m("", "range"), "unowned": m("", "ownership"),
		"non-compliant": m("", "compliance"), "invalid": m("", "compliance"), "cross-environment": m("", "compliance"), "readiness": m("", "readiness"), "health": m("", "health"),
		"stale": m("", "evidence"), "unknown": m("", "evidence"), "knowledge": m("", "knowledge"), "cluster": m("", "cluster"), "provisioning": m("", "delivery"),
		"golden-path": m("", "delivery"), "adoption": m("", "delivery"), "vulnerability": m("", "security"),
	},
	// RC06: what every page used to word and tone in a table of its own. An attention category's dimension (the drill
	// key's checks:<service>:<dimension>) and its check's name, the same on every page
	"attention.dimension": dimensionStates(),
	"attention.check": {
		"non-compliant": m("", "Runtime conforms"), "invalid": m("", "Contract valid"), "health": m("", "Health"), "out-of-range": m("", "Dependencies in range"),
		"undeclared": m("", "Dependencies in range"), "unresolved": m("", "Dependencies in range"), "readiness": m("", "Readiness"), "knowledge": m("", "Contract complete"),
		"stale": m("", "Evidence current"), "unknown": m("", "Evidence current"), "unowned": m("", "Owned"), "cluster": m("", "Cluster reachable"),
		"lifecycle": m("", "Lifecycle"), "golden-path": m("", "Golden path current"), "provisioning": m("", "Provisioned"), "cross-environment": m("", "Environments agree"),
		"vulnerability": m("", "No vulnerability at or above the gate floor"),
	},
	// a status's conformance part in a sentence; a part not read says nothing here
	"status.conformance": {"OK": m("", "it conforms"), "Problem": m("", "it fails its conformance check")},
	// a resolved status part as the server writes it in status.perEnv (OK, Problem, Unknown), in a reader's three words
	"status.part": {"OK": m("ok", "OK"), "Problem": m("err", "Problem"), "Unknown": m("unknown", "Can't tell"), "*": m("unknown", "Can't tell"), "": m("unknown", "Can't tell")},
	// a check's three-word verdict as a tone (the inverse of tone.tri): anything unlisted is unknown, never ok
	"tri.tone": {"OK": m("ok", ""), "Problem": m("err", ""), "Can't tell": m("unknown", ""), "*": m("unknown", ""), "": m("unknown", "")},
	// a signature's verdict on every page: only a verified signature is fine; unsigned is unknown, a signer nobody trusts
	// warns, a dangling referrer or a signature that does not match is an error
	"signature.verdict": {
		"verified": m("ok", "signature verified"), "signed": m("ok", "signed"), "untrusted": m("warn", "signed, but the signer is not a trusted publisher"),
		"unverified": m("err", "signature not verified"), "invalid": m("err", "invalid: the signature does not match the content"),
		"dangling": m("err", "dangling: the subject is not in its repository"), "unsigned": m("unknown", "unsigned"), "not-checked": m("unknown", "signature not checked"),
		"unknown": m("unknown", "unknown: Pacto could not check the signature"), "*": m("unknown", "unknown: Pacto could not check the signature"),
		"": m("unknown", "unknown: Pacto could not check the signature"),
	},
	// an advisory's severity as one tone on every drawing of it
	"advisory.severity": {"critical": m("err", ""), "high": m("err", ""), "medium": m("warn", ""), "low": m("warn", ""), "*": m("unknown", ""), "": m("unknown", "")},
	// a service against a vulnerability gate: passes, blocked, or unknown until a person decides
	// (its words; its tone is the verdict's, verdict.result: one tone for one gate verdict)
	"vulnGate.verdict": {"Pass": m("", "passes"), "Fail": m("", "blocked"), "*": m("", "Unknown, waits for a person"), "": m("", "Unknown, waits for a person")},
	// a change's impact gate on the changes page: its word and its chip's class
	// (its tone is ciPlan.state's: a CI plan is the impact gate's verdict, one tone for one state; its chip reads tone.chip)
	"impact.gate": {"clear": m("", "Clear"), "blocked": m("", "Blocked"), "unverified": m("", "Unverified"), "*": m("", "Unknown"), "": m("", "Unknown")},
	// a change on the delivery map and a target of an environment, as a glyph's tone and the glyph
	"token.mark":  {"waiting": m("wait", "⧗"), "running": m("run", "→"), "moving": m("run", "→"), "held": m("warn", "▲"), "*": m("unknown", "?"), "": m("unknown", "?")},
	"target.mark": {"current": m("ok", "✓"), "rolling": m("run", "→"), "held": m("warn", "▲"), "unknown": m("unknown", "?"), "*": m("unknown", "?"), "": m("unknown", "?")},
	// a temporary environment's phase: its word (the hint names the environment, in the view)
	"previewPhase.state": {"ready": m("ok", "ready", "ready"), "failed": m("err", "did not start", "failed"), "starting": m("wait", "starting"), "*": m("unknown", "state unknown")},
}

// productionNames is the environment.name field: each name production goes by on its own (fleet.ProductionNames).
func productionNames() map[string]Meaning {
	out := map[string]Meaning{}
	for _, n := range fleet.ProductionNames() {
		out[n] = m("", "production", "production")
	}
	return out
}

// canonicalNames is the environment.canonical field: each synonym read as its canonical name (fleet.EnvironmentSynonyms).
func canonicalNames() map[string]Meaning {
	out := map[string]Meaning{}
	for k, v := range fleet.EnvironmentSynonyms() {
		out[k] = m("", v)
	}
	return out
}

// dimensionStates is fleet's one dimension table as States words: the dimension a drill key names for each category.
func dimensionStates() map[string]Meaning {
	out := map[string]Meaning{}
	for c, d := range fleet.AttentionDimensions() {
		out[c] = m("", d)
	}
	return out
}
