// the history of a file, folder or space in one view, as list_versions, read_version and
// list_activities give it, and the user's notifications, under the name of the item, its space
// and folder
import { ExternalLinkIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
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
import { notRun, useView } from "@/shared/view";

// which tool's result it is, by what it holds, and the word of its title
const pages = [
  [(r) => Array.isArray(r.versions), "versions", Versions],
  [(r) => typeof r.version === "string", "version", Changes],
  [(r) => Array.isArray(r.activities), "activity", Activities],
  [(r) => Array.isArray(r.notifications), "notifications", Notifications],
];
const pageOf = (r) => pages.find(([is]) => is(r));

// the view as the host connects it
export default function History() {
  return <HistoryView {...useView("history")} />;
}

// HistoryView is the view of a result, apart from the host it comes through
export function HistoryView({ app, can, result, error }) {
  const { t } = useTranslation();
  // the notifications left after a dismissal in place, over the host's result
  const [opened, setOpened] = useState(null);
  const [failed, setFailed] = useState("");
  // a call the host did not run, which leaves the page as it was
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);

  // a new result of the host replaces whatever was changed in place
  useEffect(() => setOpened(null), [result]);

  const shown = opened ?? result;
  const page = shown && pageOf(shown);
  const [, word, Page] = page ?? [];
  const title = word && t(`history.${word}`);
  // list_versions has the link with the file now, read_version beside its text
  const link = shown?.current?.link ?? shown?.link;

  // the host asks the user before dismiss_notifications, as it changes something
  const dismiss = async (id) => {
    setFailed("");
    setNote("");
    setBusy(true);
    try {
      const r = await app.callServerTool({ name: "dismiss_notifications", arguments: { ids: [id] } });
      if (notRun(r)) {
        setNote(t("common.notRun"));
        return;
      }
      if (r.isError || !r.structuredContent) {
        setFailed(r.content?.find((c) => c.type === "text")?.text ?? t("common.nothing"));
        return;
      }
      setOpened(r.structuredContent);
    } catch (e) {
      setFailed(t("common.unreachable", { reason: e.message }));
    } finally {
      setBusy(false);
    }
  };

  return (
    <ViewFrame ready={!!shown} error={error} waiting={t("common.waiting")}>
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
              {busy && <Spinner aria-label={t("history.dismissing")} className="text-muted-foreground" />}
              {shown.space && <Badge variant="secondary">{title}</Badge>}
              {link && (
                <Button variant="ghost" size="sm" onClick={() => app.openLink({ url: link })}>
                  <ExternalLinkIcon /> {t("common.openInOpenCloud")}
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
            {note && (
              <p role="status" className="text-sm text-muted-foreground">
                {note}
              </p>
            )}
            <Page history={shown} dismiss={can("dismiss_notifications") && dismiss} />
          </CardContent>
        </Card>
      )}
    </ViewFrame>
  );
}
