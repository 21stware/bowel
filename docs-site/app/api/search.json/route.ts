/**
 * The search index, written at build time to /api/search.json and searched in the
 * browser (components/search.tsx). One index holds both languages; each page
 * is filed under the language of the site it is on, so /docs/ finds Chinese
 * pages and /en/docs/ English ones (a page in one language only is in both).
 *
 * The engine is ZBSearch, what Fumadocs' built-in Orama search became. Its
 * default "multilingual" tokenizer splits words by Unicode word boundaries
 * (Intl.Segmenter), which segments Chinese as Orama's Mandarin tokenizer did,
 * the same way for the index and the query.
 */
import { createI18nSearchAPI } from 'fumadocs-core/search/server';
import { PAGES, getPage } from '@/lib/docs';
import { i18n, url } from '@/lib/i18n';

export const revalidate = false;

export const { staticGET: GET } = createI18nSearchAPI('advanced', {
  i18n,
  indexes: async () =>
    Promise.all(
      i18n.languages.flatMap((lang) =>
        PAGES.map(async (entry) => {
          const p = await getPage(entry.slug, lang);
          return {
            id: `${lang}:${url(entry.slug, lang)}`,
            title: p.title,
            description: p.description,
            url: url(entry.slug, lang),
            breadcrumbs: [entry.section.title[lang]],
            structuredData: p.structuredData,
            locale: lang,
          };
        }),
      ),
    ),
});
