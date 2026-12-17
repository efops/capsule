#!/usr/bin/env python3
"""Builds the documentation pages of runcapsule.io into site/.

    pip install markdown-it-py mdit-py-plugins
    python3 tools/site/build.py

The Markdown in the repository stays the source: the guide, the install guide,
the commands, the design reference (README.md), the cipher's specification
and the changelog are rendered as pages, with the pages in tools/site/pages.
The project page in other languages is made by i18n.py, beside this file.
Links between them become links between pages; links to anything else in the
repository go to GitHub. It also writes sitemap.xml. What it writes is not
committed (.gitignore): the Pages workflow runs it before publishing.
"""
import datetime, html, json, os, posixpath, re, subprocess, sys
from markdown_it import MarkdownIt
from mdit_py_plugins.anchors import anchors_plugin
import i18n

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
SITE = os.path.join(ROOT, "site")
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
    ("docs/RELEASING.md", "docs/releases", "Releases", "capsule versions, release candidates and how releases are made",
     "What a capsule version number promises, what a release candidate is and how to try one, how to check a download, and how a release is built, tested and published."),
    ("docs/CLI.md", "docs/cli", "Commands", "capsule commands and options",
     "Every capsule command and option: keygen, init, build, seal, approve, run, inspect, host, mesh, orders, tissue, log and the rest."),
    ("README.md", "docs/design", "Design reference", "How capsule works: the design reference",
     "The design of capsule: hybrid post-quantum cryptography, the manifest, the sandbox, policy, the fleet ledger, networking, scaling and orchestration."),
    ("docs/CIPHER.md", "docs/cipher", "The cipher", "capsule's own cipher: the specification",
     "The specification of capsule's own cipher: a keyed network over 64-bit words and a prime field, with test vectors, claims, limits and an open challenge."),
    ("CHANGELOG.md", "changelog", "Changelog", "capsule changelog",
     "What changed in each version of capsule, with known issues."),
    ("SECURITY.md", "security", "Security policy", "capsule security policy",
     "How to report a vulnerability in capsule, what is in scope, and what to expect."),
    ("ACCESSIBILITY.md", "accessibility", "Accessibility", "Accessibility of runcapsule.io",
     "What was checked for accessibility on capsule's pages, what is not good enough yet, and how to report a problem."),
]
MENU = ["docs/guide", "docs/install", "docs/scaling", "docs/gpu", "docs/cli", "docs/design", "docs/cipher", "docs/releases", "changelog"]
TOPICS = ["daemonless-runtime", "post-quantum-signing", "orchestration-without-a-control-plane"]
STATIC = [("", None), ("demo/", "site/demo/index.html")]  # pages that are files in site/ already


def slug(text):
    """GitHub's rule for a heading's anchor, so links written for GitHub still land."""
    text = re.sub(r"[^\w\- ]", "", text.strip().lower(), flags=re.UNICODE)
    return text.replace(" ", "-")


def changed(path):
    """The day a file last changed, from git; today if git cannot say."""
    try:
        out = subprocess.run(["git", "log", "-1", "--format=%cs", "--", path], cwd=ROOT, capture_output=True, text=True).stdout.strip()
        if out:
            return out
    except OSError:
        pass
    return datetime.date.today().isoformat()


md = MarkdownIt("commonmark", {"html": True}).enable("table").enable("strikethrough").use(anchors_plugin, min_level=2, max_level=4, slug_func=slug)
where = {src: "/" + url + "/" for src, url, *_ in DOCS}
where.update({f"docs/i18n/README.{code}.md": f"/{code}/" for code, *_ in i18n.LANGUAGES})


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


def render(text, source):
    body = md.render(text)
    body = re.sub(r'(<(?:a|img)\b[^>]*?\b(?:href|src)=")([^"]*)(")', lambda m: m.group(1) + html.escape(relink(html.unescape(m.group(2)), source), quote=True) + m.group(3), body)
    body = body.replace("<table>", '<div class="tablewrap" tabindex="0" role="group" aria-label="Table: scroll sideways on a narrow screen"><table>').replace("</table>", "</table></div>")
    body = re.sub(r"<th>", '<th scope="col">', body)
    return body


def headings(body):
    return [(i, re.sub(r"<[^>]+>", "", t)) for i, t in re.findall(r'<h2 id="([^"]*)">(.*?)</h2>', body, flags=re.S)]


PAGE = """<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{title}</title>
<meta name="description" content="{description}">
<link rel="canonical" href="{base}/{url}/">
<meta name="robots" content="index, follow, max-snippet:-1, max-image-preview:large">
<meta property="og:title" content="{title}">
<meta property="og:description" content="{description}">
<meta property="og:type" content="article">
<meta property="og:url" content="{base}/{url}/">
<meta property="og:site_name" content="capsule">
<meta property="og:image" content="{base}/art/card.png">
<meta name="twitter:card" content="summary_large_image">
<link rel="icon" href="/favicon.ico" sizes="32x32">
<link rel="icon" href="/icon.svg" type="image/svg+xml">
<link rel="apple-touch-icon" href="/apple-touch-icon.png">
<link rel="stylesheet" href="/docs.css">
<script type="application/ld+json">{ld}</script>
</head>
<body>
<a class="skip" href="#main">Skip to the content</a>
<div class="wrap">
  <header class="top">
    <a class="mark" href="/" aria-label="capsule, the project page">
      <svg viewBox="0 0 32 32" aria-hidden="true"><rect x="4" y="9" width="24" height="14" rx="7" fill="var(--seal)"/><rect x="15.25" y="9" width="1.5" height="14" fill="var(--paper)"/></svg>
      <span>capsule</span>
    </a>
    <nav aria-label="Site">
      <a href="/#why">Why</a>
      <a href="/docs/">Docs</a>
      <a href="/demo/">Demos</a>
      <a href="/#start">Install</a>
      <a href="{repo}">GitHub</a>
    </nav>
  </header>
  <div class="layout">
    <nav class="side" aria-label="Documentation">
      <p>Documentation</p>
      <ul>{menu}</ul>
      <p>Learn</p>
      <ul>{learn}</ul>
      {onpage}
    </nav>
    <main id="main" tabindex="-1">
      <p class="crumbs"><a href="/">capsule</a> <span aria-hidden="true">/</span> {crumb}</p>
      <article class="doc">
{body}
      </article>
      <p class="edit">{edit}</p>
    </main>
  </div>
  <footer>
    <span>capsule is source-available under the <a href="{repo}/blob/main/LICENSE">Functional Source License</a>: free to use and change, not to resell. Each version becomes Apache 2.0 after two years.</span>
    <span><a href="{repo}/issues/new/choose">Report a problem</a> · <a href="/accessibility/">Accessibility</a> · <a href="/security/">Security policy</a></span>
  </footer>
</div>
</body>
</html>
"""

names = {url: name for _, url, name, *_ in DOCS}
topic_titles = {}


def menu(current, items, titles):
    out = []
    for url in items:
        here = ' aria-current="page"' if url == current else ""
        out.append(f'<li><a href="/{url}/"{here}>{html.escape(titles[url])}</a></li>')
    return "".join(out)


def page(url, title, description, body, crumb, source, kind="TechArticle"):
    tops = headings(body)
    onpage = ""
    if len(tops) > 2:
        onpage = "<p>On this page</p><ul>" + "".join(f'<li><a href="#{i}">{html.escape(html.unescape(t))}</a></li>' for i, t in tops) + "</ul>"
    parts = url.split("/")
    crumbs = [{"@type": "ListItem", "position": 1, "name": "capsule", "item": BASE + "/"}]
    if parts[0] == "docs" and len(parts) > 1:
        crumbs.append({"@type": "ListItem", "position": 2, "name": "Documentation", "item": BASE + "/docs/"})
    crumbs.append({"@type": "ListItem", "position": len(crumbs) + 1, "name": crumb, "item": f"{BASE}/{url}/"})
    ld = [{"@context": "https://schema.org", "@type": kind, "headline": title, "description": description, "url": f"{BASE}/{url}/",
           "dateModified": changed(source) if source else datetime.date.today().isoformat(), "inLanguage": "en",
           "isPartOf": {"@type": "WebSite", "name": "capsule", "url": BASE + "/"},
           "about": {"@type": "SoftwareApplication", "name": "capsule", "operatingSystem": "Linux", "applicationCategory": "DeveloperApplication", "url": BASE + "/"}},
          {"@context": "https://schema.org", "@type": "BreadcrumbList", "itemListElement": crumbs}]
    trail = crumb if not (parts[0] == "docs" and len(parts) > 1) else f'<a href="/docs/">Documentation</a> <span aria-hidden="true">/</span> {html.escape(crumb)}'
    if trail == crumb:
        trail = html.escape(crumb)
    edit = f'<a href="{REPO}/blob/main/{source}">This page on GitHub</a>, where it can be corrected.' if source else ""
    text = PAGE.format(title=html.escape(title, quote=True), description=html.escape(description, quote=True), base=BASE, url=url, repo=REPO,
                       ld=json.dumps(ld, ensure_ascii=False).replace("</", "<\\/"), menu=menu(url, MENU, names),
                       learn=menu(url, TOPICS, topic_titles), onpage=onpage, crumb=trail, body=body, edit=edit)
    out = os.path.join(SITE, url, "index.html")
    os.makedirs(os.path.dirname(out), exist_ok=True)
    with open(out, "w") as f:
        f.write(text)
    return f"{BASE}/{url}/", changed(source) if source else datetime.date.today().isoformat()


def front(text):
    m = re.match(r"---\n(.*?)\n---\n", text, flags=re.S)
    meta = dict(line.split(": ", 1) for line in m.group(1).splitlines())
    return meta, text[m.end():]


def main():
    made = []
    topics = {}
    for name in TOPICS:
        src = f"tools/site/pages/{name}.md"
        meta, text = front(open(os.path.join(ROOT, src)).read())
        topics[name] = (src, meta, text)
        topic_titles[name] = meta["title"]

    for src, url, name, title, description in DOCS:
        text = open(os.path.join(ROOT, src)).read()
        if src == "README.md":
            # On GitHub the README opens the repository; here it is one chapter among others.
            text = re.sub(r"\A# capsule\n", "# Design reference\n", text)
            text = re.sub(r"\n<a href=\"https://www\.buymeacoffee\.com[^\n]*\n", "\n", text)
            text = text.replace("This README is the design reference.", "This page is the design reference.")
        made.append(page(url, title, description, render(text, src), name, src))

    for name, (src, meta, text) in topics.items():
        made.append(page(name, meta["title"] + " · capsule", meta["description"], render(text, src), meta["title"], src, kind="Article"))

    cards = "".join(f'<li><a href="/{url}/"><b>{html.escape(name)}</b><span>{html.escape(description)}</span></a></li>' for _, url, name, _, description in DOCS if url in MENU)
    learn = "".join(f'<li><a href="/{n}/"><b>{html.escape(m["title"])}</b><span>{html.escape(m["description"])}</span></a></li>' for n, (_, m, _) in topics.items())
    index = f"""<h1>capsule documentation</h1>
<p>capsule is a daemonless runtime for Linux: it runs a program only if it is sealed, trusted and allowed. Install it in one line, then start with the guide.</p>
<pre><code>curl -fsSL https://runcapsule.io/install.sh | sudo sh</code></pre>
<ul class="cards">{cards}</ul>
<h2 id="learn">What capsule is for</h2>
<ul class="cards">{learn}</ul>
<h2 id="more">Elsewhere</h2>
<ul>
<li><a href="/demo/">Demos that run in the browser</a>: the dashboard, the key levels and the cipher.</li>
<li><a href="{REPO}/tree/main/examples">Examples</a>: Python and Java applications to build and run.</li>
<li><a href="{REPO}/wiki">The wiki</a>: concepts and a quick start, in short form.</li>
<li><a href="/llms.txt">llms.txt</a>: the facts about capsule for language models, with the documentation as plain text.</li>
</ul>"""
    made.append(page("docs", "capsule documentation", "Documentation for capsule, the daemonless Linux runtime: the guide, installing, every command, the design reference and the cipher's specification.", index, "Documentation", None, kind="CollectionPage"))

    for url, src in STATIC:
        made.append((f"{BASE}/{url}", changed(src or "site/index.html")))
    for code in i18n.build():
        made.append((f"{BASE}/{code}/", max(changed("site/index.html"), changed(f"tools/site/i18n/{code}.json"))))
    made.sort()
    with open(os.path.join(SITE, "sitemap.xml"), "w") as f:
        f.write('<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n')
        for loc, day in made:
            f.write(f"  <url><loc>{loc}</loc><lastmod>{day}</lastmod></url>\n")
        f.write("</urlset>\n")
    print(f"built {len(made) - len(STATIC)} pages and a sitemap of {len(made)} addresses")


if __name__ == "__main__":
    sys.exit(main())
