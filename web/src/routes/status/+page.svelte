<script lang="ts">
  import { page } from '$app/state';
  import Seo from '#lib/components/Seo.svelte';
  import StatusBoard from '#lib/components/StatusBoard.svelte';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const canonical = $derived(`${page.url.origin}/status`);
</script>

<Seo
  title="Status — AI Job Copilot"
  description="Live status of AI Job Copilot: whether the site and API are up, and the health of every source adapter crawling job boards."
  {canonical}
/>

<div class="mx-auto w-full max-w-4xl px-4 py-10 sm:py-14">
  <header class="mb-10 flex flex-col gap-3 rounded-2xl bg-brand-strong px-6 py-8 text-white">
    <p class="text-xs font-semibold uppercase tracking-wider text-white/70">system status</p>
    <h1 class="text-3xl font-semibold tracking-tight sm:text-4xl">Status.</h1>
    <p class="mt-4 max-w-2xl text-lg leading-relaxed text-white/80">
      The site's own health, and the crawl fleet behind it — pick a tab below.
    </p>
  </header>

  <StatusBoard status={data.status} />
</div>
