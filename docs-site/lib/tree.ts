import type * as PageTree from 'fumadocs-core/page-tree';
import { SECTIONS } from '@/pages';
import { getPage } from './docs';
import { url, WORDS, type Lang } from './i18n';

/** The sidebar, in the order of pages.ts; a page in the other language only is marked as such. */
export async function tree(lang: Lang): Promise<PageTree.Root> {
  const children: PageTree.Node[] = [];
  for (const section of SECTIONS) {
    children.push({ type: 'separator', name: section.title[lang] });
    for (const p of section.pages) {
      const page = await getPage(p.slug, lang);
      const name = page.written === lang ? page.title : `${page.title} · ${WORDS[lang].tag}`;
      children.push({ type: 'page', name, url: url(p.slug, lang) });
    }
  }
  return { name: WORDS[lang].docs, children };
}
