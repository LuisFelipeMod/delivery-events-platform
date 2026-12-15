-- Also run when Compose reuses an existing orders volume.
SELECT 'CREATE ROLE tracking LOGIN PASSWORD ''tracking'''
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname='tracking') \gexec
SELECT 'CREATE DATABASE tracking OWNER tracking'
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname='tracking') \gexec
