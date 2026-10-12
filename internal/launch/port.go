package launch

import "hash/fnv"

// V2 service ports.
//
// OpenCode's managed V2 server reads its port from <config>/service.json and,
// on the "latest" channel, defaults to a fixed 49374. Two servers cannot share
// it, so each profile gets a port derived from its name: stable across runs
// (two tabs of the same profile reuse one server) and different between
// profiles (each runs its own). The range stops just below the fixed default,
// so a per-profile port never lands on the machine-wide one.
const (
	servicePortBase  = 20000
	servicePortRange = 49374 - servicePortBase
)

// ServicePort returns the private service port for a profile.
//
// ponytail: a name hash, not a free-port probe; a foreign service already on
// this port makes the launch fail loudly. Probe-and-persist only if that turns
// out to happen in practice.
func ServicePort(name string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return servicePortBase + int(h.Sum32()%servicePortRange)
}
