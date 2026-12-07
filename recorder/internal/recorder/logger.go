package recorder

import "fmt"

func (m *Manager) logf(format string, v ...any) {
	if m.level >= 2 {
		fmt.Printf(format, v...)
	}
}

// errf always prints (even in quiet mode)
func (m *Manager) errf(format string, v ...any) {
	fmt.Printf(format, v...)
}
