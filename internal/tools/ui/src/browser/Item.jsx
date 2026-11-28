// a file or folder of get_item, laid out like the details panel of OpenCloud's web UI: what it is,
// its size, change, tags and shares, what the user may do with it, and what OpenCloud read of a
// photo, an image or a recording
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { base, dir, icon } from "./files";
import { date } from "@/shared/format";
import { bytes } from "@/shared/space";

// what a permission lets the user do, in OpenCloud's words; the others say nothing new
const may = {
  "content/read": "Read",
  "upload/create": "Edit",
  "children/create": "Add",
  "path/update": "Move",
  "standard/delete": "Delete",
  "permissions/create": "Share",
  "versions/update": "Restore versions",
};

// a photo's, image's or recording's details, the ones OpenCloud read
const media = (it) =>
  [
    ["Dimensions", it.image?.width && it.image?.height && `${it.image.width} x ${it.image.height}`],
    ["Camera", [it.photo?.cameraMake, it.photo?.cameraModel].filter(Boolean).join(" ")],
    ["Taken", it.photo?.takenDateTime && date(it.photo.takenDateTime)],
    ["Artist", it.audio?.artist],
    ["Album", it.audio?.album],
    ["Title", it.audio?.title],
    ["Location", it.location && `${it.location.latitude}, ${it.location.longitude}`],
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
  const Icon = icon(item);
  const name = base(item.path) || item.spaceName;
  // OpenCloud grants children/create on a file too, where nothing can be added
  const allowed = (item.permissions ?? [])
    .filter((p) => item.folder || p !== "children/create")
    .map((p) => may[p])
    .filter(Boolean);
  const folder = item.path && nav.folder(item.space, item.folder ? item.path : dir(item.path));
  const app = !item.folder && nav.app(item.space, item.path);
  const open = nav.link(item.link);

  return (
    <div className="grid gap-4">
      <div className="flex items-center gap-3">
        <Icon className={item.folder ? "size-8 shrink-0 text-primary" : "size-8 shrink-0 text-muted-foreground"} />
        <h2 className="min-w-0 flex-1 truncate text-xl font-semibold">{name}</h2>
        {item.favorite && <Badge>Favorite</Badge>}
      </div>

      <dl className="grid grid-cols-2 gap-3">
        <Term label="Type">{item.folder ? "Folder" : item.mimeType}</Term>
        {!item.folder && <Term label="Size">{bytes(item.size ?? 0)}</Term>}
        <Term label="Modified">{date(item.modified)}</Term>
        <Term label="Space">{item.spaceName}</Term>
        {!!item.tags?.length && (
          <Term label="Tags">
            <Badges of={item.tags} />
          </Term>
        )}
        {!!item.shared?.length && (
          <Term label="Shared by">
            <Badges of={item.shared} />
          </Term>
        )}
        {!!allowed.length && (
          <Term label="You may">
            <Badges of={allowed} />
          </Term>
        )}
        {media(item).map(([label, v]) => (
          <Term key={label} label={label}>
            {v}
          </Term>
        ))}
      </dl>

      {(folder || app || open) && (
        <div className="flex flex-wrap justify-end gap-2">
          {folder && (
            <Button variant="outline" onClick={folder}>
              {item.folder ? "Browse files" : "Show in folder"}
            </Button>
          )}
          {app && (
            <Button variant="outline" onClick={app}>
              Open in app
            </Button>
          )}
          {open && <Button onClick={open}>Open in OpenCloud</Button>}
        </div>
      )}
    </div>
  );
}
