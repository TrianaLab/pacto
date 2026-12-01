package cli

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	pactomcp "github.com/trianalab/pacto/v4/internal/mcp"
	"github.com/trianalab/pacto/v4/pkg/runrecord"
)

var (
	// errFeedbackOtherServer: the publish and catalog servers serve no
	// pacto_feedback, so a destination would never be written.
	errFeedbackOtherServer = errors.New("--feedback-registry, --feedback-file and --feedback-keep-message need a server that serves pacto_feedback: --root and --publish select servers without it")
	// errFeedbackKeepMessage: the stats repository is readable by every
	// stats reader, so a message, even scrubbed, is only ever kept in a file.
	errFeedbackKeepMessage = errors.New("--feedback-keep-message needs --feedback-file and no --feedback-registry: every reader of a stats repository could read the message")
)

// checkFeedbackFlags refuses a feedback destination on a server without
// pacto_feedback and a kept message anywhere but a file.
func checkFeedbackFlags(cmd *cobra.Command, otherServer bool) error {
	reg, file := feedbackTargets(cmd)
	keep, _ := cmd.Flags().GetBool("feedback-keep-message")
	switch {
	case otherServer && (reg != "" || file != "" || keep):
		return errFeedbackOtherServer
	case keep && (file == "" || reg != ""):
		return errFeedbackKeepMessage
	}
	return nil
}

// feedbackTargets are the two feedback destinations, from their flags only:
// PACTO_STATS_REGISTRY is pacto_stats' read fallback and never records.
func feedbackTargets(cmd *cobra.Command) (registry, file string) {
	registry, _ = cmd.Flags().GetString("feedback-registry")
	file, _ = cmd.Flags().GetString("feedback-file")
	return registry, file
}

// mcpFeedbackSink records each pacto_feedback report where the feedback
// flags say, nil when none is set: the report then lands in the audit log
// only.
func mcpFeedbackSink(cmd *cobra.Command, d deps) *pactomcp.FeedbackSink {
	reg, file := feedbackTargets(cmd)
	if reg == "" && file == "" {
		return nil
	}
	keep, _ := cmd.Flags().GetBool("feedback-keep-message")
	var mu sync.Mutex // ponytail: one writer at a time; reports are rate limited and rare
	return &pactomcp.FeedbackSink{KeepMessage: keep, Write: func(ctx context.Context, r runrecord.Record) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		data, err := runrecord.Encode(r)
		if err != nil {
			return "", err
		}
		var at []string
		var errs []error
		if file != "" {
			if _, err := writeRecordFile(file, data); err != nil {
				errs = append(errs, err)
			} else {
				at = append(at, file)
			}
		}
		if reg != "" {
			if where, err := d.publishRunRecord(ctx, reg, r); err != nil {
				errs = append(errs, err)
			} else {
				at = append(at, where)
			}
		}
		switch {
		case len(at) == 0:
			return "", errors.Join(errs...)
		case len(errs) > 0:
			return strings.Join(at, " and ") + " (the other destination failed: " + errors.Join(errs...).Error() + ")", nil
		}
		return strings.Join(at, " and "), nil
	}}
}
