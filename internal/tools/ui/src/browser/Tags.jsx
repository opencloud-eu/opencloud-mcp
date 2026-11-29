// the tags of list_tags, each a button that searches for what carries it
import { TagIcon } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Badge } from "@/components/ui/badge";
import Nothing from "@/shared/Nothing";

export default function Tags({ tags, nav }) {
  const { t } = useTranslation();
  if (!tags.length) {
    return <Nothing Icon={TagIcon}>{t("browser.noTags")}</Nothing>;
  }

  const search = nav.search();

  return (
    <ul className="flex flex-wrap gap-2">
      {[...tags].sort().map((tag) => (
        <li key={tag}>
          {search ? (
            <Badge
              variant="secondary"
              render={<button type="button" className="hover:text-primary" onClick={() => search({ tags: [tag] })} />}
            >
              <TagIcon />
              {tag}
            </Badge>
          ) : (
            <Badge variant="secondary">
              <TagIcon />
              {tag}
            </Badge>
          )}
        </li>
      ))}
    </ul>
  );
}
