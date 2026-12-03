import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import { DocsBody, DocsPage, DocsTitle } from 'fumadocs-ui/layouts/docs/page';
import { Callout } from 'fumadocs-ui/components/callout';
import defaultMdxComponents from 'fumadocs-ui/mdx';
import { toJsx } from 'fumadocs-core/utils/hast-to-jsx';
import { PAGES, getPage, editUrl } from '@/lib/docs';
import { LANGS, SITE, WORDS, url, type Lang } from '@/lib/i18n';

type Props = { params: Promise<{ slug?: string[] }> };

const slugOf = async (props: Props) => ((await props.params).slug ?? []).join('/');

export function params() {
  return PAGES.map((p) => ({ slug: p.slug ? p.slug.split('/') : [] }));
}

export function page(lang: Lang) {
  return async function Page(props: Props) {
    const slug = await slugOf(props);
    if (!PAGES.some((p) => p.slug === slug)) notFound();
    const p = await getPage(slug, lang);
    const w = WORDS[lang];
    const foreign = p.written !== lang;
    return (
      <DocsPage toc={p.toc} tableOfContent={{ style: 'clerk' }}>
        <DocsTitle lang={foreign ? LANGS[p.written].html : undefined}>{p.title}</DocsTitle>
        {foreign && <Callout>{w.only}</Callout>}
        <DocsBody lang={foreign ? LANGS[p.written].html : undefined}>
          {toJsx(p.body, { components: { ...defaultMdxComponents, img: 'img' } })}
        </DocsBody>
        <a className="doc-src" href={editUrl(p.src)}>
          {w.source}
        </a>
      </DocsPage>
    );
  };
}

export function metadata(lang: Lang) {
  return async function generateMetadata(props: Props): Promise<Metadata> {
    const slug = await slugOf(props);
    if (!PAGES.some((p) => p.slug === slug)) notFound();
    const p = await getPage(slug, lang);
    const title = slug === '' ? p.title : `${p.title} · ${WORDS[lang].suffix}`;
    // A page in one language only has one address that counts: the language it is written in.
    const canonical = SITE + url(slug, p.written);
    const both = (await Promise.all((['zh', 'en'] as const).map((l) => getPage(slug, l)))).every((x) => x.written === x.lang);
    return {
      metadataBase: new URL(SITE),
      title,
      description: p.description,
      icons: { icon: '/icon.png' },
      alternates: {
        canonical,
        languages: both
          ? { 'zh-CN': SITE + url(slug, 'zh'), en: SITE + url(slug, 'en'), 'x-default': SITE + url(slug, 'en') }
          : undefined,
      },
      openGraph: {
        type: 'article',
        siteName: 'bowel',
        title,
        description: p.description,
        url: canonical,
        locale: LANGS[lang].og,
        images: `${SITE}/og-${lang}.png`,
      },
      twitter: { card: 'summary_large_image' },
    };
  };
}
