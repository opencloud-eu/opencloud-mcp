// the trash of list_trash, newest first, each row with the space and folder it was deleted from
import { Trash2Icon } from "lucide-react";
import FileTable, { Name, Where } from "./FileTable";
import { icon } from "./files";
import Nothing from "@/shared/Nothing";

const deleted = { key: "deleted", label: "Deleted" };

export default function Trash({ trash }) {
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
      name={(d) => (
        <span className="grid gap-0.5">
          <Name entry={d} Icon={icon(d)} />
          <Where entry={d} />
        </span>
      )}
    />
  );
}
