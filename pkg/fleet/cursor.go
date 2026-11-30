package fleet

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// A cursor pins the snapshot it was issued against: a server keeps the last
// PinnedSnapshots unrestricted snapshots, each at most PinnedFor after it
// stopped being current.
// ponytail: two snapshots bound memory at 10000 services; a longer page walk
// across content changes gets CursorExpired and starts again. Raise the count
// only with a measured heap budget.
const (
	PinnedSnapshots = 2
	PinnedFor       = 10 * time.Minute
)

// cursor is the decoded form of an opaque page cursor: the content of the
// unrestricted snapshot it reads (S), the offset of the next page (O) and the
// digest of the arguments it was issued for (Q).
type cursor struct {
	V int    `json:"v"`
	S string `json:"s"`
	O int    `json:"o"`
	Q string `json:"q"`
}

// pagingKeys are the arguments a query digest leaves out: they choose the
// page, never the list.
var pagingKeys = []string{"cursor", "page_size", "offset", "limit", "detail"}

// EncodeCursor is the opaque cursor of the page at offset of the list
// queryDigest names, over the snapshot whose ContentID is contentID. It
// carries no signature: a forged one only names an offset into a snapshot the
// caller's own view narrows.
func EncodeCursor(contentID string, offset int, queryDigest string) string {
	return base64.RawURLEncoding.EncodeToString(canonicalJSON(cursor{V: 1, S: contentID, O: offset, Q: queryDigest}))
}

// WithNextCursor is v, a JSON object, with nextCursor beside its own keys:
// the cursor of the page at next over contentID's snapshot. A value that is no
// JSON object is v as it is.
func WithNextCursor(v any, contentID string, next int, queryDigest string) any {
	var m map[string]json.RawMessage
	raw, _ := json.Marshal(v)
	if json.Unmarshal(raw, &m) != nil {
		return v // ponytail: a value that is no JSON object fails where it is encoded, as it did before
	}
	m["nextCursor"] = canonicalJSON(EncodeCursor(contentID, next, queryDigest))
	return m
}

// decodeCursor is c decoded, or the CursorInvalid refusal.
func decodeCursor(c string) (cursor, error) {
	var cur cursor
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err == nil {
		err = json.Unmarshal(raw, &cur)
	}
	if err != nil || cur.V != 1 || cur.O < 0 || cur.S == "" {
		return cursor{}, refusal.New(refusal.CursorInvalid, "cursor", "the cursor does not decode; pass the nextCursor value unchanged")
	}
	return cur, nil
}

// CursorSnapshot is the ContentID of the snapshot cursor c reads, so a server
// can look that snapshot up before it narrows it; a value that does not
// decode is the CursorInvalid refusal.
func CursorSnapshot(c string) (string, error) {
	cur, err := decodeCursor(c)
	return cur.S, err
}

// DecodeCursor is the offset cursor c carries for a call whose snapshot has
// contentID and whose arguments digest to queryDigest. A cursor issued for
// other arguments is CursorInvalid; one over another snapshot is
// CursorExpired.
func DecodeCursor(c, contentID, queryDigest string) (int, error) {
	cur, err := decodeCursor(c)
	switch {
	case err != nil:
		return 0, err
	case cur.Q != queryDigest:
		return 0, refusal.New(refusal.CursorInvalid, "cursor", "the cursor was issued for other arguments; call again with the arguments of the first page")
	case cur.S != contentID:
		return 0, refusal.New(refusal.CursorExpired, "cursor", "the snapshot this cursor reads is gone; read the first page again")
	}
	return cur.O, nil
}

// QueryDigest is the SHA-256 of args as canonical JSON, the paging arguments
// and zero values left out, so the pages of one list share it and an
// argument left out reads as the same list as its zero value.
func QueryDigest(args any) string {
	m := map[string]any{}
	_ = json.Unmarshal(canonicalJSON(args), &m) // ponytail: a non-object reads as no arguments
	for _, k := range pagingKeys {
		delete(m, k)
	}
	for k, v := range m {
		if isZeroJSON(v) {
			delete(m, k)
		}
	}
	if len(m) == 0 {
		m = nil // null and an array decode to a nil map or none: both are no arguments
	}
	sum := sha256.Sum256(canonicalJSON(m))
	return hex.EncodeToString(sum[:])
}

// isZeroJSON reports whether a decoded JSON value is its type's zero.
func isZeroJSON(v any) bool {
	switch x := v.(type) {
	case string:
		return x == ""
	case bool:
		return !x
	case float64:
		return x == 0
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	default:
		return v == nil
	}
}

// canonicalJSON is v as JSON; it panics on a value JSON cannot hold, which only a
// programming error passes.
func canonicalJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic("fleet: " + err.Error())
	}
	return b
}

// PageSize is the page size a call asked for: 0 is the budget table's
// default, anything outside 1 to its maximum an InvalidQueryError.
func PageSize(n int) (int, error) {
	d := Budgets().Defaults
	if n == 0 {
		return d.PageSize, nil
	}
	if n < 1 || n > d.MaxPageSize {
		return 0, &InvalidQueryError{Field: "page_size", Value: fmt.Sprint(n), Reason: fmt.Sprintf("must be between 1 and %d", d.MaxPageSize)}
	}
	return n, nil
}
