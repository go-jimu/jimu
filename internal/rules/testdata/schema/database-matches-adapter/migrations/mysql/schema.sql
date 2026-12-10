-- want "migrations/mysql/schema.sql sits in migrations/mysql, and the service runs on PostgreSQL.*Move the directory to migrations/postgresql"
-- Owner: database
CREATE TABLE legacy (id varchar(36) NOT NULL);
