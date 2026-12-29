package flash

import "fmt"

// RestartGuide clears guide progress only. It never erases controller settings or
// treats a UI reset as evidence that the installed topology changed.
func (s *TopologyStore) RestartGuide(ctx Setup) (FlashPlan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.load(ctx)
	if err != nil {
		return FlashPlan{}, err
	}
	state.Cycle = nil
	state.BeforeSetup = nil
	if err = s.save(ctx, state); err != nil {
		return FlashPlan{}, err
	}
	_, p := derive(ctx, state)
	return p, nil
}

func (s *TopologyStore) SetMode(ctx Setup, cleanup, acceptRisk bool) (FlashPlan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.load(ctx)
	if err != nil {
		return FlashPlan{}, err
	}
	c, p := derive(ctx, state)
	if c == nil || p.NeedsSetup {
		return FlashPlan{}, fmt.Errorf("select the installed keyboard setup before flashing")
	}
	if !cleanup && p.SkipWarning && !acceptRisk {
		return FlashPlan{}, fmt.Errorf("Acknowledge the pairing warning before skipping cleanup.")
	}
	if cleanup {
		if c.Completed {
			c.Devices = devices(ctx.Variant)
		}
		c.Mode = "cleanup"
		c.Required = true
		c.Completed = false
	} else {
		c.Mode = "firmware"
		c.Required = false
		for _, d := range c.Devices {
			if c.ResetDone[d.ID] == "" {
				c.ResetDone[d.ID] = "skipped"
			}
		}
	}
	c.Receipt = nil
	state.Cycle = c
	if err = s.save(ctx, state); err != nil {
		return FlashPlan{}, err
	}
	_, p = derive(ctx, state)
	return p, nil
}

// PrepareDevice starts the selected device from the beginning. Other device
// markers are retained as advice, and a previous marker never blocks reflashing.
func (s *TopologyStore) PrepareDevice(ctx Setup, id string, cleanup bool) (FlashPlan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.load(ctx)
	if err != nil {
		return FlashPlan{}, err
	}
	c, p := derive(ctx, state)
	if c == nil || p.NeedsSetup {
		return FlashPlan{}, fmt.Errorf("select the installed keyboard setup before flashing")
	}
	list := devices(ctx.Variant)
	if cleanup {
		list = c.Devices
	}
	found := false
	for _, d := range list {
		if d.ID == id {
			found = true
			if cleanup && !(d.Retired && d.Controller == "") {
				if _, err = resetTarget(ctx, d); err != nil {
					return FlashPlan{}, err
				}
			}
		}
	}
	if !found {
		return FlashPlan{}, fmt.Errorf("device does not belong to this flash step")
	}
	if !cleanup && c.Required && c.ResetDone[id] != "skipped" {
		return FlashPlan{}, fmt.Errorf("Acknowledge the pairing warning before skipping cleanup.")
	}
	delete(c.FirmwareDone, id)
	if cleanup {
		c.Mode = "cleanup"
		c.Required = true
		delete(c.ResetDone, id)
		delete(c.BootloaderReturned, id)
	}
	c.Completed = false
	c.Receipt = nil
	state.Cycle = c
	if err = s.save(ctx, state); err != nil {
		return FlashPlan{}, err
	}
	_, p = derive(ctx, state)
	return p, nil
}
