package store

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOpenAppliesMigrations(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "nested", "axicontrol.sqlite")

	db, err := Open(dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	var count int
	err = db.QueryRow("SELECT COUNT(*) FROM heartbeats").Scan(&count)
	require.NoError(t, err, "heartbeats table should exist after migrations run")
	require.Equal(t, 0, count)
}

func TestOpenPersistsAcrossRestarts(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "axicontrol.sqlite")

	db1, err := Open(dbPath)
	require.NoError(t, err)

	_, err = db1.Exec("INSERT INTO heartbeats DEFAULT VALUES")
	require.NoError(t, err)
	require.NoError(t, db1.Close())

	// Simulate a process restart: reopen against the same path.
	db2, err := Open(dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db2.Close()) })

	var count int
	err = db2.QueryRow("SELECT COUNT(*) FROM heartbeats").Scan(&count)
	require.NoError(t, err)
	require.Equal(t, 1, count, "row written before restart should survive reopening the same db file")
}

func TestOpenIsIdempotent(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "axicontrol.sqlite")

	db1, err := Open(dbPath)
	require.NoError(t, err)
	require.NoError(t, db1.Close())

	db2, err := Open(dbPath)
	require.NoError(t, err, "reopening and re-migrating an already-migrated db should not error")
	t.Cleanup(func() { require.NoError(t, db2.Close()) })
}

// TestMigrationSnapshotsPassPlotSettings migrates a database that already
// has Passes (Preset plus overrides, ADR-0003) to the Plot Settings snapshot
// schema (ADR-0018), and checks each Pass's backfilled snapshot, Preset name
// and modified flag, then that the down migration leaves a usable schema.
func TestMigrationSnapshotsPassPlotSettings(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "axicontrol.sqlite"))
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	m, err := newMigrator(db)
	require.NoError(t, err)
	require.NoError(t, m.Migrate(6))

	_, err = db.Exec(`INSERT INTO presets (id, name, speed_pendown, speed_penup, accel, pen_pos_down, pen_pos_up,
		pen_rate_lower, pen_rate_raise, pen_delay_down, pen_delay_up, const_speed)
		VALUES (1, 'fine-detail', 20, 70, 60, 35, 65, 40, 45, 5, 6, 0)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO files (id, filename, storage_key) VALUES (1, 'a.svg', 'k1')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO jobs (id, file_id) VALUES (1, 1)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO passes (id, job_id, sequence_index, preset_id, overrides, status, layer_number) VALUES
		(1, 1, 0, 1, '{}', 'complete', 1),
		(2, 1, 1, 1, '{"pen_pos_down":28,"const_speed":true}', 'pending', 2),
		(3, 1, 2, 99, '{"accel":10}', 'pending', 3)`)
	require.NoError(t, err)

	require.NoError(t, m.Migrate(7))

	type snapshot struct {
		speedPendown, speedPenup, accel, penPosDown, penPosUp int
		penRateLower, penRateRaise, penDelayDown, penDelayUp  int
		constSpeed                                            bool
		presetName                                            sql.NullString
		modified                                              bool
		status                                                string
		layerNumber                                           int
	}
	load := func(id int) snapshot {
		var s snapshot
		require.NoError(t, db.QueryRow(`SELECT speed_pendown, speed_penup, accel, pen_pos_down, pen_pos_up,
			pen_rate_lower, pen_rate_raise, pen_delay_down, pen_delay_up, const_speed,
			preset_name, plot_settings_modified, status, layer_number FROM passes WHERE id = ?`, id).Scan(
			&s.speedPendown, &s.speedPenup, &s.accel, &s.penPosDown, &s.penPosUp,
			&s.penRateLower, &s.penRateRaise, &s.penDelayDown, &s.penDelayUp, &s.constSpeed,
			&s.presetName, &s.modified, &s.status, &s.layerNumber))
		return s
	}

	fineDetail := sql.NullString{String: "fine-detail", Valid: true}
	require.Equal(t, snapshot{20, 70, 60, 35, 65, 40, 45, 5, 6, false, fineDetail, false, "complete", 1}, load(1),
		"no overrides: the Preset's values, unmodified")
	require.Equal(t, snapshot{20, 70, 60, 28, 65, 40, 45, 5, 6, true, fineDetail, true, "pending", 2}, load(2),
		"overrides applied on top of the Preset, marked modified")
	require.Equal(t, snapshot{25, 75, 10, 40, 60, 50, 50, 0, 0, false, sql.NullString{}, true, "pending", 3}, load(3),
		"a Pass whose Preset is gone gets the built-in defaults plus its overrides, and no Preset name")

	var hasPresetID int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('passes') WHERE name IN ('preset_id', 'overrides')`).Scan(&hasPresetID))
	require.Zero(t, hasPresetID, "preset_id and overrides are gone")

	require.NoError(t, m.Migrate(6))

	var presetName, overrides string
	require.NoError(t, db.QueryRow(`SELECT pr.name, p.overrides FROM passes p JOIN presets pr ON pr.id = p.preset_id WHERE p.id = 2`).Scan(&presetName, &overrides))
	require.Equal(t, "fine-detail", presetName)
	require.JSONEq(t, `{"speed_pendown":20,"speed_penup":70,"accel":60,"pen_pos_down":28,"pen_pos_up":65,
		"pen_rate_lower":40,"pen_rate_raise":45,"pen_delay_down":5,"pen_delay_up":6,"const_speed":true}`, overrides)
	var orphanCount int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM passes p JOIN presets pr ON pr.id = p.preset_id`).Scan(&orphanCount))
	require.Equal(t, 3, orphanCount, "every Pass links to a Preset again after rolling back")
}
