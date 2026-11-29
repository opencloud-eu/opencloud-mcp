// what happened to a file, folder or space as list_activities gives it, newest first: who, what
// and when, each with the avatar of who did it
import { ActivityIcon } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Mark, Moment, Timeline } from "./Timeline";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import { date, initials } from "@/shared/format";
import Nothing from "@/shared/Nothing";

export default function Activities({ history }) {
  const { t } = useTranslation();
  if (!history.activities.length) {
    return <Nothing Icon={ActivityIcon}>{t("history.nothingHappened")}</Nothing>;
  }

  return (
    <Timeline>
      {history.activities.map((a) => (
        <Moment
          key={a.id}
          mark={
            a.by ? (
              <Avatar>
                <AvatarFallback>{initials(a.by)}</AvatarFallback>
              </Avatar>
            ) : (
              <Mark Icon={ActivityIcon} />
            )
          }
        >
          <span>{a.message}</span>
          <span className="text-xs text-muted-foreground">{date(a.when)}</span>
        </Moment>
      ))}
    </Timeline>
  );
}
