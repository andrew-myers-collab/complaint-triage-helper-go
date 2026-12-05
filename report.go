package main

// Print an intake record and rule findings as text, Markdown, or JSON.

import (
	"fmt"
	"strings"
)

const noDecision = "Reportability decision: NOT MADE. This tool does not decide reportability. " +
	"Decision by: ____ Date: ____"

type flagLine struct{ id, text string }

// flagLines accepts flag objects ({"id", "text"}) or bare flag IDs.
func flagLines(rec *Object) []flagLine {
	list, _ := rec.Val("flags").([]any)
	var out []flagLine
	for _, f := range list {
		if o, ok := f.(*Object); ok {
			out = append(out, flagLine{pyStr(o.Val("id")), pyStr(getOr(o, "text", ""))})
		} else {
			out = append(out, flagLine{pyStr(f), ""})
		}
	}
	return out
}

func refLine(refs *Object) string {
	return fmt.Sprintf("Reference dates only: aware %s; +30 calendar days %s; +5 work days %s",
		pyStr(refs.Val("aware")), pyStr(refs.Val("plus_30_calendar_days")), pyStr(refs.Val("plus_5_work_days")))
}

// refsOf returns the reference dates, or nil when there are none.
func refsOf(rec *Object) *Object {
	if v := rec.Val("reference_dates"); truthy(v) {
		return asObject(v)
	}
	return nil
}

func renderText(rec *Object) string {
	s := func(k string) string { return pyStr(rec.Val(k)) }
	lines := []string{
		fmt.Sprintf("Complaint intake %s (flow %s %s)", s("record_id"), s("flow_id"), s("flow_version")),
		fmt.Sprintf("  Entered by: %s  Created: %s", s("entered_by"), s("created")),
		"  Flow SHA-256: " + s("flow_sha256"),
		"Answers",
	}
	for _, a := range answers(rec) {
		ans := pyStr(a.Val("answer"))
		if a.Val("answer") == "" {
			ans = "(no answer)"
		}
		lines = append(lines, fmt.Sprintf("  Q: %s  A: %s", pyStr(a.Val("question")), ans))
		if r := a.Val("reason"); r != nil {
			lines = append(lines, "     Reason: "+orText(r, "(empty)"))
		}
	}
	lines = append(lines, "Points for the reviewer")
	flags := flagLines(rec)
	for _, f := range flags {
		lines = append(lines, fmt.Sprintf("  - %s: %s", f.id, f.text))
	}
	if len(flags) == 0 {
		lines = append(lines, "  (none)")
	}
	if refs := refsOf(rec); refs != nil {
		lines = append(lines, refLine(refs), "  "+refLabel)
	} else {
		lines = append(lines, "Reference dates: none (no awareness date recorded)")
	}
	lines = append(lines, decisionLines(rec.Val("decision"), false)...)
	return strings.Join(lines, "\n")
}

// orText gives the text of v, or alt when v is empty or false.
func orText(v any, alt string) string {
	if truthy(v) {
		return pyStr(v)
	}
	return alt
}

func decisionLines(d any, md bool) []string {
	if d == nil {
		return []string{noDecision}
	}
	o := asObject(d)
	b := ""
	if md {
		b = "**"
	}
	return []string{
		fmt.Sprintf("%sReportability decision (entered by a person):%s %s", b, b, pyStr(o.Val("decision"))),
		fmt.Sprintf("  Decision by: %s  Date: %s", pyStr(o.Val("by")), pyStr(o.Val("date"))),
		"  Rationale: " + pyStr(o.Val("rationale")),
		"  Record SHA-256 at decision: " + pyStr(o.Val("record_sha256")),
	}
}

func renderMD(rec *Object) string {
	s := func(k string) string { return pyStr(rec.Val(k)) }
	lines := []string{
		"# Complaint intake " + s("record_id"),
		"",
		fmt.Sprintf("Flow %s %s (SHA-256 `%s`). Entered by %s on %s.",
			s("flow_id"), s("flow_version"), s("flow_sha256"), s("entered_by"), s("created")),
		"",
		"## Answers",
		"",
		"| Question | Answer | Reason or evidence |",
		"|---|---|---|",
	}
	cell := func(x string) string { return strings.ReplaceAll(x, "|", `\|`) }
	for _, a := range answers(rec) {
		reason := "-"
		if r := a.Val("reason"); r != nil {
			reason = orText(r, "(empty)")
		}
		cells := []string{cell(pyStr(a.Val("question"))), cell(orText(a.Val("answer"), "(no answer)")), cell(reason)}
		lines = append(lines, "| "+strings.Join(cells, " | ")+" |")
	}
	lines = append(lines, "", "## Points for the reviewer", "")
	flags := flagLines(rec)
	for _, f := range flags {
		lines = append(lines, fmt.Sprintf("- **%s**: %s", f.id, f.text))
	}
	if len(flags) == 0 {
		lines = append(lines, "(none)")
	}
	lines = append(lines, "", "## Reference dates", "")
	if refs := refsOf(rec); refs != nil {
		lines = append(lines, refLine(refs), "", "_"+refLabel+"_")
	} else {
		lines = append(lines, "None (no awareness date recorded).")
	}
	lines = append(lines, "", "## Decision", "")
	for _, x := range decisionLines(rec.Val("decision"), true) {
		lines = append(lines, pyStrip(x)+"  ")
	}
	return strings.Join(lines, "\n")
}

func renderRecord(rec *Object, format string) string {
	switch format {
	case "json":
		return encode(rec, recordStyle)
	case "md":
		return renderMD(rec)
	}
	return renderText(rec)
}

func renderFindings(findings []Finding, format, title string) string {
	if format == "json" {
		list := make([]any, len(findings))
		for i, f := range findings {
			list[i] = f.object()
		}
		return encode(obj("target", title, "findings", list), findingStyle)
	}
	errs := 0
	for _, f := range findings {
		if f.Sev == "ERROR" {
			errs++
		}
	}
	summary := fmt.Sprintf("%s: %d error(s), %d warning(s)", title, errs, len(findings)-errs)
	var lines []string
	if format == "md" {
		lines = []string{"**" + summary + "**", ""}
		if len(findings) > 0 {
			lines = append(lines, "| ID | Sev | Where | Message |", "|---|---|---|---|")
			for _, f := range findings {
				lines = append(lines, fmt.Sprintf("| %s | %s | %s | %s |", f.ID, f.Sev, f.Where, f.Msg))
			}
		}
		return strings.Join(lines, "\n")
	}
	for _, f := range findings {
		lines = append(lines, fmt.Sprintf("%-5s %s %s: %s", f.Sev, f.ID, f.Where, f.Msg))
	}
	return strings.Join(append(lines, summary), "\n")
}
