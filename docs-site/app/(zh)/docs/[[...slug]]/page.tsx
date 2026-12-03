import { metadata, page, params } from '@/components/page';

export const dynamicParams = false;
export const generateStaticParams = params;
export const generateMetadata = metadata('zh');
export default page('zh');
