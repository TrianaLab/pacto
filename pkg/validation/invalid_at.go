package validation

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// InvalidAt is the one sentence every surface says an error of the
// contract name in: the plan's refusal, the status's contract part and the
// attention item (cold test 11 B2), so the review, the gate and the status
// read the same field and message.
func InvalidAt(name, path, message string) string {
	return "the contract " + name + " is not valid at " + path + ": " + message
}

var cfgAt = regexp.MustCompile(`^configurations\[(\d+)\](?:\.values\.(.+))?`)

// FieldOf is the block and field an error is about, "<configuration>.<key>"
// (or the configuration alone), so a person's editor opens that block with
// the field selected; "" when the error names no configuration. It reads
// the contract path (configurations[i].values.<key>) and, for a value an
// environment sets, the subject of its message ("environment prod:
// db.storageGB", see TierNotTunableField).
func FieldOf(c *contract.Contract, path, message string) string {
	if m := cfgAt.FindStringSubmatch(path); m != nil && c != nil {
		if i, _ := strconv.Atoi(m[1]); i < len(c.Configurations) {
			return strings.TrimSuffix(c.Configurations[i].Name+"."+m[2], ".")
		}
	}
	subject, _, _ := strings.Cut(message, " ")
	if strings.HasPrefix(message, "environment ") {
		_, subject, _ = strings.Cut(message, ": ")
		subject, _, _ = strings.Cut(subject, " ")
	}
	if c != nil {
		for _, cfg := range c.Configurations {
			if subject == cfg.Name || strings.HasPrefix(subject, cfg.Name+".") {
				return subject
			}
		}
	}
	return ""
}
