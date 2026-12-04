// the head of every view: what it shows on the left, its own actions on the right, and last back
// to the host's result and refresh, always there and in one place, away from what a click opens;
// each is disabled where it does nothing
import { ArrowLeftIcon, RotateCwIcon } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { CardHeader } from "@/components/ui/card";
import { Spinner } from "@/components/ui/spinner";

function Icon({ Glyph, label, onClick }) {
  return (
    <Button
      variant="outline"
      size="icon-sm"
      disabled={!onClick}
      onClick={onClick || undefined}
      aria-label={label}
      title={label}
    >
      <Glyph />
    </Button>
  );
}

// busy is what runs, as a spinner names it; back and refresh are what a click does, or nothing
export default function ViewHeader({ children, actions, busy, back, refresh }) {
  const { t } = useTranslation();
  return (
    <CardHeader className="flex items-center justify-between gap-2">
      <div className="min-w-0">{children}</div>
      <div className="flex flex-none items-center gap-2">
        {busy && <Spinner aria-label={busy} className="text-muted-foreground" />}
        {actions}
        {/* framed alike, so an arrow and a circle look the same size */}
        <div className="flex items-center gap-1">
          <Icon Glyph={ArrowLeftIcon} label={t("common.back")} onClick={back} />
          <Icon Glyph={RotateCwIcon} label={t("common.refresh")} onClick={refresh} />
        </div>
      </div>
    </CardHeader>
  );
}
