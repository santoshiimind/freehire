-- An admin account has every feature: it holds the Ultra plan for as long as it is an admin.
--
-- The plan is read in Go (plan.TierOf) and in many SQL queries (digests, lifecycle mail, the
-- admin counts), all of them from users.ultra_until. That column is generated from the three
-- origins' columns, so the one place every reader agrees on is ultra_until_granted: the origin
-- for plans given by hand. A trigger writes it, rather than a role check in each reader, so the
-- grant is also visible as data (the admin user detail shows "Ultra until") and no query can
-- disagree with it.
--
-- The grant is the sentinel below, far enough out to behave as "for good" while staying an
-- ordinary timestamp: an infinite one would break every reader that formats or compares it. It
-- only ever raises ultra_until_granted, so a longer manual grant is kept. Demoting an admin
-- removes the grant only when it is exactly the sentinel, so a deliberate manual grant of
-- another date survives, and nothing here ever touches the Stripe or RevenueCat origins.
--
-- UPDATE OF role is the performance story: users is written constantly and nearly none of those
-- writes name role, so the engine skips this trigger unless the statement's SET list does.
CREATE OR REPLACE FUNCTION public.users_admin_implies_ultra() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    sentinel CONSTANT timestamptz := '2099-12-31 00:00:00+00';
BEGIN
    IF NEW.role = 'admin' THEN
        NEW.ultra_until_granted := GREATEST(NEW.ultra_until_granted, sentinel);
    ELSIF TG_OP = 'UPDATE' AND OLD.role = 'admin' AND NEW.ultra_until_granted = sentinel THEN
        NEW.ultra_until_granted := NULL;
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS users_admin_implies_ultra ON users;
CREATE TRIGGER users_admin_implies_ultra
    BEFORE INSERT OR UPDATE OF role ON users
    FOR EACH ROW EXECUTE FUNCTION public.users_admin_implies_ultra();

-- Admins that exist today: the trigger only fires on a role write.
UPDATE users
SET ultra_until_granted = GREATEST(ultra_until_granted, '2099-12-31 00:00:00+00'::timestamptz)
WHERE role = 'admin';
