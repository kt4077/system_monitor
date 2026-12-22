//go:build windows

package main

import (
	"os"
	"path/filepath"
)

func cleanCatalog() []*cleanCategory {
	home, _ := os.UserHomeDir()
	local := os.Getenv("LOCALAPPDATA")
	appdata := os.Getenv("APPDATA")
	temp := os.Getenv("TEMP")
	return []*cleanCategory{
		{Key: "system", Name: "System junk", Kind: "system", Open: true, Items: []*cleanItem{
			{Key: "temp", Name: "Temporary files", Desc: "Temporary files desc", Paths: []string{
				temp, filepath.Join(local, "Temp"),
			}, Contents: true, Selected: true},
			{Key: "inetcache", Name: "Windows internet cache", Desc: "Windows internet cache desc", Paths: []string{
				filepath.Join(local, "Microsoft/Windows/INetCache"),
			}, Contents: true, Selected: true},
			{Key: "downloads", Name: "Downloads", Desc: "Downloads desc", Paths: []string{
				filepath.Join(home, "Downloads"),
			}, Contents: true, Caution: true},
		}},
		{Key: "apps", Name: "Application junk", Kind: "app", Open: true, Items: []*cleanItem{
			{Key: "vscode", Name: "Visual Studio Code", Desc: "VS Code desc", Paths: []string{
				filepath.Join(appdata, "Code/Cache"),
				filepath.Join(appdata, "Code/CachedData"),
			}, Contents: true, Selected: true},
			{Key: "chrome", Name: "Chrome cache", Desc: "Chrome cache desc", Paths: []string{
				filepath.Join(local, "Google/Chrome/User Data/Default/Cache"),
			}, Contents: true, Selected: true},
		}},
	}
}
