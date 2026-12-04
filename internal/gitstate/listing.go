package gitstate

import "strings"

// ParseIgnoredListing accepts only the shape of git ls-files -z --others
// --ignored output: items that each end in NUL, none empty and none twice,
// each a relative path whose elements are neither empty nor "." nor "..". An
// item with one trailing "/" is a directory item (a nested repository git
// lists as one item). Anything else fails the whole listing with
// ErrIgnoredListing; nothing is repaired or skipped. An empty output is a
// listing with no item.
func ParseIgnoredListing(out []byte) (files, dirs []string, err error) {
	if len(out) == 0 {
		return nil, nil, nil
	}
	if out[len(out)-1] != 0 {
		return nil, nil, ErrIgnoredListing
	}
	seen := make(map[string]struct{})
	for item := range strings.SplitSeq(string(out[:len(out)-1]), "\x00") {
		if _, dup := seen[item]; dup {
			return nil, nil, ErrIgnoredListing
		}
		seen[item] = struct{}{}
		p, isDir := strings.CutSuffix(item, "/")
		if !ValidListedPath(p) {
			return nil, nil, ErrIgnoredListing
		}
		if isDir {
			dirs = append(dirs, p)
		} else {
			files = append(files, p)
		}
	}
	return files, dirs, nil
}

// ValidListedPath accepts a relative path with no empty, ".", or ".."
// element; an empty path, a leading "/", and "//" each make an empty element.
// It is the path rule of ParseIgnoredListing, for a caller that reads another
// git listing of work-tree paths by the same rule.
func ValidListedPath(p string) bool {
	for elem := range strings.SplitSeq(p, "/") {
		if elem == "" || elem == "." || elem == ".." {
			return false
		}
	}
	return true
}
