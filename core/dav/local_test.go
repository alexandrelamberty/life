package dav

import (
	"sync"
	"testing"
	"time"
)

func TestLocal(t *testing.T) {
	cases := []struct {
		name     string
		in       string
		wantName string
		wantLoc  string // time.Location.String()
	}{
		{"named", "Europe/Brussels", "Europe/Brussels", "Europe/Brussels"},
		{"UTC by name", "UTC", "UTC", "UTC"},
		{"empty follows time.Local", "", "", time.Local.String()},
		{"unknown is empty", "Mars/Olympus", "", time.Local.String()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := NewLocal(c.in)
			if l.Name() != c.wantName || l.Location().String() != c.wantLoc {
				t.Fatalf("NewLocal(%q) = %q, %s; want %q, %s", c.in, l.Name(), l.Location(), c.wantName, c.wantLoc)
			}
		})
	}
	var nilLocal *Local
	if nilLocal.Name() != "" || nilLocal.Location() != time.Local {
		t.Fatal("nil Local: want \"\" and time.Local")
	}
}

func TestLocalSetKeepsZoneOnError(t *testing.T) {
	l := NewLocal("Europe/Brussels")
	if err := l.Set("Nowhere/At_All"); err == nil {
		t.Fatal("want error for an unknown zone")
	}
	if l.Name() != "Europe/Brussels" {
		t.Fatalf("zone changed to %q after a failed Set", l.Name())
	}
	if err := l.Set("Asia/Tokyo"); err != nil || l.Location().String() != "Asia/Tokyo" {
		t.Fatalf("Set(Asia/Tokyo) = %v, location %s", err, l.Location())
	}
}

func TestServiceFollowsLocal(t *testing.T) {
	l := NewLocal("Europe/Brussels")
	s := &Service{Zone: "America/New_York", Local: l}
	if s.ZoneName() != "Europe/Brussels" || s.Options().Zone != "Europe/Brussels" {
		t.Fatalf("Local must win over Zone: %q", s.ZoneName())
	}
	l.Set("Asia/Tokyo")
	if s.Location().String() != "Asia/Tokyo" || s.Options().Zone != "Asia/Tokyo" {
		t.Fatalf("service did not follow the new zone: %s", s.Location())
	}
	old := &Service{Zone: "UTC"}
	if old.ZoneName() != "UTC" || old.Location() != time.Local {
		t.Fatal("without Local: Zone and time.Local as before")
	}
}

// Run with -race: a phone changes zone while the services read it.
func TestLocalConcurrent(t *testing.T) {
	l := NewLocal("Europe/Brussels")
	zones := []string{"Asia/Tokyo", "Europe/Brussels", "America/New_York"}
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := range 200 {
				l.Set(zones[(i+j)%len(zones)])
			}
		}()
		go func() {
			defer wg.Done()
			for range 200 {
				if n, loc := l.Name(), l.Location(); n == "" || loc == nil {
					t.Error("empty zone while switching")
					return
				}
			}
		}()
	}
	wg.Wait()
}
