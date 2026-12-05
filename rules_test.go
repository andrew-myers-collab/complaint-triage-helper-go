package main

import (
	"strings"
	"testing"
)

// cleanFlow has no finding. Each FLW case changes one part of it.
const cleanFlow = `{"flow_id": "T", "version": "1", "start": "a",
 "nodes": {
  "a": {"type": "yes_no", "text": "Question A?", "reason": true,
        "next": {"yes": "b", "no": "end"}, "flags": {"yes": ["F1"]}},
  "b": {"type": "text", "text": "Question B.", "reason": false, "next": "end"}},
 "flags": {"F1": "A person must review this."}}`

func mustFlow(t *testing.T, text string) *Flow {
	t.Helper()
	f, _, err := parseFlow([]byte(text), "test-flow.json")
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func ruleIDs(findings []Finding) string {
	var ids []string
	for _, f := range findings {
		ids = append(ids, f.ID)
	}
	return strings.Join(ids, ",")
}

func TestFlowRules(t *testing.T) {
	cases := []struct {
		name, old, new, rule string
		fires                bool
	}{
		{"clean flow", "", "", "FLW", false},
		{"FLW001 bad start", `"start": "a"`, `"start": "zz"`, "FLW001", true},
		{"FLW001 bad target", `"next": "end"}}`, `"next": "ghost"}}`, "FLW001", true},
		{"FLW002 unreachable node", `"nodes": {`, `"nodes": {"lost": {"type": "text", "text": "L", "next": "end"},`, "FLW002", true},
		{"FLW003 cycle", `"next": "end"}}`, `"next": "a"}}`, "FLW003", true},
		{"FLW004 missing answer", `"no": "end"`, `"other": "end"`, "FLW004", true},
		{"FLW004 bad flag key", `"flags": {"yes": ["F1"]}`, `"flags": {"maybe": ["F1"]}`, "FLW004", true},
		{"FLW005 unknown flag", `["F1"]`, `["F9"]`, "FLW005", true},
		{"FLW005 no end", `"no": "end"`, `"no": "b"`, "FLW005", false},
		{"FLW006 decision phrase", "Question B.", "Say if it " + phrases[3] + ".", "FLW006", true},
		{"FLW006 flag text", "A person must review this.", strings.ToUpper(phrases[4]), "FLW006", true},
		{"FLW007 flag without reason", `"reason": true,`, `"reason": false,`, "FLW007", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			text := cleanFlow
			if c.old != "" {
				if !strings.Contains(text, c.old) {
					t.Fatalf("test setup: %q not in the flow", c.old)
				}
				text = strings.Replace(text, c.old, c.new, 1)
			}
			got := ruleIDs(checkFlow(mustFlow(t, text)))
			if strings.Contains(got, c.rule) != c.fires {
				t.Errorf("rule %s fires=%v, findings: %s", c.rule, !c.fires, got)
			}
		})
	}
}

func TestFlowNoEndPath(t *testing.T) {
	f := mustFlow(t, `{"start": "a", "nodes": {"a": {"type": "text", "text": "A", "next": null}}}`)
	if got := ruleIDs(checkFlow(f)); got != "FLW001,FLW005" {
		t.Errorf("findings %s, want FLW001,FLW005", got)
	}
}

func TestFlowShapeErrors(t *testing.T) {
	cases := map[string]string{
		"not an object":  `[1, 2]`,
		"no start":       `{"nodes": {}}`,
		"flags not obj":  `{"start": "a", "nodes": {}, "flags": []}`,
		"end as node ID": `{"start": "end", "nodes": {"end": {"type": "text"}}}`,
		"bad type":       `{"start": "a", "nodes": {"a": {"type": "essay"}}}`,
		"empty choices":  `{"start": "a", "nodes": {"a": {"type": "choice", "choices": []}}}`,
		"node flags":     `{"start": "a", "nodes": {"a": {"type": "text", "flags": "x"}}}`,
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, err := parseFlow([]byte(text), "x.json"); err == nil {
				t.Error("want a usage error")
			}
		})
	}
}

func sampleRecord(t *testing.T, n string) *Object {
	t.Helper()
	rec, err := loadRecord("samples/records/CT-DEMO-" + n + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return rec
}

func TestRecordRules(t *testing.T) {
	demo, demoSHA, err := loadFlow("samples/flows/demo-intake.json")
	if err != nil {
		t.Fatal(err)
	}
	lateAware := func(rec *Object) {
		for _, a := range answers(rec) {
			if a.Val("node") == "q_aware" {
				a.Set("answer", "2026-12-31")
			}
		}
	}
	withDecision := func(rec *Object) {
		date := "2026-03-05"
		if err := decide(rec, "Reviewer text.", "Reviewer", "Reviewed every answer and the notes.", &date); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name, record string
		change       func(*Object)
		useFlow      bool
		sha          string
		rule         string
		fires        bool
	}{
		{"REC001 fires on empty required answer", "0004", nil, true, "", "REC001", true},
		{"REC001 quiet on complete record", "0001", nil, true, "", "REC001", false},
		{"REC001 without flow", "0004", nil, false, "", "REC001", true},
		{"REC002 fires on empty reason", "0004", nil, true, "", "REC002", true},
		{"REC002 quiet on complete record", "0003", nil, true, "", "REC002", false},
		{"REC003 fires on late awareness date", "0001", lateAware, true, "", "REC003", true},
		{"REC003 quiet on earlier date", "0001", nil, true, "", "REC003", false},
		{"REC004 fires on edit after decision", "0005", nil, false, "", "REC004", true},
		{"REC004 quiet on unchanged decision", "0002", withDecision, false, "", "REC004", false},
		{"REC005 fires on flags without decision", "0002", nil, false, "", "REC005", true},
		{"REC005 quiet without flags", "0001", nil, false, "", "REC005", false},
		{"REC005 quiet after decision", "0002", withDecision, false, "", "REC005", false},
		{"REC006 fires on other flow hash", "0001", nil, true, "0000", "REC006", true},
		{"REC006 quiet on same flow hash", "0001", nil, true, demoSHA, "REC006", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := sampleRecord(t, c.record)
			if c.change != nil {
				c.change(rec)
			}
			var f *Flow
			if c.useFlow {
				f = demo
			}
			got := ruleIDs(checkRecord(rec, f, c.sha))
			if strings.Contains(got, c.rule) != c.fires {
				t.Errorf("rule %s fires=%v, findings: %s", c.rule, !c.fires, got)
			}
		})
	}
}

func TestNormalize(t *testing.T) {
	yesNo := &Node{Type: "yes_no", Required: true}
	branch := &Node{Type: "yes_no", Required: true, IsMap: true}
	choice := &Node{Type: "choice", Choices: []string{"first report", "unknown"}}
	date := &Node{Type: "date"}
	number := &Node{Type: "number"}
	cases := []struct {
		name string
		node *Node
		in   string
		want string
		ok   bool
	}{
		{"yes short", yesNo, " Y ", "yes", true},
		{"no long", yesNo, "NO", "no", true},
		{"yes_no bad", yesNo, "maybe", "", false},
		{"empty plain", yesNo, "  ", "", true},
		{"empty branch", branch, "", "", false},
		{"choice case", choice, "First Report", "first report", true},
		{"choice bad", choice, "later", "", false},
		{"date ok", date, "2026-03-03", "2026-03-03", true},
		{"date no day", date, "2026-02-30", "", false},
		{"date short form", date, "20260303", "", false},
		{"number int", number, "12", "12", true},
		{"number decimal", number, "-1.5e3", "-1.5e3", true},
		{"number underscore", number, "1_000", "1_000", true},
		{"number nan", number, "NaN", "", false},
		{"number word", number, "two", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := normalize(c.node, c.in)
			if (err == nil) != c.ok || got != c.want {
				t.Errorf("normalize(%q) = %q, %v; want %q ok=%v", c.in, got, err, c.want, c.ok)
			}
		})
	}
}

func TestReferenceDates(t *testing.T) {
	cases := []struct{ aware, plus30, plus5 string }{
		{"2026-03-03", "2026-04-02", "2026-03-10"}, // Tuesday
		{"2026-03-06", "2026-04-05", "2026-03-13"}, // Friday
		{"2026-03-07", "2026-04-06", "2026-03-13"}, // Saturday
		{"2026-12-28", "2027-01-27", "2027-01-04"}, // over the year end
	}
	for _, c := range cases {
		t.Run(c.aware, func(t *testing.T) {
			d, ok := parseDay(c.aware)
			if !ok {
				t.Fatal("bad test date")
			}
			r := referenceDates(d)
			if r.Val("plus_30_calendar_days") != c.plus30 || r.Val("plus_5_work_days") != c.plus5 {
				t.Errorf("got %s", encode(r, hashStyle))
			}
		})
	}
}
