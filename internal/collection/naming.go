package collection

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"printshelf/internal/rebuilt"
)

type NamingTemplates struct {
	Model      string `json:"model"`
	Gridfinity string `json:"gridfinity"`
}

func DefaultNamingTemplates() NamingTemplates {
	return NamingTemplates{Model: "{name}", Gridfinity: "{name}_{grid}_{u}"}
}

var templateTokens = regexp.MustCompile(`\{[a-z]+\}`)
var templateLiteral = regexp.MustCompile(`^[a-z0-9_-]*$`)

func (t NamingTemplates) Validate() error {
	for i, pattern := range []string{t.Model, t.Gridfinity} {
		if len(pattern) > 160 || strings.Count(pattern, "{name}") != 1 {
			return errors.New("Jede Dateivorlage muss genau einmal {name} enthalten und darf höchstens 160 Zeichen lang sein")
		}
		for _, token := range templateTokens.FindAllString(pattern, -1) {
			if token == "{name}" || i == 1 && (token == "{grid}" || token == "{u}" || token == "{lip}") {
				continue
			}
			return fmt.Errorf("Ungültiger Platzhalter in der Dateivorlage: %s", token)
		}
		if !templateLiteral.MatchString(templateTokens.ReplaceAllString(pattern, "")) {
			return errors.New("Die Dateivorlage erlaubt Kleinbuchstaben, Ziffern, Bindestriche, Unterstriche und Platzhalter")
		}
	}
	return nil
}

// IsGridfinity identifies the module by the top-level collection directory.
func IsGridfinity(folder string) bool {
	root, _, _ := strings.Cut(folder, "/")
	return strings.EqualFold(root, "Gridfinity")
}

const number = `[0-9]+(?:[.,][0-9]+)?`
const gridValue = `(` + number + `)\s*[x×]\s*(` + number + `)`

var (
	physicalSuffix = regexp.MustCompile(`(?i)[\s_-]+` + number + `\s*[x×]\s*` + number + `\s*[x×]\s*` + number + `\s*mm$`)
	gridPrefix     = regexp.MustCompile(`(?i)^gridfinity[\s_-]+`)
	gridSuffix     = regexp.MustCompile(`(?i)[\s_-]+` + gridValue + `$`)
	heightSuffix   = regexp.MustCompile(`(?i)[\s_-]+(` + number + `)\s*u$`)
	lipSuffix      = regexp.MustCompile(`(?i)[\s_-]+(mit|ohne)[\s_-]+stapelrand$`)
	manualGrid     = regexp.MustCompile(`(?i)^\s*` + gridValue + `\s*$`)
	manualU        = regexp.MustCompile(`(?i)^\s*(` + number + `)\s*u?\s*$`)
	separators     = regexp.MustCompile(`[^a-z0-9_-]+`)
	runs           = regexp.MustCompile(`_+`)
)

type nameFields struct{ grid, height, lip string }

func titleFromFile(filename, folder string) string {
	title, _ := splitFileName(filename, IsGridfinity(folder))
	return title
}

func splitFileName(filename string, gridfinity bool) (string, nameFields) {
	stem := filepath.Base(filename)
	for isModel(stem) {
		stem = strings.TrimSuffix(stem, filepath.Ext(stem))
	}
	name := strings.TrimSpace(stem)
	fields := nameFields{}
	if gridfinity {
		name = gridPrefix.ReplaceAllString(name, "")
	}
	for {
		if stripped := physicalSuffix.ReplaceAllString(name, ""); stripped != name {
			name = stripped
			continue
		}
		if !gridfinity {
			break
		}
		if m := lipSuffix.FindStringSubmatch(name); m != nil {
			fields.lip = strings.ToLower(m[1]) + "-stapelrand"
			name = strings.TrimSuffix(name, m[0])
		} else if m := heightSuffix.FindStringSubmatch(name); m != nil {
			fields.height = decimal(m[1]) + "u"
			name = strings.TrimSuffix(name, m[0])
		} else if m := gridSuffix.FindStringSubmatch(name); m != nil {
			fields.grid = decimal(m[1]) + "x" + decimal(m[2])
			name = strings.TrimSuffix(name, m[0])
		} else {
			break
		}
	}
	name = strings.Join(strings.Fields(strings.ReplaceAll(name, "_", " ")), " ")
	if name == "" {
		name = stem
	}
	if name == "" {
		name = "Modell"
	}
	return name, fields
}

func decimal(s string) string { return strings.ReplaceAll(s, ",", ".") }

func slugTitle(n string) string {
	n = strings.ToLower(n)
	n = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss").Replace(n)
	n = strings.Trim(runs.ReplaceAllString(separators.ReplaceAllString(n, "_"), "_"), "-_")
	if n == "" {
		return "modell"
	}
	return n
}

func lipTag(lip string) string {
	switch strings.ToLower(lip) {
	case "mit", "vorhanden", "mit stapelrand", "mit-stapelrand":
		return "mit-stapelrand"
	case "ohne", "randlos", "ohne stapelrand", "ohne-stapelrand":
		return "ohne-stapelrand"
	}
	return ""
}

func (f nameFields) withMeasurements(reports []rebuilt.Report, manual Manual) nameFields {
	if len(reports) == 1 {
		r := reports[0]
		if r.X > 0 && r.Y > 0 {
			f.grid = fmt.Sprintf("%gx%g", r.X, r.Y)
		}
		if r.U > 0 {
			f.height = fmt.Sprintf("%du", r.U)
		}
		if tag := lipTag(r.Lip); tag != "" {
			f.lip = tag
		}
	}
	if m := manualGrid.FindStringSubmatch(manual.Grid); m != nil {
		f.grid = decimal(m[1]) + "x" + decimal(m[2])
	}
	if m := manualU.FindStringSubmatch(manual.U); m != nil {
		f.height = decimal(m[1]) + "u"
	}
	if tag := lipTag(manual.Lip); tag != "" {
		f.lip = tag
	}
	return f
}

// Keep {name} in the preview pattern so editing the title needs no new mesh read.
func (f nameFields) pattern(template string, paired bool) string {
	if !strings.Contains(template, "{lip}") && (f.lip == "ohne-stapelrand" || paired) {
		template += "_{lip}"
	}
	for _, item := range []struct{ token, value string }{{"{grid}", f.grid}, {"{u}", f.height}, {"{lip}", f.lip}} {
		if item.value == "" {
			template = strings.ReplaceAll(template, "_"+item.token, "")
			template = strings.ReplaceAll(template, "-"+item.token, "")
		}
		template = strings.ReplaceAll(template, item.token, item.value)
	}
	return strings.Trim(template, "_-") + ".3mf"
}

func fileName(pattern, title string) string {
	return strings.ReplaceAll(pattern, "{name}", slugTitle(title))
}
