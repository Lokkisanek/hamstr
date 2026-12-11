<script lang="ts">
  import Logo from '../components/Logo.svelte';
  import { api, type User } from '../lib/api';
  import { route } from '../lib/route.svelte';
  import Files from './Files.svelte';
  import Overview from './Overview.svelte';

  let { user, onSignedOut }: { user: User; onSignedOut: () => void } = $props();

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
    <a class="brand" href="#/">
      <Logo size={36} />
      <span class="wordmark">Hamstr</span>
    </a>
    <nav aria-label="Sections">
      <a class="sq" href="#/" aria-current={route.current.page === 'overview' ? 'page' : undefined}>Overview</a>
      <a class="sq" href="#/files" aria-current={route.current.page === 'files' ? 'page' : undefined}>Files</a>
    </nav>
    <div class="who">
      <span>{user.display_name}</span>
      <button class="btn btn-quiet sq" onclick={signOut}>Sign out</button>
    </div>
  </header>

  {#if route.current.page === 'files'}
    <Files params={route.current.params} {onSignedOut} />
  {:else}
    <Overview {user} {onSignedOut} />
  {/if}
</div>

<style>
  .shell {
    min-height: 100vh;
  }

  header {
    display: flex;
    align-items: center;
    gap: var(--space-5);
    padding: var(--space-4) clamp(var(--space-4), 4vw, var(--space-7));
    border-bottom: 1px solid var(--tunnel-2);
  }

  .brand,
  .who {
    display: flex;
    align-items: center;
    gap: var(--space-3);
  }

  .brand {
    color: inherit;
    text-decoration: none;
  }

  .wordmark {
    font-size: var(--step-1);
    font-weight: 750;
    font-variation-settings: 'opsz' 96, 'wdth' 78;
  }

  nav {
    display: flex;
    gap: var(--space-1);
    margin-right: auto;
  }

  nav a {
    --r: 14px;
    padding: var(--space-2) var(--space-4);
    color: var(--dust);
    font-weight: 600;
    text-decoration: none;
  }

  nav a:hover {
    color: var(--seed);
    background: var(--tunnel);
  }

  nav a[aria-current='page'] {
    color: var(--seed);
    background: var(--tunnel-2);
  }

  .who span {
    color: var(--dust);
  }

  .who .btn {
    min-height: 2.5rem;
    padding: 0 var(--space-4);
  }

  @media (max-width: 760px) {
    header {
      gap: var(--space-3);
    }

    .wordmark,
    .who span {
      display: none;
    }

    nav a {
      padding: var(--space-2) var(--space-3);
    }
  }
</style>
