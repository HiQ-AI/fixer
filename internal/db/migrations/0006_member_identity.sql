ALTER TABLE members ADD COLUMN former_name TEXT NOT NULL DEFAULT '';

UPDATE members SET former_name = name, name = name || '（已停用）'
WHERE disabled = 1 AND NOT EXISTS (SELECT 1 FROM members x WHERE x.name = members.name || '（已停用）');
