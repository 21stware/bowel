import type { ReactNode } from 'react';
import { Root } from '@/components/root';

export { viewport } from '@/components/root';

export default function Layout({ children }: { children: ReactNode }) {
  return <Root lang="en">{children}</Root>;
}
