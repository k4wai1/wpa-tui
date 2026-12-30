package diag

// QuickChecks returns the fast, preflight-oriented set used by the
// "Why can't I connect?" assistant. These checks are cheap and read-only.
func QuickChecks() []Check {
	return []Check{
		PrivilegesCheck(),
		RadioCheck(),
		InterfaceCheck(),
		DriverCheck(),
		SupplicantCheck(),
		ConflictsCheck(),
	}
}

// FullChecks returns the complete diagnostic set shown in Diagnostics.
func FullChecks() []Check {
	return []Check{
		PrivilegesCheck(),
		RadioCheck(),
		InterfaceCheck(),
		DriverCheck(),
		SupplicantCheck(),
		DHCPCheck(),
		ConflictsCheck(),
		ToolsCheck(),
		ConfigCheck(),
		NetworkCheck(),
	}
}
