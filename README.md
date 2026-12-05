# complaint-triage-helper-go

[![ci](https://github.com/andrew-myers-collab/complaint-triage-helper-go/actions/workflows/ci.yml/badge.svg)](https://github.com/andrew-myers-collab/complaint-triage-helper-go/actions/workflows/ci.yml)

This tool never decides whether a complaint is reportable. A qualified person decides.

A Go port of `complaint-triage-helper` (Python). Same commands, options, rule IDs, messages, record format,
hashes, and exit codes, so a reader can compare the two implementations.

## Problem

Complaint intake often starts as a free-text e-mail. The facts a reviewer needs (what happened, any injury,
was the device used as labeled, when the company became aware) are often missing or have no stated basis.
`ctriage` runs a guided question flow, records each answer with the reason or evidence for it, raises review
prompts (flags) for a person, and produces a complete intake record. The reviewer then enters their own
decision and rationale. The tool has no rule, score, or default that suggests a reportability outcome.

## Quick start

Go 1.22 or later, standard library only.

```
go run . demo                                   # run the injury-mention sample, print report and check
go run . flow-check samples/flows/demo-intake.json
go run . run samples/flows/demo-intake.json --out my-records/new.json --entered-by "Complaint handler"
go run . check my-records/new.json --flow samples/flows/demo-intake.json
go run . report my-records/new.json --format md
go run . decide my-records/new.json --decision "<your decision>" --by "<your role>" --rationale "<your reasons>"
go test ./...
```

`go build -o ctriage .` gives a single binary. `run` without `--answers` asks each question on the console.
With `--answers FILE` it takes the answers from a JSON file and exits 2 on a missing or bad answer. The output
folder must exist; `run` does not overwrite a file.

## Sample output (real)

Output of `go run . demo` (the same text as `python -m ctriage demo` of the original; the flow hash line is cut here):

```
Complaint intake CT-DEMO-0002 (flow DEMO-INTAKE 1.0)
  Entered by: Complaint handler  Created: 2026-03-04T09:00:00
  Flow SHA-256: 0b70c9c3...
Answers
  Q: Describe the event in the reporter's words.  A: Clinician says a DEMO-2002 instrument edge caught a glove during a procedure.
  Q: DEMO catalog number of the device (for example DEMO-1001).  A: DEMO-2002
     Reason: catalog number given by the reporter
  ...
  Q: Date the company first became aware of the event  A: 2026-03-03
     Reason: date stamp of the reporter e-mail in the demo intake log
Points for the reviewer
  - INJURY_MENTIONED: The report mentions an injury. A qualified person must review it against the company MDR procedure.
Reference dates only: aware 2026-03-03; +30 calendar days 2026-04-02; +5 work days 2026-03-10
  Reference dates only. The reviewer decides which time frame, if any, applies (see 21 CFR 803.50 and 803.53).
Reportability decision: NOT MADE. This tool does not decide reportability. Decision by: ____ Date: ____

WARN  REC005 decision: 1 flag(s) and no decision recorded (open item for the reviewer)
check CT-DEMO-0002: 0 error(s), 1 warning(s)
```

`go run . flow-check samples/flows/bad-flow.json` (exit 1):

```
ERROR FLW001 q_loop_a: next target 'q_ghost' is not a node ID or 'end'
ERROR FLW003 q_loop_a: cycle: q_loop_a -> q_loop_b -> q_loop_a
ERROR FLW004 q_start: next map has no entry for answer 'no'
ERROR FLW006 q_final: text contains the decision phrase '...'
samples/flows/bad-flow.json: 4 error(s), 0 warning(s)
```

## Commands

| Command | Exit codes |
|---|---|
| `flow-check FLOW.json` | 0 no ERROR, 1 one or more ERROR, 2 unreadable file |
| `run FLOW.json --out RECORD.json --entered-by ROLE [--answers ANSWERS.json] [--today YYYY-MM-DD]` | 0 saved, 2 usage error |
| `check RECORD.json [--flow FLOW.json]` | 0 no ERROR, 1 one or more ERROR, 2 unreadable file |
| `report RECORD.json` | 0, or 2 unreadable file |
| `decide RECORD.json --decision TEXT --by ROLE --rationale TEXT [--date YYYY-MM-DD]` | 0 saved, 1 refused, 2 usage error |
| `sample-data --out DIR`, `demo` | 0 |

Global option: `--format text|json|md` (before or after the command). `--name=value` also works.

## Rules

| ID | Sev | Fires when |
|---|---|---|
| FLW001 | ERROR | `start` or a `next` target is not a node ID and not `"end"`. |
| FLW002 | WARN | A node cannot be reached from `start`. |
| FLW003 | ERROR | A cycle in the `next` graph. |
| FLW004 | ERROR | A `yes_no` or `choice` node with a `next` map that misses an answer, or a `flags` key that is not an allowed answer. |
| FLW005 | ERROR | A flag ID used by a node is not in the top-level `flags` map; or no path reaches `"end"`. |
| FLW006 | ERROR | Node or flag text contains a decision phrase (the list is in `guard.go`). |
| FLW007 | WARN | A `yes_no` or `choice` node with `reason: false` raises flags (a flag answer needs a stated basis). |
| REC001 | ERROR | A required node on the answered path has no answer. |
| REC002 | ERROR | A node with `reason: true` has an empty reason. |
| REC003 | ERROR | `q_aware` date is after the record `created` date. |
| REC004 | ERROR | A decision exists and `record_sha256` no longer matches (record changed after the decision). |
| REC005 | WARN | Flags exist and no decision is recorded (open item for the reviewer). |
| REC006 | ERROR | `flow_sha256` differs from the flow file given with `--flow`. |

A test scans every Go source file (except `guard.go`) and the sample flow for the decision phrases and fails
if one occurs.

## Flow, answers, and record formats

The same as the original. A flow has `flow_id`, `version`, `start`, `nodes` (node ID to node), and `flags`
(flag ID to text). Node fields: `type` (`yes_no`, `choice`, `date`, `text`, `number`), `text`, `reason`,
`required` (default true), `choices`, `next` (node ID, `"end"`, or a map from answer to node ID), and `flags`
(map from answer to a list of flag IDs). Answers file: `{"q_event": {"answer": "...", "reason": ""}, ...}`.

```
{"record_id", "flow_id", "flow_version", "flow_sha256", "entered_by", "created",
 "answers": [{"node", "question", "answer", "reason", "time"}],
 "flags": [{"id", "text"}], "reference_dates": {...},
 "decision": null | {"decision", "by", "rationale", "date", "record_sha256"}}
```

- `flow_sha256` is the SHA-256 of the flow file bytes.
- `record_sha256` is the SHA-256 of the record without `decision`, written as compact JSON with sorted keys and
  ASCII escapes (the same bytes as `json.dumps(..., sort_keys=True, separators=(",", ":"))` in the original).
  A record that the Python tool decided passes `check` in the Go tool, and the reverse.
- Only `decide` writes the `decision` block. It refuses (exit 1) when `check` has an ERROR, when the rationale
  has fewer than 20 characters, or when a decision already exists.

## Reference dates and their limits

When a `date` node has the ID `q_aware`, the record gets two reference dates: awareness date + 30 calendar
days, and awareness date + 5 work days (Monday to Friday). There is no holiday calendar, so a public holiday
counts as a work day. The report labels them: "Reference dates only. The reviewer decides which time frame, if
any, applies (see 21 CFR 803.50 and 803.53)." The tool does not say which time frame applies.

## Design notes

- Standard library only. One `main` package: `flow.go` (load, FLW rules), `runner.go` (question loop),
  `record.go` (hash, REC rules), `decide.go`, `report.go`, `dates.go`, `guard.go`, `samples.go`, `cli.go`.
- `jsonv.go` holds an ordered JSON value type and a small encoder. Records keep every key in file order, and
  the encoder writes JSON byte for byte like the original (indent 2, the same escapes, the same float form), so
  the record hash and the JSON output agree with the original.
- A flow is read into typed `Flow` and `Node` structs; records stay ordered JSON objects, because a record
  can hold keys that the tool does not know and the hash covers them.
- The sample files are built into the binary with `embed`. `demo` runs the flow on the embedded sample answers.
- Tests are table-driven. `golden/` holds 27 cases made by running the original (see `golden/README.md`).
- `.gitattributes` keeps LF line ends so the flow hash is the same on every OS.

## Differences from the original

- `sample-data` writes the committed sample files that are built into the binary. The original builds them
  again from Python data and code; the file contents are the same (a test checks this).
- Command-line parsing is a small hand-written parser, not `argparse`. Option abbreviations (for example
  `--ent` for `--entered-by`) are not accepted. Usage and error texts on stderr differ; exit codes are the same.
- The text of a file error (for example "no such file") comes from Go and differs from the Python text.
- When `run` or `decide` cannot write the record file, the port exits 2 with an error message. The original
  stops with a Python traceback (exit 1).
- A flow `text` node with a `next` map and an answer that is not in the map: the original stops with a
  traceback; the port exits 2.
- Values of unexpected JSON types (for example a number as a node ID in an answer entry) are shown with a
  Python-like text form; exotic cases can differ in their text.
- No rule of the original was left out. There is no HTML or SVG output in the original.

## What it does not do

- No automatic reportability, MDR, vigilance, or seriousness decision.
- No score or probability of reportability. Flags are prompts for a person, never conclusions.
- No e-mail or CRM integration.
- No EU MDR vigilance forms, no FDA Form 3500A, no eMDR files.
- No patient identity fields. No database: records are JSON files.

## Limits

- No holiday calendar for the work-day reference date.
- Dates: `YYYY-MM-DD` for answers; `--today`, `--date`, and the record dates also accept the other ISO 8601
  date forms that the original accepts (`YYYYMMDD` and ISO week dates).
- The answer of a `number` node is checked as a decimal number and stored as typed.

## Privacy

The flow schema has no field type for a name, birth date, address, or phone number. Do not enter patient
identity in free-text answers; the sample injury question tells the user this. Do not paste e-mail bodies into
the record; record a short summary and where the source is kept.

## No compliance claim

This is a drafting and intake aid. It makes no claim of conformity with 21 CFR Part 803, 21 CFR Part 820,
ISO 13485:2016, or EU MDR 2017/745. Records need human review before use in a quality system.

## Synthetic data

All data is synthetic. DEMO catalog numbers, lot numbers, events, and roles are fictional. There are no patient
names, dates of birth, or places.

## License

MIT. See `LICENSE`.
