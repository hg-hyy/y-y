package main

// These are fixed Markdown answers used only by tests that render a filled
// thread.

const sampleReport = "## What changed last week\n\n" +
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
	"> sending domain before turning it back on.\n"

const sampleCode = "A minimal **LRU cache** in Go, safe for concurrent use:\n\n" +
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
	"- For read-heavy traffic, shard by key hash before adding more locks.\n"
