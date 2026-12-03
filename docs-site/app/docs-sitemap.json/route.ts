/**
 * The docs' rows for the site's sitemap.xml, which scripts/build-site.py adds
 * to the landing page's sitemap and then removes from the output.
 */
import { PAGES, getPage } from '@/lib/docs';
import { LANGS, SITE, i18n, url } from '@/lib/i18n';

export const dynamic = 'force-static';

export async function GET() {
  const rows = [];
  for (const entry of PAGES) {
    const pages = await Promise.all(i18n.languages.map((l) => getPage(entry.slug, l)));
    const both = pages.every((p) => p.written === p.lang);
    for (const p of pages) {
      if (p.written !== p.lang) continue; // its canonical address is the other language's
      rows.push({
        loc: SITE + url(entry.slug, p.lang),
        alternates: both ? i18n.languages.map((l) => ({ hreflang: LANGS[l].html, href: SITE + url(entry.slug, l) })) : [],
      });
    }
  }
  return Response.json(rows);
}
