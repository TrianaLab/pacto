package main

import "testing"

func TestZZZCanvasEnvProbe(t *testing.T) {
	_, h := demoServer(t)
	var out struct {
		Environments []struct{ Environment, Service, Namespace, Cluster string } `json:"environments"`
	}
	call(t, h, "GET", "/api/delivery/environments", "", &out)
	m := map[string][]string{}
	for _, r := range out.Environments {
		m[r.Environment] = append(m[r.Environment], r.Service+"@"+r.Namespace+"/"+r.Cluster)
	}
	for k, v := range m {
		t.Logf("%s (%d): %v", k, len(v), v)
	}
}
