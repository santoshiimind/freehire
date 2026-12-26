import { API_INTERNAL_URL } from '$app/env/private';
import { serverApi } from '#lib/server/api.js';
import { PROMO_COOKIE } from '#lib/referral.js';
import type { PageServerLoad } from './$types';

// The plan matrix is loaded on the SERVER so the comparison is in the HTML a crawler sees.
// A pricing page whose numbers arrive by a later fetch is a pricing page search engines
// index as empty.
//
// The numbers themselves come from the backend rather than living in this file. Writing
// "3 analyses a day" into the markup would make a second source of truth about what a plan
// gives, and it would drift the first time the real limit moved — silently, and in the one
// place a customer can hold us to.
export const load: PageServerLoad = async ({ fetch, cookies }) => {
  // A code that arrived in a link, so somebody who clicked an offer does not have to retype
  // what they just clicked. Only a prefill: nothing is redeemed until the buy button is
  // pressed, and the server validates it whatever this hands the field.
  const promo = cookies.get(PROMO_COOKIE) ?? '';

  // Razorpay checkout settings (public: the key id, never the secret). Null when unreachable.
  const razorpay = await fetch(`${API_INTERNAL_URL ?? ''}/api/v1/razorpay/config`)
    .then((r) => (r.ok ? r.json() : null))
    .then(
      (j) =>
        (j?.data as { enabled: boolean; key_id?: string; monthly_paise: number; annual_paise: number } | undefined) ??
        null,
    )
    .catch(() => null);

  try {
    return { plans: await serverApi(fetch).plans(), promo, razorpay };
  } catch {
    // The page still renders: the comparison is the point, and a missing price is better
    // than a stale one. The buy buttons simply do not appear.
    return { plans: null, promo, razorpay };
  }
};
