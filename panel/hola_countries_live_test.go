package main

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"
)

// Runs only with REGIONHOP_LIVE_HOLA_COUNTRIES=1 (the "Hola countries" manual
// workflow): asks Hola for every country in holaRegions, one after the other,
// and prints the country the exit really is in, so countries that Hola lists
// but serves from somewhere else can be found. Nothing is asserted: the log is
// the answer.
func TestLiveHolaCountries(t *testing.T) {
	if os.Getenv("REGIONHOP_LIVE_HOLA_COUNTRIES") != "1" {
		t.Skip("REGIONHOP_LIVE_HOLA_COUNTRIES not set")
	}
	hb := os.Getenv("HOLA_BIN")
	if hb == "" {
		t.Skip("HOLA_BIN not set")
	}
	for _, r := range holaRegions {
		internal, _ := freeLoopbackPort()
		var out bytes.Buffer
		cmd := exec.Command(hb, holaArgs(Tunnel{Region: r.Code}, internal, 0)...)
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		port, _ := freeLoopbackPort()
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		go serveSocksBridge(ln, fmt.Sprintf("127.0.0.1:%d", internal))

		result := "NO TRAFFIC in 60s"
		for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Second) {
			if probeTCP(addr).OK {
				result = fmt.Sprintf("exit %s, ip %s", fetchExitCountry(addr), fetchExitIP(addr))
				break
			}
		}
		cmd.Process.Kill()
		cmd.Wait()
		ln.Close()
		t.Logf("asked %s (%s): %s", r.Code, r.Label, result)
		time.Sleep(4 * time.Second) // Hola limits registrations per address
	}
}
