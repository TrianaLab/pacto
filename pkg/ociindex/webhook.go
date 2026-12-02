package ociindex

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// DefaultWebhookBody bounds one webhook request body.
const DefaultWebhookBody = 1 << 20

// Webhook turns registry notifications into [Index.Notify] calls. It reads
// the formats Pacto supports: OCI distribution notification envelopes (CNCF
// distribution, sent with "Authorization: Bearer <secret>" from the
// endpoint's headers), Harbor PUSH_ARTIFACT events (its auth header set to
// "Bearer <secret>"), Quay repo_push notifications (bearer too) and GitHub
// package events for GHCR (sent with X-Hub-Signature-256, an HMAC of the body
// under the secret). Only manifest and index pushes of repositories the index
// already holds are noted; blob and layer pushes are ignored. The consumer's
// next Sync reads them. Mounting the handler is the consumer's.
//
// ponytail: ECR reaches a webhook only through EventBridge (an AWS-signed
// envelope, no shared secret); add it when an installation runs ECR without
// a periodic Sync.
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

// MaxWebhookTags bounds the tags of one Quay notification resolved to
// digests; the rest wait for the next Sync's tag delta.
const MaxWebhookTags = 16

// manifestTypes are the pushes a distribution notification is noted for.
var manifestTypes = map[string]bool{
	"application/vnd.oci.image.manifest.v1+json":                true,
	"application/vnd.oci.image.index.v1+json":                   true,
	"application/vnd.docker.distribution.manifest.v2+json":      true,
	"application/vnd.docker.distribution.manifest.list.v2+json": true,
}

// registryEvent is the part read of a distribution envelope (events), a
// Harbor event (type, event_data) and a Quay notification (repository,
// updated_tags): their top-level keys do not overlap, so one decode reads
// all three.
type registryEvent struct {
	Events []struct {
		Action string `json:"action"`
		Target struct {
			MediaType  string `json:"mediaType"`
			Digest     string `json:"digest"`
			Repository string `json:"repository"`
		} `json:"target"`
	} `json:"events"`
	Type      string `json:"type"`
	EventData struct {
		Resources  []struct{ Digest string } `json:"resources"`
		Repository struct {
			RepoFullName string `json:"repo_full_name"`
		} `json:"repository"`
	} `json:"event_data"`
	Repository  string   `json:"repository"`
	UpdatedTags []string `json:"updated_tags"`
}

// push is one noted push: a digest, or a tag (Quay) resolved before noting.
type push struct{ repository, digest, tag string }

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
		path := h.Registry + "/" + p.repository
		if !h.Index.indexed(path) {
			continue // the webhook never adds a repository to the index
		}
		if err := h.note(req.Context(), path, p); err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
	}
	w.WriteHeader(http.StatusAccepted)
}

// note marks the push for the next Sync, reading a tag's digest first.
func (h Webhook) note(ctx context.Context, path string, p push) error {
	if p.digest == "" {
		d, err := h.Index.reg.Manifest(ctx, path, p.tag)
		if err != nil {
			return fmt.Errorf("resolving %s:%s: %w", path, p.tag, err)
		}
		p.digest = d.Digest
	}
	return h.Index.Notify(path, p.digest)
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

// parseEvents returns every manifest push in body.
func parseEvents(githubEvent string, body []byte) ([]push, error) {
	if githubEvent != "" {
		return parsePackage(githubEvent, body)
	}
	var e registryEvent
	if err := json.Unmarshal(body, &e); err != nil {
		return nil, err
	}
	var out []push
	for _, ev := range e.Events {
		t := ev.Target
		if ev.Action == "push" && manifestTypes[t.MediaType] && t.Digest != "" && t.Repository != "" {
			out = append(out, push{repository: t.Repository, digest: t.Digest})
		}
	}
	if repo := e.EventData.Repository.RepoFullName; e.Type == "PUSH_ARTIFACT" && repo != "" {
		for _, r := range e.EventData.Resources {
			if r.Digest != "" {
				out = append(out, push{repository: repo, digest: r.Digest})
			}
		}
	}
	if e.Repository != "" {
		for _, tag := range e.UpdatedTags[:min(len(e.UpdatedTags), MaxWebhookTags)] {
			out = append(out, push{repository: e.Repository, tag: tag})
		}
	}
	return out, nil
}

// parsePackage reads a GitHub package event: a published container version.
func parsePackage(githubEvent string, body []byte) ([]push, error) {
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
	return []push{{repository: owner + "/" + strings.ToLower(p.Name), digest: digest}}, nil
}
