package storage

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// machineID returns the number that Windows draws when it is installed, with the name of the machine: a copy of a virtual machine keeps
// the number, but two machines of a network have different names.
func machineID() (id string, err error) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Cryptography`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, key.Close()) }()
	number, _, err := key.GetStringValue("MachineGuid")
	if err != nil {
		return "", err
	}
	name, err := os.Hostname()
	return number + "/" + name, err
}

// folderID identifies the disk of an open folder on this machine, and the folder on this disk, whatever its path.
func folderID(folder *os.File) (disk, id string, err error) {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(folder.Fd()), &info); err != nil {
		return "", "", err
	}
	return fmt.Sprint(info.VolumeSerialNumber), fmt.Sprintf("%d/%d", info.FileIndexHigh, info.FileIndexLow), nil
}
