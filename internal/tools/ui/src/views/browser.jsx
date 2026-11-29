// the spaces, a space, a folder, an item, search hits, the tags, the trash, the shares, the
// documents of a space and the apps in one view, as list_spaces, get_space, list_folder, get_item,
// search, list_favorites, list_tags, list_trash, list_shared_with_me, list_shared_by_me,
// list_documents and list_apps give them, and a document or a picture of a file, as read_file,
// read_section and preview_image give them: a host such as LibreChat shows one view at a
// time, so a click moves within it by calling those tools through the host, when it relays them, and
// opens OpenCloud otherwise; a change asks in a dialog of its own first; a document a click opens is
// read as the server's resource, which LibreChat relays without asking as it does for a tool
import { Fragment, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { ExternalLinkIcon, FolderPlusIcon, Trash2Icon, Undo2Icon } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@/components/ui/breadcrumb";
import { Spinner } from "@/components/ui/spinner";
import Apps from "@/browser/Apps";
import Ask, { answers } from "@/browser/Ask";
import Documents from "@/browser/Documents";
import Folder from "@/browser/Folder";
import Hits from "@/browser/Hits";
import Item from "@/browser/Item";
import Outgoing from "@/browser/Outgoing";
import Received from "@/browser/Received";
import Space from "@/browser/Space";
import Spaces from "@/browser/Spaces";
import Tags from "@/browser/Tags";
import Trash from "@/browser/Trash";
import Text from "@/shared/Text";
import ViewFrame from "@/shared/ViewFrame";
import { notRun, useView } from "@/shared/view";

// which tool's result it is, by the list it holds; get_item gives an item, which names its space by
// id; get_space and the tools that change a space give a space and none of them
const shapes = [
  ["spaces", "spaces"],
  ["entries", "folder"],
  ["hits", "hits"],
  ["deleted", "trash"],
  ["shares", "received"],
  ["shared", "outgoing"],
  ["tags", "tags"],
  ["documents", "documents"],
  ["apps", "apps"],
];
// a document read has its text, a picture of a file says so; an item has tags too, so it goes
// before the lists
export const pageOf = (r) =>
  typeof r.text === "string" || r.pictured
    ? "read"
    : typeof r.space === "string"
      ? "item"
      : (shapes.find(([list]) => Array.isArray(r[list]))?.[1] ?? "space");

// the resource of a document as resources.go names it, each segment escaped
export const resource = (space, path) =>
  `opencloud:///spaces/${encodeURIComponent(space)}/${path.split("/").map(encodeURIComponent).join("/")}`;

// the pages that are tables, whose cells pad themselves
const tables = ["folder", "hits", "trash", "received", "outgoing", "documents", "apps"];

// the breadcrumb's places up to the page, each with what opens it; a page that is no space or
// folder ends in its title
export const crumbs = (page, r, nav, t) => {
  const spaces = { label: t("browser.spaces"), open: nav.spaces() };
  const title = () => ({ label: t(`browser.title.${page}`) });
  switch (page) {
    case "spaces":
      return [{ label: t("browser.spaces") }];
    case "space":
      return [spaces, { label: r.name }];
    case "folder":
    case "item":
    case "read": {
      // a folder and a document have their space, an item the space's id and name
      const [id, name] = page === "item" ? [r.space, r.spaceName] : [r.space.id, r.space.name];
      const parts = r.path ? r.path.split("/") : [];
      return [
        spaces,
        { label: name, open: nav.folder(id, "") },
        ...parts.map((label, i) => ({ label, open: nav.folder(id, parts.slice(0, i + 1).join("/")) })),
      ];
    }
    case "trash":
    case "documents":
      return r.space ? [spaces, { label: r.space.name, open: nav.folder(r.space.id, "") }, title()] : [spaces, title()];
    default:
      return [spaces, title()];
  }
};

// the view as the host connects it
export default function Browser() {
  return <BrowserView {...useView("browser")} />;
}

// BrowserView is the view of a result, apart from the host it comes through
export function BrowserView({ app, can, result, content, error }) {
  const { t } = useTranslation();
  // what a click opened in place, over the host's result
  const [opened, setOpened] = useState(null);
  const [failed, setFailed] = useState("");
  // a call the host did not run, which leaves the page as it was
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  // the dialog a click opened, asking before a change
  const [asked, setAsked] = useState(null);

  // a new result of the host replaces whatever was opened in place
  useEffect(() => setOpened(null), [result]);

  const shown = opened ?? result;
  const reads = !!app?.getHostCapabilities()?.serverResources;

  // open_in_app gives a link to follow, not a page to show
  const launch = async (space, path) => {
    setFailed("");
    setNote("");
    setBusy(true);
    try {
      const r = await app.callServerTool({ name: "open_in_app", arguments: { space, path } });
      if (notRun(r)) {
        setNote(t("common.notRun"));
        return;
      }
      if (r.isError || !r.structuredContent?.link) {
        setFailed(r.content?.find((c) => c.type === "text")?.text ?? t("browser.noApp"));
        return;
      }
      await app.openLink({ url: r.structuredContent.link });
    } catch (e) {
      setFailed(t("common.unreachable", { reason: e.message }));
    } finally {
      setBusy(false);
    }
  };

  const call = async (name, args) => {
    setFailed("");
    setNote("");
    setBusy(true);
    try {
      const r = await app.callServerTool({ name, arguments: args });
      if (notRun(r)) {
        setNote(t("common.notRun"));
        return;
      }
      if (r.isError || !r.structuredContent) {
        setFailed(r.content?.find((c) => c.type === "text")?.text ?? t("common.nothing"));
        return;
      }
      setOpened(r.structuredContent);
    } catch (e) {
      setFailed(t("common.unreachable", { reason: e.message }));
    } finally {
      setBusy(false);
    }
  };

  // accept_share, decline_share and hide_share give the share as it is after, which takes its row
  const alter = async (name, args) => {
    setFailed("");
    setNote("");
    setBusy(true);
    try {
      const r = await app.callServerTool({ name, arguments: args });
      if (notRun(r)) {
        setNote(t("common.notRun"));
        return;
      }
      if (r.isError || !r.structuredContent?.id) {
        setFailed(r.content?.find((c) => c.type === "text")?.text ?? t("common.nothing"));
        return;
      }
      const after = r.structuredContent;
      setOpened((o) => {
        const now = o ?? result;
        return { ...now, shares: now.shares.map((s) => (s.id === after.id ? after : s)) };
      });
    } catch (e) {
      setFailed(t("common.unreachable", { reason: e.message }));
    } finally {
      setBusy(false);
    }
  };

  // a document's text, as the server's resource of it gives it
  const read = async (space, path) => {
    setFailed("");
    setNote("");
    setBusy(true);
    try {
      const r = await app.readServerResource({ uri: resource(space.id, path) });
      const doc = r.contents?.find((c) => typeof c.text === "string");
      if (!doc) {
        setFailed(t("common.nothing"));
        return;
      }
      setOpened({ space, path, text: doc.text, mimeType: doc.mimeType });
    } catch (e) {
      setFailed(t("browser.unreadable", { reason: e.message }));
    } finally {
      setBusy(false);
    }
  };

  const page = shown && pageOf(shown);

  // each is what a click calls, or undefined when it opens nothing, which leaves the click disabled
  const nav = {
    spaces: () => (can("list_spaces") ? () => call("list_spaces", {}) : undefined),
    space: (id) => (can("get_space") ? () => call("get_space", { space: id }) : undefined),
    folder: (space, path) => (can("list_folder") ? () => call("list_folder", { space, path }) : undefined),
    item: (space, path) => (can("get_item") ? () => call("get_item", { space, path }) : undefined),
    // space is an id and a name, the breadcrumb's
    read: (space, path) => (reads ? () => read(space, path) : undefined),
    link: (url) => (url ? () => app.openLink({ url }) : undefined),
    app: (space, path) => (can("open_in_app") ? () => launch(space, path) : undefined),
    share: (tool, args) => (can(tool) ? () => alter(tool, args) : undefined),
    // a search that takes its arguments, as a filter gives them
    search: () => (can("search") ? (args) => call("search", args) : undefined),
    restore: (space, key) => (can("restore_from_trash") ? () => call("restore_from_trash", { space, key }) : undefined),
    ask: (kind, space, path, key) => (can(answers[kind]) ? () => setAsked({ kind, space, path, key }) : undefined),
  };
  const newFolder = page === "folder" && nav.ask("folder", shown.space.id, shown.path);
  // the trash of every space has no one space to empty
  const emptyTrash =
    page === "trash" && shown.space && shown.deleted.length > 0 && nav.ask("empty", shown.space.id, shown.space.name);
  const places = shown ? crumbs(page, shown, nav, t) : [];
  // the picture comes beside the host's result, a document a click opened has none
  const picture = page === "read" && shown === result && shown.pictured && content.find((c) => c.type === "image");
  const openLink = page === "read" && nav.link(shown.link);
  // the host's result is still here, so going back calls nothing, which works in any host and
  // after a call it did not run; after a change the result is as it was before it
  const back = opened && (() => {
    setOpened(null);
    setFailed("");
    setNote("");
  });

  return (
    <ViewFrame ready={!!shown} error={error} waiting={t("common.waiting")}>
      <Card aria-busy={busy}>
        <CardHeader className="flex items-center justify-between gap-2">
          <Breadcrumb className="min-w-0">
            <BreadcrumbList>
              {places.map((p, i) => {
                const last = i === places.length - 1;
                // the separator is an item of the list of its own, beside the places
                return (
                  <Fragment key={i}>
                    {i > 0 && <BreadcrumbSeparator />}
                    <BreadcrumbItem>
                      {last || !p.open ? (
                        <BreadcrumbPage className={last ? "font-semibold" : "text-muted-foreground"}>{p.label}</BreadcrumbPage>
                      ) : (
                        <BreadcrumbLink render={<button type="button" onClick={p.open} />}>
                          {p.label}
                        </BreadcrumbLink>
                      )}
                    </BreadcrumbItem>
                  </Fragment>
                );
              })}
            </BreadcrumbList>
          </Breadcrumb>
          <div className="flex flex-none items-center gap-2">
            {busy && <Spinner aria-label={t("common.opening")} className="text-muted-foreground" />}
            {newFolder && (
              <Button variant="outline" size="sm" onClick={newFolder}>
                <FolderPlusIcon />
                {t("browser.newFolder")}
              </Button>
            )}
            {openLink && (
              <Button variant="ghost" size="sm" onClick={openLink}>
                <ExternalLinkIcon /> {t("common.openInOpenCloud")}
              </Button>
            )}
            {emptyTrash && (
              <Button variant="outline" size="sm" onClick={emptyTrash}>
                <Trash2Icon />
                {t("browser.emptyTrash")}
              </Button>
            )}
            {/* always last and there, so it stays in one place, away from the breadcrumb; it opens
                nothing at the start */}
            <Button
              variant="ghost"
              size="icon-sm"
              className="text-muted-foreground"
              disabled={!back}
              onClick={back || undefined}
              aria-label={t("browser.back")}
              title={t("browser.back")}
            >
              <Undo2Icon />
            </Button>
          </div>
        </CardHeader>

        {/* a table's cells pad themselves, so their text lines up with the breadcrumb */}
        <CardContent className={tables.includes(page) ? "grid gap-3 px-2" : "grid gap-3"}>
          {failed && (
            <p
              role="alert"
              className={`rounded-lg bg-error-container px-3 py-2 text-on-error-container ${tables.includes(page) ? "mx-2" : ""}`}
            >
              {failed}
            </p>
          )}
          {note && (
            <p role="status" className="px-2 text-sm text-muted-foreground">
              {note}
            </p>
          )}
          {page === "spaces" && <Spaces spaces={shown.spaces} nav={nav} />}
          {page === "space" && <Space space={shown} nav={nav} />}
          {page === "folder" && <Folder folder={shown} nav={nav} />}
          {page === "item" && <Item item={shown} nav={nav} />}
          {page === "hits" && <Hits found={shown} nav={nav} />}
          {page === "trash" && <Trash trash={shown} nav={nav} />}
          {page === "tags" && <Tags tags={shown.tags} nav={nav} />}
          {page === "received" && <Received shares={shown.shares} nav={nav} />}
          {page === "outgoing" && <Outgoing shared={shown.shared} nav={nav} />}
          {page === "documents" && <Documents shelf={shown} nav={nav} />}
          {page === "apps" && <Apps apps={shown.apps} />}
          {/* a frame grows with its content, so a picture's height in vh would shrink with it */}
          {picture && (
            <img
              src={`data:${picture.mimeType};base64,${picture.data}`}
              alt={shown.path}
              className="mx-auto max-h-[32rem] max-w-full rounded-md object-contain"
            />
          )}
          {page === "read" && !picture && (
            <Text text={shown.text ?? ""} mimeType={shown.mimeType} path={shown.path} open={(url) => app.openLink({ url })} />
          )}
        </CardContent>
      </Card>
      {asked && <Ask asked={asked} done={() => setAsked(null)} call={call} />}
    </ViewFrame>
  );
}
