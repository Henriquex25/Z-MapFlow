package nativeenv

import (
	"context"
	"path/filepath"
	"testing"
)

func TestReleaseTransportNamesReuseAlreadyVerifiedComponentContent(t *testing.T) {
	f := newFixture(t)
	m := Manager{Root: filepath.Join(t.TempDir(), "store"), AllowLoopbackHTTP: true}
	old, err := m.Install(context.Background(), f.source(), Requirement{}, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range f.cat.Components {
		c := &f.cat.Components[i]
		name := "native-linux-amd64-" + c.ID + ".tar.gz"
		f.files[name] = f.files[c.Archive]
		c.Archive = name
	}
	newPin := f.publish(t, "-flat")
	current, err := m.Install(context.Background(), Source{URL: f.server.URL + "/catalog-flat.json", SHA256: newPin}, Requirement{}, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if current.ID == old.ID {
		t.Fatal("transport catalog was not versioned")
	}
	for _, c := range f.cat.Components {
		if f.counts()[c.Archive] != 0 {
			t.Fatal("identical component downloaded again", c.Kind)
		}
	}
	if err := m.Verify(context.Background(), current.ID); err != nil {
		t.Fatal(err)
	}
	if err := m.Remove(old.ID); err != nil {
		t.Fatal(err)
	}
	status, err := m.Inspect()
	if err != nil || len(status.Components) != 3 || len(status.Profiles) != 1 {
		t.Fatal(status, err)
	}
}
