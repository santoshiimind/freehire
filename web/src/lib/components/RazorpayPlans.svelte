<script lang="ts">
  import { Check } from '@lucide/svelte';
  import { resolve } from '$app/paths';
  import { isAuthenticated } from '#lib/auth.svelte.js';
  import { promptSignIn } from '#lib/signin.js';
  import { formatMinorUnits } from '#lib/money.js';
  import { buttonVariants, cn } from '#lib/ui/index.js';

  type RazorpayConfig = { enabled: boolean; key_id?: string; monthly_paise: number; annual_paise: number };
  type Order = { order_id: string; amount: number; currency: string; key_id: string };
  type CheckoutResult = { razorpay_order_id: string; razorpay_payment_id: string; razorpay_signature: string };
  type RazorpayCtor = new (options: Record<string, unknown>) => {
    open: () => void;
    on: (e: string, cb: () => void) => void;
  };

  let { config }: { config: RazorpayConfig } = $props();

  const FREE = [
    'Top 5 job matches a day by email',
    '1 target role and city',
    'Search and browse every job',
    'AI CV reading (10 a day) and AI search (50 a day)',
  ];
  const PRO = [
    'Unlimited job matches',
    'Instant Telegram and email alerts',
    'Up to 5 target roles and cities',
    '50 AI CV reads and 200 AI searches a day, no key needed',
    'AI assistant, CV tailoring and auto-apply',
  ];

  let interval = $state<'month' | 'year'>('month');
  let busy = $state(false);
  let error = $state('');
  let paid = $state(false);

  const amount = $derived(interval === 'year' ? config.annual_paise : config.monthly_paise);
  const money = (paise: number) => formatMinorUnits(paise, 'INR', 'en-IN', { trimWhole: true });
  const savings = $derived(Math.max(0, config.monthly_paise * 12 - config.annual_paise));

  async function post<T>(path: string, body: unknown): Promise<T> {
    const res = await fetch(path, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
      credentials: 'same-origin',
    });
    const json = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(json?.message ?? json?.error ?? 'Something went wrong, please try again.');
    return json.data as T;
  }

  function loadCheckout(): Promise<RazorpayCtor> {
    const w = window as unknown as { Razorpay?: RazorpayCtor };
    if (w.Razorpay) return Promise.resolve(w.Razorpay);
    return new Promise((done, reject) => {
      const s = document.createElement('script');
      s.src = 'https://checkout.razorpay.com/v1/checkout.js';
      s.addEventListener('load', () => (w.Razorpay ? done(w.Razorpay) : reject(new Error('checkout unavailable'))));
      s.addEventListener('error', () =>
        reject(new Error('Could not load the payment window. Check your connection and try again.')),
      );
      document.head.appendChild(s);
    });
  }

  async function buy() {
    error = '';
    busy = true;
    try {
      const [Razorpay, order] = await Promise.all([
        loadCheckout(),
        post<Order>('/api/v1/razorpay/order', { interval }),
      ]);
      const checkout = new Razorpay({
        key: order.key_id,
        order_id: order.order_id,
        amount: order.amount,
        currency: order.currency,
        name: 'AI Job Copilot',
        description: interval === 'year' ? 'Pro, 1 year' : 'Pro, 1 month',
        theme: { color: '#0a66c2' },
        modal: { ondismiss: () => (busy = false) },
        handler: async (r: CheckoutResult) => {
          try {
            await post('/api/v1/razorpay/verify', r);
            paid = true;
          } catch (e) {
            error = `${(e as Error).message} If you were charged, contact support@aijobcopilot.in with payment ${r.razorpay_payment_id}.`;
          } finally {
            busy = false;
          }
        },
      });
      checkout.on('payment.failed', () => {
        error = 'The payment did not go through. You have not been charged.';
        busy = false;
      });
      checkout.open();
    } catch (e) {
      error = (e as Error).message;
      busy = false;
    }
  }
</script>

<div class="flex justify-center">
  <div
    role="group"
    aria-label="Billing period"
    class="inline-flex rounded-lg border border-border bg-card p-1 shadow-sm"
  >
    {#each [['month', 'Monthly'], ['year', 'Yearly']] as [value, label] (value)}
      <button
        type="button"
        aria-pressed={interval === value}
        class="rounded-md px-4 py-1.5 text-sm font-medium {interval === value
          ? 'bg-brand text-brand-foreground'
          : 'text-muted-foreground hover:text-foreground'}"
        onclick={() => (interval = value as 'month' | 'year')}
      >
        {label}
        {#if value === 'year' && savings > 0}
          <span class="ml-1 rounded-full bg-brand-muted px-1.5 py-0.5 text-xs font-semibold text-brand-strong"
            >Save {money(savings)}</span
          >
        {/if}
      </button>
    {/each}
  </div>
</div>

<div class="grid gap-4 sm:grid-cols-2">
  <section class="flex flex-col gap-4 self-start rounded-xl border border-border bg-card p-6 shadow-sm">
    <div class="flex flex-col gap-1">
      <h2 class="text-lg font-semibold">Free</h2>
      <p class="text-3xl font-semibold tracking-tight">₹0</p>
      <p class="text-sm text-muted-foreground">Get started with daily matches.</p>
    </div>
    <ul class="flex flex-col gap-2 text-sm">
      {#each FREE as item (item)}
        <li class="flex items-start gap-2">
          <Check class="mt-0.5 size-4 shrink-0 text-brand" aria-hidden="true" />{item}
        </li>
      {/each}
    </ul>
    {#if !isAuthenticated()}
      <button
        type="button"
        class={cn(buttonVariants({ variant: 'outline', size: 'lg' }), 'mt-2')}
        onclick={promptSignIn}>Sign up free</button
      >
    {/if}
  </section>

  <section class="flex flex-col gap-4 rounded-xl border-2 border-brand bg-card p-6 shadow-lg">
    <div class="flex flex-col gap-1">
      <h2 class="text-lg font-semibold">Pro</h2>
      <p class="text-3xl font-semibold tracking-tight">
        {money(amount)}
        <span class="text-base font-normal text-muted-foreground">/ {interval === 'year' ? 'year' : 'month'}</span>
      </p>
      <p class="text-sm text-muted-foreground">Everything in Free, plus:</p>
    </div>
    <ul class="flex flex-col gap-2 text-sm">
      {#each PRO as item (item)}
        <li class="flex items-start gap-2">
          <Check class="mt-0.5 size-4 shrink-0 text-brand" aria-hidden="true" />{item}
        </li>
      {/each}
    </ul>
    <p class="text-sm text-muted-foreground">
      The AI assistant, CV tailoring and auto-apply run on your own AI provider key. Your provider bills that usage
      separately from Pro.
      {#if isAuthenticated()}<a class="underline" href={resolve('/my/account')}>Add your key</a>{/if}
    </p>
    {#if paid}
      <p class="rounded-lg bg-brand-muted p-3 text-sm font-medium text-brand-strong" role="status">
        Payment received. Pro is active on your account. <a class="underline" href={resolve('/jobs')}>Browse jobs</a>
      </p>
    {:else if isAuthenticated()}
      <button
        type="button"
        class={cn(buttonVariants({ variant: 'cta', size: 'lg' }), 'mt-2')}
        disabled={busy}
        onclick={buy}
      >
        {busy ? 'Opening payment…' : `Upgrade to Pro · ${money(amount)}`}
      </button>
    {:else}
      <button type="button" class={cn(buttonVariants({ variant: 'cta', size: 'lg' }), 'mt-2')} onclick={promptSignIn}
        >Sign in to upgrade</button
      >
    {/if}
    {#if error}<p class="text-sm text-destructive" role="alert">{error}</p>{/if}
  </section>
</div>

<p class="text-center text-sm text-muted-foreground">
  Pay once for the period you choose, by UPI, card or netbanking through Razorpay. It does not renew automatically; you
  keep Pro until the period ends. Not what you expected? Email support@aijobcopilot.in within 14 days for a refund.
</p>
