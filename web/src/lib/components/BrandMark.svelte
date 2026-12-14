<script lang="ts">
  // The AI Job Copilot brand mark — the letters AI cut out of a solid circle. `fill="currentColor"`
  // makes it track the theme (dark mark on light, light mark on dark), exactly
  // like the wordmark beside it. Shared by the desktop header (TopBar) and the
  // mobile drawer (HeaderMenu) so the geometry lives in one place. aria-hidden:
  // callers pair it with the visible "AI Job Copilot" text, which names the link. The
  // OG-image copy in server/og/shared.ts is a separately rendered PNG (satori)
  // and intentionally does not route through here.
  let { class: cls = 'size-6 shrink-0' }: { class?: string } = $props();
</script>

<svg viewBox="0 0 512 512" class={cls} fill="currentColor" aria-hidden="true" xmlns="http://www.w3.org/2000/svg">
  <path
    fill-rule="evenodd"
    clip-rule="evenodd"
    d="M256 36a220 220 0 1 0 0 440a220 220 0 1 0 0-440ZM108 372L188 140H238L318 372H262L247 330H179L164 372ZM193 288H233L213 222ZM346 140H398V372H346Z"
  />
</svg>
