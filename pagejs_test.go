package main

import (
	"os/exec"
	"strings"
	"testing"
)

// TestPageJSRuns runs the page script under Node.js with a minimal document: it must replace the UTC text of a
// <time datetime> element. An invalid Intl option throws at run time, which Go tests cannot see otherwise.
func TestPageJSRuns(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	harness := `const el={textContent:"2026-12-12 07:47:35 UTC",getAttribute:()=>"2026-12-12T07:47:35Z"};
globalThis.document={querySelectorAll:()=>[el]};
` + pageJS + `
if(el.textContent==="2026-12-12 07:47:35 UTC"||!/2026/.test(el.textContent)){throw new Error("not converted: "+el.textContent)}
console.log(el.textContent)`
	cmd := exec.Command(nodeBin, "-e", harness)
	cmd.Env = []string{"TZ=Europe/Kyiv", "LANG=en_US.UTF-8"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("page script failed: %v\n%s", err, out)
	}
	if got := strings.TrimSpace(string(out)); !strings.Contains(got, "09:47:35") {
		t.Fatalf("time not in the local zone: %q", got)
	}
}
