// how the views put a space into words: its kind, and its quota as a share, a text and whether it is nearly full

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

export const kind = (type) => (type ? type[0].toUpperCase() + type.slice(1) : "");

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
        ? `${bytes(q.used ?? 0)} of ${bytes(q.total)} used (${Math.round(share * 100)}%)`
        : `${bytes(q.used ?? 0)} used, no limit`,
    // a space nine tenths full is about to refuse uploads
    full: share >= 0.9,
  };
};
