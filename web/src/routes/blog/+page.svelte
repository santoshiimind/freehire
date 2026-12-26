<script lang="ts">
  import { page } from '$app/state';
  import { resolve } from '$app/paths';
  import Seo from '#lib/components/Seo.svelte';
  import { breadcrumbJsonLd, jsonLdScript } from '#lib/seo.js';
  import { blogJsonLd } from '#lib/seoAppJsonLd.js';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const origin = $derived(page.url.origin);
  const canonical = $derived(`${origin}/blog`);
  const description = 'CV tips, interview preparation and remote job search guides from AI Job Copilot.';
  const jsonLd = $derived(
    jsonLdScript([
      blogJsonLd(data.posts, origin),
      breadcrumbJsonLd([
        { name: 'AI Job Copilot', url: `${origin}/` },
        { name: 'Blog', url: canonical },
      ]),
    ]),
  );

  // Client-side filter by tag over the already-loaded list. An empty tag means all.
  let active = $state('');
  const tags = $derived([...new Set(data.posts.flatMap((post) => post.tags))].sort());
  const posts = $derived(active ? data.posts.filter((post) => post.tags.includes(active)) : data.posts);

  // UTC so a date-only frontmatter value is not shifted a day by the viewer's timezone.
  const dateFmt = new Intl.DateTimeFormat('en-US', { dateStyle: 'medium', timeZone: 'UTC' });
  const formatDate = (iso: string) => dateFmt.format(new Date(iso));
</script>

<Seo title="Blog · AI Job Copilot" {description} {canonical} />

<svelte:head>
  <!-- eslint-disable-next-line svelte/no-at-html-tags -- non-executable JSON-LD built by jsonLdScript, which escapes `<` -->
  {@html jsonLd}
</svelte:head>

<div class="mx-auto w-full max-w-4xl px-4 py-6">
  <header class="mb-6 rounded-xl bg-brand-strong px-6 py-8 text-white">
    <h1 class="text-2xl font-semibold tracking-tight">Job search guides</h1>
    <p class="mt-2 text-sm">CV tips, interview preparation and remote job search.</p>
  </header>

  <div class="mb-6 flex flex-wrap items-center gap-2 text-sm">
    {#each ['', ...tags] as tag (tag)}
      <button
        type="button"
        class="rounded-full border px-3 py-1 transition-colors {active === tag
          ? 'border-transparent bg-brand-strong text-white'
          : 'border-border text-muted-foreground hover:text-foreground'}"
        aria-pressed={active === tag}
        onclick={() => (active = tag)}
      >
        {tag || 'All'}
      </button>
    {/each}
    <a href={resolve('/blog/rss.xml')} class="ml-auto text-muted-foreground hover:text-foreground">RSS</a>
  </div>

  <ul class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
    {#each posts as post (post.slug)}
      <li class="rounded-xl border border-border p-4">
        <p class="text-xs text-muted-foreground">
          {post.tags[0]} · <time datetime={post.date}>{formatDate(post.date)}</time>
        </p>
        <h2 class="mt-2 font-semibold tracking-tight">
          <a href={resolve('/blog/[slug]', { slug: post.slug })} class="hover:underline">{post.title}</a>
        </h2>
        <p class="mt-2 text-sm leading-relaxed text-muted-foreground">{post.summary}</p>
      </li>
    {/each}
  </ul>
</div>
