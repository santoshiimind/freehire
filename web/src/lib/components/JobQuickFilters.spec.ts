import { fireEvent, render, screen } from '@testing-library/svelte';
import { describe, expect, it, vi } from 'vitest';
import { FilterStore } from '#lib/filters.js';
import JobQuickFilters from './JobQuickFilters.svelte';

vi.mock('$app/env', () => ({ browser: false, PUBLIC_OPEN_WITHIN: '' }));
vi.mock('$app/state', () => ({
  page: { data: { locale: 'en' }, url: new URL('http://localhost/jobs'), state: {} },
}));
vi.mock('$app/paths', () => ({ resolve: (p: string) => p, base: '', assets: '' }));
vi.mock('$app/navigation', () => ({ afterNavigate() {}, goto: vi.fn(), replaceState: vi.fn() }));

describe('JobQuickFilters', () => {
  it('toggles the remote chip on and off through the shared filter store', async () => {
    const store = new FilterStore();
    render(JobQuickFilters, { filters: store });
    const chip = screen.getByRole('button', { name: 'Remote' });
    expect(chip.getAttribute('aria-pressed')).toBe('false');
    await fireEvent.click(chip);
    expect(store.facet('work_mode').include).toContain('remote');
    expect(screen.getByRole('button', { name: 'Remote' }).getAttribute('aria-pressed')).toBe('true');
    await fireEvent.click(screen.getByRole('button', { name: 'Remote' }));
    expect(store.facet('work_mode').include).not.toContain('remote');
  });

  it('sets and clears the one-day posted bound', async () => {
    const store = new FilterStore();
    render(JobQuickFilters, { filters: store });
    await fireEvent.click(screen.getByRole('button', { name: 'Posted today' }));
    expect(store.value.postedWithinDays).toBe(1);
    await fireEvent.click(screen.getByRole('button', { name: 'Posted today' }));
    expect(store.value.postedWithinDays).toBeNull();
  });
});
