package main

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// demoExceptionID is the shape of a vulnerability id, as the app checks it.
var demoExceptionID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

// planException plans the vulnerability exception c accepts or withdraws on
// the service it names, as the app's accept engine plans it: the record its
// newest revision would carry, refused on the same rules (an id, an until
// after today and at most delivery.MaxExceptionDays ahead, a reason and, for
// a withdrawal an exception in force). A publish answers what a local
// dashboard answers: a draft the service's owner accepts with their own
// signature.
func (p demoServicePlanner) planException(c block.Change) (block.Plan, error) {
	v := *c.Edit.Vulnerability
	b := p.bundle(c)
	if b == nil {
		return block.Plan{}, refusal.New(refusal.NotPublished, "name", "the fleet shows no published revision of "+c.Name+" to accept for")
	}
	if err := demoCheckException(v, demoNow()); err != nil {
		return block.Plan{}, err
	}
	svc, version := b.Contract.Service.Name, b.Contract.Service.Version
	if v.Withdraw && !p.excepted(svc, version, v.ID) {
		return block.Plan{}, refusal.New(refusal.ExceptionNotFound, "--withdraw-vulnerability", fmt.Sprintf("%s %s has no exception for %s to withdraw", svc, version, v.ID)).WithCLI("pacto fleet affected " + v.ID)
	}
	r := delivery.AcceptanceRecord{Service: svc, Version: version, Kind: delivery.AcceptKindVulnerability,
		Vulnerability: &delivery.AcceptedVulnerability{ID: v.ID, Until: v.Until, Reason: v.Reason, Withdrawn: v.Withdraw}}
	record, _ := json.Marshal(r) // plain data; marshalling cannot fail
	return block.Plan{Name: c.Name, Declarations: record, IntentDigest: digestOf(string(record))}, nil
}

// excepted reports whether an exception for id covers the service's version
// in the fleet the tab shows.
func (p demoServicePlanner) excepted(svc, version, id string) bool {
	a, err := p.q().Affected(fleet.AffectedQuery{Query: id})
	if err != nil {
		return false
	}
	for _, it := range a.Items {
		if it.Service == svc && it.Revision.Version == version && it.Exception != nil {
			return true
		}
	}
	return false
}

// demoCheckException refuses what the app's checkException refuses.
func demoCheckException(v block.AcceptVulnerability, now time.Time) error {
	until, err := time.Parse(time.DateOnly, v.Until)
	field, msg := "", ""
	switch {
	case !demoExceptionID.MatchString(v.ID):
		field, msg = "--accept-vulnerability", "name the vulnerability by its id, such as CVE-2026-0001 or GHSA-xxxx-xxxx-xxxx"
	case v.Withdraw && v.Until != "":
		field, msg = "--until", "a withdrawal ends the exception now: drop --until"
	case v.Withdraw:
	case err != nil:
		field, msg = "--until", "the last day the exception covers is a YYYY-MM-DD date, not "+fmt.Sprintf("%q", v.Until)
	case !until.After(now) || until.After(now.AddDate(0, 0, delivery.MaxExceptionDays)):
		field, msg = "--until", fmt.Sprintf("the exception ends after today and at most %d days ahead: %s is outside that", delivery.MaxExceptionDays, v.Until)
	}
	if field == "" && (strings.TrimSpace(v.Reason) == "" || len([]rune(v.Reason)) > 500) {
		field, msg = "--reason", "say why the vulnerability is accepted, in 1 to 500 characters"
	}
	if field == "" {
		return nil
	}
	return refusal.New(refusal.ArgumentInvalid, field, msg)
}

// publishException answers the publish of a planned exception as a local
// dashboard does: a draft on the person's behalf, which the owner accepts
// with their own signature.
func publishException(_ context.Context, p block.Plan) (block.Ref, error) {
	return block.Ref{Repo: "ghcr.io/acme/" + p.Name, Version: "pacto-accept-draft-1"}, nil
}
