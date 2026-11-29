// files as a table sortable by name, size and change, with their tags; a page says how a name opens
import { ArrowDownIcon, ArrowUpIcon, ChevronsUpDownIcon } from "lucide-react";
import { EllipsisVerticalIcon } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { bytes } from "@/shared/space";
import { date } from "@/shared/format";
import { base, dir } from "./files";

// the columns, with when as the date's: modified, or deleted in the trash
const columnsOf = (when, t) => [
  { key: "name", label: t("files.name"), by: (a, b) => base(a.path).localeCompare(base(b.path)) },
  { key: "size", label: t("files.size"), by: (a, b) => (a.size ?? 0) - (b.size ?? 0), className: "text-right" },
  { key: when.key, label: when.label ?? t("files.modified"), by: (a, b) => (a[when.key] ?? "").localeCompare(b[when.key] ?? "") },
];

const modified = { key: "modified" };

// rows are files and folders; first sorts before any column, like folders first; presorted rows
// keep their order until a header is clicked; the trash has no tags; menu gives a row's actions,
// each a label, an icon and what a click calls; marked rows are what a change made or changed
export default function FileTable({ rows, rowKey, name, first, presorted, when = modified, tags = true, menu, marked }) {
  const { t } = useTranslation();
  const [sort, setSort] = useState(presorted ? null : { key: "name", desc: false });
  const columns = columnsOf(when, t);

  const column = sort && columns.find((c) => c.key === sort.key);
  const sorted = column ? [...rows].sort((a, b) => first?.(a, b) || (sort.desc ? -1 : 1) * column.by(a, b)) : rows;

  return (
    <Table>
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          {columns.map((c) => {
            const on = sort?.key === c.key;
            const Arrow = !on ? ChevronsUpDownIcon : sort.desc ? ArrowDownIcon : ArrowUpIcon;
            return (
              <TableHead key={c.key} className={c.className} aria-sort={!on ? "none" : sort.desc ? "descending" : "ascending"}>
                <button
                  type="button"
                  onClick={() => setSort({ key: c.key, desc: on && !sort.desc })}
                  className="inline-flex items-center gap-1 rounded hover:text-primary focus-visible:outline-2 focus-visible:outline-primary"
                >
                  {c.label}
                  <Arrow className="size-3.5 text-muted-foreground" />
                </button>
              </TableHead>
            );
          })}
          {tags && <TableHead>{t("files.tags")}</TableHead>}
          {menu && (
            <TableHead>
              <span className="sr-only">{t("files.actions")}</span>
            </TableHead>
          )}
        </TableRow>
      </TableHeader>
      <TableBody>
        {sorted.map((e) => (
          <TableRow key={rowKey(e)} className={marked?.(e) ? "bg-primary/10" : undefined}>
            <TableCell className="w-full max-w-0">{name(e)}</TableCell>
            <TableCell className="text-right align-top text-muted-foreground tabular-nums">
              {e.folder ? "" : bytes(e.size ?? 0)}
            </TableCell>
            <TableCell className="align-top text-muted-foreground">{date(e[when.key])}</TableCell>
            {tags && (
              <TableCell className="align-top">
                <span className="flex gap-1">
                  {(e.tags ?? []).map((tag) => (
                    <Badge key={tag} variant="secondary">
                      {tag}
                    </Badge>
                  ))}
                </span>
              </TableCell>
            )}
            {menu && (
              <TableCell className="w-0 py-1 align-top">
                <RowMenu name={base(e.path)} actions={menu(e).filter((a) => a.onClick)} />
              </TableCell>
            )}
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

// the actions of a row behind a button, or nothing when no action can be taken
export function RowMenu({ name, actions }) {
  const { t } = useTranslation();
  if (!actions.length) {
    return null;
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={<Button variant="ghost" size="icon-sm" aria-label={t("files.actionsFor", { name })} />}
      >
        <EllipsisVerticalIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto">
        {actions.map(({ label, Icon, onClick }) => (
          <DropdownMenuItem key={label} onClick={onClick}>
            <Icon />
            {label}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

// a file's name with its icon, a button that opens it, or text when nothing does
export function Name({ entry, open, Icon }) {
  return (
    <button
      type="button"
      disabled={!open}
      onClick={open}
      className="flex max-w-full items-center gap-2 rounded text-start enabled:hover:text-primary focus-visible:outline-2 focus-visible:outline-primary"
    >
      <Icon className={entry.folder ? "size-4 shrink-0 text-primary" : "size-4 shrink-0 text-muted-foreground"} />
      <span className="truncate">{base(entry.path)}</span>
    </button>
  );
}

// the space and folder a file is in, which opens the folder in place when the host relays tools
export function Where({ entry, open }) {
  const where = [entry.spaceName, dir(entry.path)].filter(Boolean).join(" / ");
  const className = "truncate text-start text-xs text-muted-foreground";

  if (!open) {
    return <span className={className}>{where}</span>;
  }
  return (
    <button
      type="button"
      onClick={open}
      className={`${className} rounded hover:text-primary focus-visible:outline-2 focus-visible:outline-primary`}
    >
      {where}
    </button>
  );
}
