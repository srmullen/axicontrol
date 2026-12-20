package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name       string
		devicePath string
		dataDir    string
		dbPath     string
		port       string
		axicliBin  string
		want       Config
	}{
		{
			name: "defaults",
			want: Config{DevicePath: "", DataDir: "./data", DBPath: "data/db/axicontrol.sqlite", Port: "8080", AxicliBin: "axicli"},
		},
		{
			name:       "values from env",
			devicePath: "/dev/axidraw",
			dataDir:    "/data",
			dbPath:     "/data/db/custom.sqlite",
			port:       "9090",
			axicliBin:  "/opt/bin/axisim",
			want:       Config{DevicePath: "/dev/axidraw", DataDir: "/data", DBPath: "/data/db/custom.sqlite", Port: "9090", AxicliBin: "/opt/bin/axisim"},
		},
		{
			name:    "db path defaults under a custom data dir",
			dataDir: "/srv/axicontrol",
			want:    Config{DevicePath: "", DataDir: "/srv/axicontrol", DBPath: "/srv/axicontrol/db/axicontrol.sqlite", Port: "8080", AxicliBin: "axicli"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("AXICONTROL_DEVICE_PATH", tt.devicePath)
			t.Setenv("AXICONTROL_DATA_DIR", tt.dataDir)
			t.Setenv("AXICONTROL_DB_PATH", tt.dbPath)
			t.Setenv("AXICONTROL_PORT", tt.port)
			t.Setenv("AXICONTROL_AXICLI_BIN", tt.axicliBin)

			assert.Equal(t, tt.want, Load())
		})
	}
}
