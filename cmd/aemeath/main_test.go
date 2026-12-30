package main

import (
	"errors"
	"os"
	"os/exec"
	"testing"
)

// The test binary plays the program itself, to see how it ends.
func TestTheProgramSaysHowItWent(t *testing.T) {
	if os.Getenv("PLAY_AEMEATH") != "" {
		os.Args = []string{"aemeath", os.Getenv("PLAY_AEMEATH")}
		main()
		return
	}
	run := func(arg string) (int, string) {
		cmd := exec.Command(os.Args[0], "-test.run=^TestTheProgramSaysHowItWent$")
		cmd.Env = append(os.Environ(), "PLAY_AEMEATH="+arg)
		out, err := cmd.CombinedOutput()
		var failed *exec.ExitError
		if err != nil && !errors.As(err, &failed) {
			t.Fatal(err)
		}
		return cmd.ProcessState.ExitCode(), string(out)
	}
	if code, out := run("--help"); code != 0 {
		t.Errorf("--help: %d %s", code, out)
	}
	if code, out := run("nonsense"); code != 1 {
		t.Errorf("an unknown command: %d %s", code, out)
	}
}
