// The `yy eval` command: run the golden behaviour cases read-only through the
// same scripted runner TestGoldenEval uses, print the report as JSON on
// stdout and exit 0 when every case passed. It never writes the baseline or
// the person's profile: every case runs in its own temporary profile and
// workspace, and the baseline is only read.
package app

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	evalpkg "yy/internal/eval"
	"yy/internal/prompt"
	"yy/internal/toolsurface"
)

// evalModelName is the fingerprint's model name for the scripted runner; the
// committed baseline records its runs under this name.
const evalModelName = "scripted"

// RunEvalCLI runs the golden cases read-only and returns the process exit
// code: 0 when every case passed and none regressed, 1 when a case failed,
// regressed, or the baseline does not know the run's fingerprint, and 2 for a
// usage, load or encode error.
func RunEvalCLI(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("yy eval", flag.ContinueOnError)
	fs.SetOutput(stderr)
	casesDir := fs.String("cases", filepath.Join("internal", "eval", "testdata", "golden"), "golden case folder")
	baselinePath := fs.String("baseline", "", "baseline.json to compare verdicts against (default: beside the cases folder)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: yy eval [-cases dir] [-baseline baseline.json]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "yy eval: unexpected arguments: %v\n", fs.Args())
		return 2
	}
	cases, err := evalpkg.LoadCases(*casesDir)
	if err != nil {
		fmt.Fprintf(stderr, "yy eval: %v\n", err)
		return 2
	}
	if len(cases) == 0 {
		fmt.Fprintf(stderr, "yy eval: no golden cases in %s\n", *casesDir)
		return 2
	}
	promptVersion := evalpkg.PromptVersion(prompt.DefaultInstructions(toolsurface.Full(), ""))
	fp := evalpkg.Fingerprint(cases, evalModelName, promptVersion)
	basePath := *baselinePath
	if basePath == "" {
		basePath = filepath.Join(filepath.Dir(filepath.Clean(*casesDir)), "baseline.json")
	}
	var base *evalpkg.BaselineRun
	if _, statErr := os.Stat(basePath); statErr == nil {
		file, err := evalpkg.LoadBaseline(basePath)
		if err != nil {
			fmt.Fprintf(stderr, "yy eval: %v\n", err)
			return 2
		}
		base = file.Lookup(fp)
		if base == nil {
			fmt.Fprintf(stderr, "yy eval: baseline %s has no run for fingerprint %s; record it with YY_EVAL_UPDATE=1 go test ./internal/app -run TestGoldenEval -count=1\n", basePath, fp)
			return 1
		}
	} else if !os.IsNotExist(statErr) {
		fmt.Fprintf(stderr, "yy eval: baseline %s: %v\n", basePath, statErr)
		return 2
	} else {
		fmt.Fprintf(stderr, "yy eval: no baseline at %s; reporting pass/fail only\n", basePath)
	}
	rep := evalpkg.Run(context.Background(), cases, evalRunner{}, evalpkg.Options{
		Model:         evalModelName,
		PromptVersion: promptVersion,
		Baseline:      base,
	})
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		fmt.Fprintf(stderr, "yy eval: %v\n", err)
		return 2
	}
	fmt.Fprintf(stderr, "yy eval: %d cases, %d passed, %d failed, %d regressed (fingerprint %s)\n",
		len(cases), rep.Passed, rep.Failed, rep.Regressed, rep.Fingerprint)
	if rep.Failed > 0 || rep.Regressed > 0 || rep.Passed != len(cases) {
		return 1
	}
	return 0
}
