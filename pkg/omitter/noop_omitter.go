package omitter

import (
	"sync"

	"github.com/openshift/must-gather-clean/pkg/kube"
)

// NoopOmitter omits nothing and records the paths it was asked about. It is safe for concurrent use.
type NoopOmitter struct {
	lock  sync.Mutex
	Paths []string
}

func (n *NoopOmitter) OmitPath(path string) (bool, error) {
	n.lock.Lock()
	defer n.lock.Unlock()

	n.Paths = append(n.Paths, path)
	return false, nil
}

func (n *NoopOmitter) OmitKubeResource(resourceList *kube.ResourceListWithPath) (bool, error) {
	n.lock.Lock()
	defer n.lock.Unlock()

	n.Paths = append(n.Paths, resourceList.Path)
	return false, nil
}

func (n *NoopOmitter) OmittedKubeResourceKinds() ([]string, bool) {
	return []string{}, true
}

func (n *NoopOmitter) Report() []string {
	n.lock.Lock()
	defer n.lock.Unlock()

	return append([]string(nil), n.Paths...)
}
