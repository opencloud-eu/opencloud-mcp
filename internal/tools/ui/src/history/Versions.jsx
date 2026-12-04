// the versions of a file as list_versions gives them: the file as it is now on top, then each
// earlier version, newest first, with its size and when it was written
import { FileClockIcon, FileIcon } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Mark, Moment, Timeline } from "./Timeline";
import { date } from "@/shared/format";
import { bytes } from "@/shared/space";

const When = ({ at, size }) => (
  <span className="text-xs text-muted-foreground">
    {[date(at), bytes(size ?? 0)].filter(Boolean).join(", ")}
  </span>
);

export default function Versions({ history }) {
  const { t } = useTranslation();
  const { current, versions } = history;

  return (
    <Timeline>
      {current && (
        <Moment mark={<Mark Icon={FileIcon} now />}>
          <span className="font-medium">{t("history.current")}</span>
          <When at={current.modified} size={current.size} />
        </Moment>
      )}
      {versions.map((v, i) => (
        <Moment key={v.key} mark={<Mark Icon={FileClockIcon} />}>
          <span>{t("history.numbered", { n: versions.length - i })}</span>
          <When at={v.written} size={v.size} />
        </Moment>
      ))}
      {!versions.length && (
        <Moment mark={<Mark Icon={FileClockIcon} />}>
          <span className="text-muted-foreground">{t("history.noVersions")}</span>
        </Moment>
      )}
    </Timeline>
  );
}
