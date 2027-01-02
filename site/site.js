// What every page of runcapsule.io shares: light or dark, the search, the buttons that copy code.
// Nothing is sent anywhere. The search reads an index built with the site and looks through it here, in the browser.
(function () {
  "use strict";
  var root = document.documentElement;
  root.classList.add("js");

  // ---------------------------------------------------------------- the menu stays at the top: how tall it is, for what is placed under it
  (function () {
    var head = document.querySelector("header.top");
    if (!head) return;
    function measure() { root.style.setProperty("--head", Math.round(head.getBoundingClientRect().height) + "px"); }
    measure();
    if (window.ResizeObserver) new ResizeObserver(measure).observe(head); else window.addEventListener("resize", measure);
  })();

  // ---------------------------------------------------------------- the menu, one button on a phone
  (function () {
    var nav = document.querySelector("header.top nav[aria-label]");
    if (!nav) return;
    if (!nav.id) nav.id = "site-menu";
    var b = document.createElement("button");
    b.type = "button"; b.className = "menu";
    b.setAttribute("aria-label", nav.getAttribute("aria-label"));
    b.setAttribute("aria-controls", nav.id);
    b.setAttribute("aria-expanded", "false");
    b.innerHTML = '<svg class="bars3" viewBox="0 0 16 16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="M2.5 4.5h11M2.5 8h11M2.5 11.5h11"/></svg><svg class="x" viewBox="0 0 16 16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="m3.5 3.5 9 9M12.5 3.5l-9 9"/></svg>';
    nav.parentNode.insertBefore(b, nav);
    function set(open) { nav.classList.toggle("open", open); b.setAttribute("aria-expanded", open ? "true" : "false"); }
    b.addEventListener("click", function () { set(!nav.classList.contains("open")); });
    nav.addEventListener("click", function (e) { if (e.target.closest("a")) set(false); });
    document.addEventListener("keydown", function (e) { if (e.key === "Escape" && nav.classList.contains("open")) { set(false); b.focus(); } });
  })();

  var tools = document.querySelector(".tools");
  if (!tools) return;
  tools.hidden = false;
  function say(name) { var e = tools.querySelector('[data-say="' + name + '"]'); return e ? e.getAttribute("aria-label") : name; }

  // ---------------------------------------------------------------- light or dark

  var theme = tools.querySelector(".theme"), modes = ["system", "light", "dark"];
  function stored() { try { var t = localStorage.getItem("capsule-theme"); return t === "light" || t === "dark" ? t : "system"; } catch (e) { return "system"; } }
  function show(mode) {
    if (mode === "system") delete root.dataset.theme; else root.dataset.theme = mode;
    if (theme) { theme.dataset.mode = mode; theme.setAttribute("aria-label", say(mode)); theme.title = say(mode); }
  }
  show(stored());
  if (theme) theme.addEventListener("click", function () {
    var next = modes[(modes.indexOf(theme.dataset.mode) + 1) % modes.length];
    try { if (next === "system") localStorage.removeItem("capsule-theme"); else localStorage.setItem("capsule-theme", next); } catch (e) {}
    show(next);
  });
  // Another tab changed it.
  window.addEventListener("storage", function (e) { if (e.key === "capsule-theme") show(stored()); });

  // ---------------------------------------------------------------- copying code

  if (navigator.clipboard) Array.prototype.forEach.call(document.querySelectorAll(".doc pre"), function (pre) {
    var box = document.createElement("div"), button = document.createElement("button"), timer;
    box.className = "copies";
    pre.parentNode.insertBefore(box, pre);
    box.appendChild(pre);
    button.type = "button";
    button.textContent = say("copy");
    button.addEventListener("click", function () {
      navigator.clipboard.writeText(pre.textContent.replace(/\n$/, "")).then(function () {
        button.textContent = say("copied"); button.classList.add("done");
        clearTimeout(timer);
        timer = setTimeout(function () { button.textContent = say("copy"); button.classList.remove("done"); }, 1600);
      }, function () {});
    });
    box.appendChild(button);
  });

  // ---------------------------------------------------------------- the search

  var open = tools.querySelector(".find"), box = tools.querySelector("dialog.search");
  if (!open || !box || !box.showModal) { if (open) open.hidden = true; return; }
  var input = box.querySelector("input"), list = box.querySelector("ul");
  var hint = box.querySelector(".hint"), none = box.querySelector(".none"), meant = box.querySelector(".meant"), failed = box.querySelector(".failed");
  var code = (root.lang || "en").split("-")[0], home = code === "en" ? "" : "/" + code;
  var sections = null, words = null, loading = null, active = -1;
  input.placeholder = input.getAttribute("aria-label");

  // The same length as the text it is made from, so a place found in one is the same place in the other.
  var MARKS = /[\u0300-\u036f]/g;
  function fold(text) {
    var out = "";
    for (var i = 0; i < text.length; i++) {
      var c = text[i], f = c.toLowerCase().normalize("NFD").replace(MARKS, "");
      out += f.length === 1 ? (f === "\u0131" ? "i" : f) : (f.length ? f[0] : " ");
    }
    return out;
  }
  var LETTER = /[\p{L}\p{N}]/u;

  function load() {
    if (!loading) loading = fetch(home + "/search.json", { credentials: "same-origin" }).then(function (r) {
      if (!r.ok) throw new Error(r.status);
      return r.json();
    }).then(function (rows) {
      // A row: the address, the page's title, the section's heading, its text, and 1 if the page is in English only.
      sections = rows.map(function (r) { return { url: r[0], page: r[1], head: r[2], text: r[3], english: r[4], fpage: fold(r[1]), fhead: fold(r[2]), ftext: fold(r[3]) }; });
    });
    return loading;
  }

  // Every place `word` stands in `text`, and whether a word begins there.
  function places(text, word, limit) {
    var found = [], at = text.indexOf(word);
    while (at !== -1 && found.length < limit) {
      found.push([at, at === 0 || !LETTER.test(text[at - 1])]);
      at = text.indexOf(word, at + word.length);
    }
    return found;
  }

  function rank(tokens) {
    var phrase = tokens.join(" "), out = [];
    for (var i = 0; i < sections.length; i++) {
      var s = sections[i], score = 0, first = -1, ok = true;
      for (var j = 0; j < tokens.length && ok; j++) {
        var t = tokens[j], got = 0;
        var h = places(s.fhead, t, 1), p = places(s.fpage, t, 1), b = places(s.ftext, t, 6);
        if (h.length) got += h[0][1] ? (s.fhead === t ? 30 : 14) : 6;
        if (p.length) got += p[0][1] ? 5 : 2;
        for (var k = 0; k < b.length; k++) got += b[k][1] ? 2 : 1;
        if (b.length && (first === -1 || b[0][0] < first)) first = b[0][0];
        if (!got) ok = false;
        score += got;
      }
      if (!ok) continue;
      if (tokens.length > 1) {
        if (s.fhead.indexOf(phrase) !== -1) score += 20;
        var near = s.ftext.indexOf(phrase);
        if (near !== -1) { score += 8; first = near; }
      }
      if (s.head === s.page) score += 4;   // the page itself, before its sections
      if (s.english && code !== "en") score -= 3;
      out.push({ s: s, score: score, at: first });
    }
    out.sort(function (a, b) { return b.score - a.score; });
    return out.slice(0, 40);
  }

  // How many letters must change to make one word of the other; more than `most` is not counted further.
  function distance(a, b, most) {
    if (Math.abs(a.length - b.length) > most) return most + 1;
    var before = [], row = [], i, j;
    for (j = 0; j <= b.length; j++) row[j] = j;
    for (i = 1; i <= a.length; i++) {
      var older = before; before = row; row = [i];
      var least = i;
      for (j = 1; j <= b.length; j++) {
        var cost = a[i - 1] === b[j - 1] ? 0 : 1;
        row[j] = Math.min(before[j] + 1, row[j - 1] + 1, before[j - 1] + cost);
        if (i > 1 && j > 1 && a[i - 1] === b[j - 2] && a[i - 2] === b[j - 1]) row[j] = Math.min(row[j], older[j - 2] + 1);
        if (row[j] < least) least = row[j];
      }
      if (least > most) return most + 1;
    }
    return row[b.length];
  }

  // A word that stands nowhere becomes the nearest word that does.
  function nearest(token) {
    var most = token.length < 4 ? 0 : token.length < 7 ? 1 : 2;
    if (!most) return null;
    if (!words) {
      words = new Map();
      sections.forEach(function (s) {
        (s.fhead + " " + s.ftext).split(/[^\p{L}\p{N}_-]+/u).forEach(function (w) { if (w.length > 2 && w.length < 30) words.set(w, (words.get(w) || 0) + 1); });
      });
    }
    var best = null, bestAt = most + 1, bestCount = 0;
    words.forEach(function (count, w) {
      var d = distance(token, w, most);
      if (d < bestAt || (d === bestAt && count > bestCount)) { best = w; bestAt = d; bestCount = count; }
    });
    return bestAt <= most ? best : null;
  }

  // The text with what was asked for marked in it.
  function marked(node, text, folded, tokens, from, to) {
    var spans = [];
    tokens.forEach(function (t) {
      var at = folded.indexOf(t, from);
      while (at !== -1 && at < to) { spans.push([at, at + t.length]); at = folded.indexOf(t, at + t.length); }
    });
    spans.sort(function (a, b) { return a[0] - b[0]; });
    var done = from;
    spans.forEach(function (sp) {
      if (sp[0] < done) return;
      node.appendChild(document.createTextNode(text.slice(done, sp[0])));
      var m = document.createElement("mark"); m.textContent = text.slice(sp[0], Math.min(sp[1], to)); node.appendChild(m);
      done = Math.min(sp[1], to);
    });
    node.appendChild(document.createTextNode(text.slice(done, to)));
  }

  function select(n) {
    var items = list.children;
    if (active >= 0 && items[active]) items[active].setAttribute("aria-selected", "false");
    active = items.length ? (n + items.length) % items.length : -1;
    if (active < 0) { input.removeAttribute("aria-activedescendant"); return; }
    items[active].setAttribute("aria-selected", "true");
    input.setAttribute("aria-activedescendant", items[active].id);
    items[active].scrollIntoView({ block: "nearest" });
  }

  function search() {
    var asked = input.value.trim(), tokens = fold(asked).split(/\s+/).filter(Boolean);
    list.textContent = ""; active = -1; input.removeAttribute("aria-activedescendant");
    none.hidden = meant.hidden = failed.hidden = true;
    hint.hidden = tokens.length > 0;
    list.hidden = !tokens.length;
    input.setAttribute("aria-expanded", "false");
    if (!tokens.length || !sections) return;
    var found = rank(tokens);
    if (!found.length) {
      var changed = false, tried = tokens.map(function (t) {
        if (sections.some(function (s) { return s.ftext.indexOf(t) !== -1 || s.fhead.indexOf(t) !== -1; })) return t;
        var w = nearest(t);
        if (w) changed = true;
        return w || t;
      });
      if (changed) {
        found = rank(tried);
        if (found.length) { tokens = tried; meant.querySelector("b").textContent = tried.join(" "); meant.hidden = false; }
      }
    }
    if (!found.length) { none.querySelector("b").textContent = asked; none.hidden = false; list.hidden = true; return; }
    found.forEach(function (f, n) {
      var s = f.s, li = document.createElement("li"), a = document.createElement("a"), b = document.createElement("b");
      li.id = "found-" + n; li.setAttribute("role", "option"); li.setAttribute("aria-selected", "false");
      a.href = s.url; a.tabIndex = -1;
      marked(b, s.head, s.fhead, tokens, 0, s.head.length);
      if (s.english && code !== "en") { var e = document.createElement("em"); e.textContent = "EN"; e.lang = "en"; b.appendChild(e); }
      a.appendChild(b);
      if (s.head !== s.page) { var small = document.createElement("small"); small.textContent = s.page; a.appendChild(small); }
      if (s.text) {
        var from = Math.max(0, (f.at < 0 ? 0 : f.at) - 50), to = Math.min(s.text.length, from + 170), line = document.createElement("span");
        while (from > 0 && LETTER.test(s.text[from - 1])) from--;
        if (from > 0) line.appendChild(document.createTextNode("\u2026 "));
        marked(line, s.text, s.ftext, tokens, from, to);
        if (to < s.text.length) line.appendChild(document.createTextNode(" \u2026"));
        a.appendChild(line);
      }
      li.appendChild(a); list.appendChild(li);
    });
    input.setAttribute("aria-expanded", "true");
    list.scrollTop = 0;
    select(0);
  }

  function start() {
    if (box.open) return;
    box.showModal();
    input.select();
    load().then(search, function () { loading = null; hint.hidden = true; failed.hidden = false; });
  }
  open.addEventListener("click", start);
  document.addEventListener("keydown", function (e) {
    var typing = /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName) || e.target.isContentEditable;
    if ((e.key === "k" && (e.ctrlKey || e.metaKey) && !e.altKey) || (e.key === "/" && !typing && !e.ctrlKey && !e.metaKey && !e.altKey)) { e.preventDefault(); start(); }
  });
  input.addEventListener("input", search);
  input.addEventListener("keydown", function (e) {
    if (e.key === "ArrowDown") { e.preventDefault(); select(active + 1); }
    else if (e.key === "ArrowUp") { e.preventDefault(); select(active - 1); }
    else if (e.key === "Enter") { e.preventDefault(); var li = list.children[active]; if (li) li.querySelector("a").click(); }
  });
  box.querySelector("form").addEventListener("submit", function (e) { e.preventDefault(); });
  box.querySelector(".close").addEventListener("click", function () { box.close(); });
  // A result on this very page: the page does not load again, so the search has to leave by itself.
  list.addEventListener("click", function (e) { if (e.target.closest("a")) box.close(); });
  // A click beside the box.
  box.addEventListener("click", function (e) { if (e.target === box) box.close(); });
  box.addEventListener("close", function () { open.focus(); });
})();

// The page of `capsule doctor`: its cases one at a time, chosen by a row of
// buttons made from their headings, and the marks of the output in colour.
// Without this script the page is the cases one under the other.
(function () {
  if (!/\/doctor\/$/.test(location.pathname)) return;
  var doc = document.querySelector(".doc");
  var heads = doc ? [].slice.call(doc.querySelectorAll("h3")) : [];
  if (heads.length < 2) return;
  var bar = document.createElement("div");
  bar.className = "cases"; bar.setAttribute("role", "tablist");
  heads[0].parentNode.insertBefore(bar, heads[0]);
  var tabs = [], panels = [];
  heads.forEach(function (h, i) {
    var panel = document.createElement("div"), next = h.nextElementSibling;
    panel.setAttribute("role", "tabpanel"); panel.id = "case-" + i; panel.className = "case";
    h.parentNode.insertBefore(panel, h);
    panel.appendChild(h);
    while (next && !/^H[1-3]$/.test(next.tagName)) { var after = next.nextElementSibling; panel.appendChild(next); next = after; }
    var b = document.createElement("button");
    b.type = "button"; b.id = "case-tab-" + i; b.setAttribute("role", "tab"); b.setAttribute("aria-controls", panel.id);
    b.textContent = h.textContent;
    panel.setAttribute("aria-labelledby", b.id);
    b.addEventListener("click", function () { show(i); });
    b.addEventListener("keydown", function (e) {
      var to = e.key === "ArrowRight" ? i + 1 : e.key === "ArrowLeft" ? i - 1 : -1;
      if (to < 0 || to >= tabs.length) return;
      e.preventDefault(); show(to); tabs[to].focus();
    });
    bar.appendChild(b); tabs.push(b); panels.push(panel);
  });
  function show(n) {
    tabs.forEach(function (b, i) { b.setAttribute("aria-selected", i === n ? "true" : "false"); b.tabIndex = i === n ? 0 : -1; panels[i].hidden = i !== n; });
    if (tabs[n].scrollIntoView && bar.scrollWidth > bar.clientWidth) bar.scrollLeft = tabs[n].offsetLeft - bar.offsetLeft - 16;
  }
  // A link to one of the cases, from the list beside the page or from elsewhere.
  function fromHash() {
    var id = decodeURIComponent(location.hash.slice(1));
    for (var i = 0; id && i < heads.length; i++) if (heads[i].id === id) { show(i); return true; }
    return false;
  }
  if (!fromHash()) show(0);
  window.addEventListener("hashchange", fromHash);
  // ok, NO and -- in the output, and what is said under a NO.
  [].forEach.call(doc.querySelectorAll(".case pre code"), function (code) {
    var lines = code.textContent.split("\n");
    code.textContent = "";
    lines.forEach(function (line, i) {
      var m = /^(\s+\S.*?  )(ok|NO|--)(  .*)$/.exec(line), span = document.createElement("span");
      if (m) {
        var mark = document.createElement("b");
        mark.className = m[2] === "ok" ? "ok" : m[2] === "NO" ? "no" : "none"; mark.textContent = m[2];
        span.appendChild(document.createTextNode(m[1])); span.appendChild(mark); span.appendChild(document.createTextNode(m[3]));
      } else {
        span.textContent = line;
        if (/^\s+(to turn it|to have it|see): /.test(line)) span.className = "under";
        else if (/^\$ /.test(line)) span.className = "typed";
        else if (/^(ready|not ready|would refuse)\b/.test(line)) span.className = /^ready/.test(line) ? "end ok" : "end no";
      }
      code.appendChild(span);
      if (i < lines.length - 1) code.appendChild(document.createTextNode("\n"));
    });
  });
})();
