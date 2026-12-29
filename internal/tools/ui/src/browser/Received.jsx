// what others share with the user, as list_shared_with_me gives it: by whom, the role, and
// whether the user accepted or hid it, which a row's menu changes where the host relays tools
import { CheckIcon, EyeIcon, EyeOffIcon, FileIcon, FolderIcon, InboxIcon, XIcon } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Badge } from "@/components/ui/badge";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import Nothing from "@/shared/Nothing";
import { RowMenu } from "./FileTable";

const status = (r) => (r.hidden ? "hidden" : r.accepted ? "accepted" : "notAccepted");

// decline takes an accepted share out of the user's shares and does nothing to one not accepted
const actions = (r, nav, t) =>
  [
    r.accepted
      ? { label: t("browser.decline"), Icon: XIcon, onClick: nav.share("decline_share", { share: r.id }) }
      : { label: t("browser.accept"), Icon: CheckIcon, onClick: nav.share("accept_share", { share: r.id }) },
    r.hidden
      ? { label: t("browser.show"), Icon: EyeIcon, onClick: nav.share("hide_share", { share: r.id, hidden: false }) }
      : { label: t("browser.hide"), Icon: EyeOffIcon, onClick: nav.share("hide_share", { share: r.id, hidden: true }) },
  ].filter((a) => a.onClick);

export default function Received({ shares, nav }) {
  const { t } = useTranslation();
  if (!shares?.length) {
    return <Nothing Icon={InboxIcon}>{t("browser.nothingShared")}</Nothing>;
  }

  return (
    <Table>
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <TableHead>{t("files.name")}</TableHead>
          <TableHead>{t("browser.sharedBy")}</TableHead>
          <TableHead>{t("browser.role")}</TableHead>
          <TableHead>{t("browser.status")}</TableHead>
          <TableHead>
            <span className="sr-only">{t("files.actions")}</span>
          </TableHead>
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
                <Badge variant={r.accepted && !r.hidden ? "secondary" : "outline"}>{t(`browser.${status(r)}`)}</Badge>
              </TableCell>
              <TableCell className="w-0 py-1">
                <RowMenu name={r.name} actions={actions(r, nav, t)} />
              </TableCell>
            </TableRow>
          );
        })}
      </TableBody>
    </Table>
  );
}
