package herdrservice

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmbeddedTemplatesMatchThePackagingFiles(t *testing.T) {
	for embedded, packaged := range map[string]string{
		unitTemplate:   filepath.Join("..", "..", "packaging", "systemd", "meltora-runner-herdr.service"),
		dropInTemplate: filepath.Join("..", "..", "packaging", "systemd", "meltora-runner.service.d", "herdr.conf"),
	} {
		data, err := os.ReadFile(packaged)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != embedded {
			t.Fatalf("%s differs from the copy embedded in internal/herdrservice", packaged)
		}
	}
}

func TestUnitRendersTheBinaryAndRunnerUID(t *testing.T) {
	unit, err := Unit("/usr/local/bin/herdr", 991)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"ExecStart=/usr/local/bin/herdr server\n",
		"After=network-online.target user@991.service\n",
		"Wants=user@991.service\n",
		"BindPaths=-/run/user/991\n",
		"Group=" + ViewersGroup + "\n",
		"SupplementaryGroups=meltora-runner\n",
		"Environment=HERDR_SOCKET_PATH=" + SocketPath + "\n",
		"Environment=HERDR_CONFIG_PATH=" + ConfigPath + "\n",
		"ExecStartPost=/bin/sh -c '",
		"TimeoutStartSec=30\n",
	} {
		if !strings.Contains(unit, want) {
			t.Fatalf("unit lacks %q:\n%s", want, unit)
		}
	}
	for _, unwanted := range []string{"{{", "HERDR_CLIENT_SOCKET_PATH"} {
		if strings.Contains(unit, unwanted) {
			t.Fatalf("unit holds %q:\n%s", unwanted, unit)
		}
	}
}

func TestConfigTurnsOffHerdrNetworkChecks(t *testing.T) {
	want := "[update]\nversion_check = false\nmanifest_check = false\n"
	if Config() != want {
		t.Fatalf("config = %q", Config())
	}
	if ConfigPath != "/etc/meltora-runner-herdr.toml" || ClientSocketPath != SocketDir+"/herdr-client.sock" {
		t.Fatalf("paths: %s %s", ConfigPath, ClientSocketPath)
	}
}

func TestUnitRefusesUnsafeInput(t *testing.T) {
	for name, test := range map[string]struct {
		binary string
		uid    int
	}{
		"relative":       {"herdr", 991},
		"space":          {"/opt/my tools/herdr", 991},
		"newline":        {"/usr/bin/herdr\nExecStartPre=/bin/sh", 991},
		"specifier":      {"/usr/bin/%h/herdr", 991},
		"dot segment":    {"/usr/bin/../bin/herdr", 991},
		"root uid":       {"/usr/bin/herdr", 0},
		"negative uid":   {"/usr/bin/herdr", -1},
		"empty":          {"", 991},
		"trailing slash": {"/usr/bin/", 991},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Unit(test.binary, test.uid); err == nil {
				t.Fatal("Unit accepted unsafe input")
			}
		})
	}
}

func TestDropInOnlyOrdersTheRunnerAndSetsTheSocket(t *testing.T) {
	want := "[Unit]\nAfter=" + UnitName + "\n\n[Service]\nEnvironment=HERDR_SOCKET_PATH=" + SocketPath + "\n"
	if DropIn() != want {
		t.Fatalf("drop-in = %q", DropIn())
	}
	if DropInPath != filepath.Join(DropInDir, "herdr.conf") || UnitPath != filepath.Join("/etc/systemd/system", UnitName) {
		t.Fatalf("paths: %s %s", DropInPath, UnitPath)
	}
}
