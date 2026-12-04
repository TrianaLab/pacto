package fleet

// How completely a service's error budgets were read (ServiceErrorBudgets.Read).
const (
	BudgetsRead    = "read"
	BudgetsPartial = "partial"
	BudgetsHidden  = "hidden"
	BudgetsNotRead = "not-read"
)

// ServiceErrorBudgets is what the delivery promoter last read of a service's
// error budget on each Stage the caller may read (status.errorBudget), read
// as the caller only when asked: an answer it could not read says why,
// never an empty list.
type ServiceErrorBudgets struct {
	Read       string             `json:"read" enum:"read,partial,hidden,not-read" doc:"read, partial (some namespaces or Stages could not be read), hidden (you may not list Stages) or not-read (no cluster to read delivery from)"`
	Reason     string             `json:"reason,omitempty" doc:"Why the budgets are partial, hidden or not read"`
	Unreadable []string           `json:"unreadable,omitempty" doc:"What could not be read, each with why"`
	Items      []StageErrorBudget `json:"items" doc:"One per Stage of the service, by environment then Stage"`
}

// StageErrorBudget is one Stage's error budget as the promoter last read it.
// A Stage the promoter reads no budget for is unknown with why, never full.
type StageErrorBudget struct {
	Environment  string `json:"environment"`
	Stage        string `json:"stage" doc:"The Stage, namespace/name (cluster/namespace/name when read from another cluster)"`
	Remaining    *int   `json:"remaining,omitempty" doc:"Percent left, rounded down; below 0 overspent; absent when unknown"`
	Completeness string `json:"completeness" enum:"complete,unknown" doc:"complete when a source answered"`
	Provenance   string `json:"provenance" enum:"observed" doc:"observed: what the source measured"`
	Source       string `json:"source,omitempty" doc:"The provider that answered"`
	SourceType   string `json:"sourceType,omitempty" enum:"prometheus,grafana,openslo,mira"`
	Query        string `json:"query,omitempty" doc:"What the source was asked"`
	AsOf         string `json:"asOf,omitempty" doc:"When it was read (RFC 3339)"`
	Why          string `json:"why,omitempty" doc:"Why it is unknown"`
}
