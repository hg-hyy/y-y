package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// The demo answers a conversation when no API key is set: the window shows
// what a run looks like, with canned replies streamed the way a model streams
// them.

type demoStep struct {
	lead, strong, tail string
	run                time.Duration
}

type demoReply struct {
	steps []demoStep
	text  string
}

var demoReplies = []demoReply{
	{
		steps: []demoStep{
			{"Read ", "3 dashboards", " and 12 release notes", 1400 * time.Millisecond},
			{"Compared ", "8,412 sessions", " across two weeks", 1700 * time.Millisecond},
			{"Writing ", "a short summary", "", 0},
		},
		text: "## What changed last week\n\n" +
			"Signups fell **18%** week over week, from 10,264 sessions to 8,412. The drop is almost\n" +
			"entirely one channel and one screen.\n\n" +
			"| Step | Last week | This week | Change |\n" +
			"|---|---|---|---|\n" +
			"| Landing → Signup | 12.4% | 9.1% | −3.3 pts |\n" +
			"| Signup → Verify | 71.0% | 70.2% | −0.8 pts |\n" +
			"| Verify → First session | 58.5% | 57.9% | −0.6 pts |\n\n" +
			"Two things in the release notes look responsible: **v4.12 moved the social sign-in buttons\n" +
			"below the fold** on screens shorter than 720px, and **the magic-link email moved to a new\n" +
			"subdomain**, where 6.2% of it was filtered as spam.\n\n" +
			"> What I would do next: flag the fold change for the short-breakpoint ring, and warm the\n" +
			"> sending domain before turning it back on.\n",
	},
	{
		steps: []demoStep{
			{"Read ", "the repository", "", 1200 * time.Millisecond},
			{"Searched ", "18 files", " for the cache", 1300 * time.Millisecond},
			{"Writing ", "an answer", "", 0},
		},
		text: "A minimal **LRU cache** in Go, safe for concurrent use:\n\n" +
			"```go\n" +
			"type LRU struct {\n" +
			"\tmu    sync.Mutex\n" +
			"\tcap   int\n" +
			"\titems map[string]*list.Element\n" +
			"\torder *list.List\n" +
			"}\n\n" +
			"func (c *LRU) Get(key string) (any, bool) {\n" +
			"\tc.mu.Lock()\n" +
			"\tdefer c.mu.Unlock()\n" +
			"\tif e, ok := c.items[key]; ok {\n" +
			"\t\tc.order.MoveToFront(e)\n" +
			"\t\treturn e.Value.(*entry).value, true\n" +
			"\t}\n" +
			"\treturn nil, false\n" +
			"}\n" +
			"```\n\n" +
			"Three things to note:\n\n" +
			"- `container/list` keeps the order of use in O(1).\n" +
			"- The mutex makes `Get` a writer too, since it moves the entry.\n" +
			"- For read-heavy traffic, shard by key hash before adding more locks.\n",
	},
	{
		steps: []demoStep{
			{"Read ", "two designs", "", 1100 * time.Millisecond},
			{"Compared ", "11 attributes", " side by side", 1500 * time.Millisecond},
			{"Writing ", "a recommendation", "", 0},
		},
		text: "## The two options, side by side\n\n" +
			"| Attribute | Cache-aside | Write-through |\n" +
			"|---|:-:|:-:|\n" +
			"| Read latency | ~0.2 ms | ~0.2 ms |\n" +
			"| Staleness | medium | low |\n" +
			"| Writes | cheap | one extra hop |\n" +
			"| Failure mode | stale reads | write amplification |\n\n" +
			"Start with **cache-aside**: it is two lines at the call site and it fails softly. Move to\n" +
			"write-through only where a stale read costs money — pricing, quotas, entitlements.\n\n" +
			"---\n\n" +
			"*This reply is canned: yy is in demo mode. Open the settings (⋯) and paste an API key to\n" +
			"talk to a real model.*\n",
	},
}

// demo streams the next canned reply into the turn.
func (a *app) demo(ctx context.Context, t *turn) {
	d := demoReplies[a.demoN%len(demoReplies)]
	a.demoN++
	last := ""
	for i, st := range d.steps {
		if !sleepCtx(ctx, 240*time.Millisecond) {
			return
		}
		id := fmt.Sprintf("demo-%d", i)
		lead, strong, tail := st.lead, st.strong, st.tail
		a.post(func() { a.addStep(t, id, lead, strong, tail) })
		if i == len(d.steps)-1 {
			last = id
			break
		}
		if !sleepCtx(ctx, st.run) {
			return
		}
		stepID := id
		a.post(func() { a.endStep(t, stepID) })
	}
	var b strings.Builder
	for _, chunk := range chunks(d.text, 4) {
		if !sleepCtx(ctx, 18*time.Millisecond) {
			return
		}
		b.WriteString(chunk)
		text := b.String()
		a.post(func() {
			t.text.Set(text)
			a.pinToEnd()
		})
	}
	if last != "" {
		stepID := last
		a.post(func() { a.endStep(t, stepID) })
	}
}

// chunks splits s into pieces of n runes, as a model sends its tokens.
func chunks(s string, n int) []string {
	r := []rune(s)
	var out []string
	for i := 0; i < len(r); i += n {
		out = append(out, string(r[i:min(i+n, len(r))]))
	}
	return out
}

// sleepCtx waits d, or less when the run is cancelled.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
