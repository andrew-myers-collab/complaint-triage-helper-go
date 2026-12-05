package main

// Append the reviewer's own decision. This is the only code that writes a decision.

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const minRationale = 20

// refusedError means decide does not write the decision. The CLI exits with code 1.
type refusedError struct{ msg string }

func (e *refusedError) Error() string { return e.msg }

// decide stores the decision text exactly as the person gave it.
// A nil onDate means today.
func decide(rec *Object, decision, by, rationale string, onDate *string) error {
	if rec.Val("decision") != nil {
		return &refusedError{"a decision already exists; it is not overwritten. Make a new record copy for a new decision."}
	}
	var errs []string
	for _, f := range checkRecord(rec, nil, "") {
		if f.Sev == "ERROR" {
			errs = append(errs, f.ID+" "+f.Where)
		}
	}
	if len(errs) > 0 {
		return &refusedError{"the record has errors: " + strings.Join(errs, ", ")}
	}
	if utf8.RuneCountInString(pyStrip(rationale)) < minRationale {
		return &refusedError{fmt.Sprintf("the rationale needs at least %d characters", minRationale)}
	}
	day := time.Now().Format(isoDay)
	if onDate != nil {
		day = *onDate
	}
	if _, ok := parseDay(day); !ok {
		return usagef("--date must be YYYY-MM-DD")
	}
	rec.Set("decision", obj(
		"decision", decision,
		"by", by,
		"rationale", rationale,
		"date", day,
		"record_sha256", canonicalHash(rec),
	))
	return nil
}
