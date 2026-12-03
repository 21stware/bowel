/**
 * The documentation's pages, read from the Markdown in docs/ at build time.
 *
 * Links are written as they work on GitHub, relative to the file, and are
 * turned into the site's here: a link to another page becomes that page in
 * the same language, one into site/ the site's own file, and any other file
 * in the repository its page on GitHub. A link to a file or a heading that
 * does not exist throws, which stops `next build`.
 */
import fs from 'node:fs';
import path from 'node:path';
import type { Element, Root as Hast } from 'hast';
import type { Heading, Paragraph, Root as Mdast, RootContent } from 'mdast';
import { unified } from 'unified';
import remarkParse from 'remark-parse';
import remarkRehype from 'remark-rehype';
import rehypeRaw from 'rehype-raw';
import { remarkGfm, remarkHeading, remarkStructure, rehypeCode, type StructuredData } from 'fumadocs-core/mdx-plugins';
import type { TOCItemType } from 'fumadocs-core/toc';
import { SECTIONS } from '@/pages';
import { LANGS, type Lang, url, REPO, other } from './i18n';

/** The repository; next build runs in docs-site/. */
export const ROOT = path.resolve(process.env.BOWEL_ROOT ?? path.join(process.cwd(), '..'));

export const PAGES = SECTIONS.flatMap((section) => section.pages.map((p) => ({ ...p, section })));

export interface DocPage {
  slug: string;
  lang: Lang;
  /** the language it is written in: lang, or the other one when it has no translation */
  written: Lang;
  /** its file, from the repository's root */
  src: string;
  title: string;
  description: string;
  toc: TOCItemType[];
  structuredData: StructuredData;
  body: Hast;
}

/** The file a page is written in for lang, and the language it is in. */
export function source(base: string, lang: Lang): { file: string; written: Lang } {
  for (const written of [lang, other(lang)]) {
    const file = base + LANGS[written].suffix;
    if (fs.existsSync(path.join(ROOT, file))) return { file, written };
  }
  throw new Error(`docs page ${base} has neither ${base}${LANGS[lang].suffix} nor ${base}${LANGS[other(lang)].suffix}`);
}

/** Every file a page is written in, to the page's slug. */
const slugs = new Map<string, string>();
for (const p of PAGES) {
  for (const l of Object.values(LANGS)) {
    const f = p.src + l.suffix;
    if (fs.existsSync(path.join(ROOT, f))) slugs.set(f, p.slug);
  }
}
const seen = new Set<string>();
for (const p of PAGES) {
  if (seen.has(p.slug)) throw new Error(`docs-site/pages.ts lists the slug "${p.slug}" twice`);
  seen.add(p.slug);
}

const writtenIn = (file: string): Lang => (file.endsWith(LANGS.zh.suffix) ? 'zh' : 'en');

/** The page's title (its first "# " line, taken out of the body) and the rest. */
function takeTitle(tree: Mdast, file: string): string {
  const i = tree.children.findIndex((n) => n.type === 'heading' && n.depth === 1);
  if (i < 0) throw new Error(`${file} has no title (a line starting with '# ')`);
  const [h] = tree.children.splice(i, 1) as Heading[];
  return text(h);
}

function text(node: RootContent | Mdast): string {
  if ('value' in node && typeof node.value === 'string' && node.type !== 'html') return node.value;
  if ('children' in node) return node.children.map((c) => text(c as RootContent)).join('');
  return '';
}

/** The page's first paragraph as text, for its description. */
function lede(tree: Mdast): string {
  const p = tree.children.find((n): n is Paragraph => n.type === 'paragraph');
  const s = p ? text(p).split(/\s+/).join(' ').trim() : '';
  return s.length <= 160 ? s : s.slice(0, 157).trimEnd() + '…';
}

const ids = new Map<string, Set<string>>();

/** The ids a file's headings get, as the site and GitHub slug them. */
function headingIds(file: string): Set<string> {
  let found = ids.get(file);
  if (found) return found;
  const vfile = { path: file, value: fs.readFileSync(path.join(ROOT, file), 'utf8'), data: {} as Record<string, unknown> };
  const proc = unified().use(remarkParse).use(remarkGfm).use(remarkHeading);
  const tree = proc.parse(vfile.value) as Mdast;
  takeTitle(tree, file);
  const out = proc.runSync(tree, vfile as never) as Mdast;
  found = new Set<string>();
  visitMdast(out, (n) => {
    if (n.type === 'heading' && n.data?.hProperties?.id) found!.add(String(n.data.hProperties.id));
  });
  // Anchors written as HTML, <a id="…">.
  for (const m of vfile.value.matchAll(/\sid="([^"]+)"/g)) found.add(m[1]);
  ids.set(file, found);
  return found;
}

function visitMdast(node: Mdast | RootContent, fn: (n: RootContent) => void) {
  if (node.type !== 'root') fn(node);
  if ('children' in node) for (const c of node.children) visitMdast(c as RootContent, fn);
}

function visitHast(node: Hast | Element, fn: (e: Element) => void) {
  for (const c of node.children) {
    if (c.type === 'element') {
      fn(c);
      visitHast(c, fn);
    }
  }
}

/** A link as written in src, as the page in lang shows it. */
export function link(href: string, src: string, lang: Lang, here: string): string {
  if (!href || /^(https?:|mailto:|\/)/.test(href)) return href;
  if (href.startsWith('#')) {
    if (href.length > 1) checkAnchor(src, href.slice(1), src);
    return href;
  }
  const [rel, frag = ''] = href.split('#', 2) as [string, string?];
  const target = path.posix.normalize(path.posix.join(path.posix.dirname(src), decodeURI(rel)));
  if (target.startsWith('../') || !fs.existsSync(path.join(ROOT, target))) {
    throw new Error(`${src} links to ${href}, which does not exist`);
  }
  const slug = slugs.get(target);
  if (slug !== undefined) {
    // The page in the language it was linked in, if the link names a
    // translation; the anchor is that file's heading.
    const linked = writtenIn(target);
    let out = url(slug, lang);
    // This page's translation, named as such ("中文版见 …"), or a heading of
    // the other language's file, which is only on its page.
    if ((slug === here && linked !== lang) || (frag && linked !== lang)) out = url(slug, linked);
    if (frag) {
      checkAnchor(target, frag, src);
      out += '#' + frag;
    }
    return out;
  }
  if (target.startsWith('site/')) return '/' + target.slice('site/'.length) + (frag ? '#' + frag : '');
  const kind = fs.statSync(path.join(ROOT, target)).isDirectory() ? 'tree' : 'blob';
  return `${REPO}/${kind}/main/${target}${frag ? '#' + frag : ''}`;
}

function checkAnchor(file: string, frag: string, from: string) {
  const id = decodeURIComponent(frag);
  if (!headingIds(file).has(id)) throw new Error(`${from} links to #${id} on ${file}, which has no such heading`);
}

/** Rewrites the links of a page's tree, href of <a> and src of <img>. */
function rehypeLinks({ src, lang, here }: { src: string; lang: Lang; here: string }) {
  return (tree: Hast) => {
    visitHast(tree, (e) => {
      for (const attr of ['href', 'src'] as const) {
        const v = e.properties?.[attr];
        if (typeof v === 'string' && (e.tagName === 'a' || e.tagName === 'img')) {
          e.properties[attr] = link(v, src, lang, here);
        }
      }
    });
  };
}

const cache = new Map<string, Promise<DocPage>>();

export function getPage(slug: string, lang: Lang): Promise<DocPage> {
  const key = `${lang}:${slug}`;
  let p = cache.get(key);
  if (!p) {
    p = compile(slug, lang);
    cache.set(key, p);
  }
  return p;
}

async function compile(slug: string, lang: Lang): Promise<DocPage> {
  const entry = PAGES.find((p) => p.slug === slug);
  if (!entry) throw new Error(`no docs page ${slug}`);
  const { file, written } = source(entry.src, lang);
  const value = fs.readFileSync(path.join(ROOT, file), 'utf8');
  const vfile = { path: file, value, data: {} as { toc?: TOCItemType[]; structuredData?: StructuredData } };
  // The steps from Markdown to the tree the page shows.
  const proc = unified()
    .use(remarkParse)
    .use(remarkGfm)
    .use(remarkHeading)
    .use(remarkStructure)
    .use(remarkRehype, { allowDangerousHtml: true })
    .use(rehypeRaw)
    .use(rehypeLinks, { src: file, lang, here: slug })
    .use(rehypeCode, {
      themes: { light: 'github-light', dark: 'github-dark' },
      // Unknown languages (a fence of mihomo's YAML written as ```conf) stay plain.
      fallbackLanguage: 'text',
    });
  const tree = proc.parse(value) as Mdast;
  const title = takeTitle(tree, file);
  const description = lede(tree);
  const body = (await proc.run(tree, vfile as never)) as unknown as Hast;
  return {
    slug,
    lang,
    written,
    src: file,
    title,
    description,
    toc: vfile.data.toc ?? [],
    structuredData: vfile.data.structuredData ?? { headings: [], contents: [] },
    body,
  };
}

export const editUrl = (src: string) => `${REPO}/blob/main/${src}`;
