// The full-stack scenario's service (starter-catalog-fullstack.sh): the
// http-postgres golden path's Go skeleton as a team extends it once its
// contract also asks for a cache and a queue. The scenario copies this file
// over the skeleton's main.go and builds it with the skeleton's go.mod, so it
// uses the standard library alone.
//
// POST /orders?id=ID writes the order to PostgreSQL, caches it in Valkey,
// publishes it to the JetStream stream of the queue and sends one span to the
// OpenTelemetry collector, then answers with what each of them returned:
//
//	{"order":"ID","postgres":{"rows":1},"cache":{"value":"ID"},
//	 "queue":{"stream":"S","seq":N},"trace":{"traceId":"HEX"}}
//
// A step that fails answers 502 with {"step":"...","error":"..."}. The
// environment names each piece: DATABASE_URL (the postgresql offering's uri),
// CACHE_ADDR and CACHE_PASSWORD (the cache offering's host:port and
// password), NATS_URL and NATS_SUBJECTS (the queue offering's ConfigMap) and
// OTEL_EXPORTER_OTLP_ENDPOINT (the observability offering's otlpEndpoint).
package main

import (
	"bufio"
	"bytes"
	"crypto/hmac"
	"crypto/md5"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const timeout = 10 * time.Second

func main() {
	http.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		if os.Getenv("DATABASE_URL") == "" {
			http.Error(w, "no database", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	http.HandleFunc("/orders", orders(os.Getenv))
	log.Fatal(http.ListenAndServe(":8080", nil))
}

// orderID is what an order id may hold: it lands in SQL, a cache key and a
// subject as is.
var orderID = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

// orders is the POST /orders handler over the environment env reads.
func orders(env func(string) string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if r.Method != http.MethodPost || !orderID.MatchString(id) {
			http.Error(w, "POST /orders?id=[a-z0-9-]{1,40}", http.StatusBadRequest)
			return
		}
		out := map[string]any{"order": id}
		step := func(name string, run func() (any, error)) bool {
			v, err := run()
			if err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadGateway)
				_ = json.NewEncoder(w).Encode(map[string]string{"step": name, "error": err.Error()})
				return false
			}
			out[name] = v
			return true
		}
		ok := step("postgres", func() (any, error) { return pgWrite(env("DATABASE_URL"), id) }) &&
			step("cache", func() (any, error) { return cacheSetGet(env("CACHE_ADDR"), env("CACHE_PASSWORD"), id) }) &&
			step("queue", func() (any, error) { return publish(env("NATS_URL"), env("NATS_SUBJECTS"), id) }) &&
			step("trace", func() (any, error) { return span(env("OTEL_EXPORTER_OTLP_ENDPOINT")) })
		if ok {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(out)
		}
	}
}

// --- PostgreSQL: the simple query protocol over SCRAM-SHA-256 or MD5 --------

// pgWrite inserts the order and reads back how many rows hold it.
func pgWrite(dsn, id string) (any, error) {
	c, err := pgConnect(dsn)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	if _, err := pgQuery(c, "CREATE TABLE IF NOT EXISTS orders (id text PRIMARY KEY, at timestamptz NOT NULL DEFAULT now())"); err != nil {
		return nil, err
	}
	if _, err := pgQuery(c, "INSERT INTO orders (id) VALUES ('"+id+"') ON CONFLICT (id) DO NOTHING"); err != nil {
		return nil, err
	}
	rows, err := pgQuery(c, "SELECT count(*) FROM orders WHERE id = '"+id+"'")
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 || len(rows[0]) != 1 {
		return nil, fmt.Errorf("count returned %v", rows)
	}
	n, err := strconv.Atoi(rows[0][0])
	return map[string]int{"rows": n}, err
}

// ponytail: no TLS; CloudNativePG's default pg_hba takes scram-sha-256 over
// plain TCP inside the cluster. Add SSLRequest if a platform requires TLS.
func pgConnect(dsn string) (net.Conn, error) {
	u, err := url.Parse(dsn)
	if err != nil || u.User == nil {
		return nil, fmt.Errorf("DATABASE_URL is no postgresql://user:password@host/db URL")
	}
	host := u.Host
	if u.Port() == "" {
		host += ":5432"
	}
	user := u.User.Username()
	password, _ := u.User.Password()
	c, err := net.DialTimeout("tcp", host, timeout)
	if err != nil {
		return nil, err
	}
	_ = c.SetDeadline(time.Now().Add(timeout))
	var start []byte
	start = binary.BigEndian.AppendUint32(start, 196608)
	for _, kv := range []string{"user", user, "database", strings.TrimPrefix(u.Path, "/")} {
		start = append(append(start, kv...), 0)
	}
	start = append(start, 0)
	if _, err := c.Write(append(binary.BigEndian.AppendUint32(nil, uint32(len(start)+4)), start...)); err != nil {
		c.Close()
		return nil, err
	}
	if err := pgAuth(c, user, password); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func pgAuth(c net.Conn, user, password string) error {
	r := bufio.NewReader(c)
	var scram *scramClient
	for {
		t, body, err := pgRead(r)
		if err != nil {
			return err
		}
		switch t {
		case 'E':
			return pgError(body)
		case 'Z':
			return nil
		case 'R':
		default:
			continue // ParameterStatus, BackendKeyData, notices
		}
		if len(body) < 4 {
			return errors.New("short authentication message")
		}
		code, data := binary.BigEndian.Uint32(body), body[4:]
		switch code {
		case 0: // AuthenticationOk: ReadyForQuery follows
		case 3:
			err = pgSend(c, 'p', append([]byte(password), 0))
		case 5:
			if len(data) < 4 {
				return errors.New("short MD5 salt")
			}
			inner := md5.Sum([]byte(password + user))
			outer := md5.Sum(append([]byte(hex.EncodeToString(inner[:])), data[:4]...))
			err = pgSend(c, 'p', append([]byte("md5"+hex.EncodeToString(outer[:])), 0))
		case 10:
			if !bytes.Contains(data, []byte("SCRAM-SHA-256\x00")) {
				return fmt.Errorf("the server offers no SCRAM-SHA-256: %q", data)
			}
			scram = newScram("", password, "")
			first := scram.first()
			msg := append([]byte("SCRAM-SHA-256\x00"), binary.BigEndian.AppendUint32(nil, uint32(len(first)))...)
			err = pgSend(c, 'p', append(msg, first...))
		case 11:
			if scram == nil {
				return errors.New("SASL continue before SASL start")
			}
			var final string
			if final, err = scram.final(string(data)); err == nil {
				err = pgSend(c, 'p', []byte(final))
			}
		case 12:
			if scram == nil || !scram.verify(string(data)) {
				return errors.New("the server's SCRAM signature does not verify")
			}
		default:
			return fmt.Errorf("authentication method %d is not supported", code)
		}
		if err != nil {
			return err
		}
	}
}

// pgQuery runs one simple query and returns its rows as text.
func pgQuery(c net.Conn, sql string) ([][]string, error) {
	_ = c.SetDeadline(time.Now().Add(timeout))
	if err := pgSend(c, 'Q', append([]byte(sql), 0)); err != nil {
		return nil, err
	}
	r := bufio.NewReader(c)
	var rows [][]string
	var failed error
	for {
		t, body, err := pgRead(r)
		if err != nil {
			return nil, err
		}
		switch t {
		case 'E':
			failed = pgError(body)
		case 'D':
			row, err := pgRow(body)
			if err != nil {
				return nil, err
			}
			rows = append(rows, row)
		case 'Z':
			return rows, failed
		}
	}
}

func pgRow(b []byte) ([]string, error) {
	if len(b) < 2 {
		return nil, errors.New("short data row")
	}
	n, b := int(binary.BigEndian.Uint16(b)), b[2:]
	row := make([]string, 0, n)
	for range n {
		if len(b) < 4 {
			return nil, errors.New("short data row")
		}
		l := int(int32(binary.BigEndian.Uint32(b)))
		b = b[4:]
		if l < 0 {
			row = append(row, "")
			continue
		}
		if len(b) < l {
			return nil, errors.New("short data row")
		}
		row, b = append(row, string(b[:l])), b[l:]
	}
	return row, nil
}

func pgSend(c net.Conn, t byte, body []byte) error {
	_, err := c.Write(append(binary.BigEndian.AppendUint32([]byte{t}, uint32(len(body)+4)), body...))
	return err
}

func pgRead(r *bufio.Reader) (byte, []byte, error) {
	var head [5]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(head[1:])
	if n < 4 || n > 1<<24 {
		return 0, nil, fmt.Errorf("message of %d bytes", n)
	}
	body := make([]byte, n-4)
	_, err := io.ReadFull(r, body)
	return head[0], body, err
}

// pgError is an ErrorResponse's message and SQLSTATE.
func pgError(b []byte) error {
	var msg, code string
	for _, f := range bytes.Split(b, []byte{0}) {
		if len(f) > 1 && f[0] == 'M' {
			msg = string(f[1:])
		} else if len(f) > 1 && f[0] == 'C' {
			code = string(f[1:])
		}
	}
	return fmt.Errorf("postgres %s: %s", code, msg)
}

// scramClient is one SCRAM-SHA-256 exchange (RFC 5802, RFC 7677).
type scramClient struct {
	user, password, nonce string
	auth                  string
	salted                []byte
}

// newScram starts an exchange; an empty nonce draws one.
func newScram(user, password, nonce string) *scramClient {
	if nonce == "" {
		b := make([]byte, 18)
		_, _ = rand.Read(b)
		nonce = base64.RawStdEncoding.EncodeToString(b)
	}
	return &scramClient{user: user, password: password, nonce: nonce}
}

func (s *scramClient) bare() string  { return "n=" + s.user + ",r=" + s.nonce }
func (s *scramClient) first() string { return "n,," + s.bare() }

// final answers the server-first message with the client proof.
func (s *scramClient) final(serverFirst string) (string, error) {
	f := map[string]string{}
	for _, kv := range strings.Split(serverFirst, ",") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			f[k] = v
		}
	}
	salt, err := base64.StdEncoding.DecodeString(f["s"])
	iter, ierr := strconv.Atoi(f["i"])
	if err != nil || ierr != nil || iter < 1 || !strings.HasPrefix(f["r"], s.nonce) {
		return "", fmt.Errorf("unexpected SCRAM server-first message %q", serverFirst)
	}
	if s.salted, err = pbkdf2.Key(sha256.New, s.password, salt, iter, sha256.Size); err != nil {
		return "", err
	}
	withoutProof := "c=biws,r=" + f["r"]
	s.auth = s.bare() + "," + serverFirst + "," + withoutProof
	clientKey := mac(s.salted, "Client Key")
	stored := sha256.Sum256(clientKey)
	sig := mac(stored[:], s.auth)
	for i := range clientKey {
		clientKey[i] ^= sig[i]
	}
	return withoutProof + ",p=" + base64.StdEncoding.EncodeToString(clientKey), nil
}

// verify checks the server-final message's signature.
func (s *scramClient) verify(serverFinal string) bool {
	want := "v=" + base64.StdEncoding.EncodeToString(mac(mac(s.salted, "Server Key"), s.auth))
	return s.salted != nil && hmac.Equal([]byte(strings.TrimSpace(serverFinal)), []byte(want))
}

func mac(key []byte, msg string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(msg))
	return h.Sum(nil)
}

// --- Valkey: RESP ------------------------------------------------------------

// cacheSetGet stores the order for ten minutes and reads it back.
func cacheSetGet(addr, password, id string) (any, error) {
	c, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(timeout))
	r := bufio.NewReader(c)
	cmds := [][]string{{"AUTH", "default", password}, {"SET", "order:" + id, id, "EX", "600"}, {"GET", "order:" + id}}
	var last string
	for _, cmd := range cmds {
		var b strings.Builder
		fmt.Fprintf(&b, "*%d\r\n", len(cmd))
		for _, a := range cmd {
			fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
		}
		if _, err := io.WriteString(c, b.String()); err != nil {
			return nil, err
		}
		if last, err = respReply(r); err != nil {
			return nil, fmt.Errorf("%s: %w", cmd[0], err)
		}
	}
	if last != id {
		return nil, fmt.Errorf("GET returned %q", last)
	}
	return map[string]string{"value": last}, nil
}

func respReply(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return "", errors.New("empty reply")
	}
	switch line[0] {
	case '+', ':':
		return line[1:], nil
	case '-':
		return "", errors.New(line[1:])
	case '$':
		n, err := strconv.Atoi(line[1:])
		if err != nil || n < 0 {
			return "", fmt.Errorf("no value (%s)", line)
		}
		b := make([]byte, n+2)
		_, err = io.ReadFull(r, b)
		return string(b[:n]), err
	}
	return "", fmt.Errorf("unexpected reply %q", line)
}

// --- NATS JetStream: the core protocol, publish with a reply inbox -----------

// publish publishes the order on the queue's subject and returns the
// JetStream acknowledgement: the stream that stored it and its sequence.
func publish(natsURL, subjects, id string) (any, error) {
	u, err := url.Parse(natsURL)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("NATS_URL is no nats://host:port URL")
	}
	c, err := net.DialTimeout("tcp", u.Host, timeout)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(timeout))
	r := bufio.NewReader(c)
	if line, err := r.ReadString('\n'); err != nil || !strings.HasPrefix(line, "INFO ") {
		return nil, fmt.Errorf("no INFO from the server: %q %v", line, err)
	}
	subject := strings.TrimSuffix(strings.TrimSuffix(subjects, ">"), ".") + ".created"
	inbox := "_INBOX." + hex.EncodeToString(randBytes(8))
	payload := `{"order":"` + id + `"}`
	if _, err := fmt.Fprintf(c, "CONNECT {\"verbose\":false,\"pedantic\":false}\r\nSUB %s 1\r\nPUB %s %s %d\r\n%s\r\n",
		inbox, subject, inbox, len(payload), payload); err != nil {
		return nil, err
	}
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("no acknowledgement for %s: %w", subject, err)
		}
		line = strings.TrimRight(line, "\r\n")
		switch {
		case line == "PING":
			_, _ = io.WriteString(c, "PONG\r\n")
		case strings.HasPrefix(line, "-ERR"):
			return nil, errors.New(line)
		case strings.HasPrefix(line, "MSG "):
			f := strings.Fields(line)
			n, _ := strconv.Atoi(f[len(f)-1])
			b := make([]byte, n+2)
			if _, err := io.ReadFull(r, b); err != nil {
				return nil, err
			}
			var ack struct {
				Stream string `json:"stream"`
				Seq    uint64 `json:"seq"`
				Error  *struct {
					Description string `json:"description"`
				} `json:"error"`
			}
			if err := json.Unmarshal(b[:n], &ack); err != nil || ack.Error != nil || ack.Stream == "" {
				return nil, fmt.Errorf("JetStream did not store %s: %s", subject, b[:n])
			}
			return map[string]any{"stream": ack.Stream, "seq": ack.Seq}, nil
		}
	}
}

// --- OpenTelemetry: one span over OTLP/HTTP JSON -----------------------------

// span sends one server span of service orders and returns its trace id.
func span(endpoint string) (any, error) {
	if endpoint == "" {
		return nil, errors.New("OTEL_EXPORTER_OTLP_ENDPOINT is empty")
	}
	traceID, spanID := hex.EncodeToString(randBytes(16)), hex.EncodeToString(randBytes(8))
	now := time.Now().UnixNano()
	body := fmt.Sprintf(`{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"orders"}}]},`+
		`"scopeSpans":[{"scope":{"name":"orders"},"spans":[{"traceId":"%s","spanId":"%s","name":"POST /orders","kind":2,`+
		`"startTimeUnixNano":"%d","endTimeUnixNano":"%d"}]}]}]}`, traceID, spanID, now-int64(time.Millisecond), now)
	client := http.Client{Timeout: timeout}
	resp, err := client.Post(strings.TrimSuffix(endpoint, "/")+"/v1/traces", "application/json", strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("the collector answered %s: %s", resp.Status, b)
	}
	return map[string]string{"traceId": traceID}, nil
}

func randBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}
