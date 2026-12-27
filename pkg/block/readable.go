package block

import (
	"encoding/json"
	"path"
	"regexp"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// pinnedRefRE finds a block reference pinned by digest in a note's words:
// oci://host/path/name:version@sha256:hex, the scheme optional.
var pinnedRefRE = regexp.MustCompile(`(?:oci://)?[a-z0-9.-]+(?::[0-9]+)?(?:/[a-z0-9._-]+)+:([A-Za-z0-9._+-]+)@sha256:[0-9a-f]{64}`)

// Readable is n in words a person reads (cold test r14 C15), the one rule
// every surface's plan notes follow: a reference pinned by digest reads as
// its block's name and version, such as aws-rds 1.1.0, and a next step that
// is a CLI command moves to Command, so Next holds an action or nothing.
func Readable(n Note) Note {
	n = n.Redacted()
	n.Message = pinnedRefRE.ReplaceAllStringFunc(n.Message, displayRef)
	if strings.HasPrefix(n.Next, "pacto ") {
		n.Command, n.Next = n.Next, ""
	}
	n.Person = refusal.PersonSentence(n.Code, n.Message)
	return n
}

// Redacted is n with every text it renders passed through the one
// redactor (refusal.Redact, unified audit RC61).
func (n Note) Redacted() Note {
	n.Path, n.Message, n.Next = refusal.Redact(n.Path), refusal.Redact(n.Message), refusal.Redact(n.Next)
	n.Command, n.Person = refusal.Redact(n.Command), refusal.Redact(n.Person)
	n.Agent = refusal.AgentStep(n.Command) // every rendered note carries the agent's form beside the person's (unified audit R6-17)
	n.Warning = refusal.WarningNote(n.Code)
	return n
}

// noteJSON is Note's JSON shape with no methods.
type noteJSON Note

// MarshalJSON writes n redacted, so no surface that serializes a note
// echoes a credential the caller passed.
func (n Note) MarshalJSON() ([]byte, error) { return json.Marshal(noteJSON(n.Redacted())) }

// displayRef is the pinned reference ref as its name and version.
func displayRef(ref string) string {
	r := ParseRef(strings.TrimPrefix(ref, "oci://"))
	return path.Base(r.Repo) + " " + r.Version
}

// Touches reports whether change c sets the document path at, or a path
// above or below it: a change with no paths set (a start, an accept) is
// the whole document and touches every path.
func Touches(c Change, at string) bool {
	if c.Edit == nil || len(c.Edit.Set) == 0 || at == "" {
		return true
	}
	for k := range c.Edit.Set {
		if k == at || strings.HasPrefix(k, at+".") || strings.HasPrefix(at, k+".") {
			return true
		}
	}
	return false
}
