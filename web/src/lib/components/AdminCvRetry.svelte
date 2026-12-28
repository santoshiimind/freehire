<script lang="ts">
  import { onMount } from 'svelte';

  let failed = $state<number | null>(null);
  let message = $state<string | null>(null);
  let busy = $state(false);
  let running = $state(false);
  let count = $state(5);

  async function call(query: string, method = 'GET') {
    const res = await fetch(`/api/v1/admin/ai/cv-retry${query}`, { method, credentials: 'same-origin' });
    if (!res.ok)
      throw new Error(
        res.status === 409
          ? 'A batch is still being read. Wait, then press Refresh.'
          : 'That did not work. Please try again.',
      );
    return (await res.json()).data as { failed: number; running?: boolean; started?: number };
  }

  async function run(work: () => Promise<void>) {
    busy = true;
    try {
      await work();
    } catch (e) {
      message = e instanceof Error ? e.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }

  const refresh = () =>
    run(async () => {
      const r = await call('');
      failed = r.failed;
      running = r.running ?? false;
    });

  onMount(() => void refresh());

  function retry(e: Event) {
    e.preventDefault();
    void run(async () => {
      const r = await call(`?limit=${count}`, 'POST');
      running = true;
      message = `Reading ${r.started} CVs now. This takes a few seconds each; refresh to see the result.`;
    });
  }
</script>

<section class="rounded-lg border p-4">
  <h2 class="text-sm font-semibold">Failed CV reads</h2>
  <p class="mt-1 text-sm">
    {failed === null ? 'Loading…' : `${failed} CVs are marked failed.`} Reading one again sends it to the active AI provider.
    The user is not notified.
  </p>
  <form class="mt-3 flex flex-wrap items-center gap-2 text-sm" onsubmit={retry}>
    <label for="cv-retry-count">How many</label>
    <input
      id="cv-retry-count"
      class="w-24 rounded border px-2 py-1"
      type="number"
      min="1"
      max="200"
      bind:value={count}
    />
    <button class="rounded border px-3 py-1" type="submit" disabled={busy || running || !failed}>Read again</button>
    <button class="rounded border px-3 py-1" type="button" disabled={busy} onclick={() => void refresh()}
      >Refresh</button
    >
  </form>
  {#if running}<p class="mt-2 text-sm">A batch is being read. Press Refresh to check.</p>{/if}
  {#if message}<p class="mt-2 text-sm" role="status">{message}</p>{/if}
</section>
