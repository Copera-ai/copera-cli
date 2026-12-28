//go:build !windows

package caller

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// inspect reads a process from /proc, or asks ps where there is no /proc.
func inspect(pid int) (parent int, name string, ok bool) {
	id := strconv.Itoa(pid)
	if stat, err := os.ReadFile("/proc/" + id + "/stat"); err == nil {
		// pid (name) state parent ... and the name may hold spaces and brackets.
		text := string(stat)
		open, end := strings.IndexByte(text, '('), strings.LastIndexByte(text, ')')
		if open < 0 || end < open {
			return 0, "", false
		}
		fields := strings.Fields(text[end+1:])
		if len(fields) < 2 {
			return 0, "", false
		}
		parent, err := strconv.Atoi(fields[1])
		return parent, text[open+1 : end], err == nil
	}
	out, err := exec.Command("ps", "-o", "ppid=,comm=", "-p", id).Output()
	if err != nil {
		return 0, "", false
	}
	before, after, _ := strings.Cut(strings.TrimSpace(string(out)), " ")
	parent, err = strconv.Atoi(before)
	return parent, filepath.Base(strings.TrimSpace(after)), err == nil
}

func ownedByUser(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Getuid()
}
