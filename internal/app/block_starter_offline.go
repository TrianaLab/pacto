package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/catalog/starter"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
)

// starterBase is the registry path every starter catalog entry is
// published under: <base><pack path> (catalogsrc.Entry.Repo).
const starterBase = "ghcr.io/trianalab/pacto/catalog/"

// starterOfflineNote is why a listing with no registry holds the starter
// catalog: it is the one this binary embeds, read with no network.
const starterOfflineNote = "no registry was given, so this lists the starter catalog this Pacto embeds, read offline: name a registry with --registry to list your organization's blocks"

// starterOffline is every bundle entry of the starter catalog this binary
// embeds (starter.FS) as a block at its published reference, pinned by its
// embedded digest: what pacto block list and get read with no registry, so
// the catalog and its prices show on a laptop with no network (cold test
// W8). As an import does, each reference to an earlier entry (catalog.yaml
// lists interfaces, then adapters, then offerings and golden paths) is
// pinned by that entry's digest. An entry whose bundle does not read is
// left out.
func starterOffline() []block.Block {
	var out []block.Block
	var pins []string // old, new pairs for strings.NewReplacer
	for _, e := range starter.Entries() {
		k, ok := catalogKinds[e.Kind]
		if !ok {
			continue // a package or a declaration entry is no bundle
		}
		b, err := starterEntryBlock(e, strings.NewReplacer(pins...))
		if err != nil || b.Kind != k {
			continue
		}
		pins = append(pins, contract.OCIScheme+b.Ref.Repo+":"+b.Ref.Version, contract.OCIScheme+b.Ref.Repo+"@"+b.Ref.Digest)
		out = append(out, b)
	}
	return out
}

// starterEntryBlock is the embedded bundle of e at its published reference,
// its files' references rewritten by pin.
func starterEntryBlock(e starter.Entry, pin *strings.Replacer) (block.Block, error) {
	fsys := fstest.MapFS{}
	err := fs.WalkDir(starter.FS, e.Path, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(starter.FS, p)
		fsys[strings.TrimPrefix(p, e.Path+"/")] = &fstest.MapFile{Data: []byte(pin.Replace(string(data)))}
		return err
	})
	if err != nil {
		return block.Block{}, err
	}
	raw := fsys["pacto.yaml"]
	if raw == nil {
		return block.Block{}, fmt.Errorf("%s holds no pacto.yaml", e.Path)
	}
	c, err := contract.Parse(bytes.NewReader(raw.Data))
	if err != nil {
		return block.Block{}, fmt.Errorf("%s: %w", e.Path, err)
	}
	path := catalogpack.Entry{Name: e.Name, Kind: e.Kind, Interface: e.Interface, Adapter: e.Adapter}.Path()
	b := blockOf(block.Ref{Repo: starterBase + path, Version: e.Version}, &contract.Bundle{Contract: c, RawYAML: raw.Data, FS: fsys})
	b.Ref.Digest = embeddedDigest(b.Files)
	return b, nil
}

// embeddedDigest pins an embedded bundle by its own bytes: the sha256 of
// every file's path and content in path order. It is no registry's digest,
// so a reference a registry pinned never matches it and is read there.
func embeddedDigest(files map[string][]byte) string {
	h := sha256.New()
	for _, p := range slices.Sorted(maps.Keys(files)) {
		_, _ = fmt.Fprintf(h, "%s\x00%d\x00", p, len(files[p]))
		_, _ = h.Write(files[p])
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// starterOfflineBlock is the embedded starter block r names, by tag or by
// its embedded digest, false when r names none or pins a registry's digest
// (the registry's bytes decide then).
func starterOfflineBlock(r block.Ref) (block.Block, bool) {
	if !strings.HasPrefix(r.Repo, starterBase) {
		return block.Block{}, false
	}
	for _, b := range starterOffline() {
		if b.Ref.Repo == r.Repo && (r.Version == "" || b.Ref.Version == r.Version) && (r.Digest == "" || r.Digest == b.Ref.Digest) {
			return b, true
		}
	}
	return block.Block{}, false
}

// starterOfflineList is one page of starterOffline of q's kind and name,
// from q's cursor (an index), said as read offline.
func starterOfflineList(q block.ListQuery) block.ListPage {
	all := slices.DeleteFunc(starterOffline(), func(b block.Block) bool {
		return q.Kind != "" && b.Kind != q.Kind || q.Q != "" && !strings.Contains(strings.ToLower(b.Name), strings.ToLower(q.Q))
	})
	start, _ := strconv.Atoi(q.Cursor)
	start = min(max(start, 0), len(all))
	limit := q.Limit
	if limit <= 0 || limit > block.MaxListPage {
		limit = block.MaxListPage
	}
	end := min(start+limit, len(all))
	page := block.ListPage{Blocks: all[start:end], Limitations: []string{starterOfflineNote}}
	if end < len(all) {
		page.Next = strconv.Itoa(end)
	}
	return page
}
