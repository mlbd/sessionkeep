package cli

import "sessionkeep/internal/buildinfo"

// openDashboard is how this build tells the person to open the dashboard: the plugin's own
// command when SessionKeep was shipped in the Claude Code plugin, the terminal command otherwise.
func openDashboard() string {
	if buildinfo.Shipped() {
		return "/sessionkeep:dashboard in Claude Code"
	}
	return "sessionkeep dashboard"
}

// registerFolder is how this build tells the person to register a folder.
func registerFolder() string {
	if buildinfo.Shipped() {
		return "add it under Projects on the dashboard (" + openDashboard() + ")"
	}
	return "run `sessionkeep project add`"
}
