import { memo } from "react";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { api } from "../services/api";

function releaseUrl(value: string, base: string) {
  // Footnote references stay within the notes; other relative links belong to
  // the GitHub release, never the desktop application's URL.
  if (/^#user-content-fn(?:ref)?-/.test(value)) return value;
  if (!value) return "";
  try {
    const url = new URL(value, base);
    return url.protocol === "https:" || url.protocol === "http:" ? url.href : "";
  } catch {
    return "";
  }
}

// Progress polling must not reparse an unchanged release body.
export default memo(function ReleaseNotes({
  notes,
  releasePage,
}: {
  notes: string;
  releasePage: string;
}) {
  return (
    <div className="release-markdown">
      <Markdown
        remarkPlugins={[remarkGfm]}
        skipHtml
        urlTransform={(url) => releaseUrl(url, releasePage)}
        components={{
          h1: ({ node: _node, ...props }) => <h3 {...props} />,
          h2: ({ node: _node, ...props }) => <h3 {...props} />,
          h3: ({ node: _node, ...props }) => <h4 {...props} />,
          h4: ({ node: _node, ...props }) => <h5 {...props} />,
          a: ({ node: _node, href, ...props }) => {
            if (!href) return <span>{props.children}</span>;
            if (href.startsWith("#")) return <a {...props} href={href} />;
            return (
              <a
                {...props}
                href={href}
                target="_blank"
                rel="noopener noreferrer"
                onClick={(event) => {
                  event.preventDefault();
                  api.openReleaseLink(href);
                }}
              />
            );
          },
          img: ({ src, alt, title }) =>
            src ? (
              <img
                src={src}
                alt={alt ?? ""}
                title={title}
                loading="lazy"
                decoding="async"
                referrerPolicy="no-referrer"
              />
            ) : (
              <span>{alt}</span>
            ),
          table: ({ children }) => (
            <div className="release-table-scroll">
              <table>{children}</table>
            </div>
          ),
        }}
      >
        {notes}
      </Markdown>
    </div>
  );
});
