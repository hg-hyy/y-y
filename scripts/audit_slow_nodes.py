#!/usr/bin/env python3
"""audit_slow_nodes: offline, read-only audit of slow tools and model calls.

Usage:
  python scripts/audit_slow_nodes.py                      # default paths
  python scripts/audit_slow_nodes.py --audit PATH --sessions DIR
  python scripts/audit_slow_nodes.py --top 20             # top N rows
  python scripts/audit_slow_nodes.py --out slow.md        # write markdown

It reads two local records and never writes to the product or the data:

  ~/.yy/audit.jsonl            every tool invocation, approval, file edit and
                               refusal; entries carry no duration, so this
                               file gives invocation counts, failure/refusal
                               rates and the approximate wait from a tool's
                               "invoked" line to its next outcome line.
  ~/.yy/sessions/*/journal.jsonl
                               the per-chat journal; tool and model lines
                               written since the trace work carry duration_ms
                               (and turn_stats carries model_ms/tool_ms), so
                               this file gives the real p50/p95/max call
                               times per tool and per model host, plus the
                               slowest individual calls and turns.

Older data has no duration_ms: those calls are counted as untimed and only
the audit counts and wait estimates describe them. The markdown summary says
which data was present, so a report never passes an estimate off as a
measurement. Output goes to stdout; --out also writes it to a file.
"""

import argparse
import json
import math
import os
import sys
from collections import Counter, defaultdict
from datetime import datetime

DEFAULT_AUDIT = os.path.join("~", ".yy", "audit.jsonl")
DEFAULT_SESSIONS = os.path.join("~", ".yy", "sessions")

# Outcomes that close a pending "tool invoked" line in the audit trail. The
# wait between the two is an upper bound on the approval/tool round trip,
# not the tool's own run time.
OUTCOME_ACTIONS = {"allowed", "denied", "refused", "write", "edit", "failed", "ok", "undo"}

# A pending invocation is only paired with an outcome line that follows it
# closely in time and in the log; anything further apart belongs to something
# else (or the outcome never came).
MAX_WAIT_SECONDS = 120.0
MAX_WAIT_ENTRIES = 5


def load_jsonl(path):
    """Read a jsonl file into a list of dicts, skipping blank/broken lines."""
    out = []
    try:
        with open(path, encoding="utf-8") as f:
            for line in f:
                line = line.strip()
                if not line:
                    continue
                try:
                    rec = json.loads(line)
                except ValueError:
                    continue
                if isinstance(rec, dict):
                    out.append(rec)
    except OSError:
        return []
    return out


def parse_time(text):
    """Parse an RFC3339 timestamp with up to nanosecond precision, or None."""
    if not text:
        return None
    s = text.strip()
    if s.endswith("Z"):
        s = s[:-1] + "+00:00"
    # Python accepts at most microseconds; trim extra fractional digits.
    if "." in s:
        head, rest = s.split(".", 1)
        frac = ""
        i = 0
        while i < len(rest) and rest[i].isdigit():
            frac += rest[i]
            i += 1
        s = head + "." + frac[:6] + rest[i:]
    try:
        return datetime.fromisoformat(s)
    except ValueError:
        return None


def percentile(values, p):
    """Nearest-rank percentile (p in 0..100) of a non-empty list, or 0."""
    if not values:
        return 0
    ordered = sorted(values)
    rank = max(1, math.ceil(p / 100.0 * len(ordered)))
    return ordered[min(len(ordered) - 1, rank - 1)]


def session_journals(root):
    """Every journal.jsonl under the sessions folder, in sorted order."""
    if not root or not os.path.isdir(root):
        return []
    found = []
    for dirpath, _dirnames, filenames in os.walk(root):
        if "journal.jsonl" in filenames:
            found.append(os.path.join(dirpath, "journal.jsonl"))
    return sorted(found)


def summarize_journals(paths):
    """Aggregate tool, model and turn timings from session journals.

    Returns a dict with:
      tool: {name: {calls, timed, failed, durations, p50, p95, max, total}}
      model: {host: {calls, durations, p50, p95, max, total}}
      turns: {count, outcomes, model_ms, tool_ms, elapsed, slowest}
      slow_calls: [{tool, duration_ms, session, turn, call_id, text}]
    """
    tools = defaultdict(lambda: {"calls": 0, "timed": 0, "failed": 0, "durations": []})
    models = defaultdict(lambda: {"calls": 0, "durations": []})
    outcomes = Counter()
    turn_count = 0
    model_ms = 0
    tool_ms = 0
    elapsed = []
    slow_turns = []
    slow_calls = []

    for path in paths:
        session = os.path.basename(os.path.dirname(path))
        for ev in load_jsonl(path):
            typ = ev.get("type")
            if typ == "tool":
                name = ev.get("tool") or "(unknown)"
                t = tools[name]
                t["calls"] += 1
                if ev.get("failed"):
                    t["failed"] += 1
                dur = ev.get("duration_ms")
                if isinstance(dur, (int, float)) and dur >= 0:
                    t["timed"] += 1
                    t["durations"].append(int(dur))
                    slow_calls.append({
                        "tool": name,
                        "duration_ms": int(dur),
                        "session": session,
                        "turn": ev.get("turn", 0),
                        "call_id": ev.get("call_id", ""),
                        "text": (ev.get("text") or "")[:80],
                    })
            elif typ == "model":
                host = ev.get("text") or "(unknown)"
                m = models[host]
                m["calls"] += 1
                dur = ev.get("duration_ms")
                if isinstance(dur, (int, float)) and dur >= 0:
                    m["durations"].append(int(dur))
            elif typ == "turn_stats":
                try:
                    st = json.loads(ev.get("text") or "{}")
                except ValueError:
                    continue
                if not isinstance(st, dict):
                    continue
                turn_count += 1
                outcomes[st.get("outcome") or "unknown"] += 1
                mm = st.get("model_ms")
                tm = st.get("tool_ms")
                if isinstance(mm, (int, float)):
                    model_ms += int(mm)
                if isinstance(tm, (int, float)):
                    tool_ms += int(tm)
                em = st.get("elapsed_ms")
                if isinstance(em, (int, float)):
                    elapsed.append(int(em))
                    slow_turns.append({
                        "duration_ms": int(em),
                        "session": session,
                        "turn": ev.get("turn", 0),
                        "outcome": st.get("outcome") or "",
                        "tools": st.get("tools", 0),
                        "model": st.get("model") or "",
                    })

    for t in tools.values():
        ds = t.pop("durations")
        t["p50"] = percentile(ds, 50)
        t["p95"] = percentile(ds, 95)
        t["max"] = max(ds) if ds else 0
        t["total"] = sum(ds)
    for m in models.values():
        ds = m.pop("durations")
        m["p50"] = percentile(ds, 50)
        m["p95"] = percentile(ds, 95)
        m["max"] = max(ds) if ds else 0
        m["total"] = sum(ds)

    slow_calls.sort(key=lambda c: (-c["duration_ms"], c["tool"], c["session"]))
    slow_turns.sort(key=lambda c: (-c["duration_ms"], c["session"], c["turn"]))
    return {
        "tool": dict(tools),
        "model": dict(models),
        "turns": {
            "count": turn_count,
            "outcomes": dict(outcomes),
            "model_ms": model_ms,
            "tool_ms": tool_ms,
            "elapsed_p50": percentile(elapsed, 50),
            "elapsed_p95": percentile(elapsed, 95),
            "slowest": slow_turns,
        },
        "slow_calls": slow_calls,
    }


def summarize_audit(entries):
    """Aggregate invocation, refusal and approval-wait stats from audit.jsonl.

    Returns a dict with:
      entries, sessions, by_type
      tools: {name: {invoked, refused, denied, failed, waits}}
      labels: [{tool, label, invoked}] most frequent first
      waits: per-tool wait lists in seconds
    """
    by_type = Counter()
    sessions = set()
    tools = defaultdict(lambda: {"invoked": 0, "refused": 0, "denied": 0, "failed": 0, "waits": []})
    labels = Counter()
    pending = {}  # tool -> (time, seq, index)

    for idx, e in enumerate(entries):
        typ = e.get("type") or ""
        action = e.get("action") or ""
        tool = e.get("tool") or ""
        by_type[typ] += 1
        if e.get("session"):
            sessions.add(e["session"])
        if not tool:
            continue
        t = tools[tool]
        if action == "invoked":
            t["invoked"] += 1
            detail = (e.get("detail") or "").strip()
            if detail:
                labels[(tool, detail)] += 1
            at = parse_time(e.get("time"))
            if at is not None:
                pending[tool] = (at, e.get("seq"), idx)
            continue
        if action == "refused":
            t["refused"] += 1
        elif action == "denied":
            t["denied"] += 1
        elif action == "failed":
            t["failed"] += 1
        if action in OUTCOME_ACTIONS and tool in pending:
            start, seq, at_idx = pending.pop(tool)
            if idx - at_idx > MAX_WAIT_ENTRIES:
                continue
            if seq is not None and e.get("seq") is not None and e["seq"] <= seq:
                continue
            at = parse_time(e.get("time"))
            if at is None:
                continue
            delta = (at - start).total_seconds()
            if 0 <= delta <= MAX_WAIT_SECONDS:
                t["waits"].append(delta)

    for t in tools.values():
        ws = t.pop("waits")
        t["wait_p50"] = percentile(ws, 50)
        t["wait_p95"] = percentile(ws, 95)
        t["wait_n"] = len(ws)
    rows = [{"tool": tool, "label": label, "invoked": n} for (tool, label), n in labels.items()]
    rows.sort(key=lambda r: (-r["invoked"], r["tool"], r["label"]))
    return {
        "entries": len(entries),
        "sessions": len(sessions),
        "by_type": dict(by_type),
        "tools": dict(tools),
        "labels": rows,
    }


def fmt_ms(ms):
    if ms >= 1000:
        return "%.1fs" % (ms / 1000.0)
    return "%dms" % int(ms)


def pct(part, total):
    if not total:
        return "0%"
    return "%.1f%%" % (100.0 * part / total)


def render_markdown(journal, audit, top=10):
    """Render the audit summary as markdown."""
    lines = ["# Slow node audit", ""]
    jt = journal["tool"]
    timed_calls = sum(t["timed"] for t in jt.values())
    all_calls = sum(t["calls"] for t in jt.values())
    lines.append(
        "- Journals: %d tool calls (%d timed, %d untimed); %d model calls; %d turns."
        % (all_calls, timed_calls, all_calls - timed_calls,
           sum(m["calls"] for m in journal["model"].values()),
           journal["turns"]["count"])
    )
    lines.append(
        "- Audit: %d entries across %d sessions (%s)."
        % (audit["entries"], audit["sessions"],
           ", ".join("%s %d" % (k, v) for k, v in sorted(audit["by_type"].items())) or "none")
    )
    lines.append("")

    lines.append("## Tools by call time (journals)")
    lines.append("")
    if jt:
        lines.append("| Tool | Calls | Timed | p50 | p95 | Max | Total | Failed | Fail rate |")
        lines.append("| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |")
        ordered = sorted(jt.items(), key=lambda kv: (-kv[1]["total"], kv[0]))
        for name, t in ordered:
            lines.append("| %s | %d | %d | %s | %s | %s | %s | %d | %s |" % (
                name, t["calls"], t["timed"], fmt_ms(t["p50"]), fmt_ms(t["p95"]),
                fmt_ms(t["max"]), fmt_ms(t["total"]), t["failed"], pct(t["failed"], t["calls"])))
    else:
        lines.append("No tool events in the journals.")
    lines.append("")

    lines.append("## Model calls by host (journals)")
    lines.append("")
    if journal["model"]:
        lines.append("| Host | Calls | p50 | p95 | Max | Total |")
        lines.append("| --- | ---: | ---: | ---: | ---: | ---: |")
        for host, m in sorted(journal["model"].items(), key=lambda kv: (-kv[1]["total"], kv[0])):
            lines.append("| %s | %d | %s | %s | %s | %s |" % (
                host, m["calls"], fmt_ms(m["p50"]), fmt_ms(m["p95"]),
                fmt_ms(m["max"]), fmt_ms(m["total"])))
    else:
        lines.append("No model events in the journals.")
    lines.append("")

    lines.append("## Slowest tool calls (journals)")
    lines.append("")
    slow = journal["slow_calls"][:top]
    if slow:
        lines.append("| Duration | Tool | Session | Turn | Call | Result |")
        lines.append("| ---: | --- | --- | ---: | --- | --- |")
        for c in slow:
            text = c["text"].replace("|", "\\|").replace("\n", " ")
            lines.append("| %s | %s | %s | %d | %s | %s |" % (
                fmt_ms(c["duration_ms"]), c["tool"], c["session"], c["turn"],
                c["call_id"], text))
    else:
        lines.append("No timed tool calls recorded yet (older journals lack duration_ms).")
    lines.append("")

    lines.append("## Turns (journals)")
    lines.append("")
    turns = journal["turns"]
    if turns["count"]:
        outcomes = ", ".join("%s %d" % (k, v) for k, v in sorted(turns["outcomes"].items()))
        lines.append("- Outcomes: %s." % outcomes)
        lines.append("- Elapsed p50 %s, p95 %s; model time %s, tool time %s." % (
            fmt_ms(turns["elapsed_p50"]), fmt_ms(turns["elapsed_p95"]),
            fmt_ms(turns["model_ms"]), fmt_ms(turns["tool_ms"])))
        lines.append("")
        lines.append("| Duration | Session | Turn | Outcome | Tools | Model |")
        lines.append("| ---: | --- | ---: | --- | ---: | --- |")
        for c in turns["slowest"][:top]:
            lines.append("| %s | %s | %d | %s | %s | %s |" % (
                fmt_ms(c["duration_ms"]), c["session"], c["turn"], c["outcome"],
                c["tools"], c["model"]))
    else:
        lines.append("No turn_stats events in the journals.")
    lines.append("")

    lines.append("## Tool invocations (audit)")
    lines.append("")
    at = audit["tools"]
    if at:
        lines.append("| Tool | Invoked | Refused | Denied | Failed | Wait p50 | Wait p95 |")
        lines.append("| --- | ---: | ---: | ---: | ---: | ---: | ---: |")
        for name, t in sorted(at.items(), key=lambda kv: (-kv[1]["invoked"], kv[0])):
            lines.append("| %s | %d | %d | %d | %d | %.2fs | %.2fs |" % (
                name, t["invoked"], t["refused"], t["denied"], t["failed"],
                t["wait_p50"], t["wait_p95"]))
        lines.append("")
        lines.append("Wait is the audit-time gap from a tool's invoked line to an outcome "
                     "line (approval/file/refusal) within the next few entries, not the "
                     "tool's run time.")
    else:
        lines.append("No tool invocations in the audit trail.")
    lines.append("")

    lines.append("## Most frequent invocations (audit)")
    lines.append("")
    if audit["labels"]:
        lines.append("| Tool | Invocation | Count |")
        lines.append("| --- | --- | ---: |")
        for r in audit["labels"][:top]:
            label = r["label"].replace("|", "\\|").replace("\n", " ")
            lines.append("| %s | %s | %d |" % (r["tool"], label[:120], r["invoked"]))
    else:
        lines.append("No labelled invocations in the audit trail.")
    lines.append("")
    return "\n".join(lines)


def run(audit_path, sessions_root, top=10):
    """Load both sources and return the markdown report."""
    audit_entries = load_jsonl(os.path.expanduser(audit_path))
    journals = session_journals(os.path.expanduser(sessions_root))
    journal = summarize_journals(journals)
    audit = summarize_audit(audit_entries)
    return render_markdown(journal, audit, top=top)


def main(argv=None):
    ap = argparse.ArgumentParser(description="Read-only audit of slow tools and model calls.")
    ap.add_argument("--audit", default=DEFAULT_AUDIT, help="audit.jsonl path")
    ap.add_argument("--sessions", default=DEFAULT_SESSIONS, help="sessions folder")
    ap.add_argument("--top", type=int, default=10, help="rows per top-N table")
    ap.add_argument("--out", default="", help="also write the markdown here")
    args = ap.parse_args(argv)
    if args.top < 1:
        print("audit_slow_nodes: --top must be at least 1", file=sys.stderr)
        return 2
    report = run(args.audit, args.sessions, top=args.top)
    sys.stdout.write(report)
    if args.out:
        with open(args.out, "w", encoding="utf-8") as f:
            f.write(report)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
