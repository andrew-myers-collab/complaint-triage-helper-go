package main

// Intake record files: load, save, hash, and the REC001 to REC006 rules.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const idPrefix = "CT-DEMO-"

var (
	idPattern  = regexp.MustCompile(`^CT-DEMO-(\d{4})\n?$`)
	recordKeys = []string{"record_id", "flow_id", "flow_version", "flow_sha256", "entered_by", "created",
		"answers", "flags", "reference_dates", "decision"}
)

// canonicalHash is the SHA-256 of the sorted, compact, ASCII JSON of the
// record without its decision key.
func canonicalHash(rec *Object) string {
	sum := sha256.Sum256([]byte(encode(rec.without("decision"), hashStyle)))
	return hex.EncodeToString(sum[:])
}

// loadRecord reads a record file and adds each missing top-level key as null.
func loadRecord(path string) (*Object, error) {
	v, _, err := readJSON(path, "record")
	if err != nil {
		return nil, err
	}
	rec, ok := v.(*Object)
	if _, isList := rec.Val("answers").([]any); !ok || !isList {
		return nil, usagef("%s: not an intake record (no 'answers' list)", path)
	}
	for _, k := range recordKeys {
		if !rec.Has(k) {
			rec.Set(k, nil)
		}
	}
	return rec, nil
}

// saveRecord writes the record as UTF-8 JSON with LF line ends.
func saveRecord(path string, rec *Object) error {
	if err := os.WriteFile(path, []byte(encode(rec, recordStyle)+"\n"), 0o644); err != nil {
		return usagef("cannot write record %s: %v", path, err)
	}
	return nil
}

// nextRecordID returns the next free CT-DEMO-NNNN ID among the JSON records in folder.
func nextRecordID(folder string) string {
	top := 0
	entries, _ := os.ReadDir(folder)
	for _, e := range entries {
		if !strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(folder, e.Name()))
		if err != nil {
			continue
		}
		v, err := parseJSON(raw)
		o, ok := v.(*Object)
		if err != nil || !ok {
			continue
		}
		rid := any("")
		if r, has := o.Get("record_id"); has {
			rid = r
		}
		if m := idPattern.FindStringSubmatch(pyStr(rid)); m != nil {
			if n, _ := strconv.Atoi(m[1]); n > top {
				top = n
			}
		}
	}
	return fmt.Sprintf("%s%04d", idPrefix, top+1)
}

// answers returns the answer entries of a record. A non-object entry reads as empty.
func answers(rec *Object) []*Object {
	list, _ := rec.Val("answers").([]any)
	out := make([]*Object, len(list))
	for i, a := range list {
		out[i] = asObject(a)
	}
	return out
}

// getOr returns the value for key, or def when the key is missing.
func getOr(o *Object, key string, def any) any {
	if v, ok := o.Get(key); ok {
		return v
	}
	return def
}

// pathStep is one node on the answered path, with its entry or nil.
type pathStep struct {
	node  *Node
	entry *Object
}

// answeredPath walks the flow along the recorded answers.
func answeredPath(rec *Object, f *Flow) []pathStep {
	byNode := map[string]*Object{}
	for _, a := range answers(rec) {
		if id, ok := a.Val("node").(string); ok {
			byNode[id] = a
		}
	}
	var steps []pathStep
	seen := map[string]bool{}
	id := f.Start
	for id != endID {
		n, ok := f.node(id)
		if !ok || seen[n.ID] {
			break
		}
		seen[n.ID] = true
		entry := byNode[n.ID]
		steps = append(steps, pathStep{n, entry})
		if !n.IsMap {
			id = n.Next
			continue
		}
		ans, isStr := entry.Val("answer").(string)
		next, found := n.nextFor(ans)
		if entry == nil || !isStr || !found {
			break
		}
		id = next
	}
	return steps
}

// checkRecord returns the REC findings. With a flow, it uses the required
// and reason settings of the flow. flowSHA is empty when no flow file is given.
func checkRecord(rec *Object, f *Flow, flowSHA string) []Finding {
	var out []Finding
	add := func(id, where, msg string) { out = append(out, Finding{id, "ERROR", where, msg}) }
	if f != nil {
		for _, s := range answeredPath(rec, f) {
			if s.node.Required && (s.entry == nil || pyStr(getOr(s.entry, "answer", "")) == "") {
				add("REC001", s.node.ID, "required question has no answer")
			}
			if s.entry != nil && s.node.Reason {
				reason := s.entry.Val("reason")
				if !truthy(reason) || pyStrip(pyStr(reason)) == "" {
					add("REC002", s.node.ID, "reason or evidence is empty")
				}
			}
		}
	} else {
		// Without the flow: an empty answer is recorded only for a required node,
		// and reason is null only when the node did not ask for one.
		for _, a := range answers(rec) {
			where := pyStr(getOr(a, "node", "?"))
			if pyStr(getOr(a, "answer", "")) == "" {
				add("REC001", where, "required question has no answer")
			}
			if r := a.Val("reason"); r != nil && pyStrip(pyStr(r)) == "" {
				add("REC002", where, "reason or evidence is empty")
			}
		}
	}
	for _, a := range answers(rec) {
		if a.Val("node") != "q_aware" {
			continue
		}
		aware, ok1 := parseDay(first10(pyStr(a.Val("answer"))))
		created, ok2 := parseDay(first10(pyStr(rec.Val("created"))))
		if ok1 && ok2 && aware.After(created) {
			add("REC003", "q_aware", fmt.Sprintf("awareness date %s is after the record created date %s",
				aware.Format(isoDay), created.Format(isoDay)))
		}
	}
	if d := rec.Val("decision"); d != nil {
		dec, ok := d.(*Object)
		if !ok || dec.Val("record_sha256") != canonicalHash(rec) {
			add("REC004", "decision", "record changed after the decision (record_sha256 does not match)")
		}
	} else if flags := rec.Val("flags"); truthy(flags) {
		out = append(out, Finding{"REC005", "WARN", "decision",
			fmt.Sprintf("%d flag(s) and no decision recorded (open item for the reviewer)", pyLen(flags))})
	}
	if flowSHA != "" && rec.Val("flow_sha256") != flowSHA {
		add("REC006", "flow_sha256", "flow file differs from the flow used for this record")
	}
	return out
}

// first10 returns the first 10 characters of s.
func first10(s string) string {
	r := []rune(s)
	if len(r) > 10 {
		r = r[:10]
	}
	return string(r)
}
