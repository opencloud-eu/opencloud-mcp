// the spaces, a space, a folder, an item, search hits, the tags, the trash and the shares in one
// view, as list_spaces, get_space, list_folder, get_item, search, list_favorites, list_tags,
// list_trash, list_shared_with_me and list_shared_by_me give them: a host such as LibreChat shows one view at a
// time, so a click moves within it by calling those tools through the host, when it relays them, and
// opens OpenCloud otherwise; a change asks in a dialog of its own first
import { useEffect, useState } from "react";
import { FolderPlusIcon, Trash2Icon } from "lucide-react";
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
import Ask from "@/browser/Ask";
import Folder from "@/browser/Folder";
import Hits from "@/browser/Hits";
import Item from "@/browser/Item";
import Outgoing from "@/browser/Outgoing";
import Received from "@/browser/Received";
import Space from "@/browser/Space";
import Spaces from "@/browser/Spaces";
import Tags from "@/browser/Tags";
import Trash from "@/browser/Trash";
import ViewFrame from "@/shared/ViewFrame";
import { useView } from "@/shared/view";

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
];
// an item has tags too, so it goes first
const pageOf = (r) =>
  typeof r.space === "string" ? "item" : (shapes.find(([list]) => Array.isArray(r[list]))?.[1] ?? "space");

// the pages that are tables, whose cells pad themselves
const tables = ["folder", "hits", "trash", "received", "outgoing"];

// the last place of a page that is no space or folder
const titles = { hits: "Search", tags: "Tags", trash: "Trash", received: "Shared with me", outgoing: "Shared by me" };

// the breadcrumb's places up to the page, each with what opens it
const crumbs = (page, r, nav) => {
  const spaces = { label: "Spaces", open: nav.spaces() };
  switch (page) {
    case "spaces":
      return [{ label: "Spaces" }];
    case "space":
      return [spaces, { label: r.name }];
    case "folder":
    case "item": {
      // a folder has its space, an item the space's id and name
      const [id, name] = page === "folder" ? [r.space.id, r.space.name] : [r.space, r.spaceName];
      const parts = r.path ? r.path.split("/") : [];
      return [
        spaces,
        { label: name, open: nav.folder(id, "") },
        ...parts.map((label, i) => ({ label, open: nav.folder(id, parts.slice(0, i + 1).join("/")) })),
      ];
    }
    case "trash":
      return r.space
        ? [spaces, { label: r.space.name, open: nav.folder(r.space.id, "") }, { label: titles.trash }]
        : [spaces, { label: titles.trash }];
    default:
      return [spaces, { label: titles[page] }];
  }
};

export default function Browser() {
  const { app, result, error } = useView("browser");
  // what a click opened in place, over the host's result
  const [opened, setOpened] = useState(null);
  const [failed, setFailed] = useState("");
  const [busy, setBusy] = useState(false);
  // the dialog a click opened, asking before a change
  const [asked, setAsked] = useState(null);

  // a new result of the host replaces whatever was opened in place
  useEffect(() => setOpened(null), [result]);

  const shown = opened ?? result;
  const inPlace = !!app?.getHostCapabilities()?.serverTools;

  // open_in_app gives a link to follow, not a page to show
  const launch = async (space, path) => {
    setFailed("");
    setBusy(true);
    try {
      const r = await app.callServerTool({ name: "open_in_app", arguments: { space, path } });
      if (r.isError || !r.structuredContent?.link) {
        setFailed(r.content?.find((c) => c.type === "text")?.text ?? "OpenCloud gave no app to open it in.");
        return;
      }
      await app.openLink({ url: r.structuredContent.link });
    } catch (e) {
      setFailed(`OpenCloud could not be reached: ${e.message}`);
    } finally {
      setBusy(false);
    }
  };

  const call = async (name, args) => {
    setFailed("");
    setBusy(true);
    try {
      const r = await app.callServerTool({ name, arguments: args });
      if (r.isError || !r.structuredContent) {
        setFailed(r.content?.find((c) => c.type === "text")?.text ?? "OpenCloud gave nothing to show.");
        return;
      }
      setOpened(r.structuredContent);
    } catch (e) {
      setFailed(`OpenCloud could not be reached: ${e.message}`);
    } finally {
      setBusy(false);
    }
  };

  // accept_share, decline_share and hide_share give the share as it is after, which takes its row
  const alter = async (name, args) => {
    setFailed("");
    setBusy(true);
    try {
      const r = await app.callServerTool({ name, arguments: args });
      if (r.isError || !r.structuredContent?.id) {
        setFailed(r.content?.find((c) => c.type === "text")?.text ?? "OpenCloud gave nothing to show.");
        return;
      }
      const after = r.structuredContent;
      setOpened((o) => {
        const now = o ?? result;
        return { ...now, shares: now.shares.map((s) => (s.id === after.id ? after : s)) };
      });
    } catch (e) {
      setFailed(`OpenCloud could not be reached: ${e.message}`);
    } finally {
      setBusy(false);
    }
  };

  const page = shown && pageOf(shown);

  // each is what a click calls, or undefined when it opens nothing, which leaves the click disabled
  const nav = {
    spaces: () => (inPlace ? () => call("list_spaces", {}) : undefined),
    space: (id) => (inPlace ? () => call("get_space", { space: id }) : undefined),
    folder: (space, path) => (inPlace ? () => call("list_folder", { space, path }) : undefined),
    item: (space, path) => (inPlace ? () => call("get_item", { space, path }) : undefined),
    link: (url) => (url ? () => app.openLink({ url }) : undefined),
    app: (space, path) => (inPlace ? () => launch(space, path) : undefined),
    share: (tool, args) => (inPlace ? () => alter(tool, args) : undefined),
    // a search that takes its arguments, as a filter gives them
    search: () => (inPlace ? (args) => call("search", args) : undefined),
    restore: (space, key) => (inPlace ? () => call("restore_from_trash", { space, key }) : undefined),
    ask: (kind, space, path, key) => (inPlace ? () => setAsked({ kind, space, path, key }) : undefined),
  };
  const newFolder = page === "folder" && nav.ask("folder", shown.space.id, shown.path);
  // the trash of every space has no one space to empty
  const emptyTrash =
    page === "trash" && shown.space && shown.deleted.length > 0 && nav.ask("empty", shown.space.id, shown.space.name);
  const places = shown ? crumbs(page, shown, nav) : [];

  return (
    <ViewFrame ready={!!shown} error={error} waiting="Waiting for OpenCloud...">
      <Card aria-busy={busy}>
        <CardHeader className="flex items-center justify-between gap-2">
          <Breadcrumb className="min-w-0">
            <BreadcrumbList>
              {places.map((p, i) => {
                const last = i === places.length - 1;
                return (
                  <BreadcrumbItem key={i}>
                    {i > 0 && <BreadcrumbSeparator />}
                    {last || !p.open ? (
                      <BreadcrumbPage className={last ? "font-semibold" : "text-muted-foreground"}>{p.label}</BreadcrumbPage>
                    ) : (
                      <BreadcrumbLink render={<button type="button" className="cursor-pointer" onClick={p.open} />}>
                        {p.label}
                      </BreadcrumbLink>
                    )}
                  </BreadcrumbItem>
                );
              })}
            </BreadcrumbList>
          </Breadcrumb>
          <div className="flex flex-none items-center gap-2">
            {busy && <Spinner aria-label="Opening..." className="text-muted-foreground" />}
            {newFolder && (
              <Button variant="outline" size="sm" onClick={newFolder}>
                <FolderPlusIcon />
                New folder
              </Button>
            )}
            {emptyTrash && (
              <Button variant="outline" size="sm" onClick={emptyTrash}>
                <Trash2Icon />
                Empty trash
              </Button>
            )}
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
          {page === "spaces" && <Spaces spaces={shown.spaces} nav={nav} />}
          {page === "space" && <Space space={shown} nav={nav} />}
          {page === "folder" && <Folder folder={shown} nav={nav} />}
          {page === "item" && <Item item={shown} nav={nav} />}
          {page === "hits" && <Hits found={shown} nav={nav} />}
          {page === "trash" && <Trash trash={shown} nav={nav} />}
          {page === "tags" && <Tags tags={shown.tags} nav={nav} />}
          {page === "received" && <Received shares={shown.shares} nav={nav} />}
          {page === "outgoing" && <Outgoing shared={shown.shared} nav={nav} />}
        </CardContent>
      </Card>
      {asked && <Ask asked={asked} done={() => setAsked(null)} call={call} />}
    </ViewFrame>
  );
}
