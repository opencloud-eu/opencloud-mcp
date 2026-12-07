// the hits of search or list_favorites, best first, each with its space and folder and what matched;
// a search's filters over them, which search again
import { SearchXIcon } from "lucide-react";
import { Trans, useTranslation } from "react-i18next";
import FileTable, { Name, Where } from "./FileTable";
import Filters from "./Filters";
import { actions, dir, icon, marks } from "./files";
import Nothing from "@/shared/Nothing";

const code = { code: <code className="font-mono" /> };

export default function Hits({ found, nav }) {
  const { t } = useTranslation();
  const search = found.filter && nav.search();
  const filters = search && <Filters filter={found.filter} hits={found.hits ?? []} search={search} />;

  if (!found.hits?.length) {
    return (
      <>
        {filters}
        <Nothing Icon={SearchXIcon}>
          <Trans t={t} i18nKey="browser.noMatch" values={{ query: found.query }} components={code} />
        </Nothing>
      </>
    );
  }

  const best = [...found.hits].sort((a, b) => (b.score ?? 0) - (a.score ?? 0));

  return (
    <>
      {filters}
      <p className="px-2 text-sm text-muted-foreground">
        <Trans t={t} i18nKey="browser.hits" count={best.length} values={{ query: found.query }} components={code} />
      </p>
      <FileTable
        rows={best}
        rowKey={(h) => `${h.space}/${h.path}`}
        presorted
        menu={(h) => actions(h, { id: h.space, name: h.spaceName }, nav)}
        name={(h) => (
          <span className="grid gap-0.5">
            <Name entry={h} Icon={icon(h)} open={(h.folder && nav.folder(h.space, h.path)) || nav.link(h.link)} />
            <Where entry={h} open={nav.folder(h.space, dir(h.path))} />
            {h.highlights && (
              <span className="truncate text-xs text-muted-foreground">
                {marks(h.highlights).map((m, i) =>
                  m.marked ? (
                    <mark key={i} className="rounded-sm bg-tertiary-container px-0.5 text-on-tertiary-container">
                      {m.text}
                    </mark>
                  ) : (
                    m.text
                  ),
                )}
              </span>
            )}
          </span>
        )}
      />
    </>
  );
}
