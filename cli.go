package main

// Command line: ctriage <command>. A person decides reportability, never this tool.

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// spec describes one command: its positional arguments and its options.
// Each option takes a value; required options must be given.
type spec struct {
	positional []string
	options    []string
	required   []string
	help       string
}

// No default for --decision: the tool never offers or suggests a decision.
var commands = map[string]spec{
	"flow-check":  {positional: []string{"flow"}, help: "validate a flow (rules FLW)"},
	"run":         {positional: []string{"flow"}, options: []string{"out", "entered-by", "answers", "today"}, required: []string{"out", "entered-by"}, help: "ask the flow questions and save a record"},
	"check":       {positional: []string{"record"}, options: []string{"flow"}, help: "check a record (rules REC)"},
	"report":      {positional: []string{"record"}, help: "print an intake record"},
	"decide":      {positional: []string{"record"}, options: []string{"decision", "by", "rationale", "date"}, required: []string{"decision", "by", "rationale"}, help: "append the reviewer's own decision"},
	"sample-data": {options: []string{"out"}, required: []string{"out"}, help: "write the synthetic sample files"},
	"demo":        {help: "run the injury-mention sample, print the report and the check"},
}

var commandOrder = []string{"flow-check", "run", "check", "report", "decide", "sample-data", "demo"}

// args is a parsed command line.
type args struct {
	command string
	pos     []string
	opts    map[string]string
	format  string
}

func (a args) opt(name string) (string, bool) {
	v, ok := a.opts[name]
	return v, ok
}

// env holds the streams of one call.
type env struct {
	stdin          io.Reader
	stdout, stderr io.Writer
}

func (e env) println(s string) { fmt.Fprintln(e.stdout, s) }

var errHelp = errors.New("help")

func usageText() string {
	var b strings.Builder
	b.WriteString("usage: ctriage [--format {text,json,md}] {" + strings.Join(commandOrder, ",") + "} ...\n\n")
	b.WriteString("Guided complaint intake. A person decides reportability, never this tool.\n\ncommands:\n")
	for _, name := range commandOrder {
		fmt.Fprintf(&b, "  %-12s %s\n", name, commands[name].help)
	}
	b.WriteString("\noptions:\n  --format {text,json,md}  output format (default text), before or after the command\n")
	return b.String()
}

// parseArgs reads the command line. --format can come before or after the command.
func parseArgs(argv []string) (args, error) {
	a := args{opts: map[string]string{}, format: "text"}
	var cmd spec
	for i := 0; i < len(argv); i++ {
		s := argv[i]
		switch {
		case s == "-h" || s == "--help":
			return a, errHelp
		case strings.HasPrefix(s, "--") && len(s) > 2:
			name, val, hasVal := strings.Cut(s[2:], "=")
			if name != "format" && (a.command == "" || !contains(cmd.options, name)) {
				return a, fmt.Errorf("unrecognized arguments: %s", s)
			}
			if !hasVal {
				if i+1 >= len(argv) {
					return a, fmt.Errorf("argument --%s: expected one argument", name)
				}
				i++
				val = argv[i]
			}
			if name == "format" {
				if val != "text" && val != "json" && val != "md" {
					return a, fmt.Errorf("argument --format: invalid choice: '%s' (choose from text, json, md)", val)
				}
				a.format = val
			} else {
				a.opts[name] = val
			}
		case strings.HasPrefix(s, "-") && len(s) > 1:
			return a, fmt.Errorf("unrecognized arguments: %s", s)
		case a.command == "":
			c, ok := commands[s]
			if !ok {
				return a, fmt.Errorf("argument command: invalid choice: '%s'", s)
			}
			a.command, cmd = s, c
		default:
			a.pos = append(a.pos, s)
		}
	}
	if a.command == "" {
		return a, errors.New("the following arguments are required: command")
	}
	if len(a.pos) > len(cmd.positional) {
		return a, fmt.Errorf("unrecognized arguments: %s", strings.Join(a.pos[len(cmd.positional):], " "))
	}
	var missing []string
	for _, p := range cmd.positional[len(a.pos):] {
		missing = append(missing, p)
	}
	for _, r := range cmd.required {
		if _, ok := a.opts[r]; !ok {
			missing = append(missing, "--"+r)
		}
	}
	if len(missing) > 0 {
		return a, fmt.Errorf("the following arguments are required: %s", strings.Join(missing, ", "))
	}
	return a, nil
}

// run executes one command line and returns the exit code.
func run(argv []string, e env) int {
	a, err := parseArgs(argv)
	if err == errHelp {
		fmt.Fprint(e.stdout, usageText())
		return 0
	}
	if err != nil {
		fmt.Fprintf(e.stderr, "%sctriage: error: %v\n", strings.SplitN(usageText(), "\n", 2)[0]+"\n", err)
		return 2
	}
	handlers := map[string]func(args, env) (int, error){
		"flow-check": cmdFlowCheck, "run": cmdRun, "check": cmdCheck, "report": cmdReport,
		"decide": cmdDecide, "sample-data": cmdSampleData, "demo": cmdDemo,
	}
	code, err := handlers[a.command](a, e)
	var ue *usageError
	if errors.As(err, &ue) {
		fmt.Fprintf(e.stderr, "error: %v\n", err)
		return 2
	}
	return code
}

func exitFor(findings []Finding) int {
	if hasError(findings) {
		return 1
	}
	return 0
}

func cmdFlowCheck(a args, e env) (int, error) {
	f, _, err := loadFlow(a.pos[0])
	if err != nil {
		return 2, err
	}
	findings := checkFlow(f)
	e.println(renderFindings(findings, a.format, a.pos[0]))
	return exitFor(findings), nil
}

func cmdRun(a args, e env) (int, error) {
	out, _ := a.opt("out")
	if _, err := os.Stat(out); err == nil {
		return 2, usagef("%s exists; records are not overwritten", out)
	}
	in := runInput{console: &asker{bufio.NewReader(e.stdin), e.stdout}}
	in.enteredBy, _ = a.opt("entered-by")
	in.today, _ = a.opt("today")
	if path, _ := a.opt("answers"); path != "" {
		v, _, err := readJSON(path, "answers")
		if err != nil {
			return 2, err
		}
		in.answers = v
	}
	abs, err := filepath.Abs(out)
	if err != nil {
		return 2, usagef("bad path %s: %v", out, err)
	}
	in.recordID = nextRecordID(filepath.Dir(abs))
	flowPath := a.pos[0]
	raw, err := os.ReadFile(flowPath)
	if err != nil {
		return 2, usagef("cannot read flow %s: %v", flowPath, err)
	}
	rec, err := runFlow(raw, flowPath, in)
	if err != nil {
		return 2, err
	}
	if err := saveRecord(out, rec); err != nil {
		return 2, err
	}
	e.println(fmt.Sprintf("Saved %s to %s", pyStr(rec.Val("record_id")), out))
	return 0, nil
}

func cmdCheck(a args, e env) (int, error) {
	rec, err := loadRecord(a.pos[0])
	if err != nil {
		return 2, err
	}
	var f *Flow
	sha := ""
	if path, _ := a.opt("flow"); path != "" {
		if f, sha, err = loadFlow(path); err != nil {
			return 2, err
		}
	}
	findings := checkRecord(rec, f, sha)
	e.println(renderFindings(findings, a.format, a.pos[0]))
	return exitFor(findings), nil
}

func cmdReport(a args, e env) (int, error) {
	rec, err := loadRecord(a.pos[0])
	if err != nil {
		return 2, err
	}
	e.println(renderRecord(rec, a.format))
	return 0, nil
}

func cmdDecide(a args, e env) (int, error) {
	rec, err := loadRecord(a.pos[0])
	if err != nil {
		return 2, err
	}
	decision, _ := a.opt("decision")
	by, _ := a.opt("by")
	rationale, _ := a.opt("rationale")
	var onDate *string
	if d, ok := a.opt("date"); ok {
		onDate = &d
	}
	err = decide(rec, decision, by, rationale, onDate)
	var refused *refusedError
	if errors.As(err, &refused) {
		fmt.Fprintf(e.stderr, "decide refused: %v\n", err)
		return 1, nil
	}
	if err != nil {
		return 2, err
	}
	if err := saveRecord(a.pos[0], rec); err != nil {
		return 2, err
	}
	e.println(fmt.Sprintf("Decision by %s saved to %s", by, a.pos[0]))
	return 0, nil
}

func cmdSampleData(a args, e env) (int, error) {
	out, _ := a.opt("out")
	paths, err := writeSamples(out)
	if err != nil {
		return 2, err
	}
	for _, p := range paths {
		e.println(p)
	}
	return 0, nil
}

// cmdDemo runs the injury-mention sample and prints the report and the check.
// It uses the same inputs and ID as samples/records/CT-DEMO-0002.json.
func cmdDemo(a args, e env) (int, error) {
	flowRaw := sampleBytes("flows/demo-intake.json")
	answersFile, err := parseJSON(sampleBytes("answers/injury-mention.json"))
	if err != nil {
		return 2, usagef("sample answers: %v", err)
	}
	rec, err := runFlow(flowRaw, "demo-intake.json", runInput{
		enteredBy: "Complaint handler",
		recordID:  "CT-DEMO-0002",
		answers:   answersFile,
		today:     "2026-03-04",
	})
	if err != nil {
		return 2, err
	}
	f, _, err := parseFlow(flowRaw, "demo-intake.json")
	if err != nil {
		return 2, err
	}
	e.println(renderRecord(rec, a.format))
	e.println("")
	findings := checkRecord(rec, f, "")
	e.println(renderFindings(findings, a.format, "check "+pyStr(rec.Val("record_id"))))
	return exitFor(findings), nil
}
