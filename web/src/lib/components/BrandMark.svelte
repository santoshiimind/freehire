<script lang="ts">
  // The AI Job Copilot brand mark — the letters AI cut out of a solid circle. `fill="currentColor"`
  // makes it track the theme (dark mark on light, light mark on dark), exactly
  // like the wordmark beside it. Shared by the desktop header (TopBar) and the
  // mobile drawer (HeaderMenu) so the geometry lives in one place. aria-hidden:
  // callers pair it with the visible "AI Job Copilot" text, which names the link. The
  // OG-image copy in server/og/shared.ts is a separately rendered PNG (satori)
  // and intentionally does not route through here.
  //
  // The circle now fills the whole 512 box (it sat inside a 36px margin before, so it read
  // small beside the wordmark) and the letters are centred and larger inside it. When
  // `animated`, a blue dashed ring turns around the circle with a soft ripple; both stop
  // for a visitor who asked for reduced motion.
  let {
    class: cls = 'size-6 shrink-0',
    animated = true,
    ring = '#1D6FE0',
  }: { class?: string; animated?: boolean; ring?: string } = $props();
</script>

<svg
  viewBox="0 0 512 512"
  class={cls}
  style="overflow: visible"
  fill="currentColor"
  aria-hidden="true"
  xmlns="http://www.w3.org/2000/svg"
>
  {#if animated}
    <circle class="ripple" cx="256" cy="256" r="256" fill="none" stroke={ring} stroke-width="16" />
    <circle
      class="orbit"
      cx="256"
      cy="256"
      r="282"
      fill="none"
      stroke={ring}
      stroke-width="24"
      stroke-dasharray="90 60"
      stroke-linecap="round"
    />
  {/if}
  <path
    fill-rule="evenodd"
    clip-rule="evenodd"
    d="M256 0a256 256 0 1 0 0 512a256 256 0 1 0 0-512ZM96 388L180 124H236L320 388H260L244 338H172L156 388ZM186 292H230L208 216ZM356 124H412V388H356Z"
  />
</svg>

<style>
  .orbit {
    transform-origin: 256px 256px;
    animation: brand-orbit 8s linear infinite;
  }
  .ripple {
    transform-origin: 256px 256px;
    animation: brand-ripple 2.6s ease-out infinite;
  }
  @keyframes brand-orbit {
    to {
      transform: rotate(360deg);
    }
  }
  @keyframes brand-ripple {
    from {
      transform: scale(1);
      opacity: 0.5;
    }
    to {
      transform: scale(1.35);
      opacity: 0;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .orbit,
    .ripple {
      animation: none;
    }
    .ripple {
      opacity: 0;
    }
  }
</style>
