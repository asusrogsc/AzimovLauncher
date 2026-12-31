// Le jeu : adresses, launcher.ini et réglages du joueur.
package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Game struct {
	Name        string // nom affiché, nom du royaume tant que api_retail.php n'a pas répondu
	Folder      string // dossier d'installation par défaut et nom du raccourci
	LauncherURL string // version du launcher à proposer aux joueurs
	ManifestURL string // fichiers du client
	APIURL      string
	SiteURL     string
	VoteURL     string
	RegisterURL string
	DiscordURL  string
}

// Adresses par défaut (modifiables avec launcher.ini à côté de l'exe).
var game = &Game{
	Name: "Azimov Retail", Folder: "Azimov Retail",
	LauncherURL: "http://163.172.102.172/launcher/manifest.json",
	ManifestURL: "http://163.172.102.172/launcher/retail/manifest.json",
	APIURL:      "http://163.172.102.172/api_retail.php",
	SiteURL:     "http://163.172.102.172/",
	DiscordURL:  "https://discord.gg/hYSxUaxaxN",
}

// launcher.ini (facultatif, à côté de l'exe) : launcher=, retail_manifest=, retail_api=, retail_site=,
// retail_vote=, retail_register=, retail_discord=. Les clés sans « retail_ » des versions 1.4.1 et avant
// concernaient le Cataclysm : elles sont ignorées.
func loadIni() {
	f, err := os.Open(filepath.Join(exeDir(), "launcher.ini"))
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		switch k {
		case "launcher":
			game.LauncherURL = v
		case "retail_manifest":
			game.ManifestURL = v
		case "retail_api":
			game.APIURL = v
		case "retail_site":
			game.SiteURL = v
		case "retail_vote":
			game.VoteURL = v
		case "retail_register":
			game.RegisterURL = v
		case "retail_discord":
			game.DiscordURL = v
		}
	}
}

// ---------------------------------------------------------------- réglages

type Settings struct {
	GameDir    string `json:"dir"`
	ClearCache bool   `json:"clearCache"`
}

// settings.json : les réglages sont sous « retail », comme dans les versions 1.3 à 1.4.1 (le dossier déjà
// choisi par le joueur est donc repris) ; ceux du Cataclysm, à la racine, ne sont plus lus.
type settingsFile struct {
	Retail Settings `json:"retail"`
}

var settingsMu sync.Mutex

func settingsPath() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		base = exeDir()
	}
	return filepath.Join(base, "AzimovLauncher", "settings.json")
}

func readSettings() settingsFile {
	f := settingsFile{Retail: Settings{ClearCache: true}}
	if b, err := os.ReadFile(settingsPath()); err == nil {
		json.Unmarshal(b, &f)
	}
	return f
}

func saveSettings(s Settings) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	p := settingsPath()
	os.MkdirAll(filepath.Dir(p), 0o755)
	b, _ := json.MarshalIndent(settingsFile{Retail: s}, "", "  ")
	os.WriteFile(p, b, 0o644)
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func isRetailDir(dir string) bool { return exists(filepath.Join(dir, "_retail_")) }

func loadSettings(g *Game) Settings {
	settingsMu.Lock()
	f := readSettings()
	settingsMu.Unlock()
	s := f.Retail
	if s.GameDir == "" {
		// l'exe est posé dans un client existant ? on l'utilise
		if d := exeDir(); exists(filepath.Join(d, "Data")) && isRetailDir(d) {
			s.GameDir = d
		} else {
			s.GameDir = filepath.Join(os.Getenv("SystemDrive")+`\`, "Jeux", g.Folder)
		}
	}
	return s
}

// Dossier choisi par le joueur : "" = accepté, sinon la raison du refus.
// Un client Cataclysm a lui aussi un dossier Data : les deux ne doivent jamais être mélangés.
func refuseDir(dir string) string {
	if !isRetailDir(dir) && exists(filepath.Join(dir, "Data")) {
		return "Ce dossier contient un autre client. Choisis un dossier vide."
	}
	if strings.EqualFold(filepath.Base(dir), "_retail_") {
		return "Choisis le dossier qui contient « _retail_ », pas « _retail_ » lui-même."
	}
	return ""
}
