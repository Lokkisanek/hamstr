<script lang="ts">
  import { fileUrl, type Entry } from '../lib/api';
  import { fileKind, joinPath } from '../lib/files';
  import { formatBytes } from '../lib/format';
  import FileIcon from './FileIcon.svelte';

  let {
    device,
    snapshot,
    dir,
    files,
    index,
    onIndex,
    onClose,
  }: {
    device: string;
    snapshot: string;
    dir: string;
    files: Entry[];
    index: number;
    onIndex: (i: number) => void;
    onClose: () => void;
  } = $props();

  // Text previews read only the start of big files.
  const textLimit = 256_000;

  let dialog: HTMLDialogElement;
  const file = $derived(files[index]);
  const kind = $derived(fileKind(file.name));
  const path = $derived(joinPath(dir, file.name));
  const src = $derived(fileUrl(device, snapshot, path));

  let text = $state<string | null>(null);
  let textError = $state('');

  $effect(() => {
    dialog.showModal();
  });

  $effect(() => {
    text = null;
    textError = '';
    if (kind !== 'text') return;
    const ctl = new AbortController();
    fetch(src, { headers: { Range: `bytes=0-${textLimit - 1}` }, signal: ctl.signal })
      .then((r) => (r.ok ? r.text() : Promise.reject(new Error(`HTTP ${r.status}`))))
      .then((t) => (text = t))
      .catch((err) => {
        if (err.name !== 'AbortError') textError = "Couldn't load this file.";
      });
    return () => ctl.abort();
  });

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'ArrowRight' && index < files.length - 1) onIndex(index + 1);
    else if (e.key === 'ArrowLeft' && index > 0) onIndex(index - 1);
  }
</script>

<dialog bind:this={dialog} class="sq" aria-labelledby="preview-title" onclose={onClose} {onkeydown}>
  <header>
    <div class="title">
      <h2 id="preview-title">{file.name}</h2>
      <p>{formatBytes(file.size)}, changed {new Date(file.modified).toLocaleString()}</p>
    </div>
    <div class="actions">
      <span class="count">{index + 1} of {files.length}</span>
      <button class="btn btn-quiet sq" disabled={index === 0} onclick={() => onIndex(index - 1)} aria-label="Previous file">
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true"><path d="M15 5l-7 7 7 7" /></svg>
      </button>
      <button class="btn btn-quiet sq" disabled={index === files.length - 1} onclick={() => onIndex(index + 1)} aria-label="Next file">
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true"><path d="M9 5l7 7-7 7" /></svg>
      </button>
      <a class="btn btn-primary sq" href={fileUrl(device, snapshot, path, true)} download>Download</a>
      <button class="btn btn-quiet sq" onclick={() => dialog.close()} aria-label="Close preview">
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg>
      </button>
    </div>
  </header>

  <div class="stage">
    {#key src}
      {#if kind === 'image'}
        <img {src} alt={file.name} />
      {:else if kind === 'video'}
        <!-- svelte-ignore a11y_media_has_caption -->
        <video {src} controls preload="metadata"></video>
      {:else if kind === 'audio'}
        <audio {src} controls preload="metadata"></audio>
      {:else if kind === 'pdf'}
        <iframe {src} title={file.name}></iframe>
      {:else if kind === 'text'}
        {#if textError}
          <p class="error">{textError}</p>
        {:else if text === null}
          <p class="muted">Loading…</p>
        {:else}
          <pre>{text}</pre>
          {#if file.size > textLimit}
            <p class="muted">Showing the first {formatBytes(textLimit)}. Download the file to see all of it.</p>
          {/if}
        {/if}
      {:else}
        <div class="none">
          <FileIcon kind="other" size={56} />
          <p>There's no preview for this kind of file. Download it to open it.</p>
        </div>
      {/if}
    {/key}
  </div>
</dialog>

<style>
  dialog {
    --r: 28px;
    width: min(96vw, 72rem);
    height: min(92vh, 56rem);
    max-width: none;
    max-height: none;
    padding: 0;
    border: 1px solid var(--line);
    background: var(--burrow);
    color: var(--seed);
    display: grid;
    grid-template-rows: auto 1fr;
    overflow: hidden;
  }

  dialog:not([open]) {
    display: none;
  }

  dialog::backdrop {
    background: rgb(8 10 22 / 0.82);
  }

  header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    padding: var(--space-4) var(--space-5);
    border-bottom: 1px solid var(--tunnel-2);
  }

  .title {
    min-width: 0;
    flex: 1 1 16rem;
  }

  h2 {
    font-size: var(--step-1);
    font-variation-settings: 'opsz' 32, 'wdth' 88;
    overflow-wrap: anywhere;
  }

  .title p,
  .count,
  .muted {
    color: var(--dust);
    font-size: 0.9rem;
  }

  .count {
    font-variant-numeric: tabular-nums;
    margin-right: var(--space-2);
  }

  .actions {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }

  .actions .btn {
    --r: 14px;
    min-height: 2.5rem;
    padding: 0 var(--space-3);
  }

  .actions .btn-primary {
    padding: 0 var(--space-4);
  }

  .stage {
    min-height: 0;
    display: grid;
    place-items: center;
    padding: var(--space-4);
    overflow: auto;
    background: #0e1324;
  }

  img,
  video {
    max-width: 100%;
    max-height: 100%;
    object-fit: contain;
  }

  audio {
    width: min(100%, 32rem);
  }

  iframe {
    width: 100%;
    height: 100%;
    border: 0;
    background: white;
  }

  pre {
    align-self: start;
    justify-self: stretch;
    margin: 0;
    font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
    font-size: 0.875rem;
    line-height: 1.55;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .none {
    display: grid;
    justify-items: center;
    gap: var(--space-4);
    color: var(--dust);
    text-align: center;
  }

  @media (max-width: 760px) {
    dialog {
      width: 100vw;
      height: 100dvh;
      --r: 0;
    }

    .count {
      display: none;
    }
  }
</style>
