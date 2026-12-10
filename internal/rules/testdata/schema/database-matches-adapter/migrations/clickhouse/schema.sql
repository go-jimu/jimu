-- allowed: a store beside the service's database, which no transaction adapter runs
CREATE TABLE visit (at DateTime) ENGINE = MergeTree ORDER BY at;
