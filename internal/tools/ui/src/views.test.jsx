// every view with the results of its tools as the server gives them: TestTheViewsGetTheResultsOfTheirTools
// of internal/tools writes them, so a result whose shape changes reaches these tests
import { readdirSync, readFileSync } from "node:fs";
import { basename, resolve } from "node:path";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, onTestFinished, test, vi } from "vitest";
import i18n from "@/shared/i18n";
import { BrowserView, crumbs, pageOf, resource } from "@/views/browser";
import { HistoryView } from "@/views/history";
import { SharesView } from "@/views/shares";

const shapes = resolve(import.meta.dirname, "../../testdata/views");
const results = Object.fromEntries(
  readdirSync(shapes).map((f) => [basename(f, ".json"), JSON.parse(readFileSync(resolve(shapes, f), "utf8"))]),
);

const views = { browser: BrowserView, history: HistoryView, shares: SharesView };

// the page of the browser each of its tools opens
const pages = {
  list_spaces: "spaces",
  get_space: "space",
  create_space: "space",
  update_space: "space",
  disable_space: "space",
  restore_space: "space",
  list_folder: "folder",
  create_folder: "folder",
  write_file: "folder",
  copy_item: "folder",
  move_item: "folder",
  delete_item: "folder",
  add_tags: "folder",
  remove_tags: "folder",
  restore_from_trash: "folder",
  restore_version: "folder",
  get_item: "item",
  read_file: "read",
  read_section: "read",
  preview_image: "read",
  search: "hits",
  list_favorites: "hits",
  list_tags: "tags",
  list_trash: "trash",
  delete_from_trash: "trash",
  empty_trash: "trash",
  list_shared_with_me: "received",
  list_shared_by_me: "outgoing",
  list_documents: "documents",
  list_apps: "apps",
};

// a host that relays every call and answers each with the result of that tool
const host = () => ({
  callServerTool: vi.fn(async ({ name }) => results[name] ?? { isError: true, content: [{ type: "text", text: name }] }),
  readServerResource: vi.fn(async ({ uri }) => ({ contents: [{ uri, mimeType: "text/markdown", text: "# Read\n\nin place" }] })),
  openLink: vi.fn(async () => ({})),
  getHostCapabilities: () => ({ serverTools: {}, serverResources: {} }),
});

// again is the call the server names with a read, which the results written lack
const show = (name, app = host(), again = null) => {
  const { view, structuredContent, content = [] } = results[name];
  const View = views[view];
  render(<View app={app} can={() => true} result={structuredContent} content={content} again={again} error="" />);
  return app;
};

// a word a view shows without a translation, and what React warns about, fail the test
let missing, warned;
beforeEach(async () => {
  missing = [];
  warned = [];
  i18n.options.saveMissing = true;
  i18n.options.missingKeyHandler = (_lngs, _ns, key) => missing.push(key);
  await i18n.changeLanguage("en");
  vi.spyOn(console, "error").mockImplementation((...args) => warned.push(args.join(" ")));
  vi.spyOn(console, "warn").mockImplementation((...args) => warned.push(args.join(" ")));
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  expect(missing).toEqual([]);
  expect(warned).toEqual([]);
});

describe("every result", () => {
  test.each(Object.keys(results))("%s renders without a missing word", (name) => {
    show(name);
    expect(screen.queryByRole("alert")).toBeNull();
    expect(document.body.textContent).not.toContain(i18n.t("common.waiting"));
  });

  test.each(Object.keys(results))("%s renders in German", async (name) => {
    await i18n.changeLanguage("de");
    show(name);
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

describe("the browser", () => {
  const browser = Object.keys(results).filter((n) => results[n].view === "browser");

  test("knows every tool it shows", () => {
    expect(browser.toSorted()).toEqual(Object.keys(pages).toSorted());
  });

  test.each(browser)("opens the page of %s", (name) => {
    expect(pageOf(results[name].structuredContent)).toBe(pages[name]);
  });

  test("puts a document under the breadcrumb to its folder", () => {
    const r = results.read_file.structuredContent;
    const nav = { spaces: () => undefined, folder: (id, path) => `${id}:${path}` };
    const t = (k) => k;
    expect(crumbs("read", r, nav, t)).toEqual([
      { label: "browser.spaces", open: undefined },
      { label: r.space.name, open: `${r.space.id}:` },
      { label: "restore.md", open: `${r.space.id}:restore.md` },
    ]);
  });

  test("names a document's resource with each segment escaped", () => {
    expect(resource("storage$docs!a", "guides/a b#.md")).toBe("opencloud:///spaces/storage%24docs!a/guides/a%20b%23.md");
  });

  test("shows a picture beside the result", () => {
    show("preview_image");
    const img = screen.getByRole("img");
    expect(img.getAttribute("src")).toMatch(/^data:image\/png;base64,/);
  });

  test("opens a space of the tiles with get_space", async () => {
    const app = show("list_spaces");
    const name = results.list_spaces.structuredContent.spaces[0].name;
    fireEvent.click(screen.getAllByText(name)[0]);
    await waitFor(() => expect(app.callServerTool).toHaveBeenCalled());
    expect(app.callServerTool.mock.calls[0][0].name).toBe("get_space");
  });

  test("marks a vault and offers no browse of its files", () => {
    // a project space as list_spaces gives it, made a vault as OpenCloud's web app makes one
    const { spaces } = results.list_spaces.structuredContent;
    const vault = { ...spaces.find((s) => s.type === "project"), vault: true };
    render(<BrowserView app={host()} can={() => true} result={{ spaces: [vault] }} content={[]} again={null} error="" />);
    expect(screen.getByText(vault.name).nextSibling.textContent).toBe(i18n.t("browser.vault"));
    cleanup();
    render(<BrowserView app={host()} can={() => true} result={vault} content={[]} again={null} error="" />);
    expect(screen.getByRole("status").textContent).toBe(i18n.t("browser.vaultNote"));
    expect(screen.queryByRole("button", { name: i18n.t("browser.browse") })).toBeNull();
  });

  test("lists a document's folder from its breadcrumb", async () => {
    const app = show("read_file");
    const r = results.read_file.structuredContent;
    fireEvent.click(screen.getByRole("button", { name: r.space.name }));
    await waitFor(() => expect(app.callServerTool).toHaveBeenCalled());
    expect(app.callServerTool.mock.calls[0][0]).toEqual({ name: "list_folder", arguments: { space: r.space.id, path: "" } });
    await screen.findByText("guides");
  });

  test("makes room below for an open menu", async () => {
    // jsdom has no ResizeObserver and lays nothing out to observe
    vi.stubGlobal("ResizeObserver", class { observe() {} disconnect() {} });
    onTestFinished(() => vi.unstubAllGlobals());
    show("search");
    fireEvent.click(screen.getByRole("button", { name: i18n.t("filter.type") }));
    await screen.findByRole("menu");
    await waitFor(() => expect(document.body.style.minHeight).not.toBe(""));
    fireEvent.keyDown(screen.getByRole("menu"), { key: "Escape" });
    await waitFor(() => expect(document.body.style.minHeight).toBe(""));
  });

  test("names a hit on a space itself by the space, without a rename or delete", async () => {
    vi.stubGlobal("ResizeObserver", class { observe() {} disconnect() {} });
    onTestFinished(() => vi.unstubAllGlobals());
    const result = { ...results.search.structuredContent, hits: [{ space: "s$handbook", spaceName: "Handbook", path: "", folder: true }] };
    render(<BrowserView app={host()} can={() => true} result={result} content={[]} again={null} error="" />);
    fireEvent.click(screen.getByRole("button", { name: i18n.t("files.actionsFor", { name: "Handbook" }) }));
    await screen.findByRole("menuitem", { name: i18n.t("files.details") });
    expect(screen.queryByRole("menuitem", { name: i18n.t("files.rename") })).toBeNull();
    expect(screen.queryByRole("menuitem", { name: i18n.t("files.delete") })).toBeNull();
  });

  test("starts at the first hit again when a filter changes", async () => {
    vi.stubGlobal("ResizeObserver", class { observe() {} disconnect() {} });
    onTestFinished(() => vi.unstubAllGlobals());
    const app = host();
    const result = { ...results.search.structuredContent, filter: { query: "restore", limit: 10, offset: 10 } };
    render(<BrowserView app={app} can={() => true} result={result} content={[]} again={null} error="" />);
    fireEvent.click(screen.getByRole("button", { name: i18n.t("filter.type") }));
    fireEvent.click(await screen.findByRole("menuitemradio", { name: i18n.t("filter.types.pdf") }));
    await waitFor(() => expect(app.callServerTool).toHaveBeenCalled());
    expect(app.callServerTool.mock.calls[0][0]).toEqual({ name: "search", arguments: { query: "restore", limit: 10, type: "pdf" } });
  });

  test("goes back to the host's result without a call", async () => {
    const app = show("read_file");
    const back = { name: i18n.t("common.back") };
    expect(screen.getByRole("button", back).disabled).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: results.read_file.structuredContent.space.name }));
    await screen.findByText("guides");
    fireEvent.click(screen.getByRole("button", back));
    expect(screen.queryByText("guides")).toBeNull();
    expect(screen.getByRole("button", back).disabled).toBe(true);
    expect(app.callServerTool).toHaveBeenCalledTimes(1);
  });

  // a host's answer to a call the user cancelled
  test("keeps its page and says only that when the host does not run a call", async () => {
    const app = host();
    app.callServerTool.mockResolvedValue({ content: [], isError: true });
    show("read_file", app);
    const r = results.read_file.structuredContent;
    fireEvent.click(screen.getByRole("button", { name: r.space.name }));
    await screen.findByText(i18n.t("common.notRun"));
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByRole("button", { name: r.space.name })).toBeTruthy();
  });
});

describe("a refresh", () => {
  const refresh = { name: i18n.t("common.refresh") };

  test("repeats the read the server named and shows its result anew", async () => {
    const app = host();
    const again = { name: "list_folder", arguments: { space: "Docs", path: "guides" } };
    app.callServerTool.mockResolvedValue({ ...results.list_spaces, _meta: { "opencloud.eu/again": { name: "list_spaces", arguments: {} } } });
    show("list_folder", app, again);
    fireEvent.click(screen.getByRole("button", refresh));
    await screen.findByText(i18n.t("browser.spaces"), { selector: "[aria-current]" });
    expect(app.callServerTool).toHaveBeenCalledWith({ name: "list_folder", arguments: again.arguments });
    // refreshed, the host's result is the start, there is nothing to go back to
    expect(screen.getByRole("button", { name: i18n.t("common.back") }).disabled).toBe(true);
  });

  test("reads the folder a change showed, as a change is never repeated", async () => {
    const app = show("create_folder");
    const folder = results.create_folder.structuredContent;
    fireEvent.click(screen.getByRole("button", refresh));
    await waitFor(() =>
      expect(app.callServerTool).toHaveBeenCalledWith({
        name: "list_folder",
        arguments: { space: folder.space.id, path: folder.path },
      }),
    );
  });

  test("is disabled where nothing names a read", () => {
    show("search");
    expect(screen.getByRole("button", refresh).disabled).toBe(true);
  });

  test("reads the shares a change of a share showed", async () => {
    const app = show("share_item");
    const shares = results.share_item.structuredContent;
    fireEvent.click(screen.getByRole("button", refresh));
    await waitFor(() =>
      expect(app.callServerTool).toHaveBeenCalledWith({
        name: "list_permissions",
        arguments: { space: shares.space.id, path: shares.path },
      }),
    );
  });

  test("of the history repeats the read the server named", async () => {
    const app = show("list_versions", host(), { name: "list_versions", arguments: { space: "Docs", path: "a.md" } });
    fireEvent.click(screen.getByRole("button", refresh));
    await waitFor(() =>
      expect(app.callServerTool).toHaveBeenCalledWith({ name: "list_versions", arguments: { space: "Docs", path: "a.md" } }),
    );
  });
});

describe("the words", () => {
  const en = JSON.parse(readFileSync(resolve(import.meta.dirname, "locales/en.json"), "utf8"));
  const de = JSON.parse(readFileSync(resolve(import.meta.dirname, "locales/de.json"), "utf8"));
  const keys = (o, at = "") =>
    Object.entries(o).flatMap(([k, v]) => (typeof v === "object" ? keys(v, `${at}${k}.`) : [`${at}${k}`]));

  test("are in English and German alike", () => {
    expect(keys(de).toSorted()).toEqual(keys(en).toSorted());
  });

  test("that a view names are all there", () => {
    const named = new Set();
    const walk = (dir) => {
      for (const e of readdirSync(dir, { withFileTypes: true })) {
        const path = resolve(dir, e.name);
        if (e.isDirectory()) {
          walk(path);
        } else if (/\.jsx?$/.test(e.name) && !e.name.includes(".test.")) {
          for (const [, call, trans] of readFileSync(path, "utf8").matchAll(/\bt\("([^"]+)"|i18nKey="([^"]+)"/g)) {
            named.add(call ?? trans);
          }
        }
      }
    };
    walk(import.meta.dirname);
    const all = new Set(keys(en));
    expect([...named].filter((k) => !all.has(k) && !all.has(`${k}_one`))).toEqual([]);
  });
});
