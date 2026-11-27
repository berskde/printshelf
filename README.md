# PrintShelf

Mit PrintShelf verwaltest du deine 3D-Druckmodelle. Finde ein Modell anhand seines Vorschaubilds, betrachte es von allen Seiten und öffne die aktuelle 3MF-Datei zum Nachdrucken direkt im Slicer. Die Sammlung kann auf deinem Rechner oder auf einer eingebundenen Netzwerkfreigabe liegen. Windows und Linux können auf dieselbe Sammlung zugreifen.

![Sechs Werkstattmodelle in der Galerie, darunter ein Bithalter, ein Kabelkamm und ein Sterngriff. Unter jedem Modell stehen die Maße und der Ordner.](docs/screenshots/collection.png)

## Erste Schritte

1. Lege `PrintShelf.exe` (Windows) oder `printshelf` (Linux) in deinen Sammlungsordner und starte die Anwendung. PrintShelf durchsucht diesen Ordner und alle Unterordner. Über **Einstellungen → Ordner wechseln** kannst du eine andere Sammlung öffnen. PrintShelf merkt sich die Auswahl für diese Programmkopie.
2. Wähle unter **Einstellungen → Slicer auswählen** die Programmdatei deines Slicers aus. Unter **Drucker** kannst du die nutzbare Breite und Tiefe deines Druckbetts in Millimetern und auf Wunsch den Druckernamen speichern. Neue Grundplattenentwürfe übernehmen diese lokalen Vorgaben. Du kannst die Werte auch direkt im Entwurf eingeben.
3. Suche nach einem Modellnamen, wähle einen Ordner oder durchstöbere die Vorschaubilder. In der Galerie und in der Listenansicht stehen unter dem Modellnamen Breite, Tiefe und Höhe in Millimetern. Ein Klick auf das Modell öffnet die Detailansicht.

Die Windows-EXE trägt dasselbe hellorangefarbene Symbol mit anthrazitfarbenen Linien wie die Seitenleiste. Zeigt der Explorer nach einem Update noch das alte korallfarbene und grüne Symbol, starte die neue EXE einmal, um das Symbol zu aktualisieren. Mit `Get-FileHash` in PowerShell kannst du die EXE im Sammlungsordner mit der EXE aus dem Release vergleichen. Stimmen die Hashwerte überein, sind die Dateien identisch.

Die Bildschirmfotos zeigen PrintShelf im Dunkelmodus. Die Anwendung übernimmt das helle oder dunkle Farbschema deines Systems, auch wenn du es im laufenden Betrieb wechselst.

**Windows x64** benötigt die WebView2 Runtime. Die EXE enthält lib3mf und OpenSCAD samt Ressourcen für Behälter und Grundplatten. Auf Windows 10 N und 11 N benötigt OpenSCAD zusätzlich die Windows-Medienkomponenten. Du kannst sie als optionale Funktion installieren. [Media Feature Pack für Windows N](https://support.microsoft.com/de-de/windows/experience/platform-variants/media-feature-pack-list-for-windows-n-editions)

Die Version für **Linux amd64** wird für Debian Trixie mit glibc 2.41 gebaut. Du benötigst GTK 4 und WebKitGTK 6.0 sowie WebGL 2 für die 3D-Ansicht. Für die Entwurfsvorschau und das Erzeugen von Behältern und Grundplatten brauchst du außerdem eine lokale OpenSCAD-Kommandozeilenversion mit Manifold-Unterstützung. [Anforderungen an OpenSCAD](internal/gridflock/SOURCES.md)

## Modelle verwalten und nachdrucken

In der 3D-Ansicht drehst du das Modell mit gedrückter linker Maustaste und verschiebst die Ansicht mit gedrückter rechter Maustaste. Mit dem Mausrad zoomst du. Oben rechts stehen die Modellmaße. Über **Im Slicer öffnen** öffnest du die aktuelle 3MF-Datei mit ihren gespeicherten Farben und Filamentzuordnungen. Für die automatisch erzeugten Vorschaubilder und die 3D-Ansicht verwendet PrintShelf in beiden Farbschemata Orange.

![Ein Bithalter mit sechseckigen Aufnahmen in der 3D-Ansicht. Oben rechts stehen die Maße. Unter der 3D-Ansicht befindet sich die Schaltfläche zum Öffnen im Slicer.](docs/screenshots/model-viewer.png)

- **Modelle sortieren.** Kategorien sind Ordner. Verschiebst du ein Modell in einen anderen Ordner, wandert auch die Datei mit. Änderungen im Dateimanager erscheinen automatisch in PrintShelf. Auch wenn die Verbindung zu einer Netzwerkfreigabe abbricht, kannst du die zwischengespeicherten Vorschaubilder weiter ansehen.
- **Eigene Bilder hinzufügen.** Öffne in der Detailansicht **Eigene Bilder → Bilder hinzufügen** und wähle Fotos im Format JPEG, PNG oder WebP aus. Das erste Foto dient in der Galerie und in der Liste als Vorschaubild. Klicke auf ein Foto, um es in voller Größe zu sehen. Mit **Als Vorschaubild verwenden** wählst du ein anderes Titelbild, mit **Bild entfernen** entfernst du das Foto. Sobald du das letzte Foto entfernst, erscheint wieder die automatisch erzeugte Vorschau.
- **Dateien importieren.** Ziehe eine 3MF- oder STL-Datei auf einen Ordner. PrintShelf kopiert 3MF-Dateien bytegetreu, sodass auch die Slicer-Einstellungen erhalten bleiben. Bei einer STL-Datei wählst du die Ausgangseinheit. Voreingestellt sind Millimeter. PrintShelf erzeugt daraus eine 3MF-Datei. Hast du eine STL-Datei direkt im Sammlungsordner abgelegt, kannst du sie in der Detailansicht über **In 3MF umwandeln** konvertieren.
- **Modelle benennen.** Beim Importieren oder Umbenennen gibst du den Anzeigenamen ein. Den vorgeschlagenen Dateinamen kannst du vor dem Speichern bearbeiten. Unter **Einstellungen → Dateinamenvorlagen** ist für allgemeine Modelle `{name}` voreingestellt, für Gridfinity-Einsätze `{name}_{grid}_{u}`. So kann ein **Bithalter** als `bithalter_3x2_2u.3mf` gespeichert werden. Mit `{lip}` kannst du auch die Angabe zum Stapelrand in den Dateinamen aufnehmen. Änderungen an einer Vorlage gelten für künftige Vorschläge. Die Anzeigenamen werden in der Sammlung gespeichert.
- **Modelle, Grundplatten und Ordner löschen.** Wähle beim Modell **Löschen** oder bei einer Grundplatte **Grundplatte löschen**. Vor dem Löschen siehst du den betroffenen Pfad, bei GridFlock auch die Projektdatei und die Segmentdateien. Einen leeren Ordner kannst du im Ordnerbaum auswählen und mit **Ordner löschen** entfernen.

### Gridfinity-Einsätze und Grundplatten

- **Behälter erstellen.** Öffne **Gridfinity → Einsätze → Behälter erstellen**, gib dem Behälter einen Namen und wähle den Zielordner. Lege das Rastermaß, die Höhe in U und die Anzahl der Fächer in beiden Richtungen fest. Stapelrand und Aufnahmen für Magnete mit 6 mm Durchmesser und 2 mm Höhe sind einzeln wählbar. Die **3D-Vorschau** zeigt deinen Entwurf vor dem Speichern. Der voreingestellte Behälter mit 2 × 1 Rasterfeldern und 3 U misst mit Stapelrand rund 83,5 × 41,5 × 24,55 mm. Beim Erstellen speichert PrintShelf die druckfertige 3MF mit deiner Gridfinity-Dateinamenvorlage. Über **Im Slicer öffnen** kannst du sie direkt drucken.

  ![3D-Vorschau eines Behälters mit 3 × 2 Rasterfeldern, drei Fächern und Stapelrand. Die gemessenen Außenmaße betragen 125,5 × 83,5 × 24,55 mm.](docs/screenshots/bin-preview.png)

- **Einsätze prüfen.** Unter **Gridfinity → Einsätze** findest du die Modelle aus dem Ordner `Gridfinity/` und seinen Unterordnern. Du kannst nach Rastermaß, Höhe in U und Stapelrand filtern und diese Angaben manuell ergänzen. In der Detailansicht siehst du den geometrischen Prüfbefund anhand von Gridfinity Rebuilt 2.0.0 sowie deine manuellen Angaben. Für allgemeine Modelle gibt es ein Notizfeld. [Geometrieprüfung und Toleranzen](internal/rebuilt/REFERENCE.md)
- **Grundplatten erstellen.** Unter **Gridfinity → Grundplatten** kannst du eine vorhandene Grundplatte importieren oder mit GridFlock eine neue erstellen. Gib die Schubladenmaße ein und prüfe die nutzbare Druckfläche. Jedes Grundplattenprojekt speichert seine Druckbettmaße und den optionalen Druckernamen für spätere Nachdrucke und neue Entwürfe. Puzzleverbinder an Kreuzungen sind voreingestellt. Randverbinder und Magnetaufnahmen kannst du unabhängig voneinander zuschalten. Die **3D-Vorschau** zeigt, wie die Grundplatte für dein Druckbett aufgeteilt wird. Die Segmente sind mit etwas Abstand dargestellt, damit du die Verbindungskanten siehst. Die Maße beziehen sich auf die zusammengesetzte Grundplatte.
- **Grundplatten nachdrucken.** Die abgebildete Grundplatte für eine 480 × 360 mm große Schublade besteht bei einem Druckbett von 220 × 220 mm aus sechs Segmenten. Klicke in der **Draufsicht** auf eine Nummer, um genau dieses Segment als 3MF im Slicer zu öffnen. Die **3D-Ansicht** zeigt die gespeicherten Segmente mit Abstand zueinander, sodass du ihre Kanten und Puzzleverbinder von allen Seiten betrachten kannst. **Alle Segmente im Slicer öffnen** übergibt die Segmente gemeinsam in einer 3MF-Datei. OrcaSlicer öffnet darin für jedes Segment eine eigene nummerierte Druckplatte (bis zu 36). Mit **Einstellungen übernehmen** beginnst du einen neuen Grundplattenentwurf mit denselben Werten.

![Draufsicht der Werkstattschublade mit sechs nummerierten Segmenten. Über die Schaltfläche unten rechts lassen sich alle Segmente gemeinsam im Slicer öffnen.](docs/screenshots/baseplate.png)

### Eine Sammlung sichern oder verschieben

Kopiere den gesamten Sammlungsordner einschließlich der versteckten Dateien und Ordner. In `.printshelf.json` stehen die Modellangaben und die Zuordnung der Fotos. In `.printshelf-images/` liegen Kopien der hinzugefügten Originalbilder. Zu jeder GridFlock-Grundplatte gehört ein Ordner mit den Segmenten und einer Projektdatei mit relativen Pfaden.

Vorschaubilder, Suchindex, zusammengefasste 3MF-Dateien für den Slicer und die Slicerauswahl liegen im lokalen Benutzerprofil. Unter Linux speichert der Index auch die Netzwerkfreigabe und den Pfad der Sammlung innerhalb dieser Freigabe. So erkennt PrintShelf die Sammlung nach einer Wiederverbindung wieder.

## Aus dem Quellcode bauen

PrintShelf verwendet Go und Wails v3 für die Desktop-Anwendung, React und TypeScript für die Oberfläche und Three.js für die 3D-Ansicht. Beide Farbschemata verwenden die Farbpalette von Tailwind CSS. Öffne das Repository im mitgelieferten Devcontainer und führe die Befehle im Stammverzeichnis des Repositorys aus.

| Aufgabe | Befehl | Ergebnis |
| --- | --- | --- |
| Tests ausführen | `just test` | Ergebnisse der Go-Paket- und Integrationstests |
| Windows-Version (x64) bauen | `just windows` | `dist/windows-x64/PrintShelf.exe` |
| Linux-Version (amd64) bauen | `just linux` | `dist/linux-amd64/printshelf` |
| GitHub-Release vorbereiten | `just release` | `dist/upload/<Commit>/` mit beiden Programmen, Quellen, Lizenztexten und Prüfsummen |

Beide Build-Befehle installieren mit `npm ci` die festgelegten Frontend-Abhängigkeiten und betten die Oberfläche in die Programmdatei ein. Der Windows-Build kompiliert lib3mf mit MinGW-w64 und lädt beim ersten Durchlauf den festgelegten OpenSCAD-Snapshot. Für einen anderen Ausgabeordner übergibst du den gewünschten Pfad als Argument an `just windows`. [Build-Befehle](justfile) · [Native 3MF-Bibliotheken](internal/mesh/NATIVE.md)

`just release` baut den zuletzt eingecheckten Commit in einem eigenen Verzeichnis und führt die Tests aus. Für einen GitHub-Release lade alle Dateien aus dem zugehörigen Upload-Ordner gemeinsam hoch. Darin stehen die passenden Quellarchive für die Nachnutzung bereit. Wer PrintShelf lediglich starten möchte, benötigt nur die Programmdatei für sein Betriebssystem. [Quellen der mitgelieferten Komponenten](docs/release-sources.md)
