"""Make the golden files from the original Python tool.

Run from the repository root of the port:
    python golden/make_golden.py ../complaint-triage-helper
It reads golden/cases.json, runs each case with the original, and writes the
expected output to golden/out/ and the exit code back into golden/cases.json.
"""

import json
import os
import shutil
import subprocess
import sys
import tempfile

ORIGINAL = os.path.abspath(sys.argv[1] if len(sys.argv) > 1 else "../complaint-triage-helper")
HERE = os.path.dirname(os.path.abspath(__file__))


def main():
    with open(os.path.join(HERE, "cases.json"), encoding="utf-8") as fh:
        cases = json.load(fh)
    env = dict(os.environ, PYTHONPATH=ORIGINAL, PYTHONIOENCODING="utf-8")
    for case in cases:
        with tempfile.TemporaryDirectory() as tmp:
            tmp = tmp.replace("\\", "/")
            if case.get("copy"):
                shutil.copy(case["copy"], os.path.join(tmp, "rec.json"))
            args = [a.replace("{tmp}", tmp) for a in case["args"]]
            proc = subprocess.run([sys.executable, "-m", "ctriage", *args], capture_output=True, env=env)
            case["exit"] = proc.returncode
            if case.get("file"):
                with open(case["file"].replace("{tmp}", tmp), "rb") as fh:
                    data = fh.read()
            else:
                data = proc.stdout
        with open(os.path.join(HERE, "out", case["name"] + ".txt"), "wb") as fh:
            fh.write(data.replace(b"\r\n", b"\n"))
        print(case["name"], case["exit"])
    with open(os.path.join(HERE, "cases.json"), "w", encoding="utf-8", newline="\n") as fh:
        json.dump(cases, fh, indent=2)
        fh.write("\n")


if __name__ == "__main__":
    main()
