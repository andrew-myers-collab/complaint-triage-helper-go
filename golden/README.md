# Golden files

Each case in `cases.json` was run with the original Python tool `complaint-triage-helper` on the synthetic
sample data in `samples/`. The expected output is in `out/<name>.txt` and the expected exit code is in
`cases.json`.

- Cases without `file`: `out/<name>.txt` is the standard output of the command.
- Cases with `file`: `out/<name>.txt` is the record file that the command wrote (`run` and `decide`).
  `{tmp}` is an empty temporary folder; `copy` names a sample record that is copied to `{tmp}/rec.json` first.

The cases cover clean input (the demo flow, records 0001 to 0003), planted defects (the bad flow, record 0004
with empty answers and reasons, record 0005 edited after its decision), and edge cases (Markdown and JSON
formats, a decision with non-ASCII text, a run with an empty required answer).

To make the files again, run this from the repository root, with the original next to this repository:

```
python golden/make_golden.py ../complaint-triage-helper
```

`TestGolden` in `golden_test.go` runs each case with the Go port and compares the output with these files
(line ends normalized to LF).
