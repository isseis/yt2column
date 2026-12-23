//go:build !darwin && !(linux && (amd64 || arm64))

package terminal

// settings is empty where terminals cannot be handled. Open always fails
// there, so no Terminal exists and the other functions are never reached.
type settings struct{}

func readSettings(uintptr) (settings, error) { return settings{}, ErrUnsupported }

func writeSettings(uintptr, settings) error { return ErrUnsupported }

func keySettings(saved settings) settings { return saved }

func resumeOutput(uintptr) error { return ErrUnsupported }

func discardInput(uintptr) error { return ErrUnsupported }

func readInput(uintptr, []byte) (int, error) { return 0, ErrUnsupported }

func readSize(uintptr) (Size, error) { return Size{}, ErrUnsupported }

func readForegroundGroup(uintptr) (int, error) { return 0, ErrUnsupported }
