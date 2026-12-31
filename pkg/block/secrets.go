package block

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// SecretExceptionsFile is the file of a block that lists the findings a
// person accepted as false positives: each by file, fingerprint, last day
// and reason. It is part of the signed artifact, so every exception is
// published, reviewed and audited with the block it covers.
const SecretExceptionsFile = "secret-exceptions.yaml"

// MaxSecretExceptionDays is how far ahead a secret exception may end.
const MaxSecretExceptionDays = 30

// The bounds of one scan: the bytes read from one file or archive member,
// the bytes expanded from every archive of one block, and how deep an
// archive inside an archive is opened.
const (
	maxScanFile     = 8 << 20
	maxScanExpanded = 32 << 20
	maxScanDepth    = 3
)

// SecretFinding is one credential the scan found: the file (an archive
// member as archive!member), the line, the detector and the fingerprint
// that names the value without carrying it. Exception is the person's
// exception that covers it and ApprovedBy that person, nil for none;
// Unapproved says an exception names it but no person the installation
// trusts to approve signed the artifact, so it covers nothing.
type SecretFinding struct {
	File, Detector, Fingerprint string
	Line                        int
	Exception                   *SecretException
	ApprovedBy                  string
	Unapproved                  bool
}

// SecretApprover answers who approved the exceptions an artifact carries:
// a person identity the installation trusts to approve, whose signature
// on the artifact verified; "" for nobody (an agent, a workload, an
// unknown signer or no signature), which leaves every exception covering
// nothing. The scan asks it only when an exception names a finding, so a
// clean artifact costs no signature read. A nil SecretApprover is nobody.
type SecretApprover func() string

// secretApproverKey carries the SecretApprover of the artifact a suite run
// reads (WithSecretApprover).
type secretApproverKey struct{}

// WithSecretApprover is ctx with who approved the exceptions of the block
// a suite run reads: an import judges the block's signature and passes it,
// so suite check 15 honours an exception only a trusted person signed.
func WithSecretApprover(ctx context.Context, a SecretApprover) context.Context {
	return context.WithValue(ctx, secretApproverKey{}, a)
}

// secretApproverOf is the SecretApprover ctx carries, nil for none.
func secretApproverOf(ctx context.Context) SecretApprover {
	a, _ := ctx.Value(secretApproverKey{}).(SecretApprover)
	return a
}

// SecretException is one false positive a person accepted: the file and
// fingerprint it covers, the last day it covers (YYYY-MM-DD, at most
// MaxSecretExceptionDays ahead) and why.
type SecretException struct {
	File        string `yaml:"file" json:"file"`
	Fingerprint string `yaml:"fingerprint" json:"fingerprint"`
	Until       string `yaml:"until" json:"until"`
	Reason      string `yaml:"reason" json:"reason"`
}

// secretDetector is one shape a credential takes: the pattern, the
// submatch that is the value (0 the whole match), the least Shannon
// entropy per character the value must carry (0 for none), and whether
// the file must read as a kubeconfig.
type secretDetector struct {
	name       string
	re         *regexp.Regexp
	group      int
	entropy    float64
	kubeconfig bool
}

// secretNamed is a key or field name that holds a credential.
const secretNamed = `(?:password|passwd|secret|token|api[_-]?key|apikey|private[_-]?key|access[_-]?key|client[_-]?secret|credentials?)`

// secretDetectors is the one detector list. The token prefixes follow the
// formats their issuers document (AWS, Google Cloud, Azure, GitHub, GitLab,
// Slack); no third-party list is vendored.
var secretDetectors = []secretDetector{
	{name: "private-key", group: 1,
		re: regexp.MustCompile(`-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY(?: BLOCK)?-----(?:\s|\\n)*(?:[A-Za-z-]+:[^\n\\]*(?:\s|\\n)+)*([A-Za-z0-9+/=]{32,})`)},
	{name: "aws-access-key-id", group: 1, re: regexp.MustCompile(`\b((?:AKIA|ASIA|ABIA|ACCA)[A-Z2-7]{16})\b`)},
	{name: "aws-secret-access-key", group: 1, entropy: 4,
		re: regexp.MustCompile(`(?i)aws[a-z0-9_.-]{0,24}?(?:secret|sk)[a-z0-9_.-]*["']?\s*[:=]\s*["']?([A-Za-z0-9/+]{40})(?:[^A-Za-z0-9/+]|$)`)},
	{name: "gcp-api-key", group: 1, re: regexp.MustCompile(`\b(AIza[0-9A-Za-z_-]{35})(?:[^0-9A-Za-z_-]|$)`)},
	{name: "azure-storage-key", group: 1, re: regexp.MustCompile(`(?i)(?:AccountKey|SharedAccessKey)=([A-Za-z0-9+/]{43,86}={0,2})`)},
	{name: "azure-client-secret", group: 1, re: regexp.MustCompile(`(?:^|[^A-Za-z0-9_~.-])([A-Za-z0-9_~.]{3}[0-9]Q~[A-Za-z0-9_~.-]{31,34})(?:[^A-Za-z0-9_~.-]|$)`)},
	{name: "github-token", group: 1, re: regexp.MustCompile(`\b((?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{36}|github_pat_[A-Za-z0-9_]{82})\b`)},
	{name: "gitlab-token", group: 1, re: regexp.MustCompile(`\b(glpat-[A-Za-z0-9_-]{20,})`)},
	{name: "slack-token", group: 1, re: regexp.MustCompile(`\b(xox[abposr]-[0-9A-Za-z-]{10,})`)},
	{name: "slack-webhook", group: 1, re: regexp.MustCompile(`/services/(T[A-Z0-9]{6,}/B[A-Z0-9]{6,}/[A-Za-z0-9]{20,})`)}, // a Slack webhook path, on any host that relays it
	{name: "jwt", group: 1, re: regexp.MustCompile(`\b(eyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{16,})`)},
	{name: "bearer-token", group: 1, entropy: 3.5, re: regexp.MustCompile(`(?i)\bbearer\s+([A-Za-z0-9._~+/-]{20,}=*)`)},
	{name: "kubeconfig-credential", group: 1, kubeconfig: true,
		re: regexp.MustCompile(`(?m)^\s*(?:client-key-data|token|password|client-secret):\s*["']?([^\s"'#]{8,})`)},
	{name: "kubeconfig-credential", group: 1, re: regexp.MustCompile(`client-key-data:\s*["']?([A-Za-z0-9+/=]{20,})`)},
	{name: "connection-string-password", group: 1,
		// unbounded repeats: a counted one compiles to hundreds of instructions at init in the WASM demo's WebKit worker
		// (pkg/contract TestEveryPatternStaysShallow), and RE2 matches in linear time whatever the length
		re: regexp.MustCompile(`\b[a-zA-Z][a-zA-Z0-9+.-]*://[^\s:/@"'<>{}]+:([^\s/@"'<>]+)@[^\s"'<>]+`)},
	{name: "connection-string-password", group: 1,
		re: regexp.MustCompile(`(?i)\b(?:server|data source|host)=[^;\n]+;[^\n]*?\b(?:password|pwd)=([^;"'\s]+)`)},
	{name: "env-secret", group: 1, entropy: 3,
		re: regexp.MustCompile(`(?m)^[ \t]*(?:export[ \t]+)?[A-Z][A-Z0-9_]*(?:PASSWORD|PASSWD|SECRET|TOKEN|API_KEY|APIKEY|ACCESS_KEY|PRIVATE_KEY|CREDENTIALS?)[ \t]*=[ \t]*["']?([^\s"'#]{8,})`)},
	{name: "high-entropy-secret-field", group: 1, entropy: 3.5,
		re: regexp.MustCompile(`(?i)["']?[a-z0-9_.-]*` + secretNamed + `["']?\s*[:=]\s*["']?([A-Za-z0-9+/=_.~!@#%^&*-]{16,})`)},
}

// codeReference is a value that names code, not a credential: a dotted
// identifier (block.getByTestId, evidence.trust.existingSecret).
var codeReference = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)+$`)

// ociReference says the match from start, whose value ends at end, is an
// OCI reference (oci://repo:tag@digest), which reads like credentials in
// a URL and carries none.
func ociReference(data []byte, start, end int) bool {
	return bytes.HasPrefix(data[start:], []byte("oci://")) || bytes.HasPrefix(data[end:], []byte("@sha256:")) || bytes.HasPrefix(data[end:], []byte("@digest"))
}

// kubeconfigShape says a file reads as a kubeconfig.
var kubeconfigShape = regexp.MustCompile(`(?m)^kind:\s*["']?Config["']?\s*$`)

// secretPlaceholders are the values documentation writes where a credential goes.
var secretPlaceholders = []string{"password", "passwd", "pass", "secret", "changeme", "example", "redacted", "none", "null", "token"}

// secretPlaceholder says v is where a credential goes, not one: a reference to a
// variable or template, a path, a repeated mask character or a word
// documentation writes in its place.
func secretPlaceholder(v string) bool {
	switch {
	case v == "", strings.ContainsAny(v[:1], "$<{%(/[*"), strings.Contains(v, "${"), strings.Contains(v, "$("), strings.Contains(v, "{{"), strings.HasPrefix(v, "./"):
		return true
	case strings.Trim(v, "*xX.-_") == "", strings.HasSuffix(v, "EXAMPLE"): // AKIA…EXAMPLE is AWS's own documented placeholder
		return true
	}
	return slices.Contains(secretPlaceholders, strings.ToLower(v))
}

// entropy is v's Shannon entropy in bits per character.
func entropy(v string) float64 {
	counts := map[rune]float64{}
	for _, r := range v {
		counts[r]++
	}
	n, h := float64(len([]rune(v))), 0.0
	for _, c := range counts {
		p := c / n
		h -= p * math.Log2(p)
	}
	return h
}

// mixed says v carries a digit, or both cases: an identifier written in
// lower case with dashes (a Secret's name) is not a credential.
func mixed(v string) bool {
	var digit, upper, lower bool
	for _, r := range v {
		digit, upper, lower = digit || unicode.IsDigit(r), upper || unicode.IsUpper(r), lower || unicode.IsLower(r)
	}
	return digit || upper && lower
}

// SecretFingerprint names a value without carrying it: the first 12 hex
// characters of its SHA-256.
func SecretFingerprint(v string) string {
	sum := sha256.Sum256([]byte(v))
	return "sha256:" + hex.EncodeToString(sum[:])[:12]
}

// ScanSecrets is every credential files carry, judged at now: archives
// (tar, gzip, zip) are opened, SBOMs and binary files are skipped, and a
// finding a valid exception of the block's SecretExceptionsFile names
// carries it only when approve names the person who signed it; with no
// approver the finding is Unapproved and refused. The findings never carry
// a value, only its fingerprint.
func ScanSecrets(files map[string][]byte, now time.Time, approve SecretApprover) []SecretFinding {
	exceptions := readSecretExceptions(files[SecretExceptionsFile], now)
	budget := maxScanExpanded
	var out []SecretFinding
	for _, name := range slices.Sorted(maps.Keys(files)) {
		out = append(out, scanFile(name, files[name], 0, &budget)...)
	}
	asked, who := false, ""
	for i, f := range out {
		for _, x := range exceptions {
			if x.File != f.File || x.Fingerprint != f.Fingerprint {
				continue
			}
			if !asked {
				asked = true
				if approve != nil {
					who = approve()
				}
			}
			if who == "" {
				out[i].Unapproved = true
				break
			}
			out[i].Exception, out[i].ApprovedBy = &x, who
			break
		}
	}
	return out
}

// SecretsIn is the first SecretInBlock refusal for a credential the
// files of fsys carry that no exception approve vouches for covers, judged
// now; nil when there is none. A file that cannot be read is the reader's
// error to give: what was read is scanned.
func SecretsIn(fsys fs.FS, approve SecretApprover) *refusal.Refusal {
	files, _ := FilesOf(fsys)
	return RefuseSecrets(ScanSecrets(files, time.Now(), approve))
}

// FilesOf is every regular file of fsys by its path, nil for a nil fsys.
func FilesOf(fsys fs.FS) (map[string][]byte, error) {
	if fsys == nil {
		return nil, nil
	}
	files := map[string][]byte{}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		data, err := fs.ReadFile(fsys, p)
		files[p] = data
		return err
	})
	return files, err
}

// RefuseSecrets is the first refusal of found no exception covers, nil
// when every finding is covered: what the operator and a reader of a
// signed declaration answer.
func RefuseSecrets(found []SecretFinding) *refusal.Refusal {
	if refused, _ := SecretRefusals(found); len(refused) > 0 {
		return &refused[0]
	}
	return nil
}

// SecretRefusals is SecretInBlock for each finding no exception covers,
// naming the file, line, detector and fingerprint, never the value; and a
// note for each one a person's exception covers, which only a person
// publishes.
func SecretRefusals(found []SecretFinding) ([]refusal.Refusal, []Note) {
	var refused []refusal.Refusal
	var notes []Note
	for _, f := range found {
		where := fmt.Sprintf("%s:%d", f.File, f.Line)
		if x := f.Exception; x != nil {
			notes = append(notes, Note{Code: refusal.SecretInBlock, Path: where,
				Message: fmt.Sprintf("%s holds a %s (%s) %s accepted as a false positive until %s: %s", where, f.Detector, f.Fingerprint, f.ApprovedBy, x.Until, x.Reason),
				Next:    "only a person publishes a block an exception covers"})
			continue
		}
		msg := fmt.Sprintf("The path %s holds what reads as a %s (%s): a building block is published to OCI, where anyone who reads the registry reads it", where, f.Detector, f.Fingerprint)
		if f.Unapproved {
			msg += "; an exception names it, but no person the installation trusts to approve signed it, so it covers nothing"
		}
		refused = append(refused, *refusal.New(refusal.SecretInBlock, where, msg))
	}
	return refused, notes
}

// scanFile is the findings of one file, or of every member of an archive.
func scanFile(name string, data []byte, depth int, budget *int) []SecretFinding {
	if sbomFile(name) {
		return nil
	}
	if members, ok := expand(data, depth, budget); ok {
		var out []SecretFinding
		for _, m := range members {
			inner := name
			if m.name != "" { // a gzip stream's one member keeps its name
				inner += "!" + m.name
			}
			out = append(out, scanFile(inner, m.data, depth+1, budget)...)
		}
		return out
	}
	data = data[:min(len(data), maxScanFile)]
	if bytes.IndexByte(data[:min(len(data), 8<<10)], 0) >= 0 {
		return nil // binary
	}
	type key struct {
		line int
		fp   string
	}
	seen := map[key]bool{}
	var out []SecretFinding
	for _, h := range secretHits(data) {
		k := key{bytes.Count(data[:h.start], []byte("\n")) + 1, h.fingerprint}
		if !seen[k] {
			seen[k] = true
			out = append(out, SecretFinding{File: name, Line: k.line, Detector: h.detector, Fingerprint: k.fp})
		}
	}
	return out
}

// secretHit is where one detector found a value in a text, and its
// fingerprint.
type secretHit struct {
	start, end            int
	detector, fingerprint string
}

// secretHits is every value of data a detector reads as a credential.
func secretHits(data []byte) []secretHit {
	kubeconfig := kubeconfigShape.Match(data)
	var out []secretHit
	for _, d := range secretDetectors {
		if d.kubeconfig && !kubeconfig {
			continue
		}
		for _, m := range d.re.FindAllSubmatchIndex(data, -1) {
			start, end := m[2*d.group], m[2*d.group+1]
			v := string(data[start:end])
			if secretPlaceholder(v) || d.entropy > 0 && (entropy(v) < d.entropy || !mixed(v) || codeReference.MatchString(v)) || ociReference(data, m[0], end) {
				continue
			}
			out = append(out, secretHit{start: start, end: end, detector: d.name, fingerprint: SecretFingerprint(v)})
		}
	}
	return out
}

// RedactSecrets is text with every value a detector reads as a
// credential replaced by its fingerprint, so a surface that renders a
// block (the dashboard, an MCP answer, a plan view) never renders one,
// even of a block published before the scan or one an exception covers.
func RedactSecrets(text string) string {
	hits := secretHits([]byte(text))
	if len(hits) == 0 {
		return text
	}
	slices.SortFunc(hits, func(a, b secretHit) int { return a.start - b.start })
	var b strings.Builder
	at := 0
	for _, h := range hits {
		if h.start < at {
			continue // inside a value already redacted
		}
		b.WriteString(text[at:h.start])
		b.WriteString("[redacted " + h.fingerprint + "]")
		at = h.end
	}
	b.WriteString(text[at:])
	return b.String()
}

// sbomFile says name is a software bill of materials: it lists packages
// and their hashes, never credentials, and is not scanned.
func sbomFile(name string) bool {
	base := strings.ToLower(path.Base(name))
	return strings.Contains(base, "sbom") || strings.HasSuffix(base, ".spdx") || strings.HasSuffix(base, ".spdx.json") ||
		strings.HasSuffix(base, ".cdx.json") || strings.HasSuffix(base, ".cdx.xml")
}

// member is one file of an archive.
type member struct {
	name string
	data []byte
}

// expand opens data as a gzip stream, a tar or a zip archive, within the
// scan's budget; ok is false for anything else. An archive deeper than
// maxScanDepth, or past the budget, reads as one opaque member so it is
// still scanned as text.
func expand(data []byte, depth int, budget *int) ([]member, bool) {
	if depth >= maxScanDepth {
		return nil, false
	}
	switch {
	case bytes.HasPrefix(data, []byte{0x1f, 0x8b}):
		zr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, false
		}
		raw, ok := readBounded(zr, budget)
		if !ok {
			return nil, false
		}
		return []member{{name: "", data: raw}}, true
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		return zipMembers(data, budget)
	case len(data) > 262 && string(data[257:262]) == "ustar":
		return tarMembers(data, budget), true
	}
	return nil, false
}

// zipMembers is every file of the zip archive data, within budget; ok is
// false when data is no zip archive.
func zipMembers(data []byte, budget *int) ([]member, bool) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, false
	}
	var out []member
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			continue
		}
		raw, ok := readBounded(rc, budget)
		_ = rc.Close()
		if ok {
			out = append(out, member{name: f.Name, data: raw})
		}
	}
	return out, true
}

// tarMembers is every regular file of the tar archive data, within budget.
func tarMembers(data []byte, budget *int) []member {
	tr := tar.NewReader(bytes.NewReader(data))
	var out []member
	for {
		h, err := tr.Next()
		if err != nil {
			return out
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		if raw, ok := readBounded(tr, budget); ok {
			out = append(out, member{name: h.Name, data: raw})
		}
	}
}

// readBounded reads r up to the file bound, charged to budget; ok is false
// when the budget is spent.
func readBounded(r io.Reader, budget *int) ([]byte, bool) {
	if *budget <= 0 {
		return nil, false
	}
	raw, err := io.ReadAll(io.LimitReader(r, int64(min(maxScanFile, *budget))))
	*budget -= len(raw)
	return raw, err == nil
}

// readSecretExceptions is the exceptions raw lists that cover at now: a
// file, a fingerprint, a reason and a last day after now and at most
// MaxSecretExceptionDays ahead. An exception short of any of them covers
// nothing.
func readSecretExceptions(raw []byte, now time.Time) []SecretException {
	var doc struct {
		Exceptions []SecretException `yaml:"exceptions"`
	}
	if len(raw) == 0 || yaml.Unmarshal(raw, &doc) != nil {
		return nil
	}
	var out []SecretException
	for _, x := range doc.Exceptions {
		until, err := time.Parse(time.DateOnly, x.Until)
		if err != nil || x.File == "" || !strings.HasPrefix(x.Fingerprint, "sha256:") || strings.TrimSpace(x.Reason) == "" ||
			!until.AddDate(0, 0, 1).After(now) || until.After(now.AddDate(0, 0, MaxSecretExceptionDays)) {
			continue
		}
		out = append(out, x)
	}
	return out
}

// contentOf is every file the artifact p plans carries: its declarations,
// its files and the content its planner writes beyond them.
func contentOf(p Plan) map[string][]byte {
	files := draftOf(p).Files
	for name, data := range p.Content {
		files[name] = data
	}
	return files
}

// scanPlan scans what p would publish: the SecretInBlock refusals of every
// finding no exception covers; a finding a person's exception covers adds
// a note and SecretInBlock to the codes that need a person.
func (k *Kernel) scanPlan(p *Plan) []refusal.Refusal {
	// The plan is the draft of whoever publishes it, and the exception is
	// held for a person (NeedsPerson): Publish asks again who approves.
	refused, notes := SecretRefusals(ScanSecrets(contentOf(*p), time.Now(), func() string { return "the person who publishes the plan" }))
	if len(refused) == 0 && len(notes) > 0 {
		p.Notes = append(p.Notes, notes...)
		p.NeedsPerson = append(p.NeedsPerson, refusal.SecretInBlock)
	}
	return refused
}

// secretRefused is p refused for the secrets it carries, with nothing that
// could echo a value: no declarations, files, content, diff, render or
// detail, and the change without the values, overlay or running state it
// was given.
func secretRefused(p Plan, refused []refusal.Refusal) Plan {
	c := p.Change
	if c.Edit != nil {
		e := *c.Edit
		e.Values, e.Environments, e.Set, e.Overlay = nil, nil, nil, nil
		c.Edit = &e
	}
	if c.Start != nil {
		st := *c.Start
		st.Variables = nil
		if st.Wrap != nil {
			w := *st.Wrap
			w.Values, w.Objects = nil, nil
			st.Wrap = &w
		}
		c.Start = &st
	}
	return Plan{Kind: p.Kind, Name: p.Name, Change: c, NeedsPerson: p.NeedsPerson, Notes: p.Notes, Refusals: refused}
}

// secretsCheck is suite check 15: every credential b carries that no
// exception covers, an exception counting only when the reader verified a
// trusted person signed the block (WithSecretApprover). A draft
// (TestPlan) carries no signature, so its exceptions count for nothing
// until a person publishes it; Kernel.Publish holds that publish for a
// person.
func secretsCheck(ctx context.Context, _ *Kernel, b Block) []refusal.Refusal {
	refused, _ := SecretRefusals(ScanSecrets(b.Files, time.Now(), secretApproverOf(ctx)))
	return refused
}
