// how the views put a space into words: its kind, and its quota as a share, a text and whether it is nearly full
import i18n from "@/shared/i18n";

// in OpenCloud's units, which count in thousands
export const bytes = (n) => {
  const units = ["B", "KB", "MB", "GB", "TB", "PB"];
  let i = 0;
  while (n >= 1000 && i < units.length - 1) {
    n /= 1000;
    i++;
  }
  return `${i === 0 ? n : Number(n.toFixed(1))} ${units[i]}`;
};

// a kind OpenCloud adds later keeps its own word
export const kind = (type) =>
  type ? i18n.t(`common.kind.${type}`, { defaultValue: type[0].toUpperCase() + type.slice(1) }) : "";

// quota is null for a space without one, like the virtual Shares
export const quota = (q) => {
  if (!q) {
    return null;
  }
  const share = q.total > 0 ? Math.min(1, (q.used ?? 0) / q.total) : 0;
  return {
    share,
    text:
      q.total > 0
        ? i18n.t("common.quota", { used: bytes(q.used ?? 0), total: bytes(q.total), percent: Math.round(share * 100) })
        : i18n.t("common.quotaUnlimited", { used: bytes(q.used ?? 0) }),
    // a space nine tenths full is about to refuse uploads
    full: share >= 0.9,
  };
};
