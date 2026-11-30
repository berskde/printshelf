package main

import (
	"bufio"
	"context"
	"embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"printshelf/internal/collection"
	"printshelf/internal/gridflock"
	"printshelf/internal/mesh"
)

//go:embed all:frontend/dist
var web embed.FS

type desktop struct {
	window    *application.WebviewWindow
	folders   *collectionFolder
	app       *application.App
	config    string
	mu        sync.RWMutex
	slicer    string
	templates collection.NamingTemplates
	printer   printerProfile
}

func main() {
	executable, e := os.Executable()
	if e != nil {
		log.Fatal(e)
	}
	go refreshExplorerIcon(executable)
	cache, e := os.UserCacheDir()
	if e != nil {
		log.Fatal(e)
	}
	cache = filepath.Join(cache, "PrintShelf")
	cfg, e := os.UserConfigDir()
	if e != nil {
		log.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	profile := filepath.Join(cfg, "PrintShelf")
	folders, e := newCollectionFolder(ctx, executable, profile, filepath.Join(cache, "collections"))
	if e != nil {
		log.Fatal(e)
	}
	d := &desktop{folders: folders, config: filepath.Join(profile, "slicer.json")}
	d.printer = readPrinter(d.printerFile())
	d.templates = collection.DefaultNamingTemplates()
	if data, err := os.ReadFile(d.templateFile()); err == nil {
		var saved collection.NamingTemplates
		if json.Unmarshal(data, &saved) == nil && saved.Validate() == nil {
			d.templates = saved
		}
	}
	if b, e := os.ReadFile(d.config); e == nil {
		_ = json.Unmarshal(b, &d.slicer)
	}
	mux := http.NewServeMux()
	assets, e := fs.Sub(web, "frontend/dist")
	if e != nil {
		log.Fatal(e)
	}
	mux.Handle("/", application.BundledAssetFileServer(assets))
	mux.HandleFunc("POST /api/{action}", d.api)
	mux.HandleFunc("GET /mesh", d.geometry)
	mux.HandleFunc("POST /bin-preview", binPreview)
	mux.HandleFunc("GET /baseplate-mesh", d.baseplateMesh)
	mux.HandleFunc("POST /baseplate-preview", d.baseplatePreview)
	mux.HandleFunc("GET /preview", d.preview)
	mux.HandleFunc("GET /model-photo", d.modelPhoto)
	d.app = application.New(application.Options{Name: "PrintShelf", Description: "3D-Drucksammlung", Assets: application.AssetOptions{Handler: mux}, Windows: application.WindowsOptions{WebviewUserDataPath: filepath.Join(cache, "WebView2")}})
	w := newMainWindow(d.app, application.WebviewWindowOptions{Title: "PrintShelf", Width: 1280, Height: 840, MinWidth: 740, MinHeight: 540, EnableFileDrop: true})
	d.window = w
	w.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		files := e.Context().DroppedFiles()
		if target := e.Context().DropTargetDetails(); target != nil {
			if folder, ok := target.Attributes["data-folder"]; ok {
				d.app.Event.Emit("printshelf:drop", map[string]any{"paths": files, "folder": folder})
				return
			}
		}
		d.app.Event.Emit("printshelf:drop", files)
	})
	if e = d.app.Run(); e != nil {
		log.Fatal(e)
	}
}
func (d *desktop) currentSlicer() string { d.mu.RLock(); defer d.mu.RUnlock(); return d.slicer }
func (d *desktop) templateFile() string {
	return filepath.Join(filepath.Dir(d.config), "filename-templates.json")
}

func (d *desktop) currentTemplates() collection.NamingTemplates {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.templates
}

func (d *desktop) saveTemplates(templates collection.NamingTemplates) error {
	if err := templates.Validate(); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := writePreference(d.templateFile(), templates); err != nil {
		return err
	}
	d.templates = templates
	return nil
}
func (d *desktop) chooseSlicer() (any, error) {
	p, e := d.app.Dialog.OpenFile().AttachToWindow(d.window).SetTitle("Slicer-Programm auswählen").PromptForSingleSelection()
	if e != nil {
		return nil, dialogError(e)
	}
	if p != "" {
		if e = os.MkdirAll(filepath.Dir(d.config), 0700); e != nil {
			return nil, e
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		b, _ := json.Marshal(p)
		if e = os.WriteFile(d.config, b, 0600); e != nil {
			return nil, e
		}
		d.slicer = p
	} else {
		p = d.currentSlicer()
	}
	return map[string]string{"slicer": p}, nil
}
func (d *desktop) action(r *http.Request) (any, error) {
	action := r.PathValue("action")
	if action == "savePrinter" {
		var printer *printerProfile
		if err := json.NewDecoder(r.Body).Decode(&printer); err != nil {
			return nil, err
		}
		if printer == nil {
			return nil, errors.New("Bitte die Druckereinstellungen als Objekt angeben")
		}
		return d.savePrinter(*printer)
	}
	if action == "saveTemplates" {
		var templates collection.NamingTemplates
		if err := json.NewDecoder(r.Body).Decode(&templates); err != nil {
			return nil, err
		}
		return templates, d.saveTemplates(templates)
	}
	if action == "pickCollection" || action == "resetCollection" {
		root := d.folders.defaultRoot
		if action == "pickCollection" {
			current := d.folders.current().Snapshot()
			dialog := d.app.Dialog.OpenFile().AttachToWindow(d.window).SetTitle("Sammlungsordner auswählen").CanChooseFiles(false).CanChooseDirectories(true)
			if current.Online {
				dialog.SetDirectory(current.Root)
			}
			var err error
			root, err = dialog.PromptForSingleSelection()
			if err != nil {
				return nil, dialogError(err)
			}
		}
		root, err := d.folders.selectRoot(root)
		return map[string]string{"root": root}, err
	}
	store, err := d.folders.storeFor(r.Header.Get("X-PrintShelf-Collection"))
	if err != nil {
		return nil, err
	}
	switch action {
	case "createBin":
		var q collection.BinRequest
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			return nil, err
		}
		return store.CreateBin(r.Context(), q, d.currentTemplates())
	case "addModelPhotos", "setModelCover", "removeModelPhoto":
		return changeModelPhotos(store, r)
	case "drawer":
		var q struct {
			Folder string `json:"folder"`
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			return nil, err
		}
		return store.Drawer(q.Folder)
	case "saveDrawer":
		var q collection.DrawerRequest
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			return nil, err
		}
		return store.SaveDrawer(q)
	case "generate", "projects", "open", "openBaseplate", "suggest":
		if err := store.Available(); err != nil {
			return nil, err
		}
	}
	if action == "generate" {
		var params gridflock.Params
		if e := json.NewDecoder(r.Body).Decode(&params); e != nil {
			return nil, e
		}
		project, e := gridflock.Generate(r.Context(), store.Root, params)
		store.Wake()
		return project, e
	}
	if action == "prepareDeleteProject" {
		var project gridflock.Project
		if err := json.NewDecoder(r.Body).Decode(&project); err != nil {
			return nil, err
		}
		hashes, err := store.PrepareDeleteProject(project)
		return map[string]any{"hashes": hashes}, err
	}
	if action == "deleteProject" {
		var q struct {
			Project gridflock.Project `json:"project"`
			Hashes  map[string]string `json:"hashes"`
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			return nil, err
		}
		err := store.DeleteProject(q.Project, q.Hashes)
		if errors.Is(err, collection.ErrProjectRemoved) {
			return map[string]string{"warning": userMessage(err)}, nil
		}
		return struct{}{}, err
	}
	var q collection.Request
	if e := json.NewDecoder(r.Body).Decode(&q); e != nil {
		return nil, e
	}
	switch action {
	case "state":
		return struct {
			collection.State
			Slicer               string                     `json:"slicer"`
			DefaultRoot          string                     `json:"defaultRoot"`
			Templates            collection.NamingTemplates `json:"templates"`
			Printer              printerProfile             `json:"printer"`
			PreviewFormatVersion int                        `json:"previewFormatVersion"`
		}{
			State:                store.Snapshot(),
			Slicer:               d.currentSlicer(),
			DefaultRoot:          d.folders.defaultRoot,
			Templates:            d.currentTemplates(),
			Printer:              d.currentPrinter(),
			PreviewFormatVersion: collection.PreviewFormatVersion,
		}, nil
	case "projects":
		return gridflock.List(store.Root)
	case "pickFiles":
		title := "Modelle importieren"
		if area, _, _ := strings.Cut(q.Folder, "/"); strings.EqualFold(area, "Grundplatten") {
			title = "Grundplatte importieren"
		}
		paths, e := d.app.Dialog.OpenFile().AttachToWindow(d.window).SetTitle(title).AddFilter("3D-Modelle", "*.3mf;*.stl;*.3MF;*.STL").PromptForMultipleSelection()
		return map[string]any{"paths": paths}, dialogError(e)
	case "pickSlicer":
		return d.chooseSlicer()
	case "open":
		p, e := store.Resolve(q.Path)
		if e != nil {
			return nil, e
		}
		if !strings.EqualFold(filepath.Ext(p), ".3mf") {
			return nil, errors.New("Bitte zuerst in 3MF umwandeln")
		}
		if i, e := os.Stat(p); e != nil || !i.Mode().IsRegular() {
			return nil, errors.New("Modelldatei nicht erreichbar")
		}
		return struct{}{}, launchSlicer(d.currentSlicer(), p)
	case "openBaseplate":
		slicer := d.currentSlicer()
		if slicer == "" {
			return nil, errors.New("Bitte zuerst einen Slicer auswählen")
		}
		project, files, err := savedBaseplate(store, q.Folder)
		if err != nil {
			return nil, err
		}
		file, err := multiPlateFile(r.Context(), store.Cache, project, files)
		if err != nil {
			return nil, err
		}
		if err = r.Context().Err(); err != nil {
			return nil, err
		}
		return struct{}{}, launchSlicer(slicer, file)
	case "suggest":
		q.Templates = d.currentTemplates()
		return store.Suggest(q)
	default:
		return store.Change(action, q)
	}
}

func launchSlicer(slicer, file string) error {
	if slicer == "" {
		return errors.New("Bitte zuerst einen Slicer auswählen")
	}
	if err := startSlicer(slicer, file); err != nil {
		return fmt.Errorf("Der Slicer konnte nicht gestartet werden: %w", err)
	}
	return nil
}

func (d *desktop) api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	limit := int64(1 << 20)
	if r.PathValue("action") == "addModelPhotos" {
		limit += collection.MaxPhotoBytes * collection.MaxPhotoBatch
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	out, e := d.action(r)
	if e != nil {
		w.WriteHeader(http.StatusBadRequest)
		out = map[string]string{"error": userMessage(e)}
	}
	_ = json.NewEncoder(w).Encode(out)
}
func (d *desktop) preview(w http.ResponseWriter, r *http.Request) {
	store := d.folders.current()
	for _, m := range store.Snapshot().Models {
		if m.Path == r.URL.Query().Get("path") {
			if file, err := store.CachedPreview(m.Hash); err == nil {
				http.ServeFile(w, r, file)
				return
			}
			break
		}
	}
	http.NotFound(w, r)
}
func (d *desktop) geometry(w http.ResponseWriter, r *http.Request) {
	store := d.folders.current()
	if err := store.Available(); err != nil {
		http.Error(w, userMessage(err), http.StatusServiceUnavailable)
		return
	}
	p, e := store.Resolve(r.URL.Query().Get("path"))
	if e == nil && !strings.EqualFold(filepath.Ext(p), ".3mf") && !strings.EqualFold(filepath.Ext(p), ".stl") {
		e = errors.New("Kein Modell")
	}
	if e != nil {
		http.Error(w, userMessage(e), 400)
		return
	}
	parts, e := mesh.Read(p)
	if e != nil {
		http.Error(w, userMessage(e), 422)
		return
	}
	writeGeometry(w, parts)
}

func writeGeometry(w http.ResponseWriter, parts []mesh.Instance) {
	var n int64
	for _, part := range parts {
		n += int64(len(part.Triangles)) * 36
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.FormatInt(n, 10))
	w.Header().Set("Cache-Control", "no-store")
	writer := bufio.NewWriterSize(w, 128*1024)
	var tri [36]byte
	for _, part := range parts {
		for _, f := range part.Triangles {
			offset := 0
			for _, i := range f {
				for _, v := range part.Vertices[i] {
					binary.LittleEndian.PutUint32(tri[offset:], math.Float32bits(v))
					offset += 4
				}
			}
			if _, e := writer.Write(tri[:]); e != nil {
				return
			}
		}
	}
	if e := writer.Flush(); e != nil {
		log.Print(fmt.Errorf("Viewer: %w", e))
	}
}
