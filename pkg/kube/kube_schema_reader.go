package kube

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

var NoKubernetesResourceError = errors.New("not a k8s resource")

// ReadKubernetesResourceFromPath tries to read a kubernetes resource from the file.
// it will return a NoKubernetesResourceError in case it's not a yml/yaml or json file or when it is not able to parse it into a known schema.
// Otherwise, it will always return a list resource which either contains the list of the advertised Kind and ApiVersion (which is set then),
// or alternatively just a single Item with Kind and ApiVersion being empty.
func ReadKubernetesResourceFromPath(path string) (*ResourceListWithPath, error) {
	return ReadKubernetesResourceOfKindsFromPath(path, nil)
}

// ReadKubernetesResourceOfKindsFromPath behaves like ReadKubernetesResourceFromPath for the files in which a resource
// of one of the given kinds may be found. For any other file it returns a NoKubernetesResourceError without parsing
// it, which is what makes it cheaper: parsing is by far the most expensive step. A nil kinds parses every file.
func ReadKubernetesResourceOfKindsFromPath(path string, kinds []string) (*ResourceListWithPath, error) {
	var unmarshaller ResourceUnmarshaller
	switch {
	case strings.HasSuffix(path, ".yml") || strings.HasSuffix(path, ".yaml"):
		unmarshaller = yaml.Unmarshal
	case strings.HasSuffix(path, ".json"):
		unmarshaller = json.Unmarshal
	default:
		return nil, NoKubernetesResourceError
	}

	input, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	if kinds != nil && !mayContainKind(input, kinds) {
		return nil, NoKubernetesResourceError
	}

	var resource Resource
	err = unmarshaller(input, &resource)
	if err != nil {
		return nil, NoKubernetesResourceError
	}

	if resource.Kind == "" || resource.ApiVersion == "" {
		return nil, NoKubernetesResourceError
	}

	var resourceList ResourceList
	// check if the input was a list type
	if strings.HasSuffix(resource.Kind, "List") && resource.ApiVersion == "v1" {
		err = unmarshaller(input, &resourceList)
		if err != nil {
			return nil, err
		}
	} else {
		resourceList = ResourceList{Items: []Resource{resource}}
	}

	return &ResourceListWithPath{
		ResourceList: resourceList,
		Path:         path,
	}, nil
}

// obscuredScalarMarkers are the notations with which yaml or json can spell a string differently from its value:
// escape sequences, escaped line breaks and tags (!!binary is base64, tag names can themselves be escaped).
var obscuredScalarMarkers = [][]byte{
	[]byte(`\x`), []byte(`\u`), []byte(`\U`), []byte("\\\n"), []byte("\\\r"),
	[]byte("!!"), []byte("!<"), []byte("%TAG"),
}

// mayContainKind returns false only when the input can't contain a resource of one of the given kinds, in which case
// there is no need to parse it. A kind is a single scalar, so its name must appear verbatim and delimited in the
// input, unless the input uses one of the obscuredScalarMarkers, in which case we can't tell without parsing.
func mayContainKind(input []byte, kinds []string) bool {
	for _, marker := range obscuredScalarMarkers {
		if bytes.Contains(input, marker) {
			return true
		}
	}
	for _, kind := range kinds {
		if kind == "" {
			return true
		}
		for rest, offset := input, 0; ; {
			i := bytes.Index(rest, []byte(kind))
			if i < 0 {
				break
			}
			start, end := offset+i, offset+i+len(kind)
			if (start == 0 || !isAlphanumeric(input[start-1])) && (end == len(input) || !isAlphanumeric(input[end])) {
				return true
			}
			rest, offset = input[end:], end
		}
	}
	return false
}

func isAlphanumeric(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
