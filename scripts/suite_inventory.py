#!/usr/bin/env python3
"""suite_inventory: read-only inventory of yy's own tests and gates.

Prints the numbers the test-effectiveness audit cites, from the working tree:

  - test functions, lines, assertion style (substring-only / nil-only /
    no assertion), t.Skip and time.Sleep counts;
  - coverage baseline gaps, low packages and baseline age;
  - golden eval oracle field usage, split and rubric counts;
  - fuzz targets, benchmark functions, mutation probe scope;
  - verify_fast checks and CI/nightly job counts.

Assertion style is classified by a Go AST scan (go/parser), not by text
heuristics: a test is "substring-only" when it asserts only through
strings.Contains/HasPrefix/HasSuffix and has no value comparison (== / !=
against a non-nil operand, ordering, DeepEqual/cmp.Diff); "nil-only" when it
has no substring assertion and only compares against nil (mostly err != nil).
The scanner is embedded below and run with `go run` in a temporary directory.

Usage:
  python -B scripts/suite_inventory.py
  python -B scripts/suite_inventory.py --json

It reads files only: it never edits, stages or commits anything, and it is not
part of verify_fast. The audit doc docs/2026-12-29-test-gate-effectiveness-audit.md
is the human-readable companion; rerun this script to refresh its figures.
"""

import argparse
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from collections import Counter

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
TEST_ROOTS = ("internal", "cmd", "mobile")

ASSERT_SCAN_GO = r'''package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

type pkgStat struct {
	Files                int `json:"files"`
	Tests                int `json:"tests"`
	NoAssert             int `json:"noAssert"`
	SubstringOnly        int `json:"substringOnly"`
	SubstringOnlyStrict  int `json:"substringOnlyStrict"`
	NilOnly              int `json:"nilOnly"`
	Other                int `json:"other"`
	ContainsTests        int `json:"containsTests"`
	ValueCmpTests        int `json:"valueCmpTests"`
	DeepEqTests          int `json:"deepEqTests"`
	SkipTests            int `json:"skipTests"`
	SleepTests           int `json:"sleepTests"`
	ParallelTests        int `json:"parallelTests"`
	SkipSitesInTest      int `json:"skipSitesInTest"`
	SkipSitesOutsideTest int `json:"skipSitesOutsideTest"`
	SleepCallSites       int `json:"sleepCallSites"`
}

type result struct {
	Pkgs   map[string]*pkgStat `json:"packages"`
	Totals pkgStat             `json:"totals"`
}

func isNil(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "nil"
}

func isTestingT(fd *ast.FuncDecl) bool {
	if fd.Recv != nil || fd.Type.Params == nil || len(fd.Type.Params.List) != 1 {
		return false
	}
	star, ok := fd.Type.Params.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "T"
}

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: scan <repo-root> <dir>...")
		os.Exit(2)
	}
	root := os.Args[1]
	res := result{Pkgs: map[string]*pkgStat{}}
	fset := token.NewFileSet()
	for _, sub := range os.Args[2:] {
		base := filepath.Join(root, sub)
		_ = filepath.Walk(base, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, _ := filepath.Rel(root, filepath.Dir(path))
			rel = filepath.ToSlash(rel)
			ps := res.Pkgs[rel]
			if ps == nil {
				ps = &pkgStat{}
				res.Pkgs[rel] = ps
			}
			ps.Files++
			f, perr := parser.ParseFile(fset, path, nil, 0)
			if perr != nil {
				fmt.Fprintf(os.Stderr, "parse %s: %v\n", path, perr)
				return nil
			}
			for _, decl := range f.Decls {
				fd, ok := decl.(*ast.FuncDecl)
				if !ok {
					continue
				}
				isTest := strings.HasPrefix(fd.Name.Name, "Test") && isTestingT(fd)
				var hasAssert, hasSkip, hasSleep, hasParallel, hasContains, hasDeepEq, hasValueCmp, hasNilCmp bool
				skipSites, sleepSites := 0, 0
				ast.Inspect(fd.Body, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.CallExpr:
						se, ok := x.Fun.(*ast.SelectorExpr)
						if !ok {
							return true
						}
						name := se.Sel.Name
						switch name {
						case "Error", "Errorf", "Fatal", "Fatalf", "Fail", "FailNow":
							hasAssert = true
						case "Skip", "Skipf":
							if id, ok := se.X.(*ast.Ident); ok && id.Name == "t" {
								hasSkip = true
								skipSites++
							}
						case "Parallel":
							if id, ok := se.X.(*ast.Ident); ok && id.Name == "t" {
								hasParallel = true
							}
						case "Sleep":
							if id, ok := se.X.(*ast.Ident); ok && id.Name == "time" {
								hasSleep = true
								sleepSites++
							}
						case "DeepEqual", "Diff":
							hasDeepEq = true
						}
						if id, ok := se.X.(*ast.Ident); ok && id.Name == "strings" &&
							(name == "Contains" || name == "HasPrefix" || name == "HasSuffix") {
							hasContains = true
						}
					case *ast.BinaryExpr:
						switch x.Op {
						case token.EQL, token.NEQ:
							if isNil(x.X) || isNil(x.Y) {
								hasNilCmp = true
							} else {
								hasValueCmp = true
							}
						case token.LSS, token.GTR, token.LEQ, token.GEQ:
							hasValueCmp = true
						}
					}
					return true
				})
				if !isTest {
					ps.SkipSitesOutsideTest += skipSites
					continue
				}
				ps.Tests++
				if hasSkip {
					ps.SkipTests++
				}
				if hasSleep {
					ps.SleepTests++
				}
				if hasParallel {
					ps.ParallelTests++
				}
				ps.SkipSitesInTest += skipSites
				ps.SleepCallSites += sleepSites
				if hasContains {
					ps.ContainsTests++
				}
				if hasValueCmp {
					ps.ValueCmpTests++
				}
				if hasDeepEq {
					ps.DeepEqTests++
				}
				switch {
				case !hasAssert && !hasSkip:
					ps.NoAssert++
				case hasAssert:
					if hasContains {
						if !hasValueCmp && !hasDeepEq {
							ps.SubstringOnly++
							if !hasNilCmp {
								ps.SubstringOnlyStrict++
							}
						} else {
							ps.Other++
						}
					} else if hasNilCmp && !hasValueCmp && !hasDeepEq {
						ps.NilOnly++
					} else {
						ps.Other++
					}
				}
			}
			return nil
		})
	}
	for _, ps := range res.Pkgs {
		res.Totals.Files += ps.Files
		res.Totals.Tests += ps.Tests
		res.Totals.NoAssert += ps.NoAssert
		res.Totals.SubstringOnly += ps.SubstringOnly
		res.Totals.SubstringOnlyStrict += ps.SubstringOnlyStrict
		res.Totals.NilOnly += ps.NilOnly
		res.Totals.Other += ps.Other
		res.Totals.ContainsTests += ps.ContainsTests
		res.Totals.ValueCmpTests += ps.ValueCmpTests
		res.Totals.DeepEqTests += ps.DeepEqTests
		res.Totals.SkipTests += ps.SkipTests
		res.Totals.SleepTests += ps.SleepTests
		res.Totals.ParallelTests += ps.ParallelTests
		res.Totals.SkipSitesInTest += ps.SkipSitesInTest
		res.Totals.SkipSitesOutsideTest += ps.SkipSitesOutsideTest
		res.Totals.SleepCallSites += ps.SleepCallSites
	}
	enc := json.NewEncoder(os.Stdout)
	_ = enc.Encode(res)
}
'''

GOLDEN_FIELDS = (
    "tools", "final_contains", "max_steps", "max_tool_calls", "files",
    "outcome", "tool_results_contain", "final_not_contains", "refused",
    "approvals", "transcript_contains", "request_contains",
    "request_tools_present", "request_tools_absent", "request_not_contains",
    "transcript_not_contains",
)
LOW_COVERAGE = 65.0


def tracked(pattern):
    r = subprocess.run(["git", "ls-files", pattern], cwd=ROOT, capture_output=True, text=True)
    if r.returncode != 0:
        return []
    return [p for p in r.stdout.splitlines() if p]


def untracked(pattern):
    r = subprocess.run(["git", "ls-files", "--others", "--exclude-standard", pattern],
                       cwd=ROOT, capture_output=True, text=True)
    if r.returncode != 0:
        return []
    return [p for p in r.stdout.splitlines() if p]


def ast_scan():
    """Run the embedded Go AST scanner; returns {packages, totals}."""
    tmp = tempfile.mkdtemp(prefix="yy-assert-scan-")
    try:
        with open(os.path.join(tmp, "main.go"), "w", encoding="utf-8", newline="\n") as f:
            f.write(ASSERT_SCAN_GO)
        r = subprocess.run(["go", "run", "main.go", ROOT, *TEST_ROOTS],
                           cwd=tmp, capture_output=True, text=True, timeout=300)
        if r.returncode != 0:
            raise RuntimeError("AST scanner failed: " + (r.stderr or r.stdout))
        return json.loads(r.stdout)
    finally:
        shutil.rmtree(tmp, ignore_errors=True)


def scan_tests(scan):
    rows = {}
    for pkg, s in scan["packages"].items():
        rows[pkg] = dict(s)
    for pkg, row in rows.items():
        row["lines"] = 0
        for path in tracked(pkg + "/*_test.go"):
            full = os.path.join(ROOT, path)
            if os.path.isfile(full):
                with open(full, encoding="utf-8", errors="ignore") as f:
                    row["lines"] += len(f.read().splitlines())
    # untracked test files (e.g. a parallel session's new tests)
    extra = []
    for path in untracked("*_test.go"):
        if not path.endswith("_test.go"):
            continue
        full = os.path.join(ROOT, path)
        if not os.path.isfile(full):
            continue
        with open(full, encoding="utf-8", errors="ignore") as f:
            text = f.read()
        n = len(re.findall(r"(?m)^func Test\w+\(t \*testing\.T\)", text))
        extra.append({"path": path, "tests": n})
    return rows, extra


def scan_golden():
    d = os.path.join(ROOT, "internal", "eval", "testdata", "golden")
    cases, fields, splits, rubrics = 0, Counter(), Counter(), 0
    if not os.path.isdir(d):
        return {"cases": 0, "fields": {}, "splits": {}, "rubrics": 0}
    for fn in sorted(os.listdir(d)):
        if not fn.endswith(".json"):
            continue
        cases += 1
        try:
            with open(os.path.join(d, fn), encoding="utf-8") as f:
                j = json.load(f)
        except (OSError, ValueError):
            continue
        splits[j.get("split", "") or "(train)"] += 1
        if j.get("rubric"):
            rubrics += 1
        for k in j.get("expect", {}):
            fields[k] += 1
    return {"cases": cases, "fields": {k: fields.get(k, 0) for k in GOLDEN_FIELDS if fields.get(k)},
            "splits": dict(splits), "rubrics": rubrics}


def scan_coverage():
    path = os.path.join(ROOT, "scripts", "coverage_baseline.json")
    base = json.load(open(path, encoding="utf-8")) if os.path.isfile(path) else {}
    r = subprocess.run(["go", "list", "./..."], cwd=ROOT, capture_output=True, text=True)
    pkgs = [p for p in r.stdout.split() if p.startswith("yy/")] if r.returncode == 0 else []
    missing = [p for p in pkgs if p not in base]
    low = {p: v for p, v in sorted(base.items()) if isinstance(v, (int, float)) and v < LOW_COVERAGE}
    last = subprocess.run(["git", "log", "-1", "--format=%h %ad", "--date=short", "--",
                           "scripts/coverage_baseline.json"], cwd=ROOT, capture_output=True, text=True)
    return {"baseline_keys": len(base), "go_list_packages": len(pkgs),
            "missing": missing, "below_65": low,
            "baseline_last_commit": last.stdout.strip() if last.returncode == 0 else ""}


def scan_mutation():
    path = os.path.join(ROOT, "scripts", "mutation_probe.py")
    if not os.path.isfile(path):
        return {}
    text = open(path, encoding="utf-8", errors="ignore").read()
    targets = re.search(r"DEFAULT_TARGETS\s*=\s*\[([^\]]*)\]", text)
    threshold = re.search(r"DEFAULT_THRESHOLD\s*=\s*([0-9.]+)", text)
    return {
        "targets": re.findall(r'"([^"]+)"', targets.group(1)) if targets else [],
        "threshold": float(threshold.group(1)) if threshold else None,
    }


def scan_gates():
    sys.path.insert(0, os.path.join(ROOT, "scripts"))
    out = {}
    try:
        import verify_fast  # noqa: WPS433
        out["verify_fast_gate_checks"] = len(verify_fast.GATE_CHECKS)
        out["verify_fast_self_tests"] = len(verify_fast.SELF_TESTS)
    except Exception:  # pragma: no cover - inventory is best effort
        pass
    for wf in ("ci.yml", "nightly.yml", "release.yml"):
        p = os.path.join(ROOT, ".github", "workflows", wf)
        if os.path.isfile(p):
            text = open(p, encoding="utf-8", errors="ignore").read()
            out[wf.replace(".yml", "_jobs")] = len(re.findall(r"(?m)^\s+runs-on:", text))
    return out


def scan_assets():
    fuzz, bench = [], []
    for path in set(tracked("internal/*_test.go") + tracked("internal/**/*_test.go")):
        if not os.path.exists(os.path.join(ROOT, path)):
            continue
        for line in open(os.path.join(ROOT, path), encoding="utf-8", errors="ignore"):
            if line.startswith("func Fuzz"):
                fuzz.append((path, line.split("(")[0][5:]))
            elif line.startswith("func Benchmark"):
                bench.append((path, line.split("(")[0][10:]))
    corpus = len(tracked("*testdata/fuzz*"))
    return {"fuzz": sorted(set(fuzz)), "bench": sorted(set(bench)), "fuzz_corpus_files": corpus}


def build():
    scan = ast_scan()
    rows, extra = scan_tests(scan)
    totals = dict(scan["totals"])
    totals["lines"] = sum(r["lines"] for r in rows.values())
    return {
        "packages": {k: {kk: vv for kk, vv in v.items() if kk != "names"} for k, v in sorted(rows.items())},
        "totals": totals,
        "untracked_test_files": extra,
        "coverage": scan_coverage(),
        "golden": scan_golden(),
        "mutation": scan_mutation(),
        "gates": scan_gates(),
        "assets": scan_assets(),
    }


def report(data):
    t = data["totals"]
    print("== tests ==")
    print("packages %d  files %d  tests %d  lines %d" % (
        len(data["packages"]), t["files"], t["tests"], t["lines"]))
    weak = t["substringOnly"] + t["nilOnly"]
    print("assertion style (AST): substring-only %d (strict, no comparison at all: %d)  nil-only %d  other %d  noassert %d  weak share %.1f%%" % (
        t["substringOnly"], t["substringOnlyStrict"], t["nilOnly"], t["other"], t["noAssert"],
        100.0 * weak / max(t["tests"], 1)))
    print("contains tests %d  value-compare tests %d  DeepEqual/cmp.Diff tests %d  t.Parallel %d" % (
        t["containsTests"], t["valueCmpTests"], t["deepEqTests"], t["parallelTests"]))
    print("t.Skip: %d call sites (%d in %d Test funcs, %d in helpers)  time.Sleep: %d call sites in %d Test funcs" % (
        t["skipSitesInTest"] + t["skipSitesOutsideTest"], t["skipSitesInTest"], t["skipTests"],
        t["skipSitesOutsideTest"], t["sleepCallSites"], t["sleepTests"]))
    if data["untracked_test_files"]:
        print("untracked test files: " + ", ".join(
            "%s (%d tests)" % (u["path"], u["tests"]) for u in data["untracked_test_files"]))
    print("\n== worst packages by weak assertions ==")
    ranked = sorted(data["packages"].items(),
                    key=lambda kv: -(kv[1]["substringOnly"] + kv[1]["nilOnly"] + kv[1]["noAssert"]))
    for pkg, r in ranked[:10]:
        w = r["substringOnly"] + r["nilOnly"] + r["noAssert"]
        print("  %-34s tests %4d  weak %3d (sub %3d nil %3d)  noassert %2d  skip %2d  sleep %3d" % (
            pkg, r["tests"], w, r["substringOnly"], r["nilOnly"], r["noAssert"], r["skipTests"], r["sleepTests"]))
    c = data["coverage"]
    print("\n== coverage ratchet ==")
    print("baseline keys %d / go list %d; missing: %s" % (
        c["baseline_keys"], c["go_list_packages"], ", ".join(c["missing"]) or "none"))
    print("baseline last updated: %s" % c.get("baseline_last_commit", "?"))
    print("below %.0f%%: %s" % (LOW_COVERAGE, ", ".join(
        "%s %.1f" % (k.replace("yy/", ""), v) for k, v in c["below_65"].items())))
    g = data["golden"]
    print("\n== golden eval ==")
    print("cases %d  splits %s  rubrics %d" % (g["cases"], g["splits"], g["rubrics"]))
    print("oracle fields: " + ", ".join("%s=%d" % (k, v) for k, v in g["fields"].items()))
    a = data["assets"]
    print("\n== assets ==")
    print("fuzz targets %d: %s" % (len(a["fuzz"]), ", ".join(n for _, n in a["fuzz"])))
    print("benchmarks %d  fuzz corpus files %d" % (len(a["bench"]), a["fuzz_corpus_files"]))
    m = data["mutation"]
    print("\n== mutation probe ==")
    print("targets %s threshold %s%%" % (", ".join(m.get("targets", [])), m.get("threshold")))
    print("\n== gates ==")
    total = data["gates"].get("verify_fast_gate_checks")
    selfs = data["gates"].get("verify_fast_self_tests")
    print("verify_fast: %s checks total (%s gate + %s self-tests)" % (total, (total or 0) - (selfs or 0), selfs))
    print("CI jobs %s  nightly jobs %s  release jobs %s" % (
        data["gates"].get("ci_jobs"), data["gates"].get("nightly_jobs"), data["gates"].get("release_jobs")))


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--json", action="store_true", help="print the inventory as JSON")
    args = ap.parse_args(argv)
    data = build()
    if args.json:
        json.dump(data, sys.stdout, ensure_ascii=False, indent=2, sort_keys=True)
        print()
    else:
        report(data)
    return 0


if __name__ == "__main__":
    sys.exit(main())
