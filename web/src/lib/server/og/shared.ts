// Shared primitives for the Open Graph cards (job, company, brand). Pure and
// framework-free so every card speaks one brand vocabulary and cannot drift, and
// so the render smoke tests can exercise them directly.
//
// satori constraint: layout is flexbox only (no CSS grid), and any element with
// more than one child declares `display: flex`.

export const OG_WIDTH = 1200;
export const OG_HEIGHT = 630;

// The AI Job Copilot brand mark ("AI / Job Copilot" cut out of a circle), inlined as a base64
// data-URI so satori embeds it with no network fetch (satori cannot fetch remote
// images). In the brand blue.
const MARK_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">' +
  '<path fill-rule="evenodd" clip-rule="evenodd" d="M256 0a256 256 0 1 0 0 512a256 256 0 1 0 0-512ZM201.1 92.8L242.9 92.8L304.7 288.1L260.3 288.1L248.8 251.1L195.1 251.1L183.3 288.1L139.3 288.1ZM221.8 160.8L205.9 217.1L238.1 217.1ZM331.3 92.8L372.7 92.8L372.7 288.1L331.3 288.1ZM96.2 360.8Q96.2 370.5 91.7 375.7Q87.2 380.8 78.7 380.8Q74.9 380.8 71.7 379.5V369.3Q74.5 371.4 77.9 371.4Q85.4 371.4 85.4 360.4V331.7H96.2ZM122.2 380.8Q113.6 380.8 108.7 376.0Q103.7 371.2 103.7 362.9Q103.7 354.3 108.8 349.5Q114.0 344.7 122.7 344.7Q131.3 344.7 136.2 349.5Q141.0 354.3 141.0 362.3Q141.0 370.9 136.0 375.9Q131.0 380.8 122.2 380.8ZM122.5 352.8Q118.7 352.8 116.6 355.4Q114.5 358.0 114.5 362.8Q114.5 372.7 122.5 372.7Q130.2 372.7 130.2 362.5Q130.2 352.8 122.5 352.8ZM158.7 376.0H158.6V380.0H148.0V328.9H158.6V350.7H158.7Q162.7 344.7 170.0 344.7Q176.6 344.7 180.2 349.2Q183.8 353.8 183.8 361.8Q183.8 370.4 179.6 375.6Q175.4 380.8 168.4 380.8Q162.0 380.8 158.7 376.0ZM158.4 361.4V365.0Q158.4 368.3 160.4 370.5Q162.3 372.7 165.3 372.7Q168.9 372.7 170.9 369.9Q172.9 367.1 172.9 361.9Q172.9 357.6 171.1 355.2Q169.2 352.8 165.8 352.8Q162.6 352.8 160.5 355.2Q158.4 357.6 158.4 361.4ZM245.5 378.3Q240.2 380.8 231.6 380.8Q220.5 380.8 214.2 374.3Q207.8 367.8 207.8 356.9Q207.8 345.3 214.9 338.1Q222.1 330.9 233.5 330.9Q240.6 330.9 245.5 332.7V343.1Q240.6 340.2 234.4 340.2Q227.6 340.2 223.4 344.5Q219.2 348.8 219.2 356.1Q219.2 363.1 223.2 367.3Q227.1 371.4 233.8 371.4Q240.2 371.4 245.5 368.3ZM269.3 380.8Q260.6 380.8 255.7 376.0Q250.8 371.2 250.8 362.9Q250.8 354.3 255.9 349.5Q261.0 344.7 269.7 344.7Q278.3 344.7 283.2 349.5Q288.1 354.3 288.1 362.3Q288.1 370.9 283.1 375.9Q278.0 380.8 269.3 380.8ZM269.5 352.8Q265.8 352.8 263.7 355.4Q261.6 358.0 261.6 362.8Q261.6 372.7 269.6 372.7Q277.3 372.7 277.3 362.5Q277.3 352.8 269.5 352.8ZM305.8 376.0H305.7V395.9H295.0V345.5H305.7V350.7H305.8Q309.7 344.7 316.9 344.7Q323.6 344.7 327.2 349.3Q330.9 353.9 330.9 361.8Q330.9 370.4 326.6 375.6Q322.4 380.8 315.3 380.8Q309.1 380.8 305.8 376.0ZM305.5 361.8V364.6Q305.5 368.2 307.4 370.4Q309.3 372.7 312.3 372.7Q316.0 372.7 318.0 369.9Q320.0 367.1 320.0 361.9Q320.0 352.8 312.9 352.8Q309.6 352.8 307.6 355.3Q305.5 357.8 305.5 361.8ZM343.2 340.0Q340.5 340.0 338.8 338.4Q337.1 336.8 337.1 334.5Q337.1 332.1 338.8 330.6Q340.5 329.1 343.2 329.1Q345.9 329.1 347.6 330.6Q349.3 332.1 349.3 334.5Q349.3 336.9 347.6 338.5Q345.9 340.0 343.2 340.0ZM348.4 380.0H337.8V345.5H348.4ZM368.1 380.0H357.4V328.9H368.1ZM393.5 380.8Q384.8 380.8 379.9 376.0Q375.0 371.2 375.0 362.9Q375.0 354.3 380.1 349.5Q385.2 344.7 393.9 344.7Q402.5 344.7 407.4 349.5Q412.3 354.3 412.3 362.3Q412.3 370.9 407.3 375.9Q402.2 380.8 393.5 380.8ZM393.7 352.8Q390.0 352.8 387.9 355.4Q385.8 358.0 385.8 362.8Q385.8 372.7 393.8 372.7Q401.4 372.7 401.4 362.5Q401.4 352.8 393.7 352.8ZM440.1 379.6Q437.7 380.8 432.9 380.8Q421.7 380.8 421.7 369.2V353.4H416.1V345.5H421.7V338.1L432.3 335.0V345.5H440.1V353.4H432.3V367.3Q432.3 372.7 436.6 372.7Q438.3 372.7 440.1 371.7Z" fill="#0A4E9E"/>' +
  '</svg>';
export const MARK_DATA_URI = `data:image/svg+xml;base64,${Buffer.from(MARK_SVG).toString('base64')}`;

export function esc(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

/** One or two uppercase initials from a name, for the logo fallback tile. */
function monogram(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  const first = words[0];
  if (!first) return '?';
  if (words.length === 1) return first.slice(0, 2).toUpperCase();
  return (first.charAt(0) + (words[1] ?? '').charAt(0)).toUpperCase();
}

/** A logo tile at `size`px: the resolved image, or a monogram tile derived from `name`
 *  when `logo` is null. Radius and monogram font scale with the size (at 72px this
 *  matches the original job-card tile: radius 14, font 30).
 *
 *  `shape` carries the same distinction the design system's Avatar makes: a rounded
 *  `tile` is an entity's mark, a `circle` is a person. A card about a person that
 *  squares them off reads as a company logo. */
export function logoBox(logo: string | null, name: string, size: number, shape: 'tile' | 'circle' = 'tile'): string {
  const radius = shape === 'circle' ? '50%' : `${Math.round(size / 5)}px`;
  if (logo) {
    // satori reads image dimensions from style, not the width/height HTML attributes.
    // A person's avatar is cropped to fill its circle; an entity's mark is fitted
    // inside its tile, because a logo cropped at the edges is a broken logo.
    const fit = shape === 'circle' ? 'cover' : 'contain';
    return `<img src="${esc(logo)}" style="width:${size}px;height:${size}px;border-radius:${radius};object-fit:${fit}" />`;
  }
  const font = Math.round(size * 0.42);
  return (
    `<div style="display:flex;align-items:center;justify-content:center;width:${size}px;height:${size}px;` +
    `border-radius:${radius};background:#f4f4f4;color:#525252;font-size:${font}px;font-weight:700">` +
    `${esc(monogram(name))}</div>`
  );
}

export type Chip = { text: string; muted?: boolean };

export function chipMarkup(chip: Chip): string {
  const style = chip.muted
    ? 'display:flex;align-items:center;color:#a3a3a3;font-size:24px;font-weight:500;padding:8px 4px'
    : 'display:flex;align-items:center;background:#f4f4f4;color:#171717;font-size:24px;font-weight:500;border-radius:999px;padding:9px 18px';
  return `<div style="${style}">${esc(chip.text)}</div>`;
}

/** The shared bottom row: the AI Job Copilot mark + wordmark on the left, the site
 *  domain on the right. Every card closes with this. */
export function brandFooter(): string {
  return `
  <div style="display:flex;align-items:center;justify-content:space-between">
    <div style="display:flex;align-items:center;gap:14px">
      <img src="${MARK_DATA_URI}" style="width:34px;height:34px" />
      <div style="display:flex;font-size:30px;font-weight:700;letter-spacing:-0.03em">AI Job Copilot</div>
    </div>
    <div style="display:flex;font-size:22px;color:#a3a3a3">aijobcopilot.in</div>
  </div>`;
}
