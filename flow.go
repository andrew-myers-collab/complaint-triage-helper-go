package main

// Flow files: load, shape check, and the FLW001 to FLW007 rules.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
)

const endID = "end"

var nodeTypes = []string{"yes_no", "choice", "date", "text", "number"}

// usageError is bad input or an unreadable file. The CLI exits with code 2.
type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

func usagef(format string, args ...any) error {
	return &usageError{fmt.Sprintf(format, args...)}
}

// Finding is one rule result. The JSON key order is id, sev, where, msg.
type Finding struct {
	ID, Sev, Where, Msg string
}

func (f Finding) object() *Object {
	return obj("id", f.ID, "sev", f.Sev, "where", f.Where, "msg", f.Msg)
}

func hasError(findings []Finding) bool {
	for _, f := range findings {
		if f.Sev == "ERROR" {
			return true
		}
	}
	return false
}

// branch is one entry of a next map or a flags map, in file order.
type branch struct {
	answer string
	value  any
}

// Node is one question of a flow.
type Node struct {
	ID       string
	Type     string
	Text     any
	Reason   bool
	Required bool
	Choices  []string
	NextMap  []branch // set when next is an object
	IsMap    bool
	Next     any // set when next is not an object
	Flags    []branch
}

// targets returns the next targets in declared order.
func (n *Node) targets() []any {
	if !n.IsMap {
		return []any{n.Next}
	}
	out := make([]any, len(n.NextMap))
	for i, b := range n.NextMap {
		out[i] = b.value
	}
	return out
}

// nextFor returns the next target for an answer of a branch node.
func (n *Node) nextFor(answer string) (any, bool) {
	for _, b := range n.NextMap {
		if b.answer == answer {
			return b.value, true
		}
	}
	return nil, false
}

// flagIDs returns the flag IDs that an answer raises.
func (n *Node) flagIDs(answer string) []any {
	for _, b := range n.Flags {
		if b.answer == answer {
			return items(b.value)
		}
	}
	return nil
}

// allowed returns the answers that a branch node accepts.
func (n *Node) allowed() []string {
	switch n.Type {
	case "yes_no":
		return []string{"yes", "no"}
	case "choice":
		return n.Choices
	}
	return nil
}

// Flow is a loaded question flow with nodes in file order.
type Flow struct {
	ID, Version any
	Start       any
	Nodes       []*Node
	byID        map[string]*Node
	FlagTexts   []branch
}

func (f *Flow) node(id any) (*Node, bool) {
	s, ok := id.(string)
	if !ok {
		return nil, false
	}
	n, ok := f.byID[s]
	return n, ok
}

func (f *Flow) flagText(id any) (any, bool) {
	s, ok := id.(string)
	if !ok {
		return "", false
	}
	for _, b := range f.FlagTexts {
		if b.answer == s {
			return b.value, true
		}
	}
	return "", false
}

// items lists the members of a flag ID list (a string gives its characters).
func items(v any) []any {
	switch t := v.(type) {
	case []any:
		return t
	case string:
		var out []any
		for _, r := range t {
			out = append(out, string(r))
		}
		return out
	case *Object:
		var out []any
		for _, k := range t.Keys() {
			out = append(out, k)
		}
		return out
	}
	return nil
}

func ordered(o *Object) []branch {
	var out []branch
	for _, k := range o.Keys() {
		out = append(out, branch{k, o.Val(k)})
	}
	return out
}

// readJSON reads a JSON file and returns the value and the raw bytes.
func readJSON(path, what string) (any, []byte, error) {
	raw, err := os.ReadFile(path)
	if err == nil {
		var v any
		if v, err = parseJSON(raw); err == nil {
			return v, raw, nil
		}
	}
	return nil, nil, usagef("cannot read %s %s: %v", what, path, err)
}

// loadFlow reads a flow file and returns the flow and the SHA-256 of its bytes.
func loadFlow(path string) (*Flow, string, error) {
	_, raw, err := readJSON(path, "flow")
	if err != nil {
		return nil, "", err
	}
	return parseFlow(raw, path)
}

func parseFlow(raw []byte, path string) (*Flow, string, error) {
	v, err := parseJSON(raw)
	if err != nil {
		return nil, "", usagef("cannot read flow %s: %v", path, err)
	}
	f, err := buildFlow(v, path)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(raw)
	return f, hex.EncodeToString(sum[:]), nil
}

// buildFlow rejects a file that is not a flow at all (exit 2, not a rule finding).
func buildFlow(v any, path string) (*Flow, error) {
	top, ok := v.(*Object)
	nodes, nodesOK := top.Val("nodes").(*Object)
	if !ok || !nodesOK || !top.Has("start") {
		return nil, usagef("%s: a flow needs 'start' and a 'nodes' object", path)
	}
	f := &Flow{ID: top.Val("flow_id"), Version: top.Val("version"), Start: top.Val("start"), byID: map[string]*Node{}}
	if top.Has("flags") {
		flags, ok := top.Val("flags").(*Object)
		if !ok {
			return nil, usagef("%s: 'flags' must be an object", path)
		}
		f.FlagTexts = ordered(flags)
	}
	for _, id := range nodes.Keys() {
		if id == endID {
			return nil, usagef("%s: '%s' is reserved and cannot be a node ID", path, endID)
		}
		raw, ok := nodes.Val(id).(*Object)
		typ, _ := raw.Val("type").(string)
		if !ok || !contains(nodeTypes, typ) {
			return nil, usagef("%s: node %s needs a type from %s", path, id, strings.Join(nodeTypes, ", "))
		}
		n := &Node{ID: id, Type: typ, Text: "", Reason: truthy(raw.Val("reason")), Required: true}
		if t, ok := raw.Get("text"); ok {
			n.Text = t
		}
		if r, ok := raw.Get("required"); ok {
			n.Required = truthy(r)
		}
		if typ == "choice" {
			list, ok := raw.Val("choices").([]any)
			if !ok || len(list) == 0 {
				return nil, usagef("%s: choice node %s needs a non-empty 'choices' list", path, id)
			}
			for _, c := range list {
				n.Choices = append(n.Choices, pyStr(c))
			}
		}
		if raw.Has("flags") {
			flags, ok := raw.Val("flags").(*Object)
			if !ok {
				return nil, usagef("%s: node %s 'flags' must be an object", path, id)
			}
			n.Flags = ordered(flags)
		}
		if m, ok := raw.Val("next").(*Object); ok {
			n.IsMap, n.NextMap = true, ordered(m)
		} else {
			n.Next = raw.Val("next")
		}
		f.Nodes = append(f.Nodes, n)
		f.byID[id] = n
	}
	return f, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// walkOrder returns the node IDs reachable from start, breadth first.
func (f *Flow) walkOrder() []string {
	seen := map[string]bool{}
	var order []string
	queue := []any{f.Start}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		n, ok := f.node(id)
		if !ok || seen[n.ID] {
			continue
		}
		seen[n.ID] = true
		order = append(order, n.ID)
		for _, t := range n.targets() {
			if _, isStr := t.(string); isStr {
				queue = append(queue, t)
			}
		}
	}
	return order
}

func (f *Flow) reachesEnd() bool {
	for _, id := range f.walkOrder() {
		for _, t := range f.byID[id].targets() {
			if t == endID {
				return true
			}
		}
	}
	return false
}

// findCycles returns one node path per back edge of the next graph.
func (f *Flow) findCycles() [][]string {
	const open, done = 1, 2
	state := map[string]int{}
	var cycles [][]string
	var visit func(id string, path []string)
	visit = func(id string, path []string) {
		state[id] = open
		for _, t := range f.byID[id].targets() {
			n, ok := f.node(t)
			if !ok {
				continue
			}
			switch state[n.ID] {
			case open:
				for i, p := range path {
					if p == n.ID {
						cyc := append(append([]string{}, path[i:]...), n.ID)
						cycles = append(cycles, cyc)
						break
					}
				}
			case 0:
				visit(n.ID, append(append([]string{}, path...), n.ID))
			}
		}
		state[id] = done
	}
	for _, n := range f.Nodes {
		if state[n.ID] == 0 {
			visit(n.ID, []string{n.ID})
		}
	}
	return cycles
}

// checkFlow returns the FLW findings of a flow in rule order.
func checkFlow(f *Flow) []Finding {
	var out []Finding
	add := func(id, sev, where, msg string) { out = append(out, Finding{id, sev, where, msg}) }
	_, startOK := f.node(f.Start)

	// FLW001: start and next targets must be node IDs or "end".
	if !startOK {
		add("FLW001", "ERROR", "start", fmt.Sprintf("start '%s' is not a node ID", pyStr(f.Start)))
	}
	for _, n := range f.Nodes {
		for _, t := range n.targets() {
			if _, ok := f.node(t); t != endID && !ok {
				add("FLW001", "ERROR", n.ID, fmt.Sprintf("next target '%s' is not a node ID or '%s'", pyStr(t), endID))
			}
		}
	}

	// FLW002: every node can be reached from start.
	reached := map[string]bool{}
	for _, id := range f.walkOrder() {
		reached[id] = true
	}
	for _, n := range f.Nodes {
		if !reached[n.ID] {
			add("FLW002", "WARN", n.ID, "node cannot be reached from start")
		}
	}

	// FLW003: no cycles.
	for _, cyc := range f.findCycles() {
		add("FLW003", "ERROR", cyc[0], "cycle: "+strings.Join(cyc, " -> "))
	}

	// FLW004: branch maps cover each answer; flag keys are allowed answers.
	for _, n := range f.Nodes {
		allowed := n.allowed()
		if (n.Type == "yes_no" || n.Type == "choice") && n.IsMap {
			for _, ans := range allowed {
				if _, ok := n.nextFor(ans); !ok {
					add("FLW004", "ERROR", n.ID, fmt.Sprintf("next map has no entry for answer '%s'", ans))
				}
			}
		}
		for _, b := range n.Flags {
			if !contains(allowed, b.answer) {
				add("FLW004", "ERROR", n.ID, fmt.Sprintf("flags key '%s' is not an allowed answer", b.answer))
			}
		}
	}

	// FLW005: flag IDs exist; a path reaches "end".
	for _, n := range f.Nodes {
		for _, b := range n.Flags {
			for _, id := range items(b.value) {
				if _, ok := f.flagText(id); !ok {
					add("FLW005", "ERROR", n.ID, fmt.Sprintf("flag '%s' is not in the top-level flags map", pyStr(id)))
				}
			}
		}
	}
	if startOK && !f.reachesEnd() {
		add("FLW005", "ERROR", "start", fmt.Sprintf("no path from start reaches '%s'", endID))
	}

	// FLW006: no decision phrase in node or flag text.
	type text struct {
		where string
		value any
	}
	var texts []text
	for _, n := range f.Nodes {
		texts = append(texts, text{n.ID, n.Text})
	}
	for _, b := range f.FlagTexts {
		texts = append(texts, text{"flag " + b.answer, b.value})
	}
	for _, t := range texts {
		for _, p := range findPhrases(pyStr(t.value)) {
			add("FLW006", "ERROR", t.where, fmt.Sprintf("text contains the decision phrase '%s'", p))
		}
	}

	// FLW007: a node that raises flags asks for a reason.
	for _, n := range f.Nodes {
		if (n.Type == "yes_no" || n.Type == "choice") && !n.Reason && raisesFlags(n) {
			add("FLW007", "WARN", n.ID, "node raises flags but asks no reason (a flag answer needs a stated basis)")
		}
	}
	return out
}

func raisesFlags(n *Node) bool {
	for _, b := range n.Flags {
		if truthy(b.value) {
			return true
		}
	}
	return false
}
