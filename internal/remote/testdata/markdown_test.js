// Assertions for web/markdown.js, run in node by TestWebMarkdownRenderer
// (prepended with markdown.js, so renderMarkdown is already defined).
const assert = require("assert");

function makeNode(tag, text) {
  return {
    tag: tag, children: [], className: "", attrs: {},
    textContent: text == null ? null : text,
    appendChild: function (c) { this.children.push(c); return c; },
    setAttribute: function (k, v) { this.attrs[k] = String(v); }
  };
}
function makeDoc() {
  return {
    createElement: function (tag) { return makeNode(tag, null); },
    createTextNode: function (t) { return makeNode("#text", String(t)); }
  };
}
function textOf(n) {
  if (n.tag === "#text") return n.textContent;
  if (n.textContent != null) return n.textContent;
  return n.children.map(textOf).join("");
}
function all(n, tag, out) {
  out = out || [];
  if (n.tag === tag) out.push(n);
  (n.children || []).forEach(function (c) { all(c, tag, out); });
  return out;
}
function hasTag(n, tag) { return all(n, tag).length > 0; }

const doc = makeDoc();
const root = doc.createElement("div");
renderMarkdown(doc, root, [
  "# Title",
  "",
  "Hello **bold** and *em* and `code` and ~~gone~~.",
  "",
  "- one",
  "- two",
  "  - nested",
  "",
  "1. first",
  "2. second",
  "",
  "> quoted line",
  "",
  "---",
  "",
  "```go",
  'fmt.Println("hi")',
  "```",
  "",
  "| a | b |",
  "| :-- | --: |",
  "| 1 | 2 |",
  "",
  "- [ ] todo",
  "- [x] done"
].join("\n"));

const h1 = all(root, "h1");
assert.strictEqual(h1.length, 1);
assert.strictEqual(textOf(h1[0]), "Title");
assert.strictEqual(textOf(all(root, "strong")[0]), "bold");
assert.strictEqual(textOf(all(root, "em")[0]), "em");
assert.strictEqual(textOf(all(root, "del")[0]), "gone");
assert.strictEqual(all(root, "code")[0].textContent, "code");
const lists = all(root, "ul");
assert.ok(lists.length >= 2);
assert.strictEqual(lists[0].children.length, 2);
assert.ok(hasTag(lists[0].children[1], "ul"), "nested list under the second item");
const ol = all(root, "ol");
assert.strictEqual(ol.length, 1);
assert.strictEqual(ol[0].children.length, 2);
assert.strictEqual(textOf(all(root, "blockquote")[0]).trim(), "quoted line");
assert.ok(hasTag(root, "hr"));
const codes = all(root, "code").filter(function (c) { return c.textContent === 'fmt.Println("hi")'; });
assert.strictEqual(codes.length, 1);
assert.strictEqual(textOf(all(root, "div").filter(function (d) { return d.className === "md-lang"; })[0]), "go");
const ths = all(root, "th");
assert.strictEqual(ths.length, 2);
assert.strictEqual(ths[0].className, "left");
assert.strictEqual(ths[1].className, "right");
assert.strictEqual(textOf(ths[0]), "a");
const tds = all(root, "td");
assert.strictEqual(tds.length, 2);
assert.strictEqual(tds[0].className, "left");
assert.strictEqual(textOf(tds[1]), "2");
const tasks = all(root, "li").filter(function (li) { return li.className === "md-task"; });
assert.strictEqual(tasks.length, 2);
assert.strictEqual(textOf(all(tasks[0], "span")[0]), "☐");
assert.strictEqual(textOf(all(tasks[1], "span")[0]), "☑");

// Raw HTML stays text; unsafe link targets stay text; safe links get
// target=_blank and rel=noopener noreferrer.
const doc2 = makeDoc();
const r2 = doc2.createElement("div");
renderMarkdown(doc2, r2, [
  "<script>alert(1)</script>",
  "",
  "[ok](https://example.com/a_(b)) and [bad](javascript:alert(1))",
  "",
  "![alt](https://img.example/x.png) and see https://example.com/x.",
  "",
  "inline ``a`b`` code"
].join("\n"));
assert.ok(!hasTag(r2, "script"), "raw <script> must not become an element");
assert.ok(!hasTag(r2, "img"), "images are not loaded; alt text is shown instead");
assert.ok(textOf(r2).indexOf("<script>alert(1)</script>") >= 0, "raw HTML stays literal text");
assert.ok(textOf(r2).indexOf("javascript:alert(1)") < 0, "unsafe URL is dropped");
const links = all(r2, "a");
const hrefs = links.map(function (a) { return a.attrs.href; });
assert.ok(hrefs.indexOf("https://example.com/a_(b)") >= 0, "balanced parens in link URL: " + hrefs);
assert.ok(hrefs.indexOf("https://img.example/x.png") >= 0, "image alt links to its source");
assert.ok(hrefs.indexOf("https://example.com/x") >= 0, "bare URL drops trailing punctuation: " + hrefs);
links.forEach(function (a) {
  assert.ok(/^(https?:|mailto:)/i.test(a.attrs.href), "only safe link schemes: " + a.attrs.href);
  assert.strictEqual(a.attrs.target, "_blank");
  assert.strictEqual(a.attrs.rel, "noopener noreferrer");
});
assert.ok(textOf(r2).indexOf("bad") >= 0);
assert.ok(all(r2, "code").some(function (c) { return c.textContent === "a`b"; }), "double-backtick code span");

// Single newlines become line breaks.
const doc3 = makeDoc();
const r3 = doc3.createElement("div");
renderMarkdown(doc3, r3, "line one\nline two");
assert.ok(hasTag(r3, "br"));
assert.strictEqual(textOf(r3), "line oneline two");
console.log("ok");
