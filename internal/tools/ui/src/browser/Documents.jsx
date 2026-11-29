// the readable documents of a space, as list_documents gives them, each with its title; a name
// opens its details
import { FileTextIcon } from "lucide-react";
import { useTranslation } from "react-i18next";
import FileTable, { Name } from "./FileTable";
import { actions, icon } from "./files";
import Nothing from "@/shared/Nothing";

export default function Documents({ shelf, nav }) {
  const { t } = useTranslation();
  if (!shelf.documents.length) {
    return <Nothing Icon={FileTextIcon}>{t("browser.noDocuments")}</Nothing>;
  }

  const rows = shelf.documents.map((d) => ({ ...d, modified: d.lastModified }));

  return (
    <FileTable
      rows={rows}
      rowKey={(d) => d.path}
      tags={false}
      menu={(d) => actions(d, shelf.space, nav)}
      name={(d) => (
        <span className="grid min-w-0">
          <Name entry={d} Icon={icon(d)} open={nav.item(shelf.space.id, d.path)} />
          {d.title && d.title !== d.path && <span className="truncate text-xs text-muted-foreground">{d.title}</span>}
        </span>
      )}
    />
  );
}
