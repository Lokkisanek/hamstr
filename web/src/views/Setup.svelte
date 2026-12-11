<script lang="ts">
  import { tick } from 'svelte';
  import Burrow from '../components/Burrow.svelte';
  import Logo from '../components/Logo.svelte';
  import { api, ApiError, type SetupResult, type StorageInfo, type User } from '../lib/api';
  import { formatBytes } from '../lib/format';

  let { onDone }: { onDone: (user: User) => void } = $props();

  const steps = [
    { title: 'Setup code', detail: 'Prove this server is yours' },
    { title: 'Your account', detail: 'Name and password' },
    { title: 'Storage', detail: 'Where backups live' },
    { title: 'Recovery kit', detail: 'Keep your key safe' },
  ];

  let step = $state(0);
  let busy = $state(false);
  let error = $state('');
  let heading = $state<HTMLHeadingElement>();

  // Step 1
  let code = $state('');
  // Step 2
  let displayName = $state('');
  let username = $state('');
  let password = $state('');
  let showPassword = $state(false);
  // Step 3
  let storagePath = $state('/backups');
  let storage = $state<StorageInfo | null>(null);
  // Step 4
  let result = $state<SetupResult | null>(null);
  let saved = $state(false);
  let copied = $state(false);

  const usernameOk = $derived(/^[a-zA-Z0-9][a-zA-Z0-9._-]{1,31}$/.test(username.trim()));
  const passwordOk = $derived([...password].length >= 10);
  const storageChecked = $derived(storage !== null && storage.path === storagePath.trim());
  const usedShare = $derived(
    storage && storage.total_bytes > 0 ? 1 - storage.free_bytes / storage.total_bytes : 0,
  );

  async function go(to: number) {
    error = '';
    step = to;
    await tick();
    heading?.focus();
  }

  function fail(e: unknown) {
    error = e instanceof ApiError ? e.message : 'Something unexpected went wrong. Try again.';
  }

  function formatCode(value: string) {
    const raw = value.toUpperCase().replace(/[^A-Z0-9]/g, '').slice(0, 8);
    return raw.length > 4 ? `${raw.slice(0, 4)}-${raw.slice(4)}` : raw;
  }

  async function submitCode(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    try {
      await api.verifyCode(code);
      await go(1);
    } catch (err) {
      fail(err);
    } finally {
      busy = false;
    }
  }

  async function submitAccount(e: SubmitEvent) {
    e.preventDefault();
    if (!usernameOk) {
      error = 'Usernames are 2–32 characters: letters, numbers, dots, dashes and underscores.';
      return;
    }
    if (!passwordOk) {
      error = 'Use a password with at least 10 characters.';
      return;
    }
    await go(2);
  }

  async function checkStorage() {
    busy = true;
    error = '';
    storage = null;
    try {
      storage = await api.checkStorage(code, storagePath.trim());
    } catch (err) {
      fail(err);
    } finally {
      busy = false;
    }
  }

  async function submitStorage(e: SubmitEvent) {
    e.preventDefault();
    if (!storageChecked) {
      await checkStorage();
      return;
    }
    busy = true;
    error = '';
    try {
      result = await api.completeSetup({
        code,
        admin: { username: username.trim(), display_name: displayName.trim(), password },
        storage_path: storagePath.trim(),
      });
      password = '';
      await go(3);
    } catch (err) {
      fail(err);
    } finally {
      busy = false;
    }
  }

  function recoveryKitText(r: SetupResult) {
    return [
      'Hamstr recovery kit',
      '===================',
      '',
      'Your backups are encrypted with the key below. If this server is ever lost,',
      'you need this key to read them. Hamstr cannot recover it for you.',
      '',
      'Keep this file somewhere safe and away from the server: print it, or store',
      'it in a password manager.',
      '',
      `Recovery key:      ${r.recovery_key}`,
      `Server ID:         ${r.instance_id}`,
      `Storage folder:    ${r.storage.path}`,
      `Admin username:    ${r.user.username}`,
      `Created:           ${new Date().toISOString()}`,
      '',
    ].join('\n');
  }

  function downloadKit() {
    if (!result) return;
    const blob = new Blob([recoveryKitText(result)], { type: 'text/plain' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = 'hamstr-recovery-kit.txt';
    a.click();
    URL.revokeObjectURL(url);
  }

  async function copyKey() {
    if (!result) return;
    try {
      await navigator.clipboard.writeText(result.recovery_key);
      copied = true;
      setTimeout(() => (copied = false), 2000);
    } catch {
      error = "Couldn't copy. Select the key and copy it by hand.";
    }
  }
</script>

<div class="setup">
  <aside class="map">
    <div class="brand">
      <Logo size={48} />
      <span class="wordmark">Hamstr</span>
    </div>
    <p class="intro">Let's set up your server. It takes about two minutes.</p>
    <div class="burrow-wrap">
      <Burrow {steps} current={step} />
    </div>
    <p class="mobile-progress">Step {step + 1} of {steps.length}: {steps[step].title}</p>
  </aside>

  <main class="panel">
    {#if step === 0}
      <form onsubmit={submitCode}>
        <h1 bind:this={heading} tabindex="-1">Enter the setup code</h1>
        <p class="lead">
          Hamstr printed a one-time code in its log when it started. Entering it proves you're the
          person who installed this server.
        </p>
        <p class="how">
          With Docker, show the log with <code>docker logs hamstr</code>. The code changes every time
          the server restarts.
        </p>
        <div class="field">
          <label for="code">Setup code</label>
          <input
            id="code"
            class="input sq code-input"
            autocomplete="one-time-code"
            spellcheck="false"
            placeholder="ABCD-2345"
            required
            aria-invalid={error ? 'true' : undefined}
            aria-describedby={error ? 'form-error' : undefined}
            value={code}
            oninput={(e) => (code = formatCode(e.currentTarget.value))}
          />
        </div>
        {#if error}<p class="error" id="form-error" role="alert">{error}</p>{/if}
        <div class="actions">
          <button class="btn btn-primary sq" disabled={busy || code.length < 9}>
            {busy ? 'Checking…' : 'Continue'}
          </button>
        </div>
      </form>
    {:else if step === 1}
      <form onsubmit={submitAccount}>
        <h1 bind:this={heading} tabindex="-1">Create your account</h1>
        <p class="lead">You'll be the admin. You can invite family members later.</p>
        <div class="field">
          <label for="name">Your name</label>
          <input id="name" class="input sq" autocomplete="name" bind:value={displayName} placeholder="Ada Lovelace" />
          <span class="hint">Shown in the app. Optional.</span>
        </div>
        <div class="field">
          <label for="username">Username</label>
          <input
            id="username"
            class="input sq"
            autocomplete="username"
            autocapitalize="none"
            spellcheck="false"
            required
            bind:value={username}
            placeholder="ada"
            aria-invalid={username && !usernameOk ? 'true' : undefined}
          />
          <span class="hint">Letters, numbers, dots, dashes and underscores.</span>
        </div>
        <div class="field">
          <label for="password">Password</label>
          <div class="password-row">
            <input
              id="password"
              class="input sq"
              type={showPassword ? 'text' : 'password'}
              autocomplete="new-password"
              required
              bind:value={password}
              aria-describedby="password-hint"
            />
            <button type="button" class="btn btn-quiet sq" onclick={() => (showPassword = !showPassword)}>
              {showPassword ? 'Hide' : 'Show'}
            </button>
          </div>
          <span class="hint" id="password-hint" class:met={passwordOk}>
            {passwordOk ? 'Long enough.' : `At least 10 characters (${[...password].length} so far). A few random words work well.`}
          </span>
        </div>
        {#if error}<p class="error" role="alert">{error}</p>{/if}
        <div class="actions">
          <button type="button" class="btn btn-quiet sq" onclick={() => go(0)}>Back</button>
          <button class="btn btn-primary sq">Continue</button>
        </div>
      </form>
    {:else if step === 2}
      <form onsubmit={submitStorage}>
        <h1 bind:this={heading} tabindex="-1">Choose where backups live</h1>
        <p class="lead">
          Pick a folder on the server with plenty of space. With Docker, use the folder you mounted
          into the container; the quick-start setup mounts one at <code>/backups</code>.
        </p>
        <div class="field">
          <label for="path">Backup folder</label>
          <input
            id="path"
            class="input sq"
            spellcheck="false"
            autocapitalize="none"
            required
            bind:value={storagePath}
            aria-invalid={error ? 'true' : undefined}
          />
          <span class="hint">Hamstr checks the folder first and creates it if it doesn't exist yet.</span>
        </div>

        {#if storageChecked && storage}
          <div class="space sq" role="status">
            <div class="space-numbers">
              <strong>{formatBytes(storage.free_bytes)} free</strong>
              <span>of {formatBytes(storage.total_bytes)}</span>
            </div>
            <div class="meter sq" aria-hidden="true">
              <div class="meter-used" style:width="{Math.round(usedShare * 100)}%"></div>
            </div>
            <p class="hint">Hamstr can write to this folder.</p>
          </div>
        {/if}

        {#if error}<p class="error" role="alert">{error}</p>{/if}
        <div class="actions">
          <button type="button" class="btn btn-quiet sq" onclick={() => go(1)}>Back</button>
          <button class="btn btn-primary sq" disabled={busy}>
            {#if busy}Working…{:else if storageChecked}Create my Hamstr{:else}Check folder{/if}
          </button>
        </div>
      </form>
    {:else if result}
      <div class="kit">
        <h1 bind:this={heading} tabindex="-1">Save your recovery kit</h1>
        <p class="lead">
          Your backups are encrypted with this key. If the server is ever lost, you need it to read
          them, and Hamstr can't recover it for you.
        </p>

        <div class="key sq" aria-label="Recovery key">
          {#each result.recovery_key.split('-') as group}
            <span>{group}</span>
          {/each}
        </div>

        <div class="kit-actions">
          <button type="button" class="btn btn-primary sq" onclick={downloadKit}>Download recovery kit</button>
          <button type="button" class="btn btn-quiet sq" onclick={copyKey}>{copied ? 'Copied' : 'Copy key'}</button>
        </div>

        <label class="confirm">
          <input type="checkbox" bind:checked={saved} />
          <span>I saved the recovery kit somewhere safe, away from this server.</span>
        </label>

        {#if error}<p class="error" role="alert">{error}</p>{/if}
        <div class="actions">
          <button type="button" class="btn btn-primary sq" disabled={!saved} onclick={() => result && onDone(result.user)}>
            Open Hamstr
          </button>
        </div>
      </div>
    {/if}
  </main>
</div>

<style>
  .setup {
    min-height: 100vh;
    display: grid;
    grid-template-columns: minmax(340px, 420px) 1fr;
  }

  .map {
    background: var(--tunnel);
    padding: var(--space-7) var(--space-6);
    display: flex;
    flex-direction: column;
    gap: var(--space-5);
  }

  .brand {
    display: flex;
    align-items: center;
    gap: var(--space-3);
  }

  .wordmark {
    font-size: var(--step-2);
    font-weight: 750;
    font-variation-settings: 'opsz' 96, 'wdth' 78;
    letter-spacing: -0.02em;
  }

  .intro {
    color: var(--dust);
    margin-bottom: var(--space-4);
  }

  .mobile-progress {
    display: none;
  }

  .panel {
    padding: var(--space-8) clamp(var(--space-5), 6vw, var(--space-8));
    display: flex;
    align-items: flex-start;
  }

  form,
  .kit {
    width: 100%;
    max-width: 34rem;
    display: grid;
    gap: var(--space-5);
  }

  h1 {
    font-size: var(--step-4);
    outline: none;
  }

  .lead {
    font-size: var(--step-1);
    line-height: 1.45;
    color: var(--seed);
  }

  .how {
    color: var(--dust);
  }

  .code-input {
    font-size: var(--step-2);
    font-weight: 650;
    letter-spacing: 0.12em;
    font-variant-numeric: tabular-nums;
    min-height: 4rem;
    max-width: 16rem;
  }

  .password-row {
    display: flex;
    gap: var(--space-2);
  }

  .password-row .btn {
    flex: none;
  }

  .hint.met {
    color: var(--ok);
  }

  .actions {
    display: flex;
    gap: var(--space-3);
    justify-content: flex-end;
    padding-top: var(--space-3);
  }

  .space {
    --r: 24px;
    background: var(--tunnel);
    padding: var(--space-5);
    display: grid;
    gap: var(--space-3);
  }

  .space-numbers {
    display: flex;
    align-items: baseline;
    gap: var(--space-2);
    font-variant-numeric: tabular-nums;
  }

  .space-numbers strong {
    font-size: var(--step-2);
    font-variation-settings: 'opsz' 96, 'wdth' 82;
  }

  .space-numbers span {
    color: var(--dust);
  }

  .meter {
    --r: 10px;
    height: 14px;
    background: var(--tunnel-2);
    overflow: hidden;
  }

  .meter-used {
    height: 100%;
    background: var(--dust);
  }

  .key {
    --r: 28px;
    display: grid;
    grid-template-columns: repeat(4, auto);
    justify-content: start;
    gap: var(--space-3) var(--space-5);
    padding: var(--space-5) var(--space-6);
    background: var(--tunnel);
    border: 2px solid var(--fur);
    font-size: var(--step-2);
    font-weight: 650;
    letter-spacing: 0.1em;
    font-variant-numeric: tabular-nums;
    user-select: all;
  }

  .kit-actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-3);
  }

  .confirm {
    display: flex;
    gap: var(--space-3);
    align-items: flex-start;
    cursor: pointer;
  }

  .confirm input {
    width: 1.35rem;
    height: 1.35rem;
    margin: 0.1rem 0 0;
    accent-color: var(--fur);
    flex: none;
  }

  @media (max-width: 860px) {
    .setup {
      grid-template-columns: 1fr;
      grid-template-rows: auto 1fr;
    }

    .map {
      padding: var(--space-5);
      gap: var(--space-3);
    }

    .intro,
    .burrow-wrap {
      display: none;
    }

    .mobile-progress {
      display: block;
      color: var(--dust);
      font-weight: 600;
    }

    .panel {
      padding: var(--space-6) var(--space-5);
    }

    h1 {
      font-size: var(--step-3);
    }

    .key {
      grid-template-columns: repeat(2, auto);
      font-size: var(--step-1);
      padding: var(--space-4) var(--space-5);
    }
  }
</style>
