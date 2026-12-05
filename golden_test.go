package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// goldenCase is one entry of golden/cases.json. The expected output came from
// the original tool (see golden/README.md).
type goldenCase struct {
	Name string   `json:"name"`
	Args []string `json:"args"`
	Exit int      `json:"exit"`
	File string   `json:"file"` // compare this written file, not stdout
	Copy string   `json:"copy"` // copy this file to {tmp}/rec.json first
}

// runCLI runs one command line and returns the exit code, stdout, and stderr.
func runCLI(t *testing.T, stdin string, argv ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(argv, env{strings.NewReader(stdin), &out, &errOut})
	return code, out.String(), errOut.String()
}

func readText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

func TestGolden(t *testing.T) {
	var cases []goldenCase
	if err := json.Unmarshal([]byte(readText(t, "golden/cases.json")), &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 3 {
		t.Fatalf("need 3 or more golden cases, have %d", len(cases))
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			tmp := filepath.ToSlash(t.TempDir())
			if c.Copy != "" {
				if err := os.WriteFile(tmp+"/rec.json", []byte(readText(t, c.Copy)), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			argv := make([]string, len(c.Args))
			for i, a := range c.Args {
				argv[i] = strings.ReplaceAll(a, "{tmp}", tmp)
			}
			code, out, errOut := runCLI(t, "", argv...)
			if code != c.Exit {
				t.Fatalf("exit %d, want %d; stderr: %s", code, c.Exit, errOut)
			}
			got := out
			if c.File != "" {
				got = readText(t, strings.ReplaceAll(c.File, "{tmp}", tmp))
			}
			want := readText(t, filepath.Join("golden", "out", c.Name+".txt"))
			if got != want {
				t.Errorf("output differs from golden/out/%s.txt\n--- got ---\n%s\n--- want ---\n%s", c.Name, got, want)
			}
		})
	}
}
