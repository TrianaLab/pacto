package architecture

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// maxTrackedBytes bounds a tracked file: the largest committed asset (the
// dashboard's bundled graph layout) is about 1.5 MB, a stray go build
// output tens of MB.
const maxTrackedBytes = 4 << 20

// executableMagic are the first bytes of a Mach-O (thin or fat) or Windows
// executable: what a go build leaves in the tree.
var executableMagic = [][]byte{
	{0xfe, 0xed, 0xfa, 0xce}, {0xfe, 0xed, 0xfa, 0xcf}, {0xce, 0xfa, 0xed, 0xfe}, {0xcf, 0xfa, 0xed, 0xfe},
	{0xca, 0xfe, 0xba, 0xbe}, []byte("MZ"),
}

// TestNoCommittedBuildBinaries: a stray go build output (a Mach-O, ELF
// executable or shared object, or a Windows executable) or a file over
// maxTrackedBytes is never committed. An ELF relocatable object (the eBPF
// program the runtime watch loads) is source, not a build output.
func TestNoCommittedBuildBinaries(t *testing.T) {
	root := repoRoot(t)
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	for _, file := range nulFields(out) {
		if why := buildBinary(filepath.Join(root, file)); why != "" {
			t.Errorf("%s is %s: delete it and keep build outputs out of the tree", file, why)
		}
	}
}

// buildBinary is what makes the file at p a build output, "" when nothing
// does or the checkout lacks it.
func buildBinary(p string) string {
	f, err := os.Open(p) //nolint:gosec // a tracked file under the repository root
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	if fi, err := f.Stat(); err == nil && fi.Size() > maxTrackedBytes {
		return "over 4 MiB"
	}
	head := make([]byte, 18)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	for _, m := range executableMagic {
		if bytes.HasPrefix(head, m) {
			return "an executable"
		}
	}
	// ELF e_type at byte 16, either byte order: 1 is a relocatable object.
	if bytes.HasPrefix(head, []byte("\x7fELF")) && (n < 18 || head[16]|head[17] != 1) {
		return "an ELF executable or shared object"
	}
	return ""
}
