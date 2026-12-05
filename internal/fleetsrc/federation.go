package fleetsrc

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/pkg/boundio"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

var codeShape = regexp.MustCompile(`^[A-Za-z_]{1,64}$`)

// maxFederationBytes bounds one child's answer: MaxFederatedServices rows.
const maxFederationBytes = 16 << 20

// InstallationSpec is one child installation: its dashboard URL and the
// fleet-read token it minted for this parent (empty sends none).
type InstallationSpec struct {
	Name, URL, Token string
}

// InstallationSource reads one child installation's fleet, read only, with
// the child's fleet-read token. It is not advisory: an unread child makes
// the parent's answers partial and is named, never an empty list.
type InstallationSource struct {
	spec InstallationSpec
	// path is the federation path up to and including this installation.
	path   []string
	client *http.Client
	now    func() time.Time
}

// NewInstallationSource reads spec on behalf of the installations on path
// (root first, this installation last; its identity when it has one) with
// client (sourceClient when nil).
func NewInstallationSource(spec InstallationSpec, path []string, client *http.Client, now func() time.Time) *InstallationSource {
	return &InstallationSource{spec: spec, path: path, client: cmp.Or(client, sourceClient()), now: now}
}

// sourceClient is the client a source reads its configured URL with when
// none is injected: 10 s timeout, redirects refused, so a source answers
// from the address a person set and never waits forever.
func sourceClient() *http.Client {
	return &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// ID implements [fleet.Source].
func (s *InstallationSource) ID() string { return fleet.SourceKindInstallation + ":" + s.spec.Name }

// Kind implements [fleet.Source].
func (s *InstallationSource) Kind() string { return fleet.SourceKindInstallation }

// Collect reads the child. An unreachable child, or one that refuses, is
// unavailable with why; a refusal this Pacto does not catalogue comes from a
// newer child, so it is named as one.
func (s *InstallationSource) Collect(ctx context.Context) (*fleet.Collection, error) {
	at := s.now()
	a, code, err := s.read(ctx)
	if err != nil {
		col := &fleet.Collection{State: &fleet.SourceState{Status: fleet.SourceUnavailable, ObservedAt: &at,
			Error: &fleet.SourceError{Code: cmp.Or(code, fleet.InstallationUnread), Message: err.Error()}}}
		if _, known := refusal.Parse(code); code != "" && !known {
			col.State.Status = fleet.SourcePartial
			col.Limitations = []fleet.Limitation{{Code: fleet.LimitationInstallationNewer, Source: s.ID(),
				Message: "installation " + s.spec.Name + " answered " + code + ", a code this Pacto does not know: it runs a newer Pacto, so its answer is partial"}}
		}
		return col, nil
	}
	return &fleet.Collection{Installation: a}, nil
}

// read GETs the child's federation answer; code is the refusal code it
// answered with, if any.
func (s *InstallationSource) read(ctx context.Context) (*fleet.FederationAnswer, string, error) {
	if err := CheckTokenURL(fleet.SourceKindInstallation, s.spec.URL, s.spec.Token); err != nil {
		return nil, "", fmt.Errorf("installation %s: %w", s.spec.Name, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(s.spec.URL, "/")+"/api/fleet/federation", nil)
	if err != nil {
		return nil, "", fmt.Errorf("installation %s: %w", s.spec.Name, err)
	}
	req.Header.Set(fleet.FederationPathHeader, strings.Join(s.path, ","))
	if s.spec.Token != "" {
		req.Header.Set("Authorization", "Bearer "+s.spec.Token)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("installation %s is unreachable", s.spec.Name)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := boundio.ReadAll(resp.Body, maxFederationBytes)
	if resp.StatusCode != http.StatusOK {
		// The child's text is not trusted: only a code-shaped code is kept.
		var r struct{ Code string }
		if _ = json.Unmarshal(body, &r); !codeShape.MatchString(r.Code) {
			r.Code = ""
		}
		return nil, r.Code, fmt.Errorf("installation %s answered %d %s", s.spec.Name, resp.StatusCode, r.Code)
	}
	if errors.Is(err, boundio.ErrTooLarge) {
		return nil, "", fmt.Errorf("installation %s sent an answer %w", s.spec.Name, err)
	}
	var a fleet.FederationAnswer
	if err := json.Unmarshal(body, &a); err != nil {
		return nil, "", fmt.Errorf("installation %s sent no federation answer", s.spec.Name)
	}
	return &a, "", nil
}
