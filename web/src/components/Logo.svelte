<script lang="ts">
  import { squirclePath } from '../lib/format';

  let { size = 40, label = 'Hamstr' }: { size?: number; label?: string } = $props();

  // A hamster face built only from squircles: wide head (full cheeks),
  // two ears, eyes and a nose.
  const ears = [squirclePath(29, 22, 18, 18), squirclePath(71, 22, 18, 18)];
  const innerEars = [squirclePath(29, 23, 8, 8), squirclePath(71, 23, 8, 8)];
  const head = squirclePath(50, 56, 86, 66, 3.6);
  const muzzle = squirclePath(50, 68, 34, 22, 3);
  const eyes = [squirclePath(35, 50, 8, 9), squirclePath(65, 50, 8, 9)];
  const nose = squirclePath(50, 63, 8, 6);
</script>

<svg width={size} height={size} viewBox="0 0 100 100" role="img" aria-label={label}>
  {#each ears as d}<path {d} fill="#c98a1b" />{/each}
  {#each innerEars as d}<path {d} fill="#f4a3a8" />{/each}
  <path d={head} fill="#f2b544" />
  <path d={muzzle} fill="#fbe3b8" />
  {#each eyes as d}<path {d} fill="#141a2e" />{/each}
  <path d={nose} fill="#e0707b" />
</svg>
