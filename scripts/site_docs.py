"""The website's documentation: Markdown in docs/, as pages under /docs/
(Simplified Chinese) and /en/docs/ (English), with search. build-site.py
calls build() once the landing page is in place.

The pages are made by docs-site/, a Fumadocs (Next.js) app exported as
static files: docs-site/pages.ts lists them in the sidebar's order, and
docs-site/lib/docs.ts reads each from docs/ and turns its GitHub links into
the site's. A link to a file or heading that does not exist stops `next
build`, and so the build. Here the export is laid over the landing page,
the docs are added to its sitemap, and every link the site has is checked.

Traditional Chinese and Japanese have no documentation of their own: the
landing page in those languages links to the Chinese and English docs, as
the app falls back to them for strings it lacks.
"""
import html as htmlmod
import json
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path
from urllib.parse import unquote, urljoin, urlsplit

ROOT = Path(__file__).resolve().parent.parent
APP = ROOT / "docs-site"
SITE = "https://bowel.dev"

# What the export has that the site does not take: Next's own 404 page (the
# site has none), and the sitemap rows, which go into sitemap.xml.
SKIP = {"404.html", "404", "_not-found", "docs-sitemap.json"}

# Files outside the site that link into the docs; a link that leads nowhere stops the build.
LINKERS = ["README.md", "README.zh-CN.md", "site/llms.txt"]
INTO = re.compile(re.escape(SITE) + r"(/(?:en/)?docs/[^)\s\"'#>]*)(?:#([^)\s\"'>]+))?")

ATTR = re.compile(r'\s(?:href|src)="([^"]*)"')
ID = re.compile(r'\sid="([^"]+)"')


def run(*cmd):
    print("+ " + " ".join(cmd), flush=True)
    if subprocess.run(cmd, cwd=APP).returncode != 0:
        sys.exit("build-site: %s failed" % " ".join(cmd))


def export():
    """Runs `next build` in docs-site/, installing its packages first when
    they are missing or older than package-lock.json."""
    if shutil.which("npm") is None:
        sys.exit("build-site: the docs need Node.js (docs-site/.nvmrc names the version) and npm")
    stamp = APP / "node_modules" / ".package-lock.json"
    if not stamp.exists() or stamp.stat().st_mtime < (APP / "package-lock.json").stat().st_mtime:
        run("npm", "ci", "--no-audit", "--no-fund")
    run("npm", "run", "build")
    return APP / "out"


def lay(src, out):
    """Copies the export into the site; a file the landing page already has stops the build."""
    for item in src.iterdir():
        if item.name in SKIP:
            continue
        for f in [item] if item.is_file() else [p for p in item.rglob("*") if p.is_file()]:
            to = out / f.relative_to(src)
            if to.exists():
                sys.exit("build-site: the docs and the landing page both have %s" % to.relative_to(out))
            to.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(f, to)


def sitemap(src, out):
    """Adds the docs to the sitemap the site already has."""
    rows = json.loads((src / "docs-sitemap.json").read_text(encoding="utf-8"))
    f = out / "sitemap.xml"
    xml = f.read_text(encoding="utf-8")
    if "</urlset>" not in xml:
        sys.exit("build-site: site/sitemap.xml has no </urlset>")
    text = ""
    for r in rows:
        text += "  <url>\n    <loc>%s</loc>\n" % r["loc"]
        text += "".join('    <xhtml:link rel="alternate" hreflang="%s" href="%s"/>\n' % (a["hreflang"], a["href"]) for a in r["alternates"])
        text += "  </url>\n"
    f.write_text(xml.replace("</urlset>", text + "</urlset>"), encoding="utf-8")


class Site:
    """The built site's pages, to check links against."""

    def __init__(self, out):
        self.out = out
        self.ids = {}

    def file(self, path):
        """The file a site path is served from, or None."""
        f = self.out / unquote(path).lstrip("/")
        if f.is_dir():
            f = f / "index.html"
        return f if f.is_file() else None

    def has_id(self, f, frag):
        if f not in self.ids:
            self.ids[f] = {htmlmod.unescape(i) for i in ID.findall(f.read_text(encoding="utf-8"))}
        return unquote(frag) in self.ids[f]


def check(out):
    """Every link on the site to a page of its own leads to a file, and one to
    a heading of the docs to that heading; so do the links into the docs from
    the READMEs and llms.txt."""
    site = Site(out)
    for page in sorted(out.rglob("*.html")):
        rel = page.relative_to(out).as_posix()
        here = "/" + (rel[: -len("index.html")] if rel.endswith("index.html") else rel)
        docs = here.startswith(("/docs/", "/en/docs/"))
        for raw in ATTR.findall(page.read_text(encoding="utf-8")):
            href = htmlmod.unescape(raw)
            if not href or re.match(r"[a-z][a-z0-9+.-]*:", href) or href.startswith("//"):
                continue
            parts = urlsplit(urljoin(here, href))
            target = site.file(parts.path)
            if target is None:
                sys.exit("build-site: %s links to %s, which the site does not have" % (here, href))
            if parts.fragment and docs and target.suffix == ".html" and not site.has_id(target, parts.fragment):
                sys.exit("build-site: %s links to %s, which has no such heading" % (here, unquote(href)))
    for name in LINKERS:
        for m in INTO.finditer((ROOT / name).read_text(encoding="utf-8")):
            path, frag = m.group(1), m.group(2)
            target = site.file(path)
            if target is None:
                sys.exit("build-site: %s links to %s%s, which is no docs page" % (name, SITE, path))
            if frag and not site.has_id(target, frag):
                sys.exit("build-site: %s links to %s%s#%s, which has no such heading" % (name, SITE, path, unquote(frag)))


def build(out):
    src = export()
    lay(src, out)
    sitemap(src, out)
    check(out)
