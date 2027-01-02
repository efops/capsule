#!/usr/bin/env python3
"""runcapsule.io and the README in other languages.

    python3 tools/site/i18n.py                          # build site/<language>/ (its project page, demos, 404) and docs/i18n/
    python3 tools/site/i18n.py check                    # what CI runs: is everything in step?
    python3 tools/site/i18n.py texts [what]             # the English texts of one source, numbered
    python3 tools/site/i18n.py behind <language> [what] # the same, only those with no translation
    python3 tools/site/i18n.py take <language> <what> <file>   # store translations written under those numbers

The English is the source: site/index.html (home), site/demo/index.html (demo),
the Markdown documents of the repository (guide, install, cli, ...) and the
words of the pages' frame (site). Each text is looked up in
tools/site/i18n/<language>/<what>.json, which pairs the English with its
translation. A text that changed in English has no pair any more: the page
shows it in English until it is translated again, and `check` names it. So a
translation can be behind, but it cannot go on saying what the English no
longer says. The documentation pages themselves are made by build.py, beside
this file, from the same pairs.

In a pair from a page, a tag with attributes is written as a number,
<1>like this</1>: the links and styles come from the English page. {v} is the
version. In a pair from a Markdown document the text is Markdown: one
paragraph, heading, list item or table row, with its `code` and its
[links](address) as they are.

What capsule prints, its commands and the names of algorithms stay in English.
Needs nothing but Python.
"""
import ast, html, json, os, posixpath, re, sys

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
HERE = os.path.join(ROOT, "tools", "site", "i18n")
BASE = "https://runcapsule.io"
REPO = "https://github.com/efops/capsule"

# source in the repository, address on the site, name in the menu, title, description
DOCS = [
    ("docs/GUIDE.md", "docs/guide", "Guide", "The capsule guide: from the first run to a fleet",
     "Learn capsule step by step: install it, make a key, build, seal and run a capsule, add conditions, network capsules together and run them across hosts."),
    ("docs/INSTALL.md", "docs/install", "Installing", "Installing capsule on Linux",
     "Install capsule on Linux in one line, see what each distribution needs, check the installation, and upgrade or remove it."),
    ("docs/SCALING.md", "docs/scaling", "Scaling", "Scaling with capsule: up and out",
     "How a capsule scales: limits changed while it runs, memory that grows before it runs out, replicas added under load behind one port, and fleets that scale and heal with no control plane."),
    ("docs/GPU.md", "docs/gpu", "GPUs", "GPUs in capsule: giving a sealed capsule the host's graphics processors",
     "How a capsule asks for the host's NVIDIA GPUs in its manifest, what it is given of the driver, what the host needs, when it is refused, and what is not there yet."),
    ("docs/AGENT.md", "docs/agent", "Agents", "Tools for an agent: letting an agent run code in a sealed capsule",
     "How to give an agent a sealed capsule to run code in: the tool, the tool server, what the code cannot reach, what is recorded, and what capsule does not do."),
    ("docs/RELEASING.md", "docs/releases", "Releases", "capsule versions, release candidates and how releases are made",
     "What a capsule version number promises, what a release candidate is and how to try one, how to check a download, and how a release is built, tested and published."),
    ("docs/CLI.md", "docs/cli", "Commands", "capsule commands and options",
     "Every capsule command and option: keygen, init, build, seal, approve, run, inspect, host, mesh, orders, tissue, log and the rest."),
    ("README.md", "docs/design", "Design reference", "How capsule works: the design reference",
     "The design of capsule: hybrid post-quantum cryptography, the manifest, the sandbox, policy, the fleet ledger, networking, scaling and orchestration."),
    ("docs/CIPHER.md", "docs/cipher", "The cipher", "capsule's own cipher: the specification",
     "The specification of capsule's own cipher: a keyed network over 64-bit words and a prime field, with test vectors, claims, limits and an open challenge."),
    # Made from the changelog by build.py; it stands before the changelog, so that links to CHANGELOG.md lead to the changelog.
    ("CHANGELOG.md", "versions", "Versions", "capsule versions: every release, its date and what changed",
     "Every release of capsule, newest first: when it came out, what it added, changed and fixed, and where to get it."),
    ("CHANGELOG.md", "changelog", "Changelog", "capsule changelog",
     "What changed in each version of capsule, with known issues."),
    ("SECURITY.md", "security", "Security policy", "capsule security policy",
     "How to report a vulnerability in capsule, what is in scope, and what to expect."),
    ("ACCESSIBILITY.md", "accessibility", "Accessibility", "Accessibility of runcapsule.io",
     "What was checked for accessibility on capsule's pages, what is not good enough yet, and how to report a problem."),
    ("CONTACT.md", "contact", "Contact", "Contact: where questions about capsule go",
     "Where to ask about capsule: problems and questions, vulnerabilities in private, ideas, corrections to translations, and business or press."),
    ("ABOUT.md", "about", "About", "About capsule: who makes it, why, and where it is going",
     "Who writes capsule and where, why it exists, what is planned next, what has been released so far, and how to work with its author."),
    ("COMPANIES.md", "companies", "For companies", "capsule for companies: pilots, commercial licence, paid support and sponsorship",
     "What a company can get from capsule's author: a private pilot, a licence for uses the public one does not allow, paid support, and sponsorship of an audit or a feature."),
    ("PRIVACY.md", "privacy", "Privacy", "Privacy on runcapsule.io",
     "What runcapsule.io and capsule do with your data: no cookies, no analytics, nothing loaded from other companies, and a program that reports to nobody."),
]
MENU_DOCS = ["docs/guide", "docs/install", "docs/scaling", "docs/gpu", "docs/agent", "docs/cli", "docs/design", "docs/cipher", "versions", "docs/releases", "changelog"]
TOPICS = ["daemonless-runtime", "post-quantum-signing", "orchestration-without-a-control-plane",
          "gpu-ai-workloads", "air-gapped", "signed-deployments", "agent-tools",
          "compare", "sandbox-cost", "questions"]
# These grow with every release; they are in English in every language, and the menus say so.
ENGLISH_ONLY = ["versions", "docs/releases", "changelog"]

HARD_SPACE = chr(0xA0)

# folder on the site, language tag, its own name, thousands separator
LANGUAGES = [
    ("ru", "ru", "Русский", HARD_SPACE),
    ("zh", "zh-Hans", "简体中文", ","),
    ("tr", "tr", "Türkçe", "."),
    ("fr", "fr", "Français", HARD_SPACE),
    ("pt", "pt-BR", "Português", "."),
    ("es", "es", "Español", HARD_SPACE),
    ("de", "de", "Deutsch", "."),
    ("it", "it", "Italiano", "."),
]
INLINE = {"a", "b", "em", "code", "i", "s", "small", "span", "strong", "sub", "sup"}
SKIP = {"style", "script", "svg", "textarea"}
# Names, commands and figures: the same in every language.
KEEP = re.compile(r"(capsule|capsule seal|GitHub|dev\.key|stranger\.key|vault/[\w./]+|x86-64|arm64|[\d,.]+ µs|opened"
                  r"|(Ubuntu|Debian|Rocky Linux|Fedora|openSUSE Leap|Alpine) <small>.*</small>|(sudo|doas) .*)")
NOTICE = [
    "This is a translation. The English text is the one that counts.",
    "It has not been reviewed by a native speaker yet. <1>Corrections are welcome</1>.",
    "<1>The same page in English</1>.",
    "Language",
]
TOKEN = re.compile(r"<!--.*?-->|<[^>]+>|[^<]+", re.S)
MARKED = re.compile(r'\bT\(("(?:[^"\\]|\\.)*")\)')
ATTRIBUTE = re.compile(r'\b(alt|aria-label)="([^"]*)"')


def tag(token):
    m = re.match(r"<(/?)([a-zA-Z0-9]+)", token)
    return (m.group(2).lower(), bool(m.group(1))) if m else (None, False)


class Page:
    """Walks a page and passes each of its texts through `say`."""

    def __init__(self, say):
        self.say = say

    def words(self, text):
        """One text, with its tags that have attributes turned into numbers and back."""
        lead, text, tail = re.match(r"(\s*)(.*?)(\s*)\Z", text, re.S).groups()
        tokens = TOKEN.findall(text)
        # A link around a picture: its two ends are in different runs.
        if sum(t[0] == "<" and t[1] != "/" for t in tokens) != sum(t[:2] == "</" for t in tokens):
            if tokens[-1][0] == "<":
                return lead + self.words("".join(tokens[:-1])) + tokens[-1] + tail
            return lead + tokens[0] + self.words("".join(tokens[1:])) + tail
        # <a href="…"><b>Guide</b></a> is the text <b>Guide</b>
        if len(tokens) > 2 and tokens[0][0] == "<" and tokens[-1][:2] == "</" and "=" in tokens[0]:
            depth = 0
            for i, t in enumerate(tokens):
                if t[0] == "<":
                    depth += -1 if t[1] == "/" else 1
                if depth == 0:
                    break
            if i == len(tokens) - 1:
                return lead + tokens[0] + self.words("".join(tokens[1:-1])) + tokens[-1] + tail
        if not re.search(r"[A-Za-z]", re.sub(r"<[^>]+>|&\w+;", "", text)) or KEEP.fullmatch(text):
            return lead + text + tail
        key, numbered, stack = "", {}, []
        for t in tokens:
            name, closing = tag(t)
            if name is None:
                key += t
            elif closing:
                n = stack.pop()
                key += f"</{n}>"
                numbered[f"</{n}>"] = t
            else:
                n = name
                if "=" in t:
                    n = str(1 + sum(k[1].isdigit() for k in numbered if k[1] != "/"))
                stack.append(n)
                key += f"<{n}>"
                numbered[f"<{n}>"] = t
        key = re.sub(r"\s+", " ", key)
        version = re.match(r"Version (\d+\.\d+\.\d+)", key)
        if version:
            key = key.replace(version.group(1), "{v}")
        said = self.say(key)
        if version:
            said = said.replace("{v}", version.group(1))
        return lead + re.sub(r"</?\w+>", lambda m: numbered[m.group()], said) + tail

    def run(self, text):
        """Inline text between two blocks: one text, or one for each line of links."""
        parts = re.split(r"(\s*\n\s*)", text)
        if all(p.count("<a ") == p.count("</a>") for p in parts):
            return "".join(p if i % 2 else self.words(p) for i, p in enumerate(parts))
        return self.words(text)

    def attributes(self, token):
        def one(m):
            value = html.unescape(m.group(2))
            if value == "capsule":
                return m.group()
            return f'{m.group(1)}="{html.escape(self.say(value), quote=True)}"'
        return ATTRIBUTE.sub(one, token)

    def body(self, text):
        out, inline, inside, code = [], [], None, None
        def flush():
            if inline:
                joined = "".join(inline)
                # In commands only the comments are words.
                if code:
                    joined = re.sub(r"(>)(# [^<]+)(<)", lambda m: m[1] + html.escape(self.say(html.unescape(m[2])), quote=False) + m[3], joined)
                out.append(joined if code else self.run(joined))
                inline.clear()
        for t in TOKEN.findall(text):
            name, closing = tag(t)
            if inside:
                out.append(t)
                if closing and name == inside:
                    inside = None
            elif name in SKIP and not closing:
                flush(); out.append(self.attributes(t)); inside = name
            elif name is None and not t.startswith("<!--") or name in INLINE:
                inline.append(self.attributes(t) if name else t)
            else:
                flush()
                if name == "pre" or 'id="gate-lines"' in t:
                    code = None if closing else name
                elif code == "div" and name == "div" and closing:
                    code = None
                out.append(self.attributes(t))
        flush()
        return "".join(out)

    def whole(self, text):
        head, rest = text.split("<body>", 1)
        markup, mark, script = rest.partition("<script>")
        head = re.sub(r"<title>(.*?)</title>", lambda m: f"<title>{self.say(m[1])}</title>", head)
        head = re.sub(r'(<meta (?:name="description"|property="og:(?:title|description|image:alt)") content=")([^"]*)', lambda m: m[1] + html.escape(self.say(html.unescape(m[2])), quote=True), head)
        markup = self.body(markup)
        script = MARKED.sub(lambda m: "T(" + json.dumps(self.say(json.loads(m[1])), ensure_ascii=False).replace("</", "<\\/") + ")", script)
        return head + "<body>" + markup + mark + script


# ---------------------------------------------------------------- Markdown

FENCE = re.compile(r"^(\s*)(`{3,}|~{3,})")
ITEM = re.compile(r"^(\s*(?:[-*+]|\d+[.)])\s+)(.*)$")
HEAD = re.compile(r"^(#{1,6}\s+)(.*?)\s*$")
ROW = re.compile(r"^(\s*)(\|.*\|)\s*$")
RULE = re.compile(r"^\s*\|[\s:|-]+\|\s*$")
SPAN = re.compile(r"(`+)(.+?)\1")


def pieces(text):
    """A Markdown text as pieces: ("keep", raw), ("html", raw) or ("text", raw, before, words).

    A text is one heading, paragraph, list item or table row; `before` is its
    mark (#, -, 1., the indentation). Code is kept."""
    out, lines, i, listed = [], text.split("\n"), 0, False
    starts = lambda l: FENCE.match(l) or HEAD.match(l) or ROW.match(l) or ITEM.match(l) or l.startswith("<")
    while i < len(lines):
        line = lines[i]
        m = FENCE.match(line)
        if m:
            end = re.compile(r"^\s*" + re.escape(m.group(2)[0]) + "{" + str(len(m.group(2))) + r",}\s*$")
            j = i + 1
            while j < len(lines) and not end.match(lines[j]):
                j += 1
            out.append(("keep", "\n".join(lines[i:j + 1]))); i = j + 1
        elif not line.strip():
            out.append(("keep", line)); i += 1
        elif line.startswith("<"):
            j = i
            while j < len(lines) and lines[j].strip():
                j += 1
            out.append(("html", "\n".join(lines[i:j]))); i = j; listed = False
        elif re.match(r"^( {4,}|\t)\S", line) and not listed and (i == 0 or not lines[i - 1].strip()):
            j = i
            while j < len(lines) and (re.match(r"^( {4,}|\t)", lines[j]) or (not lines[j].strip() and j + 1 < len(lines) and re.match(r"^( {4,}|\t)\S", lines[j + 1]))):
                j += 1
            out.append(("keep", "\n".join(lines[i:j]))); i = j
        elif HEAD.match(line):
            m = HEAD.match(line)
            out.append(("text", line, m.group(1), m.group(2))); i += 1; listed = False
        elif RULE.match(line):
            out.append(("keep", line)); i += 1
        elif ROW.match(line):
            m = ROW.match(line)
            out.append(("text", line, m.group(1), m.group(2))); i += 1
        else:
            m = ITEM.match(line)
            before = m.group(1) if m else re.match(r"\s*", line).group()
            words = [m.group(2) if m else line.strip()]
            j = i + 1
            while j < len(lines) and lines[j].strip() and not starts(lines[j]):
                words.append(lines[j].strip()); j += 1
            listed = bool(m) or (listed and line.startswith(" "))
            out.append(("text", "\n".join(lines[i:j]), before, " ".join(words))); i = j
    return out


def wordless(text):
    """Nothing to translate: only code, addresses, figures or signs."""
    text = SPAN.sub("", text)
    text = re.sub(r"\]\([^)]*\)|<[^>]+>|&\w+;|https?://\S+", "", text)
    return not re.search(r"[A-Za-z]{2}", text)


class Markdown:
    """Walks a Markdown document and passes each of its texts through `say`."""

    def __init__(self, say):
        self.say = say

    def attribute(self, m):
        value = html.unescape(m.group(2))
        if wordless(value) or value == "capsule":
            return m.group()
        return f'{m.group(1)}="{html.escape(self.say(value), quote=True)}"'

    def whole(self, text):
        out = []
        for kind, raw, *rest in pieces(text):
            if kind == "html":
                raw = ATTRIBUTE.sub(self.attribute, raw)
            elif kind == "text" and not wordless(rest[1]):
                said = self.say(rest[1])
                if said != rest[1]:
                    raw = rest[0] + said
            out.append(raw)
        return "\n".join(out)


def document(src, text=None):
    """A Markdown file of the repository as the site shows it: its front matter, and its text. `text` is given when it is not the file as it stands."""
    text, meta = open(os.path.join(ROOT, src)).read() if text is None else text, {}
    m = re.match(r"---\n(.*?)\n---\n", text, flags=re.S)
    if m:
        meta, text = dict(line.split(": ", 1) for line in m.group(1).splitlines()), text[m.end():]
    if src == "README.md":
        # On GitHub the README opens the repository; here it is one chapter among others.
        text = re.sub(r"\A# capsule\n", "# Design reference\n", text)
        # The site loads nothing from other servers (PRIVACY.md): the badges are GitHub's, shields.io's and Product Hunt's.
        text = re.sub(r"\n(?:\[!\[[^\n]*\n)+", "\n", text, count=1)
        text = re.sub(r"\n<a href=\"https://www\.producthunt\.com[^\n]*\n", "\n", text)
        text = re.sub(r"\n<a href=\"https://www\.buymeacoffee\.com[^\n]*\n", "\n", text)
        text = text.replace("This README is the design reference.", "This page is the design reference.")
        # The page has its own language menu, which stays on the same page; the README's row leads to the READMEs.
        text = re.sub(r"\n\*\*English\*\* · \[[^\n]*\n", "\n", text)
    return meta, text


def name_of(url):
    return url.rsplit("/", 1)[-1]


def documents():
    """The Markdown documents that are translated: what they are called here, and their file."""
    return [(name_of(url), src) for src, url, *_ in DOCS if url not in ENGLISH_ONLY] + [(t, f"tools/site/pages/{t}.md") for t in TOPICS]


# The addresses that exist in every language.
TRANSLATED = {"/", "/docs/", "/demo/", "/doctor/"} | {f"/{url}/" for _, url, *_ in DOCS if url not in ENGLISH_ONLY} | {f"/{t}/" for t in TOPICS}


def localise(page, code):
    """Links to pages that exist in this language lead to them."""
    def one(m):
        return f'href="/{code}{m.group(1)}{m.group(2) or ""}"' if m.group(1) in TRANSLATED else m.group()
    return re.sub(r'href="(/[^"#?]*)([#?][^"]*)?"', one, page)


# ---------------------------------------------------------------- the texts and their pairs

def read(*path):
    return open(os.path.join(ROOT, *path)).read()


def page_texts(page):
    found = {}
    Page(lambda t: found.setdefault(t, t)).whole(re.sub(MENU, "", page, flags=re.S))
    return list(found)


def tools(say):
    """The header's tools, saying what they say in a language."""
    return Page(say).body(TOOLS)


def site_texts():
    """The words of the frame: the notices, what build.py and this file say, the names of the documents, the 404 page."""
    found = dict.fromkeys(NOTICE)
    for file in ("build.py", "i18n.py"):
        for m in re.finditer(r'\bsay\(\s*("(?:[^"\\]|\\.)*")', read("tools", "site", file)):
            found.setdefault(ast.literal_eval(m.group(1)))
    for m in re.finditer(r"\[\[(.+?)\]\]", read("tools", "site", "build.py")):
        found.setdefault(m.group(1))
    for _, url, name, title, description in DOCS:
        found.setdefault(name)
        if url not in ENGLISH_ONLY or url in MENU_DOCS:
            found.setdefault(description)
        if url not in ENGLISH_ONLY:
            found.setdefault(title)
    for t in page_texts(read("site", "404.html")):
        found.setdefault(t)
    tools(lambda t: found.setdefault(t, t) or t)
    return list(found)


def sources():
    """Every English text, by where it is from."""
    out = {"home": page_texts(read("site", "index.html")), "site": site_texts(), "demo": page_texts(read("site", "demo", "index.html")),
           "doctor": page_texts(read("site", "doctor", "index.html"))}
    for what, src in documents():
        meta, text = document(src)
        found = dict.fromkeys(meta.values())
        Markdown(lambda t: found.setdefault(t, t) or t).whole(text)
        out[what] = list(found)
    return out


PAGES = ("home", "site", "demo", "doctor")  # texts from pages, with numbered tags; the rest is Markdown


def store(code, what):
    return os.path.join(HERE, code, what + ".json")


def load(code, what="home"):
    try:
        return json.load(open(store(code, what)))
    except FileNotFoundError:
        return {"reviewed": "", "texts": {}}


def speaker(code, *whats):
    """Says a text in a language, from the first of these stores that has it; in English if none has."""
    pairs = {}
    for what in reversed(whats or ("home",)):
        pairs.update(load(code, what)["texts"])
    return lambda t: pairs.get(t, t)


def elsewhere(code, what):
    """The pairs a source may borrow: a text that the frame or the project page already has is not translated twice."""
    return {} if what == "home" else {**load(code, "home")["texts"], **({} if what == "site" else load(code, "site")["texts"])}


def figures(text):
    text = re.sub(r"</?\d>|(?<=\d)[.,\s](?=\d{3}\b)", "", text)
    return sorted(re.findall(r"\d+(?:\.\d+)*", re.sub(r"(?<=\d),(?=\d)", ".", text)))


def fits(what, t, said):
    """What is wrong with a translation, if anything: what a reader types or checks must not change."""
    if what in PAGES:
        shape = lambda x: sorted(re.findall(r"</?\w+>|\{\w\}", x))
        problems = []
        if shape(t) != shape(said):
            problems.append("the tags differ")
        if t.startswith("# ") and not said.startswith("# "):
            problems.append("a comment must start with #")
        if set(re.findall(r"<code>.*?</code>", t)) != set(re.findall(r"<code>.*?</code>", said)):
            problems.append("a command or name was changed")
        if figures(t) != figures(said):
            problems.append("the figures differ")
        return problems
    problems = []
    spans = lambda x: sorted(m.group(2) for m in SPAN.finditer(x))
    if spans(t) != spans(said):
        problems.append("a command or name in `code` was changed")
    links = lambda x: sorted(re.findall(r"\]\(([^)]*)\)", x))
    if links(t) != links(said):
        problems.append("the address of a link was changed")
    tags = lambda x: sorted(re.findall(r"<[^>]+>", SPAN.sub("", x)))
    if tags(t) != tags(said):
        problems.append("the tags differ")
    bare = lambda x: re.sub(r"\]\([^)]*\)|<[^>]+>", "", SPAN.sub("", x))
    if figures(bare(t)) != figures(bare(said)):
        problems.append("the figures differ")
    cells = lambda x: len(re.findall(r"(?<!\\)\|", SPAN.sub("", x)))
    if t.startswith("|") and (not said.startswith("|") or not said.endswith("|") or cells(t) != cells(said)):
        problems.append("the row has other cells")
    if "\n" in said or said != said.strip():
        problems.append("more than one line, or spaces around it")
    if bare(said).count("**") % 2 or bare(t).count("**") != bare(said).count("**"):
        problems.append("the bold marks differ")
    return problems


def numbered(texts):
    return "".join(f"@@ {i}\n{t}\n" for i, t in texts)


def take(code, what, path):
    """Stores translations written under the numbers `texts` gives; = stands for a text that stays as it is."""
    english = sources()[what]
    data, bad = load(code, what), 0
    for block in re.split(r"^@@ ", open(path).read(), flags=re.M)[1:]:
        number, _, said = block.partition("\n")
        t, said = english[int(number) - 1], said.strip()
        said = t if said == "=" else said
        problems = fits(what, t, said)
        if problems:
            bad += 1
            print(f"{code} {what} {number}: {'; '.join(problems)}\n    {t}\n    {said}")
        else:
            data["texts"][t] = said
    data["texts"] = {t: data["texts"][t] for t in english if t in data["texts"]}
    write(store(code, what), json.dumps(data, ensure_ascii=False, indent=1) + "\n")
    print(f"{code} {what}: {len(data['texts'])} of {len(english)} texts, {bad} refused")
    return 1 if bad else 0


# ---------------------------------------------------------------- the pages

def notice(say, code, what, english):
    """What every translated page says of itself, with the way to the English page."""
    said = [say(NOTICE[0])]
    if not load(code, what)["reviewed"]:
        said.append(say(NOTICE[1]).replace("<1>", f'<a href="{REPO}/blob/main/tools/site/i18n/{code}/{what}.json">').replace("</1>", "</a>"))
    said.append(say(NOTICE[2]).replace("<1>", f'<a href="{english}" lang="en" hreflang="en">').replace("</1>", "</a>"))
    return ("" if code == "zh" else " ").join(said)


GLOBE = '<svg viewBox="0 0 16 16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.2"><circle cx="8" cy="8" r="6.4"/><path d="M1.6 8h12.8M8 1.6c2 1.9 2.9 4 2.9 6.4S10 12.5 8 14.4C6 12.5 5.1 10.4 5.1 8S6 3.5 8 1.6z"/></svg>'
CHEVRON = '<svg class="chev" viewBox="0 0 10 10" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2 3.75 5 6.75 8 3.75"/></svg>'
MENU = r'    <details class="langs">.*?</details>\n'


def menu(current, label, path=""):
    """The language toggle in the header: a button with the current language, and the list it opens.

    `path` is the page's address in English, without the first slash. A page
    that is in English only sends the other languages to their documentation."""
    there = path if "/" + path in TRANSLATED else "docs/"
    items = [("", "en", "English")] + [(c, t, n) for c, t, n, _ in LANGUAGES]
    here = next((t, n) for c, t, n in items if c == current)
    rows = "".join(f'        <li><a href="/{c + "/" + there if c else path}" lang="{t}" hreflang="{t}"{" aria-current=" + chr(34) + "page" + chr(34) if c == current else ""}>{name}</a></li>\n' for c, t, name in items)
    return (f'    <details class="langs">\n      <summary>{GLOBE}<span class="sr">{html.escape(label)}:</span> <span lang="{here[0]}">{here[1]}</span>{CHEVRON}</summary>\n'
            f'      <ul>\n{rows}      </ul>\n    </details>\n')


LENS = '<svg viewBox="0 0 16 16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><circle cx="7" cy="7" r="4.6"/><path d="m10.6 10.6 3.4 3.4"/></svg>'
# The colours as the system has them, light, dark.
ICONS = ('<svg class="i-system" viewBox="0 0 16 16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.3"><circle cx="8" cy="8" r="5.6"/><path d="M8 2.4a5.6 5.6 0 0 0 0 11.2z" fill="currentColor"/></svg>'
         '<svg class="i-light" viewBox="0 0 16 16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"><circle cx="8" cy="8" r="2.9"/><path d="M8 1.5v1.6M8 12.9v1.6M1.5 8h1.6M12.9 8h1.6M3.4 3.4l1.1 1.1M11.5 11.5l1.1 1.1M3.4 12.6l1.1-1.1M11.5 4.5l1.1-1.1"/></svg>'
         '<svg class="i-dark" viewBox="0 0 16 16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round"><path d="M13.4 9.6A5.6 5.6 0 0 1 6.4 2.6a5.6 5.6 0 1 0 7 7z"/></svg>')
# In every header, before the languages: the search and the choice of light or dark. site/site.js shows and runs them;
# the words it says are here, where they are translated with the rest of the page.
TOOLS = f"""    <div class="tools" hidden>
      <button type="button" class="find" aria-haspopup="dialog" aria-label="Search">{LENS}<span class="word">Search</span><kbd aria-hidden="true">/</kbd></button>
      <button type="button" class="theme" data-mode="system" aria-label="Colours: as the system">{ICONS}</button>
      <div hidden data-say="system" aria-label="Colours: as the system"></div>
      <div hidden data-say="light" aria-label="Colours: light"></div>
      <div hidden data-say="dark" aria-label="Colours: dark"></div>
      <div hidden data-say="copy" aria-label="Copy"></div>
      <div hidden data-say="copied" aria-label="Copied"></div>
      <dialog class="search" aria-label="Search">
        <form role="search">{LENS}<input type="search" role="combobox" aria-expanded="false" aria-controls="found" aria-autocomplete="list" aria-label="Search the documentation" autocomplete="off" autocapitalize="off" spellcheck="false"><button type="button" class="close" aria-label="Close">Esc</button></form>
        <p class="hint">Type a command, an option or a word. The arrow keys move, Enter opens.</p>
        <p class="meant" role="status" hidden>Showing results for <b></b></p>
        <ul id="found" role="listbox" aria-label="Results" hidden></ul>
        <p class="none" role="status" hidden>Nothing found for <b></b></p>
        <p class="failed" role="status" hidden>The search could not be loaded.</p>
      </dialog>
    </div>
"""
# In every head, last: the reader's choice of light or dark before anything is drawn, then what the pages share.
SHARED = ("""<script>try { var t = localStorage.getItem("capsule-theme"); if (t === "light" || t === "dark") document.documentElement.dataset.theme = t; } catch (e) {}</script>\n"""
        """<link rel="stylesheet" href="/site.css">\n<script src="/site.js" defer></script>\n""")

# The few lines that close the toggle on Escape and on a click elsewhere, for pages with no script of their own.
TOGGLE = ('<script>(function () { var l = document.querySelector(".langs"); if (!l) return; '
          'document.addEventListener("click", function (e) { if (!l.contains(e.target)) l.open = false; }); '
          'document.addEventListener("keydown", function (e) { if (e.key === "Escape" && l.open) { l.open = false; l.querySelector("summary").focus(); } }); })();</script>')


def alternates(path=""):
    """For search engines: the same page in each language. Empty for a page that is in English only."""
    if "/" + path not in TRANSLATED:
        return ""
    rows = [f'<link rel="alternate" hreflang="en" href="{BASE}/{path}">'] + [f'<link rel="alternate" hreflang="{t}" href="{BASE}/{c}/{path}">' for c, t, *_ in LANGUAGES]
    return "\n".join(rows + [f'<link rel="alternate" hreflang="x-default" href="{BASE}/{path}">']) + "\n"


def plain(text):
    return html.unescape(re.sub(r"<[^>]+>", "", text))


def translated(page, code, lang, what, path):
    """A page of the site in a language: its texts, its own address, links that stay in the language, the toggle and the notice."""
    say, frame = speaker(code, what, "site", "home"), speaker(code, "site", "home")
    page = re.sub(MENU, "<!-- languages -->", page, flags=re.S)
    page = Page(say).whole(page)
    # Addresses written from where the English page is: from the root of the site.
    folder = "/" + posixpath.dirname(path)
    def rooted(m):
        target, mark, rest = re.match(r"([^#?]*)([#?]?)(.*)", m.group(2)).groups()
        where = posixpath.normpath(posixpath.join(folder, target))
        return f'{m.group(1)}="{where}{"/" if target.endswith("/") and where != "/" else ""}{mark}{rest}"'
    page = re.sub(r'\b(href|src|poster)="(?!/|#|[a-z]+:)([^"]*)"', rooted, page)
    page = localise(page, code)
    page = page.replace("<!-- languages -->", menu(code, frame("Language"), path))
    page = page.replace("  </header>\n", f'  </header>\n  <p class="translated">{notice(frame, code, what, "/" + path)}</p>\n', 1)
    page = page.replace('<html lang="en">', f'<html lang="{lang}">', 1)
    page = page.replace(f'<link rel="canonical" href="{BASE}/{path}">', f'<link rel="canonical" href="{BASE}/{code}/{path}">')
    page = page.replace(f'<meta property="og:url" content="{BASE}/{path}">', f'<meta property="og:url" content="{BASE}/{code}/{path}">')
    return page


def build_page(code, lang, comma):
    """The project page."""
    page = translated(read("site", "index.html"), code, lang, "home", "")
    page = re.sub(r"(\d),(\d{3}) µs", lambda m: m[1] + comma + m[2] + " µs", page)
    # What search engines read: the questions as translated, and the page in its language.
    description = re.search(r'<meta name="description" content="([^"]*)"', page).group(1)
    qs = re.search(r'<div class="qs">(.*?)</section>', page, re.S).group(1)
    ld = [{"@context": "https://schema.org", "@type": "WebPage", "name": plain(re.search(r"<title>(.*?)</title>", page)[1]), "url": f"{BASE}/{code}/", "description": html.unescape(description), "inLanguage": lang,
           "isPartOf": {"@type": "WebSite", "name": "capsule", "url": BASE + "/"},
           "about": {"@type": "SoftwareApplication", "name": "capsule", "operatingSystem": "Linux", "applicationCategory": "DeveloperApplication", "url": BASE + "/"}},
          {"@context": "https://schema.org", "@type": "FAQPage", "inLanguage": lang, "mainEntity": [
              {"@type": "Question", "name": plain(q), "acceptedAnswer": {"@type": "Answer", "text": plain(a)}} for q, a in re.findall(r"<h3>(.*?)</h3><p>(.*?)</p>", qs, re.S)]}]
    page = re.sub(r'(<script type="application/ld\+json">.*?</script>\n)+', lambda _: f'<script type="application/ld+json">{json.dumps(ld, ensure_ascii=False).replace("</", "<" + chr(92) + "/")}</script>\n', page, count=1, flags=re.S)
    return page


def markdown(text):
    """The few tags the page uses inside a text, as Markdown."""
    text = re.sub(r"<code[^>]*>(.*?)</code>", r"`\1`", text)
    text = re.sub(r"<b>(.*?)</b>", r"**\1**", text)
    text = re.sub(r"</?(em|s|small|span)[^>]*>", "", text)
    def link(m):
        href = m[1]
        if href.startswith("#"):
            return m[2]
        if not re.match(r"[a-z]+:", href):
            href = BASE + "/" + href.lstrip("/")
        return f"[{m[2]}]({href})"
    text = re.sub(r'<a [^>]*?href="([^"]*)"[^>]*>(.*?)</a>', link, text)
    return html.unescape(re.sub(r"\s+", " ", text)).strip()


def readme(code):
    """A README made of the translated page: what it is, why, what it is not, the first run."""
    say = speaker(code, "site", "home")
    page = build_page(code, code, "")
    def inner(pattern, where=page):
        return re.findall(pattern, where, re.S)
    def section(key):
        return re.search(rf'<section[^>]*aria-labelledby="{key}">(.*?)</section>', page, re.S).group(1)
    def h2(key):
        return "## " + markdown(inner(r"<h2[^>]*>(.*?)</h2>", section(key))[0])
    def sub(key):
        return markdown(inner(r'<p class="sub">(.*?)</p>', section(key))[0])
    def lists(key):
        out = []
        for title, _, items in inner(r'<h3>(.*?)</h3>\s*<p class="lead">(.*?)</p>\s*<ul>(.*?)</ul>', section(key)):
            out += ["### " + markdown(title), "\n".join("- " + markdown(i) for i in inner(r"<li>(.*?)</li>", items))]
        return out
    names = " · ".join(["[English](../../README.md)"] + [f"**{n}**" if c == code else f"[{n}](README.{c}.md)" for c, _, n, _ in LANGUAGES])
    def more(key):
        """The link under a section of the page that leads to the page with the rest of it."""
        address, text = inner(r'<p class="more"><a href="([^"]+)">(.*?)</a></p>', section(key))[0]
        return f"[{markdown(text)}]({BASE}{address})"
    commands = html.unescape(re.sub(r"<[^>]+>", "", inner(r'<pre class="start" id="start-cmds">(.*?)</pre>')[0]))
    start = section("h-start")
    parts = ["<!-- Made by tools/site/i18n.py from tools/site/i18n/" + code + "/: change the text there. -->",
             "# capsule", names, "> " + markdown(notice(say, code, "home", BASE + "/")),
             "**" + markdown(inner(r"<h1>(.*?)</h1>")[0]) + "**", markdown(inner(r'<p class="lede">(.*?)</p>')[0]),
             "```sh\ncurl -fsSL https://runcapsule.io/install.sh | sudo sh\n```", f"[{BASE.split('//')[1]}/{code}]({BASE}/{code}/)",
             h2("h-choose"), sub("h-choose"), *lists("h-choose"), markdown(inner(r'<p class="note">(.*?)</p>', section("h-choose"))[0]),
             h2("h-why"), sub("h-why"), more("h-why"),
             h2("h-start"), sub("h-start"), "```sh\n" + commands + "\n```", markdown(inner(r'<p class="note">(.*?)</p>', start)[-1]),
             h2("h-qs")]
    for q, a in inner(r"<h3>(.*?)</h3><p>(.*?)</p>", section("h-qs")):
        parts += ["### " + markdown(q), markdown(a)]
    parts.append(more("h-qs"))
    listed = [(name, url) for _, url, name, *_ in DOCS if url in MENU_DOCS or url == "security"]
    parts += ["## " + say("Documentation"),
              "\n".join(f"- [{say(name)}]({BASE}/{url}/) (English)" if url in ENGLISH_ONLY else f"- [{say(name)}]({BASE}/{code}/{url}/)" for name, url in listed)]
    return "\n\n".join(parts) + "\n"


def write(path, text):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w") as f:
        f.write(text)


def build():
    """Writes the pages that are pages already (the project page, the demos, the 404 page) and the READMEs.

    Returns, for the sitemap, each address with the files it is made of."""
    made = []
    for code, lang, _, comma in LANGUAGES:
        write(os.path.join(ROOT, "site", code, "index.html"), build_page(code, lang, comma))
        for what in ("demo", "doctor"):
            write(os.path.join(ROOT, "site", code, what, "index.html"), translated(read("site", what, "index.html"), code, lang, what, what + "/"))
        missing = localise(Page(speaker(code, "site", "home")).whole(read("site", "404.html")), code)
        write(os.path.join(ROOT, "site", code, "404.html"), missing.replace('<html lang="en">', f'<html lang="{lang}">', 1))
        write(os.path.join(ROOT, "docs", "i18n", f"README.{code}.md"), readme(code))
        made += [(f"{code}/", ["site/index.html", f"tools/site/i18n/{code}/home.json"]), (f"{code}/demo/", ["site/demo/index.html", f"tools/site/i18n/{code}/demo.json"]),
                 (f"{code}/doctor/", ["site/doctor/index.html", f"tools/site/i18n/{code}/doctor.json"])]
    return made


def check():
    """Broken translations and READMEs out of step fail; a translation that is behind is only named."""
    wrong, behind, now = [], [], sources()
    for file, path in (("site/index.html", ""), ("site/demo/index.html", "demo/"), ("site/doctor/index.html", "doctor/")):
        page = read(file)
        if menu("", "Language", path) not in page or alternates(path) not in page:
            wrong.append(f"{file}: its language toggle or hreflang links are not those of LANGUAGES")
    for file in ("site/index.html", "site/demo/index.html", "site/doctor/index.html", "site/404.html"):
        page = read(file)
        if TOOLS not in page or SHARED + "</head>" not in page:
            wrong.append(f"{file}: its head or its header has not the lines of SHARED and TOOLS in i18n.py")
    codes = "|".join(c for c, *_ in LANGUAGES)
    if f"/^\\/({codes})\\//" not in read("site", "404.html"):
        wrong.append("site/404.html: the languages in its script are not those of LANGUAGES")
    for code, *_ in LANGUAGES:
        for what, texts in now.items():
            pairs, shared = load(code, what)["texts"], elsewhere(code, what)
            missing = [t for t in texts if t not in pairs and t not in shared]
            gone = [t for t in pairs if t not in texts]
            if missing or gone:
                behind.append(f"{code}/{what}: {len(missing)} of {len(texts)} texts not translated, {len(gone)} no longer in the English" + "".join(f"\n    {t[:110]}" for t in (missing + gone)[:3]))
            for t, said in pairs.items():
                wrong += [f"{code}/{what}: {p}: {t}" for p in fits(what, t, said)]
        path = os.path.join(ROOT, "docs", "i18n", f"README.{code}.md")
        if not os.path.exists(path) or open(path).read() != readme(code):
            wrong.append(f"docs/i18n/README.{code}.md is not what i18n.py makes: run it")
    for line in behind:
        print("::warning::" + line.replace("\n", "%0A") if os.environ.get("GITHUB_ACTIONS") else "behind: " + line)
    for line in wrong:
        print("wrong: " + line)
    print(f"{sum(len(t) for t in now.values())} texts from {len(now)} sources in {len(LANGUAGES)} languages: {len(behind)} behind, {len(wrong)} wrong")
    return 1 if wrong else 0


if __name__ == "__main__":
    what = sys.argv[1] if len(sys.argv) > 1 else "build"
    if what == "texts":
        for name, texts in sources().items():
            if len(sys.argv) < 3 or name == sys.argv[2]:
                print(numbered(enumerate(texts, 1)), end="")
    elif what == "behind":
        code = sys.argv[2]
        for name, texts in sources().items():
            if len(sys.argv) < 4 or name == sys.argv[3]:
                pairs, shared = load(code, name)["texts"], elsewhere(code, name)
                print(numbered((i, t) for i, t in enumerate(texts, 1) if t not in pairs and t not in shared), end="")
    elif what == "take":
        sys.exit(take(*sys.argv[2:5]))
    elif what == "check":
        sys.exit(check())
    else:
        print("built", len(build()), "pages and", len(LANGUAGES), "READMEs")
