// what the user shares, as list_shared_by_me gives it: each file or folder with the people it is
// shared with, their roles, and its links
import { FileIcon, FolderIcon, LinkIcon, LockIcon, Share2Icon } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Name, Where } from "./FileTable";
import { date } from "@/shared/format";
import Nothing from "@/shared/Nothing";

// a share in a few words: whom and the role, or the link's kind; and until when
const Grant = ({ grant }) => {
  const until = grant.expires && ` until ${date(grant.expires)}`;

  if (grant.link) {
    const Lock = grant.link.password ? LockIcon : LinkIcon;
    return (
      <Badge variant="outline">
        <Lock />
        {grant.link.name || `Link, ${grant.link.type}`}
        {until}
      </Badge>
    );
  }
  return (
    <Badge variant="secondary">
      {grant.to?.name}
      {grant.role && `, ${grant.role}`}
      {until}
    </Badge>
  );
};

export default function Outgoing({ shared, nav }) {
  if (!shared?.length) {
    return <Nothing Icon={Share2Icon}>You share nothing.</Nothing>;
  }

  return (
    <Table>
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <TableHead>Name</TableHead>
          <TableHead>Shared with</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {shared.map((o) => (
          <TableRow key={`${o.space}/${o.id}`}>
            <TableCell className="w-1/2 max-w-0">
              <span className="grid gap-0.5">
                <Name entry={{ ...o, path: o.path || o.spaceName }} Icon={o.folder ? FolderIcon : FileIcon} open={nav.link(o.link)} />
                <Where entry={o} />
              </span>
            </TableCell>
            <TableCell className="align-top">
              <span className="flex flex-wrap gap-1">
                {o.grants.map((g) => (
                  <Grant key={g.id} grant={g} />
                ))}
              </span>
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}
