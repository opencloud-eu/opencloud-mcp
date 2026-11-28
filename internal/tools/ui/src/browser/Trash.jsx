// the trash of list_trash, newest first, each row with the space and folder it was deleted from
// and a menu that restores it or deletes it for good
import { ArchiveRestoreIcon, Trash2Icon, XCircleIcon } from "lucide-react";
import FileTable, { Name, Where } from "./FileTable";
import { icon } from "./files";
import Nothing from "@/shared/Nothing";

const deleted = { key: "deleted", label: "Deleted" };

export default function Trash({ trash, nav }) {
  if (!trash.deleted?.length) {
    return <Nothing Icon={Trash2Icon}>The trash is empty.</Nothing>;
  }

  return (
    <FileTable
      rows={trash.deleted}
      rowKey={(d) => `${d.space}/${d.key}`}
      presorted
      when={deleted}
      tags={false}
      menu={(d) => [
        { label: "Restore", Icon: ArchiveRestoreIcon, onClick: nav.restore(d.space, d.key) },
        { label: "Delete for good", Icon: XCircleIcon, onClick: nav.ask("purge", d.space, d.path, d.key) },
      ]}
      name={(d) => (
        <span className="grid gap-0.5">
          <Name entry={d} Icon={icon(d)} />
          <Where entry={d} />
        </span>
      )}
    />
  );
}
