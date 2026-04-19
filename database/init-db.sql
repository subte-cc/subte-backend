CREATE TABLE "users" (
  "id" UUID PRIMARY KEY DEFAULT (gen_random_uuid()),
  "email" varchar(255) UNIQUE NOT NULL,
  "password" varchar(255) NOT NULL,
  "invite_code" varchar(255),
  "status" integer DEFAULT 0,
  "verification_token" varchar(32),
  "last_login" TIMESTAMP,
  "created_at" TIMESTAMP DEFAULT (CURRENT_TIMESTAMP),
  "updated_at" TIMESTAMP
);

CREATE TABLE "domains" (
  "id" SERIAL PRIMARY KEY,
  "user_id" UUID NOT NULL,
  "subdomain" varchar(255) UNIQUE NOT NULL,
  "ip" inet NOT NULL,
  "status" integer DEFAULT 0,
  "created_at" TIMESTAMP DEFAULT (CURRENT_TIMESTAMP),
  "updated_at" TIMESTAMP
);

CREATE TABLE "updates" (
  "id" SERIAL PRIMARY KEY,
  "domain_id" integer NOT NULL,
  "new_ip" inet NOT NULL,
  "status" integer DEFAULT 0,
  "created_at" TIMESTAMP DEFAULT (CURRENT_TIMESTAMP),
  "updated_at" TIMESTAMP
);

CREATE TABLE "api_keys" (
  "id" UUID PRIMARY KEY DEFAULT (gen_random_uuid()),
  "user_id" UUID NOT NULL,
  "key_hash" TEXT UNIQUE NOT NULL,
  "status" integer DEFAULT 0,
  "expires_at" TIMESTAMP,
  "created_at" TIMESTAMP DEFAULT (CURRENT_TIMESTAMP),
  "last_used_at" TIMESTAMP
);

ALTER TABLE "api_keys" ADD FOREIGN KEY ("user_id") REFERENCES "users" ("id") DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE "domains" ADD FOREIGN KEY ("user_id") REFERENCES "users" ("id") DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE "updates" ADD FOREIGN KEY ("domain_id") REFERENCES "domains" ("id") ON DELETE CASCADE DEFERRABLE INITIALLY IMMEDIATE;

-- Awfull scheme for powerdns
CREATE SCHEMA pdns;

CREATE TABLE pdns.domains (
  id                    SERIAL PRIMARY KEY,
  name                  VARCHAR(255) NOT NULL,
  master                VARCHAR(128) DEFAULT NULL,
  last_check            INT DEFAULT NULL,
  type                  VARCHAR(6) NOT NULL,
  notified_serial       INT DEFAULT NULL,
  account               VARCHAR(40) DEFAULT NULL
);
CREATE UNIQUE INDEX name_index ON pdns.domains(name);

CREATE TABLE pdns.records (
  id                    BIGSERIAL PRIMARY KEY,
  domain_id             INT DEFAULT NULL,
  name                  VARCHAR(255) DEFAULT NULL,
  type                  VARCHAR(10) DEFAULT NULL,
  content               VARCHAR(65535) DEFAULT NULL,
  ttl                   INT DEFAULT NULL,
  prio                  INT DEFAULT NULL,
  disabled              BOOL DEFAULT 'f',
  ordername             VARCHAR(255),
  auth                  BOOL DEFAULT 't'
);
CREATE INDEX rec_name_index ON pdns.records(name);
CREATE INDEX nametype_index ON pdns.records(name,type);
CREATE INDEX domain_id_index ON pdns.records(domain_id);

CREATE TABLE pdns.supermasters (
  ip                    INET NOT NULL,
  nameserver            VARCHAR(255) NOT NULL,
  account               VARCHAR(40) NOT NULL,
  PRIMARY KEY(ip, nameserver)
);

CREATE TABLE pdns.comments (
  id                    SERIAL PRIMARY KEY,
  domain_id             INT NOT NULL,
  name                  VARCHAR(255) NOT NULL,
  type                  VARCHAR(10) NOT NULL,
  modified_at           INT NOT NULL,
  account               VARCHAR(40) DEFAULT NULL,
  comment               VARCHAR(65535) NOT NULL
);
CREATE INDEX comments_domain_id_idx ON pdns.comments (domain_id);
CREATE INDEX comments_name_type_idx ON pdns.comments (name, type);
CREATE INDEX comments_order_idx ON pdns.comments (domain_id, modified_at);

CREATE TABLE pdns.domainmetadata (
  id                    SERIAL PRIMARY KEY,
  domain_id             INT REFERENCES pdns.domains(id) ON DELETE CASCADE,
  kind                  VARCHAR(32),
  content               TEXT
);
CREATE INDEX domainmetaidindex ON pdns.domainmetadata(domain_id);

CREATE TABLE pdns.cryptokeys (
  id                    SERIAL PRIMARY KEY,
  domain_id             INT REFERENCES pdns.domains(id) ON DELETE CASCADE,
  flags                 INT NOT NULL,
  active                BOOL,
  published             BOOL DEFAULT TRUE,
  content               TEXT
);
CREATE INDEX domainidindex ON pdns.cryptokeys(domain_id);

CREATE TABLE pdns.tsigkeys (
  id                    SERIAL PRIMARY KEY,
  name                  VARCHAR(255),
  algorithm             VARCHAR(50),
  secret                VARCHAR(255)
);
CREATE UNIQUE INDEX namealgoindex ON pdns.tsigkeys(name, algorithm);

-- Insert root domain for subte.cc
INSERT INTO pdns.domains (name, type) VALUES ('subte.cc', 'NATIVE');

-- Insert SOA and NS records for subte.cc
INSERT INTO pdns.records (domain_id, name, type, content, ttl, prio, disabled, auth)
VALUES 
  (1, 'subte.cc', 'SOA', 'ns1.subte.cc hostmaster.subte.cc 1 10800 3600 604800 3600', 3600, 0, false, true),
  (1, 'subte.cc', 'NS', 'ns1.subte.cc', 3600, 0, false, true);

-- Triggers on domains table to sync with pdns.records
CREATE OR REPLACE FUNCTION sync_pdns_record()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        INSERT INTO pdns.records (domain_id, name, type, content, ttl, prio, disabled, auth)
        VALUES (1, NEW.subdomain || '.subte.cc', 'A', host(NEW.ip), 60, 0, false, true);
        RETURN NEW;
    ELSIF TG_OP = 'UPDATE' THEN
        UPDATE pdns.records 
        SET content = host(NEW.ip)
        WHERE name = NEW.subdomain || '.subte.cc' AND type = 'A';
        RETURN NEW;
    ELSIF TG_OP = 'DELETE' THEN
        DELETE FROM pdns.records 
        WHERE name = OLD.subdomain || '.subte.cc' AND type = 'A';
        RETURN OLD;
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_sync_pdns_record
AFTER INSERT OR UPDATE OR DELETE ON domains
FOR EACH ROW EXECUTE FUNCTION sync_pdns_record();
