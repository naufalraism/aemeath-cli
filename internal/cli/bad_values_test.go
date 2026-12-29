package cli

import (
	"strings"
	"testing"
)

func TestDoctorNamesAPortThatIsNone(t *testing.T) {
	t.Setenv("PORT", "")
	for _, port := range []string{"abc", ":3000", "0", "70000", "-1"} {
		t.Setenv("PORT", port)
		f := checkPort(t.TempDir(), nil)
		if f.status != statusWarn || !strings.Contains(f.what, "not a port number") {
			t.Errorf("PORT=%s: %+v", port, f)
		}
	}
}

func TestParseNameRejectsWindowsDevices(t *testing.T) {
	for _, name := range []string{"Aux", "con", "NUL", "com-1", "Lpt9"} {
		if n, err := parseName(name); err == nil {
			t.Errorf("%s: %+v", name, n)
		}
	}
	for _, name := range []string{"Console", "Auxiliary", "Com10"} {
		if _, err := parseName(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
