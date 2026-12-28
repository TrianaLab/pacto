package block

import (
	"strconv"

	"github.com/trianalab/pacto/v5/pkg/k8sname"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// MaxInlineInterfaces is the most interfaces a start names inline.
const MaxInlineInterfaces = 32

// InlineProtocols are the protocols an inline interface takes, each with
// the interface type its blank spec is written as.
var InlineProtocols = map[string]string{"http": "openapi", "grpc": "grpc"}

// CheckInterfaces refuses the inline interfaces at field that are too many,
// unnamed or named twice (a lower-case label each), on a port outside 1 to
// 65535 or with a protocol other than http or grpc.
func CheckInterfaces(field string, ifaces []InlineInterface) error {
	if len(ifaces) > MaxInlineInterfaces {
		return refusal.New(refusal.ArgumentInvalid, field, "a start names at most "+words.Count(MaxInlineInterfaces, "interface", "interfaces")+"")
	}
	seen := map[string]bool{}
	for i, f := range ifaces {
		at := field + "[" + strconv.Itoa(i) + "]"
		switch {
		case !k8sname.Label(f.Name) || seen[f.Name]:
			return refusal.New(refusal.ArgumentInvalid, at+".name", "each interface has its own name: lower-case letters, digits and dashes, such as api")
		case f.Port < 1 || f.Port > 65535:
			return refusal.New(refusal.ArgumentInvalid, at+".port", "an interface's port is 1 to 65535")
		case InlineProtocols[f.Protocol] == "":
			return refusal.New(refusal.ArgumentInvalid, at+".protocol", "an interface's protocol is http or grpc")
		}
		seen[f.Name] = true
	}
	return nil
}
