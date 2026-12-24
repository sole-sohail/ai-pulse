package main

import "path/filepath"

// installed says which tools this computer has; the page shows nothing of the others.
var installed = remembered(60, func() map[string]bool {
	return map[string]bool{
		"claude": onComputer(claudePlaces, filepath.Join(transcripts, "*")),
		"codex":  onComputer(codexPlaces, filepath.Join(codexHome, "state_*.sqlite*")),
	}
})

// onComputer looks for the program in its usual places. One installed elsewhere is recognised by having been used in the last day;
// old sessions alone don't count, as they stay behind when a program is removed.
func onComputer(places []string, traces string) bool {
	for _, place := range places {
		if len(glob(place)) > 0 {
			return true
		}
	}
	for _, trace := range glob(traces) {
		if modified(trace) > now()-86400 {
			return true
		}
	}
	return false
}

// anywhere lists where a command line tool or an editor's extension ends up on both systems.
func anywhere(command, extension string) []string {
	places := []string{filepath.Join(home, ".nvm", "versions", "node", "*", "bin", command)}
	for _, folder := range []string{".local/bin", ".claude/local", ".npm-global/bin", ".volta/bin", ".bun/bin", "scoop/shims"} {
		places = append(places, filepath.Join(home, folder, command), filepath.Join(home, folder, command+".exe"), filepath.Join(home, folder, command+".cmd"))
	}
	for _, editor := range []string{".vscode", ".vscode-insiders", ".cursor", ".windsurf"} {
		places = append(places, filepath.Join(home, editor, "extensions", extension+"-*"))
	}
	return places
}
