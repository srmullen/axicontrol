-- Lossy-but-valid: each Pass's snapshot becomes a full set of overrides (so
-- the old Preset-plus-overrides resolution reproduces the same values), and
-- preset_id is re-linked by Preset name. A Pass whose Preset no longer
-- exists (or never had one) is linked to a placeholder Preset instead.
INSERT OR IGNORE INTO presets (name, description)
SELECT 'migrated custom settings', 'Created when rolling back Pass Plot Settings snapshots'
WHERE EXISTS (
    SELECT 1 FROM passes
    WHERE preset_name IS NULL OR preset_name NOT IN (SELECT name FROM presets)
);

CREATE TABLE passes_old (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    job_id INTEGER NOT NULL REFERENCES jobs(id),
    sequence_index INTEGER NOT NULL DEFAULT 0,
    preset_id INTEGER NOT NULL REFERENCES presets(id),
    overrides TEXT NOT NULL DEFAULT '{}',
    status TEXT NOT NULL DEFAULT 'pending',
    output TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    layer_number INTEGER
);

INSERT INTO passes_old (id, job_id, sequence_index, preset_id, overrides, status, output, created_at, updated_at, layer_number)
SELECT
    p.id, p.job_id, p.sequence_index,
    COALESCE(
        (SELECT pr.id FROM presets pr WHERE pr.name = p.preset_name),
        (SELECT pr.id FROM presets pr WHERE pr.name = 'migrated custom settings')
    ),
    json_object(
        'speed_pendown', p.speed_pendown,
        'speed_penup', p.speed_penup,
        'accel', p.accel,
        'pen_pos_down', p.pen_pos_down,
        'pen_pos_up', p.pen_pos_up,
        'pen_rate_lower', p.pen_rate_lower,
        'pen_rate_raise', p.pen_rate_raise,
        'pen_delay_down', p.pen_delay_down,
        'pen_delay_up', p.pen_delay_up,
        'const_speed', json(CASE WHEN p.const_speed THEN 'true' ELSE 'false' END)
    ),
    p.status, p.output, p.created_at, p.updated_at, p.layer_number
FROM passes p;

DROP TABLE passes;
ALTER TABLE passes_old RENAME TO passes;
