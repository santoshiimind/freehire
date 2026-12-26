import {
  BarChart3,
  Brain,
  Briefcase,
  Bug,
  Building2,
  Code,
  Database,
  Megaphone,
  Palette,
  ShieldCheck,
} from '@lucide/svelte';
import type { Component } from 'svelte';

// The icon and tint for a "Browse by role" tile, picked from the role's label. A label
// with no keyword here still gets the neutral briefcase, so a new category never breaks
// the row. Colours are fixed pairs (soft background, strong glyph) with dark variants.
type Tile = { icon: Component; tint: string };

const RULES: [RegExp, Tile][] = [
  [/secur/i, { icon: ShieldCheck, tint: 'bg-red-100 text-red-700 dark:bg-red-950 dark:text-red-300' }],
  [/\bqa\b|test|quality/i, { icon: Bug, tint: 'bg-amber-100 text-amber-700 dark:bg-amber-950 dark:text-amber-300' }],
  [/\bai\b|machine|ml\b/i, { icon: Brain, tint: 'bg-pink-100 text-pink-700 dark:bg-pink-950 dark:text-pink-300' }],
  [
    /data|analyt/i,
    { icon: Database, tint: 'bg-emerald-100 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300' },
  ],
  [/architect/i, { icon: Building2, tint: 'bg-violet-100 text-violet-700 dark:bg-violet-950 dark:text-violet-300' }],
  [/design|ux/i, { icon: Palette, tint: 'bg-fuchsia-100 text-fuchsia-700 dark:bg-fuchsia-950 dark:text-fuchsia-300' }],
  [
    /market|sales|growth/i,
    { icon: Megaphone, tint: 'bg-orange-100 text-orange-700 dark:bg-orange-950 dark:text-orange-300' },
  ],
  [
    /finance|account|operat/i,
    { icon: BarChart3, tint: 'bg-teal-100 text-teal-700 dark:bg-teal-950 dark:text-teal-300' },
  ],
  [
    /engineer|software|develop|devops|backend|frontend/i,
    { icon: Code, tint: 'bg-blue-100 text-blue-700 dark:bg-blue-950 dark:text-blue-300' },
  ],
];

const FALLBACK: Tile = { icon: Briefcase, tint: 'bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-300' };

export function roleTile(label: string): Tile {
  return RULES.find(([re]) => re.test(label))?.[1] ?? FALLBACK;
}
