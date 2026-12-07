// the apps OpenCloud opens files with, as list_apps gives them: the types each opens and those it
// makes new documents of
import { AppWindowIcon } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Badge } from "@/components/ui/badge";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import Nothing from "@/shared/Nothing";

const Types = ({ types, variant }) => (
  <span className="flex flex-wrap gap-1">
    {(types ?? []).map((type) => (
      <Badge key={type} variant={variant}>
        {type}
      </Badge>
    ))}
  </span>
);

export default function Apps({ apps }) {
  const { t } = useTranslation();
  if (!apps.length) {
    return <Nothing Icon={AppWindowIcon}>{t("browser.noApps")}</Nothing>;
  }

  return (
    <Table>
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <TableHead>{t("browser.app")}</TableHead>
          <TableHead>{t("browser.opens")}</TableHead>
          <TableHead>{t("browser.creates")}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {apps.map((a) => (
          <TableRow key={a.name}>
            <TableCell className="align-top">
              <span className="grid">
                <span className="font-medium">{a.name}</span>
                <span className="text-xs whitespace-normal text-muted-foreground">{a.description}</span>
              </span>
            </TableCell>
            <TableCell className="align-top whitespace-normal">
              <Types types={a.types} variant="secondary" />
            </TableCell>
            <TableCell className="align-top whitespace-normal">
              <Types types={a.creates} variant="outline" />
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}
