#!/usr/bin/env python3
"""Builds the documentation pages of runcapsule.io into site/.

    pip install markdown-it-py mdit-py-plugins
    python3 tools/site/build.py          # build
    python3 tools/site/build.py check    # build, and fail if a translation renders differently from its English

The Markdown in the repository stays the source: the guide, the install guide,
the commands, the design reference (README.md), the cipher's specification
and the changelog are rendered as pages, with the pages in tools/site/pages.
Links between them become links between pages; links to anything else in the
repository go to GitHub. It also writes sitemap.xml. What it writes is not
committed (.gitignore): the Pages workflow runs it before publishing.

The chapters in VERSIONED describe the latest release, as its tag has them.
Where the main branch says something else, what it says is a second page under
/preview/, which says that it is not released yet; search engines and the
site's own search leave that one out. Without the tag at hand (a shallow
clone), every chapter is as the main branch has it.

Every page is also made in the languages of i18n.py, beside this file, under
site/<language>/, from the pairs in tools/site/i18n/<language>/. The changelog
and the release process are in English only. A text of this file that readers
see is passed to say() as it is written or, in the page's frame, stands in
double square brackets: i18n.py finds them there.
"""
import datetime, html, json, os, posixpath, re, subprocess, sys
from markdown_it import MarkdownIt
from mdit_py_plugins.anchors import anchors_plugin
import i18n
from i18n import BASE, REPO, ROOT, DOCS, TOPICS, ENGLISH_ONLY, LANGUAGES

SITE = os.path.join(ROOT, "site")
MENU = i18n.MENU_DOCS
# The chapters that describe one version of capsule: on the site they are as the latest release has them.
# Installing is not among them: it is about getting the latest release, whichever it is.
VERSIONED = ["docs/guide", "docs/scaling", "docs/gpu", "docs/agent", "docs/cli", "docs/design", "docs/cipher"]
PREVIEW = "preview/"
STATIC = [("", "site/index.html"), ("demo/", "site/demo/index.html"), ("doctor/", "site/doctor/index.html")]  # pages that are files in site/ already


def slug(text):
    """GitHub's rule for a heading's anchor, so links written for GitHub still land."""
    text = re.sub(r"[^\w\- ]", "", text.strip().lower(), flags=re.UNICODE)
    return text.replace(" ", "-")


def changed(*paths):
    """The day the latest of these files last changed, from git; today if git cannot say."""
    days = []
    for path in paths:
        try:
            out = subprocess.run(["git", "log", "-1", "--format=%cs", "--", path], cwd=ROOT, capture_output=True, text=True).stdout.strip()
        except OSError:
            out = ""
        days.append(out or datetime.date.today().isoformat())
    return max(days) if days else datetime.date.today().isoformat()


md = MarkdownIt("commonmark", {"html": True}).enable("table").enable("strikethrough").use(anchors_plugin, min_level=2, max_level=4, slug_func=slug)
where = {src: "/" + url + "/" for src, url, *_ in DOCS}
where.update({f"docs/i18n/README.{code}.md": f"/{code}/" for code, *_ in LANGUAGES})


def relink(target, source):
    """Where a link or picture written in a repository file points on the site."""
    if re.match(r"^[a-z][a-z0-9+.-]*:", target) or target.startswith(("#", "/", "//")):
        return target
    path, _, anchor = target.partition("#")
    path = posixpath.normpath(posixpath.join(posixpath.dirname(source), path)) if path else source
    tail = "#" + anchor if anchor else ""
    if path in where:
        return where[path] + tail
    if path == "site" or path.startswith("site/"):
        return "/" + path[5:] + tail
    if path.startswith("demo/") and os.path.exists(os.path.join(SITE, path)):
        return "/" + path + tail
    kind = "tree" if os.path.isdir(os.path.join(ROOT, path)) else "blob"
    return f"{REPO}/{kind}/main/{path}{tail}"


def render(text, source, say=lambda t: t):
    body = md.render(text)
    body = re.sub(r'(<(?:a|img)\b[^>]*?\b(?:href|src)=")([^"]*)(")', lambda m: m.group(1) + html.escape(relink(html.unescape(m.group(2)), source), quote=True) + m.group(3), body)
    label = html.escape(say("Table: scroll sideways on a narrow screen"), quote=True)
    body = body.replace("<table>", f'<div class="tablewrap" tabindex="0" role="group" aria-label="{label}"><table>').replace("</table>", "</table></div>")
    body = re.sub(r"<th>", '<th scope="col">', body)
    return body


HEADING = re.compile(r'<(h[2-4]) id="[^"]*"')


def at(tag, path):
    """A file as a tag has it; None where the tag or the file is not at hand."""
    try:
        got = subprocess.run(["git", "show", f"refs/tags/{tag}:{path}"], cwd=ROOT, capture_output=True, text=True)
    except OSError:
        return None
    return got.stdout if got.returncode == 0 else None


def speaker_at(tag, code, what):
    """Says a document's texts in a language as the tag's translation has them."""
    pairs = {**i18n.load(code, "home")["texts"], **i18n.load(code, "site")["texts"]}
    raw = at(tag, f"tools/site/i18n/{code}/{what}.json")
    if raw:
        pairs.update(json.loads(raw)["texts"])
    return lambda t: pairs.get(t, t)


def to_preview(body, previews):
    """Links to chapters that have a preview page lead to it."""
    return re.sub(r'href="/(' + "|".join(map(re.escape, previews)) + r')/', lambda m: f'href="/{PREVIEW}{m.group(1)}/', body) if previews else body


def in_language(text, source, code, what, problems, say=None, previews=()):
    """A document rendered in a language. Its headings keep the anchors of the English, so links to them still land."""
    say = say or i18n.speaker(code, what, "site", "home")
    there = iter(HEADING.findall(render(text, source)) and re.findall(r'<h[2-4] id="([^"]*)"', render(text, source)))
    body = render(i18n.Markdown(say).whole(text), source, say)
    body = HEADING.sub(lambda m: f'<{m.group(1)} id="{next(there)}"', body)
    # A translation must render to the same things as its English: the same code, links and emphasis.
    shape = lambda t: sorted(re.findall(r"<(\w+)", md.renderInline(t)))
    for kind, raw, *rest in i18n.pieces(text):
        if kind == "text" and say(rest[1]) != rest[1] and shape(rest[1]) != shape(say(rest[1])):
            problems.append(f"{code}/{what}: renders as {shape(say(rest[1]))}, the English as {shape(rest[1])}: {say(rest[1])}")
    return i18n.localise(to_preview(body, previews), code)


def headings(body):
    return [(i, re.sub(r"<[^>]+>", "", t)) for i, t in re.findall(r'<h2 id="([^"]*)">(.*?)</h2>', body, flags=re.S)]


PAGE = """<!doctype html>
<html lang="{lang}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{title}</title>
<meta name="description" content="{description}">
<link rel="canonical" href="{base}/{address}">
{alternates}<meta name="robots" content="{robots}">
<meta property="og:title" content="{title}">
<meta property="og:description" content="{description}">
<meta property="og:type" content="article">
<meta property="og:url" content="{base}/{address}">
<meta property="og:site_name" content="capsule">
<meta property="og:image" content="{base}/art/card.png">
<meta name="twitter:card" content="summary_large_image">
<link rel="icon" href="/favicon.ico" sizes="32x32">
<link rel="icon" href="/icon.svg" type="image/svg+xml">
<link rel="apple-touch-icon" href="/apple-touch-icon.png">
<link rel="stylesheet" href="/docs.css">
<script type="application/ld+json">{ld}</script>
{feed}{head}</head>
<body>
<a class="skip" href="#main">[[Skip to the content]]</a>
<div class="wrap">
  <header class="top">
    <a class="mark" href="/" aria-label="[[capsule, the project page]]">
      <svg viewBox="0 0 32 32" aria-hidden="true"><rect x="4" y="9" width="24" height="14" rx="7" fill="var(--seal)"/><rect x="15.25" y="9" width="1.5" height="14" fill="var(--paper)"/></svg>
      <span>capsule</span>
    </a>
    <nav aria-label="[[Site]]">
      <a href="/#choose">[[Why]]</a>
      <a href="/demo/">[[Demos]]</a>
      <a href="/docs/">[[Docs]]</a>{blog}
      <a href="/#start">[[Install]]</a>
      <a href="{repo}">GitHub</a>
    </nav>
{tools}<!-- languages -->  </header>
{notice}  <div class="layout">
    <nav class="side" aria-label="[[Documentation]]">
      <p>[[Documentation]]</p>
      <ul>{menu}</ul>
      <p>[[Learn]]</p>
      <ul>{learn}</ul>
      {onpage}
    </nav>
    <main id="main" tabindex="-1">
      <p class="crumbs"><a href="/">capsule</a> <span aria-hidden="true">/</span> {crumb}</p>
{version}      <article class="doc">
{body}
      </article>
{pager}      <p class="edit">{edit}</p>
    </main>
  </div>
  <footer>
    <span>{licence}</span>
    <span><a href="{repo}/issues/new/choose">[[Report a problem]]</a> · <a href="/about/">[[About]]</a> · <a href="/contact/">[[Contact]]</a> · <a href="/companies/">[[For companies]]</a> · <a href="/accessibility/">[[Accessibility]]</a> · <a href="/privacy/">[[Privacy]]</a> · <a href="/security/">[[Security policy]]</a></span>
  </footer>
</div>
{toggle}
</body>
</html>
"""

names = {url: name for _, url, name, *_ in DOCS}

# ---------------------------------------------------------------- the blog

FEED = '<link rel="alternate" type="application/atom+xml" title="capsule blog" href="/blog/feed.xml">\n'


def posts():
    """The articles of tools/site/blog, newest first: <day>-<name>.md, with a title, a description and a date in their front matter.

    One whose front matter says `draft: yes` is not published."""
    found, folder = [], os.path.join(ROOT, "tools", "site", "blog")
    for file in sorted(os.listdir(folder) if os.path.isdir(folder) else [], reverse=True):
        m = re.fullmatch(r"(\d{4}-\d\d-\d\d)-([a-z0-9-]+)\.md", file)
        if not m:
            continue
        src = f"tools/site/blog/{file}"
        meta, text = i18n.document(src)
        if meta.get("draft", "no").strip() == "yes":
            continue
        found.append({"day": m.group(1), "name": m.group(2), "src": src, "title": meta["title"], "description": meta["description"], "text": text})
    return found


POSTS = posts()


def long_day(day):
    y, m, d = day.split("-")
    return f"{int(d)} {MONTHS[int(m) - 1]} {y}"


def blog(topics):
    """The articles, the page that lists them and their feed. Nothing where there are no articles."""
    made = []
    if not POSTS:
        return made
    entries = []
    for post in POSTS:
        when = f'<p class="when"><time datetime="{post["day"]}">{long_day(post["day"])}</time></p>\n'
        body = render(post["text"], post["src"])
        body = re.sub(r"(</h1>\n?)", lambda m: m.group(1) + when, body, count=1)
        url = f"blog/{post['name']}"
        made.append(page(url, post["title"] + " · capsule", post["description"], body, post["title"], post["src"], kind="BlogPosting", published=post["day"], topics=topics))
        content = re.sub(r"<h1>.*?</h1>\n?", "", body, count=1, flags=re.S)
        content = re.sub(r'((?:href|src)=")/(?!/)', rf"\1{BASE}/", content)
        entries.append(f"""  <entry>
    <title>{html.escape(post["title"])}</title>
    <link href="{BASE}/{url}/"/>
    <id>{BASE}/{url}/</id>
    <published>{post["day"]}T00:00:00Z</published>
    <updated>{changed(post["src"])}T00:00:00Z</updated>
    <summary>{html.escape(post["description"])}</summary>
    <content type="html">{html.escape(content)}</content>
  </entry>
""")
    cards = "".join(f'<li><a href="/blog/{p["name"]}/"><b>{html.escape(p["title"])}</b><span><time datetime="{p["day"]}">{long_day(p["day"])}</time> · {html.escape(p["description"])}</span></a></li>' for p in POSTS)
    listing = f"""<h1>Blog</h1>
<p>How capsule works and why it was made that way, a piece at a time. New articles are in the <a href="/blog/feed.xml">feed</a>.</p>
<ul class="cards posts">{cards}</ul>"""
    made.append(page("blog", "The capsule blog", "Articles on how capsule works and why: what a host checks before it runs anything, what the kernel holds, and how sealed programs scale.",
                     listing, "Blog", None, kind="Blog", topics=topics))
    with open(os.path.join(SITE, "blog", "feed.xml"), "w", encoding="utf-8") as f:
        f.write(f"""<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>capsule blog</title>
  <subtitle>How capsule works and why it was made that way.</subtitle>
  <link href="{BASE}/blog/"/>
  <link rel="self" href="{BASE}/blog/feed.xml"/>
  <id>{BASE}/blog/</id>
  <updated>{max(changed(p["src"]) for p in POSTS)}T00:00:00Z</updated>
  <author><name>Afgan Isazade</name></author>
{"".join(entries)}</feed>
""")
    return made


# ---------------------------------------------------------------- the versions

MONTHS = "January February March April May June July August September October November December".split()
HEADLINES = ["Breaking", "Security", "Added", "Changed", "Removed", "Fixed"]


def released(version):
    """The day a version was tagged, as "12 December 2026"; nothing where the tags are not at hand."""
    try:
        day = subprocess.run(["git", "log", "-1", "--format=%cs", f"refs/tags/v{version}"], cwd=ROOT, capture_output=True, text=True).stdout.strip()
    except OSError:
        day = ""
    if not re.fullmatch(r"\d{4}-\d\d-\d\d", day):
        return ""
    y, m, d = day.split("-")
    return f"{int(d)} {MONTHS[int(m) - 1]} {y}"


def versions(changelog):
    """The page of versions, as Markdown, out of the changelog: for each release its day, its summary and the headlines of what changed."""
    releases = re.split(r"^## (.+)$", changelog, flags=re.M)[1:]
    names = releases[0::2]
    # A release still in candidate says so in the first line of its section, and is not the latest.
    latest = next((n for n, text in zip(names, releases[1::2]) if re.fullmatch(r"\d+\.\d+\.\d+", n) and not text.lstrip().startswith("*In candidate")), "")
    out = ["# Versions", "",
           f"Every release of capsule, newest first, made from the [changelog](CHANGELOG.md). The latest is **{latest}**; the one-line installer and the package repositories always give the latest.", "",
           "[What a version number promises](docs/RELEASING.md#what-a-version-number-promises), [how to check a download](docs/RELEASING.md#checking-a-download) and "
           "[how to try a release candidate](docs/RELEASING.md#release-candidates) are on the page about releases.", ""]
    for name, text in zip(names, releases[1::2]):
        parts = re.split(r"^### (.+)$", text, flags=re.M)
        summary, sections = parts[0].strip(), dict(zip(parts[1::2], parts[2::2]))
        notes = f"[Full notes](CHANGELOG.md#{slug(name)})"
        if name == "Unreleased":
            out += ["## In development", "", f"Not released yet: what is on the main branch and will be in the next release. {notes}.", ""]
        else:
            day = released(name)
            # Without its tag at hand there is no day, and no saying that the release has a page.
            out += [f"## {name}", "", (f"{day} · {notes} · [Downloads]({REPO}/releases/tag/v{name})" if day else notes), ""]
        if summary:
            out += [summary, ""]
        for kind in HEADLINES:
            # A headline is what a change opens with in bold; a change without one gives its first sentence.
            lines = []
            for item in re.findall(r"^- (.+)$", sections.get(kind, ""), flags=re.M):
                bold = re.match(r"\*\*(.+?)\*\*", item)
                line = bold.group(1) if bold else re.split(r"(?<=[.:])\s", item, maxsplit=1)[0]
                lines.append("- " + line.rstrip(".:"))
            if lines:
                out += [f"**{kind}**", "", *lines, ""]
    return "\n".join(out)


# ---------------------------------------------------------------- the search

FOUND = {}  # for each language, what its search looks through: a row for every section of every page


def spoken(markup):
    """The words of a piece of a page, without its tags."""
    markup = re.sub(r"<(script|style|svg)\b.*?</\1>", " ", markup, flags=re.S)
    markup = re.sub(r"</?(?:a|b|em|code|i|s|small|span|strong|sub|sup|kbd)\b[^>]*>", "", markup)
    return re.sub(r"\s+", " ", html.unescape(re.sub(r"<[^>]+>", " ", markup))).strip()


def remember(code, address, title, body, english=False):
    """Adds a page to the search of its language, a row for each of its sections: address, page, heading, text, in English only."""
    rows = FOUND.setdefault(code, [])
    parts = re.split(r'<h([1-4])(?: id="([^"]*)")?[^>]*>(.*?)</h\1>', body, flags=re.S)
    lead = spoken(parts[0])
    if lead:
        rows.append(["/" + address, title, title, lead, int(english)])
    chapter = ""
    for i in range(1, len(parts), 4):
        level, anchor, heading, text = parts[i:i + 4]
        heading, text = spoken(heading), spoken(text)
        if level == "1":
            rows.append(["/" + address, title, title, text, int(english)])
        elif heading:
            # A section below a chapter says which chapter: the changelog has an "Added" in every release.
            chapter = heading if level == "2" else chapter
            page = title if level == "2" or not chapter else f"{title} \u203a {chapter}"
            rows.append(["/" + address + ("#" + anchor if anchor else ""), page, heading, text, int(english)])


def remember_page(code, address, file):
    """The project page and the demo page: a row for each of their sections, and one for each question answered."""
    page = open(os.path.join(SITE, address, file), encoding="utf-8").read()
    title = spoken(re.search(r"<title>(.*?)</title>", page, re.S).group(1))
    description = html.unescape(re.search(r'<meta name="description" content="([^"]*)"', page).group(1))
    rows = FOUND.setdefault(code, [])
    rows.append(["/" + address, title, title, description, 0])
    for anchor, inside in re.findall(r'<section\b[^>]*\bid="([^"]+)"[^>]*>(.*?)</section>', page, flags=re.S):
        heading = re.search(r"<h2[^>]*>(.*?)</h2>", inside, re.S)
        if not heading:
            continue
        questions = re.findall(r"<h3>(.*?)</h3><p>(.*?)</p>", inside, re.S) if 'class="qs"' in inside else []
        for q, a in questions:
            rows.append(["/" + address + "#" + anchor, title, spoken(q), spoken(a), 0])
        if not questions:
            text = spoken(re.sub(r"<(h2|pre)\b.*?</\1>", " ", inside, flags=re.S))
            rows.append(["/" + address + "#" + anchor, title, spoken(heading.group(1)), text, 0])


def write_search():
    """search.json for each language: its own pages, then the pages that are in English only."""
    english_only = [row for row in FOUND[""] if row[4]]
    for code, rows in FOUND.items():
        with open(os.path.join(SITE, code, "search.json"), "w", encoding="utf-8") as f:
            json.dump(rows + (english_only if code else []), f, ensure_ascii=False, separators=(",", ":"))


def linked(text, *addresses):
    """A text with its links: <1>…</1> is the first address, and so on."""
    for n, address in enumerate(addresses, 1):
        text = text.replace(f"<{n}>", f'<a href="{html.escape(address, quote=True)}">').replace(f"</{n}>", "</a>")
    return text


def menu(current, items, titles, say, code):
    out = []
    for url in items:
        here = ' aria-current="page"' if url == current else ""
        english = ' <small lang="en">EN</small>' if code and url in ENGLISH_ONLY else ""
        out.append(f'<li><a href="/{url}/"{here}>{html.escape(say(titles[url]))}{english}</a></li>')
    return "".join(out)


def page(url, title, description, body, crumb, source, kind="TechArticle", code="", topics=None, what=None, published=None, version=""):
    """Writes one page, in English or in the language `code`, and returns its address and the day it changed.

    `version` is what the page says about the version it describes.
    A page under /preview/ is the chapter of the same address without it, as the main branch has it."""
    preview = url.startswith(PREVIEW)
    chapter = url[len(PREVIEW):] if preview else url
    lang = next((tag for c, tag, *_ in LANGUAGES if c == code), "en")
    say = i18n.speaker(code, "site", "home") if code else (lambda t: t)
    address = (code + "/" if code else "") + url + "/"
    tops = headings(body)
    onpage = ""
    if len(tops) > 2:
        onpage = f"<p>{html.escape(say("On this page"))}</p><ul>" + "".join(f'<li><a href="#{i}">{html.escape(html.unescape(t))}</a></li>' for i, t in tops) + "</ul>"
    parts = chapter.split("/")
    inside = parts[0] in ("docs", "blog") and len(parts) > 1
    above = say("Documentation") if parts[0] == "docs" else "Blog"
    crumbs = [{"@type": "ListItem", "position": 1, "name": "capsule", "item": f"{BASE}/{code + '/' if code else ''}"}]
    if inside:
        crumbs.append({"@type": "ListItem", "position": 2, "name": above, "item": f"{BASE}/{code + '/' if code else ''}{parts[0]}/"})
    crumbs.append({"@type": "ListItem", "position": len(crumbs) + 1, "name": crumb, "item": f"{BASE}/{address}"})
    files = [source] if source else []
    if code and what:
        files.append(f"tools/site/i18n/{code}/{what}.json")
    day = changed(*files)
    ld = [{"@context": "https://schema.org", "@type": kind, "headline": title, "description": description, "url": f"{BASE}/{address}",
           "dateModified": day, "inLanguage": lang,
           "isPartOf": {"@type": "WebSite", "name": "capsule", "url": BASE + "/"},
           "about": {"@type": "SoftwareApplication", "name": "capsule", "operatingSystem": "Linux", "applicationCategory": "DeveloperApplication", "url": BASE + "/"}},
          {"@context": "https://schema.org", "@type": "BreadcrumbList", "itemListElement": crumbs}]
    if published:
        ld[0].update({"datePublished": published, "author": {"@type": "Person", "name": "Afgan Isazade"}})
    trail = html.escape(crumb) if not inside else f'<a href="/{parts[0]}/">{html.escape(above)}</a> <span aria-hidden="true">/</span> {html.escape(crumb)}'
    edit = ""
    if code and what:
        edit = linked(say("<1>This page on GitHub</1>, where it can be corrected."), f"{REPO}/blob/main/tools/site/i18n/{code}/{what}.json")
    elif source:
        edit = linked(say("<1>This page on GitHub</1>, where it can be corrected."), f"{REPO}/blob/main/{source}")
    pager = ""
    if url in MENU:
        here = MENU.index(url)
        def turn(to, rel, word):
            english = ' <small lang="en">EN</small>' if code and to in ENGLISH_ONLY else ""
            return f'<a rel="{rel}" href="/{to}/"><small>{html.escape(word)}</small><b>{html.escape(say(names[to]))}{english}</b></a>'
        before = turn(MENU[here - 1], "prev", say("Previous")) if here else "<span></span>"
        after = turn(MENU[here + 1], "next", say("Next")) if here + 1 < len(MENU) else ""
        pager = f'      <nav class="pager" aria-label="{html.escape(say("Previous and next page"), quote=True)}">{before}{after}</nav>\n'
    if not preview:  # the search finds what is released
        remember(code, address, crumb, body, english=url in ENGLISH_ONLY)
    licence = linked(say("capsule is source-available under the <1>Functional Source License</1>: free to use and change, not to resell. Each version becomes Apache 2.0 after two years."), f"{REPO}/blob/main/LICENSE")
    frame = re.sub(r"\[\[(.+?)\]\]", lambda m: html.escape(say(m.group(1)), quote=True), PAGE)
    text = frame.format(title=html.escape(title, quote=True), description=html.escape(description, quote=True), base=BASE, address=address, repo=REPO,
                        lang=lang, alternates="" if preview else i18n.alternates(url + "/"),
                        robots="noindex, follow" if preview else "index, follow, max-snippet:-1, max-image-preview:large",
                        version=f'      <p class="version">{version}</p>\n' if version else "",
                        notice=f'  <p class="translated">{i18n.notice(say, code, what, "/" + url + "/")}</p>\n' if code else "",
                        ld=json.dumps(ld, ensure_ascii=False).replace("</", "<\\/"), menu=menu(chapter, MENU, names, say, code),
                        learn=menu(chapter, TOPICS, topics, lambda t: t, code), onpage=onpage, crumb=trail, body=body, edit=edit, pager=pager, licence=licence, toggle=i18n.TOGGLE,
                        head=i18n.SHARED, tools=i18n.tools(say),
                        feed=FEED if POSTS else "", blog=f'\n      <a href="/blog/">{html.escape(say("Blog"))}</a>' if POSTS else "")
    if code:
        text = i18n.localise(text, code)
    text = text.replace("<!-- languages -->", i18n.menu(code, say("Language"), url + "/"))
    out = os.path.join(SITE, address, "index.html")
    os.makedirs(os.path.dirname(out), exist_ok=True)
    with open(out, "w") as f:
        f.write(text)
    return f"{BASE}/{address}", day


def front(say, code, topics):
    """The documentation's first page."""
    described = {url: description for _, url, _, _, description in DOCS}
    cards = "".join(f'<li><a href="/{url}/"><b>{html.escape(say(names[url]))}</b><span>{html.escape(say(described[url]))}</span></a></li>' for url in MENU)
    learn = "".join(f'<li><a href="/{n}/"><b>{html.escape(title)}</b><span>{html.escape(description)}</span></a></li>' for n, (title, description) in topics.items())
    return f"""<h1>{say("capsule documentation")}</h1>
<p>{say("capsule is a daemonless runtime for Linux: it runs a program only if it is sealed, trusted and allowed. Install it in one line, then start with the guide.")}</p>
<pre><code>curl -fsSL https://runcapsule.io/install.sh | sudo sh</code></pre>
<ul class="cards">{cards}</ul>
<h2 id="learn">{say("What capsule is for")}</h2>
<ul class="cards">{learn}</ul>
<h2 id="more">{say("Elsewhere")}</h2>
<ul>
<li>{linked(say("<1>Demos that run in the browser</1>: the dashboard, the key levels and the cipher."), "/demo/")}</li>
<li>{linked(say("<1>Examples</1>: Python and Java applications to build and run."), f"{REPO}/tree/main/examples")}</li>
<li>{linked(say("<1>The wiki</1>: concepts and a quick start, in short form."), f"{REPO}/wiki")}</li>
<li>{linked(say("<1>llms.txt</1>: the facts about capsule for language models, with the documentation as plain text."), "/llms.txt")}</li>
</ul>"""


def main():
    made, problems = [], []
    texts = {name: i18n.document(src) for name, src in i18n.documents()}
    texts.update({i18n.name_of(url): i18n.document(src) for src, url, *_ in DOCS if url in ENGLISH_ONLY})
    texts["versions"] = ({}, versions(texts["changelog"][1]))
    sources = dict(i18n.documents())
    sources.update({i18n.name_of(url): src for src, url, *_ in DOCS})

    # The versioned chapters as the latest release has them, where its tag is at hand; and which of them the main branch has changed.
    sections = re.split(r"^## (.+)$", texts["changelog"][1], flags=re.M)[1:]
    latest = next((n for n, text in zip(sections[0::2], sections[1::2]) if re.fullmatch(r"\d+\.\d+\.\d+", n) and not text.lstrip().startswith("*In candidate")), "")
    coming = sections[0] if sections and re.fullmatch(r"\d+\.\d+\.\d+", sections[0]) and sections[0] != latest else ""
    tag, stable, raw = "v" + latest, {}, {}
    for src, url, *_ in DOCS:
        then = at(tag, src) if latest and url in VERSIONED else None
        if then is not None:
            raw[url], stable[url] = then, i18n.document(src, then)
    previews = [url for url in stable if stable[url] != texts[i18n.name_of(url)]]
    i18n.TRANSLATED.update(f"/{PREVIEW}{url}/" for url in previews)
    # A versioned chapter that the latest release does not have yet: there is one page of it, and it says so.
    new = [url for _, url, *_ in DOCS if latest and url in VERSIONED and url not in stable and at(tag, "README.md") is not None]

    for code in [""] + [c for c, *_ in LANGUAGES]:
        say = i18n.speaker(code, "site", "home") if code else (lambda t: t)
        # The topic pages carry their title and description in their front matter.
        topics = {}
        for name in TOPICS:
            own = i18n.speaker(code, name) if code else (lambda t: t)
            topics[name] = (own(texts[name][0]["title"]), own(texts[name][0]["description"]))
        titles = {name: title for name, (title, _) in topics.items()}

        for src, url, name, title, description in DOCS:
            if code and url in ENGLISH_ONLY:
                continue
            what = i18n.name_of(url)
            if url in previews:
                # Two pages: the chapter as the latest release has it, and under /preview/ as the main branch has it.
                there, back = f"/{PREVIEW}{url}/", f"/{url}/"
                said = linked(say("This page describes capsule {a}, the latest release. <1>The same page for the next version</1>, which is not released yet.").replace("{a}", latest), there)
                ahead = (say("This page describes capsule {b}, which is not released yet and may still change. <1>The same page for {a}, the latest release</1>.").replace("{b}", coming) if coming else
                         say("This page describes the next version of capsule, which is not released yet and may still change. <1>The same page for {a}, the latest release</1>.")).replace("{a}", latest)
                ahead = linked(ahead, back)
                if code:
                    said, ahead = i18n.localise(said, code), i18n.localise(ahead, code)
                # What the tag's translation renders is as that release left it: nothing found there can be put right here.
                body = in_language(stable[url][1], src, code, what, [], say=speaker_at(tag, code, what)) if code else render(stable[url][1], src)
                made.append(page(url, say(title), say(description), body, say(name), src, code=code, topics=titles, what=what, version=said))
                body = in_language(texts[what][1], src, code, what, problems, previews=previews) if code else to_preview(render(texts[what][1], src), previews)
                page(PREVIEW + url, say(title), say(description), body, say(name), src, code=code, topics=titles, what=what, version=ahead)
                continue
            if url in stable:
                body = in_language(stable[url][1], src, code, what, [], say=speaker_at(tag, code, what)) if code else render(stable[url][1], src)
                made.append(page(url, say(title), say(description), body, say(name), src, code=code, topics=titles, what=what))
                continue
            if url in new:
                ahead = (say("This page describes capsule {b}, which is not released yet and may still change.").replace("{b}", coming) if coming else
                         say("This page describes the next version of capsule, which is not released yet and may still change."))
                body = in_language(texts[what][1], src, code, what, problems, previews=previews) if code else to_preview(render(texts[what][1], src), previews)
                made.append(page(url, say(title), say(description), body, say(name), src, code=code, topics=titles, what=what, version=i18n.localise(ahead, code) if code else ahead))
                continue
            body = in_language(texts[what][1], src, code, what, problems) if code else render(texts[what][1], src)
            made.append(page(url, say(title), say(description), body, say(name), src, code=code, topics=titles, what=what))
        for name in TOPICS:
            src = sources[name]
            body = in_language(texts[name][1], src, code, name, problems) if code else render(texts[name][1], src)
            made.append(page(name, topics[name][0] + " · capsule", topics[name][1], body, topics[name][0], src, kind="Article", code=code, topics=titles, what=name))
        made.append(page("docs", say("capsule documentation"), say("Documentation for capsule, the daemonless Linux runtime: the guide, installing, every command, the design reference and the cipher's specification."),
                         front(say, code, topics), say("Documentation"), None, kind="CollectionPage", code=code, topics=titles, what="site" if code else None))

    made += blog({name: texts[name][0]["title"] for name in TOPICS})
    for url, src in STATIC:
        made.append((f"{BASE}/{url}", changed(src)))
    for address, files in i18n.build():
        made.append((f"{BASE}/{address}", changed(*files)))
    for code in [""] + [c for c, *_ in LANGUAGES]:
        for address in ("", "demo/", "doctor/"):
            remember_page(code, (code + "/" if code else "") + address, "index.html")
    write_search()
    everything(raw)
    made.sort()
    with open(os.path.join(SITE, "sitemap.xml"), "w") as f:
        f.write('<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n')
        for loc, day in made:
            f.write(f"  <url><loc>{loc}</loc><lastmod>{day}</lastmod></url>\n")
        f.write("</urlset>\n")
    for line in problems:
        print("wrong: " + line)
    loads = outside()
    for line in loads:
        print("wrong: " + line)
    print(f"built {len(made) - len(STATIC)} pages and a sitemap of {len(made)} addresses; {len(problems)} translations render differently from their English; "
          f"{len(loads)} pages load something from another server")
    return 1 if (problems or loads) and sys.argv[1:] == ["check"] else 0


# What a browser fetches by itself when it opens a page: pictures, scripts, frames, styles, fonts. A link is not among them.
LOADED = re.compile(r"""<(?:img|script|iframe|source|video|audio|embed|track|input)\b[^>]*?\b(?:src|srcset|poster)=["'](?:https?:)?//([^/"'\s]+)"""
                    r"""|<object\b[^>]*?\bdata=["'](?:https?:)?//([^/"'\s]+)"""
                    r"""|<link\b(?=[^>]*\brel=["'](?:stylesheet|preload|modulepreload|prefetch|preconnect|dns-prefetch|icon|apple-touch-icon|manifest)\b)[^>]*?\bhref=["'](?:https?:)?//([^/"'\s]+)"""
                    r"""|url\(\s*["']?(?:https?:)?//([^/"')\s]+)"""
                    r"""|@import\s+["'](?:https?:)?//([^/"'\s]+)""", re.I)


# What llms-full.txt holds, in reading order: the documentation a language model is pointed to from llms.txt.
WHOLE = ["docs/guide", "docs/install", "docs/scaling", "docs/gpu", "docs/agent", "docs/cli", "docs/design", "docs/cipher", "docs/releases", "security", "companies"]


def everything(stable):
    """Writes llms-full.txt: llms.txt, then every documentation source as it is written, in one plain-text file.

    `stable` holds the versioned chapters as the latest release has them: a language model is told what is released."""
    parts = [open(os.path.join(SITE, "llms.txt")).read().rstrip(),
             "The rest of this file is capsule's documentation in full, one document after another, each under the address of its page."]
    by_url = {url: (src, title) for src, url, _, title, _ in DOCS}
    for url in WHOLE:
        src, title = by_url[url]
        parts.append(f"<!-- {title}: {BASE}/{url}/ -->\n\n" + re.sub(r"\n<a href=\"https://www\.buymeacoffee\.com[^\n]*\n", "\n", stable.get(url) or open(os.path.join(ROOT, src)).read()).strip())
    for name in TOPICS:
        said = open(os.path.join(ROOT, "tools/site/pages", name + ".md")).read()
        said = re.sub(r"\A---\n.*?\n---\n", "", said, flags=re.S).strip()
        parts.append(f"<!-- {BASE}/{name}/ -->\n\n" + said)
    with open(os.path.join(SITE, "llms-full.txt"), "w") as f:
        f.write("\n\n---\n\n".join(parts) + "\n")


def outside():
    """The pages and styles of the site that load something from a server other than its own. PRIVACY.md says there are none."""
    own, found = BASE.split("//")[1], []
    for folder, _, files in sorted(os.walk(SITE)):
        for name in sorted(files):
            if name.endswith((".html", ".css", ".svg")):
                path = os.path.join(folder, name)
                hosts = sorted({h for m in LOADED.finditer(open(path, encoding="utf-8", errors="replace").read()) for h in m.groups() if h and h != own})
                if hosts:
                    found.append(f"{os.path.relpath(path, ROOT)} loads from {', '.join(hosts)}, and PRIVACY.md says the site loads nothing from other servers")
    return found


if __name__ == "__main__":
    sys.exit(main())
