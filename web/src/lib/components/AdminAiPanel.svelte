<script lang="ts">
  import { onMount } from 'svelte';
  import AdminCvRetry from '#lib/components/AdminCvRetry.svelte';
  import AdminSiteKeys from '#lib/components/AdminSiteKeys.svelte';

  type Gateway = { total_requests: number; total_tokens: number; total_cost: number };
  type Count = { label: string; used: number };
  type Spend = { calls: number; input_tokens: number; output_tokens: number; cost_usd: number; uncounted: number };
  type Report = {
    days: number;
    connected: boolean;
    total: Gateway | null;
    by_provider: { provider: string; usage: Gateway }[];
    by_feature: Count[];
    by_day: Count[];
    site: Spend;
    users: {
      id: number;
      email: string;
      used: number;
      features: Count[];
      gateway: Gateway | null;
      site: Spend | null;
    }[];
  };
  type Key = { id: string; name: string; masked: string; enabled: boolean };
  type ProviderList = { connected: boolean; providers: { name: string; keys: Key[] }[]; supported: string[] };

  let report = $state<Report | null>(null);
  let list = $state<ProviderList | null>(null);
  let days = $state(30);
  let error = $state<string | null>(null);
  let busy = $state(false);
  let provider = $state('deepseek');
  let name = $state('');
  let value = $state('');
  let removing = $state<string | null>(null);

  async function call(path: string, method = 'GET', body?: unknown) {
    const res = await fetch(`/api/v1/admin/ai/${path}`, {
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

  async function run(work: () => Promise<void>) {
    busy = true;
    error = null;
    try {
      await work();
    } catch (e) {
      error = e instanceof Error ? e.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }

  const loadReport = async () => {
    report = await call(`usage?days=${days}`);
  };
  const loadProviders = async () => {
    list = await call('providers');
  };

  // Usage and keys load apart, so a gateway fault leaves the action counts on screen.
  onMount(() => {
    void run(async () => {
      await loadReport();
      await loadProviders();
    });
  });

  function addKey(e: Event) {
    e.preventDefault();
    void run(async () => {
      await call(`providers/${provider}/keys`, 'POST', { name, value });
      name = '';
      value = '';
      await loadProviders();
    });
  }

  const keyPath = (p: string, id: string) => `providers/${p}/keys/${encodeURIComponent(id)}`;

  function toggle(p: string, k: Key) {
    void run(async () => {
      await call(keyPath(p, k.id), 'PATCH', { enabled: !k.enabled });
      await loadProviders();
    });
  }

  function remove(p: string, k: Key) {
    void run(async () => {
      await call(keyPath(p, k.id), 'DELETE');
      removing = null;
      await loadProviders();
    });
  }

  const usd = (n: number) => '$' + n.toFixed(n < 1 ? 4 : 2);
  const num = (n: number) => n.toLocaleString('en-IN');
  const summary = (counts: Count[]) => counts.map((c) => `${c.label} ${c.used}`).join(', ');
  const box = 'rounded-xl border border-border bg-card p-4 shadow-sm';
</script>

{#if error}
  <p class="mb-3 {box} text-sm text-red-700" role="alert">{error}</p>
{/if}

<AdminSiteKeys />

<AdminCvRetry />

<section class={box}>
  <h2 class="text-sm font-semibold">Gateway provider keys</h2>
  {#if !list}
    <p class="mt-2 text-sm text-muted-foreground">{busy ? 'Loading…' : 'Could not load the keys.'}</p>
  {:else if !list.connected}
    <p class="mt-2 text-sm text-muted-foreground">
      To manage keys and see costs here, set LLM_ADMIN_URL, LLM_ADMIN_USERNAME and LLM_ADMIN_PASSWORD on the server.
    </p>
  {:else}
    {#each list.providers as p (p.name)}
      <h3 class="mt-3 text-sm font-medium capitalize">{p.name}</h3>
      <ul class="mt-1 flex flex-col gap-2 text-sm">
        {#each p.keys as k (k.id)}
          <li class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border p-3">
            <span class="min-w-0 break-all">
              {k.name} <span class="font-mono text-xs text-muted-foreground">{k.masked}</span>
              {#if !k.enabled}<span class="text-xs text-muted-foreground">(off)</span>{/if}
            </span>
            <span class="flex gap-2">
              <button
                type="button"
                class="rounded-lg border border-border px-3 py-1"
                disabled={busy}
                onclick={() => toggle(p.name, k)}
              >
                {k.enabled ? 'Switch off' : 'Switch on'}
              </button>
              {#if removing === k.id}
                <button
                  type="button"
                  class="rounded-lg bg-red-600 px-3 py-1 text-white"
                  disabled={busy}
                  onclick={() => remove(p.name, k)}
                >
                  Confirm delete
                </button>
              {:else}
                <button
                  type="button"
                  class="rounded-lg border border-red-300 px-3 py-1 text-red-700"
                  disabled={busy}
                  onclick={() => (removing = k.id)}
                >
                  Delete
                </button>
              {/if}
            </span>
          </li>
        {:else}
          <li class="text-muted-foreground">No keys.</li>
        {/each}
      </ul>
    {/each}
    <form class="mt-4 flex flex-wrap gap-2 text-sm" onsubmit={addKey}>
      <select
        bind:value={provider}
        aria-label="Provider"
        class="h-10 rounded-lg border border-input bg-background px-2"
      >
        {#each list.supported as s (s)}<option value={s}>{s}</option>{/each}
      </select>
      <input
        bind:value={name}
        required
        maxlength="60"
        placeholder="Name for this key"
        class="h-10 rounded-lg border border-input bg-background px-3"
      />
      <input
        bind:value
        type="password"
        required
        minlength="8"
        maxlength="500"
        autocomplete="off"
        placeholder="API key"
        class="h-10 min-w-0 flex-1 rounded-lg border border-input bg-background px-3"
      />
      <button
        type="submit"
        class="h-10 rounded-lg bg-brand px-4 font-medium text-white disabled:opacity-50"
        disabled={busy}>Add key</button
      >
    </form>
    <p class="mt-2 text-xs text-muted-foreground">
      A saved key is never shown again. Adding a provider does not change which model the site calls.
    </p>
  {/if}
</section>

<div class="mt-5 flex items-center gap-2 text-sm">
  <label for="ai-days" class="text-muted-foreground">Usage for</label>
  <select
    id="ai-days"
    bind:value={days}
    onchange={() => run(loadReport)}
    class="h-9 rounded-lg border border-input bg-background px-2"
  >
    <option value={1}>today</option>
    <option value={7}>last 7 days</option>
    <option value={30}>last 30 days</option>
    <option value={90}>last 90 days</option>
  </select>
</div>

{#if report}
  <div class="mt-3 {box}">
    <h2 class="text-sm font-semibold">Spent on site AI keys</h2>
    <p class="mt-1 text-sm">
      {usd(report.site.cost_usd)} estimated · {num(report.site.calls)} calls · {num(report.site.input_tokens)} tokens in ·
      {num(report.site.output_tokens)} out
    </p>
    {#if report.site.uncounted}
      <p class="mt-1 text-xs text-muted-foreground">
        {num(report.site.uncounted)} calls had no token count from the provider and are not in the cost.
      </p>
    {/if}
  </div>
  {#if report.total}
    <div class="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-3">
      {#each [['Estimated cost', usd(report.total.total_cost)], ['Model requests', num(report.total.total_requests)], ['Tokens', num(report.total.total_tokens)]] as [label, v] (label)}
        <div class={box}>
          <p class="text-xs text-muted-foreground">{label}</p>
          <p class="mt-1 text-2xl font-semibold tracking-tight">{v}</p>
        </div>
      {/each}
    </div>
    <p class="mt-2 text-xs text-muted-foreground">
      Cost is the gateway’s list-price estimate, not the provider’s bill.
      {#each report.by_provider as p (p.provider)}<span class="ml-2 capitalize"
          >{p.provider}: {usd(p.usage.total_cost)}</span
        >{/each}
    </p>
  {/if}

  <div class="mt-3 grid gap-3 sm:grid-cols-2">
    {#each [{ title: 'Actions by feature', counts: report.by_feature }, { title: 'Actions by day', counts: report.by_day }] as g (g.title)}
      <div class={box}>
        <h2 class="text-sm font-semibold">{g.title}</h2>
        <ul class="mt-2 max-h-48 overflow-y-auto text-sm">
          {#each g.counts as c (c.label)}
            <li class="flex justify-between gap-2"><span>{c.label}</span><span>{num(c.used)}</span></li>
          {:else}
            <li class="text-muted-foreground">None yet.</li>
          {/each}
        </ul>
      </div>
    {/each}
  </div>

  <div class="mt-3 overflow-x-auto {box}">
    <h2 class="text-sm font-semibold">Per user (top 50)</h2>
    <table class="mt-2 w-full text-left text-sm">
      <thead class="text-xs text-muted-foreground">
        <tr
          ><th class="py-1 pr-3">User</th><th class="py-1 pr-3">Actions</th><th class="py-1 pr-3">Features</th><th
            class="py-1">Cost</th
          ></tr
        >
      </thead>
      <tbody>
        {#each report.users as u (u.id)}
          <tr class="border-t border-border">
            <td class="break-all py-2 pr-3">{u.email}</td>
            <td class="py-2 pr-3">{num(u.used)}</td>
            <td class="py-2 pr-3">{summary(u.features)}</td>
            <td class="py-2">
              {u.gateway || u.site ? usd((u.gateway?.total_cost ?? 0) + (u.site?.cost_usd ?? 0)) : '—'}
            </td>
          </tr>
        {:else}
          <tr><td class="py-2 text-muted-foreground" colspan="4">No AI actions in this period.</td></tr>
        {/each}
      </tbody>
    </table>
    <p class="mt-2 text-xs text-muted-foreground">
      Cost covers calls on a site AI key, and on per-user gateway keys where those are on. People’s own keys are not
      counted.
    </p>
  </div>
{/if}
