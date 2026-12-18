package main

// A demo server for taking the README screenshots: the real templates, CSS and
// JavaScript with made-up locations (documentation-range IP addresses), so the
// pages look exactly like a working panel. It does nothing unless DEMO_ADDR is
// set. See docs/screenshots/README.md.

import (
	"encoding/json"
	"html/template"
	"net/http"
	"os"
	"sort"
	"strings"
	"testing"
)

type demoLoc struct {
	name, engine, region, exit, status string
	latency                            int
	ip                                 string
	google                             string // ok | blocked | geo
}

var demoLocs = []demoLoc{
	{"nl", "", "NL", "NL", "active", 212, "203.0.113.24", "ok"},
	{"de", "", "DE", "DE", "active", 188, "203.0.113.57", "ok"},
	{"uk", "", "GB", "GB", "active", 241, "198.51.100.12", "ok"},
	{"us", "", "US", "US", "active", 156, "198.51.100.33", "ok"},
	{"warp", "warp", "", "US", "active", 46, "198.51.100.77", "ok"},
	{"opera-eu", "opera", "EU", "NL", "active", 638, "203.0.113.140", "blocked"},
	{"hola-jp", "hola", "JP", "JP", "active", 412, "192.0.2.58", "geo"},
}

func demoRows() []row {
	var rows []row
	port := 19000
	for _, l := range demoLocs {
		eng := l.engine
		if eng == "" {
			eng = enginePsiphon
		}
		class := "active"
		if l.status == "connecting" {
			class = "connecting"
		}
		rows = append(rows, row{
			Name: l.name, Engine: eng, EngineLabel: engineLabel(eng),
			Region: engineRegionLabel(eng, l.region), SocksPort: port,
			Status: l.status, StatusClass: class,
			ExitRegion: exitRegionLabel(l.exit), ExitFlagURL: flagImageURL(l.exit),
		})
		port++
	}
	return rows
}

func TestDemoServer(t *testing.T) {
	addr := os.Getenv("DEMO_ADDR")
	if addr == "" {
		t.Skip("DEMO_ADDR not set")
	}
	rows := demoRows()
	mux := http.NewServeMux()
	mux.Handle("/static/", http.FileServer(http.FS(staticFS)))
	mux.HandleFunc("/tunnels-status", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(rows)
	})
	mux.HandleFunc("/tunnels/", func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) != 3 || parts[2] != "test" {
			http.NotFound(w, r)
			return
		}
		var loc *demoLoc
		for i := range demoLocs {
			if demoLocs[i].name == parts[1] {
				loc = &demoLocs[i]
			}
		}
		if loc == nil || loc.status != "active" {
			json.NewEncoder(w).Encode(probeResult{Error: "timeout"})
			return
		}
		res := probeResult{OK: true, LatencyMs: loc.latency, IP: loc.ip}
		if r.URL.Query().Get("mode") == "google" {
			res.Google = loc.google
			switch loc.google {
			case "blocked":
				res.Detail = "HTTP 403: Error 403 (Forbidden)!!1"
			case "geo":
				res.Detail = `page says "not supported in your"`
			}
		}
		json.NewEncoder(w).Encode(res)
	})
	mux.HandleFunc("/settings", func(w http.ResponseWriter, r *http.Request) {
		cfg := `{
  "PropagationChannelId": "0123456789ABCDEF",
  "SponsorId": "FEDCBA9876543210",
  "RemoteServerListSignaturePublicKey": "…"
}`
		data := credsTemplateData(psiphonCreds{ConfigJSON: cfg}, false, "")
		s := autoRestartSettings{Enabled: true, Every: 12, Unit: "hours", MaxLatencyMs: 300, NewIP: true, Gemini: true, MaxTries: 5, LastRun: 1766138400}
		data["AutoRestart"] = s
		data["ArSelected"] = false
		data["AutoRestartLast"] = "2026-12-19 10:00 UTC"
		data["AutoRestartNext"] = "2026-12-19 22:00 UTC"
		data["XUI"] = xuiView{Enabled: true, URL: "http://127.0.0.1:2053/panel", HasToken: true, LastSync: "2026-12-19 14:02"}
		data["TG"] = telegramView{Enabled: true, HasToken: true, BotName: "@regionhop_demo_bot", Admins: "123456789"}
		data["SSL"] = sslView{Enabled: true, Active: true, HasCert: true, CertSrc: "/root/cert/example.com/fullchain.pem",
			KeySrc: "/root/cert/example.com/privkey.pem", Subject: "CN = example.com", Expires: "Mar 12 12:00:00 2027 GMT"}
		tmpl.ExecuteTemplate(w, "settings.html", withLang(r, data))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		regions := make([]regionOpt, 0, len(regionCodes))
		for code, label := range regionCodes {
			regions = append(regions, regionOpt{Code: code, Label: label})
		}
		sort.Slice(regions, func(i, j int) bool { return regions[i].Label < regions[j].Label })
		enginesJSON, _ := json.Marshal(enginePickerData(regions))
		rec := &captureWriter{header: http.Header{}}
		tmpl.ExecuteTemplate(rec, "dashboard.html", withLang(r, map[string]any{
			"Tunnels": rows, "Regions": regions, "Engines": engineList, "EnginesJSON": template.JS(enginesJSON),
			"CurrentVersion": "1.29.1", "CoreVersion": "a1b2c3d", "LatestVersion": "", "UpdateAvailable": false,
		}))
		// Run the tests the way a user would, so the page shows real results.
		page := strings.Replace(rec.buf.String(), "</body>", `<script>
window.addEventListener("load", function () {
  var m = new URLSearchParams(location.search).get("mode");
  if (m) { var b = document.querySelector('#probe-mode-tabs button[data-mode="' + m + '"]'); if (b) b.click(); }
  setTimeout(function () { var t = document.getElementById("probe-test-all"); if (t) t.click(); }, 400);
});
</script></body>`, 1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(page))
	})
	t.Logf("demo on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		t.Fatal(err)
	}
}

type captureWriter struct {
	header http.Header
	buf    strings.Builder
}

func (c *captureWriter) Header() http.Header         { return c.header }
func (c *captureWriter) Write(b []byte) (int, error) { return c.buf.Write(b) }
func (c *captureWriter) WriteHeader(int)             {}
