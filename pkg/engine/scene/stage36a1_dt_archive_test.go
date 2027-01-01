package scene

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func TestStage36A1_D_HIGH04_DTCompatRejectsArchiveAbuseAndDisguisedScripts(t *testing.T) {
	makeZip := func(entries map[string][]byte) []byte {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for name, body := range entries {
			w, err := zw.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write(body)
		}
		_ = zw.Close()
		return buf.Bytes()
	}

	validManifest := []byte(`{"schemaVersion":1,"widgetId":"demo","parameters":[]}`)

	// 1. Disguised executable script with data-x="application/json" and space-before-'>' </script >
	badScriptZip := makeZip(map[string][]byte{
		"widget-manifest.json": validManifest,
		"demo.svg":             []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><script type="text/javascript" data-x="application/json sva-widget-manifest">marker()</script ></svg>`),
	})
	rep := ValidateWidgetPackageDTCompatibility(badScriptZip)
	if rep.Compatible {
		t.Fatalf("expected disguised executable <script> to fail DT validation")
	}

	// 2. Normalized duplicate entry ("widget-manifest.json" + "./widget-manifest.json")
	dupZip := makeZip(map[string][]byte{
		"widget-manifest.json":   validManifest,
		"./widget-manifest.json": validManifest,
		"demo.svg":               []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><rect width="10" height="10"/></svg>`),
	})
	repDup := ValidateWidgetPackageDTCompatibility(dupZip)
	if repDup.Compatible {
		t.Fatalf("expected normalized duplicate ZIP entry to fail DT validation")
	}

	// 3. Multiple .svg files (unscanned first SVG bypass)
	multiSVGZip := makeZip(map[string][]byte{
		"widget-manifest.json": validManifest,
		"a.svg":                []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>marker()</script></svg>`),
		"b.svg":                []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10"/></svg>`),
	})
	repMulti := ValidateWidgetPackageDTCompatibility(multiSVGZip)
	if repMulti.Compatible {
		t.Fatalf("expected multiple primary .svg entries to fail DT validation")
	}

	// 4. Aggregate compression ratio > 50:1 (highly compressible zeros)
	bigZeros := bytes.Repeat([]byte("A"), 512*1024)
	bombZip := makeZip(map[string][]byte{
		"widget-manifest.json": validManifest,
		"demo.svg":             []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><desc>` + string(bigZeros) + `</desc></svg>`),
	})
	repBomb := ValidateWidgetPackageDTCompatibility(bombZip)
	if repBomb.Compatible {
		t.Fatalf("expected high-ratio ZIP bomb (>50:1) to fail DT validation")
	}

	// 5. Backslash / drive-letter path entry rejected
	bsZip := makeZip(map[string][]byte{
		"widget-manifest.json": validManifest,
		`sub\demo.svg`:         []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"/>`),
	})
	repBS := ValidateWidgetPackageDTCompatibility(bsZip)
	if repBS.Compatible {
		t.Fatalf("expected backslash ZIP entry path to fail DT validation")
	}

	// 6. D-ASSURE-MED-02: Self-closing <script href="data:text/javascript,..."/> and <svg:script> must fail DT validation
	for _, tc := range []struct {
		name string
		svg  string
	}{
		{"self_closing_script_href", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><script href="data:text/javascript,alert(1)"/></svg>`},
		{"namespaced_svg_script", `<svg xmlns="http://www.w3.org/2000/svg" xmlns:svg="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><svg:script>alert(1)</svg:script></svg>`},
		{"namespaced_foreign_object", `<svg xmlns="http://www.w3.org/2000/svg" xmlns:svg="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><svg:foreignObject width="10" height="10"/></svg>`},
		{"smil_set_tag", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><set attributeName="href" to="javascript:alert(1)"/></svg>`},
		{"file_uri_href", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><image href="file:///etc/passwd" width="10" height="10"/></svg>`},
		{"backslash_unc_href", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><image href="\\evil.example\share\x.png" width="10" height="10"/></svg>`},
	} {
		z := makeZip(map[string][]byte{
			"widget-manifest.json": validManifest,
			"demo.svg":             []byte(tc.svg),
		})
		r := ValidateWidgetPackageDTCompatibility(z)
		if r.Compatible {
			t.Fatalf("D-ASSURE-MED-02 regression: %s passed DT widget validation", tc.name)
		}
	}

	// 7. Positive test: clean minimal DT package passes
	goodZip := makeZip(map[string][]byte{
		"widget-manifest.json": validManifest,
		"demo.svg":             []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><rect id="r1" width="50" height="50" fill="#22c55e"/></svg>`),
	})
	repGood := ValidateWidgetPackageDTCompatibility(goodZip)
	if !repGood.Compatible {
		t.Fatalf("expected clean DT package to pass, got errors: %v", strings.Join(repGood.Errors, "; "))
	}
}
