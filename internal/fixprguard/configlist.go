package fixprguard

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/isseis/yt2column/internal/gitstate"
)

// mainBranch is the branch whose settings are compared even when it is not
// the current branch.
const mainBranch = "main"

// configListDigest parses the output of git config --list --show-origin -z
// (gitstate.ParseConfigList), rejecting any other shape with errConfigList,
// and digests, in order, every item except the branch settings of branches
// other than mainBranch and the branch whose name digest is branchDigest. A
// branchDigest that is not a digest is rejected rather than read as matching
// no branch.
//
// Each compared item enters the digest with its delimiters, so a setting
// without a value differs from an empty one and item boundaries are
// unambiguous; a skipped item adds nothing, so adding, changing or removing
// one leaves the digest as it was. The origin and the value are never
// interpreted.
func configListDigest(out []byte, branchDigest string) (string, error) {
	if !validHex(branchDigest, digestLength) {
		return "", errConfigList
	}
	items, err := gitstate.ParseConfigList(out, gitstate.ConfigWithOrigin)
	if err != nil {
		return "", errConfigList
	}
	h := sha256.New()
	for _, it := range items {
		if compared(it, branchDigest) {
			_, _ = h.Write(it.Raw())
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// compared reports whether the setting is compared: every setting except a
// branch setting whose subsection, as bytes, is neither mainBranch nor the
// branch whose name digest is branchDigest.
func compared(it gitstate.ConfigItem, branchDigest string) bool {
	name, ok := it.BranchName()
	if !ok {
		return true
	}
	return string(name) == mainBranch || digestString(string(name)) == branchDigest
}
