package metrics

import (
	"testing"
)

func TestDisk(t *testing.T) {
	if got, err := readDisk("/"); err != nil || got.total == 0 || got.used > got.total || got.percent > 100 {
		t.Errorf("readDisk() = %+v, %v", got, err)
	}
}
