#!/usr/bin/env python3
"""The project page and the README in other languages.

    python3 tools/site/i18n.py            # build site/<language>/ and docs/i18n/
    python3 tools/site/i18n.py check      # what CI runs: is everything in step?
    python3 tools/site/i18n.py texts      # print the English texts, in order

site/index.html is the source. Each of its texts is looked up in
tools/site/i18n/<language>.json, which pairs the English with its translation,
and the same pairs make docs/i18n/README.<language>.md. A text that changed in
English has no pair any more: the page shows it in English until it is
translated again, and `check` names it. So a translation can be behind, but
it cannot go on saying what the English page no longer says.

In a pair, a tag with attributes is written as a number, <1>like this</1>:
the links and styles come from the English page. {v} is the version.

What capsule prints, its commands and the names of algorithms stay in English.
Needs nothing but Python.
"""
import html, json, os, re, sys

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
HERE = os.path.join(ROOT, "tools", "site", "i18n")
BASE = "https://runcapsule.io"
REPO = "https://github.com/efops/capsule"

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
    ("ar", "ar", "العربية", ","),
]
RIGHT_TO_LEFT = {"ar"}
INLINE = {"a", "b", "em", "code", "s", "small", "span"}
SKIP = {"style", "script", "svg", "textarea"}
# Names, commands and figures: the same in every language.
KEEP = re.compile(r"(capsule|capsule seal|GitHub|dev\.key|stranger\.key|vault/[\w./]+|x86-64|arm64|[\d,.]+ µs|opened"
                  r"|(Ubuntu|Debian|Rocky Linux|Fedora|openSUSE Leap|Alpine) <small>.*</small>|(sudo|doas) .*)")
NOTICE = [
    "This is a translation. The English text is the one that counts.",
    "It has not been reviewed by a native speaker yet. <1>Corrections are welcome</1>.",
    "The documentation it links to is in English.",
    "Language",
    "Documentation, in English",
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
        markup, script = rest.split("<script>", 1)
        head = re.sub(r"<title>(.*?)</title>", lambda m: f"<title>{self.say(m[1])}</title>", head)
        head = re.sub(r'(<meta (?:name="description"|property="og:(?:title|description|image:alt)") content=")([^"]*)', lambda m: m[1] + html.escape(self.say(html.unescape(m[2])), quote=True), head)
        markup = self.body(markup)
        script = MARKED.sub(lambda m: "T(" + json.dumps(self.say(json.loads(m[1])), ensure_ascii=False).replace("</", "<\\/") + ")", script)
        return head + "<body>" + markup + "<script>" + script


def english():
    return open(os.path.join(ROOT, "site", "index.html")).read()


def texts():
    found = {}
    page = english()
    menu = re.search(MENU, page, re.S).group()
    Page(lambda t: found.setdefault(t, t)).whole(page.replace(menu, ""))
    for t in NOTICE:
        found.setdefault(t, t)
    return list(found)


def load(code):
    return json.load(open(os.path.join(HERE, code + ".json")))


def speaker(code):
    pairs = load(code)["texts"]
    return lambda t: pairs.get(t, t)


def notice(say, code):
    said = [say(NOTICE[0])]
    if not load(code)["reviewed"]:
        said.append(say(NOTICE[1]).replace("<1>", f'<a href="{REPO}/blob/main/tools/site/i18n/{code}.json">').replace("</1>", "</a>"))
    said.append(say(NOTICE[2]))
    return ("" if code == "zh" else " ").join(said)


GLOBE = '<svg viewBox="0 0 16 16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.2"><circle cx="8" cy="8" r="6.4"/><path d="M1.6 8h12.8M8 1.6c2 1.9 2.9 4 2.9 6.4S10 12.5 8 14.4C6 12.5 5.1 10.4 5.1 8S6 3.5 8 1.6z"/></svg>'
CHEVRON = '<svg class="chev" viewBox="0 0 10 10" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2 3.75 5 6.75 8 3.75"/></svg>'
MENU = r'    <details class="langs">.*?</details>\n'


def menu(current, label):
    """The language toggle in the header: a button with the current language, and the list it opens."""
    items = [("", "en", "English")] + [(c + "/", t, n) for c, t, n, _ in LANGUAGES]
    here = next((t, n) for path, t, n in items if path.rstrip("/") == current)
    rows = "".join(f'        <li><a href="/{path}" lang="{t}" hreflang="{t}"{" aria-current=" + chr(34) + "page" + chr(34) if path.rstrip("/") == current else ""}>{name}</a></li>\n' for path, t, name in items)
    return (f'    <details class="langs">\n      <summary>{GLOBE}<span class="sr">{html.escape(label)}:</span> <span lang="{here[0]}">{here[1]}</span>{CHEVRON}</summary>\n'
            f'      <ul>\n{rows}      </ul>\n    </details>\n')


def alternates():
    rows = [f'<link rel="alternate" hreflang="en" href="{BASE}/">'] + [f'<link rel="alternate" hreflang="{t}" href="{BASE}/{c}/">' for c, t, *_ in LANGUAGES]
    return "\n".join(rows + [f'<link rel="alternate" hreflang="x-default" href="{BASE}/">']) + "\n"


def plain(text):
    return html.unescape(re.sub(r"<[^>]+>", "", text))


def build_page(code, lang, comma):
    say = speaker(code)
    page = english()
    page = re.sub(MENU, "<!-- languages -->", page, flags=re.S)
    page = Page(say).whole(page)
    page = page.replace("<!-- languages -->", menu(code, say("Language")))
    page = page.replace("  </header>\n", f'  </header>\n  <p class="translated">{notice(say, code)}</p>\n', 1)
    page = page.replace('<html lang="en">', f'<html lang="{lang}"' + (' dir="rtl">' if code in RIGHT_TO_LEFT else ">"), 1)
    page = page.replace(f'<link rel="canonical" href="{BASE}/">', f'<link rel="canonical" href="{BASE}/{code}/">')
    page = page.replace(f'<meta property="og:url" content="{BASE}/">', f'<meta property="og:url" content="{BASE}/{code}/">')
    page = re.sub(r'\b(href|src)="(?!/|#|[a-z]+:)', r'\1="/', page)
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
    say = speaker(code)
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
    rows = [[markdown(c) for c in inner(r"<t[hd][^>]*>(.*?)</t[hd]>", r)] for r in inner(r"<tr>(.*?)</tr>", section("h-why"))]
    rows[0][0] = ""
    table = "\n".join("| " + " | ".join(r) + " |" for r in [rows[0], ["---"] * 4] + rows[1:])
    commands = html.unescape(re.sub(r"<[^>]+>", "", inner(r'<pre class="start" id="start-cmds">(.*?)</pre>')[0]))
    start = section("h-start")
    parts = ["<!-- Made by tools/site/i18n.py from tools/site/i18n/" + code + ".json: change the text there. -->",
             "# capsule", names, "> " + markdown(notice(say, code)),
             "**" + markdown(inner(r"<h1>(.*?)</h1>")[0]) + "**", markdown(inner(r'<p class="lede">(.*?)</p>')[0]),
             "```sh\ncurl -fsSL https://runcapsule.io/install.sh | sudo sh\n```", f"[{BASE.split('//')[1]}/{code}]({BASE}/{code}/)",
             h2("h-choose"), sub("h-choose"), *lists("h-choose"), markdown(inner(r'<p class="note">(.*?)</p>', section("h-choose"))[0]),
             h2("h-why"), sub("h-why"), table, markdown(inner(r'<p class="note">(.*?)</p>', section("h-why"))[0]),
             h2("h-start"), sub("h-start"), "```sh\n" + commands + "\n```", markdown(inner(r'<p class="note">(.*?)</p>', start)[-1]),
             h2("h-qs")]
    for q, a in inner(r"<h3>(.*?)</h3><p>(.*?)</p>", section("h-qs")):
        parts += ["### " + markdown(q), markdown(a)]
    parts += ["## " + say("Documentation, in English"),
              "\n".join(f"- [{n}]({p})" for n, p in [("Guide", "../GUIDE.md"), ("Installing", "../INSTALL.md"), ("Commands", "../CLI.md"), ("Scaling", "../SCALING.md"), ("GPUs", "../GPU.md"), ("Design reference", "../../README.md"), ("The cipher", "../CIPHER.md"), ("Releases", "../RELEASING.md"), ("Security policy", "../../SECURITY.md")])]
    if code in RIGHT_TO_LEFT:
        parts[1:] = ['<div dir="rtl">', *parts[1:], "</div>"]
    return "\n\n".join(parts) + "\n"


def write(path, text):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w") as f:
        f.write(text)


def build():
    """Writes the pages; returns their folders, for the sitemap."""
    for code, lang, _, comma in LANGUAGES:
        write(os.path.join(ROOT, "site", code, "index.html"), build_page(code, lang, comma))
        write(os.path.join(ROOT, "docs", "i18n", f"README.{code}.md"), readme(code))
    return [code for code, *_ in LANGUAGES]


def check():
    """Broken translations and READMEs out of step fail; a translation that is behind is only named."""
    wrong, behind, now = [], [], texts()
    shape = lambda t: sorted(re.findall(r"</?\w+>|\{\w\}", t))
    page = english()
    if menu("", "Language") not in page or alternates() not in page:
        wrong.append("site/index.html: its language menu or hreflang links are not those of LANGUAGES")
    for code, *_ in LANGUAGES:
        pairs = load(code)["texts"]
        behind += [f"{code}: not translated: {t}" for t in now if t not in pairs]
        behind += [f"{code}: no longer in the English page: {t}" for t in pairs if t not in now]
        for t, said in pairs.items():
            if shape(t) != shape(said):
                wrong.append(f"{code}: the tags differ: {t}")
            if t.startswith("# ") and not said.startswith("# "):
                wrong.append(f"{code}: a comment must start with #: {t}")
            if set(re.findall(r"<code>.*?</code>", t)) != set(re.findall(r"<code>.*?</code>", said)):
                wrong.append(f"{code}: a command or name was changed: {t}")
            figures = lambda x: sorted(re.findall(r"\d+(?:\.\d+)*", re.sub(r"</?\d>|(?<=\d)[.,\s](?=\d{3}\b)", "", x)))
            if figures(t) != figures(said):
                wrong.append(f"{code}: the figures differ: {t}")
        path = os.path.join(ROOT, "docs", "i18n", f"README.{code}.md")
        if not os.path.exists(path) or open(path).read() != readme(code):
            wrong.append(f"docs/i18n/README.{code}.md is not what i18n.py makes: run it")
    for line in behind:
        print("::warning::" + line if os.environ.get("GITHUB_ACTIONS") else "behind: " + line)
    for line in wrong:
        print("wrong: " + line)
    print(f"{len(now)} texts in {len(LANGUAGES)} languages: {len(behind)} behind, {len(wrong)} wrong")
    return 1 if wrong else 0


if __name__ == "__main__":
    what = sys.argv[1] if len(sys.argv) > 1 else "build"
    if what == "texts":
        print("\n".join(texts()))
    elif what == "check":
        sys.exit(check())
    else:
        print("built", ", ".join(build()))
