// Package desktop opens pages in this computer's browser.
package desktop

import (
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
)

// Open shows a web page. Addresses come from GitHub's answers, so anything that is not a
// plain web address is refused rather than handed to the system.
func Open(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return errors.New("that is not a web address")
	}
	name, args := "xdg-open", []string{u.String()}
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", u.String()}
	}
	if err := exec.Command(name, args...).Start(); err != nil { //nolint:gosec,noctx // the browser outlives us; checked above, and no shell is involved
		return fmt.Errorf("open the browser: %w", err)
	}
	return nil
}
