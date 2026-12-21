package api

import "testing"

func TestNewLayoutViewMarksActiveNavLink(t *testing.T) {
	cases := []struct {
		path, wantActive string
	}{
		{"/uploads", "Uploads"},
		{"/uploads/7/print", "Uploads"},
		{"/device-config", "Device"},
		{"/jobs", "Jobs"},
		{"/", ""},
	}
	for _, c := range cases {
		v := newLayoutView(c.path, "")
		var active []string
		for _, g := range v.Nav {
			for _, l := range g.Links {
				if l.Active {
					active = append(active, l.Label)
				}
			}
		}
		if c.wantActive == "" {
			if len(active) != 0 {
				t.Errorf("%s: want no active link, got %v", c.path, active)
			}
			continue
		}
		if len(active) != 1 || active[0] != c.wantActive {
			t.Errorf("%s: want only %q active, got %v", c.path, c.wantActive, active)
		}
		if v.Title != c.wantActive {
			t.Errorf("%s: want title %q, got %q", c.path, c.wantActive, v.Title)
		}
	}
}
