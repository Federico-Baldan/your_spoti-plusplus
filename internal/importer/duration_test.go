package importer

import (
	"encoding/json"
	"fmt"
	"testing"
)

// The database stores durations in 32 bits: a larger one is refused with the
// entry, it does not wrap around into a negative one.
func TestParseEntryRefusesDurationsThatDoNotFit(t *testing.T) {
	entries := map[string]string{
		TypePrivacy:     `{"endTime":"2024-01-01 10:00","artistName":"a","trackName":"t","msPlayed":%s}`,
		TypeFullPrivacy: `{"ts":"2024-01-01T10:00:00Z","ms_played":%s}`,
	}
	for typ, entry := range entries {
		for ms, ok := range map[string]bool{
			"0": true, "2147483647": true, "2147483648": false, "1e300": false, "-2147483649": false,
		} {
			it, err := parseEntry(typ, json.RawMessage(fmt.Sprintf(entry, ms)))
			if (err == nil) != ok {
				t.Errorf("%s: %s ms: %v (stored as %d)", typ, ms, err, int32(it.MsPlayed))
			}
		}
	}
}
