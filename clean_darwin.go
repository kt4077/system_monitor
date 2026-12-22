//go:build darwin

package main

import "path/filepath"

func cleanCatalog() []*cleanCategory {
	home := homeDir()
	return []*cleanCategory{
		{Key: "system", Name: "System junk", Kind: "system", Open: true, Items: []*cleanItem{
			{Key: "syscache", Name: "System caches", Desc: "System caches desc", Paths: []string{
				filepath.Join(home, "Library/Caches"),
				"/Library/Caches",
			}, Contents: true, Selected: true},
			{Key: "logs", Name: "System logs", Desc: "System logs desc", Paths: []string{
				filepath.Join(home, "Library/Logs"),
				"/Library/Logs",
			}, Contents: true, Selected: true},
			{Key: "iosbackup", Name: "iOS device backups", Desc: "iOS device backups desc", Paths: []string{
				filepath.Join(home, "Library/Application Support/MobileSync/Backup"),
			}, Contents: true, Caution: true},
			{Key: "trash", Name: "Trash", Desc: "Trash desc", Paths: []string{
				filepath.Join(home, ".Trash"),
			}, Contents: true, Caution: true},
			{Key: "downloads", Name: "Downloads", Desc: "Downloads desc", Paths: []string{
				filepath.Join(home, "Downloads"),
			}, Contents: true, Caution: true},
		}},
		{Key: "apps", Name: "Application junk", Kind: "app", Open: true, Items: []*cleanItem{
			{Key: "xcode", Name: "Xcode derived data", Desc: "Xcode derived data desc", Paths: []string{
				filepath.Join(home, "Library/Developer/Xcode/DerivedData"),
				filepath.Join(home, "Library/Developer/CoreSimulator/Caches"),
			}, Contents: true, Selected: true},
			{Key: "xcodearchives", Name: "Xcode archives", Desc: "Xcode archives desc", Paths: []string{
				filepath.Join(home, "Library/Developer/Xcode/Archives"),
				filepath.Join(home, "Library/Developer/Xcode/iOS DeviceSupport"),
			}, Contents: true, Caution: true},
			{Key: "vscode", Name: "Visual Studio Code", Desc: "VS Code desc", Paths: []string{
				filepath.Join(home, "Library/Application Support/Code/Cache"),
				filepath.Join(home, "Library/Application Support/Code/CachedData"),
				filepath.Join(home, "Library/Application Support/Code/logs"),
			}, Contents: true, Selected: true},
		}},
	}
}
