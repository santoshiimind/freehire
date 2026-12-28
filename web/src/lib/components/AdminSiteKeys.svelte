<script lang="ts">
  import { onMount } from 'svelte';

  type Key = {
    id: number;
    name: string;
    base_url: string;
    model: string;
    key_hint: string;
    input_price: number;
    output_price: number;
    active: boolean;
  };

  let keys = $state<Key[]>([]);
  let error = $state<string | null>(null);
  let busy = $state(false);
  let removing = $state<number | null>(null);
  let form = $state({ name: '', base_url: '', model: '', api_key: '', input_price: 0, output_price: 0 });

  async function call(path: string, method = 'GET', body?: unknown) {
    const res = await fetch(`/api/v1/admin/ai/site-keys${path}`, {
      method,
      credentials: 'same-origin',
      headers: body ? { 'Content-Type': 'application/json' } : undefined,
      body: body ? JSON.stringify(body) : undefined,
    });
    if (!res.ok) {
      const j = await res.json().catch(() => null);
      throw new Error(j?.detail ?? j?.message ?? j?.error ?? 'That did not work. Please try again.');
    }
    return res.status === 204 ? null : (await res.json()).data;
  }

  async function run(work: () => Promise<unknown>) {
    busy = true;
    error = null;
    try {
      await work();
      keys = await call('');
      removing = null;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }

  onMount(() => {
    void run(async () => {});
  });

  function add(e: Event) {
    e.preventDefault();
    void run(async () => {
      await call('', 'POST', {
        ...form,
        input_price: Number(form.input_price) || 0,
        output_price: Number(form.output_price) || 0,
      });
      form = { name: '', base_url: '', model: '', api_key: '', input_price: 0, output_price: 0 };
    });
  }

  const field = 'h-10 w-full rounded-lg border border-input bg-background px-3';
</script>

<section class="mb-5 rounded-xl border border-border bg-card p-4 shadow-sm">
  <h2 class="text-sm font-semibold">Site AI key</h2>
  <p class="mt-1 text-xs text-muted-foreground">
    The key the site uses for people who have not added their own. Any OpenAI-compatible provider works. With none
    switched on, the server settings apply.
  </p>
  {#if error}<p class="mt-2 text-sm text-red-700" role="alert">{error}</p>{/if}
  <ul class="mt-3 flex flex-col gap-2 text-sm">
    {#each keys as k (k.id)}
      <li class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border p-3">
        <span class="min-w-0 break-all">
          <span class="font-medium">{k.name}</span>
          {#if k.active}<span class="rounded-full bg-brand/10 px-2 py-0.5 text-xs text-brand-strong">In use</span>{/if}
          <span class="block text-xs text-muted-foreground">
            {k.model} · {k.base_url} · ••••{k.key_hint} · ${k.input_price} in / ${k.output_price} out per 1M tokens
          </span>
        </span>
        <span class="flex gap-2">
          <button
            type="button"
            class="rounded-lg border border-border px-3 py-1"
            disabled={busy}
            onclick={() => run(() => call(`/${k.id}`, 'PATCH', { active: !k.active }))}
          >
            {k.active ? 'Switch off' : 'Use this'}
          </button>
          <button
            type="button"
            class="rounded-lg border border-red-300 px-3 py-1 text-red-700"
            disabled={busy}
            onclick={() => (removing === k.id ? run(() => call(`/${k.id}`, 'DELETE')) : (removing = k.id))}
          >
            {removing === k.id ? 'Confirm delete' : 'Delete'}
          </button>
        </span>
      </li>
    {:else}
      <li class="text-muted-foreground">No key saved.</li>
    {/each}
  </ul>
  <form class="mt-4 grid gap-2 text-sm sm:grid-cols-2" onsubmit={add}>
    <label>Name<input bind:value={form.name} required maxlength="60" class={field} /></label>
    <label
      >Address<input bind:value={form.base_url} required type="url" placeholder="https://…/v1" class={field} /></label
    >
    <label>Model<input bind:value={form.model} required maxlength="120" class={field} /></label>
    <label
      >API key<input
        bind:value={form.api_key}
        required
        type="password"
        minlength="8"
        maxlength="512"
        autocomplete="off"
        class={field}
      /></label
    >
    <label
      >Input price ($ per 1M tokens)<input
        bind:value={form.input_price}
        type="number"
        min="0"
        step="any"
        class={field}
      /></label
    >
    <label
      >Output price ($ per 1M tokens)<input
        bind:value={form.output_price}
        type="number"
        min="0"
        step="any"
        class={field}
      /></label
    >
    <button
      type="submit"
      class="h-10 rounded-lg bg-brand px-4 font-medium text-white disabled:opacity-50 sm:col-span-2"
      disabled={busy}
    >
      {busy ? 'Working…' : 'Test and save'}
    </button>
  </form>
</section>
