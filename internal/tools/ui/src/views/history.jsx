// the history of a file, folder or space in one view, as list_versions, read_version and
// list_activities give it, and the user's notifications, under the name of the item, its space
// and folder
import { ExternalLinkIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { Spinner } from "@/components/ui/spinner";
import Activities from "@/history/Activities";
import Changes from "@/history/Changes";
import Notifications from "@/history/Notifications";
import Versions from "@/history/Versions";
import { itemName, itemPlace } from "@/shared/format";
import ViewFrame from "@/shared/ViewFrame";
import { useView } from "@/shared/view";

// which tool's result it is, by what it holds, and what its page is called
const pages = [
  [(r) => Array.isArray(r.versions), "Versions", Versions],
  [(r) => typeof r.version === "string", "Version", Changes],
  [(r) => Array.isArray(r.activities), "Activity", Activities],
  [(r) => Array.isArray(r.notifications), "Notifications", Notifications],
];
const pageOf = (r) => pages.find(([is]) => is(r));

export default function History() {
  const { app, result, error } = useView("history");
  // the notifications left after a dismissal in place, over the host's result
  const [opened, setOpened] = useState(null);
  const [failed, setFailed] = useState("");
  const [busy, setBusy] = useState(false);

  // a new result of the host replaces whatever was changed in place
  useEffect(() => setOpened(null), [result]);

  const shown = opened ?? result;
  const page = shown && pageOf(shown);
  const [, title, Page] = page ?? [];
  // list_versions has the link with the file now, read_version beside its text
  const link = shown?.current?.link ?? shown?.link;

  // the host asks the user before dismiss_notifications, as it changes something
  const dismiss = async (id) => {
    setFailed("");
    setBusy(true);
    try {
      const r = await app.callServerTool({ name: "dismiss_notifications", arguments: { ids: [id] } });
      if (r.isError || !r.structuredContent) {
        setFailed(r.content?.find((c) => c.type === "text")?.text ?? "OpenCloud gave nothing to show.");
        return;
      }
      setOpened(r.structuredContent);
    } catch (e) {
      setFailed(`OpenCloud could not be reached: ${e.message}`);
    } finally {
      setBusy(false);
    }
  };

  return (
    <ViewFrame ready={!!shown} error={error} waiting="Waiting for OpenCloud...">
      {page && (
        <Card aria-busy={busy}>
          <CardHeader className="flex items-center justify-between gap-2">
            {shown.space ? (
              <div className="grid min-w-0">
                <span className="truncate font-semibold">{itemName(shown)}</span>
                <span className="truncate text-xs text-muted-foreground">{itemPlace(shown)}</span>
              </div>
            ) : (
              <span className="font-semibold">{title}</span>
            )}
            <div className="flex shrink-0 items-center gap-2">
              {busy && <Spinner aria-label="Dismissing..." className="text-muted-foreground" />}
              {shown.space && <Badge variant="secondary">{title}</Badge>}
              {link && (
                <Button variant="ghost" size="sm" onClick={() => app.openLink({ url: link })}>
                  <ExternalLinkIcon /> Open in OpenCloud
                </Button>
              )}
            </div>
          </CardHeader>
          <CardContent className="grid gap-3">
            {failed && (
              <p role="alert" className="rounded-lg bg-error-container px-3 py-2 text-on-error-container">
                {failed}
              </p>
            )}
            <Page history={shown} dismiss={app?.getHostCapabilities()?.serverTools && dismiss} />
          </CardContent>
        </Card>
      )}
    </ViewFrame>
  );
}
