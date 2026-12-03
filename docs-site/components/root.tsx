import type { ReactNode } from 'react';
import type { Viewport } from 'next';
import { RootProvider } from 'fumadocs-ui/provider/next';
import { defineI18nUI } from 'fumadocs-ui/i18n';
import { i18n, LANGS, WORDS, type Lang } from '@/lib/i18n';
import DocsSearchDialog from './search';
import '@/app/global.css';

const ui = defineI18nUI(i18n, {
  zh: {
    displayName: LANGS.zh.name,
    'Search(search trigger)': WORDS.zh.search,
    'On this page(table of contents)': '本页目录',
    'No Headings(table of contents)': '没有标题',
    'No results found(search dialog)': '没有找到',
    'Next Page(pagination)': '下一页',
    'Previous Page(pagination)': '上一页',
    'Choose a language(language switcher)': '语言',
    'Edit on GitHub(edit page)': WORDS.zh.source,
    'Copy Text(code block)(aria-label)': '复制',
    'Copied Text(code block)(aria-label)': '已复制',
    'Open Search(search trigger)(aria-label)': WORDS.zh.search,
    'Close Search(search dialog)(aria-label)': '关闭',
    'Light(theme switcher)(aria-label)': '浅色',
    'Dark(theme switcher)(aria-label)': '深色',
  },
  en: { displayName: LANGS.en.name },
});

export const viewport: Viewport = {
  themeColor: [
    { media: '(prefers-color-scheme: light)', color: '#f6f4ef' },
    { media: '(prefers-color-scheme: dark)', color: '#171615' },
  ],
};

/** The html of a docs page in lang; each language is its own root layout. */
export function Root({ lang, children }: { lang: Lang; children: ReactNode }) {
  return (
    <html lang={LANGS[lang].html} suppressHydrationWarning>
      <body className="flex min-h-screen flex-col">
        <RootProvider i18n={ui.provider(lang)} search={{ SearchDialog: DocsSearchDialog }}>
          {children}
        </RootProvider>
      </body>
    </html>
  );
}
