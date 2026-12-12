package orders

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// serve runs handle on every connection to a local listener; returns its address.
func serve(t *testing.T, handle func(net.Conn)) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { defer func() { _ = c.Close() }(); handle(c) }()
		}
	}()
	return l.Addr().String()
}

// fakeValkey answers AUTH for password, SET and GET.
func fakeValkey(password string) func(net.Conn) {
	return func(c net.Conn) {
		r := bufio.NewReader(c)
		kv := map[string]string{}
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			n, _ := strconv.Atoi(strings.TrimSpace(line[1:]))
			args := make([]string, n)
			for i := range args {
				_, _ = r.ReadString('\n')
				a, _ := r.ReadString('\n')
				args[i] = strings.TrimRight(a, "\r\n")
			}
			switch args[0] {
			case "AUTH":
				if args[2] != password {
					_, _ = io.WriteString(c, "-WRONGPASS invalid username-password pair\r\n")
					continue
				}
				_, _ = io.WriteString(c, "+OK\r\n")
			case "SET":
				kv[args[1]] = args[2]
				_, _ = io.WriteString(c, "+OK\r\n")
			case "GET":
				v := kv[args[1]]
				_, _ = io.WriteString(c, "$"+strconv.Itoa(len(v))+"\r\n"+v+"\r\n")
			}
		}
	}
}

// fakeJetStream acknowledges every publish on subjects under prefix.
func fakeJetStream(stream, prefix string) func(net.Conn) {
	return func(c net.Conn) {
		_, _ = io.WriteString(c, "INFO {\"jetstream\":true}\r\nPING\r\n")
		r := bufio.NewReader(c)
		seq := 0
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			f := strings.Fields(line)
			if len(f) != 4 || f[0] != "PUB" {
				continue
			}
			n, _ := strconv.Atoi(f[3])
			_, _ = io.CopyN(io.Discard, r, int64(n+2))
			ack := `{"error":{"code":503,"description":"no stream"}}`
			if strings.HasPrefix(f[1], prefix) {
				seq++
				ack = `{"stream":"` + stream + `","seq":` + strconv.Itoa(seq) + `}`
			}
			_, _ = io.WriteString(c, "MSG "+f[2]+" 1 "+strconv.Itoa(len(ack))+"\r\n"+ack+"\r\n")
		}
	}
}

// TestHandlerWritesEveryPiece: one POST writes to each piece and the answer
// shows what each returned; a piece that refuses names its step.
func TestHandlerWritesEveryPiece(t *testing.T) {
	var mu sync.Mutex
	stored := map[string]bool{}
	store := func(_ context.Context, id string) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		stored[id] = true
		return 1, nil
	}
	cache := serve(t, fakeValkey("cachepw"))
	cacheHost, cachePort, _ := net.SplitHostPort(cache)
	natsAddr := serve(t, fakeJetStream("orders-queue-test", "orders-queue-test."))
	var spans []map[string]any
	otlp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		if r.URL.Path != "/v1/traces" || json.NewDecoder(r.Body).Decode(&m) != nil {
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		spans = append(spans, m)
	}))
	defer otlp.Close()
	env := map[string]string{
		"CACHE_HOST":                  cacheHost,
		"CACHE_PORT":                  cachePort,
		"CACHE_PASSWORD":              "cachepw",
		"QUEUE_NATS_URL":              "nats://" + natsAddr,
		"QUEUE_NATS_SUBJECTS":         "orders-queue-test.>",
		"OTEL_EXPORTER_OTLP_ENDPOINT": otlp.URL,
	}
	call := func(store Store, env map[string]string, method, id string) (int, map[string]any) {
		rec := httptest.NewRecorder()
		Handler(store, func(k string) string { return env[k] })(rec, httptest.NewRequest(method, "/orders?id="+id, nil))
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	code, out := call(store, env, http.MethodPost, "o-1")
	if code != http.StatusOK {
		t.Fatalf("%d %v", code, out)
	}
	got, _ := json.Marshal(out)
	traceID, _ := out["trace"].(map[string]any)["traceId"].(string)
	want := `{"cache":{"value":"o-1"},"order":"o-1","postgres":{"rows":1},"queue":{"seq":1,"stream":"orders-queue-test"},"trace":{"traceId":"` + traceID + `"}}`
	if string(got) != want || len(traceID) != 32 || len(spans) != 1 || !stored["o-1"] {
		t.Fatalf("got %s, spans %d, rows %v", got, len(spans), stored)
	}
	failing := func(context.Context, string) (int, error) { return 0, errors.New("the database refused") }
	if code, out := call(failing, env, http.MethodPost, "o-2"); code != http.StatusBadGateway || out["step"] != "postgres" {
		t.Errorf("postgres broken: %d %v", code, out)
	}
	for name, change := range map[string][2]string{
		"cache": {"CACHE_PASSWORD", "wrong"},
		"queue": {"QUEUE_NATS_SUBJECTS", "other.>"},
		"trace": {"OTEL_EXPORTER_OTLP_ENDPOINT", otlp.URL + "/nowhere"},
	} {
		bad := maps.Clone(env)
		bad[change[0]] = change[1]
		if code, out := call(store, bad, http.MethodPost, "o-2"); code != http.StatusBadGateway || out["step"] != name {
			t.Errorf("%s broken: %d %v", name, code, out)
		}
	}
	for _, id := range []string{"x';drop", ""} {
		if code, _ := call(store, env, http.MethodPost, id); code != http.StatusBadRequest {
			t.Errorf("id %q: %d", id, code)
		}
	}
	if code, _ := call(store, env, http.MethodGet, "o-1"); code != http.StatusBadRequest {
		t.Errorf("GET: %d", code)
	}
}
