package agent

import "log/slog"

func chooseCursorInvocation(execName, lookedUp string, args []string, logger *slog.Logger) (string, []string) {
	if argv0, full, ok := platformCursorInvocation(lookedUp, args, logger); ok {
		return argv0, full
	}
	return execName, args
}
