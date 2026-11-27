// a document or a section of it, as read_file and read_section give it: markdown as markdown, any
// other text as written, under its space and folder, with a button that opens it in OpenCloud
import { ExternalLinkIcon } from "lucide-react";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import ViewFrame from "@/shared/ViewFrame";
import { useView } from "@/shared/view";

// the file's name, and the space and folder it is in
const name = (p) => p.slice(p.lastIndexOf("/") + 1);
const where = (r) => [r.space?.name, r.path.slice(0, Math.max(0, r.path.lastIndexOf("/")))].filter(Boolean).join(" / ");

const isMarkdown = (r) => r.mimeType === "text/markdown" || /\.(md|markdown)$/i.test(r.path);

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
      <button type="button" onClick={() => open(href)} className="cursor-pointer text-primary underline underline-offset-4">
        {children}
      </button>
    ) : (
      <span>{children}</span>
    ),
  img: ({ alt }) => <span className="text-muted-foreground">{alt}</span>,
});

export default function Document() {
  const { app, result, error } = useView("document");
  const open = (url) => app.openLink({ url });

  return (
    <ViewFrame ready={!!result} error={error} waiting="Waiting for OpenCloud...">
      {result && (
        <Card>
          <CardHeader className="flex items-center justify-between gap-2">
            <div className="grid min-w-0">
              <span className="truncate font-semibold">{name(result.path)}</span>
              <span className="truncate text-xs text-muted-foreground">
                {where(result)}
              </span>
            </div>
            {result.link && (
              <Button variant="ghost" size="sm" onClick={() => open(result.link)}>
                <ExternalLinkIcon /> Open in OpenCloud
              </Button>
            )}
          </CardHeader>
          <CardContent>
            {isMarkdown(result) ? (
              <div className="min-w-0 break-words">
                <Markdown remarkPlugins={[remarkGfm]} components={elements(open)}>{result.text}</Markdown>
              </div>
            ) : (
              <pre className="overflow-x-auto font-mono text-sm whitespace-pre-wrap">{result.text}</pre>
            )}
          </CardContent>
        </Card>
      )}
    </ViewFrame>
  );
}
