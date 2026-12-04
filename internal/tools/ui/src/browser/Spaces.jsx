// the spaces of list_spaces as tiles, like the spaces overview of OpenCloud's web UI
import { LayoutGridIcon } from "lucide-react";
import { cn } from "cn";
import { useTranslation } from "react-i18next";
import { Badge } from "@/components/ui/badge";
import Quota from "@/shared/Quota";
import SpaceImage from "@/shared/SpaceImage";
import { kind, quota } from "@/shared/space";
import Nothing from "@/shared/Nothing";

// the personal space first, then the project spaces by name with the disabled ones last, then the rest
const rank = (s) => (s.type === "personal" ? 0 : s.type === "project" ? (s.disabled ? 2 : 1) : 3);

export default function Spaces({ spaces, nav }) {
  const { t } = useTranslation();
  const tiles = [...spaces]
    .sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name))
    .map((s) => ({ ...s, kind: kind(s.type), use: quota(s.quota), open: nav.space(s.id) ?? nav.link(s.link) }));

  if (!tiles.length) {
    return <Nothing Icon={LayoutGridIcon}>{t("browser.noSpaces")}</Nothing>;
  }

  return (
    <ul className="grid grid-cols-[repeat(auto-fill,minmax(12rem,1fr))] gap-4">
      {tiles.map((s) => (
        <li key={s.id} className="flex">
          {/* hovered by its border, as the surface containers are white in the light theme too */}
          <button
            type="button"
            disabled={!s.open}
            onClick={s.open}
            className={cn(
              "flex w-full flex-col gap-2 rounded-xl border bg-card p-3 text-start text-card-foreground enabled:hover:border-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary",
              s.disabled && "opacity-60",
            )}
          >
            <SpaceImage className="h-22" />
            <span className="flex items-start justify-between gap-2">
              <span className="min-w-0 font-semibold wrap-anywhere">{s.name}</span>
              <Badge variant="secondary">{s.disabled ? t("browser.disabled") : s.vault ? t("browser.vault") : s.kind}</Badge>
            </span>
            {s.description && <span className="text-sm text-muted-foreground">{s.description}</span>}
            {s.use && !s.disabled && <Quota use={s.use} className="mt-auto text-xs text-muted-foreground" />}
          </button>
        </li>
      ))}
    </ul>
  );
}
