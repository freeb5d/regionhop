package main

import (
	"encoding/json"
	"html/template"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestEngineCommand(t *testing.T) {
	cases := []struct {
		name string
		t    Tunnel
		bin  string
		args string
		err  string
	}{
		{"psiphon (default engine)", Tunnel{Name: "nl", Region: "NL", SocksPort: 19001},
			psiphonBinary, "-config " + configsDir + "/nl.json", ""},
		{"psiphon, any region", Tunnel{Name: "any", Region: "", SocksPort: 19002},
			psiphonBinary, "-config " + configsDir + "/any.json", ""},
		{"opera", Tunnel{Name: "eu", Engine: "opera", Region: "EU", SocksPort: 19003},
			operaBinary, "-country EU -bind-address 127.0.0.1:19003 -socks-mode -verbosity 30", ""},
		{"opera region must be one of its three", Tunnel{Name: "x1", Engine: "opera", Region: "NL", SocksPort: 19003}, "", "", "not valid for opera"},
		{"opera AM is the Americas, and valid", Tunnel{Name: "am", Engine: "opera", Region: "AM", SocksPort: 19004},
			operaBinary, "-country AM -bind-address 127.0.0.1:19004 -socks-mode -verbosity 30", ""},
		{"warp runs xray on its generated config", Tunnel{Name: "w2", Engine: "warp", Region: "", SocksPort: 19010},
			warpBinary, "run -c " + dataDir + "/w2/xray.json", ""},
		{"warp has no region", Tunnel{Name: "w1", Engine: "warp", Region: "NL", SocksPort: 19005}, "", "", "not valid for warp"},
		{"hola needs a country", Tunnel{Name: "h1", Engine: "hola", Region: "", SocksPort: 19006}, "", "", "not valid for hola"},
		{"hola-warp needs a country too", Tunnel{Name: "h3", Engine: "hola-warp", Region: "", SocksPort: 19011}, "", "", "not valid for hola-warp"},
		{"hola-warp is run by runHola, not a plain exec", Tunnel{Name: "h4", Engine: "hola-warp", Region: "DE", SocksPort: 19012}, "", "", "not supported by this build"},
		{"unknown engine", Tunnel{Name: "e1", Engine: "evil", Region: "NL", SocksPort: 19007}, "", "", "not valid for evil"},
		{"bad name", Tunnel{Name: "../etc", Region: "NL", SocksPort: 19008}, "", "", "invalid location name"},
		{"privileged port", Tunnel{Name: "p1", Region: "NL", SocksPort: 80}, "", "", "invalid SOCKS port"},
	}
	for _, c := range cases {
		bin, args, err := engineCommand(c.t)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: err = %v, want %q", c.name, err, c.err)
			}
			continue
		}
		if err != nil || bin != c.bin || strings.Join(args, " ") != c.args {
			t.Errorf("%s: got %q %q %v", c.name, bin, strings.Join(args, " "), err)
		}
	}
}

func TestEngineRegionsAndLabels(t *testing.T) {
	for _, c := range []struct {
		engine, region string
		ok             bool
	}{
		{"", "NL", true}, {"psiphon", "", true}, {"psiphon", "XX", false},
		{"opera", "EU", true}, {"opera", "AS", true}, {"opera", "NL", false}, {"opera", "", false},
		{"warp", "", true}, {"warp", "NL", false},
		{"hola", "NL", true}, {"hola", "", false}, {"hola", "XX", false},
		{"hola-warp", "DE", true}, {"hola-warp", "JP", true}, {"hola-warp", "", false}, {"hola-warp", "XX", false},
		{"nope", "NL", false},
	} {
		if got := engineRegionOK(c.engine, c.region); got != c.ok {
			t.Errorf("engineRegionOK(%q, %q) = %v, want %v", c.engine, c.region, got, c.ok)
		}
	}
	// Opera's "AM" and "AS" are not Armenia and American Samoa.
	if l := engineRegionLabel("opera", "AM"); l != "Americas" {
		t.Errorf("label = %q", l)
	}
	if engineFlag("opera", "AM") == countryFlag("AM") {
		t.Error("Opera AM must not get Armenia's flag")
	}
	if engineFlag("psiphon", "NL") != countryFlag("NL") || engineFlag("psiphon", "") != "🌍" {
		t.Error("psiphon flags changed")
	}
	if (Tunnel{}).engine() != "psiphon" || (Tunnel{Engine: "warp"}).engine() != "warp" {
		t.Error("engine() default")
	}
}

func TestAddLocationEngineValidation(t *testing.T) {
	a := &app{}
	old := engineBinaries
	engineBinaries = map[string]string{"opera": filepath.Join(t.TempDir(), "missing")}
	defer func() { engineBinaries = old }()
	for _, c := range []struct {
		name, engine, region, want string
	}{
		{"ok-name", "evil", "NL", "unknown engine"},
		{"ok-name", "opera", "NL", "invalid region"},
		{"ok-name", "warp", "NL", "not installed"}, // WARP ignores a country, so only the install check can fail
		{"ok-name", "opera", "EU", "not installed"},
		{"Bad Name", "opera", "EU", "invalid name"},
	} {
		code, err := a.addLocationEngine(c.name, c.engine, c.region)
		if err == nil || code != 400 || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %d %v", c, code, err)
		}
	}
}

func TestEngineInstalled(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "opera-proxy")
	os.WriteFile(bin, []byte("x"), 0o755)
	old := engineBinaries
	engineBinaries = map[string]string{"opera": bin, "psiphon": filepath.Join(dir, "none")}
	defer func() { engineBinaries = old }()
	if !engineInstalled("opera") || engineInstalled("psiphon") || engineInstalled("warp") || engineInstalled("") {
		t.Error("engineInstalled")
	}
}

// Engines that print no Psiphon notices count as active once a connection
// through their proxy works, and that answer is kept per run of the unit.
func TestLocationStatusForOtherEngines(t *testing.T) {
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer web.Close()
	socks := fakeSocks(t, map[string]string{"example.com:80": web.Listener.Addr().String()})
	_, p, _ := net.SplitHostPort(socks)
	port, _ := strconv.Atoi(p)
	tun := Tunnel{Name: "opst", Engine: "opera", Region: "EU", SocksPort: port}
	defer forgetEngineRun(tun.Name)

	if s := locationStatus(tun, unitState{}); s.State != "unknown" {
		t.Errorf("no unit: %+v", s)
	}
	if s := locationStatus(tun, unitState{Active: "failed"}); s.State != "failed" {
		t.Errorf("failed unit: %+v", s)
	}
	if s := locationStatus(tun, unitState{Active: "active", InvocationID: "run1"}); s.State != "active" || s.Region != "" {
		t.Errorf("working proxy: %+v", s)
	}
	// A new run (different invocation id) is looked at again, here with nothing listening.
	tun.SocksPort = 1
	forgetEngineRun(tun.Name)
	if s := locationStatus(tun, unitState{Active: "active", InvocationID: "run2"}); s.State != "connecting" {
		t.Errorf("dead proxy: %+v", s)
	}
}

// The dashboard's add form offers every engine, hands the browser each
// engine's region list, and names the engine under each location.
func TestDashboardRendersEngines(t *testing.T) {
	for _, lang := range []string{"en", "fa", "ar", "ru", "zh"} {
		r := httptest.NewRequest("GET", "/?lang="+lang, nil)
		w := httptest.NewRecorder()
		regions := []regionOpt{{Code: "", Label: "Any (no preference)"}, {Code: "NL", Label: "Netherlands"}}
		enginesJSON, _ := json.Marshal(enginePickerData(regions))
		data := withLang(r, map[string]any{
			"Tunnels": []row{{Name: "eu1", Engine: "opera", EngineLabel: "Opera", Region: "Europe", SocksPort: 19001, Status: "active", StatusClass: "active"}},
			"Regions": regions, "Engines": engineList, "EnginesJSON": template.JS(enginesJSON),
			"CurrentVersion": "x", "CoreVersion": "", "LatestVersion": "", "UpdateAvailable": false,
		})
		if err := tmpl.ExecuteTemplate(w, "dashboard.html", data); err != nil {
			t.Fatalf("%s: %v", lang, err)
		}
		body := w.Body.String()
		for _, want := range []string{
			`id="engine"`, `<option value="psiphon">Psiphon</option>`, `<option value="warp">WARP</option>`,
			`<option value="opera">Opera</option>`, `<option value="hola">Hola</option>`,
			`"warp":{"label":"WARP","noRegion":true`, `"Code":"AM","Label":"Americas"`, `"Code":"GB","Label":"United Kingdom"`,
			`>Opera</div>`,
			`<option value="hola-warp">Hola &#43; WARP</option>`, `"hola-warp":{"label":"Hola + WARP"`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: page lacks %s", lang, want)
			}
		}
	}
}

func withTraceURL(t *testing.T, u string) {
	withLookups(t, countryLookup{u, parseCountryTrace})
}

func withLookups(t *testing.T, l ...countryLookup) {
	old := countryLookups
	countryLookups = l
	t.Cleanup(func() { countryLookups = old })
}

func traceServer(t *testing.T, body string) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cdn-cgi/trace" {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// The exit country comes from Cloudflare's trace page, read through the
// location's own proxy.
func TestFetchExitCountry(t *testing.T) {
	srv := traceServer(t, "fl=1\nip=203.0.113.9\nloc=nl\ncolo=AMS\nwarp=off\n")
	socks := fakeSocks(t, map[string]string{"trace.test:80": srv.Listener.Addr().String()})
	withTraceURL(t, "http://trace.test/cdn-cgi/trace")
	if got := fetchExitCountry(socks); got != "NL" {
		t.Errorf("country = %q", got)
	}
	withTraceURL(t, "http://trace.test/nothing") // not the trace page
	if got := fetchExitCountry(socks); got != "" {
		t.Errorf("unreadable page gave %q", got)
	}
	withTraceURL(t, "http://trace.test/cdn-cgi/trace")
	if got := fetchExitCountry("127.0.0.1:1"); got != "" { // nothing listens
		t.Errorf("dead proxy gave %q", got)
	}
	bad := traceServer(t, "loc=XYZ\nloc=\n")
	socks2 := fakeSocks(t, map[string]string{"trace.test:80": bad.Listener.Addr().String()})
	if got := fetchExitCountry(socks2); got != "" {
		t.Errorf("a malformed country gave %q", got)
	}
}

// Hola: the flag is there at once (the country that was picked), then the real
// exit country from the trace replaces it. Opera and WARP show it once known.
func TestEngineExitCountryOnTheDashboard(t *testing.T) {
	trace := traceServer(t, "ip=203.0.113.9\nloc=DE\n")
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer web.Close()
	socks := fakeSocks(t, map[string]string{
		"example.com:443": web.Listener.Addr().String(),
		"trace.test:80":   trace.Listener.Addr().String(),
	})
	withTraceURL(t, "http://trace.test/cdn-cgi/trace")
	_, p, _ := net.SplitHostPort(socks)
	port, _ := strconv.Atoi(p)

	wait := func(tun Tunnel, id, want string) tunnelInfo {
		deadline := time.Now().Add(5 * time.Second)
		for {
			engineRunMu.Lock()
			if e, ok := engineRunCache[tun.Name]; ok {
				e.at = time.Time{} // force a fresh read
				engineRunCache[tun.Name] = e
			}
			engineRunMu.Unlock()
			info := locationStatus(tun, unitState{Active: "active", InvocationID: id})
			if info.Region == want || time.Now().After(deadline) {
				return info
			}
			time.Sleep(50 * time.Millisecond)
		}
	}

	hola := Tunnel{Name: "hflag", Engine: "hola", Region: "GB", SocksPort: port}
	defer forgetEngineRun(hola.Name)
	if first := locationStatus(hola, unitState{Active: "active", InvocationID: "r1"}); first.State != "active" || first.Region != "GB" {
		t.Errorf("hola before the lookup: %+v (the picked country must show at once)", first)
	}
	if got := wait(hola, "r1", "DE"); got.Region != "DE" {
		t.Errorf("hola after the lookup: %+v (the real country replaces the picked one)", got)
	}
	// A restart is a new run: asked-for country again until the trace answers.
	if again := locationStatus(hola, unitState{Active: "active", InvocationID: "r2"}); again.Region != "GB" && again.Region != "DE" {
		t.Errorf("hola after a restart: %+v", again)
	}

	opera := Tunnel{Name: "oflag", Engine: "opera", Region: "EU", SocksPort: port}
	defer forgetEngineRun(opera.Name)
	if first := locationStatus(opera, unitState{Active: "active", InvocationID: "r1"}); first.Region != "" {
		t.Errorf("opera has no country before the lookup: %+v", first)
	}
	if got := wait(opera, "r1", "DE"); got.Region != "DE" {
		t.Errorf("opera after the lookup: %+v", got)
	}
}

// A source that can't be reached or understood is skipped for the next one.
func TestFetchExitCountryFallsBack(t *testing.T) {
	dead := traceServer(t, "no country here")
	json := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ip":"203.0.113.9","country":"fr"}`))
	}))
	defer json.Close()
	socks := fakeSocks(t, map[string]string{
		"first.test:80":  dead.Listener.Addr().String(),
		"second.test:80": json.Listener.Addr().String(),
	})
	withLookups(t,
		countryLookup{"http://unreachable.test/cdn-cgi/trace", parseCountryTrace}, // the proxy can't reach it
		countryLookup{"http://first.test/cdn-cgi/trace", parseCountryTrace},       // reachable, no country in it
		countryLookup{"http://second.test/", parseCountryJSON},
	)
	if got := fetchExitCountry(socks); got != "FR" {
		t.Errorf("country = %q, want FR from the third source", got)
	}
	for in, want := range map[string]string{`{"country":"NL"}`: "NL", `{"country":"nope"}`: "", `not json`: "", `{}`: ""} {
		if got := parseCountryJSON(in); got != want {
			t.Errorf("parseCountryJSON(%q) = %q", in, got)
		}
	}
}

// Hola refuses a second location from the same IP, so only one direct Hola is
// allowed; Hola + WARP reaches Hola from its own WARP address and has no limit.
func TestDirectHolaLimit(t *testing.T) {
	one := []Tunnel{{Name: "hola-gb", Engine: "hola", Region: "GB", SocksPort: 19001}}
	for _, c := range []struct {
		name string
		list []Tunnel
		add  Tunnel
		err  bool
	}{
		{"the first direct Hola", nil, Tunnel{Name: "a1", Engine: "hola"}, false},
		{"a second direct Hola", one, Tunnel{Name: "a2", Engine: "hola"}, true},
		{"Hola + WARP next to a direct Hola", one, Tunnel{Name: "a3", Engine: "hola-warp"}, false},
		{"several Hola + WARP", []Tunnel{{Name: "x1", Engine: "hola-warp"}, {Name: "x2", Engine: "hola-warp"}}, Tunnel{Name: "x3", Engine: "hola-warp"}, false},
		{"other engines are not limited", one, Tunnel{Name: "p1"}, false},
		{"a direct Hola next to Hola + WARP only", []Tunnel{{Name: "x1", Engine: "hola-warp"}}, Tunnel{Name: "a4", Engine: "hola"}, false},
		{"re-checking the one that already exists", one, Tunnel{Name: "hola-gb", Engine: "hola"}, false},
	} {
		err := checkDirectHolaLimit(c.list, c.add)
		if (err != nil) != c.err {
			t.Errorf("%s: %v", c.name, err)
		}
		if err != nil && !strings.Contains(err.Error(), "Hola + WARP") {
			t.Errorf("%s: the message should point to the Hola + WARP type: %v", c.name, err)
		}
	}
}

// Hola + WARP needs both programs on the server.
func TestEngineInstalledNeedsBothForHolaWarp(t *testing.T) {
	dir := t.TempDir()
	mk := func(n string) string { p := filepath.Join(dir, n); os.WriteFile(p, []byte("x"), 0o755); return p }
	old := engineBinaries
	defer func() { engineBinaries = old }()
	engineBinaries = map[string]string{"hola": mk("hola-proxy"), "warp": filepath.Join(dir, "missing")}
	if engineInstalled("hola-warp") {
		t.Error("without xray, Hola + WARP must not count as installed")
	}
	engineBinaries["warp"] = mk("xray")
	if !engineInstalled("hola-warp") {
		t.Error("with both programs it is installed")
	}
}

// Locations made by 1.30.0/1.30.1 as "hola-warp" keep working, as Hola + WARP.
func TestLegacyHolaOperaRunsAsHolaWarp(t *testing.T) {
	if got := (Tunnel{Engine: "hola-warp"}).engine(); got != engineHolaWarp {
		t.Errorf("legacy engine = %q", got)
	}
}

// A proxy that accepts and then says nothing takes the whole probe timeout; the
// page must not wait for it, and only one check may run at a time.
func TestSlowProxyDoesNotHoldUpTheStatus(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	tun := Tunnel{Name: "slowst", Engine: "opera", Region: "EU", SocksPort: ln.Addr().(*net.TCPAddr).Port}
	defer forgetEngineRun(tun.Name)
	start := time.Now()
	for i := 0; i < 5; i++ {
		if s := locationStatus(tun, unitState{Active: "active", InvocationID: "r"}); s.State != "connecting" {
			t.Errorf("state %q", s.State)
		}
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("the status took %v", d)
	}
}

// A SOCKS port that accepts every request but carries nothing is what Xray
// looks like when WARP does not answer: that is not "active".
func TestDeadWarpIsNotActive(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				b := make([]byte, 512)
				c.Read(b)
				c.Write([]byte{5, 0})
				c.Read(b)
				c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
				c.Read(b)
			}()
		}
	}()
	tun := Tunnel{Name: "deadwarp", Engine: "warp", SocksPort: ln.Addr().(*net.TCPAddr).Port}
	defer forgetEngineRun(tun.Name)
	for i := 0; i < 3; i++ {
		if s := locationStatus(tun, unitState{Active: "active", InvocationID: "r"}); s.State != "connecting" {
			t.Fatalf("state %q", s.State)
		}
		time.Sleep(200 * time.Millisecond)
	}
}
