//go:build !linux

package hostcapacity

import "errors"

func readSystemSysinfo() (SysinfoMemory, error) {
	return SysinfoMemory{}, errors.New("sysinfo is only available on linux")
}
