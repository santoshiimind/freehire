<script lang="ts">
  import { onMount } from 'svelte';

  type Mode = 'test' | 'live';
  type Status = {
    can_store: boolean;
    active: Mode | 'server';
    server_mode: Mode | '';
    keys: { mode: Mode; saved: boolean; key_id: string; has_webhook_secret: boolean; updated_at: string | null }[];
  };

  const names = { test: 'Test', live: 'Live' };
  const empty = { key_id: '', key_secret: '', webhook_secret: '' };

  let status = $state<Status | null>(null);
  let error = $state<string | null>(null);
  let notice = $state<string | null>(null);
  let busy = $state(false);
  let confirming = $state<string | null>(null);
  let editing = $state<Mode>('live');
  let form = $state({ ...empty });
  let webhookURL = $state('');

  async function call(path: string, method = 'GET', body?: unknown) {
    const res = await fetch(`/api/v1/admin/razorpay${path}`, {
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

  async function run(work: () => Promise<unknown>, done?: string) {
    busy = true;
    error = null;
    notice = null;
    try {
      await work();
      status = await call('/keys');
      notice = done ?? null;
      confirming = null;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }

  onMount(() => {
    webhookURL = `${location.origin}/api/v1/razorpay/webhook`;
    void run(async () => {});
  });

  function save(e: Event) {
    e.preventDefault();
    void run(async () => {
      await call(`/keys/${editing}`, 'PUT', form);
      form = { ...empty };
    }, `${names[editing]} keys checked and saved.`);
  }

  // A second press confirms: the switch changes what every buyer pays with.
  function switchTo(mode: Mode | 'server') {
    if (confirming !== mode) {
      confirming = mode;
      return;
    }
    void run(() => call('/mode', 'POST', { mode }), 'Payment keys switched.');
  }

  const field = 'h-10 w-full rounded-lg border border-input bg-background px-3';
  const button = 'rounded-lg border border-border px-3 py-1 disabled:opacity-50';
</script>

<section class="mb-5 rounded-xl border border-border bg-card p-4 shadow-sm">
  <h2 class="text-sm font-semibold">Razorpay keys</h2>
  <p class="mt-1 text-xs text-muted-foreground">
    Save a test set and a live set, then choose which one the site uses. Secrets are stored encrypted and never shown
    again.
  </p>
  {#if error}<p class="mt-2 text-sm text-red-700" role="alert">{error}</p>{/if}
  {#if notice}<p class="mt-2 text-sm text-brand-strong" role="status">{notice}</p>{/if}

  {#if status}
    {#if status.active === 'test' || (status.active === 'server' && status.server_mode === 'test')}
      <p class="mt-3 rounded-lg border border-amber-300 bg-amber-50 p-3 text-sm text-amber-900">
        Test mode is on. Buyers cannot really pay, and anyone with a test card gets Pro.
      </p>
    {/if}
    <ul class="mt-3 flex flex-col gap-2 text-sm">
      {#each status.keys as k (k.mode)}
        <li class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border p-3">
          <span class="min-w-0 break-all">
            <span class="font-medium">{names[k.mode]}</span>
            {#if status.active === k.mode}
              <span class="rounded-full bg-brand/10 px-2 py-0.5 text-xs text-brand-strong">In use</span>
            {/if}
            <span class="block text-xs text-muted-foreground">
              {#if k.saved}
                {k.key_id} · {k.has_webhook_secret ? 'webhook secret saved' : 'no webhook secret'}
              {:else}
                Not saved
              {/if}
            </span>
          </span>
          {#if k.saved && status.active !== k.mode}
            <button type="button" class={button} disabled={busy} onclick={() => switchTo(k.mode)}>
              {confirming === k.mode ? `Confirm: use ${k.mode}` : `Use ${k.mode}`}
            </button>
          {/if}
        </li>
      {/each}
    </ul>
    {#if status.active !== 'server'}
      <button type="button" class={[button, 'mt-2 text-sm']} disabled={busy} onclick={() => switchTo('server')}>
        {confirming === 'server' ? 'Confirm: use the server keys' : 'Use the server settings instead'}
      </button>
    {:else}
      <p class="mt-2 text-xs text-muted-foreground">
        Using the server settings{status.server_mode ? ` (${status.server_mode} keys)` : ' (no keys there)'}.
      </p>
    {/if}

    {#if status.can_store}
      <form class="mt-4 grid gap-2 text-sm sm:grid-cols-2" onsubmit={save}>
        <label
          >Keys for<select bind:value={editing} class={field}>
            <option value="live">Live</option>
            <option value="test">Test</option>
          </select></label
        >
        <label
          >Key ID<input
            bind:value={form.key_id}
            required
            maxlength="64"
            placeholder={`rzp_${editing}_…`}
            autocomplete="off"
            class={field}
          /></label
        >
        <label
          >Key secret<input
            bind:value={form.key_secret}
            required
            type="password"
            minlength="8"
            maxlength="200"
            autocomplete="off"
            class={field}
          /></label
        >
        <label
          >Webhook secret (blank keeps the saved one)<input
            bind:value={form.webhook_secret}
            type="password"
            maxlength="200"
            autocomplete="off"
            class={field}
          /></label
        >
        <button
          type="submit"
          class="h-10 rounded-lg bg-brand px-4 font-medium text-white disabled:opacity-50 sm:col-span-2"
          disabled={busy}
        >
          {busy ? 'Working…' : 'Check and save'}
        </button>
      </form>
      <p class="mt-2 break-all text-xs text-muted-foreground">
        In Razorpay, add a webhook for {webhookURL} with the events payment.captured and order.paid.
      </p>
    {:else}
      <p class="mt-3 text-sm">Saving keys needs BYOK_KEY to be set on the server.</p>
    {/if}
  {/if}
</section>
