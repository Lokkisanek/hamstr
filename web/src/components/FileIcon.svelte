<script lang="ts">
  import type { FileKind } from '../lib/files';

  let { kind, size = 24 }: { kind: FileKind | 'folder' | 'link'; size?: number } = $props();
</script>

<svg
  width={size}
  height={size}
  viewBox="0 0 24 24"
  fill="none"
  stroke="currentColor"
  stroke-width="1.8"
  stroke-linejoin="round"
  stroke-linecap="round"
  aria-hidden="true"
>
  {#if kind === 'folder'}
    <path d="M3 6.5h6l2 2h10v10.5H3z" fill="currentColor" fill-opacity="0.18" />
    <path d="M3 6.5h6l2 2h10v10.5H3z" />
  {:else if kind === 'image'}
    <path d="M4 4h16v16H4z" />
    <path d="M4 16l5-5 4 4 3-3 4 4" />
    <path d="M15.5 8.5h.01" stroke-width="3" />
  {:else if kind === 'video'}
    <path d="M3 5h18v14H3z" />
    <path d="M10 9l5 3-5 3z" fill="currentColor" />
  {:else if kind === 'audio'}
    <path d="M9 18V6l11-2v12" />
    <path d="M6 15h3v4H6zM17 13h3v4h-3z" fill="currentColor" />
  {:else if kind === 'link'}
    <path d="M10 14l4-4M8.5 10.5l-2 2a3 3 0 004 4l2-2M15.5 13.5l2-2a3 3 0 00-4-4l-2 2" />
  {:else}
    <path d="M5 3h9l5 5v13H5z" />
    <path d="M14 3v5h5" />
    {#if kind === 'text'}
      <path d="M8 12h8M8 15h8M8 18h5" />
    {:else if kind === 'pdf'}
      <path d="M8 13h8M8 17h4" stroke-width="2.6" />
    {/if}
  {/if}
</svg>
