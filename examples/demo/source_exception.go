package main

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/vuln"
	"github.com/trianalab/pacto/v5/pkg/words"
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
	covers := p.covers(svc, v)
	if len(covers) == 0 && v.Withdraw {
		return block.Plan{}, refusal.New(refusal.ExceptionNotFound, "--withdraw-vulnerability", fmt.Sprintf("The service %s has no exception for %s to withdraw", svc, v.ID)).WithCLI("pacto fleet affected " + v.ID)
	}
	if len(covers) == 0 {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "name", fmt.Sprintf("The vulnerability %s affects no revision of %s, so an exception would cover nothing", v.ID, svc)).WithCLI("pacto fleet affected " + v.ID)
	}
	r := delivery.AcceptanceRecord{Service: svc, Version: version, Kind: delivery.AcceptKindVulnerability,
		Vulnerability: &delivery.AcceptedVulnerability{ID: v.ID, Until: v.Until, Reason: v.Reason, Withdrawn: v.Withdraw}}
	record, _ := json.Marshal(r) // plain data; marshalling cannot fail
	return block.Plan{Name: c.Name, Declarations: record, Covers: covers, IntentDigest: digestOf(string(record) + strings.Join(covers, ","))}, nil
}

// covers is the plan's one scope (fleet.ExceptionCovers, R16-09): the
// revisions of svc the advisory finds affected, or for a withdrawal those an
// exception covers now, in the fleet the tab shows. The tab folds the record
// onto exactly these (tabPublished.except) and the Audit log names them.
func (p demoServicePlanner) covers(svc string, v block.AcceptVulnerability) []string {
	a, err := p.q().Affected(fleet.AffectedQuery{Query: v.ID})
	if err != nil {
		return nil
	}
	return fleet.ExceptionCovers(a.Items, svc, v.Withdraw)
}

// demoCheckException refuses what the app's checkException refuses.
func demoCheckException(v block.AcceptVulnerability, now time.Time) error {
	until, err := time.Parse(time.DateOnly, v.Until)
	field, msg := "", ""
	switch {
	case !demoExceptionID.MatchString(v.ID):
		field, msg = "--accept-vulnerability", "Name the vulnerability by its id, such as CVE-2026-0001 or GHSA-xxxx-xxxx-xxxx."
	case v.Withdraw && v.Until != "":
		field, msg = "--until", "A withdrawal ends the exception now: drop --until."
	case v.Withdraw:
	case err != nil:
		field, msg = "--until", "The last day the exception covers is a YYYY-MM-DD date, not "+fmt.Sprintf("%q", v.Until)+"."
	case !until.After(now) || until.After(now.AddDate(0, 0, delivery.MaxExceptionDays)):
		field, msg = "--until", fmt.Sprintf("The exception ends after today and at most %s ahead: %s is outside that.", words.Count(delivery.MaxExceptionDays, "day", "days"), v.Until)
	}
	if field == "" {
		// the one reason rule the app's plan applies (validation.ReasonRefusal), never a copy of its words
		ask := "why the vulnerability is accepted"
		if v.Withdraw {
			ask = "why you withdraw it"
		}
		if r := validation.ReasonRefusal("--reason", ask, v.Reason); r != nil {
			return r
		}
		return nil
	}
	return refusal.New(refusal.ArgumentInvalid, field, msg)
}

// publishException answers the publish of a planned exception as a local
// dashboard does: a draft on the person's behalf, which the owner accepts
// with their own signature. It is the answer of a writer with no tab (a
// test's); the tab folds a person's exception (tabPublished.except).
func publishException(_ context.Context, p block.Plan) (block.Ref, error) {
	return block.Ref{Repo: "ghcr.io/acme/" + p.Name, Version: "pacto-accept-draft-1"}, nil
}

// tabException is one exception a person published or withdrew in the tab,
// newest last: on the revisions its plan covers (block.Plan.Covers), the
// ones the advisory finds affected, since those (running and waiting at a
// gate) are seldom the newest published one the record is attached to (R4-01:
// an exception on the newest alone left Exceptions in force at 0 and the gate
// blocking; R16-09: one on every revision recorded four where the review
// named one).
type tabException struct {
	service   string
	covers    []string
	exception vuln.Exception
	withdrawn bool
}

// withTabExceptions lays the tab's exceptions over revs in order, as the
// newest acceptance record per id wins: one supersedes an exception of the
// same id on its revision, and a withdrawal ends it.
func withTabExceptions(revs []fleet.RawRevision, ex []tabException) {
	for i := range revs {
		c := revs[i].Bundle
		if c == nil || c.Contract == nil {
			continue
		}
		for _, e := range ex {
			if e.service != c.Contract.Service.Name || !slices.Contains(e.covers, c.Contract.Service.Version) {
				continue
			}
			revs[i].Exceptions = slices.DeleteFunc(slices.Clone(revs[i].Exceptions), func(x vuln.Exception) bool { return x.ID == e.exception.ID })
			if !e.withdrawn {
				revs[i].Exceptions = append(revs[i].Exceptions, e.exception)
			}
		}
	}
}

// except folds the exception plan p records into the fleet the tab reads, so
// Exceptions in force, the advisory and every gate read it at once, and the
// Audit log names who accepted or withdrew it (unified audit round 4, R4-01).
func (t *tabPublished) except(p block.Plan, who string) (block.Ref, error) {
	var r delivery.AcceptanceRecord
	if err := json.Unmarshal(p.Declarations, &r); err != nil || r.Vulnerability == nil {
		return block.Ref{}, refusal.New(refusal.ArgumentInvalid, "acceptVulnerability", "the planned exception does not read: plan it again")
	}
	v := r.Vulnerability
	e := tabException{service: r.Service, covers: p.Covers, withdrawn: v.Withdrawn, exception: vuln.Exception{ID: v.ID, Signer: who, Reason: v.Reason}}
	if until, err := time.Parse(time.DateOnly, v.Until); err == nil {
		e.exception.Until = until.AddDate(0, 0, 1) // the last day it covers, inclusive
	}
	if err := t.onException(e, who); err != nil {
		return block.Ref{}, err
	}
	return block.Ref{Repo: "ghcr.io/acme/" + r.Service, Version: r.Version + "-accept." + strings.ToLower(v.ID)}, nil
}
