#!/usr/bin/env python3
"""release_smoke: check a built yy.exe on the three release smoke paths.

Usage:
  python scripts/release_smoke.py --exe dist/windows-amd64/yy.exe
  python scripts/release_smoke.py --exe yy.exe --log release-smoke.log

The three checks, run on the built executable with no window and no
clicking:

  1. start yy.exe --version: the process starts, links and exits 0;
  2. open a CSV table through `yy smoke`, read-write, cells intact;
  3. preview an xlsx workbook through `yy smoke`, read-only, cells intact.

Each check prints PASS or FAIL, a summary line closes the run, and the full
output is written to the log file (release-smoke.log by default). Exit 0
when all three pass, 1 when one fails, 2 on bad input. It is an offline
script: the release pipeline does not run it yet.
"""

import argparse
import os
import subprocess
import sys
import tempfile
import zipfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
DEFAULT_EXE = os.path.join("dist", "windows-amd64", "yy.exe")
DEFAULT_LOG = "release-smoke.log"
DEFAULT_TIMEOUT = 60

CSV_FIXTURE = "name,value\nalpha,1\nbeta,2\n"
SHEET_ROWS = [["name", "value"], ["alpha", "1"], ["beta", "2"]]


def _col_name(i):
    name = ""
    n = i + 1
    while n > 0:
        name = chr(ord("A") + (n - 1) % 26) + name
        n = (n - 1) // 26
    return name


def build_xlsx(path, rows=None):
    """Write a minimal single-sheet .xlsx holding rows as inline strings."""
    rows = rows if rows is not None else SHEET_ROWS
    cols = max((len(r) for r in rows), default=0) or 1
    cells = []
    for r, row in enumerate(rows, start=1):
        parts = []
        for c in range(cols):
            text = row[c] if c < len(row) else ""
            ref = "%s%d" % (_col_name(c), r)
            parts.append('<c r="%s" t="inlineStr"><is><t>%s</t></is></c>' % (ref, _xml_escape(text)))
        cells.append('<row r="%d">%s</row>' % (r, "".join(parts)))
    sheet = (
        '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>\n'
        '<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
        '<dimension ref="A1:%s%d"/><sheetData>%s</sheetData></worksheet>'
        % (_col_name(cols - 1), len(rows), "".join(cells))
    )
    workbook = (
        '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>\n'
        '<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" '
        'xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">'
        '<sheets><sheet name="Sheet1" sheetId="1" r:id="rId1"/></sheets></workbook>'
    )
    rels = (
        '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>\n'
        '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
        '<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" '
        'Target="worksheets/sheet1.xml"/></Relationships>'
    )
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr("xl/workbook.xml", workbook)
        z.writestr("xl/_rels/workbook.xml.rels", rels)
        z.writestr("xl/worksheets/sheet1.xml", sheet)
    return path


def _xml_escape(text):
    return (text.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;"))


def write_fixtures(folder):
    """Write the CSV and xlsx fixtures the smoke checks open."""
    csv_path = os.path.join(folder, "sample.csv")
    with open(csv_path, "w", encoding="utf-8", newline="\n") as f:
        f.write(CSV_FIXTURE)
    xlsx_path = os.path.join(folder, "sample.xlsx")
    build_xlsx(xlsx_path)
    return csv_path, xlsx_path


def _default_runner(cmd, timeout):
    try:
        r = subprocess.run(cmd, capture_output=True, text=True, timeout=timeout)
        return r.returncode, (r.stdout or "") + (r.stderr or "")
    except subprocess.TimeoutExpired:
        return 124, "timed out after %ds" % timeout


def smoke_steps(exe, runner=None, timeout=DEFAULT_TIMEOUT):
    """Run the three checks; return (results, log_text).

    Each result is a dict: name, ok, detail, command, output. The runner is
    (command, timeout) -> (returncode, output); tests inject a fake one.
    """
    run = runner or _default_runner
    results = []
    lines = []

    def record(name, ok, detail, cmd, output):
        results.append({"name": name, "ok": ok, "detail": detail, "command": cmd, "output": output})
        lines.append("$ " + " ".join(str(c) for c in cmd))
        if output.strip():
            lines.append(output.rstrip())
        lines.append("%s %s: %s" % ("PASS" if ok else "FAIL", name, detail))

    # 1. The executable starts and exits cleanly.
    cmd = [exe, "--version"]
    rc, out = run(cmd, timeout)
    first = out.strip().splitlines()[0].strip() if out.strip() else ""
    ok = rc == 0 and first.startswith("yy ")
    record("start yy.exe", ok, "version %r (exit %d)" % (first, rc), cmd, out)

    # 2 and 3. `yy smoke` opens the CSV and previews the xlsx.
    with tempfile.TemporaryDirectory(prefix="yy-release-smoke-") as tmp:
        csv_path, xlsx_path = write_fixtures(tmp)
        cmd = [exe, "smoke", "--csv", csv_path, "--xlsx", xlsx_path]
        rc, out = run(cmd, timeout)
        out_lines = out.splitlines()
        csv_ok = any(line.startswith("PASS csv table:") for line in out_lines)
        xlsx_ok = any(line.startswith("PASS xlsx preview:") for line in out_lines)
        csv_detail = next((line for line in out_lines if line.startswith(("PASS csv table:", "FAIL csv table:"))),
                          "smoke: exit %d" % rc)
        xlsx_detail = next((line for line in out_lines if line.startswith(("PASS xlsx preview:", "FAIL xlsx preview:"))),
                           "smoke: exit %d" % rc)
        # `yy smoke` exits non-zero when either check fails; the per-check PASS
        # and FAIL lines are the truth, so read those and keep the exit code
        # only as the fallback detail.
        record("open CSV table", csv_ok, csv_detail, cmd, out)
        record("open xlsx read-only preview", xlsx_ok, xlsx_detail, cmd, out)
    return results, "\n".join(lines) + "\n"


def summarize(results):
    """Return (passed, failed, summary_lines)."""
    passed = sum(1 for r in results if r["ok"])
    failed = len(results) - passed
    lines = ["%s %s: %s" % ("PASS" if r["ok"] else "FAIL", r["name"], r["detail"]) for r in results]
    if failed:
        lines.append("release smoke: failed (%d of %d checks)" % (failed, len(results)))
    else:
        lines.append("release smoke: ok (%d checks)" % len(results))
    return passed, failed, lines


def main(argv=None, runner=None, log_out=None):
    ap = argparse.ArgumentParser(description="Smoke-check a built yy.exe without clicking.")
    ap.add_argument("--exe", default=DEFAULT_EXE, help="path to yy.exe (default %s)" % DEFAULT_EXE)
    ap.add_argument("--log", default=DEFAULT_LOG, help="log file to write (default %s)" % DEFAULT_LOG)
    ap.add_argument("--timeout", type=int, default=DEFAULT_TIMEOUT,
                    help="per-check timeout in seconds (default %d)" % DEFAULT_TIMEOUT)
    args = ap.parse_args(argv)
    print = log_out or (lambda s: sys.stdout.write(s + "\n"))
    exe = args.exe
    if not os.path.isabs(exe) and not os.path.isfile(exe):
        candidate = os.path.join(ROOT, exe)
        if os.path.isfile(candidate):
            exe = candidate
    if not os.path.isfile(exe):
        print("release_smoke: executable not found: %s" % args.exe)
        return 2
    if args.timeout <= 0:
        print("release_smoke: timeout must be positive")
        return 2

    results, log_text = smoke_steps(exe, runner=runner, timeout=args.timeout)
    _, failed, summary = summarize(results)
    log_text = "release smoke: %s\n" % os.path.abspath(exe) + log_text + "\n".join(summary) + "\n"
    try:
        with open(args.log, "w", encoding="utf-8", newline="\n") as f:
            f.write(log_text)
    except OSError as e:
        print("release_smoke: could not write log %s: %s" % (args.log, e))
        return 2
    for line in summary:
        print(line)
    print("release_smoke: log written to %s" % args.log)
    return 0 if failed == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
