package block

import "github.com/trianalab/pacto/v5/pkg/refusal"

// The rules every surface states once, in the same words: pacto block
// --help, the MCP tool descriptions, prompts and instructions, and the
// agent context (cold test r2 C13). A surface reuses the constant; it never
// writes its own version of a rule.
const (
	// RuleFieldOwners is who sets which field: each level what it owns
	// (unified audit R9-26, RC80). The ExtensionOwnerMismatch next step
	// states the same refusal.FieldOwnersRule.
	RuleFieldOwners = refusal.FieldOwnersRule

	// RuleImpact is when to call pacto_impact.
	RuleImpact = "pacto_block_plan answers who a change affects with the plan (impact, or detail.impact on a service edit), so no pacto_impact call follows a plan. " +
		"After pacto_edit on a local folder, call pacto_impact on the edit before you publish it."

	// RulePreview is the one preview section every surface states: how
	// often the person acts, what a preview provisions, who starts it, the
	// one read path and which digest publishes afterwards (cold test 5,
	// C23 and M19).
	RulePreview = "A preview takes the person up to three times: they accept the preview draft, accept the publish draft and approve a " +
		"discard before the expiry (letting its ttl end it needs nobody). It runs the planned services, with every offering they use and " +
		"the plan's values, in a temporary environment preview-<id>; nothing is stubbed, so a backup writes to the storageLocation its values " +
		"name (name one that is not production's), a certificate is issued by its issuer and a route serves its host through its gateway. " +
		"A person's own preview starts it at once; an agent's pacto_block_publish preview, extend and discard is a draft that " +
		"starts when the person accepts it. A plan with needsPerson codes refuses a preview. Read it with pacto_fleet_get environment " +
		"preview-<id> (pacto mcp --fleet only; else ask the person): it is ready when every box reads ready. " +
		"A preview never moves the head, so afterwards publish the intent_digest of the plan you previewed, then have the person discard the " +
		"preview or let its ttl end it."

	// RulePreviewCLI is RulePreview as pacto block preview --help says it,
	// in commands: MCP text names tools, CLI help names commands (unified
	// audit R13-36, RC19).
	RulePreviewCLI = "A preview takes the person up to three times: they accept the preview draft, accept the publish draft and approve a " +
		"discard before the expiry (letting its ttl end it needs nobody). It runs the planned services, with every offering they use and " +
		"the plan's values, in a temporary environment preview-<id>; nothing is stubbed, so a backup writes to the storageLocation its values " +
		"name (name one that is not production's), a certificate is issued by its issuer and a route serves its host through its gateway. " +
		"A person starts it at once with pacto block preview --plan plan-1.json; an agent's --draft preview, extend and discard is a draft that " +
		"starts when the person accepts it. A plan with needsPerson codes refuses a preview. Read it, ready when every box reads ready, with " +
		"pacto fleet get --environment preview-<id>. " +
		"A preview never moves the head, so afterwards publish the plan you previewed, then discard the preview " +
		"(a person runs pacto block preview --discard <ref>) or let its ttl end it."

	// RuleTwoPeople is the two-person rule every agent write follows; who
	// approves is RuleNeverApprove's alone, so no text says it twice.
	RuleTwoPeople = "The two-person rule, to tell the person up front: you write a draft and the person named on_behalf_of accepts it with their " +
		"own signature, so you never publish it yourself. needsPerson codes and floor.human also wait for a person."

	// RuleNeverApprove is the second of the three rules every server's
	// instructions state (product review #706, section 4.5).
	RuleNeverApprove = "You never approve: a person approves every change, and autonomy never lifts that."

	// RuleUnknown is the third: what an answer cannot see is unknown.
	RuleUnknown = "Unknown is never positive: when an answer's completeness is partial, a missing result is unknown, never absent."

	// RuleDeliver is what the person's "publish" means and how far an
	// agent goes (cold test 5, C24).
	RuleDeliver = "When the person says publish, they mean accept the block draft: that publishes the revision, and nothing runs yet. " +
		"A promote and a provision on a Stage make it run; ask the person before each, and which environment it should reach. Stop once " +
		"the draft is accepted unless they asked for a running change; then start with the delivery status of <name>, which names " +
		"each environment's Stage."

	// RuleReads is the one read tool for each object.
	RuleReads = "Read a service, a target, an offering or a preview environment with pacto_fleet_get; any other entity (an owner, a business " +
		"domain, a revision, a source or a declared environment) with pacto_fleet_get {entity: true}; and a list with pacto_fleet_entities."

	// StarterOfferings are the offerings Pacto's starter catalog
	// publishes, the names to look for in an installation that imported it.
	StarterOfferings = "agent-sandbox, backup, bucket, cache, certificate, dns-record, gateway, grpc-route, http-route, lgtm, model, observability, " +
		"oidc-auth, pacto, postgresql, queue, secrets-store and vcluster"

	// GatewayGoldenPath is the starter catalog's golden path that makes a
	// shared gateway the routes of other services attach to, the name
	// every refusal about a missing gateway gives (cold test r11 C28).
	GatewayGoldenPath = "shared-gateway"

	// RuleOfferings is where an offering's names and allowed values come
	// from.
	RuleOfferings = "An installation that imported the starter catalog offers " + StarterOfferings + ". Read an offering's parameters, " +
		"their enums and defaults with pacto_block_get detail input_schema; a value with no default and no enum, such as a backup's " +
		"storageLocation or a certificate's issuer, is the platform team's: ask the person for it."

	// RuleOfferingsCLI is RuleOfferings as CLI help says it, in commands.
	RuleOfferingsCLI = "An installation that imported the starter catalog offers " + StarterOfferings + ". Read an offering's parameters, " +
		"their enums and defaults with pacto block get <ref> --detail input_schema; a value with no default and no enum, such as a backup's " +
		"storageLocation or a certificate's issuer, is the platform team's: ask the person for it."

	// RuleOnBehalfOf is the person an agent acts for, as every surface
	// takes it.
	RuleOnBehalfOf = "the person you act for, as the Kubernetes username the cluster authenticates them as (what kubectl auth whoami prints for them, " +
		"any OIDC prefix included), never yourself or a service account; asserted, never verified. Ask the person for it when you do not know it. " +
		"On a draft that person signs it; on a proposal they are the requester, so a second person approves it"

	// RuleValues is how pacto block plan takes values and fields.
	RuleValues = "--values and --values-json take typed values: a YAML or JSON file, or one JSON object. --set takes one field as <path>=<value>, " +
		"the value read as JSON (as a string when it is no JSON), so it also takes pacto_edit's fields: --set 'add_configuration_refs=[...]' is " +
		"pacto_block_plan's edit {add_configuration_refs: [...]}."

	// PreviewValuesJSON is the values a preview's next step sets on the
	// default environment offering: vcluster's class has no default, and
	// vcluster-small is the documented choice, so a suggested preview call
	// runs as it stands (cold test r18 R18-3).
	PreviewValuesJSON = `{"class":"vcluster-small"}`

	// RulePreviewValues is what a preview's environment offering takes by
	// default.
	RulePreviewValues = "The default environment offering is vcluster: its values take class (vcluster-small or vcluster-standard, with no default) " +
		"and kubernetesVersion (default 1.36), such as {class: vcluster-small}; it takes no target. Use vcluster-small unless the person asks for more."

	// RuleBackup is the one way a database gets a backup.
	RuleBackup = "A backup attaches to the database it protects: add a configuration of the backup offering, {name: nightly, ref: <backup>, " +
		"values: {schedule: \"0 2 * * *\", storageLocation: <location>}} (the schedule runs in UTC; ask the platform team for the storage location), " +
		"and attach it to the database configuration db. pacto_block_plan attaches with edit.attach [{attachable: nightly, target: db}]; pacto_edit " +
		"sets what edit.attach sets, values {backup: nightly} on db. The postgresql offering's backupBucket and backupRetentionDays " +
		"are no second backup: they keep the write-ahead log a point-in-time restore needs."

	// RuleAttach is what each attachment target means, with one example
	// each.
	RuleAttach = "Each attachable goes on the block it protects, named by target: a certificate on a route, edit.attach [{attachable: tls, target: web}], " +
		"serves the route's host over TLS (it sets web's tls.certificate), also through a shared gateway, which gives the host a listener " +
		"of its own; a certificate on the service itself, edit.attach [{attachable: tls, target: \"\"}], " +
		"hands the app the certificate's Secret to serve TLS on its own; a backup on a database, edit.attach [{attachable: nightly, target: db}]. " +
		"A target that does not take the attachable is refused AttachmentNotAccepted, naming the targets that do."

	// RuleGateway is what a route's gateway value names and what routing
	// through a shared gateway declares.
	RuleGateway = "A route's gateway value names the service that owns the shared gateway (edge-gateway), never a Gateway resource: the plan pins that " +
		"service at its newest digest and lists it in impact, so routing through it declares no dependency (add_dependencies is for calling a service). " +
		RuleRouteTLS

	// RuleRouteTLS is the certificate each route visibility takes (cold
	// test 5, C20).
	RuleRouteTLS = "A route's visibility is public or internal; there is no private. A public route through a shared gateway serves " +
		"the gateway's certificate, so it needs none of its own: a gateway that serves none is refused PublicRouteWithoutTLS, and its owner attaches one to the gateway, not to the route; a public route with no gateway takes a certificate on the route, " +
		"edit.attach [{attachable: tls, target: web}]; an internal route is reached inside the cluster only and takes no certificate."

	// RuleSharedTLS is when a service takes a certificate of its own, the
	// one addition to the example every surface shows.
	RuleSharedTLS = "Only when the app serves TLS itself and the person says so, add " + tlsRef + " and attach it to the service itself " +
		"(edit.attach [{attachable: tls, target: \"\"}], --attach tls= on the CLI); its host is the name clients reach the app on directly, " +
		"never the route's host."

	// RuleExampleTiers is what the example's values are (cold test 5,
	// M18).
	RuleExampleTiers = "In the example, class and version (x-pacto-tier contract) are set once for every environment and schedule " +
		"(x-pacto-tier tunable) may also differ per environment with set_environment_values; pacto_block_get detail input_schema " +
		"(pacto block get <ref> --detail input_schema) shows each field's tier, enum and default."
)

// serviceEditRefs are the configurations of the one example every surface
// shows: the database with its required values, a backup attached to it
// and a route through the shared gateway, as JSON both the CLI and MCP
// take.
const serviceEditRefs = `{"name":"db","ref":"<postgresql>","values":{"class":"small","version":"17"}},` +
	`{"name":"nightly","ref":"<backup>","values":{"schedule":"0 2 * * *","storageLocation":"<location>"}},` +
	`{"name":"web","ref":"<http-route>","values":{"host":"<host>","visibility":"public","gateway":"edge-gateway"}}`

// tlsRef is the certificate RuleSharedTLS adds to the example.
const tlsRef = `{"name":"tls","ref":"<certificate>","values":{"host":"<app-host>","issuer":"<issuer>"}}`

// ServiceEditNoTLSExample is the example as pacto_block_plan's edit takes
// it: no certificate, which RuleSharedTLS adds only for an app that serves
// TLS itself.
const ServiceEditNoTLSExample = `{"add_configuration_refs":[` + serviceEditRefs + `],"attach":[{"attachable":"nightly","target":"db"}]}`

// ServiceEditCLIExample is the same example on the CLI: --set takes each
// pacto_edit field as <field>=<JSON>, the same edit object, and --attach
// each attachment.
const ServiceEditCLIExample = `pacto block plan service/payments-webhooks --registry <registry> \
    --set 'add_configuration_refs=[` + serviceEditRefs + `]' \
    --attach nightly=db`

// ChangeChain is the one sequence from a plan to a running change of a
// published service, a folder or none (cold test r2 B8), in the commands
// a person runs; each surface names its own tools beside it.
const ChangeChain = `From a plan to a running change:
  1. pacto block plan service/<name> --out plan.json checks the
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

// AttachmentRules are the attachment, certificate and gateway rules. The
// agent context and pacto_block_get on an offering that attaches, serves a
// route or a gateway state them; every other text points there
// (RulesWhereMCP, RulesWhereCLI), so they live once
// (tests/architecture TestRulesLiveOnce).
var AttachmentRules = []string{RuleAttach, RuleBackup, RuleGateway, RuleSharedTLS}

// RuleFamilies are the interface families whose offerings pacto_block_get
// answers AttachmentRules for.
var RuleFamilies = []string{"route", "certificate", familyGateway, "backup"}

// Where a text that leaves the attachment rules out sends its reader.
const (
	RulesWhereMCP = "The attachment, certificate and gateway rules are in pacto://agent-context."
	RulesWhereCLI = "The attachment, certificate and gateway rules: pacto skills."
)
