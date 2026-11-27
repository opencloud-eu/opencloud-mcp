// what others share with the user, as list_shared_with_me gives it: by whom, the role, and
// whether the user accepted or hid it
import { FileIcon, FolderIcon, InboxIcon } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import Nothing from "./Nothing";

const status = (r) => (r.hidden ? "Hidden" : r.accepted ? "Accepted" : "Not accepted");

export default function Received({ shares }) {
  if (!shares?.length) {
    return <Nothing Icon={InboxIcon}>Nothing is shared with you.</Nothing>;
  }

  return (
    <Table>
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <TableHead>Name</TableHead>
          <TableHead>Shared by</TableHead>
          <TableHead>Role</TableHead>
          <TableHead>Status</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {shares.map((r) => {
          const Icon = r.folder ? FolderIcon : FileIcon;
          return (
            <TableRow key={r.id}>
              <TableCell className="w-full max-w-0">
                <span className="flex items-center gap-2">
                  <Icon className={r.folder ? "size-4 shrink-0 text-primary" : "size-4 shrink-0 text-muted-foreground"} />
                  <span className="truncate">{r.name}</span>
                </span>
              </TableCell>
              <TableCell className="text-muted-foreground">{r.by}</TableCell>
              <TableCell className="text-muted-foreground">{r.role}</TableCell>
              <TableCell>
                <Badge variant={r.accepted && !r.hidden ? "secondary" : "outline"}>{status(r)}</Badge>
              </TableCell>
            </TableRow>
          );
        })}
      </TableBody>
    </Table>
  );
}
