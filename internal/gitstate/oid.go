package gitstate

// The hex lengths of a git object ID.
const (
	sha1OIDLength   = 40
	sha256OIDLength = 64
)

// ValidObjectID accepts a lowercase hex SHA-1 or SHA-256 object ID.
func ValidObjectID(s string) bool {
	return lowerHex(s, sha1OIDLength) || lowerHex(s, sha256OIDLength)
}

// lowerHex reports whether s is n lowercase hex digits.
func lowerHex(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for i := range len(s) {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
