package firmware

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
	"z-mapflow/internal/models"
)

func TestMissingDockerIsReportedAsAvailabilityFailure(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	r, p := fixture(t)
	d, _ := r.Get(p.PluginID)
	err := (DockerProvider{}).Run(context.Background(), t.TempDir(), p, d.Descriptor(), func(string) {})
	var unavailable *dockerUnavailableError
	if !errors.As(err, &unavailable) {
		t.Fatalf("missing Docker was not classified: %v", err)
	}
}

type errorProvider struct{ err error }

func (p errorProvider) Run(context.Context, string, models.Project, models.Plugin, func(string)) error {
	return p.err
}

func TestOnlyDockerAvailabilityFailuresGetRecoveryCode(t *testing.T) {
	for _, test := range []struct {
		name string
		err  error
		code string
	}{
		{"daemon unavailable", &dockerUnavailableError{errors.New("cannot connect to daemon")}, "docker-unavailable"},
		{"wrapped unavailable", fmt.Errorf("preflight: %w", &dockerUnavailableError{errors.New("docker not installed")}), "docker-unavailable"},
		{"firmware compilation", errors.New("CMake error building inside Docker"), ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			r, p := fixture(t)
			m := Manager{Root: t.TempDir(), Registry: r, Provider: errorProvider{test.err}}
			defer m.Close()
			_, err := m.Start(context.Background(), p)
			if err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(5 * time.Second)
			for m.Current().Status == "running" && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			b := m.Current()
			if b.Status != "failed" || b.FailureCode != test.code {
				t.Fatal(b)
			}
			restored := Manager{Root: m.Root, Registry: r}
			if err := restored.Restore(); err != nil {
				t.Fatal(err)
			}
			if restored.Current().FailureCode != test.code {
				t.Fatal("failure category was lost on restart")
			}
		})
	}
}
