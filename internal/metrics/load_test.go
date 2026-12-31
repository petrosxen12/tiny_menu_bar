package metrics

import (
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"loadavg": "0.49 0.23 0.19 1/1461 177079", "bad": "?"})
	if got, err := readLoad(filepath.Join(root, "loadavg")); err != nil || got != (Reading{Short: "0.49", Detail: "0.49 0.23 0.19"}) {
		t.Errorf("readLoad() = %+v, %v", got, err)
	}
	if _, err := readLoad(filepath.Join(root, "bad")); err == nil {
		t.Error("want an error for unexpected content")
	}
}
