// A small Markdown renderer for assistant replies on the phone page.
//
// It builds DOM nodes with createElement/textContent and never writes HTML
// strings, so model output cannot inject markup, and every style comes
// from app.css classes. The page's CSP (script-src 'self'; style-src 'self')
// therefore stays unchanged.
//
// Supported: headings, paragraphs, fenced code blocks, blockquotes, ordered
// and unordered lists (nested, task items), tables, horizontal rules, and
// inline code, bold, italic, strikethrough, links (http, https, mailto) and
// bare URLs. Raw HTML stays text. Single newlines become line breaks.
"use strict";

function mdEl(doc, tag, cls) {
  var el = doc.createElement(tag);
  if (cls) el.className = cls;
  return el;
}

function mdTrim(s) {
  return String(s == null ? "" : s).replace(/^[ \t]+|[ \t]+$/g, "");
}

function renderMarkdown(doc, parent, text) {
  var src = String(text == null ? "" : text).replace(/\r\n?/g, "\n");
  renderMdBlocks(doc, parent, src.split("\n"));
  return parent;
}

function mdFence(line) {
  var m = /^ {0,3}(`{3,}|~{3,})[ \t]*([^\s`]*)/.exec(line);
  if (!m) return null;
  return { ch: m[1].charAt(0), len: m[1].length, lang: m[2] || "" };
}

function mdFenceClose(line, f) {
  var m = /^ {0,3}(`{3,}|~{3,})[ \t]*$/.exec(line);
  return !!(m && m[1].charAt(0) === f.ch && m[1].length >= f.len);
}

function mdHeading(line) {
  var m = /^ {0,3}(#{1,6})[ \t]+(.*)$/.exec(line);
  if (!m) return null;
  var text = m[2].replace(/[ \t]+#+[ \t]*$/, "").replace(/[ \t]+$/, "");
  return { level: m[1].length, text: text };
}

function mdRule(line) {
  return /^ {0,3}([-*_])(?:[ \t]*\1){2,}[ \t]*$/.test(line);
}

function mdListItem(line) {
  var m = /^( *)([-*+]|\d{1,9}[.)])([ \t]+|$)(.*)$/.exec(line);
  if (!m) return null;
  var spaces = m[3].length || 1;
  return {
    indent: m[1].length,
    ordered: /\d/.test(m[2]),
    marker: m[2],
    text: m[4] || "",
    contentIndent: m[1].length + m[2].length + spaces
  };
}

function mdSplitRow(line) {
  var s = mdTrim(line);
  if (!s) return null;
  var cells = [], cur = "";
  for (var i = 0; i < s.length; i++) {
    var c = s.charAt(i);
    if (c === "\\" && s.charAt(i + 1) === "|") { cur += "|"; i++; continue; }
    if (c === "|") { cells.push(cur); cur = ""; continue; }
    cur += c;
  }
  cells.push(cur);
  if (s.charAt(0) === "|" && cells.length) cells.shift();
  if (s.charAt(s.length - 1) === "|" && cells.length) cells.pop();
  return cells;
}

function mdTableSep(line) {
  if (line.indexOf("|") < 0) return null;
  var cells = mdSplitRow(line);
  if (!cells || !cells.length) return null;
  var aligns = [];
  for (var i = 0; i < cells.length; i++) {
    var c = mdTrim(cells[i]);
    if (!/^:?-+:?$/.test(c)) return null;
    var left = c.charAt(0) === ":", right = c.charAt(c.length - 1) === ":";
    aligns.push(left && right ? "center" : right ? "right" : left ? "left" : "");
  }
  return aligns;
}

function mdBlockStart(line) {
  return !!(mdFence(line) || mdHeading(line) || mdRule(line) ||
    /^ {0,3}> ?/.test(line) || mdListItem(line));
}

function mdStripIndent(line, n) {
  var k = 0;
  while (k < n && k < line.length && line.charAt(k) === " ") k++;
  return line.slice(k);
}

function renderMdBlocks(doc, parent, lines) {
  var i = 0, n = lines.length;
  while (i < n) {
    var line = lines[i];
    if (!mdTrim(line)) { i++; continue; }
    var fence = mdFence(line);
    if (fence) { i = mdCode(doc, parent, lines, i, fence); continue; }
    var h = mdHeading(line);
    if (h) {
      var he = mdEl(doc, "h" + h.level);
      mdInline(doc, he, h.text);
      parent.appendChild(he);
      i++;
      continue;
    }
    if (mdRule(line)) { parent.appendChild(mdEl(doc, "hr")); i++; continue; }
    if (/^ {0,3}> ?/.test(line)) { i = mdQuote(doc, parent, lines, i); continue; }
    if (i + 1 < n && line.indexOf("|") >= 0) {
      var aligns = mdTableSep(lines[i + 1]);
      if (aligns) { i = mdTable(doc, parent, lines, i, aligns); continue; }
    }
    var item = mdListItem(line);
    if (item) { i = mdList(doc, parent, lines, i, item); continue; }
    i = mdPara(doc, parent, lines, i);
  }
}

function mdCode(doc, parent, lines, i, fence) {
  var body = [], j = i + 1;
  while (j < lines.length && !mdFenceClose(lines[j], fence)) { body.push(lines[j]); j++; }
  var wrap = mdEl(doc, "div", "md-code");
  if (fence.lang) {
    var lang = mdEl(doc, "div", "md-lang");
    lang.textContent = fence.lang;
    wrap.appendChild(lang);
  }
  var pre = mdEl(doc, "pre");
  var code = mdEl(doc, "code");
  code.textContent = body.join("\n");
  pre.appendChild(code);
  wrap.appendChild(pre);
  parent.appendChild(wrap);
  return j < lines.length ? j + 1 : j;
}

function mdQuote(doc, parent, lines, i) {
  var inner = [], j = i;
  while (j < lines.length) {
    var m = /^ {0,3}> ?(.*)$/.exec(lines[j]);
    if (m) { inner.push(m[1]); j++; continue; }
    if (!mdTrim(lines[j])) break;
    if (inner.length && !mdBlockStart(lines[j])) { inner.push(lines[j]); j++; continue; }
    break;
  }
  var q = mdEl(doc, "blockquote");
  renderMdBlocks(doc, q, inner);
  parent.appendChild(q);
  return j;
}

function mdTable(doc, parent, lines, i, aligns) {
  var header = mdSplitRow(lines[i]);
  var table = mdEl(doc, "table");
  var thead = mdEl(doc, "thead"), tr = mdEl(doc, "tr");
  for (var c = 0; c < header.length; c++) {
    var th = mdEl(doc, "th", aligns[c] || "");
    mdInline(doc, th, mdTrim(header[c]));
    tr.appendChild(th);
  }
  thead.appendChild(tr);
  table.appendChild(thead);
  var tbody = mdEl(doc, "tbody");
  var j = i + 2;
  while (j < lines.length && mdTrim(lines[j]) && lines[j].indexOf("|") >= 0 && !mdBlockStart(lines[j])) {
    var cells = mdSplitRow(lines[j]);
    if (!cells) break;
    var row = mdEl(doc, "tr");
    for (var k = 0; k < header.length; k++) {
      var td = mdEl(doc, "td", aligns[k] || "");
      mdInline(doc, td, mdTrim(cells[k] || ""));
      row.appendChild(td);
    }
    tbody.appendChild(row);
    j++;
  }
  table.appendChild(tbody);
  var scroll = mdEl(doc, "div", "md-table");
  scroll.appendChild(table);
  parent.appendChild(scroll);
  return j;
}

function mdList(doc, parent, lines, i, first) {
  var ordered = first.ordered;
  var base = first.indent;
  var list = mdEl(doc, ordered ? "ol" : "ul");
  if (ordered) {
    var start = parseInt(first.marker, 10);
    if (start > 1) list.setAttribute("start", String(start));
  }
  var j = i;
  while (j < lines.length) {
    var line = lines[j];
    if (!mdTrim(line)) {
      var k = j + 1;
      while (k < lines.length && !mdTrim(lines[k])) k++;
      if (k >= lines.length) break;
      var next = mdListItem(lines[k]);
      if (next && next.indent >= base) { j = k; continue; }
      break;
    }
    var item = mdListItem(line);
    if (!item || item.indent !== base || item.ordered !== ordered) break;
    var itemLines = [item.text];
    var contentIndent = item.contentIndent;
    var m = j + 1;
    while (m < lines.length) {
      var l2 = lines[m];
      if (!mdTrim(l2)) {
        var p = m + 1;
        while (p < lines.length && !mdTrim(lines[p])) p++;
        if (p < lines.length && /^ {2,}/.test(lines[p])) {
          itemLines.push("");
          m++;
          continue;
        }
        break;
      }
      var nextItem = mdListItem(l2);
      if (nextItem && nextItem.indent <= base) break;
      if (!nextItem && !/^ {2,}/.test(l2)) {
        itemLines.push(l2);
        m++;
        continue;
      }
      itemLines.push(mdStripIndent(l2, contentIndent));
      m++;
    }
    var li = mdEl(doc, "li");
    var task = /^\[([ xX])\][ \t]+/.exec(itemLines[0]);
    if (task) {
      li.className = "md-task";
      var box = mdEl(doc, "span", "md-check");
      box.textContent = task[1] === " " ? "☐" : "☑";
      li.appendChild(box);
      itemLines[0] = itemLines[0].slice(task[0].length);
    }
    renderMdBlocks(doc, li, itemLines);
    list.appendChild(li);
    j = m;
  }
  parent.appendChild(list);
  return j;
}

function mdPara(doc, parent, lines, i) {
  var buf = [], j = i;
  while (j < lines.length) {
    var line = lines[j];
    if (!mdTrim(line)) break;
    if (j > i) {
      if (mdBlockStart(line)) break;
      if (j + 1 < lines.length && line.indexOf("|") >= 0 && mdTableSep(lines[j + 1])) break;
    }
    buf.push(line);
    j++;
  }
  var p = mdEl(doc, "p");
  mdInline(doc, p, buf.join("\n"));
  parent.appendChild(p);
  return j;
}

function mdFindBackticks(s, from, run) {
  var i = from;
  while (i < s.length) {
    if (s.charAt(i) === "`") {
      var r = 0;
      while (s.charAt(i + r) === "`") r++;
      if (r === run) return i;
      i += r;
      continue;
    }
    i++;
  }
  return -1;
}

function mdFindDelim(s, from, delim, guardWord) {
  var i = from;
  while (i < s.length) {
    if (s.charAt(i) === "\\") { i += 2; continue; }
    if (s.substr(i, delim.length) === delim) {
      if (guardWord && /\w/.test(s.charAt(i + delim.length) || "")) { i += delim.length; continue; }
      return i;
    }
    i++;
  }
  return -1;
}

function mdFindSingle(s, from, ch, guardWord) {
  var i = from;
  while (i < s.length) {
    if (s.charAt(i) === "\\") { i += 2; continue; }
    if (s.charAt(i) === ch) {
      var prev = s.charAt(i - 1), next = s.charAt(i + 1);
      if (prev === ch || next === ch) { i++; continue; }
      if (guardWord && next && /\w/.test(next)) { i++; continue; }
      return i;
    }
    i++;
  }
  return -1;
}

function mdLinkAt(s, i) {
  var depth = 0, j = i;
  for (; j < s.length; j++) {
    var ch = s.charAt(j);
    if (ch === "\\") { j++; continue; }
    if (ch === "[") depth++;
    else if (ch === "]") { depth--; if (depth === 0) break; }
  }
  if (j >= s.length || s.charAt(j + 1) !== "(") return null;
  var k = j + 2, pdepth = 1;
  for (; k < s.length; k++) {
    var c2 = s.charAt(k);
    if (c2 === "\\") { k++; continue; }
    if (c2 === "(") pdepth++;
    else if (c2 === ")") { pdepth--; if (pdepth === 0) break; }
  }
  if (k >= s.length) return null;
  var dest = mdTrim(s.slice(j + 2, k));
  var sp = dest.search(/[ \t]+["'(]/);
  if (sp >= 0) dest = dest.slice(0, sp);
  if (dest.charAt(0) === "<" && dest.charAt(dest.length - 1) === ">") dest = dest.slice(1, -1);
  return { label: s.slice(i + 1, j), dest: dest, end: k + 1 };
}

function mdSafeUrl(u) {
  var t = mdTrim(u || "");
  if (/^(https?:|mailto:)/i.test(t)) return t;
  return "";
}

function mdAppendLink(doc, parent, label, dest) {
  var safe = mdSafeUrl(dest);
  var a = null;
  if (safe) {
    a = mdEl(doc, "a");
    a.setAttribute("href", safe);
    a.setAttribute("target", "_blank");
    a.setAttribute("rel", "noopener noreferrer");
    parent.appendChild(a);
  }
  if (label != null) {
    if (a) a.textContent = label;
    else parent.appendChild(doc.createTextNode(label));
  }
  return a;
}

function mdCount(s, ch) {
  var n = 0;
  for (var i = 0; i < s.length; i++) if (s.charAt(i) === ch) n++;
  return n;
}

function mdUrlAt(s, i) {
  var m = /^https?:\/\/[A-Za-z0-9\-._~:/?#\[\]@!$&()*+,;=%]+/i.exec(s.slice(i));
  if (!m) return "";
  var u = m[0];
  for (;;) {
    var last = u.charAt(u.length - 1);
    if (/[.,;:!?]/.test(last)) { u = u.slice(0, -1); continue; }
    if (last === ")" && mdCount(u, "(") < mdCount(u, ")")) { u = u.slice(0, -1); continue; }
    if (last === "]" && mdCount(u, "[") < mdCount(u, "]")) { u = u.slice(0, -1); continue; }
    break;
  }
  return u;
}

function mdInline(doc, parent, text) {
  var s = String(text == null ? "" : text);
  var buf = "", i = 0, n = s.length;
  function flush() {
    if (buf) { parent.appendChild(doc.createTextNode(buf)); buf = ""; }
  }
  while (i < n) {
    var c = s.charAt(i);
    if (c === "\\" && i + 1 < n && /[\\`*_{}\[\]()#+\-.!~|>]/.test(s.charAt(i + 1))) {
      buf += s.charAt(i + 1);
      i += 2;
      continue;
    }
    if (c === "`") {
      var run = 0;
      while (s.charAt(i + run) === "`") run++;
      var close = mdFindBackticks(s, i + run, run);
      if (close >= 0) {
        flush();
        var code = mdEl(doc, "code");
        var content = s.slice(i + run, close);
        if (content.length > 1 && content.charAt(0) === " " && content.charAt(content.length - 1) === " " && /[^ ]/.test(content)) {
          content = content.slice(1, -1);
        }
        code.textContent = content.replace(/\n/g, " ");
        parent.appendChild(code);
        i = close + run;
        continue;
      }
      buf += s.substr(i, run);
      i += run;
      continue;
    }
    if (c === "!" && s.charAt(i + 1) === "[") {
      var img = mdLinkAt(s, i + 1);
      if (img) {
        flush();
        // Images are not loaded (CSP allows only same-origin/data images);
        // show the alt text, linked when the target is a safe URL.
        mdAppendLink(doc, parent, mdTrim(img.label) || img.dest, img.dest);
        i = img.end;
        continue;
      }
    }
    if (c === "[") {
      var lnk = mdLinkAt(s, i);
      if (lnk) {
        flush();
        var a = mdAppendLink(doc, parent, null, lnk.dest);
        mdInline(doc, a || parent, lnk.label);
        i = lnk.end;
        continue;
      }
    }
    if (c === "<") {
      var auto = /^<((?:https?:\/\/|mailto:)[^\s<>]+)>/i.exec(s.slice(i));
      if (auto) {
        flush();
        mdAppendLink(doc, parent, auto[1], auto[1]);
        i += auto[0].length;
        continue;
      }
    }
    if ((c === "h" || c === "H") && /^https?:\/\//i.test(s.slice(i, i + 8)) &&
        (i === 0 || /[\s(\[（【，。；：、]/.test(s.charAt(i - 1)))) {
      var url = mdUrlAt(s, i);
      if (url) {
        flush();
        mdAppendLink(doc, parent, url, url);
        i += url.length;
        continue;
      }
    }
    if ((c === "*" && s.charAt(i + 1) === "*" && s.charAt(i + 2) === "*") ||
        (c === "_" && s.charAt(i + 1) === "_" && s.charAt(i + 2) === "_")) {
      var d3 = s.substr(i, 3);
      var c3 = mdFindDelim(s, i + 3, d3, c === "_");
      if (c3 > i + 3) {
        flush();
        var em3 = mdEl(doc, "em"), st3 = mdEl(doc, "strong");
        mdInline(doc, em3, s.slice(i + 3, c3));
        st3.appendChild(em3);
        parent.appendChild(st3);
        i = c3 + 3;
        continue;
      }
    }
    if ((c === "*" && s.charAt(i + 1) === "*") || (c === "_" && s.charAt(i + 1) === "_")) {
      var d2 = s.substr(i, 2);
      var c2 = mdFindDelim(s, i + 2, d2, c === "_");
      if (c2 > i + 2) {
        flush();
        var strong = mdEl(doc, "strong");
        mdInline(doc, strong, s.slice(i + 2, c2));
        parent.appendChild(strong);
        i = c2 + 2;
        continue;
      }
    }
    if (c === "~" && s.charAt(i + 1) === "~") {
      var c1 = mdFindDelim(s, i + 2, "~~", false);
      if (c1 > i + 2) {
        flush();
        var del = mdEl(doc, "del");
        mdInline(doc, del, s.slice(i + 2, c1));
        parent.appendChild(del);
        i = c1 + 2;
        continue;
      }
    }
    if (c === "*" || c === "_") {
      var okOpen = c === "*" || !(i > 0 && /\w/.test(s.charAt(i - 1)));
      if (okOpen) {
        var close1 = mdFindSingle(s, i + 1, c, c === "_");
        if (close1 > i + 1 && !/\s/.test(s.charAt(i + 1)) && !/\s/.test(s.charAt(close1 - 1))) {
          flush();
          var em1 = mdEl(doc, "em");
          mdInline(doc, em1, s.slice(i + 1, close1));
          parent.appendChild(em1);
          i = close1 + 1;
          continue;
        }
      }
    }
    if (c === "\n") {
      buf = buf.replace(/[ \t]+$/, "");
      flush();
      parent.appendChild(doc.createElement("br"));
      i++;
      continue;
    }
    buf += c;
    i++;
  }
  flush();
}
