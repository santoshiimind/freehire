<script lang="ts">
  import { cn } from '#lib/ui/index.js';
  import type { FilterStore } from '#lib/filters.js';

  // One-tap shortcuts for the three narrowings people reach for most, above the list so
  // they do not have to open the filter modal. They write the same facets the modal does
  // (`work_mode`, `countries`, the posted-within bound), so the sidebar summary, the URL
  // and these chips can never disagree. Pressing an active chip clears it again.
  let { filters }: { filters: FilterStore } = $props();

  const remote = $derived(filters.facet('work_mode').include.includes('remote'));
  const india = $derived(filters.facet('countries').include.includes('IN'));
  const today = $derived(filters.value.postedWithinDays === 1);

  const chips = $derived([
    { label: 'Remote', on: remote, toggle: () => filters.pick('work_mode', 'remote') },
    { label: 'India', on: india, toggle: () => filters.pick('countries', 'IN') },
    { label: 'Posted today', on: today, toggle: () => filters.pickPostedWithinDays(today ? null : 1) },
  ]);
</script>

<div class="mb-3 flex flex-wrap items-center gap-2" role="group" aria-label="Quick filters">
  {#each chips as chip (chip.label)}
    <button
      type="button"
      aria-pressed={chip.on}
      onclick={chip.toggle}
      class={cn(
        'rounded-full border px-3 py-1 text-sm transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
        chip.on
          ? 'border-brand bg-brand text-brand-foreground'
          : 'border-border bg-background text-foreground hover:border-brand hover:bg-accent',
      )}
    >
      {chip.label}
    </button>
  {/each}
</div>
