-- Where an account first signed in from, as the two-letter country Cloudflare reports in
-- CF-IPCountry. Nullable: NULL means "not recorded yet" (accounts that predate this column
-- fill in at their next sign-in). Written once, never overwritten; shown only to admins.
ALTER TABLE users ADD COLUMN IF NOT EXISTS signup_country text;
