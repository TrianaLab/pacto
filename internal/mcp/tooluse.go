package mcp

// toolUse ends every Pacto tool's description: when to use it and which tool
// to use instead (docs/maintainers/mcp-tool-review.md). addTool appends it, so
// an agent reading tools/list picks between neighbouring tools without
// calling both.
var toolUse = map[string]string{
	"pacto_block_check": "Use it when an agent fills a block's values and must know each mistake before it plans. " +
		"Use pacto_block_plan instead when the values check and you want the declarations they publish.",
	"pacto_block_get": "Use it when you hold a block's pinned reference and need its parameters, input schema, setup steps or declarations. " +
		"Use pacto_block_list instead when you need the references a registry holds.",
	"pacto_block_list": "Use it when you look for the blocks a registry offers, one page at a time. " +
		"Use pacto_fleet_entities instead when you need what the fleet runs.",
	"pacto_block_plan": "Use it before any block write: it answers the declarations and the intent digest and writes nothing. " +
		"Use pacto_block_check instead when you only need whether the values fit.",
	"pacto_block_publish": "Use it when a person reviewed the plan pacto_block_plan answered and you write its draft. " +
		"Use pacto_block_plan instead when you have no intent digest yet.",
	"pacto_block_drafts": "Use it when you follow up the drafts you planned and need which still wait for a person. " +
		"Use pacto_block_plan instead when you need a new draft.",
	"pacto_block_withdraw": "Use it when a draft you planned is wrong or no longer needed, so no person publishes it. " +
		"Use pacto_block_plan instead when you need a corrected draft.",
	"pacto_block_test": "Use it when a block is about to be consumed or accepted and its conformance must be judged. " +
		"Use pacto_block_check instead when you judge one consumer's values.",
	"pacto_capabilities": "Use it when you need the tools and modes this server serves before you plan a call. Use pacto_schema instead when you need the contract format.",
	"pacto_catalog_revision": "Use it when you hold a revision's full identity from a catalog answer. " +
		"Use pacto_fleet_entity instead when you know the service and want the revision the fleet runs.",
	"pacto_check": "Use it when a contract on disk was written or edited and must validate before it is published. " +
		"Use pacto_publish_plan instead when the contract validates and you want what publishing it needs.",
	"pacto_export": "Use it when you need what Pacto installed and governs as a chart a person can review, push and reinstall. " +
		"Use pacto_fleet_clusters instead when you only need which member clusters joined.",
	"pacto_fleet_audit": "Use it when you need what was stored in the registries, by whom, and whether its signature verifies. " +
		"Use pacto_delivery_history instead when you need what happened on one Stage.",
	"pacto_fleet_clusters": "Use it when you need the member clusters of this hub and why one is pending. " +
		"Use pacto_fleet_entities instead when you need the services those clusters run.",
	"pacto_delivery_autonomy": "Use it when you report how much delivery runs without a person and what blocks the next level. " +
		"Use pacto_delivery_environments instead when you need what each Stage runs now.",
	"pacto_delivery_blame":      "Use it when you need who put a version in place on a Stage and why. Use pacto_delivery_history instead when you need everything that happened on the Stage.",
	"pacto_delivery_caller":     "Use it when you need who the API server says you are and how the identity policy classifies you. Use pacto_capabilities instead when you need what this server serves.",
	"pacto_delivery_cancel":     "Use it when an operation has not moved the pointer yet and must stop. Use pacto_delivery_undo_plan instead when it already moved the pointer.",
	"pacto_delivery_candidates": "Use it when you pick the version to promote one Stage to. Use pacto_delivery_published instead when you need the published versions across services.",
	"pacto_delivery_environments": "Use it when you need what each Stage of a service runs and the actions you may take there. " +
		"Use pacto_delivery_status instead when you need why a Stage stands where it does.",
	"pacto_delivery_explain":   "Use it when you need why an operation is where it is, gate by gate with citations. Use pacto_delivery_get instead when its phase and outcome are enough.",
	"pacto_delivery_get":       "Use it when you read back an operation's phase, outcome or the question a person is asked. Use pacto_delivery_explain instead when you need every gate verdict.",
	"pacto_delivery_logs":      "Use it when you try a temporary environment or an environment and need what the service writes. Use pacto_delivery_status instead when you need where each Stage stands.",
	"pacto_delivery_history":   "Use it when you need everything that happened on one Stage. Use pacto_delivery_lifecycle instead when you follow one version across every Stage.",
	"pacto_delivery_inbox":     "Use it when you list the held operations a person you act for may decide. Use pacto_delivery_get instead when you know the operation.",
	"pacto_delivery_lifecycle": "Use it when you follow one version of a service through every Stage. Use pacto_delivery_history instead when you need everything on one Stage.",
	"pacto_delivery_operation_plan": "Use it before any change to what runs, in place of kubectl rollout restart, kubectl scale, kubectl delete pod, a Secret edit or pausing a GitOps app: " +
		"the plan checks policy and gates, a person decides where policy asks and the change is recorded. Use pacto_delivery_undo_plan instead when you undo an operation.",
	"pacto_delivery_operation_propose": "Use it when a plan you reviewed should run, in place of kubectl rollout restart, kubectl scale, kubectl delete pod, a Secret edit or pausing a GitOps app. " +
		"Use pacto_delivery_operation_plan instead when you hold no intent digest yet.",
	"pacto_delivery_operation_types": "Use it when you need the operation types you may propose and what each checks. " +
		"Use pacto_delivery_operation_plan instead when you know the type and want its plan.",
	"pacto_delivery_published":     "Use it when you need the published versions of each service and where each runs. Use pacto_delivery_candidates instead when you pick a version for one Stage.",
	"pacto_delivery_record_get":    "Use it when you read the one signed record a history line names. Use pacto_delivery_record_verify instead when you check the whole stream.",
	"pacto_delivery_record_verify": "Use it when you check that a Stage's whole record stream verifies and chains. Use pacto_delivery_record_get instead when you read one record.",
	"pacto_delivery_refusals":      "Use it when you need what Pacto refused recently and why. Use pacto_delivery_explain instead when you need one operation's gates.",
	"pacto_delivery_status": "Use it when you need why each Stage of one service stands where it does and what fixes it. " +
		"Use pacto_delivery_environments instead when you need only what runs where.",
	"pacto_delivery_steps":     "Use it when you need each gate's result. Use pacto_delivery_status instead when you need what runs.",
	"pacto_delivery_trust":     "Use it when you need who may publish a service and which signers wait for a person. Use pacto_delivery_published instead when you need which versions verified.",
	"pacto_delivery_undo_plan": "Use it when an operation must be undone. Use pacto_delivery_cancel instead when the operation has not moved the pointer yet.",
	"pacto_edit": "Use it when a contract on disk exists and one of its sections must change. Use pacto_block_plan instead when there is no contract yet, " +
		"or with kind service and edit when you change a published service and hold no folder of it.",
	"pacto_feedback": "Use it when a tool or prompt of this server failed you, confused you or was slow and its maintainers should know. " +
		"Use pacto_capabilities instead when you need what this server serves.",
	"pacto_fleet_attention": "Use it when you triage what needs attention across the fleet, most severe first. Use pacto_fleet_explain instead when you need why one entity is in its state.",
	"pacto_fleet_entities":  "Use it when you list services, owners, domains or offerings with filters and totals. Use pacto_fleet_search instead when you look services up by text.",
	"pacto_fleet_entity": "Use it when you need one entity's full detail, provenance and placement. " +
		"Use pacto_fleet_explain instead when you need everything related to it and the origin of each problem.",
	"pacto_fleet_explain": "Use it when you need why an entity is in its state and everything related to it in one call. Use pacto_fleet_entity instead when you need its full detail.",
	"pacto_fleet_get": "Use it when you need a service's revisions, targets, dependencies and dependents or one target's compliance. " +
		"Use pacto_fleet_entity instead when you need an owner, domain, offering or revision.",
	"pacto_fleet_graph": "Use it when you walk dependencies or dependents transitively from one service. " +
		"Use pacto_fleet_neighborhood instead when you need the services around one service with owners and status.",
	"pacto_fleet_cost":         "Use it when you need what services, owners, offerings or environments actually spend. Use pacto_fleet_overview instead when one summary of the organization is enough.",
	"pacto_fleet_map":          "Use it when you need the whole fleet grouped by domain, owner or environment. Use pacto_fleet_overview instead when one summary of the organization is enough.",
	"pacto_fleet_neighborhood": "Use it when you need the services around one service with their owners, status and edge provenance. Use pacto_fleet_graph instead when you walk the whole tree.",
	"pacto_fleet_overview":     "Use it when you need one summary of the organization. Use pacto_fleet_map instead when you need it grouped by domain, owner or environment.",
	"pacto_fleet_revision_document": "Use it when you read a document a revision lists in its docs. " +
		"Use pacto_fleet_entity instead when you need the revision's contract, configuration or policy.",
	"pacto_fleet_search":   "Use it when you look services up by text, owner or status. Use pacto_fleet_entities instead when you need other kinds or totals.",
	"pacto_fleet_status":   "Use it when you need the services and targets that fail a check, each with its code. Use pacto_fleet_attention instead when you triage by severity with next steps.",
	"pacto_fleet_facts":    "Use it when you need a figure the dashboard shows (services with an error, open findings, a team's services) with the rows it counts. Use pacto_fleet_attention instead when you need each item's next step.",
	"pacto_fleet_affected": "Use it when you need which services a vulnerability or a package range affects and who to tell. Use pacto_fleet_entity instead when you need one service's security state.",
	"pacto_fleet_versions": "Use it when you pick a provider version of an offering that satisfies a range. Use pacto_fleet_entity instead when you need the offering's providers and consumers.",
	"pacto_impact": "Use it when you need which consumers a change from one revision to another affects before it ships. " +
		"Use pacto_check instead when you only validate one contract.",
	"pacto_publish":      "Use it when the publish plan is clean and the version should ship. Use pacto_publish_plan instead when you have not planned the publish yet.",
	"pacto_publish_plan": "Use it when you need what publishing the contract's version needs before it runs. Use pacto_publish instead when the plan is clean.",
	"pacto_schema":       "Use it when you need the contract format before you create or edit a contract. Use pacto_check instead when you validate a contract you wrote.",
	"pacto_skill":        "Use it when you need the domain skills this bundle ships. Use pacto_capabilities instead when you need what this server serves.",
	"pacto_stats":        "Use it when you report totals over run records for a window. Use pacto_delivery_autonomy instead when you report how much delivery runs without a person.",
}
