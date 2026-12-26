<script lang="ts">
  import { page } from '$app/state';
  import { resolve } from '$app/paths';
  import { Button } from '#lib/ui/index.js';
  import JobsView from '#lib/components/JobsView.svelte';
  import Seo from '#lib/components/Seo.svelte';
  import { jobsFeedSeo, jsonLdScript, siteOrganizationJsonLd } from '#lib/seo.js';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const origin = $derived(page.url.origin);
  // Each paginated page is canonical to itself: pointing them all at `/jobs` would
  // declare the deeper rows duplicates of the first twenty, which is how the rows
  // the page links to stop being indexed. Filters too, see jobsFeedSeo. The feed
  // rewrites its filters with replaceState, which moves page.shallow.url, not page.url.
  const seo = $derived(jobsFeedSeo(page.shallow?.url ?? page.url));
  // Page 2 onward says so, or every page competes for one SERP entry under one title.
  const title = $derived(
    data.pageNumber > 1
      ? `Tech jobs — page ${data.pageNumber} · AI Job Copilot`
      : 'Tech jobs — search 4.9M+ openings · AI Job Copilot',
  );
  // Who publishes this. The site-level WebSite + SearchAction pair stays on the
  // homepage, which is the URL search engines treat as the site; the feed names only
  // the publisher, so the entity is stated on the page a searcher actually lands on
  // without the feed claiming to BE the site.
  const jsonLd = $derived(jsonLdScript([siteOrganizationJsonLd(origin)]));
</script>

<Seo
  {title}
  description="Search 4.9M+ tech jobs indexed straight from company career boards — deduplicated and tagged by stack, seniority and location. Free, open source, no walls."
  canonical={seo.canonical}
  robots={seo.robots}
/>

<svelte:head>
  <!-- eslint-disable-next-line svelte/no-at-html-tags -- non-executable JSON-LD built by jsonLdScript, which escapes `<`; raw injection is the only way to emit a structured-data <script> -->
  {@html jsonLd}
</svelte:head>

<div class="mx-auto w-full max-w-6xl px-4 py-6">
  <!-- The visible page header. Still the page's one h1, so search engines and assistive tech
       read the same heading they always did. -->
  <header
    class="mb-5 flex flex-col gap-3 rounded-2xl bg-brand-strong px-6 py-5 text-white sm:flex-row sm:items-center sm:justify-between"
  >
    <div>
      <h1 class="text-2xl font-semibold tracking-tight">Find your next job</h1>
      <p class="mt-1 text-sm text-white/80">Upload your CV to rank every opening by how well it fits you.</p>
    </div>
    <Button href={resolve('/onboarding')} variant="cta" size="md" class="shrink-0">Upload your CV</Button>
  </header>
  <h2 class="sr-only">Job listings</h2>
  <JobsView initial={data.initial} initialParams={data.filterParams} currentPage={data.pageNumber} />
</div>
