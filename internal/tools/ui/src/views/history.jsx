// the history of a file, folder or space in one view, as list_versions, read_version and
// list_activities give it, and the user's notifications, under the name of the item, its space
// and folder
import { ExternalLinkIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import Activities from "@/history/Activities";
import Changes from "@/history/Changes";
import Notifications from "@/history/Notifications";
import Versions from "@/history/Versions";
import { itemName, itemPlace } from "@/shared/format";
import ViewFrame from "@/shared/ViewFrame";
import ViewHeader from "@/shared/ViewHeader";
import { useCall, useView } from "@/shared/view";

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
export function HistoryView({ app, can, result, again, error }) {
  const { t } = useTranslation();
  // the notifications left after a dismissal in place, over the host's result
  const [opened, setOpened] = useState(null);
  // the host's result as a refresh gave it anew
  const [fresh, setFresh] = useState(null);
  const { busy, failed, note, clear, call } = useCall(app);

  // a new result of the host replaces whatever was changed or refreshed in place
  useEffect(() => {
    setOpened(null);
    setFresh(null);
  }, [result]);

  const start = fresh ?? result;
  const shown = opened ?? start;
  const page = shown && pageOf(shown);
  const [, word, Page] = page ?? [];
  const title = word && t(`history.${word}`);
  // list_versions has the link with the file now, read_version beside its text
  const link = shown?.current?.link ?? shown?.link;

  // the host asks the user before dismiss_notifications, as it changes something
  const dismiss = async (id) => {
    const r = await call("dismiss_notifications", { ids: [id] });
    if (r) {
      setOpened(r.structuredContent);
    }
  };

  // the host's result is still here, so going back calls nothing
  const back =
    opened &&
    (() => {
      setOpened(null);
      clear();
    });
  // every tool of the view reads but the dismissal, whose notifications list_notifications gives
  // anew, so a refresh gives the host's result anew and leaves what was changed in place
  const refresh =
    again &&
    can(again.name) &&
    (async () => {
      const r = await call(again.name, again.arguments);
      if (r) {
        setOpened(null);
        setFresh(r.structuredContent);
      }
    });

  return (
    <ViewFrame ready={!!shown} error={error} waiting={t("common.waiting")}>
      {page && (
        <Card aria-busy={busy}>
          <ViewHeader
            busy={busy && t("common.waiting")}
            back={back}
            refresh={refresh}
            actions={
              <>
                {shown.space && <Badge variant="secondary">{title}</Badge>}
                {link && (
                  <Button variant="ghost" size="sm" onClick={() => app.openLink({ url: link })}>
                    <ExternalLinkIcon /> {t("common.openInOpenCloud")}
                  </Button>
                )}
              </>
            }
          >
            {shown.space ? (
              <div className="grid min-w-0">
                <span className="truncate font-semibold">{itemName(shown)}</span>
                <span className="truncate text-xs text-muted-foreground">{itemPlace(shown)}</span>
              </div>
            ) : (
              <span className="font-semibold">{title}</span>
            )}
          </ViewHeader>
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
