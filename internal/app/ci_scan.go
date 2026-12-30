package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/internal/ci"
	"github.com/trianalab/pacto/v5/internal/discover"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/publish"
)

// DefaultMaxScanAge is how old a scan pacto ci scan keeps: a day, so a daily
// schedule always refreshes it.
const DefaultMaxScanAge = 24 * time.Hour

// CIScanOptions holds options for `pacto ci scan`.
type CIScanOptions struct {
	// Root is the repository walked for pacto.yaml.
	Root string
	// RunningFrom is the base URL of a Pacto dashboard whose fleet snapshot
	// names the versions running anywhere; empty rescans the newest only.
	RunningFrom string
	// MaxScanAge is how old the newest signed scan of an image may be before
	// it is scanned again.
	MaxScanAge time.Duration
}

// CIScanResult is what pacto ci scan did, service by service.
type CIScanResult struct {
	Services []CIScanService `json:"services"`
	Notes    []string        `json:"notes,omitempty"`
}

// CIScanService is one service's rescan: the versions it read, every
// registry write and what it could not do.
type CIScanService struct {
	Service  string   `json:"service"`
	Dir      string   `json:"dir"`
	Versions []string `json:"versions"`
	Actions  []string `json:"actions"`
	Notes    []string `json:"notes,omitempty"`
}

// CIScan keeps the scans of every published service under opts.Root fresh:
// for its newest version and the versions running anywhere, each image is
// scanned again from its signed SBOM when its newest signed scan is older
// than opts.MaxScanAge, and gets the checkout's VEX documents it lacks.
// Pacto never scans itself: it runs a scanner on PATH.
func (s *Service) CIScan(ctx context.Context, opts CIScanOptions) (*CIScanResult, error) {
	res := &CIScanResult{Services: []CIScanService{}}
	walk, err := discover.Walk(ctx, opts.Root, func(dir string, err error) error {
		if dir == opts.Root {
			return err
		}
		res.Notes = append(res.Notes, "unreadable, skipped: "+err.Error())
		return nil
	})
	if err != nil {
		return nil, err
	}
	env := s.env()
	running, err := runningVersions(ctx, env.httpClient, opts.RunningFrom)
	if err != nil {
		return nil, err
	}
	reg := env.publishRegistry()
	for _, dir := range walk.Dirs {
		row, err := s.ciScanService(ctx, env, reg, dir, running, opts)
		if err != nil {
			return nil, err
		}
		if row != nil {
			row.Dir = relSlash(opts.Root, dir)
			res.Services = append(res.Services, *row)
		}
	}
	return res, nil
}

// ciScanService rescans the service of the folder dir; nil when its
// contract declares no publish section.
func (s *Service) ciScanService(ctx context.Context, env sysDeps, reg publish.Registry, dir string, running map[string][]string, opts CIScanOptions) (*CIScanService, error) {
	b, err := readLocalBundle(dir)
	if err != nil {
		return &CIScanService{Actions: []string{}, Notes: []string{"cannot read the contract: " + err.Error()}}, nil
	}
	c := b.Contract
	if c.Publish == nil {
		return nil, nil
	}
	row := &CIScanService{Service: c.Service.Name, Actions: []string{}}
	tags, err := reg.Tags(ctx, publish.Repo(c.Publish.Bundle))
	if err != nil {
		return nil, fmt.Errorf("%s: listing %s: %w", row.Service, publish.Repo(c.Publish.Bundle), err)
	}
	newest, err := oci.BestTag(tags, "")
	if err != nil {
		row.Notes = append(row.Notes, "no version published to "+publish.Repo(c.Publish.Bundle))
		return row, nil
	}
	row.Versions = append([]string{newest}, slices.DeleteFunc(slices.Clone(running[row.Service]), func(v string) bool { return v == newest })...)
	vex, err := readVEX(dir)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", row.Service, err)
	}
	tools := newExecTools(dir, env.run, reg)
	tools.scanPath = env.scanPath
	r, err := publish.Refresh(ctx, reg, tools, publish.RefreshInput{Publish: c.Publish, Service: row.Service, Owners: publish.DeclaredOwners(c), Versions: row.Versions, VEX: vex, MaxScanAge: opts.MaxScanAge})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", row.Service, err)
	}
	row.Actions, row.Notes = r.Actions, append(row.Notes, r.Notes...)
	return row, nil
}

// maxSnapshotBytes bounds the fleet snapshot read from a dashboard.
const maxSnapshotBytes = 64 << 20

// runningVersions reads the fleet snapshot of the dashboard at base and
// returns, by service, the versions some target runs, in snapshot order;
// nil when base is empty.
// ponytail: an anonymous read; a dashboard behind a login needs a token
// flag.
func runningVersions(ctx context.Context, client *http.Client, base string) (map[string][]string, error) {
	if base == "" {
		return nil, nil
	}
	url := strings.TrimSuffix(base, "/") + "/api/fleet/snapshot"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("--running-from %s: %s", ci.Redact(base), ci.Redact(err.Error()))
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("--running-from: %s", ci.Redact(err.Error()))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("--running-from %s: the fleet snapshot answered %s", ci.Redact(base), resp.Status)
	}
	var snap struct {
		Revisions map[string]struct {
			Service string `json:"service"`
			Version string `json:"version"`
		} `json:"revisions"`
		Targets map[string]struct {
			ContractRevision string `json:"contractRevision"`
		} `json:"targets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxSnapshotBytes)).Decode(&snap); err != nil {
		return nil, fmt.Errorf("--running-from %s: reading the fleet snapshot: %w", ci.Redact(base), err)
	}
	out := map[string][]string{}
	for _, k := range slices.Sorted(maps.Keys(snap.Targets)) {
		if r, ok := snap.Revisions[snap.Targets[k].ContractRevision]; ok && r.Version != "" && !slices.Contains(out[r.Service], r.Version) {
			out[r.Service] = append(out[r.Service], r.Version)
		}
	}
	return out, nil
}
