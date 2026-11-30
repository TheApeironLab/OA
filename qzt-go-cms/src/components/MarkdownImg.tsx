/**
 * markdown 正文图片:统一懒加载(react-markdown components.img 覆盖用)。
 * 正文图永远在首屏内容之下,懒加载不伤 LCP;decoding=async 避免解码阻塞主线程。
 */
export function MarkdownImg(props: React.ImgHTMLAttributes<HTMLImageElement>) {
  // eslint-disable-next-line @next/next/no-img-element
  return <img {...props} loading="lazy" decoding="async" />;
}
