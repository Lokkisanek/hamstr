<script lang="ts">
  import { api, ApiError, type User } from './lib/api';
  import Dashboard from './views/Dashboard.svelte';
  import Login from './views/Login.svelte';
  import Setup from './views/Setup.svelte';

  type View = { name: 'loading' } | { name: 'error'; message: string } | { name: 'setup' } | { name: 'login' } | { name: 'dashboard'; user: User };

  let view = $state<View>({ name: 'loading' });

  async function start() {
    view = { name: 'loading' };
    try {
      const { complete } = await api.setupStatus();
      if (!complete) {
        view = { name: 'setup' };
        return;
      }
      try {
        const { user } = await api.me();
        view = { name: 'dashboard', user };
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) view = { name: 'login' };
        else throw err;
      }
    } catch (err) {
      view = { name: 'error', message: err instanceof ApiError ? err.message : String(err) };
    }
  }

  start();
</script>

{#if view.name === 'setup'}
  <Setup onDone={(user) => (view = { name: 'dashboard', user })} />
{:else if view.name === 'login'}
  <Login onSignedIn={(user) => (view = { name: 'dashboard', user })} />
{:else if view.name === 'dashboard'}
  <Dashboard user={view.user} onSignedOut={() => (view = { name: 'login' })} />
{:else if view.name === 'error'}
  <div class="center">
    <p class="error" role="alert">{view.message}</p>
    <button class="btn btn-quiet sq" onclick={start}>Try again</button>
  </div>
{:else}
  <div class="center" aria-busy="true"><span class="visually-hidden">Loading</span></div>
{/if}

<style>
  .center {
    min-height: 100vh;
    display: grid;
    place-content: center;
    justify-items: center;
    gap: var(--space-4);
    padding: var(--space-5);
  }
</style>
