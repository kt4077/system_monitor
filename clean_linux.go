//go:build linux

package main

import "path/filepath"

func cleanCatalog() []*cleanCategory {
	home := homeDir()
	return []*cleanCategory{
		{Key: "system", Name: "System junk", Kind: "system", Open: true, Items: []*cleanItem{
			{Key: "syscache", Name: "User caches", Desc: "User caches desc", Paths: []string{
				filepath.Join(home, ".cache"),
			}, Contents: true, Selected: true},
			{Key: "logs", Name: "System logs", Desc: "System logs desc", Paths: []string{
				filepath.Join(home, ".local/share/logs"),
				"/var/log",
			}, Contents: true, Caution: true},
			{Key: "trash", Name: "Trash", Desc: "Trash desc", Paths: []string{
				filepath.Join(home, ".local/share/Trash/files"),
			}, Contents: true, Caution: true},
			{Key: "downloads", Name: "Downloads", Desc: "Downloads desc", Paths: []string{
				filepath.Join(home, "Downloads"),
			}, Contents: true, Caution: true},
		}},
		{Key: "apps", Name: "Application junk", Kind: "app", Open: true, Items: []*cleanItem{
			{Key: "npm", Name: "npm cache", Desc: "npm cache desc", Paths: []string{
				filepath.Join(home, ".npm/_cacache"),
			}, Contents: true, Selected: true},
			{Key: "gradle", Name: "Gradle caches", Desc: "Gradle caches desc", Paths: []string{
				filepath.Join(home, ".gradle/caches"),
			}, Contents: true, Selected: true},
			{Key: "cargo", Name: "Cargo cache", Desc: "Cargo cache desc", Paths: []string{
				filepath.Join(home, ".cargo/registry/cache"),
			}, Contents: true, Selected: true},
			{Key: "vscode", Name: "Visual Studio Code", Desc: "VS Code desc", Paths: []string{
				filepath.Join(home, ".config/Code/Cache"),
				filepath.Join(home, ".config/Code/CachedData"),
			}, Contents: true, Selected: true},
		}},
	}
}
