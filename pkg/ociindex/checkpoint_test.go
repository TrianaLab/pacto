package ociindex

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"
)

// memStore is a CheckpointStore in memory: refs newest first, and the refs
// whose signature does not verify.
type memStore struct {
	refs     []string
	payloads map[string][]byte
	forged   map[string]bool
	listErr  error
	saveErr  error
}

func (m *memStore) Save(_ context.Context, payload []byte) error {
	if m.saveErr != nil {
		return m.saveErr
	}
	ref := strings.Repeat("c", len(m.refs)+1)
	m.refs = append([]string{ref}, m.refs...)
	if m.payloads == nil {
		m.payloads = map[string][]byte{}
	}
	m.payloads[ref] = payload
	return nil
}

func (m *memStore) List(context.Context) ([]string, error) { return m.refs, m.listErr }

func (m *memStore) Load(_ context.Context, ref string) ([]byte, error) {
	if m.forged[ref] {
		return nil, errors.New("no signature verifies")
	}
	return m.payloads[ref], nil
}

func TestACheckpointRestartsWithADelta(t *testing.T) {
	f, opts := aged()
	ctx := t.Context()
	ix := New(f, opts)
	if err := ix.Sync(ctx, repoPath); err != nil {
		t.Fatal(err)
	}
	if err := ix.Notify(repoPath, digestOf("b1")); err != nil { // pending survives the restart
		t.Fatal(err)
	}
	ix.repo("never/synced")
	store := &memStore{}
	if err := ix.SaveCheckpoint(ctx, store); err != nil {
		t.Fatal(err)
	}

	again := New(f, opts)
	ref, err := again.LoadCheckpoint(ctx, store)
	if err != nil || ref != "c" {
		t.Fatalf("ref = %q, %v", ref, err)
	}
	for _, q := range []Query{{}, {Kind: "record"}} {
		want, got := all(t, ix, q), all(t, again, q)
		if !reflect.DeepEqual(want.Entries, got.Entries) || !reflect.DeepEqual(ix.Count(q).Buckets, again.Count(q).Buckets) {
			t.Fatalf("restored %+v, want %+v", got, want)
		}
	}
	ws, _ := ix.Summaries(Query{})
	gs, _ := again.Summaries(Query{})
	if !reflect.DeepEqual(ws.Summaries, gs.Summaries) {
		t.Fatalf("summaries %+v, want %+v", gs, ws)
	}
	manifests := f.count("manifest")
	f.tag(repoPath, "v2", desc("b2", "bundle", t0))
	if err := again.Sync(ctx, repoPath); err != nil {
		t.Fatal(err)
	}
	if got := f.count("manifest") - manifests; got != 1 {
		t.Fatalf("the restart read %d manifests, want 1 (the new tag)", got)
	}
	if p := all(t, again, Query{}); !p.Complete || len(p.Entries) != 4 {
		t.Fatalf("after the delta = %+v", p)
	}
}

func TestAForgedCheckpointIsSkippedAndLogged(t *testing.T) {
	ctx := t.Context()
	ix := New(seed(), Options{})
	if err := ix.Sync(ctx, repoPath); err != nil {
		t.Fatal(err)
	}
	store := &memStore{}
	if err := ix.SaveCheckpoint(ctx, store); err != nil {
		t.Fatal(err)
	}
	store.refs = append([]string{"garbage", "forged"}, store.refs...)
	store.payloads["garbage"] = []byte("not gzip")
	store.forged = map[string]bool{"forged": true}
	var log bytes.Buffer
	again := New(seed(), Options{Logger: slog.New(slog.NewTextHandler(&log, nil))})
	ref, err := again.LoadCheckpoint(ctx, store)
	if err != nil || ref != "c" {
		t.Fatalf("ref = %q, %v", ref, err)
	}
	if !strings.Contains(log.String(), "ref=forged") || !strings.Contains(log.String(), "ref=garbage") {
		t.Fatalf("log = %s", log.String())
	}
	if len(all(t, again, Query{}).Entries) != 7 {
		t.Fatal("the verified checkpoint was not restored")
	}
	if _, err := again.LoadCheckpoint(ctx, store); !errors.Is(err, ErrNotEmpty) {
		t.Fatalf("second load: err = %v", err)
	}
}

func TestNoCheckpointVerifies(t *testing.T) {
	ctx := t.Context()
	ix := New(seed(), Options{Logger: slog.New(slog.DiscardHandler)})
	if _, err := ix.LoadCheckpoint(ctx, &memStore{refs: []string{"x"}, forged: map[string]bool{"x": true}}); !errors.Is(err, ErrNoCheckpoint) {
		t.Fatalf("err = %v", err)
	}
	if _, err := ix.LoadCheckpoint(ctx, &memStore{listErr: errors.New("401")}); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err = %v", err)
	}
	if err := ix.SaveCheckpoint(ctx, &memStore{saveErr: errors.New("403")}); err == nil {
		t.Fatal("a failed save read as saved")
	}
	ix.opts.Now = func() time.Time { return time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC) }
	if err := ix.Sync(ctx, repoPath); err != nil {
		t.Fatal(err)
	}
	if err := ix.SaveCheckpoint(ctx, &memStore{}); err == nil {
		t.Fatal("an unencodable checkpoint was saved")
	}
}

func gz(t *testing.T, v any) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if err := json.NewEncoder(zw).Encode(v); err != nil {
		t.Fatal(err)
	}
	_ = zw.Close()
	return buf.Bytes()
}

func TestRestoreRefuses(t *testing.T) {
	entry := &Entry{Digest: digestOf("a")}
	for _, tc := range []struct {
		name    string
		payload []byte
		opts    Options
		want    string
	}{
		{"not gzip", []byte("x"), Options{}, "the checkpoint"},
		{"not json", gz(t, "x"), Options{}, "cannot unmarshal"},
		{"version", gz(t, map[string]int{"version": 2}), Options{}, "version 2"},
		{"cold keys", gz(t, checkpoint{Version: 1, Repos: []repoCheckpoint{{Path: repoPath, ColdKeys: []byte{1}}}}), Options{}, "32 bytes"},
		{"no digest", gz(t, checkpoint{Version: 1, Repos: []repoCheckpoint{{Path: repoPath, Entries: []*Entry{{}}}}}), Options{}, "no digest"},
		{"entries", gz(t, checkpoint{Version: 1, Repos: []repoCheckpoint{{Path: repoPath, Entries: []*Entry{entry, {Digest: digestOf("b")}}}}}),
			Options{MaxEntries: 1}, ErrFull.Error()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ix := New(newFake(), tc.opts)
			if err := ix.Restore(tc.payload); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if len(ix.repos) != 0 {
				t.Fatal("a refused checkpoint changed the index")
			}
		})
	}
	ix := New(newFake(), Options{})
	ix.repo(repoPath)
	if err := ix.Restore(gz(t, checkpoint{Version: 1})); !errors.Is(err, ErrNotEmpty) {
		t.Fatalf("err = %v", err)
	}
}
