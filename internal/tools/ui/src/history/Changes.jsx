// an earlier version of a file as read_version gives it, line by line against the file now: what
// the file lost since in the error colors, what it gained in the tertiary ones, and long runs of
// lines both share folded to their ends
import { diffLines } from "diff";
import { cn } from "cn";
import { useTranslation } from "react-i18next";

// lines kept around a change; a longer run of shared lines folds between them
const around = 3;

// the lines of a change, without the empty one after its last line break
const linesOf = (value) => value.replace(/\n$/, "").split("\n");

const marks = {
  added: ["+", "bg-tertiary-container text-on-tertiary-container"],
  removed: ["-", "bg-error-container text-on-error-container"],
  same: [" ", ""],
};

// the rows to show: each line with its kind, a fold where shared lines are left out
const rowsOf = (from, to) => {
  // a line break at the very end is no change of the last line
  const parts = diffLines(from, to, { ignoreNewlineAtEof: true });
  return parts.flatMap((part, i) => {
    const kind = part.added ? "added" : part.removed ? "removed" : "same";
    const lines = linesOf(part.value).map((text) => ({ kind, text }));
    if (kind !== "same") {
      return lines;
    }
    // shared lines keep their context to the changes before and after them
    const head = i > 0 ? around : 0;
    const tail = i < parts.length - 1 ? around : 0;
    if (lines.length <= head + tail + 1) {
      return lines;
    }
    return [
      ...lines.slice(0, head),
      { kind: "fold", count: lines.length - head - tail },
      ...lines.slice(lines.length - tail),
    ];
  });
};

export default function Changes({ history }) {
  const { t } = useTranslation();
  if (history.current === undefined) {
    return <pre className="text-sm break-words whitespace-pre-wrap">{history.text}</pre>;
  }

  if (history.text === history.current) {
    return <p className="text-muted-foreground">{t("history.same")}</p>;
  }

  return (
    <div className="grid gap-2">
      <p className="text-xs text-muted-foreground">{t("history.changed")}</p>
      <div className="overflow-x-auto rounded-lg border font-mono text-xs">
        {rowsOf(history.text, history.current).map((row, i) =>
          row.kind === "fold" ? (
            <div key={i} className="bg-muted px-3 py-1 text-muted-foreground">
              {t("history.unchanged", { count: row.count })}
            </div>
          ) : (
            <div key={i} className={cn("flex gap-3 px-3 whitespace-pre", marks[row.kind][1])}>
              <span aria-hidden className="select-none opacity-60">
                {marks[row.kind][0]}
              </span>
              <span>{row.text || " "}</span>
            </div>
          ),
        )}
      </div>
    </div>
  );
}
