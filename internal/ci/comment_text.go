package ci

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/trianalab/pacto/v4/internal/mdsafe"
)

var (
	// mermaidUnsafe is every character a mermaid label does not keep.
	mermaidUnsafe = regexp.MustCompile(`[^A-Za-z0-9 ._/:-]`)
	// mermaidClick is the keyword that binds a node to a link or a call.
	mermaidClick = regexp.MustCompile(`(?i)click`)
)

// mermaidLabel is s as a mermaid node label: every character outside
// [A-Za-z0-9 ._/:-] becomes _, so s can hold no quote, directive (%%) or
// markup, the click keyword is broken and the label is at most 40
// characters.
func mermaidLabel(s string) string {
	s = mermaidUnsafe.ReplaceAllString(s, "_")
	// ponytail: a quoted label cannot run click, this only keeps the word out of the block
	s = mermaidClick.ReplaceAllString(s, "cl_ck")
	return s[:min(len(s), 40)]
}

// The badge colours.
const (
	colourRed   = "c0392b"
	colourGreen = "2e7d32"
	colourAmber = "f9a825"
	colourGrey  = "9e9e9e"
)

// badge is a shields.io badge image. Callers pass a value from a fixed set
// or a number, never text a pull request shaped.
func badge(kind, value, colour string) string {
	esc := func(s string) string { return url.PathEscape(strings.ReplaceAll(s, "-", "--")) }
	return "![" + kind + "](https://img.shields.io/badge/" + esc(kind) + "-" + esc(value) + "-" + colour + ")"
}

// truncate is s cut at the last line break at or before n bytes, so a cut
// never splits a line, a rune or a code span; s itself when it fits.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:strings.LastIndexByte(s[:n], '\n')+1]
}

// linkURL is u when it is an http or https URL, with the characters that end
// a markdown link destination escaped and @ and $ encoded; "" for anything else.
func linkURL(u string) string {
	p, err := url.Parse(u)
	if err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" {
		return ""
	}
	return strings.NewReplacer("(", "%28", ")", "%29", " ", "%20", "<", "%3C", ">", "%3E", "@", "%40", "$", "%24").Replace(p.String())
}

// semverish matches a version as a registry tag or pacto.yaml writes it.
var semverish = regexp.MustCompile(`^[0-9A-Za-z.+-]{1,64}$`)

// ver is a version as plain text when it looks like one, else a code span;
// "new" for none.
func ver(v string) string {
	switch {
	case v == "":
		return "new"
	case semverish.MatchString(v):
		return v
	}
	return mdsafe.Code(v)
}
