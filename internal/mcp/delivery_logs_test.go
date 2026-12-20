package mcp

import (
	"context"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

type loggingStub struct {
	stubDelivery
	tail int
}

func (s *loggingStub) Logs(_ context.Context, ns, svc string, tail int) ([]delivery.PodLog, error) {
	s.tail = tail
	return []delivery.PodLog{{Pod: svc + "-0", Lines: []string{"in " + ns}}}, nil
}

// TestDeliveryLogsTool (cold test 13 C16): an agent reads the same lines the
// dashboard's log view reads, 100 when no tail is asked, at most 1000; a
// server that reads no logs says so.
func TestDeliveryLogsTool(t *testing.T) {
	s := &loggingStub{}
	srv := mustNew("test", Authoring{}, Modes{Delivery: &DeliveryMode{API: s}})
	if res := callToolOn(t, srv, "pacto_delivery_logs", map[string]any{"namespace": "preview-1", "service": "web"}); res.IsError || !strings.Contains(resultText(t, res), "in preview-1") || s.tail != delivery.LogTail {
		t.Fatalf("logs: %s (tail %d)", resultText(t, res), s.tail)
	}
	if callToolOn(t, srv, "pacto_delivery_logs", map[string]any{"namespace": "preview-1", "service": "web", "tail": 5000}); s.tail != delivery.MaxLogTail {
		t.Fatalf("capped tail: %d", s.tail)
	}
	none := mustNew("test", Authoring{}, Modes{Delivery: &DeliveryMode{API: &stubDelivery{}}})
	if res := callToolOn(t, none, "pacto_delivery_logs", map[string]any{"namespace": "a", "service": "b"}); !res.IsError || !strings.Contains(resultText(t, res), "reads no logs") {
		t.Fatalf("no reader: %s", resultText(t, res))
	}
}
