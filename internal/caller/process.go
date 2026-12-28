package caller

import (
	"os"
	"slices"
	"strings"
)

type process struct {
	pid  int
	name string
}

// ancestors lists the processes above this one, nearest first.
func ancestors() []process {
	var chain []process
	for pid := os.Getppid(); pid > 1 && len(chain) < 32; {
		parent, name, ok := inspect(pid)
		if !ok {
			break
		}
		name = strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(name), "-"), ".exe")
		chain = append(chain, process{pid, name})
		pid = parent
	}
	return chain
}

var shells = []string{"sh", "bash", "zsh", "fish", "dash", "ksh", "cmd", "powershell", "pwsh", "timeout", "env", "nice"}

// owner is the process that stays while its commands come and go: the coding
// tool or the terminal. A tool starts a new shell for every command, so shells
// do not count.
func owner() int {
	chain := ancestors()
	for _, process := range chain {
		if !slices.Contains(shells, process.name) {
			return process.pid
		}
	}
	if len(chain) > 0 {
		return chain[len(chain)-1].pid
	}
	return os.Getppid()
}
