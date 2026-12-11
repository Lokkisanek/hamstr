<script lang="ts">
  import Logo from '../components/Logo.svelte';
  import { api, ApiError, type User } from '../lib/api';

  let { onSignedIn }: { onSignedIn: (user: User) => void } = $props();

  let username = $state('');
  let password = $state('');
  let busy = $state(false);
  let error = $state('');

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      const { user } = await api.login(username.trim(), password);
      onSignedIn(user);
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Something unexpected went wrong. Try again.';
      password = '';
    } finally {
      busy = false;
    }
  }
</script>

<div class="login">
  <form onsubmit={submit}>
    <div class="brand">
      <Logo size={64} />
      <h1>Sign in to Hamstr</h1>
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
      />
    </div>
    <div class="field">
      <label for="password">Password</label>
      <input id="password" class="input sq" type="password" autocomplete="current-password" required bind:value={password} />
    </div>

    {#if error}<p class="error" role="alert">{error}</p>{/if}

    <button class="btn btn-primary sq" disabled={busy}>{busy ? 'Signing in…' : 'Sign in'}</button>
  </form>
</div>

<style>
  .login {
    min-height: 100vh;
    display: grid;
    place-items: center;
    padding: var(--space-5);
    background:
      radial-gradient(60rem 30rem at 50% 120%, rgba(242, 181, 68, 0.1), transparent 70%),
      var(--burrow);
  }

  form {
    --r: 36px;
    width: 100%;
    max-width: 26rem;
    display: grid;
    gap: var(--space-5);
  }

  .brand {
    display: grid;
    justify-items: start;
    gap: var(--space-4);
    margin-bottom: var(--space-3);
  }

  h1 {
    font-size: var(--step-3);
  }

  .btn {
    width: 100%;
    margin-top: var(--space-2);
  }
</style>
