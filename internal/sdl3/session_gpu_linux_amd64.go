package sdl3

// sessionGPUDevice holds one lease per GPU window, including windows still
// being built. SDL renderer windows never acquire a lease.
type sessionGPUDevice struct {
	device *hardwareGPU
	leases int
}

func (g *sessionGPUDevice) acquire(open func() (*hardwareGPU, gpuDeviceInfo, error)) (*hardwareGPU, error) {
	if g.device == nil {
		device, _, err := open()
		if err != nil {
			return nil, err
		}
		g.device = device
	}
	g.leases++
	return g.device, nil
}

func (g *sessionGPUDevice) release() error {
	g.leases--
	if g.leases != 0 {
		return nil
	}
	device := g.device
	g.device = nil
	return device.close()
}
