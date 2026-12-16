package block

// The rules every surface states once, in the same words: pacto block
// --help, the MCP tool descriptions, prompts and instructions, and the
// agent context (cold test r2 C13). A surface reuses the constant; it never
// writes its own version of a rule.
const (
	// RuleImpact is when to call pacto_impact.
	RuleImpact = "pacto_block_plan answers who a change affects with the plan (impact, or detail.impact on a service edit), so no pacto_impact call follows a plan. " +
		"After pacto_edit on a local folder, call pacto_impact on the edit before you publish it."

	// RulePreview is what a preview holds, who starts, extends and ends
	// it, when it is ready and the order of publish and discard.
	RulePreview = "A preview runs the planned services, with the offerings they use, in a temporary environment. pacto block preview starts it " +
		"at once; an agent's preview, extend and discard is a draft, and it starts when the person accepts it. A plan with needsPerson codes refuses " +
		"a preview. It is ready when pacto_fleet_get environment preview-<id> reads every box ready; pacto_fleet_get is served only by a server " +
		"started with the fleet (pacto mcp --fleet), so on a server without it ask the person to check the temporary environment in the dashboard. " +
		"A preview's revision never moves the head, so publish the same intent digest (the preview answer's intent_digest), then discard the preview " +
		"or let its ttl end it; a discard before the expiry waits for a person to approve the retire in the dashboard's to-do list " +
		"(pacto delivery approve on the CLI), and then call pacto_block_plan again. The CLI's pacto block preview runs for a person only: an agent previews " +
		"with pacto_block_publish preview."

	// RuleTwoPeople is the two-person rule every agent write follows.
	RuleTwoPeople = "The two-person rule, to tell the person up front: you write a draft and the person named on_behalf_of accepts it with their " +
		"own signature; you never publish or approve. needsPerson codes and floor.human also wait for a person."

	// RuleDeliver is what publishing does and how far an agent goes.
	RuleDeliver = "Accepting the draft only publishes the revision; a promote and a provision on a Stage make it run. Ask the person which " +
		"environment it should reach. Stop once the person accepts the draft unless they asked for a running change; then start with " +
		"pacto delivery status --service <name>, which names each environment's Stage."

	// RuleReads is the one read tool for each object.
	RuleReads = "Read a service, a target, an offering or a preview environment with pacto_fleet_get; any other entity (an owner, a business " +
		"domain, a revision, a source or a declared environment) with pacto_fleet_entity; and a list with pacto_fleet_entities."

	// StarterOfferings are the offerings Pacto's starter catalog
	// publishes, the names to look for in an installation that imported it.
	StarterOfferings = "agent-sandbox, backup, bucket, cache, certificate, dns-record, gateway, grpc-route, http-route, model, observability, " +
		"oidc-auth, pacto, postgresql, queue, secrets-store and vcluster"

	// RuleOfferings is where an offering's names and allowed values come
	// from.
	RuleOfferings = "An installation that imported the starter catalog offers " + StarterOfferings + ". Read an offering's parameters, " +
		"their enums and defaults with pacto_block_get detail input_schema (from the CLI: pacto block get <ref> --detail schema); a value with no default and no enum, such as a backup's " +
		"storageLocation or a certificate's issuer, is the platform team's: ask the person for it."

	// RuleOnBehalfOf is the person an agent acts for, as every surface
	// takes it.
	RuleOnBehalfOf = "the person you act for, as the Kubernetes username the cluster authenticates them as (what kubectl auth whoami prints for them, " +
		"any OIDC prefix included), never yourself or a service account; asserted, never verified. Ask the person for it when you do not know it. " +
		"On a draft that person accepts and signs it; on a proposal (pacto publish --propose, a delivery proposal) that person is the requester, " +
		"so the two-person rule bars them from approving it and a second person approves"

	// RuleValues is how pacto block plan takes values and fields.
	RuleValues = "--values and --values-json take typed values: a YAML or JSON file, or one JSON object. --set takes one field as <path>=<value>, " +
		"the value read as JSON (as a string when it is no JSON), so it also takes pacto_edit's fields: --set 'add_configuration_refs=[...]' is " +
		"pacto_block_plan's edit {add_configuration_refs: [...]}."

	// RulePreviewValues is what a preview's environment offering takes by
	// default.
	RulePreviewValues = "The default environment offering is vcluster: its values take class (vcluster-small or vcluster-standard, with no default) " +
		"and kubernetesVersion (default 1.36), such as {class: vcluster-small}; it takes no target. Use vcluster-small unless the person asks for more."

	// RuleBackup is the one way a database gets a backup.
	RuleBackup = "A backup attaches to the database it protects: add a configuration of the backup offering, {name: nightly, ref: <backup>, " +
		"values: {schedule: \"0 2 * * *\", storageLocation: <location>}} (the schedule runs in UTC; ask the platform team for the storage location), " +
		"and attach it to the database configuration db. pacto_block_plan attaches with attach [{attachable: nightly, target: db}]; pacto_edit, " +
		"which has no attach, sets what attach sets, values {backup: nightly} on db. The postgresql offering's backupBucket and backupRetentionDays " +
		"are no second backup: they keep the write-ahead log a point-in-time restore needs."

	// RuleAttach is what each attachment target means, with one example
	// each.
	RuleAttach = "Each attachable goes on the block it protects, named by target: a certificate on a route, attach [{attachable: tls, target: web}], " +
		"serves the route's host over TLS (it sets web's tls.certificate); a certificate on the service itself, attach [{attachable: tls, target: \"\"}], " +
		"hands the app the certificate's Secret to serve TLS on its own; a backup on a database, attach [{attachable: nightly, target: db}]. " +
		"A target that does not take the attachable is refused AttachmentNotAccepted, naming the targets that do."

	// RuleGateway is what a route's gateway value names and what routing
	// through a shared gateway declares.
	RuleGateway = "A route's gateway value names the service that owns the shared gateway (edge-gateway), never a Gateway resource: the plan pins that " +
		"service at its newest digest and lists it in impact, so routing through it declares no dependency (add_dependencies is for calling a service). " +
		"A public route through a shared gateway serves the gateway's certificate, so it takes no certificate of its own. " + RuleSharedTLS

	// RuleSharedTLS is when a service behind a shared gateway takes a
	// certificate of its own, and which host it carries.
	RuleSharedTLS = "Behind a shared gateway, ask the person whether the app also serves TLS itself: only then add a certificate on the " +
		"service, whose host is the name clients reach the app on directly, never the route's host."
)

// ServiceEditExample is one change that adds several offerings to a
// published service, as pacto_block_plan's edit takes it: the database
// with its required values, a backup attached to it, a route through the
// shared gateway and a certificate on the service.
const ServiceEditExample = `{add_configuration_refs: [` + serviceEditRefs + `, ` +
	`{name: tls, ref: <certificate>, values: {host: <app-host>, issuer: <issuer>}}], ` +
	`attach: [{attachable: nightly, target: db}, {attachable: tls, target: ""}]}`

// ServiceEditNoTLSExample is ServiceEditExample without the certificate,
// the usual change: a certificate is only for an app that serves TLS itself.
const ServiceEditNoTLSExample = `{add_configuration_refs: [` + serviceEditRefs + `], attach: [{attachable: nightly, target: db}]}`

const serviceEditRefs = `{name: db, ref: <postgresql>, values: {class: small, version: "17"}}, ` +
	`{name: nightly, ref: <backup>, values: {schedule: "0 2 * * *", storageLocation: <location>}}, ` +
	`{name: web, ref: <http-route>, values: {host: <host>, visibility: public, gateway: edge-gateway}}`

// ServiceEditCLIExample is ServiceEditExample on the CLI: --set takes
// each pacto_edit field as <field>=<JSON>, the same edit object, and
// --attach each attachment.
const ServiceEditCLIExample = `pacto block plan service/payments-webhooks --registry <registry> \
    --set 'add_configuration_refs=[{"name":"db","ref":"<postgresql>","values":{"class":"small","version":"17"}},` +
	`{"name":"nightly","ref":"<backup>","values":{"schedule":"0 2 * * *","storageLocation":"<location>"}},` +
	`{"name":"web","ref":"<http-route>","values":{"host":"<host>","visibility":"public","gateway":"edge-gateway"}},` +
	`{"name":"tls","ref":"<certificate>","values":{"host":"<app-host>","issuer":"<issuer>"}}]' \
    --attach nightly=db --attach tls=`

// ChangeChain is the one sequence from a plan to a running change of a
// published service, a folder or none (cold test r2 B8), in the commands
// a person runs; each surface names its own tools beside it.
const ChangeChain = `From a plan to a running change:
  1. pacto block plan service/<name> -o json > plan.json checks the
     change and saves the plan with its intent digest.
  2. pacto block publish --plan plan.json publishes the new revision to
     the registry, signed by you. An agent writes a draft instead, and the
     person runs its acceptCommand: accepting the draft publishes the
     revision. pacto publish is only for a checkout whose contract has a
     publish section (it builds and pushes the artifacts); an edit by
     reference never needs it. Nothing runs yet: ask which environment
     the change should reach, and stop here unless a running change was
     asked for; pacto delivery status --service <name> names the Stage
     of each environment.
  3. A promote puts the new revision on a Stage: pacto delivery plan
     --stage <stage> --to <version>, then pacto delivery propose with the
     plan's --intent-digest.
  4. A provision on that Stage creates what the revision's offerings ask
     for, such as its database: pacto delivery plan --stage <stage> --type
     provision, then pacto delivery propose.
  5. A person approves where a gate asks: pacto delivery approve.`
