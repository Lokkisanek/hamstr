<script lang="ts">
  import { api, ApiError, type PairingCode } from '../lib/api';

  let { onClose }: { onClose: () => void } = $props();

  let dialog = $state<HTMLDialogElement>();
  let pairing = $state<PairingCode | null>(null);
  let error = $state('');
  let now = $state(Date.now());
  let copied = $state(false);

  const secondsLeft = $derived(
    pairing ? Math.max(0, Math.round((new Date(pairing.expires_at).getTime() - now) / 1000)) : 0,
  );
  const expired = $derived(pairing !== null && secondsLeft === 0);
  const countdown = $derived(
    `${Math.floor(secondsLeft / 60)}:${String(secondsLeft % 60).padStart(2, '0')}`,
  );
  const command = $derived(
    pairing ? `hamstr-agent pair --server ${location.origin} --code ${pairing.code}` : '',
  );

  async function newCode() {
    error = '';
    try {
      pairing = await api.createPairingCode();
      now = Date.now();
    } catch (err) {
      error = err instanceof ApiError ? err.message : "Couldn't create a pairing code.";
    }
  }

  async function copyCommand() {
    try {
      await navigator.clipboard.writeText(command);
      copied = true;
      setTimeout(() => (copied = false), 2000);
    } catch {
      error = "Couldn't copy. Select the command and copy it by hand.";
    }
  }

  $effect(() => {
    dialog?.showModal();
    newCode();
    const timer = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(timer);
  });
</script>

<dialog bind:this={dialog} class="sq" aria-labelledby="pair-title" onclose={onClose}>
  <h2 id="pair-title">Pair a computer</h2>

  {#if pairing && !expired}
    <ol class="steps">
      <li>Install Hamstr Agent on the computer you want to back up.</li>
      <li>
        Run this command on that computer:
        <div class="command sq">
          <code>{command}</code>
          <button type="button" class="btn btn-quiet sq" onclick={copyCommand}>{copied ? 'Copied' : 'Copy'}</button>
        </div>
      </li>
    </ol>

    <div class="code-block">
      <span class="label">Pairing code</span>
      <span class="code">{pairing.code}</span>
      <span class="expires" aria-live="off">Works once. Expires in {countdown}.</span>
    </div>
  {:else if expired}
    <p>This code has expired.</p>
    <button type="button" class="btn btn-primary sq" onclick={newCode}>Create a new code</button>
  {:else if !error}
    <p class="muted">Creating a pairing code…</p>
  {/if}

  {#if error}<p class="error" role="alert">{error}</p>{/if}

  <div class="actions">
    <button type="button" class="btn btn-quiet sq" onclick={() => dialog?.close()}>Done</button>
  </div>
</dialog>

<style>
  dialog {
    --r: 36px;
    width: min(40rem, calc(100vw - 2rem));
    padding: var(--space-6);
    border: none;
    background: var(--tunnel);
    color: var(--seed);
    display: grid;
    gap: var(--space-5);
  }

  dialog:not([open]) {
    display: none;
  }

  dialog::backdrop {
    background: rgba(10, 13, 26, 0.75);
    backdrop-filter: blur(3px);
  }

  h2 {
    font-size: var(--step-3);
  }

  .steps {
    margin: 0;
    padding-left: 1.25rem;
    display: grid;
    gap: var(--space-3);
  }

  .steps li::marker {
    color: var(--fur);
    font-weight: 700;
  }

  .command {
    --r: 16px;
    margin-top: var(--space-2);
    display: flex;
    align-items: center;
    gap: var(--space-3);
    padding: var(--space-2) var(--space-2) var(--space-2) var(--space-4);
    background: var(--burrow);
  }

  .command code {
    flex: 1;
    background: none;
    padding: 0;
    white-space: normal;
    overflow-wrap: anywhere;
    font-weight: 550;
  }

  .command .btn {
    min-height: 2.5rem;
    padding: 0 var(--space-4);
    flex: none;
  }

  .code-block {
    display: grid;
    gap: var(--space-1);
  }

  .label,
  .expires,
  .muted {
    color: var(--dust);
  }

  .code {
    font-size: var(--step-4);
    font-weight: 700;
    letter-spacing: 0.08em;
    font-variant-numeric: tabular-nums;
    color: var(--fur);
    line-height: 1.1;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
  }
</style>
