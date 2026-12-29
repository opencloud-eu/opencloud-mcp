// a document's text as the views show it: markdown as markdown, any other text as written
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";

const isMarkdown = (mimeType, path) => mimeType === "text/markdown" || /\.(md|markdown)$/i.test(path);

// an element of the markdown with its classes, without the syntax node react-markdown hands it
const styled =
  (Tag, className) =>
  ({ node: _, ...props }) => <Tag className={className} {...props} />;

// markdown in the view's type, as Tailwind resets every element; a link opens through the host, as
// the sandboxed frame follows none, and an image shows its words, as the view fetches nothing
const elements = (open) => ({
  h1: styled("h1", "mt-6 mb-3 text-2xl font-semibold first:mt-0"),
  h2: styled("h2", "mt-6 mb-2 text-xl font-semibold first:mt-0"),
  h3: styled("h3", "mt-5 mb-2 text-lg font-semibold first:mt-0"),
  h4: styled("h4", "mt-4 mb-2 font-semibold first:mt-0"),
  p: styled("p", "my-3 leading-relaxed"),
  ul: styled("ul", "my-3 list-disc ps-6"),
  ol: styled("ol", "my-3 list-decimal ps-6"),
  li: styled("li", "my-1"),
  blockquote: styled("blockquote", "my-3 border-s-4 border-border ps-4 text-muted-foreground"),
  hr: styled("hr", "my-6 border-border"),
  table: ({ node: _, ...props }) => (
    <div className="my-3 overflow-x-auto">
      <table className="w-full border-collapse text-sm" {...props} />
    </div>
  ),
  th: styled("th", "border-b border-border px-2 py-1 text-start font-semibold"),
  td: styled("td", "border-b border-border px-2 py-1 align-top"),
  del: styled("del", "text-muted-foreground"),
  pre: styled("pre", "my-3 overflow-x-auto rounded-lg bg-muted p-3 font-mono text-sm"),
  code: styled("code", "rounded bg-muted px-1 font-mono text-sm in-[pre]:bg-transparent in-[pre]:p-0"),
  a: ({ href, children }) =>
    /^https?:\/\//.test(href ?? "") ? (
      <button type="button" onClick={() => open(href)} className="text-primary underline underline-offset-4">
        {children}
      </button>
    ) : (
      <span>{children}</span>
    ),
  img: ({ alt }) => <span className="text-muted-foreground">{alt}</span>,
});

// open follows a link through the host
export default function Text({ text, mimeType, path, open }) {
  return isMarkdown(mimeType, path) ? (
    <div className="min-w-0 break-words">
      <Markdown remarkPlugins={[remarkGfm]} components={elements(open)}>
        {text}
      </Markdown>
    </div>
  ) : (
    <pre className="overflow-x-auto font-mono text-sm whitespace-pre-wrap">{text}</pre>
  );
}
