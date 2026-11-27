// a folder of list_folder as a table like the files list of OpenCloud's web UI, folders first
import { FolderOpenIcon } from "lucide-react";
import FileTable, { Name } from "./FileTable";
import { actions, icon } from "./files";
import Nothing from "@/shared/Nothing";

const foldersFirst = (a, b) => Number(!!b.folder) - Number(!!a.folder);

export default function Folder({ folder, nav }) {
  if (!folder.entries?.length) {
    return <Nothing Icon={FolderOpenIcon}>The folder is empty.</Nothing>;
  }

  return (
    <FileTable
      rows={folder.entries}
      rowKey={(e) => e.path}
      first={foldersFirst}
      menu={(e) => actions(e, folder.space.id, nav)}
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
