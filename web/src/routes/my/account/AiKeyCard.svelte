<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from '#lib/api.js';
  import { ApiError } from '#lib/api-core.js';
  import type { AiKeyState } from '#lib/api-methods/account.js';
  import { locale } from '#lib/i18n/currentLocale.svelte.js';
  import { t } from '#lib/i18n/t.js';
  import { Button, Input } from '#lib/ui/index.js';
  import { aiKeyMessages as messages } from './aiKeyMessages';

  // Bring-your-own-key: the account's own OpenAI-compatible endpoint. The key is write-only —
  // after saving, the page only ever knows its last four characters. Saving makes one real
  // request to the endpoint first, so a wrong key or model is reported here, not on the first
  // CV upload.

  const s = $derived(t(messages, locale()));

  const PRESETS = [
    { id: 'openai', label: 'OpenAI', base_url: 'https://api.openai.com/v1', model: 'gpt-5-nano' },
    { id: 'deepseek', label: 'DeepSeek', base_url: 'https://api.deepseek.com/v1', model: 'deepseek-chat' },
    {
      id: 'gemini',
      label: 'Google Gemini',
      base_url: 'https://generativelanguage.googleapis.com/v1beta/openai',
      model: 'gemini-flash-lite-latest',
    },
    { id: 'groq', label: 'Groq', base_url: 'https://api.groq.com/openai/v1', model: 'llama-3.3-70b-versatile' },
    { id: 'custom', label: '', base_url: '', model: '' },
  ] as const;

  let keyState = $state<AiKeyState | null>(null);
  let loadFailed = $state(false);
  let editing = $state(false);
  let baseUrl = $state('');
  let model = $state('');
  let apiKey = $state('');
  let saving = $state(false);
  let error = $state<string | null>(null);
  let saved = $state(false);

  async function load() {
    try {
      keyState = await api.aiKey();
      baseUrl = keyState.base_url ?? '';
      model = keyState.model ?? '';
      editing = !keyState.configured;
    } catch {
      loadFailed = true;
    }
  }
  onMount(load);

  function preset(id: string) {
    const p = PRESETS.find((x) => x.id === id);
    if (!p || id === 'custom') return;
    baseUrl = p.base_url;
    model = p.model;
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    saving = true;
    error = null;
    saved = false;
    try {
      keyState = await api.saveAiKey({ base_url: baseUrl, model, api_key: apiKey });
      apiKey = '';
      editing = false;
      saved = true;
    } catch (e) {
      error = e instanceof ApiError && e.status === 400 ? e.message : s.genericError;
    } finally {
      saving = false;
    }
  }

  async function remove() {
    saving = true;
    error = null;
    try {
      await api.deleteAiKey();
      await load();
      saved = false;
    } catch {
      error = s.genericError;
    } finally {
      saving = false;
    }
  }
</script>

{#if keyState?.available || keyState?.required}
  <section class="mb-8 rounded-lg border border-border p-4">
    <h2 class="mb-1 text-sm font-semibold">{s.heading}</h2>
    <p class="mb-4 max-w-prose text-sm text-muted-foreground">
      {keyState?.required ? s.requiredIntro : s.optionalIntro}
    </p>

    {#if !keyState?.available}
      <p class="text-sm text-muted-foreground">{s.unavailable}</p>
    {:else if keyState.configured && !editing}
      <p class="text-sm">
        <span class="font-medium">{keyState.model}</span>
        <span class="text-muted-foreground"> · {keyState.base_url} · {s.keyEnding} {keyState.key_hint}</span>
      </p>
      {#if saved}<p role="status" class="mt-2 text-sm text-muted-foreground">{s.saved}</p>{/if}
      <div class="mt-4 flex flex-wrap gap-2">
        <Button variant="outline" onclick={() => (editing = true)}>{s.change}</Button>
        <Button variant="outline" disabled={saving} onclick={remove}>{s.remove}</Button>
      </div>
    {:else}
      <form class="grid max-w-xl gap-3" onsubmit={save}>
        <label class="grid gap-1 text-sm">
          <span class="font-medium">{s.providerLabel}</span>
          <select
            class="h-9 rounded-md border border-border bg-background px-2 text-sm"
            onchange={(e) => preset(e.currentTarget.value)}
          >
            <option value="">{s.providerPlaceholder}</option>
            {#each PRESETS as p (p.id)}
              <option value={p.id}>{p.id === 'custom' ? s.providerCustom : p.label}</option>
            {/each}
          </select>
        </label>
        <label class="grid gap-1 text-sm">
          <span class="font-medium">{s.baseUrlLabel}</span>
          <Input type="url" bind:value={baseUrl} required placeholder="https://api.openai.com/v1" autocomplete="off" />
        </label>
        <label class="grid gap-1 text-sm">
          <span class="font-medium">{s.modelLabel}</span>
          <Input type="text" bind:value={model} required placeholder="gpt-5-nano" autocomplete="off" />
        </label>
        <label class="grid gap-1 text-sm">
          <span class="font-medium">{s.keyLabel}</span>
          <Input
            type="password"
            bind:value={apiKey}
            required={!keyState.configured}
            placeholder={keyState.configured ? s.keyKeepPlaceholder : 'sk-…'}
            autocomplete="off"
          />
        </label>
        <p class="text-xs text-muted-foreground">{s.privacyNote}</p>
        {#if error}<p role="alert" class="text-sm text-destructive">{error}</p>{/if}
        <div class="flex flex-wrap gap-2">
          <Button type="submit" disabled={saving}>{saving ? s.verifying : s.save}</Button>
          {#if keyState.configured}
            <Button
              type="button"
              variant="outline"
              disabled={saving}
              onclick={() => {
                editing = false;
                error = null;
              }}>{s.cancel}</Button
            >
          {/if}
        </div>
      </form>
    {/if}
  </section>
{:else if loadFailed}
  <p class="mb-8 text-sm text-muted-foreground">{s.genericError}</p>
{/if}
