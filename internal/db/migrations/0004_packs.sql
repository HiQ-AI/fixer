ALTER TABLE members ADD COLUMN placement TEXT NOT NULL DEFAULT 'desk';
ALTER TABLE members ADD COLUMN place TEXT NOT NULL DEFAULT '';
ALTER TABLE members ADD COLUMN gender TEXT NOT NULL DEFAULT '';
ALTER TABLE members ADD COLUMN badge TEXT NOT NULL DEFAULT '';

CREATE TABLE office_packs (
  version TEXT NOT NULL UNIQUE,
  manifest TEXT NOT NULL,
  layout TEXT,
  active INTEGER NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX office_packs_active ON office_packs(active) WHERE active = 1;
