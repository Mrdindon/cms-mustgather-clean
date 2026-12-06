package omitter

import "github.com/openshift/must-gather-clean/pkg/kube"

// FileOmitter is the interface for a type which determines if a file should be included in the output
type FileOmitter interface {
	// OmitPath takes the relative path of the file and its return indicates if the file should be omitted.
	OmitPath(path string) (bool, error)
}

// KubernetesResourceOmitter is the interface for a type which determines whether a k8s resource should be omitted
type KubernetesResourceOmitter interface {
	// OmitKubeResource takes a resource list (which can contain a single resource) and returns whether the resource should be omitted.
	OmitKubeResource(resourceList *kube.ResourceListWithPath) (bool, error)
}

// Omitter is the interface for all kinds of omissions.
type Omitter interface {
	FileOmitter
	KubernetesResourceOmitter
}

// KubeResourceKindLister is optionally implemented by an Omitter which only ever omits resources of known kinds.
// It allows callers to skip the (expensive) parsing of the yaml and json files that can't contain any of them.
type KubeResourceKindLister interface {
	// OmittedKubeResourceKinds returns the kinds of the resources OmitKubeResource can omit, which is empty when
	// it never omits anything. known is false when the kinds can't be told, e.g. for an omitter of every resource.
	OmittedKubeResourceKinds() (kinds []string, known bool)
}

// ReportingOmitter adds reporting functionality to all omitters.
type ReportingOmitter interface {
	Omitter

	// Report should return all paths that were omitted
	Report() []string
}
