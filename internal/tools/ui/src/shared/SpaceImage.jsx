// OpenCloud's picture of a space without an image of its own: four tiles on a soft gradient; a view
// shows no space's own image, it may load nothing
import { cn } from "cn";

// the share of primary against tertiary in each tile
const tiles = [55, 80, 30, 80];

export default function SpaceImage({ className }) {
  return (
    <div
      aria-hidden="true"
      className={cn(
        "grid grid-cols-[repeat(2,1.25rem)] place-content-center gap-1 rounded-lg bg-linear-135 from-surface-container-lowest to-tertiary-container",
        className,
      )}
    >
      {tiles.map((primary, i) => (
        <span
          key={i}
          className="h-5 rounded-[0.25rem]"
          style={{ background: `color-mix(in srgb, var(--oc-role-primary) ${primary}%, var(--oc-role-tertiary))` }}
        />
      ))}
    </div>
  );
}
