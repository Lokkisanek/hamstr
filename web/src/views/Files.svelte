<script lang="ts">
  import FileIcon from '../components/FileIcon.svelte';
  import Preview from '../components/Preview.svelte';
  import {
    api,
    ApiError,
    fileUrl,
    search,
    zipUrl,
    type BackedUpFolder,
    type Device,
    type Entry,
    type SearchHit,
    type Snapshot,
  } from '../lib/api';
  import { fileKind, joinPath, type PreviewItem } from '../lib/files';
  import { count, formatBytes, platformName, timeAgo } from '../lib/format';
  import { filesHref } from '../lib/route.svelte';

  let { params, onSignedOut }: { params: URLSearchParams; onSignedOut: () => void } = $props();

  const deviceId = $derived(params.get('device') ?? '');
  const folderPath = $derived(params.get('folder') ?? '');
  const snapParam = $derived(params.get('snap') ?? '');
  const path = $derived((params.get('path') ?? '').replace(/^\/+|\/+$/g, ''));
  const q = $derived((params.get('q') ?? '').trim());

  // Thumbnails load the full image, so skip very large ones.
  const thumbLimit = 15_000_000;

  let devices = $state<Device[] | null>(null);
  let folders = $state<BackedUpFolder[] | null>(null);
  let snapshots = $state<Snapshot[] | null>(null);
  let entries = $state<Entry[] | null>(null);
  let error = $state('');
  let previewing = $state<number | null>(null);
  let query = $state('');
  let results = $state<{ hits: SearchHit[]; more: boolean } | null>(null);

  const device = $derived(devices?.find((d) => d.id === deviceId));
  const folder = $derived(folders?.find((f) => f.path === folderPath));
  const snap = $derived(snapParam || snapshots?.[0]?.id || '');
  const folderFiles = $derived(entries?.filter((e) => e.type === 'file') ?? []);
  const fileHits = $derived(results?.hits.filter((h) => h.type === 'file') ?? []);
  // What the preview steps through: the files of this folder, or of the search.
  const previewItems = $derived<PreviewItem[]>(
    q
      ? fileHits.map((h) => ({ ...h, snapshot: h.snapshot, where: hitPlace(h) }))
      : folderFiles.map((e) => ({
          device: deviceId,
          snapshot: snap,
          path: joinPath(path, e.name),
          name: e.name,
          size: e.size,
          modified: e.modified,
        })),
  );
  const crumbs = $derived(
    path ? path.split('/').map((name, i, all) => ({ name, path: all.slice(0, i + 1).join('/') })) : [],
  );

  function fail(err: unknown, what: string) {
    if (err instanceof ApiError && err.status === 401) onSignedOut();
    else error = err instanceof ApiError ? err.message : `Couldn't load ${what}.`;
  }

  $effect(() => {
    api.devices().then((r) => (devices = r.devices)).catch((e) => fail(e, 'devices'));
  });

  // With one device there's nothing to choose.
  $effect(() => {
    if (!deviceId && devices?.length === 1) location.replace(filesHref({ device: devices[0].id }));
  });

  $effect(() => {
    folders = null;
    if (!deviceId) return;
    const id = deviceId;
    api
      .folders(id)
      .then((r) => id === deviceId && (folders = r.folders))
      .catch((e) => fail(e, 'folders'));
  });

  $effect(() => {
    snapshots = null;
    if (!deviceId || !folderPath) return;
    const key = deviceId + folderPath;
    api
      .snapshots(deviceId, folderPath)
      .then((r) => key === deviceId + folderPath && (snapshots = r.snapshots))
      .catch((e) => fail(e, 'versions'));
  });

  $effect(() => {
    query = q;
  });

  $effect(() => {
    results = null;
    previewing = null;
    if (!q) return;
    const asked = q;
    search(asked)
      .then((r) => asked === q && (results = { hits: r.results, more: r.more }))
      .catch((e) => fail(e, 'search results'));
  });

  $effect(() => {
    entries = null;
    previewing = null;
    error = '';
    if (q || !deviceId || !snap) return;
    const key = `${deviceId}/${snap}/${path}`;
    api
      .entries(deviceId, snap, path)
      .then((r) => key === `${deviceId}/${snap}/${path}` && (entries = r.entries))
      .catch((e) => fail(e, 'this folder'));
  });

  function here(extra: Record<string, string | undefined>) {
    return filesHref({ device: deviceId, folder: folderPath, snap: snapParam, path, ...extra });
  }

  function chooseVersion(e: Event) {
    const id = (e.currentTarget as HTMLSelectElement).value;
    location.hash = here({ snap: id === snapshots?.[0]?.id ? undefined : id });
  }

  function submitSearch(e: SubmitEvent) {
    e.preventDefault();
    const text = query.trim();
    location.hash = text ? filesHref({ q: text }) : filesHref();
  }

  /** "MacBook / Documents / Taxes" for a search hit. */
  function hitPlace(h: SearchHit) {
    const parent = h.path.includes('/') ? h.path.slice(0, h.path.lastIndexOf('/')) : '';
    return [h.device_name, h.folder_name, ...(parent ? parent.split('/') : [])].join(' / ');
  }

  function versionLabel(s: Snapshot, i: number) {
    const when = new Date(s.time).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'medium' });
    return i === 0 ? `${when} (latest)` : when;
  }
</script>

<main>
  <div class="top">
    <form class="search" role="search" onsubmit={submitSearch}>
      <label class="visually-hidden" for="search">Search file and folder names</label>
      <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true"><circle cx="11" cy="11" r="6.5" /><path d="M16 16l4.5 4.5" /></svg>
      <input id="search" class="input sq" type="search" placeholder="Search all devices" bind:value={query} autocomplete="off" />
    </form>
    {#if deviceId && !q}
    <nav class="crumbs" aria-label="Location">
      <a href={filesHref()}>All devices</a>
      <span aria-hidden="true">/</span>
      <a href={filesHref({ device: deviceId })} aria-current={!folderPath ? 'page' : undefined}>
        {device?.name ?? 'Device'}
      </a>
      {#if folderPath}
        <span aria-hidden="true">/</span>
        <a href={here({ path: undefined })} aria-current={!path ? 'page' : undefined}>
          {folder?.name ?? folderPath}
        </a>
        {#each crumbs as c, i (c.path)}
          <span aria-hidden="true">/</span>
          <a href={here({ path: c.path })} aria-current={i === crumbs.length - 1 ? 'page' : undefined}>{c.name}</a>
        {/each}
      {/if}
    </nav>
    {/if}
  </div>

  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#if q}
    <h1>Results for “{q}”</h1>
    {#if results && results.hits.length === 0}
      <p class="muted">
        No file or folder names match. Search covers the newest backup of every folder; new backups
        show up a few minutes after they finish.
      </p>
    {:else if results}
      <ul class="list" aria-label="Search results">
        {#each results.hits as h (h.device + h.folder + h.path)}
          {@const kind = h.type === 'file' ? fileKind(h.name) : 'folder'}
          <li>
            {#if h.type === 'folder'}
              <a class="row" href={filesHref({ device: h.device, folder: h.folder, path: h.path })}>
                <span class="thumb sq folder"><FileIcon kind="folder" /></span>
                <span class="name-wrap"><span class="name">{h.name}</span><span class="place">{hitPlace(h)}</span></span>
                <span class="size muted"></span>
                <span class="size"></span>
              </a>
            {:else}
              <button class="row" onclick={() => (previewing = fileHits.indexOf(h))}>
                <span class="thumb sq">
                  {#if kind === 'image' && h.size < thumbLimit}
                    <img src={fileUrl(h.device, h.snapshot, h.path)} alt="" loading="lazy" decoding="async" />
                  {:else}
                    <FileIcon {kind} />
                  {/if}
                </span>
                <span class="name-wrap"><span class="name">{h.name}</span><span class="place">{hitPlace(h)}</span></span>
                <span class="size muted">{new Date(h.modified).toLocaleDateString()}</span>
                <span class="size">{formatBytes(h.size)}</span>
              </button>
            {/if}
          </li>
        {/each}
      </ul>
      {#if results.more}
        <p class="muted">Showing the first {results.hits.length} matches. Add another word to narrow it down.</p>
      {/if}
    {:else if !error}
      <p class="muted" aria-busy="true">Searching…</p>
    {/if}
  {:else if !deviceId}
    <h1>Files</h1>
    {#if devices && devices.length === 0}
      <p class="muted">
        Nothing here yet. Pair a computer on the <a href="#/">Overview</a> page, and the folders it backs
        up appear here.
      </p>
    {:else if devices}
      <ul class="tiles">
        {#each devices as d (d.id)}
          <li>
            <a class="tile sq" href={filesHref({ device: d.id })}>
              <strong>{d.name}</strong>
              <span class="muted">{platformName(d.platform)}{d.hostname ? `, ${d.hostname}` : ''}</span>
              <span class="muted">{d.last_seen_at ? `Last seen ${timeAgo(d.last_seen_at)}` : 'Not connected yet'}</span>
            </a>
          </li>
        {/each}
      </ul>
    {/if}
  {:else if !folderPath}
    <h1>{device?.name ?? 'Device'}</h1>
    {#if folders && folders.length === 0}
      <p class="muted">
        Nothing is backed up from this device yet. On it, choose a folder with
        <code>hamstr-agent add PATH</code>; it appears here after the next backup.
      </p>
    {:else if folders}
      <ul class="tiles">
        {#each folders as f (f.path)}
          <li>
            <a class="tile sq" href={filesHref({ device: deviceId, folder: f.path })}>
              <span class="tile-icon"><FileIcon kind="folder" size={32} /></span>
              <strong>{f.name}</strong>
              <span class="muted path">{f.path}</span>
              <span>{count(f.latest.files, 'file')}, {formatBytes(f.latest.bytes)}</span>
              <span class="muted">
                Backed up {timeAgo(f.latest.time)}{f.snapshots > 1 ? `, ${f.snapshots} versions kept` : ''}
              </span>
            </a>
          </li>
        {/each}
      </ul>
    {/if}
  {:else}
    <div class="bar">
      <h1>{crumbs.at(-1)?.name ?? folder?.name ?? ''}</h1>
      {#if snapshots && snapshots.length > 0}
        <div class="tools">
          <a
            class="btn btn-quiet sq"
            href={zipUrl(deviceId, snap, path, crumbs.at(-1)?.name ?? folder?.name ?? 'backup')}
            download
          >
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true"><path d="M12 4v11M7 10l5 5 5-5M5 20h14" /></svg>
            Download as zip
          </a>
          <label class="version">
            <span>Version</span>
            <select class="input sq" value={snap} onchange={chooseVersion}>
              {#each snapshots as s, i (s.id)}
                <option value={s.id}>{versionLabel(s, i)}</option>
              {/each}
            </select>
          </label>
        </div>
      {/if}
    </div>
    {#if snapshots && snapshots.length === 0}
      <p class="muted">This folder has no backups.</p>
    {:else if entries && entries.length === 0}
      <p class="muted">This folder was empty when it was backed up.</p>
    {:else if entries}
      <ul class="list" aria-label="Contents">
        {#each entries as e (e.name)}
          {@const kind = e.type === 'file' ? fileKind(e.name) : e.type}
          <li>
            {#if e.type === 'folder'}
              <a class="row" href={here({ path: joinPath(path, e.name) })}>
                <span class="thumb sq folder"><FileIcon kind="folder" /></span>
                <span class="name">{e.name}</span>
                <span class="size muted">{e.files != null ? count(e.files, 'file') : ''}</span>
                <span class="size">{formatBytes(e.size)}</span>
              </a>
            {:else if e.type === 'file'}
              <button class="row" onclick={() => (previewing = folderFiles.indexOf(e))}>
                <span class="thumb sq">
                  {#if kind === 'image' && e.size < thumbLimit}
                    <img src={fileUrl(deviceId, snap, joinPath(path, e.name))} alt="" loading="lazy" decoding="async" />
                  {:else}
                    <FileIcon {kind} />
                  {/if}
                </span>
                <span class="name">{e.name}</span>
                <span class="size muted">{new Date(e.modified).toLocaleDateString()}</span>
                <span class="size">{formatBytes(e.size)}</span>
              </button>
            {:else}
              <div class="row link">
                <span class="thumb sq"><FileIcon kind="link" /></span>
                <span class="name">{e.name}</span>
                <span class="size muted">Shortcut</span>
                <span class="size"></span>
              </div>
            {/if}
          </li>
        {/each}
      </ul>
    {:else if !error}
      <p class="muted" aria-busy="true">Loading…</p>
    {/if}
  {/if}
</main>

{#if previewing !== null && previewItems[previewing]}
  <Preview
    files={previewItems}
    index={previewing}
    onIndex={(i) => (previewing = i)}
    onClose={() => (previewing = null)}
  />
{/if}

<style>
  main {
    max-width: 80rem;
    margin: 0 auto;
    padding: var(--space-6) clamp(var(--space-4), 4vw, var(--space-7)) var(--space-8);
    display: grid;
    gap: var(--space-5);
    align-content: start;
  }

  h1 {
    font-size: clamp(var(--step-2), 3.5vw, var(--step-3));
    overflow-wrap: anywhere;
  }

  .muted {
    color: var(--dust);
  }

  .top {
    display: flex;
    flex-wrap: wrap-reverse;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-4);
    min-height: 2.75rem;
  }

  .search {
    position: relative;
    order: 2;
    flex: 0 1 22rem;
    margin-left: auto;
  }

  .search svg {
    position: absolute;
    left: var(--space-3);
    top: 50%;
    translate: 0 -50%;
    color: var(--dust);
    pointer-events: none;
  }

  .search .input {
    min-height: 2.75rem;
    padding-left: 2.6rem;
    font-size: var(--step-0);
  }

  .crumbs {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: var(--space-1) var(--space-2);
    color: var(--dust);
    font-weight: 600;
  }

  .crumbs a {
    color: var(--dust);
    text-decoration: none;
    overflow-wrap: anywhere;
  }

  .crumbs a:hover {
    color: var(--seed);
    text-decoration: underline;
  }

  .crumbs a[aria-current='page'] {
    color: var(--seed);
  }

  .crumbs span {
    color: var(--line);
  }

  /* ---- Device and folder tiles ---- */

  .tiles {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(16rem, 1fr));
    gap: var(--space-4);
  }

  .tile {
    --r: 28px;
    display: grid;
    gap: var(--space-1);
    align-content: start;
    height: 100%;
    padding: var(--space-5);
    background: var(--tunnel);
    color: var(--seed);
    text-decoration: none;
    border: 2px solid transparent;
    transition: border-color 120ms;
  }

  .tile:hover {
    border-color: var(--line);
  }

  .tile strong {
    font-size: var(--step-1);
    font-variation-settings: 'opsz' 32, 'wdth' 88;
    overflow-wrap: anywhere;
  }

  .tile-icon {
    color: var(--fur);
    margin-bottom: var(--space-2);
  }

  .tile .path {
    font-size: 0.85rem;
    overflow-wrap: anywhere;
    margin-bottom: var(--space-2);
  }

  /* ---- Folder contents ---- */

  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    justify-content: space-between;
    gap: var(--space-4);
  }

  .tools {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: var(--space-3);
  }

  .tools .btn {
    --r: 14px;
    min-height: 2.75rem;
    padding: 0 var(--space-4);
  }

  .version {
    display: grid;
    gap: var(--space-1);
    font-weight: 600;
    color: var(--dust);
    font-size: 0.9rem;
  }

  .version select {
    min-height: 2.75rem;
    width: auto;
    font-size: var(--step-0);
    padding-right: var(--space-6);
  }

  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    border-top: 1px solid var(--tunnel-2);
  }

  .list li {
    border-bottom: 1px solid var(--tunnel-2);
  }

  .row {
    width: 100%;
    display: grid;
    grid-template-columns: 2.75rem minmax(0, 1fr) auto 6rem;
    align-items: center;
    gap: var(--space-4);
    padding: var(--space-2) var(--space-3);
    background: none;
    border: 0;
    color: var(--seed);
    font: inherit;
    text-align: left;
    text-decoration: none;
    cursor: pointer;
  }

  .row:hover {
    background: var(--tunnel);
  }

  .row.link {
    cursor: default;
  }

  .row.link:hover {
    background: none;
  }

  .thumb {
    --r: 12px;
    width: 2.75rem;
    height: 2.75rem;
    display: grid;
    place-items: center;
    background: var(--tunnel-2);
    color: var(--dust);
    overflow: hidden;
  }

  .thumb.folder {
    color: var(--fur);
  }

  .thumb img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  .name {
    font-weight: 550;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .name-wrap {
    display: grid;
    min-width: 0;
  }

  .place {
    color: var(--dust);
    font-size: 0.85rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .size {
    font-variant-numeric: tabular-nums;
    text-align: right;
    white-space: nowrap;
    font-size: 0.9rem;
  }

  @media (max-width: 640px) {
    .row {
      grid-template-columns: 2.75rem minmax(0, 1fr) auto;
      gap: var(--space-3);
    }

    .row .size.muted {
      display: none;
    }
  }
</style>
