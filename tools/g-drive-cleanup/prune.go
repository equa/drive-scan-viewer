package main

// prune: thin out old build installers in one folder by moving them to the drive's trash.
//
// Only files directly in the folder whose names end in one of the suffixes are looked at.
// Names must be <variant>_<build>.<suffix>; each variant (e.g. ICE_x64 and ICE_x86) is thinned
// out on its own, newest first by modified time, then by build number. A file is kept if it is
//
//   - among the --keep newest of its variant (the newest is always kept),
//   - modified less than 24 hours ago (it may still be being written),
//   - the newest of its calendar month, for the last --monthly months (0 = never, -1 = always),
//   - the newest of its year.
//
// Files with other names are never moved: they are listed in skipped_files.txt.
// Without --apply nothing is moved and nothing is written.

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const skippedName = "skipped_files.txt"

type pruneOpts struct {
	keep, monthly int
	suffixes      []string // lower case, without dot
}

type buildFile struct {
	name    string
	variant string // variant plus suffix, so ICE_1.msi and ICE_1.exe are not mixed
	build   int
	mtime   time.Time
	size    int64
	keep    bool
	reason  string
}

var buildName = regexp.MustCompile(`^(.+)_(\d+)\.([^.]+)$`)

func parseSuffixes(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		p = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(p), "."))
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func hasSuffix(name string, suffixes []string) bool {
	low := strings.ToLower(name)
	for _, s := range suffixes {
		if strings.HasSuffix(low, "."+s) {
			return true
		}
	}
	return false
}

func monthIndex(t time.Time) int { return t.Year()*12 + int(t.Month()) - 1 }

// planPrune decides what to keep. files must all have a suffix from opts; it returns the
// recognised files (keep and reason set) and the names it does not recognise.
func planPrune(files []buildFile, opts pruneOpts, now time.Time) ([]buildFile, []string) {
	byVariant := map[string][]buildFile{}
	var skipped []string
	for _, f := range files {
		m := buildName.FindStringSubmatch(f.name)
		if m == nil {
			skipped = append(skipped, f.name)
			continue
		}
		b, err := strconv.Atoi(m[2])
		if err != nil {
			skipped = append(skipped, f.name)
			continue
		}
		f.variant, f.build = m[1]+"."+strings.ToLower(m[3]), b
		byVariant[f.variant] = append(byVariant[f.variant], f)
	}
	var out []buildFile
	for _, fl := range byVariant {
		sort.Slice(fl, func(i, j int) bool { // newest first
			if !fl[i].mtime.Equal(fl[j].mtime) {
				return fl[i].mtime.After(fl[j].mtime)
			}
			return fl[i].build > fl[j].build
		})
		years, months := map[int]bool{}, map[int]bool{}
		for i := range fl {
			f := &fl[i]
			var why []string
			if i == 0 {
				why = append(why, "newest")
			} else if i < opts.keep {
				why = append(why, fmt.Sprintf("newest %d", opts.keep))
			}
			if now.Sub(f.mtime) < 24*time.Hour {
				why = append(why, "modified < 24 h ago")
			}
			if mi := monthIndex(f.mtime); (opts.monthly < 0 || monthIndex(now)-mi < opts.monthly) && !months[mi] {
				months[mi] = true
				why = append(why, "month "+f.mtime.Format("2006-01"))
			}
			if y := f.mtime.Year(); !years[y] {
				years[y] = true
				why = append(why, "year "+strconv.Itoa(y))
			}
			f.keep, f.reason = len(why) > 0, strings.Join(why, ", ")
		}
		out = append(out, fl...)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].variant != out[j].variant {
			return out[i].variant < out[j].variant
		}
		return out[i].mtime.After(out[j].mtime) || out[i].mtime.Equal(out[j].mtime) && out[i].build > out[j].build
	})
	sort.Strings(skipped)
	return out, skipped
}

func readFolder(dir string, suffixes []string) ([]buildFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []buildFile
	for _, e := range entries {
		if !e.Type().IsRegular() || !hasSuffix(e.Name(), suffixes) {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			return nil, err
		}
		files = append(files, buildFile{name: e.Name(), mtime: fi.ModTime(), size: fi.Size()})
	}
	return files, nil
}

func gb(n int64) string { return fmt.Sprintf("%.1f GB", float64(n)/1e9) }

func printPlan(w io.Writer, plan []buildFile, list bool) (int, int64) {
	type sum struct {
		n, kept, trash  int
		size, trashSize int64
	}
	var order []string
	sums := map[string]*sum{}
	var nTrash int
	var trashSize int64
	for _, f := range plan {
		s := sums[f.variant]
		if s == nil {
			s = &sum{}
			sums[f.variant] = s
			order = append(order, f.variant)
		}
		s.n++
		s.size += f.size
		if f.keep {
			s.kept++
		} else {
			s.trash++
			s.trashSize += f.size
			nTrash++
			trashSize += f.size
		}
		if list {
			what := "trash"
			if f.keep {
				what = "keep "
			}
			fmt.Fprintf(w, "%s  %s  %9s  %s  %s\n", what, f.mtime.Format("2006-01-02 15:04"), fmt.Sprintf("%.0f MB", float64(f.size)/1e6), f.name, f.reason)
		}
	}
	if list && len(plan) > 0 {
		fmt.Fprintln(w)
	}
	fmt.Fprintf(w, "%-40s %6s %6s %6s %10s %10s\n", "variant", "files", "keep", "trash", "size", "trash")
	for _, v := range order {
		s := sums[v]
		fmt.Fprintf(w, "%-40s %6d %6d %6d %10s %10s\n", v, s.n, s.kept, s.trash, gb(s.size), gb(s.trashSize))
	}
	return nTrash, trashSize
}

const pruneUsage = `

Moves old build installers in ONE folder (not its subfolders) to the drive's trash.
Names must be <variant>_<build>.<suffix>; each variant is thinned out on its own.
Kept: the --keep newest, files modified less than 24 hours ago, the newest per month
for the last --monthly months, and the newest per year. The newest is never moved.
Other names are never moved; they are listed in skipped_files.txt.
Without --apply it only shows what it would do.

Options:`

func runPrune(args []string, yes bool, stdout io.Writer, now time.Time) int {
	fs := flag.NewFlagSet("prune", flag.ContinueOnError)
	fs.SetOutput(stdout)
	dir := fs.String("dir", ".", "the folder to thin out")
	keep := fs.Int("keep", 7, "keep the newest `N` of each variant (at least 1)")
	monthly := fs.Int("monthly", 12, "keep the newest per month for the last `N` months; 0 never, -1 always")
	suffix := fs.String("suffix", "msi", "file `suffixes` to look at, comma separated")
	apply := fs.Bool("apply", false, "move the files; without it nothing is changed")
	list := fs.Bool("list", false, "list every file with keep/trash and the reason")
	fs.BoolVar(&yes, "y", yes, "do not ask before moving")
	fs.Usage = func() {
		fmt.Fprintln(stdout, "Usage: "+progName()+" prune [options]"+pruneUsage)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stdout, "error: unexpected argument %q (use --dir)\n", fs.Arg(0))
		return 2
	}
	opts := pruneOpts{keep: max(*keep, 1), monthly: *monthly, suffixes: parseSuffixes(*suffix)}
	if len(opts.suffixes) == 0 {
		fmt.Fprintln(stdout, "error: no suffix given")
		return 2
	}
	abs, err := filepath.Abs(*dir)
	if err != nil {
		fmt.Fprintln(stdout, "error: "+err.Error())
		return 1
	}
	files, err := readFolder(abs, opts.suffixes)
	if err != nil {
		fmt.Fprintln(stdout, "error: "+err.Error())
		return 1
	}
	plan, skipped := planPrune(files, opts, now)
	root, rootErr := findRoot(abs)

	fmt.Fprintf(stdout, "%s\nkeep %d, monthly %d, suffix %s\n\n", abs, opts.keep, opts.monthly, strings.Join(opts.suffixes, ","))
	nTrash, trashSize := printPlan(stdout, plan, *list)
	fmt.Fprintf(stdout, "\n%d of %d files to the trash, %s\n", nTrash, len(plan), gb(trashSize))
	if len(skipped) > 0 {
		fmt.Fprintf(stdout, "%d files skipped, names not <variant>_<build>.<suffix>:\n", len(skipped))
		for _, s := range skipped {
			fmt.Fprintln(stdout, "    "+s)
		}
	}
	if rootErr != nil {
		fmt.Fprintln(stdout, "\nwarning: "+rootErr.Error())
	}
	if !*apply {
		fmt.Fprintln(stdout, "\nNothing moved: this was a preview. Add --apply to move the files.")
		return 0
	}
	if rootErr != nil {
		return 1
	}
	if nTrash == 0 && len(skipped) == 0 {
		return 0
	}
	if nTrash > 0 && !yes && !ask(fmt.Sprintf("Move %d files (%s) in %s to %s?", nTrash, gb(trashSize), abs, trashDir)) {
		return 0
	}
	if len(skipped) > 0 {
		if err := writeSkipped(abs, root, skipped); err != nil {
			fmt.Fprintln(stdout, "error: "+err.Error())
			return 1
		}
		fmt.Fprintf(stdout, "%d skipped files listed in %s\n", len(skipped), filepath.Join(abs, skippedName))
	}
	var failed int
	for _, f := range plan {
		if f.keep {
			continue
		}
		p := filepath.Join(abs, f.name)
		// look again right before the move: the folder may have changed since it was read
		if fi, err := os.Stat(p); err != nil || !fi.ModTime().Equal(f.mtime) {
			fmt.Fprintf(stdout, "not moved, changed since it was read: %s\n", f.name)
			failed++
			continue
		}
		if _, err := putAway(p, root, trashDir); err != nil {
			fmt.Fprintln(stdout, "error: "+err.Error())
			failed++
		}
	}
	fmt.Fprintf(stdout, "Moved %d files to %s.\n", nTrash-failed, trashDir)
	if failed > 0 {
		fmt.Fprintf(stdout, "%d could not be moved.\n", failed)
		return 1
	}
	return 0
}

// writeSkipped lists the skipped names in the folder and notes it in the trash's cleanup.log.
func writeSkipped(dir, root string, skipped []string) error {
	newline := "\n"
	if windows {
		newline = "\r\n"
	}
	text := "# " + time.Now().Format("2006-01-02T15:04:05") + " g-drive-cleanup prune: not <variant>_<build>.<suffix>, never moved" + newline
	text += strings.Join(skipped, newline) + newline
	path := filepath.Join(dir, skippedName)
	if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
		return err
	}
	return writeLog(filepath.Join(root, trashDir), "PRUNE-SKIPPED", dir,
		filepath.Join(dir, fmt.Sprintf("%s (%d files)", skippedName, len(skipped))), root)
}
