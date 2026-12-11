const units = ["B", "KB", "MB", "GB", "TB", "PB"];

/** Formats a byte count for people, e.g. 1.8 TB (decimal units, like disk vendors). */
export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
  const i = Math.min(Math.floor(Math.log10(bytes) / 3), units.length - 1);
  const value = bytes / 1000 ** i;
  return `${value >= 100 || i === 0 ? Math.round(value) : value.toFixed(1)} ${units[i]}`;
}

/**
 * SVG path for a superellipse ("squircle") centred on cx, cy.
 * n = 2 is an ellipse; n = 4 to 5 gives the soft-square squircle look.
 */
export function squirclePath(
  cx: number,
  cy: number,
  w: number,
  h: number,
  n = 4.5,
): string {
  const a = w / 2;
  const b = h / 2;
  const steps = 72;
  const pts: string[] = [];
  for (let i = 0; i < steps; i++) {
    const t = (i / steps) * Math.PI * 2;
    const c = Math.cos(t);
    const s = Math.sin(t);
    const x = cx + a * Math.sign(c) * Math.abs(c) ** (2 / n);
    const y = cy + b * Math.sign(s) * Math.abs(s) ** (2 / n);
    pts.push(`${x.toFixed(2)},${y.toFixed(2)}`);
  }
  return `M${pts.join("L")}Z`;
}

const platformNames: Record<string, string> = {
  windows: "Windows",
  macos: "macOS",
  linux: "Linux",
  ios: "iPhone or iPad",
  android: "Android",
  other: "Other",
};

export function platformName(p: string): string {
  return platformNames[p] ?? p;
}

/** "just now", "5 minutes ago", "3 hours ago", "2 days ago", or a date. */
export function timeAgo(iso: string, now = Date.now()): string {
  const seconds = Math.round((now - new Date(iso).getTime()) / 1000);
  if (seconds < 60) return "just now";
  const rtf = new Intl.RelativeTimeFormat("en", { numeric: "auto" });
  if (seconds < 3600) return rtf.format(-Math.round(seconds / 60), "minute");
  if (seconds < 86400) return rtf.format(-Math.round(seconds / 3600), "hour");
  if (seconds < 86400 * 14)
    return rtf.format(-Math.round(seconds / 86400), "day");
  return formatDate(iso);
}

export function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString("en", {
    day: "numeric",
    month: "short",
    year: "numeric",
  });
}

/** "1 file", "2 files", "1,240 files". */
export function count(n: number, noun: string): string {
  return `${n.toLocaleString("en")} ${noun}${n === 1 ? "" : "s"}`;
}
