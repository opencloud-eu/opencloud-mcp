// how the views put a date, a person and an item into words
import i18n from "@/shared/i18n";

// in the host's locale, which may name a region the words have no language for
export const date = (iso) =>
  iso ? new Date(iso).toLocaleString(i18n.language, { dateStyle: "medium", timeStyle: "short" }) : "";

// the first letters of a name's first two words, for an avatar without a picture
export const initials = (n) =>
  (n ?? "")
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w[0].toUpperCase())
    .join("");

// an item's name, and the space and folder it is in, as a result gives its space and path; an empty
// path is the space itself
export const itemName = (r) => (r.path ? r.path.slice(r.path.lastIndexOf("/") + 1) : r.space?.name);
export const itemPlace = (r) =>
  r.path ? [r.space?.name, r.path.slice(0, Math.max(0, r.path.lastIndexOf("/")))].filter(Boolean).join(" / ") : i18n.t("common.space");
