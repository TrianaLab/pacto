package runrecord

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/trianalab/pacto/v5/pkg/words"
)

// KindFeedback is a report an agent sent with pacto_feedback about a tool or
// prompt that failed it or confused it. It is never evidence.
const KindFeedback = "feedback"

// MaxFeedbackMessage bounds a feedback message, in bytes.
const MaxFeedbackMessage = 1024

// FeedbackOutcomes are what a feedback report says happened.
var FeedbackOutcomes = []string{"failed", "confusing", "slow", "other"}

var messageDigestPattern = regexp.MustCompile(`^hmac-sha256:[0-9a-f]{64}$`)

// feedbackID is a feedback record's id: one report, so a retry of it counts
// once. ponytail: two reports of one tool, outcome, code and message in the
// same second count once; a report nonce when that matters.
func feedbackID(r Record) string {
	return ID(KindFeedback, r.Service, r.Outcome+"|"+r.Reason, r.RecordedAt.UTC().Format(time.RFC3339)+"|"+r.MessageDigest)
}

// validateFeedback checks a feedback record's body and that it carries
// nothing a run or an operation would.
func validateFeedback(r Record) error {
	switch {
	case !slices.Contains(FeedbackOutcomes, r.Outcome):
		return fmt.Errorf("unknown feedback outcome %q", r.Outcome)
	case r.Reason != "" && !reasonPattern.MatchString(r.Reason):
		return errors.New("reason is not a plain code")
	case r.MessageBytes < 0 || r.MessageBytes > MaxFeedbackMessage || len(r.Message) > MaxFeedbackMessage:
		return fmt.Errorf("a feedback message is at most %s", words.Count(MaxFeedbackMessage, "byte", "bytes"))
	case r.MessageDigest != "" && !messageDigestPattern.MatchString(r.MessageDigest):
		return fmt.Errorf("messageDigest %q is not hmac-sha256:<64 hex>", r.MessageDigest)
	}
	return present(append(operationFields(r), field{"environment", r.Environment != ""}))
}

// validateNoFeedbackFields refuses the feedback fields on any other kind.
func validateNoFeedbackFields(r Record) error {
	return present([]field{{"messageBytes", r.MessageBytes != 0}, {"messageDigest", r.MessageDigest != ""}, {"message", r.Message != ""}})
}
