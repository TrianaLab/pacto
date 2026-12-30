package auditlog

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/words"
)

// Export formats.
const (
	FormatNDJSON = "ndjson"
	FormatCSV    = "csv"
)

// MaxExport bounds one export: past it the reader narrows the filters, so an
// export is never silently cut.
const MaxExport = 100000

// ErrExportTooLarge is returned when the filters select more than MaxExport
// events.
var ErrExportTooLarge = fmt.Errorf("the filters select more than %s: narrow them before exporting", words.Count(MaxExport, "event", "events"))

// csvHeader is the CSV column order; ReadExport reads it back by name.
var csvHeader = []string{"time", "registry", "repository", "digest", "subject", "dangling", "kind", "action", "actor", "object", "verdict", "tags"}

// csvWhere are the columns after csvHeader that say where an event happened:
// its environment and cluster. Write always writes them; ReadExport reads
// them when present, so an export written before them still verifies.
var csvWhere = []string{"environment", "cluster"}

// csvAccepted is the last column: what an approval accepted (Event.Accepted,
// a JSON array as its annotation is), read when present as csvWhere is.
const csvAccepted = "accepted"

// csvApprovedPast follows it: what an approval approved past
// (Event.ApprovedPast), read when present as csvAccepted is.
const csvApprovedPast = "approvedPast"

// Collect reads every event f selects, past every page, newest first. It
// refuses more than MaxExport events. The returned page is the first one, for
// its counts and completeness.
func (rd Reader) Collect(f Filter, visible func(string) bool) ([]Event, Page, error) {
	f.Limit, f.Cursor = MaxLimit, ""
	first, _ := rd.Read(f, visible) // an empty cursor always decodes
	if first.Total > MaxExport {
		return nil, first, ErrExportTooLarge
	}
	out, p := first.Events, first
	for p.Next != "" {
		f.Cursor = p.Next
		p, _ = rd.Read(f, visible) // a cursor Read issued always decodes
		out = append(out, p.Events...)
	}
	return out, first, nil
}

// Write writes events as format (FormatNDJSON or FormatCSV).
func Write(w io.Writer, format string, events []Event) error {
	switch format {
	case FormatNDJSON:
		enc := json.NewEncoder(w)
		for _, e := range events {
			if err := enc.Encode(e); err != nil {
				return err
			}
		}
		return nil
	case FormatCSV:
		cw := csv.NewWriter(w)
		_ = cw.Write(append(append(slices.Clone(csvHeader), csvWhere...), csvAccepted, csvApprovedPast)) // errors surface in Flush
		for _, e := range events {
			_ = cw.Write([]string{e.Time.UTC().Format(time.RFC3339Nano), e.Registry, e.Repository, e.Digest, e.Subject, strconv.FormatBool(e.Dangling),
				e.Kind, e.Action, e.Actor, e.Object, e.Verdict, strings.Join(e.Tags, " "), e.Environment, e.Cluster, acceptedValue(e.Accepted), acceptedValue(e.ApprovedPast)})
		}
		cw.Flush()
		return cw.Error()
	}
	return fmt.Errorf("unknown export format %q: use %s or %s", format, FormatNDJSON, FormatCSV)
}

// ReadExport reads back a file Write wrote, in either format: a first byte
// '{' reads NDJSON, anything else CSV with its header.
func ReadExport(r io.Reader) ([]Event, error) {
	br := bufio.NewReader(r)
	first, err := br.Peek(1)
	if err != nil {
		return nil, errors.New("the export is empty")
	}
	if bytes.Equal(first, []byte("{")) {
		return readNDJSON(br)
	}
	return readCSV(br)
}

// readNDJSON reads one event a line.
func readNDJSON(br *bufio.Reader) ([]Event, error) {
	var out []Event
	dec := json.NewDecoder(br)
	for {
		var e Event
		if err := dec.Decode(&e); err == io.EOF {
			return out, nil
		} else if err != nil {
			return nil, fmt.Errorf("row %d: %w", len(out)+1, err)
		}
		out = append(out, e)
	}
}

// readCSV reads the CSV Write wrote, by its header.
func readCSV(br *bufio.Reader) ([]Event, error) {
	rows, err := csv.NewReader(br).ReadAll()
	if err != nil {
		return nil, err
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[h] = i
	}
	for _, h := range csvHeader {
		if _, ok := col[h]; !ok {
			return nil, fmt.Errorf("the CSV header has no %q column", h)
		}
	}
	out := make([]Event, 0, len(rows)-1)
	for n, row := range rows[1:] {
		get := func(h string) string { return row[col[h]] }
		e := Event{Registry: get("registry"), Repository: get("repository"), Digest: get("digest"), Subject: get("subject"),
			Kind: get("kind"), Action: get("action"), Actor: get("actor"), Object: get("object"), Verdict: get("verdict"), Tags: strings.Fields(get("tags"))}
		e.Version = VersionOf(e.Tags, e.Object)
		e.Label = e.Version
		e.Dangling, _ = strconv.ParseBool(get("dangling"))
		if i, ok := col["environment"]; ok {
			e.Environment = row[i]
		}
		if i, ok := col["cluster"]; ok {
			e.Cluster = row[i]
		}
		if i, ok := col[csvAccepted]; ok {
			e.Accepted = acceptedOf(row[i])
			e.AcceptedSaid = AcceptedWords(e.Accepted)
		}
		if i, ok := col[csvApprovedPast]; ok {
			e.ApprovedPast = acceptedOf(row[i])
			e.ApprovedPastSaid = ApprovedPastWords(e.ApprovedPast)
		}
		if t := get("time"); t != "" && t != (time.Time{}).Format(time.RFC3339Nano) {
			if e.Time, err = time.Parse(time.RFC3339Nano, t); err != nil {
				return nil, fmt.Errorf("row %d: %w", n+1, err)
			}
		}
		out = append(out, e)
	}
	return out, nil
}
