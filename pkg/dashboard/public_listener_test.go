package dashboard

import (
	"crypto/tls"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestHSTSOnlyBehindTLS: an answer reached over TLS, directly or through a
// proxy that terminated it, tells the browser to keep to HTTPS; one over
// plain HTTP never does, so a local dashboard on http://127.0.0.1 is not
// pinned to a scheme it cannot serve.
func TestHSTSOnlyBehindTLS(t *testing.T) {
	h := securityHeaders(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for name, c := range map[string]struct {
		tls   bool
		proto string
		want  bool
	}{
		"plain": {}, "forwarded http": {proto: "http"}, "tls": {tls: true, want: true}, "forwarded https": {proto: "https", want: true},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		if c.tls {
			r.TLS = &tls.ConnectionState{}
		}
		if c.proto != "" {
			r.Header.Set("X-Forwarded-Proto", c.proto)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if got := rec.Header().Get("Strict-Transport-Security"); (got == "max-age=31536000") != c.want || (got != "") != c.want {
			t.Errorf("%s: Strict-Transport-Security %q", name, got)
		}
	}
}

// TestRequestIsHTTPSIsTheOneTest: requestIsHTTPS is the one place the
// package reads X-Forwarded-Proto, so HSTS and the /mcp URL a host names
// never disagree on whether a request came over HTTPS.
func TestRequestIsHTTPSIsTheOneTest(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	var reads []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(token.NewFileSet(), f, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			fn, ok := n.(*ast.FuncDecl)
			if ok && fn.Name.Name == "requestIsHTTPS" {
				return false
			}
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if v, _ := strconv.Unquote(lit.Value); strings.EqualFold(v, "X-Forwarded-Proto") {
					reads = append(reads, f)
				}
			}
			return true
		})
	}
	if len(reads) > 0 {
		t.Fatalf("X-Forwarded-Proto is read outside requestIsHTTPS in %v", reads)
	}
}

// TestUIFileNamesOnlyFiles: the UI's public files are its files, never a
// directory listing or a path that walks out.
func TestUIFileNamesOnlyFiles(t *testing.T) {
	is := UIFile(EmbeddedUI())
	for p, want := range map[string]bool{"/index.html": true, "/host.js": true, "/assets": false, "/assets/": false,
		"/": false, "/no-such-file.js": false, "/../ui.go": false, "index.html": false} {
		if is(p) != want {
			t.Errorf("UIFile(%q) = %v, want %v", p, !want, want)
		}
	}
	if UIFile(nil)("/index.html") {
		t.Error("no UI has no files")
	}
}
