package refusal

import (
	"regexp"
	"strings"
)

// Redacted is what a value that reads as a credential becomes in every
// refusal, note, next step and audit record (unified audit RC61).
const Redacted = "<redacted>"

// secretWord is a key or field name that holds a credential. A key that
// names where a credential lives (secretName, tokenRef, secretKeyRef) does
// not end in one, so it keeps its value.
const secretWord = `(?:password|passwd|pwd|secret|token|api[_-]?key|apikey|private[_-]?key|access[_-]?key|client[_-]?secret|credentials?)`

// Unbounded repeats only: a counted repeat compiles to hundreds of
// instructions in the WASM demo's worker (pkg/contract TestEveryPatternStaysShallow).
var (
	// secretShapes are values that read as a credential whatever key holds
	// them: issuer-documented token prefixes, JWTs, private keys and the
	// password of a URL.
	secretShapes = regexp.MustCompile(`\b(?:` +
		`(?:sk|rk)_(?:live|test)_[A-Za-z0-9]+|whsec_[A-Za-z0-9]+|` + // Stripe
		`(?:AKIA|ASIA|ABIA|ACCA)[A-Z2-7]{16}|` + // AWS access key id
		`AIza[0-9A-Za-z_-]{30}[0-9A-Za-z_-]*|` + // Google Cloud API key
		`(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{30}[A-Za-z0-9]*|github_pat_[A-Za-z0-9_]+|` + // GitHub
		`glpat-[A-Za-z0-9_-]{16}[A-Za-z0-9_-]*|` + // GitLab
		`xox[abposr]-[0-9A-Za-z-]{8}[0-9A-Za-z-]*|` + // Slack
		`eyJ[A-Za-z0-9_-]+\.eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+` + // JWT
		`)`)
	privateKey = regexp.MustCompile(`-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY(?: BLOCK)?-----(?:[^-]|-[^-])*(?:-----END [A-Z0-9 ]*-----)?`)
	bearer     = regexp.MustCompile(`(?i)\b(bearer\s+)[A-Za-z0-9._~+/-]{16,}=*`)
	urlSecret  = regexp.MustCompile(`\b([a-zA-Z][a-zA-Z0-9+.-]*://[^\s:/@"'<>{}]+:)[^\s/@"'<>]+@`)
	// keyed is a value a secret-named key holds: "password":"x" in JSON
	// (a corrected call's arguments) and password=x (a --set flag).
	keyedJSON = regexp.MustCompile(`(?i)("[A-Za-z0-9_.-]*` + secretWord + `s?"\s*:\s*")((?:[^"\\]|\\.)*)"`)
	keyedFlag = regexp.MustCompile(`(?i)(\b[A-Za-z0-9_.-]*` + secretWord + `s?=)([^\s"',;&}\]]+)`)
	// namedPair is the value of a {name, value} entry whose name is a
	// credential's (an environment entry STRIPE_KEY), either order.
	namedPair = regexp.MustCompile(`(?i)("name"\s*:\s*"[A-Za-z0-9_.-]*(?:` + secretWord + `|_KEY)"[^{}]*?"value"\s*:\s*")((?:[^"\\]|\\.)*)"`)
	pairNamed = regexp.MustCompile(`(?i)("value"\s*:\s*")((?:[^"\\]|\\.)*)("[^{}]*?"name"\s*:\s*"[A-Za-z0-9_.-]*(?:` + secretWord + `|_KEY)")`)
)

// placeholder reports whether v is where a value goes, not one: <value>,
// ${VAR}, empty or already redacted.
func placeholder(v string) bool {
	return v == "" || strings.HasPrefix(v, "<") || strings.HasPrefix(v, "${") || strings.HasPrefix(v, "$(")
}

// Redact is s with every value that reads as a credential replaced by
// Redacted: a token of a documented shape, a private key, a bearer token,
// a URL's password, the value of a secret-named key (JSON or key=value)
// and the value of a {name, value} entry named for a credential. It is the
// one redactor every refusal, note, next step and audit record passes its
// echoed arguments through (unified audit RC61). A key naming where a
// credential lives (secretName, tokenRef) keeps its value.
func Redact(s string) string {
	if s == "" {
		return s
	}
	s = privateKey.ReplaceAllString(s, Redacted)
	s = secretShapes.ReplaceAllString(s, Redacted)
	s = bearer.ReplaceAllString(s, "${1}"+Redacted)
	s = urlSecret.ReplaceAllString(s, "${1}"+Redacted+"@")
	s = keyedJSON.ReplaceAllStringFunc(s, func(m string) string {
		sub := keyedJSON.FindStringSubmatch(m)
		if placeholder(sub[2]) {
			return m
		}
		return sub[1] + Redacted + `"`
	})
	s = keyedFlag.ReplaceAllStringFunc(s, func(m string) string {
		sub := keyedFlag.FindStringSubmatch(m)
		if placeholder(sub[2]) {
			return m
		}
		return sub[1] + Redacted
	})
	s = namedPair.ReplaceAllStringFunc(s, func(m string) string {
		sub := namedPair.FindStringSubmatch(m)
		if placeholder(sub[2]) {
			return m
		}
		return sub[1] + Redacted + `"`
	})
	return pairNamed.ReplaceAllStringFunc(s, func(m string) string {
		sub := pairNamed.FindStringSubmatch(m)
		if placeholder(sub[2]) {
			return m
		}
		return `"value":"` + Redacted + sub[3]
	})
}

// Redacted is r with every text it renders passed through Redact.
func (r Refusal) Redacted() Refusal {
	r.Subject, r.Path, r.Message = Redact(r.Subject), Redact(r.Path), Redact(r.Message)
	r.Closest, r.CLI, r.MCP, r.bare = Redact(r.Closest), Redact(r.CLI), Redact(r.MCP), Redact(r.bare)
	r.Agent = AgentStep(r.CLI)
	return r
}
