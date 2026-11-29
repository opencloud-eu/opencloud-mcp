// who has access to a file, folder or space and its links, as list_permissions and
// list_space_members give them and every change of a share after it: people and groups with their
// roles, links with their kind, each with its expiry, a link to copy, and what a change touched
// marked; and the people themselves, the user as get_me gives it and who find_users and find_groups
// find, as one shares with them
import { CheckIcon, CopyIcon, ExternalLinkIcon, LinkIcon, LockIcon, UserSearchIcon, UsersIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { Trans, useTranslation } from "react-i18next";
import { cn } from "cn";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import i18n from "@/shared/i18n";
import { initials, itemName, itemPlace } from "@/shared/format";
import Nothing from "@/shared/Nothing";
import ViewFrame from "@/shared/ViewFrame";
import ViewHeader from "@/shared/ViewHeader";
import { againOf, useCall, useView } from "@/shared/view";

const date = (iso) => (iso ? new Date(iso).toLocaleDateString(i18n.language, { dateStyle: "medium" }) : "");

const code = { code: <code className="font-mono" /> };

// a row a change made or changed stands out from the rest
const row = (changed) => cn("flex items-center gap-3 py-2", changed && "-mx-2 rounded-md bg-primary/10 px-2");

function Until({ expires }) {
  const { t } = useTranslation();
  return expires && <span className="text-xs text-muted-foreground">{t("shares.until", { date: date(expires) })}</span>;
}

// a user or group as a row, what follows its name after it
function Who({ who, changed, children }) {
  const { t } = useTranslation();
  const group = who?.kind === "group";
  return (
    <li className={row(changed)}>
      <Avatar>
        <AvatarFallback>{group ? <UsersIcon className="size-4" /> : initials(who?.name)}</AvatarFallback>
      </Avatar>
      <span className="grid min-w-0 flex-1">
        <span className="truncate">{who?.name}</span>
        <span className="truncate text-xs text-muted-foreground">{group ? t("shares.group") : who?.mail || who?.login}</span>
      </span>
      {children}
    </li>
  );
}

function Person({ grant, changed }) {
  return (
    <Who who={grant.to} changed={changed}>
      <Until expires={grant.expires} />
      {grant.role && <Badge variant="secondary">{grant.role}</Badge>}
    </Who>
  );
}

// a link with its address to select, and a Copy where the host lets the view write the clipboard
function Link({ grant, changed }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  const [refused, setRefused] = useState(false);
  const Icon = grant.link.password ? LockIcon : LinkIcon;
  const label = grant.link.name ? t("shares.copy", { name: grant.link.name }) : t("shares.copyLink");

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
        <Icon className="size-4" aria-label={grant.link.password ? t("shares.withPassword") : undefined} />
      </span>
      <span className="grid min-w-0 flex-1">
        <span className="truncate">{grant.link.name || t("shares.link")}</span>
        <span className="truncate font-mono text-xs text-muted-foreground select-all">{grant.link.url}</span>
      </span>
      <Until expires={grant.expires} />
      <Badge variant="outline">{grant.link.type}</Badge>
      {!refused && (
        <Button variant="ghost" size="icon-sm" onClick={copy} aria-label={copied ? t("shares.copied") : label}>
          {copied ? <CheckIcon /> : <CopyIcon />}
        </Button>
      )}
    </li>
  );
}

// what went wrong with a refresh, or that the host did not run it
function Said({ failed, note }) {
  return (
    <>
      {failed && <p role="alert" className="rounded-lg bg-error-container px-3 py-2 text-on-error-container">{failed}</p>}
      {note && <p role="status" className="text-sm text-muted-foreground">{note}</p>}
    </>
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

// the user as get_me gives it: login, language and groups; head is the header's
function Me({ me, head, said }) {
  const { t } = useTranslation();
  const facts = [
    [t("shares.login"), me.login],
    [t("shares.language"), me.language],
  ].filter(([, v]) => v);
  return (
    <Card aria-busy={!!head.busy}>
      <ViewHeader {...head}>
        <div className="flex items-center gap-3">
          <Avatar size="lg">
            <AvatarFallback>{initials(me.name)}</AvatarFallback>
          </Avatar>
          <div className="grid min-w-0">
            <span className="truncate font-semibold">{me.name}</span>
            <span className="truncate text-xs text-muted-foreground">{me.mail}</span>
          </div>
        </div>
      </ViewHeader>
      <CardContent className="grid gap-4">
        <Said {...said} />
        <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
          {facts.map(([label, value]) => (
            <div key={label} className="contents">
              <dt className="text-muted-foreground">{label}</dt>
              <dd className="min-w-0 truncate">{value}</dd>
            </div>
          ))}
        </dl>
        <Section title={t("shares.groups")}>
          {me.groups?.length ? (
            me.groups.map((g) => <Who key={g} who={{ name: g, kind: "group" }} />)
          ) : (
            <li className="py-2 text-muted-foreground">{t("shares.noGroup")}</li>
          )}
        </Section>
      </CardContent>
    </Card>
  );
}

// who find_users or find_groups found
function Found({ found, head, said }) {
  const { t } = useTranslation();
  return (
    <Card aria-busy={!!head.busy}>
      <ViewHeader {...head}>
        <div className="grid min-w-0">
          <span className="truncate font-semibold">{t("shares.people")}</span>
          <span className="truncate text-xs text-muted-foreground">
            <Trans t={t} i18nKey="shares.matching" values={{ query: found.query }} components={code} />
          </span>
        </div>
      </ViewHeader>
      <CardContent className="grid gap-4">
        <Said {...said} />
        {found.people.length ? (
          <ul className="divide-y divide-border">
            {found.people.map((p) => (
              <Who key={p.id} who={p} />
            ))}
          </ul>
        ) : (
          <Nothing Icon={UserSearchIcon}>
            <Trans t={t} i18nKey="shares.nobody" values={{ query: found.query }} components={code} />
          </Nothing>
        )}
      </CardContent>
    </Card>
  );
}

// the view as the host connects it
export default function Shares() {
  return <SharesView {...useView("shares")} />;
}

// SharesView is the view of a result, apart from the host it comes through
export function SharesView({ app, can, result, again, error }) {
  const { t } = useTranslation();
  // the host's result as a refresh gave it anew
  const [fresh, setFresh] = useState(null);
  const { busy, failed, note, call } = useCall(app);

  useEffect(() => setFresh(null), [result]);

  const shown = fresh?.result ?? result;
  // a change of a share names no read, the shares of its item or space give it anew
  const anew =
    (fresh ? fresh.again : again) ??
    (shown?.space &&
      "grants" in shown &&
      (shown.path
        ? { name: "list_permissions", arguments: { space: shown.space.id, path: shown.path } }
        : { name: "list_space_members", arguments: { space: shown.space.id } }));
  // the view opens nothing, so there is no going back
  const head = {
    busy: busy && t("common.waiting"),
    refresh:
      anew &&
      can(anew.name) &&
      (async () => {
        const r = await call(anew.name, anew.arguments);
        if (r) {
          setFresh({ result: r.structuredContent, again: againOf(r) });
        }
      }),
  };
  const said = { failed, note };

  // the shares of an item carry grants, null when there are none
  if (shown && !("grants" in shown)) {
    return Array.isArray(shown.people) ? (
      <Found found={shown} head={head} said={said} />
    ) : (
      <Me me={shown} head={head} said={said} />
    );
  }

  const grants = shown?.grants ?? [];
  const changed = new Set(shown?.changed ?? []);
  const people = grants.filter((g) => !g.link);
  const links = grants.filter((g) => g.link);

  return (
    <ViewFrame ready={!!shown} error={error} waiting={t("common.waiting")}>
      {shown && (
        <Card aria-busy={!!busy}>
          <ViewHeader
            {...head}
            actions={
              shown.link && (
                <Button variant="ghost" size="sm" onClick={() => app.openLink({ url: shown.link })}>
                  <ExternalLinkIcon /> {t("common.openInOpenCloud")}
                </Button>
              )
            }
          >
            <div className="grid min-w-0">
              <span className="truncate font-semibold">{itemName(shown)}</span>
              <span className="truncate text-xs text-muted-foreground">{itemPlace(shown)}</span>
            </div>
          </ViewHeader>
          <CardContent className="grid gap-4">
            <Said {...said} />
            {!grants.length && (
              <Nothing Icon={UsersIcon}>{shown.path ? t("shares.sharedWithNobody") : t("shares.noMembers")}</Nothing>
            )}
            {people.length > 0 && (
              <Section title={shown.path ? t("shares.people") : t("shares.members")}>
                {people.map((g) => (
                  <Person key={g.id} grant={g} changed={changed.has(g.id)} />
                ))}
              </Section>
            )}
            {links.length > 0 && (
              <Section title={t("shares.links")}>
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
