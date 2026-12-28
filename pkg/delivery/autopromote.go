package delivery

// AutoPromoteHold is why the promoter does not raise an automatic promote on
// a Stage, or "" when it does (unless an operation is already in flight, which
// the promoter checks against the cluster). The promoter and the "why not
// yet" answer share it, so the reason shown is the promoter's own.
func AutoPromoteHold(spec StageSpec, status StageStatus) string {
	level := CurrentLevel(spec, status)
	switch {
	case level == LevelObserve:
		return "the Stage observes: GitOps owns the applyRef and Pacto only plans what it would do"
	case !level.Automatic():
		return "the Stage's level is " + string(level) + ": a person proposes each promote"
	case status.Frozen:
		return "the Stage is frozen: " + status.FrozenReason
	case status.PausedReason != "":
		return "delivery on the Stage is paused: " + status.PausedReason
	case status.AutoHold:
		return "the Stage is on auto-hold: a person rolled back or promoted back to a version it verified, so the promoter " +
			"does not promote on its own until someone unfreezes it"
	case status.Candidate == "":
		return "the Stage has no eligible candidate"
	}
	// A Stage that is not Ready would only promote into a refusal, and each
	// refusal moves the stream, which names the next promote anew: without
	// this the promoter raises one rejected promote after another.
	if r := readyOf(status); r != nil && r.Status == "False" {
		return "the Stage is not Ready: " + r.Message
	}
	return ""
}

// Takes is how a Stage takes a newly published version, the one answer every
// surface words (StageRow.Takes): "gitops" on an observe Stage, where GitOps
// delivers and Pacto only plans; "person" when a person approves each promote
// (a level below auto-nonbreaking, or spec.approval.always); "nonbreaking"
// when the promoter moves a change that breaks no consumer on its own and a
// person approves any other; "own" when it moves every change whose gates
// pass. A freeze, pause or auto-hold stops the Stage for now and is reported
// on its own (StageRow.State); AutoPromoteHold says why it waits right now.
func Takes(spec StageSpec, status StageStatus) string {
	switch level := CurrentLevel(spec, status); {
	case level == LevelObserve:
		return "gitops"
	case !level.Automatic() || spec.Approval.Always:
		return "person"
	case level == LevelAutoNonBreaking:
		return "nonbreaking"
	}
	return "own"
}
