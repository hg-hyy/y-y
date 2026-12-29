// Text filters for the phone page, kept in their own script so Go tests can
// run them in node and they match the desktop's display rules:
//
//   - parseSessionText: yy_read_session writes "role: text" per message and
//     keeps the message's newlines, so a message runs until the next role
//     line (internal/remoteclient.ParseMessages does the same).
//   - cleanUserText / cleanAssistantText / stripExpandedFiles: drop the
//     <context> block, harness notes, expanded @mention file blocks with yy's
//     [yy] note, compaction archive pointers and follow-up suggestions, as
//     transcript.UserText and shown.AssistantText do on the desktop and phone.
"use strict";

function parseSessionText(text) {
  var out = [];
  (text || "").split("\n").forEach(function (line) {
    var i = line.indexOf(": ");
    if (i >= 0) {
      var role = line.slice(0, i);
      if (role === "user" || role === "assistant" || role === "system" || role === "tool") {
        out.push({ role: role, text: line.slice(i + 2) });
        return;
      }
    }
    if (out.length) out[out.length - 1].text += "\n" + line;
  });
  return out;
}

function trimRightSpace(s) { return (s || "").replace(/[ \t\r\n]+$/, ""); }
function trimSpace(s) { return (s || "").replace(/^[ \t\r\n]+|[ \t\r\n]+$/g, ""); }

function trailingNote(s) {
  var mark = "\n\n[yy] ";
  var i = s.lastIndexOf(mark);
  if (i < 0 || s.slice(i + mark.length).indexOf("\n\n") >= 0) return -1;
  return i;
}
function cutLineAt(s, pos) {
  if (pos >= s.length) return null;
  var i = s.indexOf("\n", pos);
  if (i >= 0) return { line: s.slice(pos, i), next: i + 1 };
  return { line: s.slice(pos), next: s.length };
}
function isFileBlockHeader(line) {
  if (line.slice(0, 6) !== "File `" || line.slice(-2) !== "`:") return false;
  var n = 0;
  for (var i = 0; i < line.length; i++) if (line.charAt(i) === "`") n++;
  return n === 2 && line.length > "File ``:".length;
}
function isFileBlockFence(line) {
  if (line.slice(0, 3) !== "```") return false;
  return !/[` \t\r\n]/.test(line.slice(3));
}
function fileBlocksToEnd(s, pos) {
  var h = cutLineAt(s, pos);
  if (!h || !isFileBlockHeader(h.line)) return false;
  var f = cutLineAt(s, h.next);
  if (!f || !isFileBlockFence(f.line)) return false;
  for (var i = f.next; i < s.length; i++) {
    if (s.charAt(i) !== "\n" || s.slice(i, i + 4) !== "\n```") continue;
    var end = i + 4;
    if (end === s.length) return true;
    if (s.slice(end, end + 2) === "\n\n" && fileBlocksToEnd(s, end + 2)) return true;
  }
  return false;
}

function stripExpandedFiles(text) {
  var s = trimRightSpace(text);
  var body = s;
  var note = trailingNote(s);
  if (note >= 0) {
    var b = trimRightSpace(s.slice(0, note));
    if (b.slice(-3) === "```") body = b;
  }
  if (body.slice(-3) !== "```") return text;
  var start = -1;
  for (var i = 0; i < body.length; i++) {
    if (i > 0 && body.charAt(i - 1) !== "\n") continue;
    if (body.slice(i, i + 6) !== "File `") continue;
    if (fileBlocksToEnd(body, i)) { start = i; break; }
  }
  if (start < 0) return body !== s ? body : text;
  return trimRightSpace(body.slice(0, start));
}

function cleanUserText(t) {
  t = trimSpace(t);
  if (!t || t.indexOf("[harness] ") === 0) return "";
  if (t.indexOf("<context>") === 0) {
    var end = t.indexOf("</context>");
    if (end < 0) return "";
    t = trimSpace(t.slice(end + "</context>".length));
  }
  return trimSpace(stripExpandedFiles(t));
}

function cleanAssistantText(t) {
  t = trimSpace(t);
  if (!t || t.indexOf("[Summary]") === 0) return "";
  for (;;) {
    var i = t.indexOf("<compaction_archives>");
    if (i < 0) break;
    var j = t.indexOf("</compaction_archives>", i);
    if (j < 0) { t = trimRightSpace(t.slice(0, i)); break; }
    t = t.slice(0, i) + t.slice(j + "</compaction_archives>".length);
  }
  var k = t.lastIndexOf("<!-- yy:follow-ups -->");
  if (k >= 0) t = trimRightSpace(t.slice(0, k));
  return trimSpace(t);
}
