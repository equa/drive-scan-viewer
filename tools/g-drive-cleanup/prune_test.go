package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

var pruneNow = time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)

func day(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02", s, time.Local)
	if err != nil {
		panic(err)
	}
	return t.Add(10 * time.Hour)
}

func kept(plan []buildFile) map[string]bool {
	m := map[string]bool{}
	for _, f := range plan {
		m[f.name] = f.keep
	}
	return m
}

func TestPlanPruneRules(t *testing.T) {
	files := []buildFile{
		{name: "ICE_100.msi", mtime: day("2024-03-01")},
		{name: "ICE_101.msi", mtime: day("2024-11-20")}, // newest of 2024
		{name: "ICE_200.msi", mtime: day("2026-01-05")},
		{name: "ICE_201.msi", mtime: day("2026-01-20")}, // newest of 2026-01, but outside 6 months
		{name: "ICE_300.msi", mtime: day("2026-07-01")},
		{name: "ICE_301.msi", mtime: day("2026-07-15")}, // newest of 2026-07
		{name: "ICE_400.msi", mtime: day("2026-11-01")},
		{name: "ICE_401.msi", mtime: day("2026-11-02")},
		{name: "ICE_402.msi", mtime: day("2026-11-03")},
		{name: "ICE_403.msi", mtime: day("2026-12-03")}, // newest
		{name: "ICE_x64_403.MSI", mtime: day("2025-02-02")},
		{name: "readme.msi", mtime: day("2026-01-01")},
	}
	plan, skipped := planPrune(files, pruneOpts{keep: 2, monthly: 6}, pruneNow)
	want := map[string]bool{
		"ICE_100.msi": false, "ICE_101.msi": true, "ICE_200.msi": false, "ICE_201.msi": false,
		"ICE_300.msi": false, "ICE_301.msi": true, "ICE_400.msi": false, "ICE_401.msi": false,
		"ICE_402.msi": true, "ICE_403.msi": true, "ICE_x64_403.MSI": true,
	}
	got := kept(plan)
	for name, w := range want {
		if got[name] != w {
			t.Errorf("%s: keep = %v, want %v", name, got[name], w)
		}
	}
	if len(skipped) != 1 || skipped[0] != "readme.msi" {
		t.Errorf("skipped = %v", skipped)
	}

	// 2026-01 is kept with -1 (always), no month at all with 0
	if !kept(must2(planPrune(files, pruneOpts{keep: 2, monthly: -1}, pruneNow)))["ICE_201.msi"] {
		t.Error("monthly -1 should keep the newest of 2026-01")
	}
	if kept(must2(planPrune(files, pruneOpts{keep: 2, monthly: 0}, pruneNow)))["ICE_301.msi"] {
		t.Error("monthly 0 should not keep the newest of 2026-07")
	}
}

func must2(plan []buildFile, _ []string) []buildFile { return plan }

func TestPlanPruneNewestAndRecent(t *testing.T) {
	files := []buildFile{
		{name: "A_1.msi", mtime: pruneNow.Add(-2 * time.Hour)},
		{name: "A_2.msi", mtime: pruneNow.Add(-3 * time.Hour)},
		{name: "A_3.msi", mtime: pruneNow.Add(-48 * time.Hour)},
		{name: "A_4.msi", mtime: pruneNow.Add(-49 * time.Hour)},
	}
	got := kept(must2(planPrune(files, pruneOpts{keep: 1, monthly: 0}, pruneNow)))
	// A_1 newest (and of its year), A_2 < 24 h, A_3 and A_4 go
	if !got["A_1.msi"] || !got["A_2.msi"] || got["A_3.msi"] || got["A_4.msi"] {
		t.Errorf("got %v", got)
	}
	// same mtime: higher build number counts as newer
	files = []buildFile{{name: "B_9.msi", mtime: day("2020-01-01")}, {name: "B_10.msi", mtime: day("2020-01-01")}}
	got = kept(must2(planPrune(files, pruneOpts{keep: 1, monthly: 0}, pruneNow)))
	if !got["B_10.msi"] || got["B_9.msi"] {
		t.Errorf("tie: got %v", got)
	}
}

func TestPruneApply(t *testing.T) {
	root := drive(t, "latestBuild/trunk/ICE/sub/ICE_1.msi", "latestBuild/trunk/ICE/notes.txt")
	dir := at(root, "latestBuild/trunk/ICE")
	for name, d := range map[string]string{
		"ICE_1.msi": "2025-03-01", "ICE_2.msi": "2025-04-01", "ICE_3.msi": "2025-05-01",
		"ICE_4.msi": "2026-11-30", "ICE_5.exe": "2025-03-01", "odd.msi": "2025-03-01",
	} {
		p := filepath.Join(dir, name)
		must(t, os.WriteFile(p, []byte(name), 0o666))
		must(t, os.Chtimes(p, day(d), day(d)))
	}
	var out bytes.Buffer
	args := []string{"--dir", dir, "--keep", "1", "--monthly", "0"}

	// preview changes nothing
	if code := runPrune(args, false, &out, pruneNow); code != 0 {
		t.Fatalf("preview exit %d: %s", code, out.String())
	}
	wantExists(t, filepath.Join(dir, "ICE_1.msi"), true)
	wantExists(t, filepath.Join(dir, skippedName), false)
	if !strings.Contains(out.String(), "Nothing moved") {
		t.Errorf("preview output: %s", out.String())
	}

	out.Reset()
	if code := runPrune(append(args, "--apply"), true, &out, pruneNow); code != 0 {
		t.Fatalf("apply exit %d: %s", code, out.String())
	}
	// ICE_4 newest, ICE_3 newest of 2025; ICE_1, ICE_2 go; other suffix, subfolder and odd name stay
	for name, there := range map[string]bool{"ICE_1.msi": false, "ICE_2.msi": false, "ICE_3.msi": true,
		"ICE_4.msi": true, "ICE_5.exe": true, "odd.msi": true, "notes.txt": true, "sub/ICE_1.msi": true} {
		wantExists(t, filepath.Join(dir, filepath.FromSlash(name)), there)
	}
	wantExists(t, at(root, trashDir+"/latestBuild/trunk/ICE/ICE_1.msi"), true)
	wantExists(t, at(root, trashDir+"/latestBuild/trunk/ICE/ICE_2.msi"), true)

	skippedText, err := os.ReadFile(filepath.Join(dir, skippedName))
	must(t, err)
	if !strings.Contains(string(skippedText), "odd.msi") {
		t.Errorf("%s: %s", skippedName, skippedText)
	}
	log, err := os.ReadFile(at(root, trashDir+"/"+logName))
	must(t, err)
	if !strings.Contains(string(log), "\tPRUNE-SKIPPED\tlatestBuild/trunk/ICE\t") ||
		!strings.Contains(string(log), "\tTRASH\tlatestBuild/trunk/ICE/ICE_1.msi\t") {
		t.Errorf("log:\n%s", log)
	}

	// the usual restore brings a pruned file back
	if _, err := restore(filepath.Join(dir, "ICE_1.msi"), root); err != nil {
		t.Fatal(err)
	}
	wantExists(t, filepath.Join(dir, "ICE_1.msi"), true)
}

func TestPruneOutsideDrive(t *testing.T) {
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "A_1.msi"), nil, 0o666))
	must(t, os.WriteFile(filepath.Join(dir, "A_2.msi"), nil, 0o666))
	must(t, os.Chtimes(filepath.Join(dir, "A_1.msi"), day("2020-01-01"), day("2020-01-01")))
	must(t, os.Chtimes(filepath.Join(dir, "A_2.msi"), day("2020-01-02"), day("2020-01-02")))
	var out bytes.Buffer
	if code := runPrune([]string{"--dir", dir, "--keep", "1", "--apply"}, true, &out, pruneNow); code == 0 {
		t.Errorf("apply outside a drive should fail: %s", out.String())
	}
	wantExists(t, filepath.Join(dir, "A_1.msi"), true)
}

// Running again on what is left, at the same time, with the same or looser rules trashes nothing;
// stricter rules only trash more.
func TestPruneRerun(t *testing.T) {
	var files []buildFile
	for i := 0; i < 900; i++ { // a build about every 2.5 days for ~6 years, two variants
		m := pruneNow.Add(-time.Duration(i*60+i%7) * time.Hour)
		files = append(files, buildFile{name: "A_" + strconv.Itoa(5000-i) + ".msi", mtime: m},
			buildFile{name: "B_" + strconv.Itoa(5000-i) + ".msi", mtime: m.Add(-time.Hour)})
	}
	left := func(plan []buildFile) (out []buildFile) {
		for _, f := range plan {
			if f.keep {
				out = append(out, buildFile{name: f.name, mtime: f.mtime})
			}
		}
		return out
	}
	trashed := func(plan []buildFile) (n int) {
		for _, f := range plan {
			if !f.keep {
				n++
			}
		}
		return n
	}
	for _, o := range []pruneOpts{{keep: 7, monthly: 12}, {keep: 3, monthly: 0}, {keep: 1, monthly: -1}} {
		rest := left(must2(planPrune(files, o, pruneNow)))
		for _, looser := range []pruneOpts{o, {keep: o.keep + 5, monthly: o.monthly}, {keep: o.keep, monthly: -1}} {
			if n := trashed(must2(planPrune(rest, looser, pruneNow))); n != 0 {
				t.Errorf("%+v then %+v: %d more trashed", o, looser, n)
			}
		}
	}
	// a month later, same rules: newer builds and the moving 12-month window trash more
	rest := left(must2(planPrune(files, pruneOpts{keep: 7, monthly: 12}, pruneNow)))
	later := pruneNow.AddDate(0, 1, 0)
	for i := 0; i < 12; i++ {
		rest = append(rest, buildFile{name: "A_" + strconv.Itoa(6000+i) + ".msi", mtime: later.Add(-time.Duration(i) * 48 * time.Hour)})
	}
	t.Logf("a month later: %d more trashed", trashed(must2(planPrune(rest, pruneOpts{keep: 7, monthly: 12}, later))))
}
