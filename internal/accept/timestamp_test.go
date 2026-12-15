package accept

import (
	"testing"
	"time"
)

func TestPythonSnapshotTimestamp(t *testing.T) {
	for ns, want := range map[int64]string{
		123456200: "1970-01-01T00:00:01.123456Z",
		123456900: "1970-01-01T00:00:01.123457Z",
		999999900: "1970-01-01T00:00:02Z",
	} {
		if got := IsoUTC(time.Unix(1, ns)); got != want {
			t.Fatalf("%s want %s", got, want)
		}
	}
}
