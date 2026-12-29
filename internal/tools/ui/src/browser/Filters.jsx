// the filters of a search as chips like those over OpenCloud's search results: type, tags and when
// it changed; each change searches again with the rest of what search was asked
import { ChevronDownIcon } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { date } from "@/shared/format";

// search's types by their words, the others are MIME types the model gave
const types = ["file", "folder", "document", "spreadsheet", "presentation", "pdf", "image", "video", "audio", "archive"];

// each period by its days
const periods = [
  ["day", 1],
  ["week", 7],
  ["month", 30],
  ["year", 365],
];

const day = 24 * 60 * 60 * 1000;

// the period a time since lies in, within half a day, as the search was run a while ago
const periodOf = (after) => {
  const days = (Date.now() - Date.parse(after)) / day;
  return periods.find(([, n]) => Math.abs(days - n) < 0.5)?.[0];
};

const since = (n) => new Date(Date.now() - n * day).toISOString().replace(/\.\d+Z$/, "Z");

function Chip({ label, value, children }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant={value ? "secondary" : "outline"} size="sm" />}>
        {value ? `${label}: ${value}` : label}
        <ChevronDownIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-auto">
        {children}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

// filter is what search was asked, offered the tags of its hits and the ones chosen; search runs
// it again with what is changed
export default function Filters({ filter, hits, search }) {
  const { t } = useTranslation();
  const chosen = filter.tags ?? [];
  const offered = [...new Set([...chosen, ...hits.flatMap((h) => h.tags ?? [])])].sort();
  const typed = filter.type && (types.includes(filter.type) ? t(`filter.types.${filter.type}`) : filter.type);
  const period = filter.modifiedAfter && periodOf(filter.modifiedAfter);
  const changed =
    filter.modifiedAfter && (period ? t(`filter.periods.${period}`) : t("filter.since", { date: date(filter.modifiedAfter) }));

  const again = (change) => {
    // the page asked for is one of the old hits
    const args = { ...filter, offset: undefined, ...change };
    for (const [k, v] of Object.entries(args)) {
      if (v === undefined || (Array.isArray(v) && !v.length)) {
        delete args[k];
      }
    }
    search(args);
  };

  return (
    <div className="flex flex-wrap gap-2 px-2">
      <Chip label={t("filter.type")} value={typed}>
        <DropdownMenuRadioGroup
          value={filter.type ?? ""}
          onValueChange={(type) => again({ type: type || undefined })}
        >
          <DropdownMenuRadioItem value="" closeOnClick>
            {t("filter.any")}
          </DropdownMenuRadioItem>
          {filter.type && !types.includes(filter.type) && (
            <DropdownMenuRadioItem value={filter.type} closeOnClick>
              {filter.type}
            </DropdownMenuRadioItem>
          )}
          {types.map((type) => (
            <DropdownMenuRadioItem key={type} value={type} closeOnClick>
              {t(`filter.types.${type}`)}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </Chip>

      {offered.length > 0 && (
        <Chip label={t("filter.tags")} value={chosen.join(", ")}>
          {offered.map((tag) => (
            <DropdownMenuCheckboxItem
              key={tag}
              checked={chosen.includes(tag)}
              closeOnClick
              onCheckedChange={(on) => again({ tags: on ? [...chosen, tag] : chosen.filter((c) => c !== tag) })}
            >
              {tag}
            </DropdownMenuCheckboxItem>
          ))}
        </Chip>
      )}

      <Chip label={t("filter.modified")} value={changed}>
        <DropdownMenuRadioGroup
          value={filter.modifiedAfter ? (period ?? filter.modifiedAfter) : ""}
          onValueChange={(p) => again({ modifiedAfter: p ? since(periods.find(([q]) => q === p)[1]) : undefined })}
        >
          <DropdownMenuRadioItem value="" closeOnClick>
            {t("filter.anyTime")}
          </DropdownMenuRadioItem>
          {periods.map(([p]) => (
            <DropdownMenuRadioItem key={p} value={p} closeOnClick>
              {t(`filter.periods.${p}`)}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </Chip>
    </div>
  );
}
