package caller

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func inspect(pid int) (parent int, name string, ok bool) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, "", false
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if int(entry.ProcessID) == pid {
			return int(entry.ParentProcessID), windows.UTF16ToString(entry.ExeFile[:]), true
		}
	}
	return 0, "", false
}

// ownedByUser: on Windows every user has a temp folder of their own.
func ownedByUser(os.FileInfo) bool { return true }
