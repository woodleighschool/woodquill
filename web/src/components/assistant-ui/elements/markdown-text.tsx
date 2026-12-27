import { MarkdownTextPrimitive, memoizeMarkdownComponents } from "@assistant-ui/react-markdown";
import { memo } from "react";
import rehypeKatex from "rehype-katex";
import remarkGfm from "remark-gfm";
import remarkMath from "remark-math";

import { LinkedText, Reference } from "@features/chat/resource-links";

import "katex/dist/katex.min.css";

const components = memoizeMarkdownComponents({
  a: Reference,
  p: ({ children }) => (
    <p>
      <LinkedText>{children}</LinkedText>
    </p>
  ),
  li: ({ children }) => (
    <li>
      <LinkedText>{children}</LinkedText>
    </li>
  ),
  strong: ({ children }) => (
    <strong>
      <LinkedText>{children}</LinkedText>
    </strong>
  ),
  em: ({ children }) => (
    <em>
      <LinkedText>{children}</LinkedText>
    </em>
  ),
  img: ({ alt }) => <>{alt}</>,
  table: ({ children }) => (
    <div className="max-w-full overflow-x-auto">
      <table className="w-full border-collapse text-left text-sm">{children}</table>
    </div>
  ),
  pre: ({ children }) => (
    <pre className="max-w-full overflow-x-auto rounded-lg bg-muted p-4 text-sm/relaxed">
      {children}
    </pre>
  ),
});

export const MarkdownText = memo(function MarkdownText() {
  return (
    <MarkdownTextPrimitive
      skipHtml
      remarkPlugins={[remarkGfm, remarkMath]}
      rehypePlugins={[
        [rehypeKatex, { trust: false, strict: "ignore", maxSize: 20, maxExpand: 500 }],
      ]}
      components={components}
      className="min-w-0 space-y-3 text-base/7 wrap-anywhere [&_.katex-display]:overflow-x-auto [&_:is(h1,h2,h3,h4)]:font-semibold [&_blockquote]:border-l-2 [&_blockquote]:pl-4 [&_blockquote]:text-muted-foreground [&_h1]:text-xl [&_h2]:text-lg [&_h3]:text-base [&_li]:my-1 [&_ol]:list-decimal [&_ol]:pl-6 [&_p]:max-w-[68ch] [&_p_code]:rounded-sm [&_p_code]:bg-muted [&_p_code]:px-1 [&_p_code]:text-sm [&_td]:border [&_td]:p-2 [&_th]:border [&_th]:bg-muted [&_th]:p-2 [&_ul]:list-disc [&_ul]:pl-6"
    />
  );
});
