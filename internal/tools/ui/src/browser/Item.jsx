// a file or folder of get_item, laid out like the details panel of OpenCloud's web UI: what it is,
// its size, change, tags and shares, what the user may do with it, and what OpenCloud read of a
// photo, an image or a recording
import { useTranslation } from "react-i18next";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { base, dir, icon } from "./files";
import { date } from "@/shared/format";
import { bytes } from "@/shared/space";

// what a permission lets the user do, in OpenCloud's words; the others say nothing new
const may = {
  "content/read": "read",
  "upload/create": "edit",
  "children/create": "add",
  "path/update": "move",
  "standard/delete": "delete",
  "permissions/create": "share",
  "versions/update": "versions",
};

// a photo's, image's or recording's details, the ones OpenCloud read
const media = (it) =>
  [
    ["dimensions", it.image?.width && it.image?.height && `${it.image.width} x ${it.image.height}`],
    ["camera", [it.photo?.cameraMake, it.photo?.cameraModel].filter(Boolean).join(" ")],
    ["taken", it.photo?.takenDateTime && date(it.photo.takenDateTime)],
    ["artist", it.audio?.artist],
    ["album", it.audio?.album],
    ["title", it.audio?.title],
    ["location", it.location && `${it.location.latitude}, ${it.location.longitude}`],
  ].filter(([, v]) => v);

const Term = ({ label, children }) => (
  <div className="grid gap-1">
    <dt className="text-xs text-muted-foreground">{label}</dt>
    <dd>{children}</dd>
  </div>
);

const Badges = ({ of }) => (
  <span className="flex flex-wrap gap-1">
    {of.map((t) => (
      <Badge key={t} variant="secondary">
        {t}
      </Badge>
    ))}
  </span>
);

export default function Item({ item, nav }) {
  const { t } = useTranslation();
  const Icon = icon(item);
  const name = base(item.path) || item.spaceName;
  // OpenCloud grants children/create on a file too, where nothing can be added
  const allowed = (item.permissions ?? [])
    .filter((p) => item.folder || p !== "children/create")
    .filter((p) => may[p])
    .map((p) => t(`browser.may.${may[p]}`));
  const folder = item.path && nav.folder(item.space, item.folder ? item.path : dir(item.path));
  const app = !item.folder && nav.app(item.space, item.path);
  const open = nav.link(item.link);

  return (
    <div className="grid gap-4">
      <div className="flex items-center gap-3">
        <Icon className={item.folder ? "size-8 shrink-0 text-primary" : "size-8 shrink-0 text-muted-foreground"} />
        <h2 className="min-w-0 flex-1 truncate text-xl font-semibold">{name}</h2>
        {item.favorite && <Badge>{t("browser.favorite")}</Badge>}
      </div>

      <dl className="grid grid-cols-2 gap-3">
        <Term label={t("browser.type")}>{item.folder ? t("browser.folder") : item.mimeType}</Term>
        {!item.folder && <Term label={t("files.size")}>{bytes(item.size ?? 0)}</Term>}
        <Term label={t("files.modified")}>{date(item.modified)}</Term>
        <Term label={t("common.space")}>{item.spaceName}</Term>
        {!!item.tags?.length && (
          <Term label={t("files.tags")}>
            <Badges of={item.tags} />
          </Term>
        )}
        {!!item.shared?.length && (
          <Term label={t("browser.sharedBy")}>
            <Badges of={item.shared} />
          </Term>
        )}
        {!!allowed.length && (
          <Term label={t("browser.youMay")}>
            <Badges of={allowed} />
          </Term>
        )}
        {media(item).map(([label, v]) => (
          <Term key={label} label={t(`browser.media.${label}`)}>
            {v}
          </Term>
        ))}
      </dl>

      {(folder || app || open) && (
        <div className="flex flex-wrap justify-end gap-2">
          {folder && (
            <Button variant="outline" onClick={folder}>
              {item.folder ? t("browser.browse") : t("browser.showInFolder")}
            </Button>
          )}
          {app && (
            <Button variant="outline" onClick={app}>
              {t("files.openInApp")}
            </Button>
          )}
          {open && <Button onClick={open}>{t("common.openInOpenCloud")}</Button>}
        </div>
      )}
    </div>
  );
}
