package app

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strconv"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// LiveValues are the values Pacto's release runs with and where they were
// read: the deployed Helm release record of the operator.
type LiveValues struct {
	Values map[string]any
	Source string
}

// SettingDrift is one settings key whose declared value differs from the
// value the release runs with. A nil side is a key that side does not set.
type SettingDrift struct {
	Key      string `json:"key"`
	Declared any    `json:"declared,omitempty"`
	Live     any    `json:"live,omitempty"`
}

// LiveDrift is the declared-versus-live comparison of a settings plan.
type LiveDrift struct {
	Source string         `json:"source"`
	Keys   []SettingDrift `json:"keys"`
	// Fix says how to bring them back together.
	Fix string `json:"fix,omitempty"`
}

// maxHelmRelease bounds the release record read, decoded.
// ponytail: 8 MiB, Helm's own Secret limit is 1 MiB encoded.
const maxHelmRelease = 8 << 20

// ReadLiveValues reads the values the deployed Helm release named release
// in ns runs with: the user-supplied values (config) of the newest deployed
// release record, without the keys Helm alone owns (block.SettingsOnly).
// Helm stores it base64, gzip and JSON inside the Secret's data.release.
func ReadLiveValues(ctx context.Context, dyn dynamic.Interface, ns, release string) (*LiveValues, error) {
	list, err := dyn.Resource(schema.GroupVersionResource{Version: "v1", Resource: "secrets"}).Namespace(ns).
		List(ctx, metav1.ListOptions{LabelSelector: "owner=helm,status=deployed,name=" + release})
	if err != nil {
		return nil, fmt.Errorf("reading the Helm release %s/%s: %w", ns, release, err)
	}
	newest, version := "", -1
	for _, s := range list.Items {
		if v, _ := strconv.Atoi(s.GetLabels()["version"]); v > version {
			raw := unstructuredString(s.Object, "data", "release")
			newest, version = raw, v
		}
	}
	if version < 0 {
		return nil, fmt.Errorf("no deployed Helm release %s in %s", release, ns)
	}
	values, err := decodeHelmRelease(newest)
	if err != nil {
		return nil, fmt.Errorf("decoding the Helm release %s/%s v%d: %w", ns, release, version, err)
	}
	return &LiveValues{Values: block.SettingsOnly(values), Source: fmt.Sprintf("Helm release %s/%s v%d", ns, release, version)}, nil
}

func unstructuredString(obj map[string]any, keys ...string) string {
	var cur any = obj
	for _, k := range keys {
		m, _ := cur.(map[string]any)
		cur = m[k]
	}
	s, _ := cur.(string)
	return s
}

// decodeHelmRelease is the config of a release record as the Secret's data
// carries it (base64 of Helm's base64 of gzip of JSON).
func decodeHelmRelease(data string) (map[string]any, error) {
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, err
	}
	if b, err = base64.StdEncoding.DecodeString(string(b)); err != nil {
		return nil, err
	}
	if len(b) > 2 && b[0] == 0x1f && b[1] == 0x8b {
		zr, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return nil, err
		}
		if b, err = io.ReadAll(io.LimitReader(zr, maxHelmRelease)); err != nil {
			return nil, err
		}
	}
	var rel struct {
		Config map[string]any `json:"config"`
	}
	if err := json.Unmarshal(b, &rel); err != nil {
		return nil, err
	}
	if rel.Config == nil {
		rel.Config = map[string]any{}
	}
	return rel.Config, nil
}

// liveDrift compares the declared settings with the live values key by key
// (dotted leaf paths); nil when either side is unknown.
func liveDrift(declared map[string]any, live *LiveValues) *LiveDrift {
	if declared == nil || live == nil {
		return nil
	}
	d, l := flatten("", declared), flatten("", live.Values)
	out := &LiveDrift{Source: live.Source}
	keys := slices.Sorted(maps.Keys(d))
	for k := range l {
		if _, ok := d[k]; !ok {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range slices.Compact(keys) {
		if !reflect.DeepEqual(d[k], l[k]) {
			out.Keys = append(out.Keys, SettingDrift{Key: k, Declared: d[k], Live: l[k]})
		}
	}
	if len(out.Keys) > 0 {
		out.Fix = "publish the declared settings again (pacto block plan settings) so the operator applies them, or plan settings from the live values to declare what runs"
	}
	return out
}

func flatten(prefix string, m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		if sub, ok := v.(map[string]any); ok && len(sub) > 0 {
			maps.Copy(out, flatten(key, sub))
			continue
		}
		out[key] = v
	}
	return out
}
