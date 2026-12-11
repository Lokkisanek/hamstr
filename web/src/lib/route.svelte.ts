// A tiny hash router: #/files?device=…&folder=…&snap=…&path=…
// The hash keeps the server simple (one page) and makes Back work.

export type Route =
  { page: "overview" } | { page: "files"; params: URLSearchParams };

function parse(hash: string): Route {
  const h = hash.replace(/^#\/?/, "");
  const [page, query = ""] = h.split("?", 2);
  if (page === "files")
    return { page: "files", params: new URLSearchParams(query) };
  return { page: "overview" };
}

export const route = $state<{ current: Route }>({
  current: parse(location.hash),
});

window.addEventListener("hashchange", () => {
  route.current = parse(location.hash);
});

/** Link to the files page; empty values are left out. */
export function filesHref(
  params: Record<string, string | undefined> = {},
): string {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v) q.set(k, v);
  const s = q.toString();
  return `#/files${s ? `?${s}` : ""}`;
}
