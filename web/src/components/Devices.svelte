<script lang="ts">
  import { api, ApiError, type Device } from '../lib/api';
  import { formatDate, platformName, timeAgo } from '../lib/format';
  import PairDialog from './PairDialog.svelte';

  let { isAdmin }: { isAdmin: boolean } = $props();

  let devices = $state<Device[] | null>(null);
  let error = $state('');
  let pairing = $state(false);
  let confirming = $state<string | null>(null);

  async function load() {
    try {
      devices = (await api.devices()).devices;
    } catch (err) {
      error = err instanceof ApiError ? err.message : "Couldn't load devices.";
    }
  }

  async function remove(id: string) {
    error = '';
    try {
      await api.removeDevice(id);
      confirming = null;
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : "Couldn't remove the device.";
    }
  }

  function closePairing() {
    pairing = false;
    load();
  }

  load();
</script>

<section class="devices sq" aria-labelledby="devices-title">
  <div class="head">
    <h2 id="devices-title">Devices</h2>
    {#if isAdmin}
      <button class="btn btn-primary sq" onclick={() => (pairing = true)}>Pair a computer</button>
    {/if}
  </div>

  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#if devices && devices.length === 0}
    <p class="muted">
      Computers you pair appear here. Each one backs up to its own encrypted space on this
      server.
    </p>
  {:else if devices}
    <ul>
      {#each devices as d (d.id)}
        <li>
          <div class="who">
            <span class="name">{d.name}</span>
            <span class="muted">{platformName(d.platform)}{d.hostname ? `, ${d.hostname}` : ''}</span>
          </div>
          <div class="when">
            {#if d.last_seen_at}
              <span>Last seen {timeAgo(d.last_seen_at)}</span>
            {:else}
              <span class="muted">Not connected yet</span>
            {/if}
            <span class="muted">Paired {formatDate(d.created_at)}</span>
          </div>
          {#if isAdmin}
            <div class="row-actions">
              {#if confirming === d.id}
                <button class="btn btn-danger sq" onclick={() => remove(d.id)}>Remove {d.name}</button>
                <button class="btn btn-quiet sq" onclick={() => (confirming = null)}>Keep</button>
              {:else}
                <button class="btn btn-quiet sq" onclick={() => (confirming = d.id)}>Remove</button>
              {/if}
            </div>
          {/if}
        </li>
      {/each}
    </ul>
    {#if confirming}
      <p class="muted small">
        Removing stops the device from backing up. Its existing backups stay on the server.
      </p>
    {/if}
  {/if}
</section>

{#if pairing}
  <PairDialog onClose={closePairing} />
{/if}

<style>
  section {
    --r: 32px;
    background: var(--tunnel);
    padding: var(--space-6);
    display: grid;
    gap: var(--space-4);
    align-content: start;
  }

  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
  }

  h2 {
    font-size: var(--step-1);
    font-variation-settings: 'opsz' 32, 'wdth' 88;
  }

  .head .btn {
    min-height: 2.5rem;
    padding: 0 var(--space-4);
  }

  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
  }

  li {
    display: grid;
    grid-template-columns: 1fr auto auto;
    align-items: center;
    gap: var(--space-4);
    padding: var(--space-4) 0;
    border-top: 1px solid var(--tunnel-2);
  }

  li:first-child {
    border-top: none;
    padding-top: 0;
  }

  .who,
  .when {
    display: grid;
    min-width: 0;
  }

  .when {
    text-align: right;
    font-size: 0.9rem;
  }

  .name {
    font-weight: 650;
    font-size: 1.0625rem;
    overflow-wrap: anywhere;
  }

  .muted {
    color: var(--dust);
  }

  .small {
    font-size: 0.9rem;
  }

  .row-actions {
    display: flex;
    gap: var(--space-2);
  }

  .row-actions .btn {
    min-height: 2.25rem;
    padding: 0 var(--space-3);
    font-size: 0.9rem;
  }

  .btn-danger {
    background: var(--danger);
    color: var(--burrow);
  }

  @media (max-width: 760px) {
    section {
      padding: var(--space-5);
    }

    li {
      grid-template-columns: 1fr;
      gap: var(--space-2);
    }

    .when {
      text-align: left;
    }
  }
</style>
