package ociindex

import (
	"cmp"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

// DefaultWebhookBody bounds one webhook request body.
const DefaultWebhookBody = 1 << 20

// Webhook turns registry notifications into [Index.Notify] calls. It reads
// the two formats Pacto supports: OCI distribution notification envelopes
// (CNCF distribution, sent with "Authorization: Bearer <secret>" from the
// endpoint's headers) and GitHub package events for GHCR (sent with
// X-Hub-Signature-256, an HMAC of the body under the secret). Only push and
// published events of repositories the index already holds are noted; the
// consumer's next Sync reads them. Mounting the handler is the consumer's.
type Webhook struct {
	Index *Index
	// Registry is the host every event of this endpoint is filed under: one
	// endpoint per registry, so no event names the host it is read from.
	Registry string
	// Secret is the shared secret; with none every request is refused.
	Secret []byte
	// MaxBody bounds a request body; zero is DefaultWebhookBody.
	MaxBody int64
}

// distributionEnvelope is the part of a distribution notification read.
type distributionEnvelope struct {
	Events []struct {
		Action string `json:"action"`
		Target struct {
			Digest     string `json:"digest"`
			Repository string `json:"repository"`
		} `json:"target"`
	} `json:"events"`
}

// packageEvent is the part of a GitHub package event read.
type packageEvent struct {
	Action  string `json:"action"`
	Package struct {
		Name           string                 `json:"name"`
		Namespace      string                 `json:"namespace"`
		PackageType    string                 `json:"package_type"`
		Owner          struct{ Login string } `json:"owner"`
		PackageVersion struct {
			Name              string `json:"name"`
			ContainerMetadata struct {
				Tag struct{ Digest string } `json:"tag"`
			} `json:"container_metadata"`
		} `json:"package_version"`
	} `json:"package"`
}

// ServeHTTP implements http.Handler: 202 once the events are noted.
func (h Webhook) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	limit := h.MaxBody
	if limit <= 0 {
		limit = DefaultWebhookBody
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, req.Body, limit))
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		http.Error(w, "the body passes its bound", http.StatusRequestEntityTooLarge)
		return
	case err != nil:
		http.Error(w, "unreadable body", http.StatusBadRequest)
		return
	case !h.authentic(req, body):
		http.Error(w, "the shared secret does not match", http.StatusUnauthorized)
		return
	}
	pushes, err := parseEvents(req.Header.Get("X-GitHub-Event"), body)
	if err != nil {
		http.Error(w, "unreadable event: "+err.Error(), http.StatusBadRequest)
		return
	}
	for _, p := range pushes {
		path := h.Registry + "/" + p[0]
		if !h.Index.indexed(path) {
			continue // the webhook never adds a repository to the index
		}
		if err := h.Index.Notify(path, p[1]); err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
	}
	w.WriteHeader(http.StatusAccepted)
}

// authentic checks the shared secret: GitHub's body HMAC when the request
// carries one, the bearer token otherwise.
func (h Webhook) authentic(req *http.Request, body []byte) bool {
	if len(h.Secret) == 0 {
		return false
	}
	if sig, ok := strings.CutPrefix(req.Header.Get("X-Hub-Signature-256"), "sha256="); ok {
		got, err := hex.DecodeString(sig)
		mac := hmac.New(sha256.New, h.Secret)
		mac.Write(body)
		return err == nil && hmac.Equal(got, mac.Sum(nil))
	}
	token, ok := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
	return ok && subtle.ConstantTimeCompare([]byte(token), h.Secret) == 1
}

// parseEvents returns the {repository, digest} of every push in body.
func parseEvents(githubEvent string, body []byte) ([][2]string, error) {
	if githubEvent != "" {
		return parsePackage(githubEvent, body)
	}
	var env distributionEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, err
	}
	var out [][2]string
	for _, e := range env.Events {
		if e.Action == "push" && e.Target.Digest != "" && e.Target.Repository != "" {
			out = append(out, [2]string{e.Target.Repository, e.Target.Digest})
		}
	}
	return out, nil
}

// parsePackage reads a GitHub package event: a published container version.
func parsePackage(githubEvent string, body []byte) ([][2]string, error) {
	var e packageEvent
	if err := json.Unmarshal(body, &e); err != nil {
		return nil, err
	}
	p := e.Package
	digest := p.PackageVersion.ContainerMetadata.Tag.Digest
	if digest == "" && strings.HasPrefix(p.PackageVersion.Name, "sha256:") {
		digest = p.PackageVersion.Name
	}
	owner := strings.ToLower(cmp.Or(p.Namespace, p.Owner.Login))
	if githubEvent != "package" || e.Action != "published" || !strings.EqualFold(p.PackageType, "container") || digest == "" || owner == "" || p.Name == "" {
		return nil, nil
	}
	return [][2]string{{owner + "/" + strings.ToLower(p.Name), digest}}, nil
}
