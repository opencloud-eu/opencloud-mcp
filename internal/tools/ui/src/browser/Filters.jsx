// the filters of a search as chips like those over OpenCloud's search results: type, tags and when
// it changed; each change searches again with the rest of what search was asked
import { ChevronDownIcon } from "lucide-react";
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
const types = [
  ["file", "File"],
  ["folder", "Folder"],
  ["document", "Document"],
  ["spreadsheet", "Spreadsheet"],
  ["presentation", "Presentation"],
  ["pdf", "PDF"],
  ["image", "Image"],
  ["video", "Video"],
  ["audio", "Audio"],
  ["archive", "Archive"],
];

const periods = [
  ["day", "Last 24 hours", 1],
  ["week", "Last 7 days", 7],
  ["month", "Last 30 days", 30],
  ["year", "Last year", 365],
];

const day = 24 * 60 * 60 * 1000;

// the period a time since lies in, within half a day, as the search was run a while ago
const periodOf = (after) => {
  const days = (Date.now() - Date.parse(after)) / day;
  return periods.find(([, , n]) => Math.abs(days - n) < 0.5)?.[0];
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
  const chosen = filter.tags ?? [];
  const offered = [...new Set([...chosen, ...hits.flatMap((h) => h.tags ?? [])])].sort();
  const typed = types.find(([t]) => t === filter.type)?.[1] ?? filter.type;
  const period = filter.modifiedAfter && periodOf(filter.modifiedAfter);
  const changed = filter.modifiedAfter && (periods.find(([p]) => p === period)?.[1] ?? `since ${date(filter.modifiedAfter)}`);

  const again = (change) => {
    const args = { ...filter, ...change };
    for (const [k, v] of Object.entries(args)) {
      if (v === undefined || (Array.isArray(v) && !v.length)) {
        delete args[k];
      }
    }
    search(args);
  };

  return (
    <div className="flex flex-wrap gap-2 px-2">
      <Chip label="Type" value={typed}>
        <DropdownMenuRadioGroup
          value={filter.type ?? ""}
          onValueChange={(type) => again({ type: type || undefined })}
        >
          <DropdownMenuRadioItem value="" closeOnClick>
            Any
          </DropdownMenuRadioItem>
          {filter.type && !types.some(([t]) => t === filter.type) && (
            <DropdownMenuRadioItem value={filter.type} closeOnClick>
              {filter.type}
            </DropdownMenuRadioItem>
          )}
          {types.map(([t, label]) => (
            <DropdownMenuRadioItem key={t} value={t} closeOnClick>
              {label}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </Chip>

      {offered.length > 0 && (
        <Chip label="Tags" value={chosen.join(", ")}>
          {offered.map((t) => (
            <DropdownMenuCheckboxItem
              key={t}
              checked={chosen.includes(t)}
              closeOnClick
              onCheckedChange={(on) => again({ tags: on ? [...chosen, t] : chosen.filter((c) => c !== t) })}
            >
              {t}
            </DropdownMenuCheckboxItem>
          ))}
        </Chip>
      )}

      <Chip label="Modified" value={changed}>
        <DropdownMenuRadioGroup
          value={filter.modifiedAfter ? (period ?? filter.modifiedAfter) : ""}
          onValueChange={(p) => again({ modifiedAfter: p ? since(periods.find(([q]) => q === p)[2]) : undefined })}
        >
          <DropdownMenuRadioItem value="" closeOnClick>
            Any time
          </DropdownMenuRadioItem>
          {periods.map(([p, label]) => (
            <DropdownMenuRadioItem key={p} value={p} closeOnClick>
              {label}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </Chip>
    </div>
  );
}
