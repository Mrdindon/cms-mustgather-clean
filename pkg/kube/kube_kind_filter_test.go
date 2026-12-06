package kube

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMayContainKind(t *testing.T) {
	kinds := []string{"Secret", "Group"}
	for _, tc := range []struct {
		name     string
		input    string
		expected bool
	}{
		{"yaml", "apiVersion: v1\nkind: Secret\n", true},
		{"yaml quoted", "apiVersion: v1\nkind: 'Secret'\n", true},
		{"yaml at the end", "kind: Secret", true},
		{"json", `{"apiVersion":"v1","kind":"Secret"}`, true},
		{"list item", "items:\n- apiVersion: v1\n  kind: Group\n", true},
		{"other kind", "apiVersion: v1\nkind: Pod\n", false},
		{"part of a longer word", "apiGroups:\n- SecretList\n- Groups\n- mySecret\n", false},
		{"longer word, then the kind", "apiGroup: x\nkind: Group\n", true},
		{"lower case", "secret: x\ngroup: y\n", false},
		{"empty", "", false},
		{"unicode escape", `{"kind":"Secret"}`, true},
		{"hex escape", `kind: "\x53ecret"`, true},
		{"escaped line break", "kind: \"Sec\\\nret\"", true},
		{"binary tag", "kind: !!binary U2VjcmV0", true},
		{"verbatim tag", "kind: !<tag:yaml.org,2002:binary> U2VjcmV0", true},
		{"tag directive", "%TAG !b! tag:yaml.org,2002:bin\n---\nkind: !b!ary U2VjcmV0", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, mayContainKind([]byte(tc.input), kinds))
		})
	}

	assert.True(t, mayContainKind([]byte("kind: Pod"), []string{""}), "an empty kind can't be ruled out")
	assert.False(t, mayContainKind([]byte("kind: Secret"), []string{}))
}

// whenever a resource of one of the kinds is in a file, reading with the kinds must return what reading without returns.
func TestReadKubernetesResourceOfKinds(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"secret.yaml":     "apiVersion: v1\nkind: Secret\nmetadata:\n  namespace: a\n",
		"secret.json":     `{"apiVersion":"v1","kind":"Secret","metadata":{"namespace":"a"}}`,
		"escaped.json":    `{"apiVersion":"v1","kind":"Secret"}`,
		"binary.yaml":     "apiVersion: v1\nkind: !!binary U2VjcmV0\n",
		"secretlist.yaml": "apiVersion: v1\nkind: SecretList\nitems:\n- apiVersion: v1\n  kind: Secret\n",
		"podlist.yaml":    "apiVersion: v1\nkind: PodList\nitems:\n- apiVersion: v1\n  kind: Secret\n",
	} {
		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

		expected, err := ReadKubernetesResourceFromPath(path)
		require.NoError(t, err, name)
		actual, err := ReadKubernetesResourceOfKindsFromPath(path, []string{"Secret"})
		require.NoError(t, err, name)
		assert.Equal(t, expected, actual, name)
		assert.Equal(t, "Secret", actual.Items[0].Kind, name)
	}

	pod := filepath.Join(dir, "pod.yaml")
	require.NoError(t, os.WriteFile(pod, []byte("apiVersion: v1\nkind: Pod\n"), 0o600))
	_, err := ReadKubernetesResourceOfKindsFromPath(pod, []string{"Secret"})
	assert.ErrorIs(t, err, NoKubernetesResourceError)
	_, err = ReadKubernetesResourceOfKindsFromPath(pod, nil)
	assert.NoError(t, err)
}
