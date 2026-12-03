import { metadata, page, params } from '@/components/page';

export const dynamicParams = false;
export const generateStaticParams = params;
export const generateMetadata = metadata('en');
export default page('en');
