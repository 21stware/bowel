/** A static export: `next build` writes out/, which scripts/build-site.py lays over the landing page. */
export default {
  output: 'export',
  trailingSlash: true, // /docs/install/index.html, the addresses the site always had
  images: { unoptimized: true },
  reactStrictMode: true,
  env: {
    // Which search client the docs use; see components/search.tsx.
    NEXT_PUBLIC_DOCS_SEARCH: process.env.DOCS_SEARCH ?? 'static',
    NEXT_PUBLIC_DOCS_SEARCH_API: process.env.DOCS_SEARCH_API ?? '/api/search.json',
  },
};
