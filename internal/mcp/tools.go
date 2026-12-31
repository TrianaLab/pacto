package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/positioning"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// --- pacto_edit ---

func editTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name:        "pacto_edit",
		Annotations: writes(true, false, true),
		Description: "Edits a Pacto contract: adds or removes interfaces, " +
			"dependencies and configuration references, environments and their values, the service lifecycle, " +
			"the golden path template, workload and state semantics, metadata and more. " +
			"A field that needs a newer pactoVersion (each says which) raises an older declared one only when the contract already passes validation and validation at the new version finds nothing new; otherwise the edit fails naming the finding the raise would add, or what already fails (run pacto_check). A 1.x or unknown pactoVersion is never raised. " +
			"When the edit adds configuration references or environments or sets environment values, " +
			"the edited bundle must pass the same check as pacto_check, so values are checked against the referenced contract's configuration schema, " +
			"and a reference the service depends on (values for it, a 2.4 contract or a ranged dependency on the same repository) that cannot be resolved fails the edit; any other unresolvable reference is a warning. Nothing is written unless the check passes; then every file is written together. " +
			"The result lists the changes and warnings, such as an owner that is not a bare team name. " +
			"Dry run or not, it also carries impact (who the edit affects, from the fleet snapshot, absent when this session has none), " +
			"chain (the steps that carry the edit to running: publish, then a promote on each Stage, naming a tool only when this session serves it) and executor (who acts on the published revision). " +
			block.RuleImpact + " " + block.RulesWhereMCP + " " +
			"Read an offering's parameters with pacto_block_get detail input_schema. A published service with no folder changes with pacto_block_plan kind service.",
		InputSchema: inputSchema(map[string]property{
			"path":                         {Type: "string", Description: "Path to directory containing pacto.yaml (defaults to '.')"},
			"name":                         {Type: "string", Description: "New service name"},
			"version":                      {Type: "string", Description: "New service version"},
			"owner":                        {Type: "string", Description: "The team that owns the service, as a bare team name such as 'billing': usually the team label on its workloads"},
			"domain":                       {Type: "string", Description: "The business domain the service belongs to, as a lowercase slug such as 'payments'. Sets service.domain; needs pactoVersion 2.4"},
			"offering":                     {Type: "string", Description: "The kind of offering the service provides to other teams, as a lowercase slug such as 'postgresql' or 'shared-config'. Sets service.offering, which makes this service a provider of that offering; needs pactoVersion 2.4. To use an offering, add it with add_configuration_refs"},
			"summary":                      {Type: "string", Description: "One line that says what the service is for. Sets service.summary; needs pactoVersion 2.4"},
			"add_interfaces":               {Type: "string", Description: "JSON array of interfaces to add: [{name, type, visibility?, port?}]"},
			"remove_interfaces":            {Type: "string", Description: "JSON array of interface names to remove: [\"name1\", \"name2\"]"},
			"add_dependencies":             {Type: "string", Description: "JSON array of dependencies to add: [{name, ref, required?, compatibility?}] (name is derived from ref when omitted). For a service your company runs with Pacto whose contract is not published yet, give ref as the OCI repository its contract will be published at and compatibility as the versions you accept: Pacto reports it as unresolved until it is published. A dependency this Pacto system does not deliver adds external: true; with no contract to point at, give {name, external: true, version} instead of ref, and its compatibility stays Unknown. Add identity (for example stripe or host/corp-legacy.example) to name the external system it is when its name is not an alias the external catalog knows; it needs pactoVersion 2.5. Leave compatibility out when the versions it accepts are not known: it is written as unknown, impact cannot tell whether a change to that dependency breaks this service, and a BREAKING change to it stays unverified."},
			"add_configuration_refs":       {Type: "string", Description: "JSON array of configuration references to add: [{name?, ref, required?, configuration?, values?, env?}], each pointing at a published contract whose configuration this service takes, such as an offering's. configuration names which of the referenced contract's configurations it takes (needed when it declares more than one) and values are this service's values for it. env names the environment variable the app reads each connection key of the offering as, such as {uri: DB_URL}; it needs pactoVersion 2.6. Before anything is written the edited bundle gets the check pacto_check runs: the referenced contract must resolve when the service depends on it, and every value given inline or in an environment file must match its selected configuration schema. configuration or values need pactoVersion 2.4"},
			"remove_configuration_refs":    {Type: "string", Description: "JSON array of configuration references to remove, each by name or ref: [\"db\"]. Their values are removed from every environment file"},
			"add_environments":             {Type: "string", Description: "JSON array of environments to add: [{name, file?, noFile?, lifetime?, expires?, owner?, offering?}]. file defaults to environments/<name>.yaml unless noFile is true, and is created holding {} when it does not exist; noFile declares the environment with no values file, so each configuration runs on its defaults, and needs pactoVersion 2.6. Values an existing file already holds are checked like set_environment_values before anything is written. lifetime is temporary or persistent; expires is an RFC 3339 time and needs lifetime temporary; owner is {team, dri?, contacts?} when the environment's owner is not the service owner. offering is {ref, compatibility, values?}: the accepted offering that produces the environment's cluster and the values it sets, so Pacto plans the environment (pacto_block_plan kind environment-offering); it needs pactoVersion 2.6. Needs pactoVersion 2.3, or 2.4 with lifetime, expires or owner"},
			"remove_environments":          {Type: "string", Description: "JSON array of environment names to remove: [\"pr-482\"]. Each file no other environment names is deleted. Checked like every edit before anything is written. For an environment with an offering, Pacto plans its retirement once the revision is published; otherwise nothing in a cluster changes"},
			"set_environment_expires":      {Type: "string", Description: "JSON array of new expiries for declared temporary environments: [{name, expires}], expires an RFC 3339 time. A later time renews the environment; now expires it, and the promoter retires it. Checked like every edit before anything is written"},
			"set_environment_values":       {Type: "string", Description: "JSON array of values to merge into environment files: [{environment, configuration, values}]. The environment and configuration must be declared, by the contract or this edit. Objects merge key by key and a null removes its key. The merged values are checked against the configuration's schema, a referenced contract's included, before anything is written"},
			"lifecycle":                    {Type: "string", Description: "JSON object that sets service.lifecycle: {deprecated, sunset?, successor?}, dates as YYYY-MM-DD and successor as an absolute URL such as the oci:// reference of the service that replaces this one; {clear: true} removes it. Setting it needs pactoVersion 2.4"},
			"template":                     {Type: "string", Description: "JSON object that sets service.template, which makes the contract a golden path other services are created from: {plugins?: [{name, description?, options?}]}, each plugin a generate plugin the path offers to run; {clear: true} removes it. Setting it needs pactoVersion 2.4. service.origin has no setter: only pacto_block_plan with start golden_path and pacto init --from write it"},
			"add_policy_refs":              {Type: "string", Description: "JSON array of policy references to add: [{name?, ref}]"},
			"remove_policy_refs":           {Type: "string", Description: "JSON array of policy references to remove, each by name or ref: [\"baseline\"]"},
			"remove_dependencies":          {Type: "string", Description: "JSON array of dependencies to remove, each by name or ref: [\"orders\"]. Removals apply before additions, so one call that removes and adds the same name replaces that dependency"},
			"workload":                     {Type: "string", Description: "New workload type", Enum: []string{"service", "job", "scheduled"}},
			"stores_data":                  {Type: "boolean", Description: "Whether the service stores data"},
			"data_survives_restart":        {Type: "boolean", Description: "Whether data must survive pod restarts"},
			"data_shared_across_instances": {Type: "boolean", Description: "Whether data is shared across instances"},
			"data_loss_impact":             {Type: "string", Description: "Impact of data loss", Enum: []string{"low", "medium", "high"}},
			"add_config_properties":        {Type: "string", Description: "JSON array of config properties to add: [{name, type?, required?}]"},
			"remove_config_properties":     {Type: "string", Description: "JSON array of config property names to remove: [\"LOG_LEVEL\"]"},
			"set_metadata":                 {Type: "string", Description: "JSON object of metadata to set"},
			"remove_metadata":              {Type: "string", Description: "JSON array of metadata keys to remove"},
			"set_publish":                  {Type: "string", Description: "JSON object of publish fields to set, {bundle?, deploy?, artifacts?, sign?}; null removes one. deploy names the manifests artifact pacto init --delivery plans the cluster pieces from"},
			"set_bindings":                 {Type: "string", Description: "JSON object that replaces bindings.yaml, where the service runs on Kubernetes: {service?, workload?: {name, kind?}, interfaces?: [{interface, servicePort}], configurations?: [{configuration, kind, name, key?, format?}]}; kind is ConfigMap or Secret. The promoter writes the Pacto resource of a service with no deploy artifact from it. {} removes it"},
			"dry_run":                      {Type: "boolean", Description: "If true, validate and return result without writing"},
		}, nil),
	}
}

// editArgs is the wire shape of pacto_edit. Every optional scalar is a pointer,
// so an argument the caller never sent leaves the contract's current value alone.
type editArgs struct {
	Path                      string  `json:"path"`
	Name                      *string `json:"name"`
	Version                   *string `json:"version"`
	Owner                     *string `json:"owner"`
	Domain                    *string `json:"domain"`
	Offering                  *string `json:"offering"`
	Summary                   *string `json:"summary"`
	AddConfigurationRefs      jsonArg `json:"add_configuration_refs"`
	RemoveConfigurationRefs   jsonArg `json:"remove_configuration_refs"`
	AddEnvironments           jsonArg `json:"add_environments"`
	RemoveEnvironments        jsonArg `json:"remove_environments"`
	SetEnvironmentValues      jsonArg `json:"set_environment_values"`
	SetEnvironmentExpires     jsonArg `json:"set_environment_expires"`
	Lifecycle                 jsonArg `json:"lifecycle"`
	Template                  jsonArg `json:"template"`
	AddPolicyRefs             jsonArg `json:"add_policy_refs"`
	RemovePolicyRefs          jsonArg `json:"remove_policy_refs"`
	AddInterfaces             jsonArg `json:"add_interfaces"`
	RemoveInterfaces          jsonArg `json:"remove_interfaces"`
	AddDependencies           jsonArg `json:"add_dependencies"`
	RemoveDependencies        jsonArg `json:"remove_dependencies"`
	Workload                  *string `json:"workload"`
	StoresData                *bool   `json:"stores_data"`
	DataSurvivesRestart       *bool   `json:"data_survives_restart"`
	DataSharedAcrossInstances *bool   `json:"data_shared_across_instances"`
	DataLossImpact            *string `json:"data_loss_impact"`
	AddConfigProperties       jsonArg `json:"add_config_properties"`
	RemoveConfigProperties    jsonArg `json:"remove_config_properties"`
	SetMetadata               jsonArg `json:"set_metadata"`
	RemoveMetadata            jsonArg `json:"remove_metadata"`
	SetPublish                jsonArg `json:"set_publish"`
	SetBindings               jsonArg `json:"set_bindings"`
	DryRun                    bool    `json:"dry_run"`
}

func editHandler(validate Validator, opts EditOptions) mcpsdk.ToolHandlerFor[editArgs, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, args editArgs) (*mcpsdk.CallToolResult, any, error) {
		input := EditInput{
			Path:                      args.Path,
			Name:                      args.Name,
			Version:                   args.Version,
			Owner:                     args.Owner,
			Domain:                    args.Domain,
			Offering:                  args.Offering,
			Summary:                   args.Summary,
			Workload:                  args.Workload,
			StoresData:                args.StoresData,
			DataSurvivesRestart:       args.DataSurvivesRestart,
			DataSharedAcrossInstances: args.DataSharedAcrossInstances,
			DataLossImpact:            args.DataLossImpact,
			DryRun:                    args.DryRun,
		}

		if err := unmarshalFields([]jsonField{
			{"add_interfaces", string(args.AddInterfaces), &input.AddInterfaces},
			{"remove_interfaces", string(args.RemoveInterfaces), &input.RemoveInterfaces},
			{"add_dependencies", string(args.AddDependencies), &input.AddDependencies},
			{"remove_dependencies", string(args.RemoveDependencies), &input.RemoveDeps},
			{"add_configuration_refs", string(args.AddConfigurationRefs), &input.AddConfigurationRefs},
			{"remove_configuration_refs", string(args.RemoveConfigurationRefs), &input.RemoveConfigurationRefs},
			{"add_environments", string(args.AddEnvironments), &input.AddEnvironments},
			{"remove_environments", string(args.RemoveEnvironments), &input.RemoveEnvironments},
			{"set_environment_values", string(args.SetEnvironmentValues), &input.SetEnvironmentValues},
			{"set_environment_expires", string(args.SetEnvironmentExpires), &input.SetEnvironmentExpires},
			{"lifecycle", string(args.Lifecycle), &input.Lifecycle},
			{"template", string(args.Template), &input.Template},
			{"add_policy_refs", string(args.AddPolicyRefs), &input.AddPolicyRefs},
			{"remove_policy_refs", string(args.RemovePolicyRefs), &input.RemovePolicyRefs},
			{"add_config_properties", string(args.AddConfigProperties), &input.AddConfigProperties},
			{"remove_config_properties", string(args.RemoveConfigProperties), &input.RemoveConfigProperties},
			{"set_metadata", string(args.SetMetadata), &input.SetMetadata},
			{"remove_metadata", string(args.RemoveMetadata), &input.RemoveMetadata},
			{"set_publish", string(args.SetPublish), &input.SetPublish},
			{"set_bindings", string(args.SetBindings), &input.SetBindings},
		}); err != nil {
			return nil, nil, err
		}

		result, err := Edit(ctx, validate, opts, input)
		if err != nil {
			return nil, nil, err
		}
		res, err := jsonResult(result)
		return res, nil, err
	}
}

// --- pacto_check ---

func checkTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name:        "pacto_check",
		Annotations: readOnly(true),
		Description: "Validates a Pacto contract the way `pacto validate` and CI do, and returns structured results including " +
			"each stage's status, located errors, warnings, next (the one command to run now), a contract summary, " +
			"how complete the contract is section by section with the YAML that declares each gap (contractCompleteness) and actionable suggestions for " +
			"improvement with ready-to-use pacto_edit tool calls, such as an owner that is not a bare team name " +
			"or an external dependency whose compatibility can never be confirmed. " +
			"Environment values for an offering may change only its tunable fields (codes TierNotTunable, ParameterOutOfRange, ParameterNotDeclared and ClassNotOffered); each finding ends with the next step.",
		InputSchema: inputSchema(map[string]property{
			"path":         {Type: "string", Description: "Path to directory containing pacto.yaml (defaults to '.')"},
			"environments": {Type: "string", Description: "Comma-separated names of two or more distinct environments, such as test,production: the result lists the environments compared in comparedEnvironments and the configuration values that differ between them in environmentDifferences, absent when they agree (all declared environments when empty and the contract declares two or more)"},
		}, nil),
	}
}

type checkArgs struct {
	Path         string `json:"path"`
	Environments string `json:"environments"`
}

// environmentNames splits a comma-separated list of environment names; an
// empty list is none and an empty name is an error.
func environmentNames(list string) ([]string, error) {
	if strings.TrimSpace(list) == "" {
		return nil, nil
	}
	names := strings.Split(list, ",")
	for i, name := range names {
		if names[i] = strings.TrimSpace(name); names[i] == "" {
			return nil, refusal.New(refusal.ArgumentInvalid, "environments", fmt.Sprintf("environments %q holds an empty name; separate names with one comma, as in test,production", list))
		}
	}
	return names, nil
}

func checkHandler(validate Validator) mcpsdk.ToolHandlerFor[checkArgs, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, args checkArgs) (*mcpsdk.CallToolResult, any, error) {
		envs, err := environmentNames(args.Environments)
		if err != nil {
			return nil, nil, err
		}
		result, err := Check(ctx, validate, args.Path, envs)
		if err != nil {
			return nil, nil, err
		}
		res, err := jsonResult(result)
		return res, nil, err
	}
}

// --- pacto_schema ---

func schemaTool() *mcpsdk.Tool {
	t := &mcpsdk.Tool{
		Name:        "pacto_schema",
		Annotations: readOnly(false),
		Description: "Returns how to describe a service and an AI agent, the documentation link and the parts " +
			"of the Pacto contract JSON Schema, each with the path that reads it: pass path, a JSON pointer " +
			"such as /properties/service, for that part. " +
			positioning.Tagline + " " +
			"Call this FIRST before creating or editing contracts to understand the format.",
		InputSchema: inputSchema(map[string]property{
			"path": {Type: "string", Description: "A JSON pointer into the contract JSON Schema, such as /properties/service; " +
				"omitted, the answer lists the parts and their paths"},
		}, nil),
	}
	withDetail(t)
	return t
}

type schemaArgs struct {
	Path   string `json:"path"`
	Detail string `json:"detail"`
}

const docsURL = "https://pacto.run/latest/"

// agentGuidance is how to describe an AI agent, inline because an agent
// reads the tool's answer and rarely the page it links.
// The link is written out in full so docs_check (r) resolves it against the site.
const agentGuidance = "An AI agent is a service and uses the same sections. The tools it exposes are an interface " +
	"of type mcp whose ref is a tools/list result; removing a tool is breaking, adding one is non-breaking. " +
	"The model it calls is a dependency: one with a contract is compared by its range, one without is " +
	"external: true with its version, so swapping it is potentially breaking. Its eval suite is a checks entry, " +
	"run by an eval runner that signs its result. See https://pacto.run/latest/contract-reference/#an-agent-is-a-service"

// schemaResult is pacto_schema's answer: the parts of the schema by path
// when the call names none, else the part at path.
type schemaResult struct {
	Description string         `json:"description"`
	Agents      string         `json:"agents"`
	Docs        string         `json:"docs"`
	ID          string         `json:"id"`
	Parts       map[string]int `json:"parts,omitempty"`
	Select      string         `json:"select,omitempty"`
	Path        string         `json:"path,omitempty"`
	Schema      any            `json:"schema,omitempty"`
}

// schemaHandler answers pacto_schema. remote swaps the sentence on the file
// tools for where they run, since an HTTP server does not offer them.
func schemaHandler(remote bool) mcpsdk.ToolHandlerFor[schemaArgs, any] {
	tools := "Use pacto_block_plan with kind service and start scratch to draft a new contract and pacto_edit to " +
		"modify an existing one. Use pacto_check to validate and get improvement suggestions."
	if remote {
		tools = remoteAuthoringSentence
	}
	var doc map[string]any
	_ = json.Unmarshal(validation.SchemaBytes(), &doc) // the embedded schema always decodes (pkg/validation)
	return func(_ context.Context, _ *mcpsdk.CallToolRequest, a schemaArgs) (*mcpsdk.CallToolResult, any, error) {
		result := schemaResult{
			Description: positioning.Tagline + " " +
				"A pacto.yaml file describes one service: who owns it (service.owner.team, a bare team name such as billing), " +
				"its interfaces, the services it calls and the versions of each it accepts, its configuration, " +
				"workload and state semantics, health and policies. The publish section is opt-in and only pacto publish reads it. " +
				"Only what you want to pin is required: an empty pacto.yaml is valid, Pacto names the service from its folder, " +
				"and a dependency with compatibility: unknown is never counted as compatible. " +
				tools,
			Agents: agentGuidance,
			Docs:   docsURL,
			ID:     fmt.Sprint(doc["$id"]),
		}
		if a.Path == "" {
			result.Parts = schemaParts(doc)
			result.Select = "the whole schema is over this answer's budget: " +
				"call pacto_schema again with path set to the part you need"
		} else {
			part, err := schemaAt(doc, a.Path)
			if err != nil {
				return nil, nil, err
			}
			result.Path, result.Schema = a.Path, part
		}
		res, err := jsonResult(result)
		return res, nil, err
	}
}

// schemaParts are the paths of the schema's parts with the bytes each
// holds: every section under properties and every other top-level object or
// list, so a read by path reaches every part.
func schemaParts(doc map[string]any) map[string]int {
	parts := map[string]int{}
	for k, v := range doc {
		switch v.(type) {
		case map[string]any, []any:
			if k != "properties" {
				parts["/"+pointerToken(k)] = jsonSize(v)
			}
		}
	}
	props, _ := doc["properties"].(map[string]any)
	for k, v := range props {
		parts["/properties/"+pointerToken(k)] = jsonSize(v)
	}
	return parts
}

func jsonSize(v any) int {
	b, _ := json.Marshal(v) //nolint:errchkjson // decoded JSON always re-encodes
	return len(b)
}

// pointerToken escapes a key as a JSON pointer token (RFC 6901).
func pointerToken(k string) string {
	return strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1")
}

// schemaAt is the part of doc at the JSON pointer path. A path that names
// nothing is ArgumentInvalid, with the keys the deepest part it reached
// holds as the closest.
func schemaAt(doc map[string]any, path string) (any, error) {
	if !strings.HasPrefix(path, "/") {
		return nil, refusal.New(refusal.ArgumentInvalid, "path",
			"path is a JSON pointer and starts with /, such as /properties/service")
	}
	var at any = doc
	for _, raw := range strings.Split(path[1:], "/") {
		tok := strings.ReplaceAll(strings.ReplaceAll(raw, "~1", "/"), "~0", "~")
		next, ok := schemaChild(at, tok)
		if !ok {
			return nil, refusal.New(refusal.ArgumentInvalid, "path", "the schema has no part at "+path).
				WithClosest(schemaKeys(at))
		}
		at = next
	}
	return at, nil
}

// schemaChild is the child tok names of a JSON object or list.
func schemaChild(v any, tok string) (any, bool) {
	switch v := v.(type) {
	case map[string]any:
		c, ok := v[tok]
		return c, ok
	case []any:
		i, err := strconv.Atoi(tok)
		if err != nil || i < 0 || i >= len(v) {
			return nil, false
		}
		return v[i], true
	}
	return nil, false
}

// schemaKeys names the children of v a path may go on with.
func schemaKeys(v any) string {
	switch v := v.(type) {
	case map[string]any:
		return strings.Join(slices.Sorted(maps.Keys(v)), ", ")
	case []any:
		return fmt.Sprintf("0 to %d", len(v)-1)
	}
	return "none: the part is a value"
}

// --- schema helpers ---

// jsonKind is "array" or "object" for a string property that holds that
// JSON value, as its description says, else "".
func jsonKind(p property) string {
	switch {
	case p.Type != "string":
		return ""
	case strings.HasPrefix(p.Description, "JSON array"):
		return "array"
	case strings.HasPrefix(p.Description, "JSON object"):
		return "object"
	}
	return ""
}

// jsonArg is a JSON argument as it was sent: the value itself, or a string
// that holds it, kept as the JSON text unmarshalFields decodes.
type jsonArg string

// UnmarshalJSON keeps a string's contents, and any other value as its JSON.
func (a *jsonArg) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*a = jsonArg(s)
		return nil
	}
	*a = jsonArg(b)
	return nil
}

type property struct {
	Type        string
	Description string
	Enum        []string // optional: closed set of allowed string values
	Items       string   // with Type array: the type of each item
	Pattern     string   // optional: the regular expression a string value matches
}

// inputSchema builds the tool's declared JSON Schema. It is the schema the SDK
// validates every incoming call against, so a property's declared type and enum
// are enforced rather than advisory.
func inputSchema(props map[string]property, required []string) map[string]any {
	isRequired := make(map[string]bool, len(required))
	for _, name := range required {
		isRequired[name] = true
	}
	propMap := make(map[string]any, len(props))
	for name, p := range props {
		entry := map[string]any{
			"type":        any(p.Type),
			"description": p.Description,
		}
		// A JSON argument takes the value itself or a string holding it
		// (cold test r12 C24): one rule, read from the description every
		// such argument opens with, and decoded by jsonArg.
		types := []string{p.Type}
		if kind := jsonKind(p); kind != "" {
			types = []string{kind, "string"}
			entry["type"] = types
		}
		// An LLM caller routinely sends an explicit null for an optional
		// argument it is not using. Rejecting that fails the whole call over the
		// one argument the caller said it did not want — the edit it did ask for
		// never happens — so for an optional argument null is declared valid and
		// decodes to the same zero value an omitted argument does. A required
		// argument keeps rejecting null: there "not provided" is the error.
		optional := !isRequired[name]
		if optional {
			entry["type"] = append(types, "null")
		}
		if p.Items != "" {
			entry["items"] = map[string]any{"type": p.Items}
		}
		if p.Pattern != "" {
			entry["pattern"] = p.Pattern
		}
		if len(p.Enum) > 0 {
			vals := make([]any, 0, len(p.Enum)+1)
			for _, v := range p.Enum {
				vals = append(vals, v)
			}
			if optional {
				vals = append(vals, nil)
			}
			entry["enum"] = vals
		}
		propMap[name] = entry
	}
	schema := map[string]any{
		"type":       "object",
		"properties": propMap,
	}
	// An argument nobody declared is a mistake, most often a misremembered name.
	// Accepting it silently drops it and answers as if the caller had never asked
	// for it. A tool that declares no properties has no name to misremember, and
	// real clients send a dummy argument to zero-argument tools, so closing it
	// there rejects every call and buys nothing.
	if len(propMap) > 0 {
		schema["additionalProperties"] = false
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}
