// The three-split evaluation protocol: train cases may be tuned against,
// held-out cases measure generalization, regression cases must never break.
package eval

import (
	"fmt"
	"sort"
	"strings"
)

// Split names of the three-split evaluation protocol.
const (
	SplitTrain      = "train"
	SplitHeldOut    = "held-out"
	SplitRegression = "regression"
)

// SplitOrder is the order splits are reported in.
var SplitOrder = []string{SplitTrain, SplitHeldOut, SplitRegression}

// NormalizeSplit returns the canonical split name: empty means train.
// Unknown names are an error so a typo cannot quietly hide a held-out case.
func NormalizeSplit(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", SplitTrain:
		return SplitTrain, nil
	case "held-out", "held_out", "heldout":
		return SplitHeldOut, nil
	case SplitRegression, "regress":
		return SplitRegression, nil
	}
	return "", fmt.Errorf("unknown split %q; use train, held-out or regression", s)
}

// SplitSummary is one split's share of a report.
type SplitSummary struct {
	Split     string  `json:"split"`
	Cases     int     `json:"cases"`
	Passed    int     `json:"passed"`
	Failed    int     `json:"failed"`
	Regressed int     `json:"regressed"`
	PassRate  float64 `json:"pass_rate"`
	Tokens    int     `json:"tokens,omitempty"`
	CostUSD   float64 `json:"cost_usd,omitempty"`
}

// SplitGate is the pass rate a split must reach under the three-split
// protocol: every regression case must pass, train may miss one in ten and
// held-out one in five.
func SplitGate(split string) float64 {
	switch split {
	case SplitRegression:
		return 1.0
	case SplitHeldOut:
		return 0.8
	default:
		return 0.9
	}
}

// Gate applies the three-split protocol to a report: every split that has
// cases must reach SplitGate. A report without cases passes.
func Gate(rep Report) error {
	for _, s := range rep.Splits {
		if s.Cases == 0 {
			continue
		}
		if need := SplitGate(s.Split); s.PassRate+1e-9 < need {
			return fmt.Errorf("%s split pass rate %.2f (%d/%d) is below %.2f", s.Split, s.PassRate, s.Passed, s.Cases, need)
		}
	}
	return nil
}

// sortedSplits returns the split summaries in protocol order, with any
// unknown split names after them sorted alphabetically.
func sortedSplits(m map[string]*SplitSummary) []SplitSummary {
	if len(m) == 0 {
		return nil
	}
	order := map[string]int{}
	for i, name := range SplitOrder {
		order[name] = i
	}
	out := make([]SplitSummary, 0, len(m))
	for _, ss := range m {
		if ss.Cases > 0 {
			ss.PassRate = float64(ss.Passed) / float64(ss.Cases)
		}
		out = append(out, *ss)
	}
	sort.Slice(out, func(i, j int) bool {
		oi, iok := order[out[i].Split]
		oj, jok := order[out[j].Split]
		if iok != jok {
			return iok
		}
		if iok && oi != oj {
			return oi < oj
		}
		return out[i].Split < out[j].Split
	})
	return out
}
