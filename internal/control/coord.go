package control

type coordRoute struct{ addr, secret string }

func (r *Registry) CoordinatorRoute(host, addr, secret string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if addr == "" {
		delete(r.coordinators, host)
		return
	}
	if r.coordinators == nil {
		r.coordinators = make(map[string]coordRoute)
	}
	r.coordinators[host] = coordRoute{addr, secret}
}

// Prefer the allocated host with the largest share. Break ties by host name.
func (r *Registry) chooseCoordinator(alloc []Allocation) (string, coordRoute) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var best string
	layers := map[string]int{}
	for _, a := range alloc {
		if _, ok := r.coordinators[a.HostID]; !ok {
			continue
		}
		layers[a.HostID] += a.Layers
		if best == "" || layers[a.HostID] > layers[best] || layers[a.HostID] == layers[best] && a.HostID < best {
			best = a.HostID
		}
	}
	return best, r.coordinators[best]
}
