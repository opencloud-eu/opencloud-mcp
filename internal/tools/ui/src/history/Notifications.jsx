// the user's notifications as list_notifications gives them, newest first, each with what it is
// about and when, and a button that dismisses it when the host lets the view call tools
import { BellIcon, XIcon } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Mark, Moment, Timeline } from "./Timeline";
import { Button } from "@/components/ui/button";
import { date } from "@/shared/format";
import Nothing from "@/shared/Nothing";

export default function Notifications({ history, dismiss }) {
  const { t } = useTranslation();
  if (!history.notifications.length) {
    return <Nothing Icon={BellIcon}>{t("history.noNotifications")}</Nothing>;
  }

  return (
    <Timeline>
      {history.notifications.map((n) => (
        <Moment key={n.id} mark={<Mark Icon={BellIcon} />}>
          <div className="flex items-start justify-between gap-2">
            <div className="grid min-w-0 gap-0.5">
              <span className="font-medium">{n.subject}</span>
              <span>{n.message}</span>
              <span className="text-xs text-muted-foreground">{date(n.when)}</span>
            </div>
            {dismiss && (
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={t("history.dismiss")}
                title={t("history.dismiss")}
                onClick={() => dismiss(n.id)}
              >
                <XIcon />
              </Button>
            )}
          </div>
        </Moment>
      ))}
    </Timeline>
  );
}
