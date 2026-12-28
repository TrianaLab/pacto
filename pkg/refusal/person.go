package refusal

import "slices"

// The dashboard places a person's next step leads to (Person.Page). A
// client draws each as its own address; the code never picks one.
const (
	PageConnect        = "connect"         // connect a registry
	PageSources        = "sources"         // the data sources
	PageSettings       = "settings"        // Settings, searched for Person.Find
	PageCatalog        = "catalog"         // the blocks in Build
	PageSecurity       = "security"        // the vulnerabilities
	PageDelivery       = "delivery"        // the decisions
	PageServiceChanges = "service-changes" // who the refused service's change breaks
	PageTeam           = "team"            // the services by team, to ask the owning one
	PageHome           = "home"            // search
)

// Person is what a person reads in the dashboard for a refusal of one
// code (R15-fields): the cause in plain words and the next step they take
// there, with no command, key or code. Step may hold {field}, the field
// the refusal's path names in words. Page is where Step leads (a Page*
// constant, "" for nowhere), Find what Settings is searched for, and Role
// marks a refusal of the person's role, never of the change (the
// dashboard offers Ask for access).
type Person struct {
	Code  Code   `json:"code"`
	Cause string `json:"cause"`
	Step  string `json:"step"`
	Page  string `json:"page,omitempty" enum:"connect,sources,settings,catalog,security,delivery,service-changes,team,home"`
	Find  string `json:"find,omitempty"`
	Role  bool   `json:"role,omitempty"`
}

var (
	interfaceBreaks = Person{Cause: "The interface changed in a way its callers do not accept.", Step: "See who it breaks", Page: PageServiceChanges}
	notFound        = Person{Cause: "Pacto cannot find what this names.", Step: "Check the name, or search for it", Page: PageHome}
	vulnerable      = Person{Cause: "A known vulnerability stops this version.", Step: "Open the vulnerabilities", Page: PageSecurity}
	roleRefused     = Person{Cause: "Your role may not do this here.", Step: "Ask for access", Page: PageTeam, Role: true}
	signInAgain     = Person{Cause: "This step needs you to sign in again.", Step: "Sign in again, then retry"}
)

// persons are the codes a person reads in words of their own; any other
// code reads by its refusal's message.
var persons = map[Code]Person{
	NoRegistry:                   {Cause: "This dashboard has no registry to publish to.", Step: "Connect a registry", Page: PageConnect},
	RegistryUnreadable:           {Cause: "Pacto could not read the registry.", Step: "Check the data sources", Page: PageSources},
	ParameterRequired:            {Cause: "A required field is empty.", Step: "Fill in {field}"},
	HostNotAllowed:               {Cause: "This host is not on the list of hosts Pacto may connect to.", Step: "Use an allowed host, or ask a person on team platform to add this one to the allowed hosts in Settings", Page: PageSettings, Find: "allowed hosts"},
	HostHeld:                     {Cause: "Another service or environment already serves this host on the same cluster.", Step: "Use another host, or release it where it is served now: the message names that service and environment, your own included"},
	NameTaken:                    {Cause: "Something already has this name.", Step: "Choose another name"},
	TemplateNotFound:             {Cause: "The golden path names a template Pacto cannot find.", Step: "Open the golden paths in Build", Page: PageCatalog},
	AdapterNotConformant:         {Cause: "The adapter does not provide everything its interface asks for.", Step: "Open the adapters in Build", Page: PageCatalog},
	InterfaceInvalid:             interfaceBreaks,
	BlockPublisherNotTrusted:     {Cause: "Pacto does not trust the publisher of this block yet.", Step: "Add a trusted publisher in Settings (a person approves it), then plan again", Page: PageSettings, Find: "publishers"},
	ScanTooOld:                   {Cause: "The last vulnerability scan is too old to rely on.", Step: "Scan again from CI"},
	VulnerabilityBlocksPromotion: vulnerable,
	VulnerabilityUnknown:         vulnerable,
	ErrorBudgetLow:               {Cause: "The error budget is below the minimum this step asks for.", Step: "A person may still approve it: open the decisions", Page: PageDelivery},
	PlanStale:                    {Cause: "The plan changed after you reviewed it.", Step: "Review the new plan, then confirm again"},
	IntentRequired:               {Cause: "This change needs a reviewed plan first.", Step: "Review the plan, then confirm"},
	FreshLoginRequired:           {Cause: "The Stage asks for a fresh sign-in to decide.", Step: "Sign in again, then retry"},
	LoginRequired:                signInAgain,
	DraftNotOffered:              {Cause: "This dashboard saves no draft of it: a person of the owning team accepts it with their own sign-in.", Step: "Ask the owning team", Page: PageTeam},
	NotYourTeam:                  {Cause: "Only a person in one of the teams it is asked of may decide it.", Step: "Ask for access", Page: PageTeam, Role: true},
	AgentsMayNotApprove:          {Cause: "You are an agent: you may prepare this decision, and a person decides it.", Step: "Ask a person to decide it"},
	OwnChange:                    {Cause: "You proposed it, so you may not decide it.", Step: "You can withdraw it"},
	NoApprovalRights:             {Cause: "You may not create approvals in this namespace.", Step: "Ask for access", Page: PageTeam, Role: true},
	PolicyUnknown:                {Cause: "Pacto could not read the published identity policy, so it offers no decision.", Step: "Check the data sources", Page: PageSources},
	DecisionsNotServed:           {Cause: "This session may not decide.", Step: "Ask for access", Page: PageTeam, Role: true},
	StagePaused:                  {Cause: "Nobody decides it while its Stage is paused: nothing applies there until Pacto reads the Stage again.", Step: "Decide it once the Stage runs again"},
	NotAllowed:                   roleRefused,
	NotFound:                     notFound,
	WorkloadNotFound:             notFound,
	DraftNotFound:                notFound,
	ExceptionNotFound:            notFound,
	ProducerNotFound:             notFound,
	LifecycleNotFound:            notFound,
}

// PersonOf is the words a person reads for a refusal of code c; false when
// c has none of its own.
func PersonOf(c Code) (Person, bool) {
	p, ok := persons[c]
	p.Code = c
	return p, ok
}

// Persons are the person's words of every code that has them, in catalog
// order: the dashboard serves them once (GET /api/refusals) and MCP in
// pacto://refusals.
func Persons() []Person {
	var out []Person
	for _, e := range catalog {
		if p, ok := PersonOf(e.Code); ok {
			out = append(out, p)
		}
	}
	return slices.Clip(out)
}
