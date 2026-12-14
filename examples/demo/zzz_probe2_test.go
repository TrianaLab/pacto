package main

import (
	"os"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/delivery"
)

func TestZZZProbe2(t *testing.T) {
	d, _ := newDemoDelivery(time.Now, func(func()) {})
	partners, _ := NewEmbedSource(os.DirFS("partners"))
	src := bundlesFS(t)
	_, byRef, _ := buildDemoFleet(src, partners)
	d.dataStages(src, byRef)
	d.persona = story.Dana.Name
	for _, c := range []string{"nightly", ""} {
		p, err := d.Plan(t.Context(), delivery.Request{Namespace: backupsNamespace, Stage: backupsService, Type: delivery.TypeBackup, Restore: &delivery.RestoreParams{Configuration: c}})
		t.Logf("%q: %s %+v %v", c, p.Predicted, p.Verdicts, err)
	}
}
