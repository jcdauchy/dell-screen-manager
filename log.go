package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const maxLogSize = 512 << 10 // above this, the old log is kept as app.log.old

var (
	logMu   sync.Mutex
	logFile *os.File
	logEcho bool // also print the lines to the terminal (command line)
)

func logPath() string { return filepath.Join(configDir(), "app.log") }

// initLog opens the log file. It does nothing if the folder is not accessible.
// Log lines are for troubleshooting and are always in English.
func initLog() {
	_ = os.MkdirAll(configDir(), 0o755)
	if st, err := os.Stat(logPath()); err == nil && st.Size() > maxLogSize {
		_ = os.Rename(logPath(), logPath()+".old")
	}
	f, err := os.OpenFile(logPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	logFile = f
}

func logf(format string, args ...any) {
	line := time.Now().Format("2006-01-02 15:04:05") + " " + fmt.Sprintf(format, args...)
	logMu.Lock()
	defer logMu.Unlock()
	if logFile != nil {
		fmt.Fprintln(logFile, line)
	}
	if logEcho {
		fmt.Println(line)
	}
}
