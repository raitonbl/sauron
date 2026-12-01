package browser

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Starts the system's opener of address, the default browser, with the host's environment but its <envPrefix>_*
// variables, and returns once it started. The opener is released, never waited for nor killed: where it becomes the
// browser, it must outlive the server.
func Open(address, envPrefix string) error {
	name, args := "xdg-open", []string{address}
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", address}
	}
	cmd := exec.Command(name, args...)
	cmd.Env = environWithout(envPrefix)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("open the browser: %w", err)
	}
	if err := cmd.Process.Release(); err != nil {
		return fmt.Errorf("open the browser: %w", err)
	}
	return nil
}

func environWithout(envPrefix string) []string {
	denied := strings.ToUpper(envPrefix) + "_"
	env := []string{}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(kv), denied) {
			env = append(env, kv)
		}
	}
	return env
}
