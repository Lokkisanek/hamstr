// What kind of file a name is, for icons and previews. Matches the server's
// list of types it lets the browser show (server/internal/httpapi/files.go).

export type FileKind = "image" | "video" | "audio" | "pdf" | "text" | "other";

const kinds: Record<string, FileKind> = {};
for (const e of ["jpg", "jpeg", "png", "gif", "webp", "avif", "bmp"])
  kinds[e] = "image";
for (const e of ["mp4", "m4v", "mov", "webm", "ogv"]) kinds[e] = "video";
for (const e of ["mp3", "m4a", "aac", "ogg", "oga", "opus", "wav", "flac"])
  kinds[e] = "audio";
kinds.pdf = "pdf";
for (const e of [
  "txt",
  "md",
  "markdown",
  "log",
  "csv",
  "tsv",
  "json",
  "yaml",
  "yml",
  "toml",
  "ini",
  "conf",
  "cfg",
  "env",
  "xml",
  "html",
  "htm",
  "css",
  "js",
  "ts",
  "go",
  "py",
  "rb",
  "rs",
  "java",
  "kt",
  "swift",
  "c",
  "h",
  "cpp",
  "cs",
  "php",
  "sh",
  "ps1",
  "bat",
  "sql",
  "svg",
  "tex",
  "srt",
  "vtt",
])
  kinds[e] = "text";

export function fileKind(name: string): FileKind {
  const dot = name.lastIndexOf(".");
  if (dot <= 0) return "other";
  return kinds[name.slice(dot + 1).toLowerCase()] ?? "other";
}

/** Joins folder path parts inside a backup: "", "a" → "a"; "a", "b" → "a/b". */
export function joinPath(dir: string, name: string): string {
  return dir ? `${dir}/${name}` : name;
}

/** A file to preview; `where` says where it is, for search results. */
export type PreviewItem = {
  device: string;
  snapshot: string;
  path: string;
  name: string;
  size: number;
  modified: string;
  where?: string;
};
