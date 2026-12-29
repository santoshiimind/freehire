// The API contract is written in upstream's name. The published reference is this
// deployment's, so the name and domain are swapped as the documents are written.
// Identifiers (enum values, paths, `freehire` in code spans, header names) stay:
// they are what the API really accepts.

const SITE_NAME = 'AI Job Copilot';
const DOMAIN = 'aijobcopilot.in';
const PROSE_KEYS = new Set(['description', 'summary', 'title', 'name']);
const WORD = /(?<![\w./`@-])[Ff]reehire(?![\w`/@-]|\.\w)/g;

export function rebrand(value, key = '') {
  if (Array.isArray(value)) return value.map((v) => rebrand(v, key));
  if (value && typeof value === 'object') {
    return Object.fromEntries(Object.entries(value).map(([k, v]) => [k, rebrand(v, k)]));
  }
  if (typeof value !== 'string') return value;
  // The CLI this deployment ships is `aijobcopilot`.
  const moved = value
    .replaceAll('freehire.me', DOMAIN)
    .replaceAll('`freehire`', '`aijobcopilot`')
    .replaceAll('/hooks/freehire', '/hooks/aijobcopilot')
    // Upstream's author is the contract's example applicant.
    .replace(/^Ilya$/, 'Alex')
    .replace(/^Strelov$/, 'Doe')
    .replaceAll('ilya.dev', 'example.com');
  return PROSE_KEYS.has(key) ? moved.replace(WORD, SITE_NAME) : moved;
}
