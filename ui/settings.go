package ui

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

const settingsFile = "settings.json"

// Settings are the keys of the original's Stars.ini that still make sense
// (files.md section 14, ui.md section 20.4), with their defaults.
type Settings struct {
	// Interface; not in the original
	Scale        float64 `json:"scale"` // of texts and windows, 1 = as the system says
	WindowWidth  int     `json:"window_width"`
	WindowHeight int     `json:"window_height"`

	// Files
	RecentFiles []string `json:"recent_files"` // up to 9, the last one first
	Backups     int      `json:"backups"`      // 1 to 999
	NewReports  bool     `json:"new_reports"`
	NoHostNames bool     `json:"no_host_names"` // the host does not see the names of the races; only to be set in the file

	// Main window
	Layout       int       `json:"layout"` // 0 large, 1 medium, 2 small
	Dividers     [2][3]int `json:"dividers"`
	Toolbar      bool      `json:"toolbar"`
	PlayerColors bool      `json:"player_colors"`
	PlanetTiles  string    `json:"planet_tiles"` // order; a capital is open, "*" starts the second column
	ShipTiles    string    `json:"ship_tiles"`
	Selection    string    `json:"selection"` // kind N, P, S or E, a player letter, an id
	Message      int       `json:"message"`
	GameID       uint32    `json:"game_id"` // the game that Selection and Message belong to

	// Scanner
	ScanZoom        int    `json:"scan_zoom"` // 1 to 9, 5 = 100 percent
	ScanMode        uint16 `json:"scan_mode"` // view and overlays
	ScanFilter      uint32 `json:"scan_filter"`
	ScanEnemyFilter uint32 `json:"scan_enemy_filter"`
	ScanMines       uint8  `json:"scan_mines"`
	ScanRadar       int    `json:"scan_radar"`    // percent of the scanner circles
	MineralScale    int    `json:"mineral_scale"` // 100 to 30000

	// Quick orders
	Transports  []TransportPreset  `json:"transports"`  // four
	Productions []ProductionPreset `json:"productions"` // five

	VCRSpeed    int               `json:"vcr_speed"`
	ReportSorts map[string]Sort   `json:"report_sorts"`
	Extra       map[string]string `json:"extra,omitempty"` // for windows that have to remember something more
}

type TransportPreset struct {
	Name   string    `json:"name"`
	Orders [5]uint16 `json:"orders"`
}

type ProductionPreset struct {
	Name  string   `json:"name"`
	Kind  uint8    `json:"kind"`
	Items []uint16 `json:"items"` // up to 12
}

type Sort struct {
	Column     int  `json:"column"`
	Descending bool `json:"descending"`
}

// DefaultSettings are those of a first start.
func DefaultSettings() Settings {
	return Settings{
		Scale: 1, WindowWidth: 1024, WindowHeight: 768,
		Backups: 1, Layout: 1, Dividers: [2][3]int{{396, 110, 192}, {396, 110, 192}}, Toolbar: true,
		ScanZoom: 4, ScanMode: 224, ScanMines: 15, ScanRadar: 100, MineralScale: 5000,
	}
}

// fix puts values that make no sense back to the default.
func (s *Settings) fix() {
	d := DefaultSettings()
	inside := func(v *int, low, high, otherwise int) {
		if *v < low || *v > high {
			*v = otherwise
		}
	}
	if !(s.Scale >= 0.5 && s.Scale <= 4) {
		s.Scale = d.Scale
	}
	inside(&s.WindowWidth, 520, 16384, d.WindowWidth)
	inside(&s.WindowHeight, 380, 16384, d.WindowHeight)
	inside(&s.Backups, 1, 999, d.Backups)
	inside(&s.Layout, 0, 2, d.Layout)
	for style := range s.Dividers {
		for n := range s.Dividers[style] {
			inside(&s.Dividers[style][n], 10, 2000, d.Dividers[style][n])
		}
	}
	inside(&s.ScanZoom, 1, 9, d.ScanZoom)
	inside(&s.ScanRadar, 3, 100, d.ScanRadar)
	inside(&s.MineralScale, 100, 30000, d.MineralScale)
	s.RecentFiles = s.RecentFiles[:min(9, len(s.RecentFiles))]
}

// AddRecent puts a file at the front of the last used ones.
func (s *Settings) AddRecent(path string) {
	rest := slices.DeleteFunc(slices.Clone(s.RecentFiles), func(p string) bool { return p == path })
	s.RecentFiles = append([]string{path}, rest[:min(8, len(rest))]...)
}

// LoadSettings reads the settings of a folder; without a file they are the
// defaults. With an error, too, the settings can be used.
func LoadSettings(dir string) (Settings, error) {
	s := DefaultSettings()
	text, err := os.ReadFile(filepath.Join(dir, settingsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err == nil {
		err = json.Unmarshal(text, &s)
	}
	if err != nil {
		return DefaultSettings(), err
	}
	s.fix()
	return s, nil
}

// Save writes the settings into a folder.
func (s *Settings) Save(dir string) error {
	text, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(dir, settingsFile, append(text, '\n'))
}

// writeFile replaces a file in one step, so that a crash leaves the old one.
func writeFile(dir, name string, data []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, name+".*")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	err = errors.Join(err, f.Close())
	if err == nil {
		err = os.Rename(f.Name(), filepath.Join(dir, name))
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}
