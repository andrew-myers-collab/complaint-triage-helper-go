package main

// Run a flow: ask each node, record the answer and its reason, collect flags.

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

const reasonPrompt = "Reason or evidence for this answer"

var (
	datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	// A decimal number after the underscores are removed, as the original reads it.
	numberPattern = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$`)
)

// normalize returns the answer in stored form, or an error with a message.
func normalize(n *Node, raw any) (string, error) {
	s := pyStrip(pyStr(raw))
	if s == "" {
		if n.IsMap {
			return "", errors.New("an answer is needed to choose the next question")
		}
		return "", nil
	}
	switch n.Type {
	case "yes_no":
		switch strings.ToLower(s) {
		case "y", "yes":
			return "yes", nil
		case "n", "no":
			return "no", nil
		}
		return "", errors.New("answer y, yes, n, or no")
	case "choice":
		for _, c := range n.Choices {
			if strings.ToLower(s) == strings.ToLower(c) {
				return c, nil
			}
		}
		return "", errors.New("answer one of: " + strings.Join(n.Choices, ", "))
	case "date":
		if datePattern.MatchString(s) {
			if d, ok := parseDay(s); ok {
				return d.Format(isoDay), nil
			}
		}
		return "", errors.New("answer a date as YYYY-MM-DD")
	case "number":
		if !numberPattern.MatchString(strings.ReplaceAll(s, "_", "")) {
			return "", errors.New("answer a decimal number")
		}
	}
	return s, nil
}

// prompt is the question text with the answer hint.
func prompt(n *Node) string {
	text := pyStr(n.Text)
	switch n.Type {
	case "yes_no":
		text += " [y/n]"
	case "choice":
		text += " [" + strings.Join(n.Choices, " / ") + "]"
	case "date":
		text += " [YYYY-MM-DD]"
	}
	if !n.Required {
		text += " (optional, press Enter to skip)"
	}
	return text + ": "
}

// asker reads one answer per line from the console.
type asker struct {
	in  *bufio.Reader
	out io.Writer
}

func (a *asker) ask(p string) (string, error) {
	fmt.Fprint(a.out, p)
	line, err := a.in.ReadString('\n')
	if err != nil && line == "" {
		return "", usagef("input ended before the flow was complete")
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func (a *asker) answer(n *Node) (string, error) {
	for {
		raw, err := a.ask(prompt(n))
		if err != nil {
			return "", err
		}
		ans, err := normalize(n, raw)
		if err == nil {
			return ans, nil
		}
		fmt.Fprintf(a.out, "  Not accepted: %v. Try again.\n", err)
	}
}

// scriptedAnswer takes the answer and reason of a node from an answers file.
func scriptedAnswer(n *Node, answers *Object) (string, string, error) {
	item := answers.Val(n.ID)
	if item == nil {
		if n.Required {
			return "", "", usagef("answers file has no answer for node %s", n.ID)
		}
		return "", "", nil
	}
	o, ok := item.(*Object)
	if !ok || !o.Has("answer") {
		return "", "", usagef("answers file: node %s needs an object with an 'answer' key", n.ID)
	}
	ans, err := normalize(n, o.Val("answer"))
	if err != nil {
		return "", "", usagef("answers file: node %s: %v", n.ID, err)
	}
	reason := ""
	if r := o.Val("reason"); truthy(r) {
		reason = pyStr(r)
	}
	return ans, reason, nil
}

// runInput holds what a run needs besides the flow.
type runInput struct {
	enteredBy string
	recordID  string
	answers   any    // parsed answers file, or nil for console questions
	today     string // YYYY-MM-DD, or empty for the current time
	console   *asker // used when answers is nil
}

// runFlow asks each node in order and returns a new intake record (decision is null).
func runFlow(flowRaw []byte, flowPath string, in runInput) (*Object, error) {
	f, sha, err := parseFlow(flowRaw, flowPath)
	if err != nil {
		return nil, err
	}
	if hasError(checkFlow(f)) {
		return nil, usagef("%s: the flow has errors; run flow-check first", flowPath)
	}
	var scripted *Object
	if in.answers != nil {
		var ok bool
		if scripted, ok = in.answers.(*Object); !ok {
			return nil, usagef("answers file must be a JSON object")
		}
	}
	created := time.Now().Format("2006-01-02T15:04:05")
	if in.today != "" {
		d, ok := parseDay(in.today)
		if !ok {
			return nil, usagef("--today must be YYYY-MM-DD")
		}
		created = d.Format(isoDay) + "T09:00:00"
	}
	entries, flags := []any{}, []any{}
	refs := newObject()
	seenFlag := map[string]bool{}
	id := f.Start
	for id != endID {
		n, _ := f.node(id)
		var ans, reason string
		if scripted == nil {
			if ans, err = in.console.answer(n); err != nil {
				return nil, err
			}
			if n.Reason && ans != "" {
				r, err := in.console.ask(reasonPrompt + ": ")
				if err != nil {
					return nil, err
				}
				reason = pyStrip(r)
			}
		} else if ans, reason, err = scriptedAnswer(n, scripted); err != nil {
			return nil, err
		}
		if ans != "" || n.Required {
			var r any
			if n.Reason {
				r = reason
			}
			stamp := created
			if in.today == "" {
				stamp = time.Now().Format("2006-01-02T15:04:05")
			}
			entries = append(entries, obj("node", n.ID, "question", n.Text, "answer", ans, "reason", r, "time", stamp))
		}
		for _, fid := range n.flagIDs(ans) {
			if key := encode(fid, hashStyle); !seenFlag[key] {
				seenFlag[key] = true
				flags = append(flags, fid)
			}
		}
		if n.ID == "q_aware" && n.Type == "date" && ans != "" {
			d, _ := parseDay(ans)
			refs = referenceDates(d)
		}
		if !n.IsMap {
			id = n.Next
		} else if id, _ = n.nextFor(ans); id == nil {
			return nil, usagef("node %s has no next node for answer '%s'", n.ID, ans)
		}
	}
	// Keep the flag text with the ID so the record reads without the flow file.
	flagObjs := make([]any, len(flags))
	for i, fid := range flags {
		text, _ := f.flagText(fid)
		flagObjs[i] = obj("id", fid, "text", text)
	}
	return obj(
		"record_id", in.recordID,
		"flow_id", f.ID,
		"flow_version", f.Version,
		"flow_sha256", sha,
		"entered_by", in.enteredBy,
		"created", created,
		"answers", entries,
		"flags", flagObjs,
		"reference_dates", refs,
		"decision", nil,
	), nil
}
