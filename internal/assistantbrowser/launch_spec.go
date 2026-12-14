package assistantbrowser

import (
	"errors"
	"path/filepath"
	"strconv"

	v1 "github.com/example/app-runner/api/runner/v1"
)

var errChromiumPath = errors.New("assistant browser: chromium path must be an absolute path to an executable regular file that the runner user neither owns nor can write, in directories the runner user neither owns nor can write")

type LaunchSpec struct {
	ChromiumPath       string
	Profile            Profile
	ProxyAddr          string
	testCertificatePin string
}

func launchArgs(spec LaunchSpec) []string {
	args := []string{
		"--headless",
		"--remote-debugging-pipe",
		"--user-data-dir=" + filepath.Join(spec.Profile.Dir, "chrome"),
		"--proxy-server=http://" + spec.ProxyAddr,
		"--proxy-bypass-list=<-loopback>",
		"--disable-quic",
		"--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
		"--dns-prefetch-disable",
		"--disable-background-networking",
		"--disable-component-update",
		"--disable-sync",
		"--disable-extensions",
		"--disable-default-apps",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-breakpad",
		"--password-store=basic",
		"--disable-popup-blocking",
		"--window-size=" + strconv.Itoa(v1.AssistantBrowserViewportWidth) + "," + strconv.Itoa(v1.AssistantBrowserViewportHeight),
		"--js-flags=--jitless",
	}
	if spec.testCertificatePin != "" {
		args = append(args, "--ignore-certificate-errors-spki-list="+spec.testCertificatePin)
	}
	return append(args, "about:blank")
}

func launchEnv(profile Profile) []string {
	home := filepath.Join(profile.Dir, "home")
	return []string{
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
		"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"),
		"XDG_RUNTIME_DIR=" + filepath.Join(profile.Dir, "run"),
		"TMPDIR=" + profile.Temp,
		"LANG=C.UTF-8",
		"PATH=/usr/local/bin:/usr/bin:/bin",
	}
}

func ValidateChromiumPath(path string) error {
	resolved, err := resolveChromiumPath(path, systemChromiumPathHost)
	if err != nil {
		return err
	}
	evaluated, err := filepath.EvalSymlinks(path)
	if err != nil || evaluated != resolved {
		return errChromiumPath
	}
	return nil
}
