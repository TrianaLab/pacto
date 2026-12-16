// Package orders is the full-stack scenario's extension of the http-postgres
// golden path's Go skeleton (starter-catalog-fullstack-lib.sh, fs_create):
// what a team adds once its contract also asks for a cache and a queue. The
// scenario starts orders with pacto init --from http-postgres --language go,
// copies this package to orders/ in the service and wire.go.txt to wire.go,
// which registers Handler on the skeleton's mux with a store over its
// database pool. It uses the standard library alone, so the service builds
// with the skeleton's own go.mod and go.sum.
//
// POST /orders?id=ID stores the order in PostgreSQL, caches it in Valkey,
// publishes it to the JetStream stream of the queue and sends one span to the
// OpenTelemetry collector, then answers with what each of them returned:
//
//	{"order":"ID","postgres":{"rows":1},"cache":{"value":"ID"},
//	 "queue":{"stream":"S","seq":N},"trace":{"traceId":"HEX"}}
//
// A step that fails answers 502 with {"step":"...","error":"..."}. Each piece
// is read from the environment Pacto wires for its configuration: cache
// gives CACHE_HOST, CACHE_PORT and CACHE_PASSWORD; queue gives QUEUE_NATS_URL
// and QUEUE_NATS_SUBJECTS. OTEL_EXPORTER_OTLP_ENDPOINT, the collector the
// observability offering runs, is set by the Deployment.
package orders

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const timeout = 10 * time.Second

// Store stores order id and answers how many rows hold it.
type Store func(ctx context.Context, id string) (rows int, err error)

// orderID is what an order id may hold: it lands in a cache key and a
// subject as is.
var orderID = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

// Handler is the POST /orders handler over store and the environment env
// reads.
func Handler(store Store, env func(string) string) http.HandlerFunc {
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
		ok := step("postgres", func() (any, error) {
			n, err := store(r.Context(), id)
			return map[string]int{"rows": n}, err
		}) &&
			step("cache", func() (any, error) {
				return cacheSetGet(net.JoinHostPort(env("CACHE_HOST"), env("CACHE_PORT")), env("CACHE_PASSWORD"), id)
			}) &&
			step("queue", func() (any, error) { return publish(env("QUEUE_NATS_URL"), env("QUEUE_NATS_SUBJECTS"), id) }) &&
			step("trace", func() (any, error) { return span(env("OTEL_EXPORTER_OTLP_ENDPOINT")) })
		if ok {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(out)
		}
	}
}

// --- Valkey: RESP ------------------------------------------------------------

// cacheSetGet stores the order for ten minutes and reads it back.
func cacheSetGet(addr, password, id string) (any, error) {
	c, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, err
	}
	defer func() { _ = c.Close() }()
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
		return nil, fmt.Errorf("QUEUE_NATS_URL is no nats://host:port URL")
	}
	c, err := net.DialTimeout("tcp", u.Host, timeout)
	if err != nil {
		return nil, err
	}
	defer func() { _ = c.Close() }()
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
	defer func() { _ = resp.Body.Close() }()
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
