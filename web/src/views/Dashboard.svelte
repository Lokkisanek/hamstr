<script lang="ts">
  import Logo from '../components/Logo.svelte';
  import { api, ApiError, type ServerInfo, type User } from '../lib/api';
  import { formatBytes } from '../lib/format';

  let { user, onSignedOut }: { user: User; onSignedOut: () => void } = $props();

  let info = $state<ServerInfo | null>(null);
  let error = $state('');

  const used = $derived(info?.storage ? info.storage.total_bytes - info.storage.free_bytes : 0);
  const usedShare = $derived(
    info?.storage && info.storage.total_bytes > 0 ? used / info.storage.total_bytes : 0,
  );

  $effect(() => {
    api
      .server()
      .then((i) => (info = i))
      .catch((err) => {
        if (err instanceof ApiError && err.status === 401) onSignedOut();
        else error = err instanceof ApiError ? err.message : "Couldn't load server details.";
      });
  });

  async function signOut() {
    try {
      await api.logout();
    } finally {
      onSignedOut();
    }
  }
</script>

<div class="shell">
  <header>
    <div class="brand">
      <Logo size={36} />
      <span class="wordmark">Hamstr</span>
    </div>
    <div class="who">
      <span>{user.display_name}</span>
      <button class="btn btn-quiet sq" onclick={signOut}>Sign out</button>
    </div>
  </header>

  <main>
    <h1>Hamstr is running. No devices are backing up yet.</h1>

    {#if error}<p class="error" role="alert">{error}</p>{/if}

    <section class="storage sq" aria-labelledby="storage-title">
      <div class="storage-head">
        <h2 id="storage-title">Backup storage</h2>
        <p class="path">{info?.storage.path ?? '…'}</p>
      </div>
      {#if info?.storage_error}
        <p class="error">Hamstr can't use this folder right now: {info.storage_error}</p>
      {:else if info}
        <div class="figures">
          <div>
            <strong>{formatBytes(info.storage.free_bytes)}</strong>
            <span>free</span>
          </div>
          <div>
            <strong>{formatBytes(info.storage.total_bytes)}</strong>
            <span>total disk</span>
          </div>
        </div>
        <div
          class="meter sq"
          role="meter"
          aria-label="Disk space used"
          aria-valuemin="0"
          aria-valuemax="100"
          aria-valuenow={Math.round(usedShare * 100)}
        >
          <div class="meter-used" style:width="{Math.max(usedShare * 100, 1)}%"></div>
        </div>
        <p class="hint">{Math.round(usedShare * 100)}% of the disk is used, by Hamstr and anything else stored on it.</p>
      {/if}
    </section>

    <div class="lower">
      <section class="devices sq" aria-labelledby="devices-title">
        <h2 id="devices-title">Devices</h2>
        <p>
          Phones and computers will appear here once you pair them. Pairing arrives in the next
          version of Hamstr (v0.2).
        </p>
        <button class="btn btn-quiet sq" disabled>Pair a device</button>
      </section>

      <section class="server sq" aria-labelledby="server-title">
        <h2 id="server-title">This server</h2>
        <dl>
          <dt>Version</dt>
          <dd>{info?.version ?? '…'}</dd>
          <dt>Server ID</dt>
          <dd class="id">{info?.instance_id ?? '…'}</dd>
          <dt>Signed in as</dt>
          <dd>{user.username} ({user.role})</dd>
        </dl>
      </section>
    </div>
  </main>
</div>

<style>
  .shell {
    min-height: 100vh;
  }

  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-4);
    padding: var(--space-4) clamp(var(--space-4), 4vw, var(--space-7));
    border-bottom: 1px solid var(--tunnel-2);
  }

  .brand,
  .who {
    display: flex;
    align-items: center;
    gap: var(--space-3);
  }

  .wordmark {
    font-size: var(--step-1);
    font-weight: 750;
    font-variation-settings: 'opsz' 96, 'wdth' 78;
  }

  .who span {
    color: var(--dust);
  }

  .who .btn {
    min-height: 2.5rem;
    padding: 0 var(--space-4);
  }

  main {
    max-width: 72rem;
    margin: 0 auto;
    padding: var(--space-7) clamp(var(--space-4), 4vw, var(--space-7));
    display: grid;
    gap: var(--space-6);
  }

  h1 {
    font-size: clamp(var(--step-3), 4vw, var(--step-4));
    max-width: 22ch;
  }

  h2 {
    font-size: var(--step-1);
    font-variation-settings: 'opsz' 32, 'wdth' 88;
  }

  section {
    --r: 32px;
    background: var(--tunnel);
    padding: var(--space-6);
    display: grid;
    gap: var(--space-4);
    align-content: start;
  }

  .storage-head {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: var(--space-3);
  }

  .path {
    color: var(--dust);
    font-weight: 600;
  }

  .figures {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-7);
  }

  .figures div {
    display: grid;
  }

  .figures strong {
    font-size: var(--step-4);
    line-height: 1;
    font-variation-settings: 'opsz' 96, 'wdth' 76;
    font-variant-numeric: tabular-nums;
  }

  .figures span {
    color: var(--dust);
  }

  .meter {
    --r: 12px;
    height: 20px;
    background: var(--tunnel-2);
    overflow: hidden;
  }

  .meter-used {
    height: 100%;
    background: var(--fur);
  }

  .hint {
    color: var(--dust);
    font-size: 0.9rem;
  }

  .lower {
    display: grid;
    grid-template-columns: 3fr 2fr;
    gap: var(--space-6);
  }

  .devices p {
    color: var(--dust);
  }

  .devices .btn {
    justify-self: start;
  }

  dl {
    margin: 0;
    display: grid;
    grid-template-columns: auto 1fr;
    gap: var(--space-2) var(--space-5);
  }

  dt {
    color: var(--dust);
  }

  dd {
    margin: 0;
    font-weight: 550;
    min-width: 0;
  }

  .id {
    overflow-wrap: anywhere;
    font-variant-numeric: tabular-nums;
  }

  @media (max-width: 760px) {
    .lower {
      grid-template-columns: 1fr;
    }

    section {
      padding: var(--space-5);
    }

    .who span {
      display: none;
    }
  }
</style>
