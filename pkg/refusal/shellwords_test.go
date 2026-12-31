package refusal

import (
	"slices"
	"testing"
)

// TestShellWordsReadsShellQuote: a command line of ShellQuote'd words, a
// backslash and a joined line read back as the words written.
func TestShellWordsReadsShellQuote(t *testing.T) {
	words := []string{"pacto", "block", "plan", `{"a":"it's"}`, "two words", ""}
	line := ""
	for _, w := range words[:len(words)-1] {
		line += ShellQuote(w) + " "
	}
	line += `a\ b \` + "\n" + "c"
	if got, want := ShellWords(line), append(words[:len(words)-1:len(words)-1], "a b", "c"); !slices.Equal(got, want) {
		t.Errorf("ShellWords(%q) = %q, want %q", line, got, want)
	}
}

// TestForBlockFillsTheCallsBlock (unified audit R16-13): <ref> and the
// kind's own placeholder read the block the call named, on the CLI and over
// MCP; an oci:// reference fills only <ref>, and no block keeps r.
func TestForBlockFillsTheCallsBlock(t *testing.T) {
	r := &Refusal{CLI: "pacto block get <ref> --detail input_schema; pacto block publish service/<service>", MCP: `pacto_block_get {"ref":"<ref>"}`}
	r = r.ForBlock("service/pay")
	if r.CLI != "pacto block get service/pay --detail input_schema; pacto block publish service/pay" || r.MCP != `pacto_block_get {"ref":"service/pay"}` {
		t.Errorf("%q %q", r.CLI, r.MCP)
	}
	r = &Refusal{CLI: "pacto block get <ref> <service>"}
	if r.ForBlock("oci://reg.io/acme/pay:1.0.0").CLI != "pacto block get oci://reg.io/acme/pay:1.0.0 <service>" || r.ForBlock("").CLI != r.CLI {
		t.Errorf("%q", r.CLI)
	}
}
