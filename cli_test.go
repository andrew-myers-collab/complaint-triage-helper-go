package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const demoFlowPath = "samples/flows/demo-intake.json"

func writeFile(t *testing.T, dir, name, text string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestInputErrors(t *testing.T) {
	dir := t.TempDir()
	empty := writeFile(t, dir, "empty.json", "")
	notJSON := writeFile(t, dir, "bad.json", "{not json")
	notRecord := writeFile(t, dir, "list.json", "[1, 2]")
	badAnswer := writeFile(t, dir, "answers.json", `{"q_event": {"answer": "x"}, "q_catalog": {"answer": "DEMO-1", "reason": "r"},
		"q_labeled": {"answer": "perhaps", "reason": "r"}}`)
	missingAnswer := writeFile(t, dir, "partial.json", `{"q_event": {"answer": "x", "reason": ""}}`)
	out := filepath.Join(dir, "new.json")
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"no command", nil, 2},
		{"unknown command", []string{"bogus"}, 2},
		{"wrong option", []string{"check", "samples/records/CT-DEMO-0001.json", "--bogus", "x"}, 2},
		{"bad format", []string{"--format", "xml", "demo"}, 2},
		{"missing argument", []string{"check"}, 2},
		{"extra argument", []string{"report", "a.json", "b.json"}, 2},
		{"missing required option", []string{"run", demoFlowPath, "--out", out}, 2},
		{"option without value", []string{"check", "x.json", "--flow"}, 2},
		{"missing file", []string{"check", "samples/no-such-file.json"}, 2},
		{"empty file", []string{"report", empty}, 2},
		{"not JSON", []string{"flow-check", notJSON}, 2},
		{"not a record", []string{"check", notRecord}, 2},
		{"flow is a record", []string{"flow-check", "samples/records/CT-DEMO-0001.json"}, 2},
		{"bad answer value", []string{"run", demoFlowPath, "--out", out, "--entered-by", "R", "--answers", badAnswer}, 2},
		{"missing answer", []string{"run", demoFlowPath, "--out", out, "--entered-by", "R", "--answers", missingAnswer}, 2},
		{"bad today", []string{"run", demoFlowPath, "--out", out, "--entered-by", "R",
			"--answers", "samples/answers/injury-mention.json", "--today", "2026-02-30"}, 2},
		{"run with bad flow", []string{"run", "samples/flows/bad-flow.json", "--out", out, "--entered-by", "R",
			"--answers", "samples/answers/injury-mention.json"}, 2},
		{"help", []string{"--help"}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, _, errOut := runCLI(t, "", c.args...)
			if code != c.want {
				t.Errorf("exit %d, want %d; stderr: %s", code, c.want, errOut)
			}
			if _, err := os.Stat(out); err == nil {
				t.Errorf("%s was written", out)
			}
		})
	}
}

func TestRunDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "r.json")
	args := []string{"run", demoFlowPath, "--out", out, "--entered-by", "R",
		"--answers", "samples/answers/injury-mention.json", "--today", "2026-03-04"}
	if code, _, errOut := runCLI(t, "", args...); code != 0 {
		t.Fatalf("first run exit %d: %s", code, errOut)
	}
	if code, _, _ := runCLI(t, "", args...); code != 2 {
		t.Errorf("second run exit %d, want 2", code)
	}
	// The next run in the same folder takes the next free ID.
	args[3] = filepath.Join(dir, "r2.json")
	runCLI(t, "", args...)
	if rec, _ := loadRecord(args[3]); rec.Val("record_id") != "CT-DEMO-0002" {
		t.Errorf("record_id %v, want CT-DEMO-0002", rec.Val("record_id"))
	}
}

func TestRunConsole(t *testing.T) {
	out := filepath.Join(t.TempDir(), "r.json")
	// A bad answer is asked again; the optional lot and notes are skipped.
	input := strings.Join([]string{
		"Kit was missing a part.", "DEMO-1001", "catalog on the label", "",
		"maybe", "yes", "normal use", "n", "no injury stated", "no", "no failure",
		"yes", "kit content", "no", "1", "other", "2026-05-01", "web form", "",
	}, "\n") + "\n"
	code, stdout, errOut := runCLI(t, input, "run", demoFlowPath, "--out", out, "--entered-by", "R", "--today", "2026-05-02")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if !strings.Contains(stdout, "Not accepted: answer one of: yes, no, unknown. Try again.") {
		t.Errorf("no retry message in: %s", stdout)
	}
	rec, err := loadRecord(out)
	if err != nil {
		t.Fatal(err)
	}
	if got := ruleIDs(checkRecord(rec, nil, "")); got != "" {
		t.Errorf("findings %s, want none", got)
	}
	if code, _, _ := runCLI(t, "only one line\n", "run", demoFlowPath, "--out", out+"2", "--entered-by", "R"); code != 2 {
		t.Errorf("early end of input: exit %d, want 2", code)
	}
}

func TestDecide(t *testing.T) {
	dir := t.TempDir()
	rec := writeFile(t, dir, "rec.json", readText(t, "samples/records/CT-DEMO-0002.json"))
	args := []string{"decide", rec, "--decision", "Reviewer text", "--by", "Reviewer"}
	good := "Reviewed all intake answers and notes."
	steps := []struct {
		name  string
		extra []string
		want  int
	}{
		{"short rationale is refused", []string{"--rationale", "short"}, 1},
		{"bad date is a usage error", []string{"--rationale", good, "--date", "2026-13-01"}, 2},
		{"first decision is saved", []string{"--rationale", good, "--date", "2026-03-05"}, 0},
		{"second decision is refused", []string{"--rationale", good}, 1},
	}
	for _, s := range steps {
		code, _, errOut := runCLI(t, "", append(append([]string{}, args...), s.extra...)...)
		if code != s.want {
			t.Errorf("%s: exit %d, want %d; stderr: %s", s.name, code, s.want, errOut)
		}
	}
	if code, _, _ := runCLI(t, "", "check", rec); code != 0 {
		t.Errorf("check after decide: exit %d, want 0", code)
	}
	bad := writeFile(t, dir, "bad.json", readText(t, "samples/records/CT-DEMO-0004.json"))
	if code, _, errOut := runCLI(t, "", "decide", bad, "--decision", "x", "--by", "y", "--rationale", good); code != 1 ||
		!strings.Contains(errOut, "the record has errors: REC001 q_catalog") {
		t.Errorf("record with errors: exit %d, stderr %s", code, errOut)
	}
}

func TestSampleDataMatchesSamples(t *testing.T) {
	dir := t.TempDir()
	code, out, _ := runCLI(t, "", "sample-data", "--out", dir)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if n := len(strings.Split(strings.TrimSpace(out), "\n")); n != len(sampleFiles) {
		t.Errorf("printed %d paths, want %d", n, len(sampleFiles))
	}
	for _, name := range sampleFiles {
		if readText(t, filepath.Join(dir, name)) != readText(t, filepath.Join("samples", name)) {
			t.Errorf("%s differs from samples/%s", name, name)
		}
	}
}

func TestDemo(t *testing.T) {
	code, out, _ := runCLI(t, "", "demo")
	if code != 0 {
		t.Fatalf("demo exit %d, want 0", code)
	}
	for _, want := range []string{
		"Complaint intake CT-DEMO-0002 (flow DEMO-INTAKE 1.0)",
		"Reportability decision: NOT MADE. This tool does not decide reportability.",
		"+30 calendar days 2026-04-02; +5 work days 2026-03-10",
		"check CT-DEMO-0002: 0 error(s), 1 warning(s)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("demo output has no %q", want)
		}
	}
}

// TestNoDecisionPhrase scans the source and the demo flow for decision phrases.
func TestNoDecisionPhrase(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	files = append(files, demoFlowPath)
	for _, path := range files {
		if path == "guard.go" {
			continue
		}
		if found := findPhrases(readText(t, path)); len(found) > 0 {
			t.Errorf("%s contains %v", path, found)
		}
	}
}

func TestCanonicalHash(t *testing.T) {
	raw, err := os.ReadFile("testdata/hash-input.json")
	if err != nil {
		t.Fatal(err)
	}
	v, err := parseJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	rec := v.(*Object)
	want := strings.SplitN(readText(t, "testdata/hash-expected.txt"), "\n", 3)
	if got := encode(rec.without("decision"), hashStyle); got != want[0] {
		t.Errorf("canonical JSON\n got %s\nwant %s", got, want[0])
	}
	if got := canonicalHash(rec); got != want[1] {
		t.Errorf("hash %s, want %s", got, want[1])
	}
	if got := encode(rec, recordStyle) + "\n"; got != want[2] {
		t.Errorf("record JSON\n got %s\nwant %s", got, want[2])
	}
}

func TestPyFloat(t *testing.T) {
	cases := map[float64]string{2.5: "2.5", 1e20: "1e+20", 1.5e-7: "1.5e-07", 100: "100.0", 1e16: "1e+16", 0.0001: "0.0001"}
	for in, want := range cases {
		if got := pyFloat(in); got != want {
			t.Errorf("pyFloat(%v) = %s, want %s", in, got, want)
		}
	}
}
