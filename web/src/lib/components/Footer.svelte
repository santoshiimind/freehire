<script lang="ts">
  import { PUBLIC_MATCHES } from '$app/env/public';
  import { resolve } from '$app/paths';
  import { reopen } from '#lib/consent.svelte.js';
  import { matchesEnabled } from '#lib/features.js';
  import { POPULAR_COLLECTIONS } from '#lib/popularCollections.js';
  import { SOCIAL_LINKS } from '#lib/socialLinks.js';
  import { MATCHES_LINK } from '#lib/siteNav.js';
  import { ProviderIcon } from '#lib/ui/index.js';
  import BrandMark from './BrandMark.svelte';
  import { ArrowRight } from '@lucide/svelte';

  const matchesLinks = matchesEnabled({ PUBLIC_MATCHES })
    ? [{ label: MATCHES_LINK.label, href: resolve(MATCHES_LINK.href) }]
    : [];

  // Grouped navigation over existing routes only — kept deliberately small so the
  // footer stays uncluttered. Internal links go through resolve() (base-path safe),
  // mirroring the header.
  const groups = [
    {
      title: 'Product',
      links: [
        { label: 'Jobs', href: resolve('/jobs') },
        ...matchesLinks,
        { label: 'Companies', href: resolve('/companies') },
        { label: 'Collections', href: resolve('/collections') },
        { label: 'Talent Network', href: resolve('/talent') },
        { label: 'Jobs by role', href: resolve('/roles') },
        { label: 'Pricing', href: resolve('/pricing') },
        // The glossary's only link from the app — the chip's reveal opens on
        // interaction and the sitemap is for crawlers, so this is the one path a
        // reader browsing the site can follow to it.
        { label: 'Skills glossary', href: resolve('/skills') },
        { label: 'Dictionary', href: resolve('/dictionary') },
        { label: 'Recruiters', href: resolve('/recruiters') },
      ],
    },
    {
      title: 'Features',
      links: [
        { label: 'Advanced search', href: resolve('/features/advanced-search') },
        { label: 'Job matches', href: resolve('/features/matches') },
        { label: 'Browser extension', href: resolve('/features/extension') },
        { label: 'Inbox', href: resolve('/features/inbox') },
        { label: 'CV tailoring', href: resolve('/features/tailor') },
        { label: 'Recruiter contacts', href: resolve('/features/recruiter-contacts') },
        { label: 'Application tracking', href: resolve('/features/tracking') },
        { label: 'Notifications', href: resolve('/features/notifications') },
        { label: 'Referrals', href: resolve('/features/referrals') },
        { label: 'Interview buddies', href: resolve('/features/interview-buddies') },
        { label: 'Ghost jobs', href: resolve('/features/ghost-jobs') },
      ],
    },
    {
      title: 'Resources',
      links: [
        { label: 'How it works', href: resolve('/how-it-works') },
        { label: 'Discussions', href: resolve('/discussions') },
        { label: 'Blog', href: resolve('/blog') },
        { label: 'Insights', href: resolve('/insights') },
        { label: 'Compare hiring demand', href: resolve('/insights/compare') },
        { label: 'Salaries', href: resolve('/salaries') },
        { label: 'Salary analytics', href: resolve('/analytics') },
        { label: 'Hiring signal', href: resolve('/insights/companies') },
        { label: 'Trends', href: resolve('/trends') },
        { label: 'For AI agents', href: resolve('/agents') },
        { label: 'MCP', href: resolve('/mcp') },
        { label: 'CLI', href: resolve('/cli') },
        { label: 'API docs', href: resolve('/docs/api') },
        { label: 'Jobs API', href: resolve('/jobs-api') },
      ],
    },
    {
      title: 'Company',
      links: [
        { label: 'About', href: resolve('/about') },
        { label: 'Open', href: resolve('/open') },
        { label: 'For companies', href: resolve('/for-companies') },
        { label: 'Submit a job', href: resolve('/submit') },
        // Next to Status rather than under Resources: the two answer neighbouring
        // questions — where the jobs come from, and whether we are still reading them.
        { label: 'Sources', href: resolve('/sources') },
        { label: 'Status', href: resolve('/status') },
        { label: 'Support', href: resolve('/support') },
        { label: 'Privacy', href: resolve('/privacy') },
        { label: 'Terms', href: resolve('/terms') },
        { label: 'Job removal', href: resolve('/job-removal') },
      ],
    },
  ];

  // External profiles: open in a new tab, each rendered with its ProviderIcon brand
  // mark. All follow the muted text colour (so they match and hover works). Shared
  // with the /signin brand panel — see #lib/socialLinks.

  // A strip below the four groups rather than a fifth column: the grid is
  // sm:grid-cols-4, and ten links would not fit one anyway. Kept out of `groups`
  // because these are collection landing pages, not site navigation — and because
  // it is the one place every page links them from (see #lib/popularCollections).
  const popular = POPULAR_COLLECTIONS;

  const year = new Date().getFullYear();

  const compactLinks = [
    { label: 'Jobs', href: resolve('/jobs') },
    ...matchesLinks,
    { label: 'Pricing', href: resolve('/pricing') },
    { label: 'Jobs API', href: resolve('/jobs-api') },
    { label: 'Support', href: resolve('/support') },
    { label: 'Status', href: resolve('/status') },
    { label: 'Privacy', href: resolve('/privacy') },
    { label: 'Terms', href: resolve('/terms') },
  ];

  // Compact: the account shell (/my/*) is an app-like surface with its own sidebar
  // nav, so the four link columns, the popular-collections strip and the Product
  // Hunt badge below give way to a short list of essential site links and the
  // bottom bar (copyright, cookie settings, social links, open-source note).
  // Full-bleed account routes (/my/assistant/*, /tailor/*) render no
  // footer at all, compact or otherwise — see routes/+layout.svelte's hideFooter.
  let { compact = false }: { compact?: boolean } = $props();
</script>

<footer class="relative overflow-hidden border-t border-white/15 bg-brand-strong text-white/70">
  <!-- A darker wash over the brand blue so the footer reads a step deeper than the hero. -->
  <div class="relative z-10 bg-black/25">
    {#if !compact}
      <!-- A prompt above the links: the footer is where a reader who has scrolled the whole
         page ends up, so it offers the one next step. Full footer only; the account pages'
         compact footer stays a plain strip. -->
      <div class="mx-auto max-w-7xl px-4 pt-10 sm:pt-14">
        <div
          class="flex flex-col gap-4 rounded-xl border border-white/10 bg-white/10 p-5 sm:flex-row sm:items-center sm:justify-between"
        >
          <div>
            <p class="text-base font-semibold text-white">Ready to find your next job?</p>
            <p class="mt-0.5 text-sm text-white/65">Upload your CV and see which openings match.</p>
          </div>
          <a
            href={resolve('/onboarding')}
            class="inline-flex shrink-0 items-center justify-center gap-1.5 rounded-lg bg-[#1D6FE0] px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-[#2B7CF0]"
          >
            Upload your CV
            <ArrowRight class="size-4" aria-hidden="true" />
          </a>
        </div>
      </div>
      <div class="mx-auto max-w-7xl px-4 py-10 sm:py-14">
        <!-- Brand row: who this is, in one line, before the link columns. -->
        <div class="mb-8 flex items-center gap-3 border-b border-white/10 pb-8 sm:mb-10 sm:pb-10">
          <BrandMark class="size-8 shrink-0 text-white" ring="rgba(255,255,255,0.7)" />
          <div>
            <p class="text-base font-semibold tracking-tight text-white">AI Job Copilot</p>
            <p class="text-sm text-white/60">Jobs from company career pages, matched to your CV.</p>
          </div>
        </div>

        <div class="grid grid-cols-2 gap-x-6 gap-y-9 sm:grid-cols-4 sm:gap-8">
          <!-- Navigation groups. Each is a named landmark (aria-label) so screen readers
             get a title without adding headings to the page outline. -->
          {#each groups as group (group.title)}
            <nav class="flex flex-col gap-3" aria-label={group.title}>
              <p class="text-xs font-semibold uppercase tracking-wider text-white">
                {group.title}
              </p>
              <ul class="flex flex-col gap-2.5">
                {#each group.links as link (link.href)}
                  <li>
                    <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- internal route already passed through resolve() when building `groups`; the linter can't trace it via the variable -->
                    <a href={link.href} class="text-sm text-white/60 transition-colors hover:text-white">
                      {link.label}
                    </a>
                  </li>
                {/each}
              </ul>
            </nav>
          {/each}
        </div>

        <!-- Popular collections. Real <a href> in the server-rendered HTML: crawlers
           discover links by parsing markup, and these landing pages had none from the
           homepage at all. -->
        <nav class="mt-10 border-t border-white/10 pt-8" aria-label="Popular collections">
          <p class="text-xs font-semibold uppercase tracking-wider text-white">Popular</p>
          <ul class="mt-4 flex flex-wrap gap-2">
            {#each popular as collection (collection.slug)}
              <li>
                <a
                  href={resolve('/collections/[slug]', { slug: collection.slug })}
                  class="inline-block rounded-full border border-white/15 bg-white/10 px-3 py-1 text-xs text-white/80 transition-colors hover:border-white/40 hover:text-white"
                >
                  {collection.title}
                </a>
              </li>
            {/each}
          </ul>
        </nav>
      </div>
    {/if}

    {#if compact}
      <nav class="mx-auto max-w-7xl px-4 pt-4" aria-label="Essential links">
        <ul class="flex flex-wrap gap-x-5 gap-y-1">
          {#each compactLinks as link (link.href)}
            <li>
              <!-- eslint-disable svelte/no-navigation-without-resolve -- internal route already passed through resolve() in compactLinks -->
              <a
                href={link.href}
                class="inline-flex min-h-8 items-center rounded-sm text-xs text-white/60 transition-colors hover:text-white focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              >
                {link.label}
              </a><!-- eslint-enable svelte/no-navigation-without-resolve -->
            </li>
          {/each}
        </ul>
      </nav>
    {/if}

    <!-- Bottom bar: copyright + social links on the left, open-source note on the
       right. Split off by its own top border only when it follows the link
       groups above — compact, the footer's own top border already does that job. -->
    <div class={compact ? undefined : 'border-t border-white/10'}>
      <div
        class="mx-auto flex max-w-7xl flex-col gap-3 px-4 py-4 text-xs text-white/45 sm:flex-row sm:items-center sm:justify-between sm:gap-1"
      >
        <div class="flex items-center gap-4">
          <p>© {year} AI Job Copilot</p>
          <!-- Re-opens the consent banner so a prior cookie choice can be changed —
             withdrawal as easy as granting (GDPR). -->
          <button type="button" onclick={reopen} class="text-white/45 transition-colors hover:text-white">
            Cookie settings
          </button>
          <div class="flex items-center gap-3">
            {#each SOCIAL_LINKS as social (social.provider)}
              <!-- eslint-disable svelte/no-navigation-without-resolve -- external profile URL opened in a new tab; not an internal route -->
              <a
                href={social.href}
                target="_blank"
                rel="noopener noreferrer"
                aria-label={social.label}
                class="text-white/45 transition-colors hover:text-white"
              >
                <ProviderIcon provider={social.provider} />
              </a><!-- eslint-enable svelte/no-navigation-without-resolve -->
            {/each}
          </div>
        </div>
      </div>
    </div>
  </div>
</footer>
