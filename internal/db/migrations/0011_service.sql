ALTER TABLE members ADD COLUMN member_kind TEXT NOT NULL DEFAULT 'human' CHECK (member_kind IN ('human', 'agent', 'service'));
UPDATE members SET member_kind = kind;
ALTER TABLE members DROP COLUMN kind;
ALTER TABLE members RENAME COLUMN member_kind TO kind;
