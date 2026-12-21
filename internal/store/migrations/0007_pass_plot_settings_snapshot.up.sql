-- ADR-0018: a Pass stores a full snapshot of the Plot Settings it runs with,
-- plus the name of the Preset they were based on (if any) and whether they
-- were modified from it, instead of a live preset_id link plus overrides.
-- SQLite can't drop a column used by a foreign key, so passes is rebuilt.
-- Existing Passes are backfilled from their Preset's current values with
-- their overrides applied; "modified" means the overrides were non-empty.
CREATE TABLE passes_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    job_id INTEGER NOT NULL REFERENCES jobs(id),
    sequence_index INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'pending',
    output TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    layer_number INTEGER,
    speed_pendown INTEGER NOT NULL,
    speed_penup INTEGER NOT NULL,
    accel INTEGER NOT NULL,
    pen_pos_down INTEGER NOT NULL,
    pen_pos_up INTEGER NOT NULL,
    pen_rate_lower INTEGER NOT NULL,
    pen_rate_raise INTEGER NOT NULL,
    pen_delay_down INTEGER NOT NULL,
    pen_delay_up INTEGER NOT NULL,
    const_speed INTEGER NOT NULL,
    preset_name TEXT,
    plot_settings_modified INTEGER NOT NULL DEFAULT 0
);

-- The final fallback literals (the presets table's own column defaults)
-- only apply to a Pass whose Preset row has already gone missing.
INSERT INTO passes_new (
    id, job_id, sequence_index, status, output, created_at, updated_at, layer_number,
    speed_pendown, speed_penup, accel, pen_pos_down, pen_pos_up,
    pen_rate_lower, pen_rate_raise, pen_delay_down, pen_delay_up, const_speed,
    preset_name, plot_settings_modified
)
SELECT
    p.id, p.job_id, p.sequence_index, p.status, p.output, p.created_at, p.updated_at, p.layer_number,
    COALESCE(json_extract(p.overrides, '$.speed_pendown'), pr.speed_pendown, 25),
    COALESCE(json_extract(p.overrides, '$.speed_penup'), pr.speed_penup, 75),
    COALESCE(json_extract(p.overrides, '$.accel'), pr.accel, 75),
    COALESCE(json_extract(p.overrides, '$.pen_pos_down'), pr.pen_pos_down, 40),
    COALESCE(json_extract(p.overrides, '$.pen_pos_up'), pr.pen_pos_up, 60),
    COALESCE(json_extract(p.overrides, '$.pen_rate_lower'), pr.pen_rate_lower, 50),
    COALESCE(json_extract(p.overrides, '$.pen_rate_raise'), pr.pen_rate_raise, 50),
    COALESCE(json_extract(p.overrides, '$.pen_delay_down'), pr.pen_delay_down, 0),
    COALESCE(json_extract(p.overrides, '$.pen_delay_up'), pr.pen_delay_up, 0),
    COALESCE(json_extract(p.overrides, '$.const_speed'), pr.const_speed, 0),
    pr.name,
    (SELECT COUNT(*) FROM json_each(p.overrides)) > 0
FROM passes p LEFT JOIN presets pr ON pr.id = p.preset_id;

DROP TABLE passes;
ALTER TABLE passes_new RENAME TO passes;
