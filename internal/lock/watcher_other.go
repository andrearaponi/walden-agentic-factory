//go:build !linux && !darwin

package lock

type noopDirWatcher struct{}

func newOSWatcher(dirs ...string) (DirWatcher, error) {
	return noopDirWatcher{}, nil
}

func (noopDirWatcher) Events() <-chan struct{} { return nil }
func (noopDirWatcher) Close() error            { return nil }
