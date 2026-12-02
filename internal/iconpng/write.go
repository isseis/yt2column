package iconpng

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// dirMode is the mode of a directory the tool has to create.
const dirMode = 0o750

// staged is a file written to a temporary name next to its destination.
type staged struct {
	tmp  string
	dest string
	rel  string
}

// writeAll replaces the eight PNGs and then the hash record with the
// verified results.
//
// Contract: every file is first written whole to a temporary file in its own
// directory; only when all nine are staged are they renamed over their
// destinations, PNGs first and the record last. A staging failure removes the
// staged files and leaves the work tree as it was. A rename failure reports
// which files were replaced and which were not. Temporary files are removed
// on every failing path. The record's SVG hashes are those of the bytes Run
// read once, and each PNG's hash is that of the bytes written.
func writeAll(extDir string, svgs map[string][]byte, pngs map[string][]byte) error {
	paths := make([]string, 0, len(pngs))
	for rel := range pngs {
		paths = append(paths, rel)
	}
	slices.Sort(paths)

	record := recordBytes(svgs, pngs)
	var files []staged
	cleanup := func() {
		for _, f := range files {
			_ = os.Remove(f.tmp)
		}
	}
	stage := func(rel string, data []byte, pattern string) error {
		dest := filepath.Join(extDir, filepath.FromSlash(rel))
		dir := filepath.Dir(dest)
		if err := os.MkdirAll(dir, dirMode); err != nil {
			return err
		}
		f, err := os.CreateTemp(dir, pattern)
		if err != nil {
			return err
		}
		tmp := f.Name()
		files = append(files, staged{tmp: tmp, dest: dest, rel: rel})
		_, werr := f.Write(data)
		if werr == nil {
			werr = f.Sync()
		}
		cerr := f.Close()
		if werr != nil {
			return werr
		}
		if cerr != nil {
			return cerr
		}
		return os.Chmod(tmp, 0o644) //nolint:gosec // repository files are world-readable like the rest of the tree
	}
	for _, rel := range paths {
		if err := stage(rel, pngs[rel], ".iconpng-*.png"); err != nil {
			cleanup()
			return fmt.Errorf("%w: staging %s: %w (nothing was replaced)", ErrWrite, rel, err)
		}
	}
	if err := stage(recordFile, record, ".iconpng-*.tmp"); err != nil {
		cleanup()
		return fmt.Errorf("%w: staging %s: %w (nothing was replaced)", ErrWrite, recordFile, err)
	}
	for i, f := range files {
		if err := os.Rename(f.tmp, f.dest); err != nil {
			var done, todo []string
			for j, g := range files {
				if j < i {
					done = append(done, g.rel)
				} else {
					todo = append(todo, g.rel)
				}
			}
			cleanup()
			return fmt.Errorf("%w: replacing %s: %w\nreplaced: %s\nnot replaced: %s\n"+
				"check `git status`, then restore with `git checkout` or run `make icons` again",
				ErrWrite, f.rel, err, joinOrNone(done), joinOrNone(todo))
		}
	}
	return nil
}

func joinOrNone(s []string) string {
	if len(s) == 0 {
		return "(none)"
	}
	return strings.Join(s, ", ")
}

// recordBytes builds the content of SHA256SUMS: one line per file, the
// lowercase hexadecimal SHA-256, two spaces, and the path relative to the
// extension directory, in byte order of the path, each line ending in LF. It
// is the format `shasum -a 256` prints.
func recordBytes(svgs map[string][]byte, pngs map[string][]byte) []byte {
	hashes := make(map[string]string, len(svgs)+len(pngs))
	for _, v := range variants {
		hashes[v.svg] = hashHex(svgs[v.name])
	}
	for rel, data := range pngs {
		hashes[rel] = hashHex(data)
	}
	paths := make([]string, 0, len(hashes))
	for rel := range hashes {
		paths = append(paths, rel)
	}
	slices.Sort(paths)
	var b strings.Builder
	for _, rel := range paths {
		fmt.Fprintf(&b, "%s  %s\n", hashes[rel], rel)
	}
	return []byte(b.String())
}
