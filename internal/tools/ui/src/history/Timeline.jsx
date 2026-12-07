// a timeline: moments top to bottom, newest first, each with its mark on a line that joins them
import { cn } from "cn";

export function Timeline({ children }) {
  return <ol className="grid">{children}</ol>;
}

// a mark is a round picture of the moment: an icon, or an avatar; now marks the one that is current
export function Mark({ Icon, now }) {
  return (
    <span
      className={cn(
        "flex size-8 shrink-0 items-center justify-center rounded-full",
        now ? "bg-primary text-primary-foreground" : "bg-muted text-muted-foreground",
      )}
    >
      <Icon className="size-4" />
    </span>
  );
}

export function Moment({ mark, children }) {
  return (
    <li className="group relative flex gap-3 pb-4 last:pb-0">
      {/* the line runs from below the mark down to the next one, the last has none */}
      <span aria-hidden className="absolute top-9 bottom-1 left-4 w-px bg-border group-last:hidden" />
      {mark}
      <div className="grid min-w-0 flex-1 content-start gap-0.5 pt-1.5">{children}</div>
    </li>
  );
}
