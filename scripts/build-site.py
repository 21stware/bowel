#!/usr/bin/env python3
"""Builds the website from site/ into build/site/: the Simplified Chinese
page at /, Traditional Chinese at /zh-tw/, English at /en/ and Japanese at
/ja/, each holding one language only.

site/index.html carries Chinese and English, three ways:
  <span class="zh">…</span><span class="en">…</span>   text
  <!--zh-->…<!--/zh-->  <!--en-->…<!--/en-->          blocks, in <head>
  attr="…" en:attr="…"                                 attributes, Chinese first
Opened as it is, it shows the Chinese page.

Traditional Chinese and Japanese are in scripts/site-i18n.json, keyed by
the Chinese: {"中文": {"zh-Hant": "…", "ja": "…"}}. Their pages are the
Chinese one with every string looked up there, and the build stops at a
string the table lacks or one the page no longer has.

The documentation under /docs/ and /en/docs/ is made from docs/ by the
Fumadocs app in docs-site/ (site_docs.py runs it), which needs Node.js:
the version in docs-site/.nvmrc, and its packages as package-lock.json
pins them. To build the whole site, landing page and docs, into build/site/:

    python3 scripts/build-site.py

It installs the docs' packages (npm ci) when they are missing. To serve
the result: python3 -m http.server -d build/site. A page is added to the
docs by writing it in docs/ and listing it in docs-site/pages.ts.
"""
import json
import re
import shutil
import sys
from pathlib import Path

import site_docs

ROOT = Path(__file__).resolve().parent.parent
SRC = ROOT / "site"
OUT = ROOT / "build" / "site"
TABLE = ROOT / "scripts" / "site-i18n.json"
SKINS_TABLE = ROOT / "scripts" / "site-skins-i18n.json"
SITE = "https://bowel.dev/"

# Each language: its directory, its <html lang>, its Open Graph locale, and
# its name in itself. The key is also what its screenshots and card are
# named by (shots/home-ja.webp, og-ja.png), as the app names its languages.
# "card" is the language a page's link preview is in, when not its own:
# bowel.dev/ is the address people share, to readers of any language, so
# it shows the English card, as /en/ does.
LANGS = {
    "zh": {"dir": "", "html": "zh-CN", "og": "zh_CN", "name": "简体中文", "card": "en"},
    "zh-Hant": {"dir": "zh-tw/", "html": "zh-TW", "og": "zh_TW", "name": "繁體中文"},
    "en": {"dir": "en/", "html": "en", "og": "en_US", "name": "English"},
    "ja": {"dir": "ja/", "html": "ja", "og": "ja_JP", "name": "日本語"},
}
WRITTEN = ("zh", "en")  # the languages index.html holds

SPAN = {l: re.compile(r'<span class="%s">(.*?)</span>' % l, re.S) for l in WRITTEN}
BLOCK = {l: re.compile(r"[ \t]*<!--%s-->\n?(.*?)<!--/%s-->\n?" % (l, l), re.S) for l in WRITTEN}
TAG_WITH_EN = re.compile(r"<[a-zA-Z][^<>]*\sen:[^<>]*>")
EN_ATTR = re.compile(r'\sen:([\w-]+)="([^"]*)"')
RELATIVE = re.compile(r'\b(src|href)="(?!#|/|\.\./|[a-z][a-z0-9+.-]*:)([^"]+)"')
# The Chinese in a head block: the title, and quoted values.
HEAD_TEXT = re.compile(r'(<title>)([^<]*)(</title>)|(")([^"\n]*[一-鿿][^"\n]*)(")')
LOCALE = re.compile(r'<meta property="og:type"')
CARD = re.compile(r'<meta property="og:(title|description|image)" content="([^"]*)">')
HTML_TAG = re.compile(r'<html lang="zh-CN" class="zh">')
NOW = re.compile(r"(<summary[^>]*>.*?<b>)[^<]*(</b></summary>)", re.S)


class Table:
    """site-i18n.json for one language, remembering which strings were asked for."""

    def __init__(self, lang, table=TABLE):
        self.lang = lang
        self.table = table
        self.rows = json.loads(table.read_text(encoding="utf-8"))
        self.used = set()

    def __call__(self, zh):
        row = self.rows.get(zh)
        if row is None or not row.get(self.lang):
            sys.exit("build-site: %s has no %s for: %s" % (self.table.name, self.lang, zh))
        self.used.add(zh)
        return row[self.lang]

    def unused(self):
        return [k for k in self.rows if k not in self.used]


def attrs(tag, lang, tr):
    """Drops a tag's en: attributes. In English they go over the plain ones,
    and in a looked-up language the plain ones are looked up."""
    pairs = EN_ATTR.findall(tag)
    tag = EN_ATTR.sub("", tag)
    if lang == "zh":
        return tag
    for name, value in pairs:
        plain = re.compile(r'(\s)%s="([^"]*)"' % re.escape(name))
        m = plain.search(tag)
        if not m:
            sys.exit("build-site: en:%s has no %s to replace in %s" % (name, name, tag))
        if tr:
            value = tr(m.group(2))
        tag = plain.sub(lambda m: '%s%s="%s"' % (m.group(1), name, value), tag, count=1)
    return tag


def head(block, lang, tr):
    """A Chinese head block in a looked-up language, about that language's page."""
    def text(m):
        if m.group(1):
            return m.group(1) + tr(m.group(2)) + m.group(3)
        return m.group(4) + tr(m.group(5)) + m.group(6)
    block = HEAD_TEXT.sub(text, block)
    block = block.replace('"%s"' % SITE, '"%s%s"' % (SITE, LANGS[lang]["dir"]))
    return block.replace("og-zh.png", "og-%s.png" % lang)


def render(html, lang):
    info = LANGS[lang]
    src = html
    tr = None if lang in WRITTEN else Table(lang)
    base = lang if lang in WRITTEN else "zh"
    other = "en" if base == "zh" else "zh"
    for l in WRITTEN:
        for m in SPAN[l].finditer(html):
            if "<span" in m.group(1):
                sys.exit("build-site: a %s span holds another span: %s" % (l, m.group(0)[:80]))
    html = SPAN[other].sub("", html)
    html = SPAN[base].sub(lambda m: tr(m.group(1)) if tr else m.group(1), html)
    html = BLOCK[other].sub("", html)
    html = BLOCK[base].sub(lambda m: head(m.group(1), lang, tr) if tr else m.group(1), html)
    html = TAG_WITH_EN.sub(lambda m: attrs(m.group(0), lang, tr), html)

    # The page says which language it is in, and which others there are.
    html, n = HTML_TAG.subn('<html lang="%s" class="%s">' % (info["html"], lang if lang in WRITTEN else lang.lower()), html)
    if n != 1:
        sys.exit("build-site: index.html's <html> tag is not the one this script expects")
    card = info.get("card", lang)
    if card != lang:
        # The preview's title, description and picture from that language's
        # head block; the page's own title and description stay.
        block = BLOCK[card].search(src)
        theirs = dict(CARD.findall(block.group(1))) if block else {}
        if set(theirs) != {"title", "description", "image"}:
            sys.exit("build-site: the %s head block has no og:title, og:description and og:image to show" % card)
        html, n = CARD.subn(lambda m: '<meta property="og:%s" content="%s">' % (m.group(1), theirs[m.group(1)]), html)
        if n != 3:
            sys.exit("build-site: the %s page has %d of og:title, og:description and og:image" % (lang, n))
    first = LANGS[card]["og"]
    locales = '<meta property="og:locale" content="%s">\n' % first
    locales += "".join('<meta property="og:locale:alternate" content="%s">\n' % v["og"] for v in LANGS.values() if v["og"] != first)
    html, n = LOCALE.subn(lambda m: locales + m.group(0), html, count=1)
    if n != 1:
        sys.exit("build-site: no og:type to put the locales before")
    html, n = NOW.subn(lambda m: m.group(1) + info["name"] + m.group(2), html)
    here = '<a href="%s" hreflang="%s" lang="%s">' % (info["dir"] or "./", info["html"], info["html"])
    if n != 1 or html.count(here) != 1:
        sys.exit("build-site: the language menu is not the one this script expects")
    html = html.replace(here, here[:-1] + ' aria-current="page">')

    if info["dir"]:
        # The page sits one directory down, and shows its own screenshots.
        html = RELATIVE.sub(lambda m: '%s="../%s"' % (m.group(1), m.group(2)), html)
        html = html.replace('".././"', '"../"')
        html = re.sub(r"-zh(-dark)?\.webp", lambda m: "-%s%s.webp" % (lang, m.group(1) or ""), html)
    left = re.search(r'<span class="(zh|en)"|<!--/?(zh|en)-->|\sen:[\w-]+=', html)
    if left:
        sys.exit("build-site: %s page still has language markup: %s" % (lang, left.group(0)))
    if tr and tr.unused():
        sys.exit("build-site: site-i18n.json has strings the page no longer has: %s" % "; ".join(tr.unused()))
    for f in re.findall(r'"(?:\.\./)?((?:shots/|og-)[^"]+\.(?:webp|png))"', html) + re.findall(re.escape(SITE) + r"((?:shots/|og-)[^\"]+)", html):
        if not (SRC / f).exists():
            sys.exit("build-site: %s page shows site/%s, which does not exist" % (lang, f))
    return html


def render_skins(html, lang):
    """The skin gallery, site/skins/index.html, in one language. It is
    simpler than the landing page: its links are absolute, and gallery.js
    draws the packs from /skins/index.json."""
    info = LANGS[lang]
    tr = None if lang in WRITTEN else Table(lang, SKINS_TABLE)
    base = lang if lang in WRITTEN else "zh"
    other = "en" if base == "zh" else "zh"
    html = SPAN[other].sub("", html)
    html = SPAN[base].sub(lambda m: tr(m.group(1)) if tr else m.group(1), html)
    html = BLOCK[other].sub("", html)
    if tr:
        def text(m):
            if m.group(1):
                return m.group(1) + tr(m.group(2)) + m.group(3)
            return m.group(4) + tr(m.group(5)) + m.group(6)
        html = BLOCK[base].sub(lambda m: HEAD_TEXT.sub(text, m.group(1)).replace(
            '"%sskins/"' % SITE, '"%s%sskins/"' % (SITE, info["dir"])), html)
    else:
        html = BLOCK[base].sub(lambda m: m.group(1), html)
    html = TAG_WITH_EN.sub(lambda m: attrs(m.group(0), lang, tr), html)
    # Links to the landing page and the docs go to this language's, as the
    # landing page's own do (docs/ is Chinese and English; ja reads English).
    docs = {"zh": "/docs/", "zh-Hant": "/docs/", "en": "/en/docs/", "ja": "/en/docs/"}[lang]
    html = html.replace('href="/"', 'href="/%s"' % info["dir"]).replace('href="/docs/"', 'href="%s"' % docs)
    html, n = HTML_TAG.subn('<html lang="%s" class="%s">' % (info["html"], lang if lang in WRITTEN else lang.lower()), html)
    if n != 1:
        sys.exit("build-site: skins/index.html's <html> tag is not the one this script expects")
    html, n = NOW.subn(lambda m: m.group(1) + info["name"] + m.group(2), html)
    here = '<a href="/%sskins/" hreflang="%s" lang="%s">' % (info["dir"], info["html"], info["html"])
    if n != 1 or html.count(here) != 1:
        sys.exit("build-site: the skin gallery's language menu is not the one this script expects")
    html = html.replace(here, here[:-1] + ' aria-current="page">')
    left = re.search(r'<span class="(zh|en)"|<!--/?(zh|en)-->|\sen:[\w-]+=', html)
    if left:
        sys.exit("build-site: %s skin gallery still has language markup: %s" % (lang, left.group(0)))
    if tr and tr.unused():
        sys.exit("build-site: site-skins-i18n.json has strings the page no longer has: %s" % "; ".join(tr.unused()))
    return html


def build_skins():
    """Writes the skin gallery's page in each language. The index and the
    packs it draws are CI's (internal/skingallery/cmd/skinindex), put in
    build/site/skins/ after this."""
    html = (SRC / "skins" / "index.html").read_text(encoding="utf-8")
    for lang, info in LANGS.items():
        d = OUT / info["dir"] / "skins"
        d.mkdir(parents=True, exist_ok=True)
        (d / "index.html").write_text(render_skins(html, lang), encoding="utf-8")


def main():
    if OUT.exists():
        shutil.rmtree(OUT)
    shutil.copytree(SRC, OUT)
    html = (SRC / "index.html").read_text(encoding="utf-8")
    for lang, info in LANGS.items():
        d = OUT / info["dir"]
        d.mkdir(exist_ok=True)
        (d / "index.html").write_text(render(html, lang), encoding="utf-8")
    build_skins()
    if "--no-docs" in sys.argv:  # the landing page and the skin gallery alone, without Node.js
        print("built %s (no docs)" % OUT.relative_to(ROOT))
        return
    site_docs.build(OUT)
    print("built %s" % OUT.relative_to(ROOT))


if __name__ == "__main__":
    main()
