package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// The values only a starter reads: the pinned provider package whose
// schema types its parameters, and the kinds a person picks from it.
const (
	starterProvider = "provider"
	starterKinds    = "kinds"
)

// hostedOutputs is the value only the hosted check reads: the outputs of
// the offering the producer makes (as its producers file spells them),
// whose one connection Secret the producer may compose.
const hostedOutputs = "offeringOutputs"

// offeringOutputs is c without the hostedOutputs value, and the outputs it
// names; a value that is not an outputs block is ArgumentInvalid.
func offeringOutputs(c block.Change) (block.Change, producer.Outputs, error) {
	var out producer.Outputs
	v, ok := valuesOf(c)[hostedOutputs]
	if !ok {
		return c, out, nil
	}
	raw, _ := json.Marshal(v) // decoded JSON values always marshal
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return c, out, refusal.New(refusal.ArgumentInvalid, hostedOutputs, "the outputs of the offering the producer makes, as its producers file spells them: "+err.Error())
	}
	edit := *c.Edit
	edit.Values = maps.Clone(edit.Values)
	delete(edit.Values, hostedOutputs)
	c.Edit = &edit
	return c, out, nil
}

// hosted is c with the files of the hosted producer it plans: a scratch
// start's folder (a chart when it holds Chart.yaml, else the person's own
// files), a starter when the values name a base with no files, else the
// hosted files of the head. Any other start is not registered.
func (pl producerPlanner) hosted(ctx context.Context, c block.Change, head map[string][]byte) (block.Change, map[string][]byte, error) {
	switch c.Start.Name() {
	case "scratch":
		files, err := readScratch(c.Start.Scratch.Dir)
		if err != nil {
			return c, nil, err
		}
		base := producer.BaseOwn
		if files["Chart.yaml"] != nil {
			base = producer.BaseChart
		}
		return withHosted(c, base, files), files, nil
	case "":
	default:
		return c, nil, block.NoStart(c)
	}
	h, _ := valuesOf(c)["hosted"].(map[string]any)
	if base, _ := h["base"].(string); base != "" && base != producer.BaseOwn && h["files"] == nil {
		return pl.starter(ctx, c, base)
	}
	files := maps.Clone(head)
	delete(files, producer.File)
	delete(files, producer.RemovalFile) // an edit over a removed head publishes it again
	return c, files, nil
}

// valuesOf is the values c's edit sets, nil when it sets none.
func valuesOf(c block.Change) map[string]any {
	if c.Edit == nil {
		return nil
	}
	return c.Edit.Values
}

// starter drafts the starter files on base for c, from the provider
// package and the kinds its values name, read through the schema port.
func (pl producerPlanner) starter(ctx context.Context, c block.Change, base string) (block.Change, map[string][]byte, error) {
	values := maps.Clone(c.Edit.Values)
	provider, _ := values[starterProvider].(string)
	var kinds []string
	for _, k := range asList(values[starterKinds]) {
		s, _ := k.(string)
		kinds = append(kinds, s)
	}
	delete(values, starterProvider)
	delete(values, starterKinds)
	edit := *c.Edit
	edit.Values, c.Edit = values, &edit
	var schema producer.Schema
	if base != producer.BaseChart {
		d := producer.Doc{Kind: "Producer", Name: c.Name, Spec: producer.Spec{Type: producer.TypeProvider, Package: provider}}
		if r := producer.Check(d); provider == "" || slices.ContainsFunc(r, func(r refusal.Refusal) bool { return r.Code == refusal.BlockRefNotPinned }) {
			return c, nil, refusal.New(refusal.BlockRefNotPinned, starterProvider, "a starter reads the provider package its parameters come from: name it pinned with @sha256:<digest>")
		}
		var err error
		if schema, err = pl.schema(ctx, d, block.Target{}); err != nil {
			return c, nil, refusal.New(refusal.RegistryUnreadable, starterProvider, "reading the schema of "+provider+": "+err.Error())
		}
	}
	files, refused := producer.Starter(c.Name, base, schema, kinds, hostedLabels(c.Name))
	if len(refused) > 0 {
		return c, nil, &refused[0]
	}
	return withHosted(c, base, files), files, nil
}

// withHosted is c with its values naming the hosted type, base and files.
func withHosted(c block.Change, base string, files map[string][]byte) block.Change {
	edit := block.Edit{}
	if c.Edit != nil {
		edit = *c.Edit
	}
	edit.Values = maps.Clone(edit.Values)
	if edit.Values == nil {
		edit.Values = map[string]any{}
	}
	paths := make([]any, 0, len(files))
	for _, p := range slices.Sorted(maps.Keys(files)) {
		paths = append(paths, p)
	}
	edit.Values["type"], edit.Values["hosted"] = producer.TypeHosted, map[string]any{"base": base, "files": paths}
	c.Edit = &edit
	return c
}

// hostedLabels are the labels every object a hosted producer named name
// composes carries.
func hostedLabels(name string) map[string]string {
	return map[string]string{block.LabelManagedBy: block.ManagedBy, block.LabelBlock: name}
}

// errScratchBounds stops a scratch folder over the hosted bounds.
var errScratchBounds = errors.New("over the bounds")

// readScratch reads the regular files of dir, by slash path: more files or
// bytes than a hosted producer holds are refused, never read past the
// bound, and so are a link, a file named as the declaration and an empty
// folder.
func readScratch(dir string) (map[string][]byte, error) {
	files, total := map[string][]byte{}, int64(0)
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case e.IsDir():
			return nil
		case !e.Type().IsRegular():
			return errors.New(p + " is no regular file")
		}
		if len(files) == producer.MaxHostedFiles {
			return errScratchBounds
		}
		f, err := os.Open(p)
		var data []byte
		if err == nil {
			data, err = io.ReadAll(io.LimitReader(f, producer.MaxHostedBytes-total+1))
			_ = f.Close()
		}
		if err != nil {
			return err
		}
		if total += int64(len(data)); total > producer.MaxHostedBytes {
			return errScratchBounds
		}
		rel, _ := filepath.Rel(dir, p) // p is under dir
		files[filepath.ToSlash(rel)] = data
		return nil
	})
	switch {
	case errors.Is(err, errScratchBounds):
		return nil, refusal.New(refusal.ArgumentInvalid, "start", "a hosted producer holds at most 32 files of 1 MiB in all: "+dir+" holds more")
	case err != nil:
		return nil, refusal.New(refusal.ArgumentInvalid, "start", "reading "+dir+": "+err.Error())
	case len(files) == 0:
		return nil, refusal.New(refusal.ArgumentInvalid, "start", "The folder "+dir+" holds no file to host")
	case files[producer.File] != nil:
		return nil, refusal.New(refusal.ArgumentInvalid, "start", "The file "+producer.File+" is the declaration's own path: rename it in "+dir)
	}
	return files, nil
}

// charts reads the files of a chart a Release pins by digest, through the
// planner's registry.
func (pl producerPlanner) charts(ctx context.Context) producer.ChartReader {
	return func(ref string) (map[string][]byte, error) {
		r := block.ParseRef(strings.TrimPrefix(ref, "oci://"))
		if r.Digest == "" {
			return nil, errors.New("the chart ref names no digest")
		}
		b, err := pl.reg.Resolve(ctx, r)
		return b.Files, err
	}
}
