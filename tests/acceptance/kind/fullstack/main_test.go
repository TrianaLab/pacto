package main

import (
	"bufio"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// TestScramRFC7677 is the SCRAM-SHA-256 exchange of RFC 7677, section 3.
func TestScramRFC7677(t *testing.T) {
	s := newScram("user", "pencil", "rOprNGfwEbeRWgbNEkqO")
	if got := s.first(); got != "n,,n=user,r=rOprNGfwEbeRWgbNEkqO" {
		t.Fatalf("client-first %q", got)
	}
	final, err := s.final("r=rOprNGfwEbeRWgbNEkqO%hvYDpWUa2RaTCAfuxFIlj)hNlF$k0,s=W22ZaJ0SNY7soEsUEjb6gQ==,i=4096")
	if err != nil {
		t.Fatal(err)
	}
	if want := "c=biws,r=rOprNGfwEbeRWgbNEkqO%hvYDpWUa2RaTCAfuxFIlj)hNlF$k0,p=dHzbZapWIk4jUhN+Ute9ytag9zjfMHgsqmmiz7AndVQ="; final != want {
		t.Fatalf("client-final %q", final)
	}
	if !s.verify("v=6rriTRBi23WpRR/wtup+mMhUZUn/dB5nLTJRsjl95G4=") || s.verify("v=AAAA") {
		t.Fatal("server signature check is wrong")
	}
	if _, err := newScram("", "x", "abc").final("r=zzz,s=AAAA,i=1"); err == nil {
		t.Fatal("a server nonce that does not extend ours was taken")
	}
}

// serve runs handle on every connection to a local listener; returns its address.
func serve(t *testing.T, handle func(net.Conn)) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); handle(c) }()
		}
	}()
	return l.Addr().String()
}

// fakePostgres speaks the server side of SCRAM-SHA-256 for password and
// keeps an orders table of ids.
type fakePostgres struct {
	password string
	mu       sync.Mutex
	ids      map[string]bool
}

func (f *fakePostgres) handle(c net.Conn) {
	r := bufio.NewReader(c)
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return
	}
	if _, err := io.CopyN(io.Discard, r, int64(binary.BigEndian.Uint32(head[:])-4)); err != nil {
		return
	}
	auth := func(code uint32, data string) {
		_ = pgSend(c, 'R', append(binary.BigEndian.AppendUint32(nil, code), data...))
	}
	auth(10, "SCRAM-SHA-256\x00\x00")
	_, body, _ := pgRead(r)
	clientFirst := string(body[len("SCRAM-SHA-256\x00")+4:])
	bare := strings.TrimPrefix(clientFirst, "n,,")
	nonce := bare[strings.Index(bare, "r=")+2:] + "server"
	salt := []byte("saltsalt")
	serverFirst := "r=" + nonce + ",s=" + base64.StdEncoding.EncodeToString(salt) + ",i=4096"
	auth(11, serverFirst)
	_, body, _ = pgRead(r)
	final := string(body)
	without, proof, _ := strings.Cut(final, ",p=")
	salted, _ := pbkdf2.Key(sha256.New, f.password, salt, 4096, 32)
	authMsg := bare + "," + serverFirst + "," + without
	clientKey := mac(salted, "Client Key")
	stored := sha256.Sum256(clientKey)
	sig := mac(stored[:], authMsg)
	for i := range clientKey {
		clientKey[i] ^= sig[i]
	}
	if base64.StdEncoding.EncodeToString(clientKey) != proof {
		_ = pgSend(c, 'E', []byte("SFATAL\x00C28P01\x00Mpassword authentication failed\x00\x00"))
		return
	}
	auth(12, "v="+base64.StdEncoding.EncodeToString(mac(mac(salted, "Server Key"), authMsg)))
	auth(0, "")
	_ = pgSend(c, 'Z', []byte("I"))
	for {
		t, body, err := pgRead(r)
		if err != nil || t != 'Q' {
			return
		}
		sql := strings.TrimSuffix(string(body), "\x00")
		f.mu.Lock()
		switch {
		case strings.HasPrefix(sql, "INSERT"):
			f.ids[strings.Split(sql, "'")[1]] = true
		case strings.HasPrefix(sql, "SELECT"):
			n := "0"
			if f.ids[strings.Split(sql, "'")[1]] {
				n = "1"
			}
			row := binary.BigEndian.AppendUint16(nil, 1)
			row = append(binary.BigEndian.AppendUint32(row, uint32(len(n))), n...)
			_ = pgSend(c, 'D', row)
		}
		f.mu.Unlock()
		_ = pgSend(c, 'C', []byte("OK\x00"))
		_ = pgSend(c, 'Z', []byte("I"))
	}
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

// TestOrdersWritesEveryPiece: one POST writes to each piece and the answer
// shows what each returned; a piece that refuses names its step.
func TestOrdersWritesEveryPiece(t *testing.T) {
	pg := &fakePostgres{password: "s3cret", ids: map[string]bool{}}
	pgAddr := serve(t, pg.handle)
	cacheAddr := serve(t, fakeValkey("cachepw"))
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
		"DATABASE_URL":                "postgresql://app:s3cret@" + pgAddr + "/app",
		"CACHE_ADDR":                  cacheAddr,
		"CACHE_PASSWORD":              "cachepw",
		"NATS_URL":                    "nats://" + natsAddr,
		"NATS_SUBJECTS":               "orders-queue-test.>",
		"OTEL_EXPORTER_OTLP_ENDPOINT": otlp.URL,
	}
	call := func(env map[string]string, method, id string) (int, map[string]any) {
		rec := httptest.NewRecorder()
		orders(func(k string) string { return env[k] })(rec, httptest.NewRequest(method, "/orders?id="+id, nil))
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	code, out := call(env, http.MethodPost, "o-1")
	if code != http.StatusOK {
		t.Fatalf("%d %v", code, out)
	}
	got, _ := json.Marshal(out)
	traceID, _ := out["trace"].(map[string]any)["traceId"].(string)
	want := `{"cache":{"value":"o-1"},"order":"o-1","postgres":{"rows":1},"queue":{"seq":1,"stream":"orders-queue-test"},"trace":{"traceId":"` + traceID + `"}}`
	if string(got) != want || len(traceID) != 32 || len(spans) != 1 || !pg.ids["o-1"] {
		t.Fatalf("got %s, spans %d, rows %v", got, len(spans), pg.ids)
	}
	for name, change := range map[string][2]string{
		"postgres": {"DATABASE_URL", "postgresql://app:wrong@" + pgAddr + "/app"},
		"cache":    {"CACHE_PASSWORD", "wrong"},
		"queue":    {"NATS_SUBJECTS", "other.>"},
		"trace":    {"OTEL_EXPORTER_OTLP_ENDPOINT", otlp.URL + "/nowhere"},
	} {
		bad := map[string]string{}
		for k, v := range env {
			bad[k] = v
		}
		bad[change[0]] = change[1]
		if code, out := call(bad, http.MethodPost, "o-2"); code != http.StatusBadGateway || out["step"] != name {
			t.Errorf("%s broken: %d %v", name, code, out)
		}
	}
	for _, id := range []string{"x';drop", ""} {
		if code, _ := call(env, http.MethodPost, id); code != http.StatusBadRequest {
			t.Errorf("id %q: %d", id, code)
		}
	}
	if code, _ := call(env, http.MethodGet, "o-1"); code != http.StatusBadRequest {
		t.Errorf("GET: %d", code)
	}
}
