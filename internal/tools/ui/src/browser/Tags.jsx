// the tags of list_tags, each a button that searches for what carries it
import { TagIcon } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import Nothing from "@/shared/Nothing";

export default function Tags({ tags, nav }) {
  if (!tags.length) {
    return <Nothing Icon={TagIcon}>No tags are in use.</Nothing>;
  }

  const search = nav.search();

  return (
    <ul className="flex flex-wrap gap-2">
      {[...tags].sort().map((t) => (
        <li key={t}>
          {search ? (
            <Badge
              variant="secondary"
              render={<button type="button" className="cursor-pointer hover:text-primary" onClick={() => search({ tags: [t] })} />}
            >
              <TagIcon />
              {t}
            </Badge>
          ) : (
            <Badge variant="secondary">
              <TagIcon />
              {t}
            </Badge>
          )}
        </li>
      ))}
    </ul>
  );
}
