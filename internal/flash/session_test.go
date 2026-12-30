package flash

import "testing"

func guideFixture(t *testing.T, installed string) (*TopologyStore, Setup) {
	t.Helper()
	s := &TopologyStore{Root: t.TempDir()}
	ctx := setupFor("nice_nano_v2_dongle", "guide")
	ctx.Sequential = true
	if _, err := s.Declare(ctx, installed); err != nil {
		t.Fatal(err)
	}
	return s, ctx
}
func TestOldManualCleanupDoesNotBecomeAnArchitectureChange(t *testing.T) {
	s, ctx := guideFixture(t, "nice_nano_v2_dongle")
	if _, err := s.SetMode(ctx, true, false); err != nil {
		t.Fatal(err)
	}
	state, _ := s.load(ctx)
	state.Cycle.Mode = ""
	state.Cycle.Required = true
	state.Cycle.ResetDone["dongle"] = "confirmed"
	state.Cycle.Attempted = true
	if err := s.save(ctx, state); err != nil {
		t.Fatal(err)
	}
	p := mustPlan(t, s, ctx)
	if p.Mode != "firmware" || p.Required || p.Migration {
		t.Fatal("old manual progress forced cleanup", p)
	}
	if _, err := s.PrepareDevice(ctx, "dongle", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Begin(ctx, "dongle", false); err != nil {
		t.Fatal(err)
	}
}
func TestArchitectureCleanupCanBeSkippedWithExplicitRiskAcknowledgement(t *testing.T) {
	s, ctx := guideFixture(t, "nice_nano_v2")
	p := mustPlan(t, s, ctx)
	if !p.Migration || p.Mode != "cleanup" {
		t.Fatal(p)
	}
	if _, err := s.SetMode(ctx, false, false); err == nil {
		t.Fatal("missing warning acknowledgement accepted")
	}
	p, err := s.SetMode(ctx, false, true)
	if err != nil || p.Required || p.Mode != "firmware" {
		t.Fatal(p, err)
	}
	if _, err = s.PrepareDevice(ctx, "dongle", false); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Begin(ctx, "dongle", false); err != nil {
		t.Fatal(err)
	}
}
func TestRepeatingCompletedDeviceClearsItsCleanupAndFirmwareOnly(t *testing.T) {
	s, ctx := guideFixture(t, "nice_nano_v2_dongle")
	if _, err := s.SetMode(ctx, true, false); err != nil {
		t.Fatal(err)
	}
	state, _ := s.load(ctx)
	state.Cycle.ResetDone = map[string]string{"dongle": "confirmed", "left": "confirmed"}
	state.Cycle.FirmwareDone = map[string]string{"dongle": "sent", "left": "sent"}
	state.Cycle.BootloaderReturned = map[string]bool{"dongle": true, "left": true}
	if err := s.save(ctx, state); err != nil {
		t.Fatal(err)
	}
	p, err := s.PrepareDevice(ctx, "dongle", true)
	if err != nil || p.ResetDone["dongle"] != "" || p.FirmwareDone["dongle"] != "" || p.BootloaderReturned["dongle"] {
		t.Fatal("repeat skipped cleanup", p, err)
	}
	if p.FirmwareDone["left"] != "sent" || !p.BootloaderReturned["left"] {
		t.Fatal("other progress erased", p)
	}
	if _, err := s.Begin(ctx, "dongle", true); err != nil {
		t.Fatal(err)
	}
}
func TestRestartGuideClearsMarkersWithoutChangingInstalledTopology(t *testing.T) {
	s, ctx := guideFixture(t, "nice_nano_v2_dongle")
	if _, err := s.SetMode(ctx, true, false); err != nil {
		t.Fatal(err)
	}
	transfer(t, s, ctx, "dongle", true, true, "sent")
	before, _ := s.load(ctx)
	p, err := s.RestartGuide(ctx)
	after, _ := s.load(ctx)
	if err != nil || p.Required || p.Mode != "firmware" || len(p.ResetDone) > 0 || len(p.FirmwareDone) > 0 {
		t.Fatal(p, err)
	}
	if before.Current != after.Current || before.CurrentVariant != after.CurrentVariant {
		t.Fatal("guide reset changed hardware knowledge")
	}
	if _, err := s.SetMode(ctx, true, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PrepareDevice(ctx, "dongle", true); err != nil {
		t.Fatal(err)
	}
}
func TestNewKeymapBuildDoesNotInheritManualCleanupMode(t *testing.T) {
	s, ctx := guideFixture(t, "nice_nano_v2_dongle")
	if _, err := s.SetMode(ctx, true, false); err != nil {
		t.Fatal(err)
	}
	transfer(t, s, ctx, "dongle", true, true, "sent")
	ctx.BuildID = "new-keymap"
	p := mustPlan(t, s, ctx)
	if p.Mode != "firmware" || p.Required || p.Migration {
		t.Fatal(p)
	}
}
func TestRestartUnknownGuideDoesNotInventInstalledSetup(t *testing.T) {
	s, ctx := guideFixture(t, "")
	p, err := s.RestartGuide(ctx)
	if err != nil || !p.NeedsSetup {
		t.Fatal(p, err)
	}
}

func TestUnknownRetiredControllerCanReachIdentificationBeforeCleanup(t *testing.T) {
	s := &TopologyStore{Root: t.TempDir()}
	ctx := setupFor("nice_nano_v2", "return")
	ctx.Sequential = true
	if _, err := s.Declare(ctx, ""); err != nil {
		t.Fatal(err)
	}
	p, err := s.PrepareDevice(ctx, "dongle", true)
	if err != nil {
		t.Fatal("identification blocked by prepare", err)
	}
	found := false
	for _, d := range p.ResetDevices {
		if d.ID == "dongle" {
			found = true
			if d.Controller != "" {
				t.Fatal("unknown controller inferred")
			}
		}
	}
	if !found {
		t.Fatal("retired dongle missing")
	}
	if _, err := s.SetResetController(ctx, "dongle", "nice_nano_v2"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Begin(ctx, "dongle", true); err != nil {
		t.Fatal(err)
	}
}
