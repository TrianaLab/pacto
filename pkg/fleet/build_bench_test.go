package fleet_test

import (
	"context"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/fleetgen"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// BenchmarkBuild10k builds the snapshot of a generated fleet of 10,000
// services, the demo's ?scale=x1000.
func BenchmarkBuild10k(b *testing.B) {
	col := fleetgen.Collection(10000, 1, scaleNow)
	opts := fleet.BuildOptions{Now: func() time.Time { return scaleNow }}
	b.ResetTimer()
	for range b.N {
		if _, err := fleet.Build(context.Background(), opts, fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, col)); err != nil {
			b.Fatal(err)
		}
	}
}
