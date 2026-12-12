"use client";

import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";

// Raw HTML in notes is not rendered (react-markdown's default), and links open safely.
export function Markdown({ children }: { children: string }) {
  return (
    <div className="md text-sm">
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        components={{ a: ({ href, children }) => <a href={href} target="_blank" rel="noreferrer noopener">{children}</a> }}
      >
        {children}
      </ReactMarkdown>
    </div>
  );
}
