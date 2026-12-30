package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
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
	// Hola reached through a WARP account of its own, so Hola sees a Cloudflare
	// address instead of this server's (Hola allows only one location per source IP).
	engineHolaWarp  = "hola-warp"
	legacyHolaOpera = "hola-opera" // 1.30.0/1.30.1; runs as Hola + WARP now
)

const loopbackListen = "127.0.0.1"

var (
	coreDir       = appDir + "/core"
	psiphonBinary = coreDir + "/ConsoleClient" + exeSuffix
	operaBinary   = coreDir + "/opera-proxy" + exeSuffix
	holaBinary    = coreDir + "/hola-proxy" + exeSuffix
)

// WARP runs as an Xray WireGuard outbound. A variable so tests can replace it.
var warpBinary = coreDir + "/xray" + exeSuffix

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
	{ID: engineHolaWarp, Label: "Hola + WARP", Regions: holaRegions},
}

func (t Tunnel) engine() string {
	switch t.Engine {
	case "":
		return enginePsiphon
	case legacyHolaOpera:
		return engineHolaWarp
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
	case engineHola, engineHolaWarp:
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
		return operaBinary, append([]string{"-country", t.Region, "-bind-address", listen, "-socks-mode",
			"-verbosity", "30"}, upstreamArgs()...), nil // 30 = warnings and errors: not one journal line per connection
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
		if t.engine() == engineHola || t.engine() == engineHolaWarp {
			// Needs a SOCKS5 front for hola-proxy's HTTP proxy (and, for
			// Hola + WARP, a WARP exit in front of it), so not a plain exec.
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
			return runWarp(t) // tries several servers, so not a plain exec either
		}
		return execReplace(bin, args)
	}
	return fmt.Errorf("no location named %q", name)
}

// ---- status for engines that don't report Psiphon notices ----

// Only Psiphon prints the notices the status (and the exit country) is normally
// read from. For the others a location counts as active once a connection
// through its proxy works, and its exit country is read from Cloudflare's trace
// page through that same proxy. Both are cached per run of the unit: the state
// briefly while it is still connecting and longer once it is up, the country
// for the whole run once found, because the dashboard polls.
type engineRun struct {
	invocationID string
	state        string
	region       string // exit country (2 letters), "" if not known yet
	regionFound  bool   // region came from the trace, not from what was asked for
	lookingUp    bool
	checking     bool // a check of the proxy is running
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

// Where the exit country is read from, tried in turn: some exits (Opera's, in
// particular) can't reach every site, so one source is not enough. Each sees
// only the exit address. A variable so tests can point it at a local server.
type countryLookup struct {
	URL   string
	Parse func(body string) string
}

var countryLookups = []countryLookup{
	{"https://www.cloudflare.com/cdn-cgi/trace", parseCountryTrace},
	{"https://api.country.is/", parseCountryJSON},
	{"https://1.1.1.1/cdn-cgi/trace", parseCountryTrace},
}

func okCountry(v string) string {
	if v = strings.ToUpper(strings.TrimSpace(v)); validRegionCode(v) {
		return v
	}
	return ""
}

// parseCountryTrace reads "loc=NL" from Cloudflare's trace page.
func parseCountryTrace(body string) string {
	for _, line := range strings.Split(body, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && k == "loc" {
			return okCountry(v)
		}
	}
	return ""
}

// parseCountryJSON reads {"country":"NL"}.
func parseCountryJSON(body string) string {
	var v struct {
		Country string `json:"country"`
	}
	if json.Unmarshal([]byte(body), &v) != nil {
		return ""
	}
	return okCountry(v.Country)
}

// fetchExitCountry asks the sources above, through the location's own proxy,
// which country the traffic leaves from. "" if none can tell.
func fetchExitCountry(socksAddr string) string {
	for _, l := range countryLookups {
		if cc := fetchCountryFrom(socksAddr, l); cc != "" {
			return cc
		}
	}
	return ""
}

func fetchCountryFrom(socksAddr string, l countryLookup) string {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			host, portStr, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			port, err := strconv.Atoi(portStr)
			if err != nil {
				return nil, err
			}
			return socks5Connect(ctx, socksAddr, host, port)
		},
		DisableKeepAlives: true,
	}
	defer tr.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, "GET", l.URL, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", browserUA)
	resp, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return l.Parse(string(body))
}

// engineFirstWait is how long a page may wait for the check of a location that
// is not known to be up. A working proxy usually answers within it; a dead one
// takes the full probe timeout, and must not hold up the whole page.
const engineFirstWait = 500 * time.Millisecond

// engineRunState returns the location's state and exit country. The check runs
// in the background, one at a time per location: callers get the last known
// answer (or, while not connected, the new one if it comes quickly).
func engineRunState(t Tunnel, invocationID string) (state, region string) {
	engineRunMu.Lock()
	e, ok := engineRunCache[t.Name]
	if !ok || e.invocationID != invocationID {
		e = engineRun{invocationID: invocationID, state: "connecting"}
		if t.engine() == engineHola || t.engine() == engineHolaWarp {
			e.region = t.Region // the country asked for, until Cloudflare says where it really is
		}
	}
	ttl := engineTTLConnecting
	if e.state == "active" {
		ttl = engineTTLActive
	}
	if e.checking || time.Since(e.at) < ttl {
		engineRunMu.Unlock()
		return e.state, e.region
	}
	e.checking = true
	engineRunCache[t.Name] = e
	engineRunMu.Unlock()

	result := make(chan string, 1)
	go checkEngineRun(t, invocationID, result)
	if e.state != "active" {
		select {
		case s := <-result:
			return s, e.region
		case <-time.After(engineFirstWait):
		}
	}
	return e.state, e.region
}

// checkEngineRun tries the location's proxy, records the answer (also sent to
// result), and looks up the exit country once per run.
func checkEngineRun(t Tunnel, invocationID string, result chan<- string) {
	addr := fmt.Sprintf("%s:%d", loopbackListen, t.SocksPort)
	state := "connecting"
	probe := probeTCP
	if t.engine() == engineWarp {
		probe = probeHTTP // Xray accepts a SOCKS connection even when WARP is dead
	}
	if probe(addr).OK {
		state = "active"
	}
	// update changes the entry, unless the unit was restarted or removed meanwhile.
	update := func(change func(*engineRun)) {
		engineRunMu.Lock()
		defer engineRunMu.Unlock()
		if cur, ok := engineRunCache[t.Name]; ok && cur.invocationID == invocationID {
			change(&cur)
			engineRunCache[t.Name] = cur
		}
	}
	lookup := false
	update(func(e *engineRun) {
		lookup = state == "active" && !e.regionFound && !e.lookingUp
		e.state, e.checking, e.at = state, false, time.Now()
		e.lookingUp = e.lookingUp || lookup
	})
	result <- state
	if !lookup {
		return
	}
	cc := fetchExitCountry(addr)
	update(func(e *engineRun) {
		e.lookingUp = false
		if cc != "" {
			e.region, e.regionFound = cc, true
		}
	})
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
		state, region := engineRunState(t, st.InvocationID)
		return tunnelInfo{State: state, Region: region}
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
	if engine == engineHolaWarp { // needs both programs
		return engineInstalled(engineHola) && engineInstalled(engineWarp)
	}
	bin, ok := engineBinaries[engine]
	if !ok {
		return false
	}
	_, err := os.Stat(bin)
	return err == nil
}

// Hola allows only one location per source IP: a second one from the same
// server is refused ("407 Auth Failed suspicious"). So only one direct Hola
// location is allowed per server; "Hola + WARP" has no such limit because each
// one reaches Hola from its own WARP address.
func checkDirectHolaLimit(list []Tunnel, t Tunnel) error {
	if t.engine() != engineHola {
		return nil
	}
	for _, o := range list {
		if o.engine() == engineHola && o.Name != t.Name {
			return fmt.Errorf("Hola allows only one direct location per server (it refuses a second one from the same IP), and %q is already one: use the \"Hola + WARP\" type to add more", o.Name)
		}
	}
	return nil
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
