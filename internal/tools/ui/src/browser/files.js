// how the browser puts a file into words: its name, folder, icon, the search's marks and
// what its menu does
import {
  AppWindowIcon,
  BookOpenTextIcon,
  ExternalLinkIcon,
  FileArchiveIcon,
  FileCodeIcon,
  FileIcon,
  FileImageIcon,
  FileMusicIcon,
  FileSpreadsheetIcon,
  FileTextIcon,
  FileVideoIcon,
  FolderIcon,
  InfoIcon,
  PencilIcon,
  Trash2Icon,
} from "lucide-react";
import i18n from "@/shared/i18n";

export const base = (p) => p.slice(p.lastIndexOf("/") + 1);

// what a file is called; a hit on a space or a shared folder itself has no path, only the space's name
export const title = (e) => base(e.path) || e.spaceName;

// the folder of a path, "" at the top of its space
export const dir = (p) => p.slice(0, Math.max(0, p.lastIndexOf("/")));

// the icon of a file by its type, the first that matches
const icons = [
  [/^image\//, FileImageIcon],
  [/^video\//, FileVideoIcon],
  [/^audio\//, FileMusicIcon],
  [/zip|tar|compressed|7z|rar/, FileArchiveIcon],
  [/spreadsheet|excel|csv/, FileSpreadsheetIcon],
  [/json|xml|javascript|x-sh|x-python|x-go/, FileCodeIcon],
  [/^text\/|pdf|document|word/, FileTextIcon],
];

// what the server reads as text, the types of its documents in resources.go
const readable = (p) => /\.(md|markdown|txt|csv|pdf|docx|xlsx|odt|ods)$/i.test(p);

// a row's menu in its space, an id and a name: an action whose click opens nothing is left out
export const actions = (e, space, nav) => [
  { label: i18n.t("files.read"), Icon: BookOpenTextIcon, onClick: !e.folder && readable(e.path) && nav.read(space, e.path) },
  { label: i18n.t("files.details"), Icon: InfoIcon, onClick: nav.item(space.id, e.path) },
  { label: i18n.t("common.openInOpenCloud"), Icon: ExternalLinkIcon, onClick: nav.link(e.link) },
  { label: i18n.t("files.openInApp"), Icon: AppWindowIcon, onClick: !e.folder && e.path && nav.app(space.id, e.path) },
  { label: i18n.t("files.rename"), Icon: PencilIcon, onClick: e.path && nav.ask("rename", space.id, e.path) },
  { label: i18n.t("files.delete"), Icon: Trash2Icon, onClick: e.path && nav.ask("delete", space.id, e.path) },
];

export const icon = (e) => (e.folder ? FolderIcon : (icons.find(([t]) => t.test(e.mimeType ?? ""))?.[1] ?? FileIcon));

// the search's highlights as text and marked parts: OpenCloud keeps its <mark> tags and escapes
// everything else, so a part is unescaped into text and nothing of a file's content becomes markup
// a textarea takes its content as text with entities, keeps the spaces a parsed page drops at its
// start, and runs nothing
const unescape = (s) => {
  const t = document.createElement("textarea");
  t.innerHTML = s;
  return t.value;
};

export const marks = (s) =>
  s.split(/<mark>(.*?)<\/mark>/s).map((text, i) => ({ text: unescape(text), marked: i % 2 === 1 }));
