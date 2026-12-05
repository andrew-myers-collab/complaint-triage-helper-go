package main

// Decision phrases that must never appear in tool text or flow text.
// This is the only file that holds the phrase list. The guard test skips it.

import "strings"

// The words are kept apart and joined at start-up, so a plain search of the
// source and the binary finds no phrase.
var phrases = joinWords(
	[]string{"is", "reportable"},
	[]string{"not", "reportable"},
	[]string{"no", "report", "required"},
	[]string{"report", "required"},
	[]string{"MDR", "required"},
)

func joinWords(groups ...[]string) []string {
	out := make([]string, len(groups))
	for i, g := range groups {
		out[i] = strings.Join(g, " ")
	}
	return out
}

// findPhrases returns the decision phrases in text (case-insensitive), in list order.
func findPhrases(text string) []string {
	low := strings.ToLower(text)
	var found []string
	for _, p := range phrases {
		if strings.Contains(low, strings.ToLower(p)) {
			found = append(found, p)
		}
	}
	return found
}
