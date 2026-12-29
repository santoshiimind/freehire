<script lang="ts">
  import { onMount } from 'svelte';
  import AdminAiPanel from '#lib/components/AdminAiPanel.svelte';
  import AdminRazorpayKeys from '#lib/components/AdminRazorpayKeys.svelte';

  type Overview = {
    users: number;
    with_cv: number;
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
    cv_uploaded_at: string | null;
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

  type UserDetail = User & {
    username: string | null;
    last_active_at: string | null;
    ultra_until: string | null;
    banned_at: string | null;
    ban_reason: string | null;
    signup_country: string | null;
    cv_countries: string[];
    banned_by: string | null;
    builder_cvs: number;
    payments: Payment[];
  };

  const PAGE = 50;
  let tab = $state<'overview' | 'users' | 'payments' | 'ai'>('overview');
  let overview = $state<Overview | null>(null);
  let users = $state<User[]>([]);
  let total = $state(0);
  let offset = $state(0);
  let query = $state('');
  let cvFilter = $state<'' | 'yes' | 'no'>('');
  let payments = $state<Payment[]>([]);
  let error = $state<string | null>(null);
  let loading = $state(true);
  let selected = $state<UserDetail | null>(null);
  let banReason = $state('');
  let confirmingBan = $state(false);
  let busy = $state(false);
  let actionError = $state<string | null>(null);

  async function get<T>(path: string): Promise<{ data: T; meta?: { total: number } }> {
    const res = await fetch(path, { credentials: 'same-origin' });
    if (res.status === 401 || res.status === 403) throw new Error('This page is for admins only.');
    if (!res.ok) throw new Error('Could not load the dashboard. Please try again.');
    return res.json();
  }

  async function loadUsers() {
    const r = await get<User[]>(
      `/api/v1/admin/users?limit=${PAGE}&offset=${offset}&q=${encodeURIComponent(query)}&cv=${cvFilter}`,
    );
    users = r.data;
    total = r.meta?.total ?? 0;
  }

  async function send(path: string, body?: unknown): Promise<UserDetail> {
    const res = await fetch(path, {
      method: 'POST',
      credentials: 'same-origin',
      headers: body ? { 'Content-Type': 'application/json' } : undefined,
      body: body ? JSON.stringify(body) : undefined,
    });
    if (!res.ok) {
      let msg = 'That did not work. Please try again.';
      try {
        const j = await res.json();
        msg = j.detail ?? j.message ?? j.error ?? msg;
      } catch {
        // keep the generic message
      }
      throw new Error(msg);
    }
    return (await res.json()).data;
  }

  async function openUser(id: number) {
    actionError = null;
    banReason = '';
    confirmingBan = false;
    try {
      selected = (await get<UserDetail>(`/api/v1/admin/users/${id}`)).data;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Something went wrong.';
    }
  }

  function closeUser() {
    selected = null;
    actionError = null;
  }

  async function ban() {
    if (!selected || busy) return;
    busy = true;
    actionError = null;
    try {
      selected = await send(`/api/v1/admin/users/${selected.id}/ban`, { reason: banReason });
      banReason = '';
      confirmingBan = false;
      await refreshLists();
    } catch (e) {
      actionError = e instanceof Error ? e.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }

  async function unban() {
    if (!selected || busy) return;
    busy = true;
    actionError = null;
    try {
      selected = await send(`/api/v1/admin/users/${selected.id}/unban`);
      await refreshLists();
    } catch (e) {
      actionError = e instanceof Error ? e.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }

  // The list and the Banned count change with a ban, so reload both quietly.
  async function refreshLists() {
    try {
      overview = (await get<Overview>('/api/v1/admin/overview')).data;
      await loadUsers();
    } catch {
      // the detail already shows the new state; the lists catch up on the next load
    }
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
  async function setCv(v: '' | 'yes' | 'no') {
    cvFilter = v;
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
  const date = (s: string | null) =>
    s ? new Date(s).toLocaleDateString('en-IN', { day: 'numeric', month: 'short', year: 'numeric' }) : '—';
  const dateTime = (s: string | null) =>
    s
      ? new Date(s).toLocaleString('en-IN', {
          day: 'numeric',
          month: 'short',
          year: 'numeric',
          hour: 'numeric',
          minute: '2-digit',
          hour12: true,
        })
      : '—';
  const regionNames = new Intl.DisplayNames(['en'], { type: 'region' });
  const countryName = (code: string | null) => {
    if (!code) return 'Not recorded yet';
    try {
      return `${regionNames.of(code)} (${code})`;
    } catch {
      return code;
    }
  };
  const maxDay = $derived(Math.max(1, ...(overview?.daily.map((d) => d.signups) ?? [1])));
  const cards = $derived(
    overview
      ? [
          { label: 'Total users', value: overview.users.toLocaleString('en-IN') },
          { label: 'Signups, last 7 days', value: overview.signups_7d.toLocaleString('en-IN') },
          { label: 'Signups, last 30 days', value: overview.signups_30d.toLocaleString('en-IN') },
          { label: 'Paid (Pro) users now', value: overview.paid.toLocaleString('en-IN') },
          {
            label: 'Uploaded a CV',
            value: `${overview.with_cv.toLocaleString('en-IN')} of ${overview.users.toLocaleString('en-IN')}`,
          },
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
  <!-- One sticky block: the banner and every tab stay on screen while the page scrolls, and
       while a tab loads or fails, so switching tabs never makes the others vanish. -->
  <div class="sticky top-header z-30 -mx-4 mb-5 bg-background px-4 pb-3 pt-1">
    <header class="rounded-2xl bg-brand-strong px-5 py-3 text-white">
      <h1 class="text-xl font-semibold tracking-tight">Admin dashboard</h1>
      <p class="mt-0.5 hidden text-sm text-white/80 sm:block">Users, plans and payments at a glance.</p>
    </header>
    <div class="mt-3 flex gap-2" role="tablist">
      {#each [['overview', 'Overview'], ['users', 'Users'], ['payments', 'Payments'], ['ai', 'AI']] as [id, label] (id)}
        <button
          type="button"
          role="tab"
          aria-selected={tab === id}
          class={[
            'rounded-full border px-4 py-1.5 text-sm font-medium transition-colors',
            tab === id ? 'border-brand bg-brand text-white' : 'border-border bg-card hover:bg-accent',
          ]}
          onclick={() => {
            tab = id as typeof tab;
            closeUser();
          }}>{label}</button
        >
      {/each}
    </div>
  </div>

  {#if error}
    <p class="rounded-xl border border-border bg-card p-6 text-sm" role="alert">{error}</p>
  {:else if loading}
    <p class="text-sm text-muted-foreground">Loading…</p>
  {:else}
    {#if tab === 'ai'}
      <AdminAiPanel />
    {:else if tab === 'overview' && overview}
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
    {:else if tab === 'users' && selected}
      {@const u = selected}
      <button type="button" class="mb-3 text-sm text-brand-strong hover:underline" onclick={closeUser}
        >← Back to users</button
      >
      <div class="rounded-xl border border-border bg-card p-5 shadow-sm">
        <div class="flex flex-wrap items-start justify-between gap-2">
          <div class="min-w-0">
            <h2 class="break-all text-lg font-semibold tracking-tight">{u.email}</h2>
            <p class="text-xs text-muted-foreground">User #{u.id}{u.username ? ` · @${u.username}` : ''}</p>
          </div>
          <span
            class={[
              'rounded-full px-3 py-1 text-xs font-medium',
              u.banned ? 'bg-red-100 text-red-700' : 'bg-brand/10 text-brand-strong',
            ]}>{u.banned ? 'Banned' : 'Active'}</span
          >
        </div>
        <dl class="mt-4 grid grid-cols-2 gap-x-4 gap-y-3 text-sm sm:grid-cols-4">
          <div>
            <dt class="text-xs text-muted-foreground">Plan</dt>
            <dd class="capitalize">{u.plan}</dd>
          </div>
          <div>
            <dt class="text-xs text-muted-foreground">Role</dt>
            <dd>{u.role}</dd>
          </div>
          <div>
            <dt class="text-xs text-muted-foreground">Email verified</dt>
            <dd>{u.email_verified ? 'Yes' : 'No'}</dd>
          </div>
          <div>
            <dt class="text-xs text-muted-foreground">Joined</dt>
            <dd>{dateTime(u.created_at)}</dd>
          </div>
          <div>
            <dt class="text-xs text-muted-foreground">Last active</dt>
            <dd>{dateTime(u.last_active_at)}</dd>
          </div>
          <div>
            <dt class="text-xs text-muted-foreground">Pro until</dt>
            <dd>{date(u.pro_until)}</dd>
          </div>
          <div>
            <dt class="text-xs text-muted-foreground">Ultra until</dt>
            <dd>{date(u.ultra_until)}</dd>
          </div>
          <div>
            <dt class="text-xs text-muted-foreground">Country (first sign-in)</dt>
            <dd>{countryName(u.signup_country)}</dd>
          </div>
          <div>
            <dt class="text-xs text-muted-foreground">CV uploaded</dt>
            <dd>{u.cv_uploaded_at ? dateTime(u.cv_uploaded_at) : 'No'}</dd>
          </div>
          <div>
            <dt class="text-xs text-muted-foreground">CVs made in builder</dt>
            <dd>{u.builder_cvs}</dd>
          </div>
          <div>
            <dt class="text-xs text-muted-foreground">Country (from CV)</dt>
            <dd>{u.cv_countries.length ? u.cv_countries.join(', ') : 'Not known'}</dd>
          </div>
        </dl>

        {#if u.banned}
          <div class="mt-5 rounded-lg border border-red-200 bg-red-50 p-4 text-sm">
            <p class="font-medium text-red-700">This account is banned.</p>
            <p class="mt-1 text-red-700/90">
              Since {date(u.banned_at)}{u.banned_by ? ` by ${u.banned_by}` : ''}. Reason: {u.ban_reason}
            </p>
            <button
              type="button"
              class="mt-3 rounded-lg bg-brand px-4 py-2 text-sm font-medium text-white disabled:opacity-50"
              disabled={busy}
              onclick={unban}
            >
              {busy ? 'Working…' : 'Unban this user'}
            </button>
          </div>
        {:else if u.role === 'admin'}
          <p class="mt-5 text-sm text-muted-foreground">Admin accounts cannot be banned.</p>
        {:else if !confirmingBan}
          <button
            type="button"
            class="mt-5 rounded-lg border border-red-300 px-4 py-2 text-sm font-medium text-red-700 hover:bg-red-50"
            onclick={() => (confirmingBan = true)}>Ban this user</button
          >
        {:else}
          <div class="mt-5 rounded-lg border border-red-200 p-4">
            <label class="text-sm font-medium" for="ban-reason">Reason (only admins and moderators see it)</label>
            <textarea
              id="ban-reason"
              bind:value={banReason}
              rows="3"
              maxlength="500"
              class="mt-2 w-full rounded-lg border border-input bg-background p-2 text-sm"></textarea>
            <p class="mt-1 text-xs text-muted-foreground">
              Banning signs them out everywhere at once and blocks sign-in until you unban.
            </p>
            <div class="mt-3 flex gap-2">
              <button
                type="button"
                class="rounded-lg bg-red-600 px-4 py-2 text-sm font-medium text-white disabled:opacity-50"
                disabled={busy || !banReason.trim()}
                onclick={ban}
              >
                {busy ? 'Banning…' : 'Confirm ban'}
              </button>
              <button
                type="button"
                class="rounded-lg border border-border px-4 py-2 text-sm"
                disabled={busy}
                onclick={() => (confirmingBan = false)}>Cancel</button
              >
            </div>
          </div>
        {/if}
        {#if actionError}
          <p class="mt-3 text-sm text-red-700" role="alert">{actionError}</p>
        {/if}

        <h3 class="mt-6 text-sm font-semibold">Payments</h3>
        {#if u.payments.length}
          <ul class="mt-2 flex flex-col gap-2 text-sm">
            {#each u.payments as p (p.order_id)}
              <li class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border p-3">
                <span
                  >{rupees(p.amount_paise)} · <span class="capitalize">{p.plan_interval}</span> ·
                  <span class="capitalize">{p.status}</span></span
                >
                <span class="text-xs text-muted-foreground">{date(p.paid_at ?? p.created_at)}</span>
              </li>
            {/each}
          </ul>
        {:else}
          <p class="mt-2 text-sm text-muted-foreground">No payments.</p>
        {/if}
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
      <div class="mb-3 flex flex-wrap items-center gap-2 text-sm" role="group" aria-label="Filter by CV">
        <span class="text-muted-foreground">CV:</span>
        {#each [['', 'All'], ['yes', 'Uploaded'], ['no', 'None']] as [v, label] (v)}
          <button
            type="button"
            aria-pressed={cvFilter === v}
            class={[
              'rounded-full border px-3 py-1',
              cvFilter === v
                ? 'border-brand bg-brand/10 font-medium text-brand-strong'
                : 'border-border text-muted-foreground',
            ]}
            onclick={() => setCv(v as '' | 'yes' | 'no')}>{label}</button
          >
        {/each}
      </div>
      <ul class="flex flex-col gap-3 sm:hidden">
        {#each users as u (u.id)}
          <li class="rounded-xl border border-border bg-card p-4 shadow-sm">
            <div class="flex items-start justify-between gap-2">
              <button
                type="button"
                class="min-w-0 break-all text-left text-sm font-medium text-brand-strong underline-offset-2 hover:underline"
                onclick={() => openUser(u.id)}>{u.email}</button
              >
              <span
                class="shrink-0 rounded-full bg-brand/10 px-2 py-0.5 text-xs font-medium capitalize text-brand-strong"
                >{u.plan}</span
              >
            </div>
            <dl class="mt-3 grid grid-cols-2 gap-x-3 gap-y-2 text-xs">
              <div>
                <dt class="text-muted-foreground">Role</dt>
                <dd>{u.role}</dd>
              </div>
              <div>
                <dt class="text-muted-foreground">Status</dt>
                <dd>{u.banned ? 'Banned' : 'Active'}</dd>
              </div>
              <div>
                <dt class="text-muted-foreground">Joined</dt>
                <dd>{dateTime(u.created_at)}</dd>
              </div>
              <div>
                <dt class="text-muted-foreground">Verified</dt>
                <dd>{u.email_verified ? 'Yes' : 'No'}</dd>
              </div>
              <div>
                <dt class="text-muted-foreground">Pro until</dt>
                <dd>{date(u.pro_until)}</dd>
              </div>
              <div>
                <dt class="text-muted-foreground">CV</dt>
                <dd>{u.cv_uploaded_at ? 'Uploaded' : 'None'}</dd>
              </div>
            </dl>
          </li>
        {:else}
          <li class="rounded-xl border border-border bg-card p-4 text-sm text-muted-foreground">No users found.</li>
        {/each}
      </ul>
      <div class="hidden overflow-x-auto rounded-xl border border-border bg-card shadow-sm sm:block">
        <table class="w-full text-left text-sm">
          <thead class="border-b border-border text-xs text-muted-foreground">
            <tr
              ><th class="p-3">Email</th><th class="p-3">Plan</th><th class="p-3">Role</th><th class="p-3">Verified</th
              ><th class="p-3">Joined</th><th class="p-3">Pro until</th><th class="p-3">CV</th><th class="p-3"
                >Status</th
              ></tr
            >
          </thead>
          <tbody>
            {#each users as u (u.id)}
              <tr class="border-b border-border last:border-0">
                <td class="p-3 font-medium"
                  ><button
                    type="button"
                    class="text-left text-brand-strong underline-offset-2 hover:underline"
                    onclick={() => openUser(u.id)}>{u.email}</button
                  ></td
                >
                <td class="p-3 capitalize">{u.plan}</td>
                <td class="p-3">{u.role}</td>
                <td class="p-3">{u.email_verified ? 'Yes' : 'No'}</td>
                <td class="p-3">{dateTime(u.created_at)}</td>
                <td class="p-3">{date(u.pro_until)}</td>
                <td class="p-3">{u.cv_uploaded_at ? 'Yes' : 'No'}</td>
                <td class="p-3">{u.banned ? 'Banned' : 'Active'}</td>
              </tr>
            {:else}
              <tr><td class="p-4 text-muted-foreground" colspan="8">No users found.</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div class="mt-3 flex items-center justify-between text-sm text-muted-foreground">
        <span
          >{total.toLocaleString('en-IN')} users{total
            ? ` · showing ${offset + 1}–${Math.min(offset + PAGE, total)}`
            : ''}</span
        >
        <span class="flex gap-2">
          <button
            type="button"
            class="rounded-lg border border-border px-3 py-1 disabled:opacity-40"
            disabled={offset === 0}
            onclick={() => page(-1)}>Previous</button
          >
          <button
            type="button"
            class="rounded-lg border border-border px-3 py-1 disabled:opacity-40"
            disabled={offset + PAGE >= total}
            onclick={() => page(1)}>Next</button
          >
        </span>
      </div>
    {:else if tab === 'payments'}
      <AdminRazorpayKeys />
      <ul class="flex flex-col gap-3 sm:hidden">
        {#each payments as p (p.order_id)}
          <li class="rounded-xl border border-border bg-card p-4 shadow-sm">
            <div class="flex items-start justify-between gap-2">
              <p class="min-w-0 break-all text-sm font-medium">{p.email}</p>
              <span
                class="shrink-0 rounded-full bg-brand/10 px-2 py-0.5 text-xs font-medium capitalize text-brand-strong"
                >{p.status}</span
              >
            </div>
            <p class="mt-2 text-xl font-semibold tracking-tight">{rupees(p.amount_paise)}</p>
            <dl class="mt-3 grid grid-cols-2 gap-x-3 gap-y-2 text-xs">
              <div>
                <dt class="text-muted-foreground">Plan</dt>
                <dd class="capitalize">{p.plan_interval}</dd>
              </div>
              <div>
                <dt class="text-muted-foreground">Started</dt>
                <dd>{date(p.created_at)}</dd>
              </div>
              <div>
                <dt class="text-muted-foreground">Paid</dt>
                <dd>{date(p.paid_at)}</dd>
              </div>
              <div class="col-span-2">
                <dt class="text-muted-foreground">Order</dt>
                <dd class="break-all font-mono">{p.order_id}</dd>
              </div>
            </dl>
          </li>
        {:else}
          <li class="rounded-xl border border-border bg-card p-4 text-sm text-muted-foreground">No payments yet.</li>
        {/each}
      </ul>
      <div class="hidden overflow-x-auto rounded-xl border border-border bg-card shadow-sm sm:block">
        <table class="w-full text-left text-sm">
          <thead class="border-b border-border text-xs text-muted-foreground">
            <tr
              ><th class="p-3">User</th><th class="p-3">Plan</th><th class="p-3">Amount</th><th class="p-3">Status</th
              ><th class="p-3">Started</th><th class="p-3">Paid</th><th class="p-3">Order</th></tr
            >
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
