import type { ReactNode } from 'react';
import { Layout } from '@/components/layout';

export default function DocsLayout({ children }: { children: ReactNode }) {
  return <Layout lang="zh">{children}</Layout>;
}
