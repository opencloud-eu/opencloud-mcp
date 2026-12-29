// a space of get_space, laid out like a space's header and details in OpenCloud's web UI
import { useTranslation } from "react-i18next";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import Quota from "@/shared/Quota";
import SpaceImage from "@/shared/SpaceImage";
import { kind, quota } from "@/shared/space";

export default function Space({ space, nav }) {
  const { t } = useTranslation();
  const kindOf = kind(space.type);
  const use = quota(space.quota);
  const paths = [
    [t("browser.readme"), space.readme],
    [t("browser.image"), space.image],
  ].filter(([, path]) => path);
  const browse = !space.disabled && !space.vault && nav.folder(space.id, "");
  const open = nav.link(space.link);

  return (
    <div className="grid gap-4">
      <div className="flex items-start gap-4">
        <SpaceImage className="h-16 w-24 flex-none" />
        <div className="min-w-0 flex-1">
          <h2 className="text-xl font-semibold">{space.name}</h2>
          {space.description && <p className="mt-1 text-muted-foreground">{space.description}</p>}
        </div>
        {kindOf && <Badge variant="secondary">{kindOf}</Badge>}
      </div>

      {space.disabled && (
        <p role="status" className="rounded-lg bg-error-container px-3 py-2 text-on-error-container">
          {t("browser.disabledNote")}
        </p>
      )}

      {space.vault && (
        <p role="status" className="rounded-lg bg-muted px-3 py-2">
          {t("browser.vaultNote")}
        </p>
      )}

      <dl className="grid gap-3">
        {use && (
          <div className="grid gap-1">
            <dt className="text-xs text-muted-foreground">{t("browser.quota")}</dt>
            <dd>
              <Quota use={use} className="font-semibold" />
            </dd>
          </div>
        )}
        {paths.map(([term, path]) => (
          <div key={term} className="grid gap-1">
            <dt className="text-xs text-muted-foreground">{term}</dt>
            <dd className="font-mono">{path}</dd>
          </div>
        ))}
      </dl>

      {(browse || open) && (
        <div className="flex justify-end gap-2">
          {browse && (
            <Button variant="outline" onClick={browse}>
              {t("browser.browse")}
            </Button>
          )}
          {open && <Button onClick={open}>{t("common.openInOpenCloud")}</Button>}
        </div>
      )}
    </div>
  );
}
