// Typed client for the Hamstr REST API (/api/v1).

export type User = {
  id: number;
  username: string;
  display_name: string;
  role: "admin" | "member";
};

export type StorageInfo = {
  path: string;
  free_bytes: number;
  total_bytes: number;
};

export type SetupResult = {
  user: User;
  storage: StorageInfo;
  recovery_key: string;
  instance_id: string;
};

export type ServerInfo = {
  version: string;
  commit: string;
  instance_id: string;
  storage: StorageInfo;
  storage_error?: string;
};

export type Device = {
  id: string;
  name: string;
  platform: "windows" | "macos" | "linux" | "ios" | "android" | "other";
  hostname: string;
  created_at: string;
  last_seen_at: string | null;
};

export type PairingCode = {
  code: string;
  expires_at: string;
};

export type Snapshot = {
  id: string;
  time: string;
  files: number;
  bytes: number;
  incomplete?: boolean;
};

/** A folder a device backs up, with its newest backup. */
export type BackedUpFolder = {
  path: string;
  name: string;
  host: string;
  user: string;
  latest: Snapshot;
  snapshots: number;
};

export type Entry = {
  name: string;
  type: "folder" | "file" | "link";
  size: number;
  modified: string;
  files?: number;
};

export type SearchHit = {
  device: string;
  device_name: string;
  folder: string;
  folder_name: string;
  snapshot: string;
  path: string;
  name: string;
  type: 'folder' | 'file';
  size: number;
  modified: string;
};

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}

async function request<T>(
  method: string,
  path: string,
  body?: unknown,
): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`/api/v1${path}`, {
      method,
      credentials: "same-origin",
      headers: body === undefined ? {} : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(
      0,
      "network",
      "Can't reach the Hamstr server. Check that it is running.",
    );
  }

  if (res.status === 204) return undefined as T;

  let data: unknown = null;
  try {
    data = await res.json();
  } catch {
    // Non-JSON body; handled below.
  }

  if (!res.ok) {
    const err = (data as { error?: { code?: string; message?: string } } | null)
      ?.error;
    throw new ApiError(
      res.status,
      err?.code ?? "http_error",
      err?.message ?? `The server answered with HTTP ${res.status}.`,
    );
  }
  return data as T;
}

export const api = {
  setupStatus: () => request<{ complete: boolean }>("GET", "/setup/status"),
  verifyCode: (code: string) =>
    request<void>("POST", "/setup/verify-code", { code }),
  checkStorage: (code: string, path: string) =>
    request<StorageInfo>("POST", "/setup/check-storage", { code, path }),
  completeSetup: (input: {
    code: string;
    admin: { username: string; display_name: string; password: string };
    storage_path: string;
  }) => request<SetupResult>("POST", "/setup", input),

  login: (username: string, password: string) =>
    request<{ user: User }>("POST", "/auth/login", { username, password }),
  logout: () => request<void>("POST", "/auth/logout"),
  me: () => request<{ user: User }>("GET", "/auth/me"),

  server: () => request<ServerInfo>("GET", "/server"),

  devices: () => request<{ devices: Device[] }>("GET", "/devices"),
  createPairingCode: () =>
    request<PairingCode>("POST", "/devices/pairing-codes", {}),
  removeDevice: (id: string) =>
    request<void>("DELETE", `/devices/${encodeURIComponent(id)}`),

  folders: (device: string) =>
    request<{ folders: BackedUpFolder[] }>(
      "GET",
      `/devices/${encodeURIComponent(device)}/folders`,
    ),
  snapshots: (device: string, folder: string) =>
    request<{ snapshots: Snapshot[] }>(
      "GET",
      `/devices/${encodeURIComponent(device)}/snapshots?folder=${encodeURIComponent(folder)}`,
    ),
  entries: (device: string, snapshot: string, path: string) =>
    request<{ path: string; entries: Entry[] }>(
      "GET",
      `${snapshotBase(device, snapshot)}/entries?path=${encodeURIComponent(path)}`,
    ),
};

export const search = (q: string) =>
  request<{ results: SearchHit[]; more: boolean }>('GET', `/search?q=${encodeURIComponent(q)}`);

function snapshotBase(device: string, snapshot: string) {
  return `/devices/${encodeURIComponent(device)}/snapshots/${encodeURIComponent(snapshot)}`;
}

/** URL of a file in a backup, for <img>, <video> or a download link. */
export function fileUrl(
  device: string,
  snapshot: string,
  path: string,
  download = false,
): string {
  return `/api/v1${snapshotBase(device, snapshot)}/file?path=${encodeURIComponent(path)}${download ? "&download=1" : ""}`;
}

/** URL that downloads a folder from a backup as a zip. */
export function zipUrl(device: string, snapshot: string, path: string, name: string): string {
  return `/api/v1${snapshotBase(device, snapshot)}/zip?path=${encodeURIComponent(path)}&name=${encodeURIComponent(name)}`;
}
