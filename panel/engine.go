package main

import (
	"fmt"
	"os"
	"sync"
	"time"
)

// A location is run by one "engine": Psiphon (the default), or one of the free
// unofficial exits Opera, WARP and Hola. Every engine ends up as a SOCKS5
// proxy on the location's own loopback port, so probes, the firewall rules,
// the 3x-ui outbounds, auto restart and the Telegram bot treat them all alike.
//
// All of them run under the same systemd unit (psi-tunnel@<name>), whose
// ExecStart is `psi-panel run-location <name>`: that command reads the
// location from the registry, builds the engine's command line itself from
// validated fields (nothing from the psipanel-writable files is ever used as a
// program path or raw argument) and execs a binary from the root-owned core
// directory.
const (
	enginePsiphon = "psiphon"
	engineOpera   = "opera"
	engineWarp    = "warp"
	engineHola    = "hola"
)

const (
	coreDir        = "/opt/psi-panel/core"
	psiphonBinary  = coreDir + "/ConsoleClient"
	operaBinary    = coreDir + "/opera-proxy"
	holaBinary     = coreDir + "/hola-proxy"
	warpBinary     = coreDir + "/xray" // WARP runs as an Xray WireGuard outbound
	loopbackListen = "127.0.0.1"
)

type engineInfo struct {
	ID    string
	Label string
	// Regions is the fixed list of choices; nil means "the usual country list"
	// (Psiphon, Hola) and an empty non-nil list means there is nothing to choose.
	Regions []regionChoice
}

type regionChoice struct{ Code, Label string }

var operaRegions = []regionChoice{{"EU", "Europe"}, {"AS", "Asia"}, {"AM", "Americas"}}

var engineList = []engineInfo{
	{ID: enginePsiphon, Label: "Psiphon"},
	{ID: engineWarp, Label: "WARP", Regions: []regionChoice{}},
	{ID: engineOpera, Label: "Opera", Regions: operaRegions},
	{ID: engineHola, Label: "Hola", Regions: holaRegions},
}

func (t Tunnel) engine() string {
	if t.Engine == "" {
		return enginePsiphon
	}
	return t.Engine
}

func findEngine(id string) (engineInfo, bool) {
	if id == "" {
		id = enginePsiphon
	}
	for _, e := range engineList {
		if e.ID == id {
			return e, true
		}
	}
	return engineInfo{}, false
}

// engineRegionOK says whether region is a valid choice for the engine.
func engineRegionOK(engine, region string) bool {
	e, ok := findEngine(engine)
	if !ok {
		return false
	}
	switch {
	case e.ID == engineWarp:
		return region == "" // the exit country is whatever Cloudflare picks near the server
	case e.Regions != nil:
		for _, r := range e.Regions {
			if r.Code == region {
				return true
			}
		}
		return false
	}
	_, known := regionCodes[region] // Psiphon: a country or "" (any)
	return known
}

// engineRegionLabel is the human name of a location's region for its engine
// (Opera's "AM" is the Americas, not Armenia).
func engineRegionLabel(engine, region string) string {
	switch engine {
	case engineWarp:
		return "Automatic"
	case engineOpera:
		for _, r := range operaRegions {
			if r.Code == region {
				return r.Label
			}
		}
		return region
	case engineHola:
		for _, r := range holaRegions {
			if r.Code == region {
				return r.Label
			}
		}
		return region
	}
	return regionLabel(region)
}

// engineFlag is the emoji shown for a location's region; regions that are not
// countries get a globe.
func engineFlag(engine, region string) string {
	switch engine {
	case engineWarp:
		return "☁️"
	case engineOpera:
		switch region {
		case "EU":
			return "🌍"
		case "AS":
			return "🌏"
		}
		return "🌎"
	}
	if region == "" {
		return "🌍"
	}
	if f := countryFlag(region); f != "" {
		return f
	}
	return "🌍"
}

// validateLocation checks everything a location's command line is built from.
func validateLocation(t Tunnel) error {
	if !validName(t.Name) {
		return fmt.Errorf("invalid location name %q", t.Name)
	}
	if t.SocksPort < 1024 || t.SocksPort > 65535 {
		return fmt.Errorf("invalid SOCKS port %d", t.SocksPort)
	}
	if !engineRegionOK(t.engine(), t.Region) {
		return fmt.Errorf("region %q is not valid for %s", t.Region, t.engine())
	}
	return nil
}

// engineCommand is the program and arguments that run a location. It is built
// only from validated fields.
func engineCommand(t Tunnel) (bin string, args []string, err error) {
	if err := validateLocation(t); err != nil {
		return "", nil, err
	}
	listen := fmt.Sprintf("%s:%d", loopbackListen, t.SocksPort)
	switch t.engine() {
	case enginePsiphon:
		return psiphonBinary, []string{"-config", configsDir + "/" + t.Name + ".json"}, nil
	case engineOpera:
		return operaBinary, []string{"-country", t.Region, "-bind-address", listen, "-socks-mode"}, nil
	case engineWarp:
		return warpBinary, []string{"run", "-c", dataDir + "/" + t.Name + "/xray.json"}, nil
	}
	return "", nil, fmt.Errorf("engine %q is not supported by this build", t.engine())
}

// runLocation is `psi-panel run-location <name>`: it replaces this process
// with the location's engine.
func runLocation(name string) error {
	if !validName(name) {
		return fmt.Errorf("invalid location name %q", name)
	}
	list, err := loadRegistry(registryPath)
	if err != nil {
		return err
	}
	for _, t := range list {
		if t.Name != name {
			continue
		}
		if t.engine() == engineHola {
			// Needs a SOCKS5 front for hola-proxy's HTTP proxy, so it is not a plain exec.
			if err := validateLocation(t); err != nil {
				return err
			}
			return runHola(t)
		}
		bin, args, err := engineCommand(t)
		if err != nil {
			return err
		}
		if t.engine() == engineWarp {
			if err := prepareWarp(t); err != nil {
				return err
			}
		}
		return execReplace(bin, args)
	}
	return fmt.Errorf("no location named %q", name)
}

// ---- status for engines that don't report Psiphon notices ----

// Only Psiphon prints the notices the status is normally read from. For the
// others a location counts as active once a connection through its proxy
// works; that is cached per run of the unit, briefly while it is still
// connecting and longer once it is up, because the dashboard polls.
type engineRun struct {
	invocationID string
	state        string
	at           time.Time
}

var (
	engineRunMu    sync.Mutex
	engineRunCache = map[string]engineRun{}
)

const (
	engineTTLConnecting = 4 * time.Second
	engineTTLActive     = 60 * time.Second
)

func engineRunState(t Tunnel, invocationID string) string {
	engineRunMu.Lock()
	e, ok := engineRunCache[t.Name]
	if ok && e.invocationID == invocationID {
		ttl := engineTTLConnecting
		if e.state == "active" {
			ttl = engineTTLActive
		}
		if time.Since(e.at) < ttl {
			engineRunMu.Unlock()
			return e.state
		}
	}
	engineRunMu.Unlock()

	state := "connecting"
	if probeTCP(fmt.Sprintf("%s:%d", loopbackListen, t.SocksPort)).OK {
		state = "active"
	}
	engineRunMu.Lock()
	engineRunCache[t.Name] = engineRun{invocationID: invocationID, state: state, at: time.Now()}
	engineRunMu.Unlock()
	return state
}

func forgetEngineRun(name string) {
	engineRunMu.Lock()
	delete(engineRunCache, name)
	engineRunMu.Unlock()
}

// locationStatus is a location's state, read the way its engine allows.
func locationStatus(t Tunnel, st unitState) tunnelInfo {
	if t.engine() == enginePsiphon {
		return tunnelStatusInfo(t.Name, st)
	}
	switch st.Active {
	case "":
		return tunnelInfo{State: "unknown"}
	case "active":
		return tunnelInfo{State: engineRunState(t, st.InvocationID)}
	}
	return tunnelInfo{State: st.Active}
}

// engineBinaries are the programs each engine needs from the core directory.
// A variable so tests can point them elsewhere.
var engineBinaries = map[string]string{
	enginePsiphon: psiphonBinary,
	engineOpera:   operaBinary,
	engineHola:    holaBinary,
	engineWarp:    warpBinary,
}

// engineInstalled reports whether this server has what the engine needs, which
// older installs may lack until `psictl update`.
func engineInstalled(engine string) bool {
	if engine == "" {
		engine = enginePsiphon
	}
	bin, ok := engineBinaries[engine]
	if !ok {
		return false
	}
	_, err := os.Stat(bin)
	return err == nil
}

func engineLabel(id string) string {
	if e, ok := findEngine(id); ok {
		return e.Label
	}
	return id
}

// enginePick is what the add form needs to know about one engine.
type enginePick struct {
	Label    string      `json:"label"`
	NoRegion bool        `json:"noRegion"`
	Regions  []regionOpt `json:"regions"`
}

// enginePickerData maps each engine to its region choices; psiphon is the
// usual country list (with "Any"), passed in already sorted.
func enginePickerData(psiphon []regionOpt) map[string]enginePick {
	out := map[string]enginePick{}
	for _, e := range engineList {
		p := enginePick{Label: e.Label}
		switch {
		case e.ID == enginePsiphon:
			p.Regions = psiphon
		case e.Regions != nil && len(e.Regions) == 0:
			p.NoRegion = true
		default:
			for _, r := range e.Regions {
				p.Regions = append(p.Regions, regionOpt{Code: r.Code, Label: r.Label})
			}
		}
		out[e.ID] = p
	}
	return out
}
