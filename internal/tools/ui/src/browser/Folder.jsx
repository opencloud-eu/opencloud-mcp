// a folder of list_folder as a table like the files list of OpenCloud's web UI, folders first; after
// a change of a file or folder, the entries it made or changed marked
import { FolderOpenIcon } from "lucide-react";
import { useTranslation } from "react-i18next";
import FileTable, { Name } from "./FileTable";
import { actions, icon } from "./files";
import Nothing from "@/shared/Nothing";

const foldersFirst = (a, b) => Number(!!b.folder) - Number(!!a.folder);

export default function Folder({ folder, nav }) {
  const { t } = useTranslation();
  const changed = new Set(folder.changed ?? []);

  if (!folder.entries?.length) {
    return <Nothing Icon={FolderOpenIcon}>{t("browser.emptyFolder")}</Nothing>;
  }

  return (
    <FileTable
      rows={folder.entries}
      rowKey={(e) => e.path}
      first={foldersFirst}
      menu={(e) => actions(e, folder.space, nav)}
      marked={(e) => changed.has(e.path)}
      name={(e) => (
        <Name
          entry={e}
          Icon={icon(e)}
          open={(e.folder && nav.folder(folder.space.id, e.path)) || nav.link(e.link)}
        />
      )}
    />
  );
}
