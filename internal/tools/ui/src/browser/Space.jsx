// a space of get_space, laid out like a space's header and details in OpenCloud's web UI
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import Quota from "@/shared/Quota";
import SpaceImage from "@/shared/SpaceImage";
import { kind, quota } from "@/shared/space";

export default function Space({ space, nav }) {
  const kindOf = kind(space.type);
  const use = quota(space.quota);
  const paths = [
    ["Readme", space.readme],
    ["Image", space.image],
  ].filter(([, path]) => path);
  const browse = !space.disabled && nav.folder(space.id, "");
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
          Disabled: its members have no access until it is restored.
        </p>
      )}

      <dl className="grid gap-3">
        {use && (
          <div className="grid gap-1">
            <dt className="text-xs text-muted-foreground">Quota</dt>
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
              Browse files
            </Button>
          )}
          {open && <Button onClick={open}>Open in OpenCloud</Button>}
        </div>
      )}
    </div>
  );
}
