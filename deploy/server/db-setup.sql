-- Creates the PayLanggan database and its accounts. Run by setup.sh as the
-- postgres superuser, connected to the "postgres" database, with:
--   psql -X -v ON_ERROR_STOP=1 -v dbname=... -v owner=... -v owner_password=...
--        -v tenant=... -v tenant_password=... (identity, resolver, worker, platform likewise)
-- Safe to run again: existing roles get the password from the env file.
--
-- The owner account owns the tables and runs migrations. It is not a
-- superuser and cannot create roles, but it has BYPASSRLS: most tables use
-- FORCE ROW LEVEL SECURITY, and migrations that touch rows (54 checks this
-- with row_security=off) must see every business. Only migrate logs in as it;
-- the API and worker use the RLS logins.
-- The five NOLOGIN group roles the migrations grant to (paylanggan_tenant, ...)
-- are created here first, so the CREATE ROLE in migration 51 is skipped. Each
-- runtime login is NOINHERIT and NOBYPASSRLS, and is a member of exactly one
-- group role.

\set ON_ERROR_STOP on

SELECT format('CREATE ROLE %I NOLOGIN NOBYPASSRLS', r)
FROM unnest(ARRAY['paylanggan_tenant', 'paylanggan_identity', 'paylanggan_resolver', 'paylanggan_worker', 'paylanggan_platform']) AS r
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = r)
\gexec

SELECT format('CREATE ROLE %I LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE BYPASSRLS', :'owner')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'owner')
\gexec
ALTER ROLE :"owner" WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE BYPASSRLS PASSWORD :'owner_password';

SELECT format('CREATE DATABASE %I OWNER %I ENCODING %L TEMPLATE template0', :'dbname', :'owner', 'UTF8')
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = :'dbname')
\gexec
REVOKE ALL ON DATABASE :"dbname" FROM PUBLIC;
GRANT CONNECT, TEMPORARY ON DATABASE :"dbname" TO :"owner";

-- Runtime logins: login name, password, group role.
SELECT format('CREATE ROLE %I LOGIN NOINHERIT NOBYPASSRLS', login)
FROM (VALUES (:'tenant'), (:'identity'), (:'resolver'), (:'worker'), (:'platform')) AS v(login)
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = login)
\gexec
ALTER ROLE :"tenant" WITH LOGIN NOINHERIT NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS PASSWORD :'tenant_password';
ALTER ROLE :"identity" WITH LOGIN NOINHERIT NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS PASSWORD :'identity_password';
ALTER ROLE :"resolver" WITH LOGIN NOINHERIT NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS PASSWORD :'resolver_password';
ALTER ROLE :"worker" WITH LOGIN NOINHERIT NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS PASSWORD :'worker_password';
ALTER ROLE :"platform" WITH LOGIN NOINHERIT NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS PASSWORD :'platform_password';
GRANT paylanggan_tenant TO :"tenant";
GRANT paylanggan_identity TO :"identity";
GRANT paylanggan_resolver TO :"resolver";
GRANT paylanggan_worker TO :"worker";
GRANT paylanggan_platform TO :"platform";
GRANT CONNECT ON DATABASE :"dbname" TO :"tenant", :"identity", :"resolver", :"worker", :"platform";
