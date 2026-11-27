package main

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
)

type printerProfile struct {
	Name      string  `json:"name"`
	BedWidth  float64 `json:"bedWidth"`
	BedHeight float64 `json:"bedHeight"`
}

func (p printerProfile) normalized() (printerProfile, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p == (printerProfile{}) {
		return p, nil
	}
	for _, size := range [...]float64{p.BedWidth, p.BedHeight} {
		if !(size >= 0.1) || math.IsInf(size, 1) {
			return printerProfile{}, errors.New("Bitte nutzbare Breite und Tiefe der Druckfläche mit jeweils mindestens 0,1 mm angeben")
		}
	}
	return p, nil
}

func (d *desktop) printerFile() string {
	return filepath.Join(filepath.Dir(d.config), "printer.json")
}

func readPrinter(path string) printerProfile {
	data, err := os.ReadFile(path)
	var profile printerProfile
	if err != nil || json.Unmarshal(data, &profile) != nil {
		return printerProfile{}
	}
	profile, _ = profile.normalized()
	return profile
}

func (d *desktop) currentPrinter() printerProfile {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.printer
}

func (d *desktop) savePrinter(p printerProfile) (printerProfile, error) {
	p, err := p.normalized()
	if err != nil {
		return printerProfile{}, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := writePreference(d.printerFile(), p); err != nil {
		return printerProfile{}, err
	}
	d.printer = p
	return p, nil
}
