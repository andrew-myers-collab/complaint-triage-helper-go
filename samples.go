package main

// Synthetic sample data, built into the binary. All text is fictional.

import (
	"embed"
	"os"
	"strings"
)

//go:embed samples/flows/*.json samples/answers/*.json samples/records/*.json
var sampleFS embed.FS

// sampleFiles lists the sample files in the order that sample-data writes them.
var sampleFiles = []string{
	"flows/demo-intake.json",
	"flows/bad-flow.json",
	"answers/cosmetic-packaging.json",
	"answers/injury-mention.json",
	"answers/malfunction-no-injury.json",
	"answers/incomplete.json",
	"records/CT-DEMO-0001.json",
	"records/CT-DEMO-0002.json",
	"records/CT-DEMO-0003.json",
	"records/CT-DEMO-0004.json",
	"records/CT-DEMO-0005.json",
}

func sampleBytes(name string) []byte {
	data, err := sampleFS.ReadFile("samples/" + name)
	if err != nil {
		panic(err) // the build embeds every listed file
	}
	return data
}

// joinPath joins like the original: no extra separator after one that is there.
func joinPath(dir, name string) string {
	sep := string(os.PathSeparator)
	if dir == "" || strings.HasSuffix(dir, "/") || strings.HasSuffix(dir, sep) {
		return dir + name
	}
	return dir + sep + name
}

// writeSamples writes the sample files under out and returns the written paths.
func writeSamples(out string) ([]string, error) {
	var written []string
	for _, d := range []string{"flows", "answers", "records"} {
		if err := os.MkdirAll(joinPath(out, d), 0o755); err != nil {
			return nil, usagef("cannot make folder %s: %v", joinPath(out, d), err)
		}
	}
	for _, name := range sampleFiles {
		dir, file, _ := strings.Cut(name, "/")
		path := joinPath(joinPath(out, dir), file)
		if err := os.WriteFile(path, sampleBytes(name), 0o644); err != nil {
			return nil, usagef("cannot write %s: %v", path, err)
		}
		written = append(written, path)
	}
	return written, nil
}
