// a space's quota as a bar and its text, the bar in the error color once the space is nearly full
import { Progress } from "@/components/ui/progress";
import { cn } from "cn";
import { useTranslation } from "react-i18next";

export default function Quota({ use, className }) {
  const { t } = useTranslation();
  return (
    <span className={cn("grid gap-1", className)}>
      <Progress
        value={use.share * 100}
        aria-label={t("common.quotaUsed")}
        // the track in the border color, as the muted one vanishes on a card in the dark theme
        className={cn(
          "**:data-[slot=progress-track]:bg-border",
          use.full && "**:data-[slot=progress-indicator]:bg-destructive",
        )}
      />
      {use.text}
    </span>
  );
}
