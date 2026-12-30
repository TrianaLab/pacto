package catalog

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// wiredEnv is, for each configuration of the golden path at dir that names
// a starter interface, the environment variable Pacto wires each key of the
// interface's outputs into (delivery.EnvName), mapped to the key.
func wiredEnv(t *testing.T, dir string) map[string]map[string]string {
	t.Helper()
	out := map[string]map[string]string{}
	for _, cfg := range bundleDir(t, dir).Configurations {
		repo, _, _ := contract.SplitOCIRef(contract.TrimOCIScheme(cfg.Ref))
		iface, ok := strings.CutPrefix(repo, "ghcr.io/trianalab/pacto/catalog/interfaces/")
		if !ok {
			continue
		}
		keys := bundleDir(t, filepath.Join(tree, "interfaces", iface)).Interface.Outputs.Keys
		if len(keys) == 0 {
			continue
		}
		out[cfg.Name] = map[string]string{}
		for _, k := range keys {
			out[cfg.Name][delivery.EnvName(cfg.Name, k)] = k
		}
	}
	return out
}

// envToken is an upper snake case name a skeleton's source may read.
var envToken = regexp.MustCompile(`\b[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+\b`)

// TestSkeletonsReadTheWiredOutputs: every skeleton of http-postgres and
// worker-queue reads its configuration's outputs only by the names Pacto
// wires them into (the configuration's prefix and the key, delivery.EnvName):
// each name it reads under a configuration's prefix is one Pacto wires, and
// it reads at least one. A skeleton reading DATABASE_URL, which nothing
// wires, fails here before it fails in a cluster.
func TestSkeletonsReadTheWiredOutputs(t *testing.T) {
	for _, path := range []string{"http-postgres", "worker-queue"} {
		dir := filepath.Join(tree, "golden-paths", path)
		wired := wiredEnv(t, dir)
		if len(wired) == 0 {
			t.Fatalf("%s: no configuration gives the workload keys", path)
		}
		for _, sk := range bundleDir(t, dir).Service.Template.Skeletons {
			read := map[string]bool{}
			_ = filepath.WalkDir(filepath.Join(dir, sk.Ref), func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() || strings.HasSuffix(p, ".sum") || strings.HasSuffix(p, ".json") {
					return err
				}
				raw, _ := os.ReadFile(p)
				for _, tok := range envToken.FindAllString(string(raw), -1) {
					read[tok] = true
				}
				return nil
			})
			reads := 0
			for cfg, names := range wired {
				prefix := delivery.EnvName(cfg, "x")
				prefix = prefix[:len(prefix)-1]
				for tok := range read {
					if !strings.HasPrefix(tok, prefix) {
						continue
					}
					if _, ok := names[tok]; !ok {
						t.Errorf("%s/%s reads %s, which Pacto never wires: it wires %v", path, sk.ID, tok, slices.Sorted(maps.Keys(names)))
						continue
					}
					reads++
				}
			}
			if reads == 0 {
				t.Errorf("%s/%s reads none of the outputs Pacto wires: %v", path, sk.ID, wired)
			}
			if _, err := os.Stat(filepath.Join(dir, sk.Ref, "Dockerfile")); err != nil {
				t.Errorf("%s/%s has no Dockerfile: %v", path, sk.ID, err)
			}
		}
	}
}

// Images the smoke runs beside a skeleton: the database, and the JetStream
// server and client the queue adapter composes (pinned there).
const (
	smokePostgres = "docker.io/library/postgres:17"
	smokeNATS     = "nats:2.15.3-alpine@sha256:558394a23dd3c36f2d3a64b51865fd09908010e80a542cea5e75c2af543ed62a"
	smokeNATSBox  = "natsio/nats-box:0.20.2@sha256:5162fca0f56ebe6f78e612e1ded143ce978e088393476033020e6251358dba6f"
)

// TestSkeletonSmoke builds the image of every skeleton of http-postgres and
// worker-queue from its own Dockerfile and runs it with the environment
// Pacto wires (wiredEnv), against a real backend in Docker. An http-postgres
// skeleton answers /healthz against PostgreSQL, stores an item with PUT and
// reads it back with GET; a worker-queue skeleton consumes a message
// published to its JetStream stream, logs its payload and acknowledges it.
// It needs a Docker daemon and fails without one, never skips: CI runs it
// in the skeleton-smoke job, one template and skeleton per leg
// (make test-skeleton-smoke SKELETON=http-postgres/go).
func TestSkeletonSmoke(t *testing.T) {
	if out, err := exec.Command("docker", "info", "--format", "{{.ServerVersion}}").CombinedOutput(); err != nil {
		t.Fatalf("the skeleton smoke needs a Docker daemon: docker info: %v\n%s", err, out)
	}
	for _, path := range []string{"http-postgres", "worker-queue"} {
		dir := filepath.Join(tree, "golden-paths", path)
		wired := wiredEnv(t, dir)
		for _, sk := range bundleDir(t, dir).Service.Template.Skeletons {
			t.Run(path+"/"+sk.ID, func(t *testing.T) {
				net := smokeName(t, "net")
				docker(t, "network", "create", net)
				t.Cleanup(func() { _ = exec.Command("docker", "network", "rm", net).Run() })
				image := smokeName(t, path+"-"+sk.ID)
				docker(t, "build", "-q", "-t", image, filepath.Join(dir, sk.Ref))
				t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", "-f", image).Run() })
				if path == "http-postgres" {
					smokeHTTP(t, net, image, wired)
				} else {
					smokeWorker(t, net, image, wired)
				}
			})
		}
	}
}

// smokeHTTP runs PostgreSQL and the service on net, the service reading the
// database configuration's outputs, and exercises its three endpoints.
func smokeHTTP(t *testing.T, net, image string, wired map[string]map[string]string) {
	pg := run(t, net, "pg", smokePostgres, []string{"POSTGRES_PASSWORD=smoke"})
	eventually(t, 120*time.Second, "PostgreSQL never accepted connections", func() bool {
		return exec.Command("docker", "exec", pg, "pg_isready", "-U", "postgres", "-h", "127.0.0.1").Run() == nil
	})
	values := map[string]string{"uri": "postgresql://postgres:smoke@pg:5432/postgres", "host": "pg", "port": "5432",
		"dbname": "postgres", "user": "postgres", "password": "smoke"}
	svc := run(t, net, "service", image, envOf(t, wired["database"], values), "-p", "127.0.0.1::8080")
	addr := strings.TrimSpace(docker(t, "port", svc, "8080/tcp"))
	addr = "http://" + strings.Split(addr, "\n")[0]
	call := func(method, path, body string) (int, string) {
		req, _ := http.NewRequest(method, addr+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "text/plain")
		res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
		if err != nil {
			return 0, err.Error()
		}
		defer func() { _ = res.Body.Close() }()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	eventually(t, 180*time.Second, "GET /healthz never answered 200", func() bool { c, _ := call("GET", "/healthz", ""); return c == 200 })
	if c, b := call("PUT", "/items/smoke", "hello from the smoke"); c/100 != 2 {
		t.Fatalf("PUT /items/smoke: %d %s\n%s", c, b, logs(svc))
	}
	if c, b := call("GET", "/items/smoke", ""); c != 200 || b != "hello from the smoke" {
		t.Fatalf("GET /items/smoke: %d %q\n%s", c, b, logs(svc))
	}
	if c, b := call("GET", "/items/absent", ""); c != 404 {
		t.Fatalf("GET /items/absent: %d %q, want 404", c, b)
	}
}

// smokeWorker runs a JetStream server with the stream jobs and the worker on
// net, the worker reading the jobs configuration's outputs; a message
// published to the stream is logged and acknowledged.
func smokeWorker(t *testing.T, net, image string, wired map[string]map[string]string) {
	run(t, net, "nats", smokeNATS, nil, "--", "-js")
	natsCLI := func(args ...string) (string, error) {
		out, err := exec.Command("docker", append([]string{"run", "--rm", "--network", net, smokeNATSBox, "nats", "--server", "nats://nats:4222"}, args...)...).CombinedOutput()
		return string(out), err
	}
	eventually(t, 60*time.Second, "the stream jobs was never created", func() bool {
		_, err := natsCLI("stream", "add", "jobs", "--subjects", "jobs.>", "--storage", "file", "--replicas", "1", "--retention", "limits", "--defaults")
		return err == nil
	})
	values := map[string]string{"NATS_URL": "nats://nats:4222", "NATS_STREAM": "jobs", "NATS_SUBJECTS": "jobs.>"}
	worker := run(t, net, "worker", image, envOf(t, wired["jobs"], values))
	eventually(t, 180*time.Second, "the worker never started consuming jobs", func() bool { return strings.Contains(logs(worker), "consuming jobs") })
	payload := "smoke-" + smokeSuffix()
	if out, err := natsCLI("pub", "jobs.created", payload); err != nil {
		t.Fatalf("nats pub: %v\n%s", err, out)
	}
	eventually(t, 60*time.Second, "the worker never logged "+payload, func() bool { return strings.Contains(logs(worker), payload) })
	eventually(t, 30*time.Second, "the worker never acknowledged "+payload, func() bool {
		out, err := natsCLI("consumer", "info", "jobs", "worker", "--json")
		var info struct {
			AckFloor struct {
				Stream uint64 `json:"stream_seq"`
			} `json:"ack_floor"`
			Pending int `json:"num_ack_pending"`
		}
		return err == nil && json.Unmarshal([]byte(out), &info) == nil && info.AckFloor.Stream >= 1 && info.Pending == 0
	})
}

// envOf is the -e flags of a container reading values, each under the
// variable wired names it; a key wired names but values lacks fails t.
func envOf(t *testing.T, wired map[string]string, values map[string]string) []string {
	t.Helper()
	var env []string
	for name, key := range wired {
		v, ok := values[key]
		if !ok {
			t.Fatalf("the smoke gives no value for the wired key %s (%s)", key, name)
		}
		env = append(env, name+"="+v)
	}
	slices.Sort(env)
	return env
}

// run starts image detached on net under alias, with env and extra docker
// run flags (args after "--" go to the image), removed when t ends; prints
// the container id.
func run(t *testing.T, net, alias, image string, env []string, extra ...string) string {
	t.Helper()
	args := []string{"run", "-d", "--network", net, "--network-alias", alias}
	for _, e := range env {
		args = append(args, "-e", e)
	}
	flags, cmd := extra, []string(nil)
	if i := slices.Index(extra, "--"); i >= 0 {
		flags, cmd = extra[:i], extra[i+1:]
	}
	args = append(append(append(args, flags...), image), cmd...)
	id := strings.TrimSpace(docker(t, args...))
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("%s logs:\n%s", alias, logs(id))
		}
		_ = exec.Command("docker", "rm", "-f", id).Run()
	})
	return id
}

// docker runs docker args and prints its standard output; a failure fails t
// with both streams. Only stdout is returned: docker run writes its pull
// progress to stderr, which must never leak into a container id.
func docker(t *testing.T, args ...string) string {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd := exec.Command("docker", args...)
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("docker %s: %v\n%s%s", strings.Join(args, " "), err, out.String(), errOut.String())
	}
	return out.String()
}

// logs is what container id printed.
func logs(id string) string {
	out, _ := exec.Command("docker", "logs", id).CombinedOutput()
	return string(out)
}

// eventually polls ok every second until it holds or wait passes, failing t
// with why then.
func eventually(t *testing.T, wait time.Duration, why string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(wait); !ok(); time.Sleep(time.Second) {
		if time.Now().After(end) {
			t.Fatalf("%s within %s", why, wait)
		}
	}
}

// smokeName is a Docker name for what, unique to this run.
func smokeName(t *testing.T, what string) string {
	t.Helper()
	return fmt.Sprintf("pacto-smoke-%s-%s", strings.ReplaceAll(what, "/", "-"), smokeSuffix())
}

func smokeSuffix() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
