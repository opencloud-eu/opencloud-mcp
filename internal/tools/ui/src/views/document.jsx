// a document or a section of it, as read_file and read_section give it: markdown as markdown, any
// other text as written; or the picture preview_image gives of a file; under its space and folder,
// with a button that opens it in OpenCloud
import { ExternalLinkIcon } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import Text from "@/shared/Text";
import ViewFrame from "@/shared/ViewFrame";
import { useView } from "@/shared/view";

// the file's name, and the space and folder it is in
const name = (p) => p.slice(p.lastIndexOf("/") + 1);
const where = (r) => [r.space?.name, r.path.slice(0, Math.max(0, r.path.lastIndexOf("/")))].filter(Boolean).join(" / ");

export default function Document() {
  const { app, result, content, error } = useView("document");
  const { t } = useTranslation();
  const open = (url) => app.openLink({ url });
  const picture = result?.pictured && content.find((c) => c.type === "image");

  return (
    <ViewFrame ready={!!result} error={error} waiting={t("common.waiting")}>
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
                <ExternalLinkIcon /> {t("common.openInOpenCloud")}
              </Button>
            )}
          </CardHeader>
          <CardContent>
            {/* a frame grows with its content, so a picture's height in vh would shrink with it */}
            {picture ? (
              <img
                src={`data:${picture.mimeType};base64,${picture.data}`}
                alt={name(result.path)}
                className="mx-auto max-h-[32rem] max-w-full rounded-md object-contain"
              />
            ) : (
              <Text text={result.text} mimeType={result.mimeType} path={result.path} open={open} />
            )}
          </CardContent>
        </Card>
      )}
    </ViewFrame>
  );
}
