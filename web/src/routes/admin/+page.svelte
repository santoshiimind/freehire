<script lang="ts">
  import { onMount } from 'svelte';

  type Overview = {
    users: number;
    verified: number;
    banned: number;
    paid: number;
    signups_7d: number;
    signups_30d: number;
    payments: number;
    revenue_paise: number;
    daily: { day: string; signups: number }[];
  };
  type User = {
    id: number;
    email: string;
    role: string;
    email_verified: boolean;
    created_at: string;
    plan: string;
    pro_until: string | null;
    banned: boolean;
  };
  type Payment = {
    order_id: string;
    email: string;
    plan_interval: string;
    amount_paise: number;
    status: string;
    created_at: string;
    paid_at: string | null;
  };

  const PAGE = 50;
  let tab = $state<'overview' | 'users' | 'payments'>('overview');
  let overview = $state<Overview | null>(null);
  let users = $state<User[]>([]);
  let total = $state(0);
  let offset = $state(0);
  let query = $state('');
  let payments = $state<Payment[]>([]);
  let error = $state<string | null>(null);
  let loading = $state(true);

  async function get<T>(path: string): Promise<{ data: T; meta?: { total: number } }> {
    const res = await fetch(path, { credentials: 'same-origin' });
    if (res.status === 401 || res.status === 403) throw new Error('This page is for admins only.');
    if (!res.ok) throw new Error('Could not load the dashboard. Please try again.');
    return res.json();
  }

  async function loadUsers() {
    const r = await get<User[]>(`/api/v1/admin/users?limit=${PAGE}&offset=${offset}&q=${encodeURIComponent(query)}`);
    users = r.data;
    total = r.meta?.total ?? 0;
  }

  onMount(async () => {
    try {
      overview = (await get<Overview>('/api/v1/admin/overview')).data;
      await loadUsers();
      payments = (await get<Payment[]>('/api/v1/admin/payments')).data;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Something went wrong.';
    } finally {
      loading = false;
    }
  });

  async function search(e: Event) {
    e.preventDefault();
    offset = 0;
    try {
      await loadUsers();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Something went wrong.';
    }
  }
  async function page(delta: number) {
    offset = Math.max(0, offset + delta * PAGE);
    try {
      await loadUsers();
    } catch (err) {
      error = err instanceof Error ? err.message : 'Something went wrong.';
    }
  }

  const rupees = (paise: number) => '₹' + (paise / 100).toLocaleString('en-IN');
  const date = (s: string | null) => (s ? new Date(s).toLocaleDateString('en-IN', { day: 'numeric', month: 'short', year: 'numeric' }) : '—');
  const maxDay = $derived(Math.max(1, ...(overview?.daily.map((d) => d.signups) ?? [1])));
  const cards = $derived(
    overview
      ? [
          { label: 'Total users', value: overview.users.toLocaleString('en-IN') },
          { label: 'Signups, last 7 days', value: overview.signups_7d.toLocaleString('en-IN') },
          { label: 'Signups, last 30 days', value: overview.signups_30d.toLocaleString('en-IN') },
          { label: 'Paid (Pro) users now', value: overview.paid.toLocaleString('en-IN') },
          { label: 'Email verified', value: overview.verified.toLocaleString('en-IN') },
          { label: 'Banned', value: overview.banned.toLocaleString('en-IN') },
          { label: 'Razorpay payments', value: overview.payments.toLocaleString('en-IN') },
          { label: 'Razorpay revenue', value: rupees(overview.revenue_paise) },
        ]
      : [],
  );
</script>

<svelte:head>
  <title>Admin — AI Job Copilot</title>
  <meta name="robots" content="noindex" />
</svelte:head>

<div class="mx-auto w-full max-w-6xl px-4 py-6">
  <header class="mb-5 rounded-2xl bg-brand-strong px-6 py-5 text-white">
    <h1 class="text-2xl font-semibold tracking-tight">Admin dashboard</h1>
    <p class="mt-1 text-sm text-white/80">Users, plans and payments at a glance.</p>
  </header>

  {#if error}
    <p class="rounded-xl border border-border bg-card p-6 text-sm" role="alert">{error}</p>
  {:else if loading}
    <p class="text-sm text-muted-foreground">Loading…</p>
  {:else}
    <div class="mb-5 flex gap-2" role="tablist">
      {#each [['overview', 'Overview'], ['users', 'Users'], ['payments', 'Payments']] as [id, label] (id)}
        <button
          type="button"
          role="tab"
          aria-selected={tab === id}
          class={[
            'rounded-full border px-4 py-1.5 text-sm font-medium transition-colors',
            tab === id ? 'border-brand bg-brand text-white' : 'border-border bg-card hover:bg-accent',
          ]}
          onclick={() => (tab = id as typeof tab)}>{label}</button
        >
      {/each}
    </div>

    {#if tab === 'overview' && overview}
      <div class="grid grid-cols-2 gap-3 sm:grid-cols-4">
        {#each cards as card (card.label)}
          <div class="rounded-xl border border-border bg-card p-4 shadow-sm">
            <p class="text-xs text-muted-foreground">{card.label}</p>
            <p class="mt-1 text-2xl font-semibold tracking-tight">{card.value}</p>
          </div>
        {/each}
      </div>
      <div class="mt-5 rounded-xl border border-border bg-card p-4 shadow-sm">
        <h2 class="text-sm font-semibold">Signups per day, last 30 days</h2>
        <div class="mt-4 flex h-32 items-end gap-1" role="img" aria-label="Signups per day">
          {#each overview.daily as d (d.day)}
            <div
              class="flex-1 rounded-t bg-brand"
              style="height: {Math.max(4, (d.signups / maxDay) * 100)}%"
              title="{d.day}: {d.signups}"
            ></div>
          {/each}
        </div>
      </div>
    {:else if tab === 'users'}
      <form class="mb-3 flex gap-2" onsubmit={search}>
        <input
          type="search"
          bind:value={query}
          placeholder="Search by email"
          class="h-10 w-full max-w-sm rounded-lg border border-input bg-background px-3 text-sm"
        />
        <button type="submit" class="rounded-lg bg-brand px-4 text-sm font-medium text-white">Search</button>
      </form>
      <ul class="flex flex-col gap-3 sm:hidden">
        {#each users as u (u.id)}
          <li class="rounded-xl border border-border bg-card p-4 shadow-sm">
            <div class="flex items-start justify-between gap-2">
              <p class="min-w-0 break-all text-sm font-medium">{u.email}</p>
              <span class="shrink-0 rounded-full bg-brand/10 px-2 py-0.5 text-xs font-medium capitalize text-brand-strong">{u.plan}</span>
            </div>
            <dl class="mt-3 grid grid-cols-2 gap-x-3 gap-y-2 text-xs">
              <div><dt class="text-muted-foreground">Role</dt><dd>{u.role}</dd></div>
              <div><dt class="text-muted-foreground">Status</dt><dd>{u.banned ? 'Banned' : 'Active'}</dd></div>
              <div><dt class="text-muted-foreground">Joined</dt><dd>{date(u.created_at)}</dd></div>
              <div><dt class="text-muted-foreground">Verified</dt><dd>{u.email_verified ? 'Yes' : 'No'}</dd></div>
              <div><dt class="text-muted-foreground">Pro until</dt><dd>{date(u.pro_until)}</dd></div>
            </dl>
          </li>
        {:else}
          <li class="rounded-xl border border-border bg-card p-4 text-sm text-muted-foreground">No users found.</li>
        {/each}
      </ul>
      <div class="hidden overflow-x-auto rounded-xl border border-border bg-card shadow-sm sm:block">
        <table class="w-full text-left text-sm">
          <thead class="border-b border-border text-xs text-muted-foreground">
            <tr><th class="p-3">Email</th><th class="p-3">Plan</th><th class="p-3">Role</th><th class="p-3">Verified</th><th class="p-3">Joined</th><th class="p-3">Pro until</th><th class="p-3">Status</th></tr>
          </thead>
          <tbody>
            {#each users as u (u.id)}
              <tr class="border-b border-border last:border-0">
                <td class="p-3 font-medium">{u.email}</td>
                <td class="p-3 capitalize">{u.plan}</td>
                <td class="p-3">{u.role}</td>
                <td class="p-3">{u.email_verified ? 'Yes' : 'No'}</td>
                <td class="p-3">{date(u.created_at)}</td>
                <td class="p-3">{date(u.pro_until)}</td>
                <td class="p-3">{u.banned ? 'Banned' : 'Active'}</td>
              </tr>
            {:else}
              <tr><td class="p-4 text-muted-foreground" colspan="7">No users found.</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div class="mt-3 flex items-center justify-between text-sm text-muted-foreground">
        <span>{total.toLocaleString('en-IN')} users{total ? ` · showing ${offset + 1}–${Math.min(offset + PAGE, total)}` : ''}</span>
        <span class="flex gap-2">
          <button type="button" class="rounded-lg border border-border px-3 py-1 disabled:opacity-40" disabled={offset === 0} onclick={() => page(-1)}>Previous</button>
          <button type="button" class="rounded-lg border border-border px-3 py-1 disabled:opacity-40" disabled={offset + PAGE >= total} onclick={() => page(1)}>Next</button>
        </span>
      </div>
    {:else if tab === 'payments'}
      <ul class="flex flex-col gap-3 sm:hidden">
        {#each payments as p (p.order_id)}
          <li class="rounded-xl border border-border bg-card p-4 shadow-sm">
            <div class="flex items-start justify-between gap-2">
              <p class="min-w-0 break-all text-sm font-medium">{p.email}</p>
              <span class="shrink-0 rounded-full bg-brand/10 px-2 py-0.5 text-xs font-medium capitalize text-brand-strong">{p.status}</span>
            </div>
            <p class="mt-2 text-xl font-semibold tracking-tight">{rupees(p.amount_paise)}</p>
            <dl class="mt-3 grid grid-cols-2 gap-x-3 gap-y-2 text-xs">
              <div><dt class="text-muted-foreground">Plan</dt><dd class="capitalize">{p.plan_interval}</dd></div>
              <div><dt class="text-muted-foreground">Started</dt><dd>{date(p.created_at)}</dd></div>
              <div><dt class="text-muted-foreground">Paid</dt><dd>{date(p.paid_at)}</dd></div>
              <div class="col-span-2"><dt class="text-muted-foreground">Order</dt><dd class="break-all font-mono">{p.order_id}</dd></div>
            </dl>
          </li>
        {:else}
          <li class="rounded-xl border border-border bg-card p-4 text-sm text-muted-foreground">No payments yet.</li>
        {/each}
      </ul>
      <div class="hidden overflow-x-auto rounded-xl border border-border bg-card shadow-sm sm:block">
        <table class="w-full text-left text-sm">
          <thead class="border-b border-border text-xs text-muted-foreground">
            <tr><th class="p-3">User</th><th class="p-3">Plan</th><th class="p-3">Amount</th><th class="p-3">Status</th><th class="p-3">Started</th><th class="p-3">Paid</th><th class="p-3">Order</th></tr>
          </thead>
          <tbody>
            {#each payments as p (p.order_id)}
              <tr class="border-b border-border last:border-0">
                <td class="p-3 font-medium">{p.email}</td>
                <td class="p-3 capitalize">{p.plan_interval}</td>
                <td class="p-3">{rupees(p.amount_paise)}</td>
                <td class="p-3">{p.status}</td>
                <td class="p-3">{date(p.created_at)}</td>
                <td class="p-3">{date(p.paid_at)}</td>
                <td class="p-3 font-mono text-xs">{p.order_id}</td>
              </tr>
            {:else}
              <tr><td class="p-4 text-muted-foreground" colspan="7">No payments yet.</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  {/if}
</div>
