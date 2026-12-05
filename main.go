// Command ctriage is a guided complaint intake helper.
// It records each answer with its reason and raises review prompts.
// It never decides reportability: a qualified person does.
package main

import "os"

func main() {
	os.Exit(run(os.Args[1:], env{os.Stdin, os.Stdout, os.Stderr}))
}
