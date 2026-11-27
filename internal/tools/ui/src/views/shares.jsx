// who has access to a file, folder or space and its links, as list_permissions and
// list_space_members give them and every change of a share after it: people and groups with their
// roles, links with their kind, each with its expiry, a link to copy, and what a change touched marked
import { CheckIcon, CopyIcon, ExternalLinkIcon, LinkIcon, LockIcon, UsersIcon } from "lucide-react";
import { useState } from "react";
import { cn } from "cn";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import Nothing from "@/shared/Nothing";
import ViewFrame from "@/shared/ViewFrame";
import { useView } from "@/shared/view";

// the item's name, and the space and folder it is in; an empty path is the space itself
const name = (r) => (r.path ? r.path.slice(r.path.lastIndexOf("/") + 1) : r.space?.name);
const where = (r) =>
  r.path ? [r.space?.name, r.path.slice(0, Math.max(0, r.path.lastIndexOf("/")))].filter(Boolean).join(" / ") : "Space";

const date = (iso) => (iso ? new Date(iso).toLocaleDateString(undefined, { dateStyle: "medium" }) : "");

const initials = (n) =>
  (n ?? "")
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w[0].toUpperCase())
    .join("");

// a row a change made or changed stands out from the rest
const row = (changed) => cn("flex items-center gap-3 py-2", changed && "-mx-2 rounded-md bg-primary/10 px-2");

const Until = ({ expires }) => expires && <span className="text-xs text-muted-foreground">until {date(expires)}</span>;

function Person({ grant, changed }) {
  const group = grant.to?.kind === "group";
  return (
    <li className={row(changed)}>
      <Avatar>
        <AvatarFallback>{group ? <UsersIcon className="size-4" /> : initials(grant.to?.name)}</AvatarFallback>
      </Avatar>
      <span className="grid min-w-0 flex-1">
        <span className="truncate">{grant.to?.name}</span>
        <span className="truncate text-xs text-muted-foreground">{group ? "Group" : grant.to?.mail || grant.to?.login}</span>
      </span>
      <Until expires={grant.expires} />
      {grant.role && <Badge variant="secondary">{grant.role}</Badge>}
    </li>
  );
}

// a link with its address to select, and a Copy where the host lets the view write the clipboard
function Link({ grant, changed }) {
  const [copied, setCopied] = useState(false);
  const [refused, setRefused] = useState(false);
  const Icon = grant.link.password ? LockIcon : LinkIcon;

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(grant.link.url);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      // the frame may not write the clipboard; the address stays there to select
      setRefused(true);
    }
  };

  return (
    <li className={row(changed)}>
      <span className="flex size-8 shrink-0 items-center justify-center rounded-full bg-muted text-muted-foreground">
        <Icon className="size-4" aria-label={grant.link.password ? "With a password" : undefined} />
      </span>
      <span className="grid min-w-0 flex-1">
        <span className="truncate">{grant.link.name || "Link"}</span>
        <span className="truncate font-mono text-xs text-muted-foreground select-all">{grant.link.url}</span>
      </span>
      <Until expires={grant.expires} />
      <Badge variant="outline">{grant.link.type}</Badge>
      {!refused && (
        <Button variant="ghost" size="icon-sm" onClick={copy} aria-label={copied ? "Copied" : `Copy ${grant.link.name || "the link"}`}>
          {copied ? <CheckIcon /> : <CopyIcon />}
        </Button>
      )}
    </li>
  );
}

function Section({ title, children }) {
  return (
    <section className="grid gap-1">
      <h2 className="text-xs font-semibold text-muted-foreground">{title}</h2>
      <ul className="divide-y divide-border">{children}</ul>
    </section>
  );
}

export default function Shares() {
  const { app, result, error } = useView("shares");

  const grants = result?.grants ?? [];
  const changed = new Set(result?.changed ?? []);
  const people = grants.filter((g) => !g.link);
  const links = grants.filter((g) => g.link);

  return (
    <ViewFrame ready={!!result} error={error} waiting="Waiting for OpenCloud...">
      {result && (
        <Card>
          <CardHeader className="flex items-center justify-between gap-2">
            <div className="grid min-w-0">
              <span className="truncate font-semibold">{name(result)}</span>
              <span className="truncate text-xs text-muted-foreground">{where(result)}</span>
            </div>
            {result.link && (
              <Button variant="ghost" size="sm" onClick={() => app.openLink({ url: result.link })}>
                <ExternalLinkIcon /> Open in OpenCloud
              </Button>
            )}
          </CardHeader>
          <CardContent className="grid gap-4">
            {!grants.length && (
              <Nothing Icon={UsersIcon}>{result.path ? "It is shared with nobody." : "The space has no members."}</Nothing>
            )}
            {people.length > 0 && (
              <Section title={result.path ? "People" : "Members"}>
                {people.map((g) => (
                  <Person key={g.id} grant={g} changed={changed.has(g.id)} />
                ))}
              </Section>
            )}
            {links.length > 0 && (
              <Section title="Links">
                {links.map((g) => (
                  <Link key={g.id} grant={g} changed={changed.has(g.id)} />
                ))}
              </Section>
            )}
          </CardContent>
        </Card>
      )}
    </ViewFrame>
  );
}
