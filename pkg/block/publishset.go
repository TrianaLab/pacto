package block

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// MaxChangeSet is the longest change set id; MaxPublishSet the most blocks
// one ordered publish takes.
const (
	MaxChangeSet  = 64
	MaxPublishSet = 64
)

// changeSetID is the form of a change set id: letters, digits, dot, dash and
// underscore, starting with a letter or digit.
var changeSetID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// CheckChangeSet refuses a change set id that is too long or holds a
// character outside its form; an empty one names no change set.
func CheckChangeSet(id string) error {
	if id == "" || len(id) <= MaxChangeSet && changeSetID.MatchString(id) {
		return nil
	}
	return refusal.New(refusal.ArgumentInvalid, "changeSet", fmt.Sprintf("a change set id is 1 to %s, digits, dots, dashes or underscores, starting with a letter or digit", words.Count(MaxChangeSet, "letter", "letters")))
}

// NewChangeSet is a fresh change set id, cs- and 16 hex digits.
func NewChangeSet() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b) // crypto/rand never fails on supported platforms
	return "cs-" + hex.EncodeToString(b)
}

// publishOrder is the order an ordered publish writes kinds in: what others
// pin first (the installation's documents, the ladder and placement, the
// interface, adapter and offering), then the services that consume them,
// then the policies and Stages that govern them. Kinds of one rank keep the
// order they were given, so a gateway service listed before the backend
// services behind it publishes first.
var publishOrder = []Kind{KindSettings, KindCatalog, KindSource, KindClusterMember, KindLadder, KindPlacement, KindInterface, KindAdapter,
	KindProducer, KindOffering, KindEnvironmentOffering, KindGoldenPath, KindService, KindAdoption, KindAgentAccess, KindPolicy, KindStage}

// The status of one block of an ordered publish.
const (
	StepPublished = "published"
	StepFailed    = "failed"
	StepSkipped   = "skipped"
	// StepDrafted is a step an agent's publish wrote as a draft a person
	// accepts: never reported as published (cold test r13 B3).
	StepDrafted = "drafted"
)

// DraftTagged is steps with every published step whose ref names a draft
// tag (one starting with prefix, publish.DraftPrefix: the publish applier
// alone writes those) marked StepDrafted: what --draft wrote is no version
// (cold test r14).
func DraftTagged(steps []PublishStep, prefix string) []PublishStep {
	out := slices.Clone(steps)
	for i := range out {
		if out[i].Status == StepPublished && strings.Contains(out[i].Ref, ":"+prefix) {
			out[i].Status = StepDrafted
		}
	}
	return out
}

// Drafted is steps with every published step marked StepDrafted, as an
// agent's ordered publish or preview reports them.
func Drafted(steps []PublishStep) []PublishStep {
	out := slices.Clone(steps)
	for i := range out {
		if out[i].Status == StepPublished {
			out[i].Status = StepDrafted
		}
	}
	return out
}

// PublishStep is one block of an ordered publish and how it ended: what it
// wrote, or why it failed, or skipped (before the resume point, or after a
// failure).
type PublishStep struct {
	Kind   Kind         `json:"kind"`
	Name   string       `json:"name,omitempty"`
	Ref    string       `json:"ref,omitempty" doc:"What was written, oci://repo:tag"`
	Digest string       `json:"digest,omitempty" doc:"The digest of what was written, when the write names one"`
	Status string       `json:"status" enum:"published,failed,skipped"`
	Code   refusal.Code `json:"code,omitempty" doc:"On a failed block, always: its refusal's code, CallFailed when the write failed with no refusal"`
	Error  string       `json:"error,omitempty" doc:"Why the block failed"`
}

// PublishSet publishes plans one by one through publish, in dependency
// order (publishOrder), from position from of that order: the blocks before
// it are skipped, and the first failure stops the rest, which are skipped
// too. Retrying with from at the failed step resumes there. publish gets each
// plan with its index in plans; every block still goes through its own
// publish. The steps are in publish order.
func PublishSet(plans []Plan, from int, publish func(i int, p Plan) (Ref, error)) ([]PublishStep, error) {
	if len(plans) == 0 || len(plans) > MaxPublishSet {
		return nil, refusal.New(refusal.ArgumentInvalid, "changes", "an ordered publish takes 1 to "+strconv.Itoa(MaxPublishSet)+" reviewed changes")
	}
	if from < 0 || from >= len(plans) {
		return nil, refusal.New(refusal.ArgumentInvalid, "resumeFrom", fmt.Sprintf("The field resumeFrom is a step of this publish, 0 to %d", len(plans)-1))
	}
	order := make([]int, len(plans))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(rank(plans[a].Kind), rank(plans[b].Kind)) })
	steps := make([]PublishStep, len(order))
	failed := false
	for n, i := range order {
		p := plans[i]
		s := PublishStep{Kind: p.Kind, Name: cmp.Or(p.Name, p.Change.Name), Status: StepSkipped}
		if n >= from && !failed {
			r, err := publish(i, p)
			s.Status, s.Digest = StepPublished, r.Digest
			if r.Repo != "" {
				s.Ref = "oci://" + r.String()
			}
			if err != nil {
				// a failed step always names its code (R15-fields): its refusal's, else CallFailed
				failed, s.Status, s.Error, s.Code = true, StepFailed, err.Error(), refusal.CallFailed
				if rf, ok := refusal.As(err); ok {
					s.Code = rf.Code
				}
			}
		}
		steps[n] = s
	}
	return steps, nil
}

// rank is k's place in publishOrder; a kind it does not list goes last.
func rank(k Kind) int {
	if i := slices.Index(publishOrder, k); i >= 0 {
		return i
	}
	return len(publishOrder)
}

// FailedStepNext is what follows the failure of step i of steps, the one
// sentence an ordered publish and a preview say (unified audit R6-17):
// with nothing written before it, that nothing was published, so nothing
// is discarded; else discard what was written first (discard, the flag
// that does; "" for a publish whose retry resumes after what stays
// written). Then retry. A failed person's login names the agent's
// way, a draft signed by its own key, never the login again.
func FailedStepNext(steps []PublishStep, i int, discard, retry string) string {
	s := steps[i]
	head := string(s.Kind) + "/" + s.Name + " failed: " + s.Error + ": "
	written := slices.ContainsFunc(steps[:i], func(p PublishStep) bool { return p.Status == StepPublished || p.Status == StepDrafted })
	next := "nothing was published, so there is nothing to discard: " + retry
	switch {
	case written && discard != "":
		next = "discard what was written with " + discard + ", then " + retry
	case written:
		next = "the steps before it stay written: " + retry
	}
	if strings.Contains(s.Error, "login") {
		next += "; an agent writes a draft instead, with " + refusal.AgentDraftFlags
	}
	return head + next
}
