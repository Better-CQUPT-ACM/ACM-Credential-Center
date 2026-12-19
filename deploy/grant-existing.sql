BEGIN;
DO $$
BEGIN
    IF current_database() <> 'acm' THEN
        RAISE EXCEPTION 'Connect to the dedicated acm database first';
    END IF;
END $$;
GRANT CONNECT ON DATABASE acm TO acm_app;
GRANT USAGE, CREATE ON SCHEMA public TO acm_app;
COMMIT;
