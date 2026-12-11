<script lang="ts">
  import { squirclePath } from '../lib/format';

  // The setup progress drawn as a hamster burrow: each step is a chamber,
  // joined by a tunnel that fills with gold as you move down.

  let { steps, current }: { steps: { title: string; detail: string }[]; current: number } = $props();

  const rowHeight = 128;
  const width = 120;
  const chamberW = 58;
  const chamberH = 44;

  const centers = $derived(
    steps.map((_, i) => ({ x: i % 2 === 0 ? 40 : 80, y: rowHeight / 2 + i * rowHeight })),
  );
  const height = $derived(rowHeight * steps.length);

  // One S-curve per gap between chambers; all segments have the same length,
  // so progress along the path is simply current / (steps - 1).
  const tunnel = $derived(
    centers
      .map((c, i) => {
        if (i === 0) return `M${c.x},${c.y}`;
        const p = centers[i - 1];
        const midY = (p.y + c.y) / 2;
        return `C${p.x},${midY} ${c.x},${midY} ${c.x},${c.y}`;
      })
      .join(' '),
  );
  const progress = $derived(steps.length > 1 ? current / (steps.length - 1) : 1);
</script>

<div class="burrow" style:--row="{rowHeight}px">
  <svg class="tunnel" {width} {height} viewBox="0 0 {width} {height}" aria-hidden="true">
    <path d={tunnel} class="tunnel-bed" pathLength="1" />
    <path d={tunnel} class="tunnel-fill" pathLength="1" style:stroke-dashoffset={1 - progress} />
    {#each centers as c, i}
      <path
        d={squirclePath(c.x, c.y, chamberW, chamberH)}
        class="chamber"
        class:done={i < current}
        class:here={i === current}
      />
      <text x={c.x} y={c.y + 1} class="num" class:lit={i <= current}>{i + 1}</text>
    {/each}
  </svg>

  <ol>
  {#each steps as step, i}
    <li class:here={i === current} class:done={i < current} aria-current={i === current ? 'step' : undefined}>
      <span class="title">{step.title}</span>
      <span class="detail">
        {#if i < current}Done{:else}{step.detail}{/if}
      </span>
    </li>
  {/each}
  </ol>
</div>

<style>
  .burrow {
    position: relative;
    padding-left: 136px;
  }

  ol {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .tunnel {
    position: absolute;
    left: 0;
    top: 0;
  }

  .tunnel-bed,
  .tunnel-fill {
    fill: none;
    stroke-width: 14;
    stroke-linecap: butt;
  }

  .tunnel-bed {
    stroke: var(--tunnel-2);
  }

  .tunnel-fill {
    stroke: var(--fur);
    stroke-dasharray: 1;
    transition: stroke-dashoffset 900ms cubic-bezier(0.65, 0, 0.35, 1);
  }

  .chamber {
    fill: var(--tunnel-2);
    stroke: var(--burrow);
    stroke-width: 4;
    transition: fill 300ms 500ms;
  }

  .chamber.done,
  .chamber.here {
    fill: var(--fur);
  }

  .num {
    font-family: var(--font);
    font-weight: 750;
    font-size: 17px;
    text-anchor: middle;
    dominant-baseline: middle;
    fill: var(--dust);
    transition: fill 300ms 500ms;
  }

  .num.lit {
    fill: var(--burrow);
  }

  li {
    height: var(--row);
    display: flex;
    flex-direction: column;
    justify-content: center;
    gap: 2px;
    color: var(--dust);
  }

  .title {
    font-weight: 650;
    font-size: var(--step-1);
    font-variation-settings: 'opsz' 32, 'wdth' 85;
  }

  li.here .title {
    color: var(--seed);
  }

  li.done .title {
    color: var(--seed);
    opacity: 0.75;
  }

  .detail {
    font-size: 0.9rem;
  }

  li.done .detail {
    color: var(--ok);
  }
</style>
