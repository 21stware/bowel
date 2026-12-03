'use client';
/**
 * The search dialog, and the one place that chooses where search runs.
 *
 * NEXT_PUBLIC_DOCS_SEARCH (DOCS_SEARCH at build time, see next.config.mjs):
 * - "static" (default): the index built by app/api/search.json/route.ts is a file
 *   on the site, downloaded once and searched in the browser. Nothing leaves
 *   the page.
 * - "fetch": queries go to NEXT_PUBLIC_DOCS_SEARCH_API, a server that answers
 *   in Fumadocs' search format (`?query=…&locale=…` → SortedResult[]). That is
 *   the seam for a hosted or semantic search, e.g. a Worker with embeddings.
 */
import { useI18n } from 'fumadocs-ui/contexts/i18n';
import type { SharedProps } from 'fumadocs-ui/contexts/search';
import {
  SearchDialog,
  SearchDialogClose,
  SearchDialogContent,
  SearchDialogHeader,
  SearchDialogIcon,
  SearchDialogInput,
  SearchDialogList,
  SearchDialogOverlay,
} from 'fumadocs-ui/components/dialog/search';
import { useDocsSearch } from 'fumadocs-core/search/client';
import { staticClient } from 'fumadocs-core/search/client/orama-static';
import { fetchClient } from 'fumadocs-core/search/client/fetch';
import { useMemo } from 'react';

const KIND = process.env.NEXT_PUBLIC_DOCS_SEARCH ?? 'static';
const API = process.env.NEXT_PUBLIC_DOCS_SEARCH_API ?? '/api/search.json';

export default function DocsSearchDialog(props: SharedProps) {
  // Each language searches its own pages: the index holds both, by locale.
  const { locale } = useI18n();
  const client = useMemo(
    () => (KIND === 'fetch' ? fetchClient({ api: API, locale }) : staticClient({ from: API, locale })),
    [locale],
  );
  const search = useDocsSearch({ client });
  return (
    <SearchDialog {...search} {...props}>
      <SearchDialogOverlay />
      <SearchDialogContent>
        <SearchDialogHeader>
          <SearchDialogIcon />
          <SearchDialogInput />
          <SearchDialogClose />
        </SearchDialogHeader>
        <SearchDialogList />
      </SearchDialogContent>
    </SearchDialog>
  );
}
