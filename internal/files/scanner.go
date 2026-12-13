package files

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/nwaples/rardecode"
	"github.com/saracen/go7z"
)

var RomExtensions = map[string]bool{
	".nes": true, ".sfc": true, ".smc": true, ".gb": true, ".gbc": true, ".gba": true,
	".n64": true, ".z64": true, ".v64": true, ".md": true, ".gen": true, ".sms": true,
	".gg": true, ".pce": true, ".cue": true, ".bin": true, ".iso": true, ".chd": true,
}

var ArchiveExtensions = map[string]bool{
	".zip": true, ".rar": true, ".7z": true,
}

// ScannedFile is a rom found by the scanner.
//
// A rom that lives inside an archive is reported with the name of its member
// in RelativePath and the path of the container in ContainerPath: the
// container is what identifies the rom, so no extra flag is needed.
type ScannedFile struct {
	RelativePath  string
	Filename      string
	ContainerPath string // Si está dentro de un ZIP/RAR/7Z
}

// ScanDirectory walks root and returns the ROM files found.
//
// An archive that cannot be listed is not skipped silently: the failure is
// collected and returned to the caller together with the files that could be
// scanned, so the caller can decide what to do with it.
func ScanDirectory(root string) ([]ScannedFile, error) {
	var files []ScannedFile
	var archiveErrs []error

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if info.Name() == "duplicados" {
				return filepath.SkipDir
			}
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		relPath, err := filepath.Rel(root, path)
		if err != nil {
			return fmt.Errorf("resolve relative path of %q: %w", path, err)
		}

		if RomExtensions[ext] {
			files = append(files, ScannedFile{
				RelativePath: relPath,
				Filename:     info.Name(),
			})
		} else if ArchiveExtensions[ext] {
			// Explore the contents of the compressed archive
			archived, err := listArchiveContents(path, relPath)
			if err != nil {
				archiveErrs = append(archiveErrs, fmt.Errorf("cannot list archive %q: %w", relPath, err))
				return nil
			}
			if isValidArchiveCollection(archived) {
				files = append(files, archived...)
			}
		}

		return nil
	})
	if err != nil {
		return files, err
	}

	return files, errors.Join(archiveErrs...)
}

// baseNameMarker localiza el marcador final de disco, revisión o parte de un nombre
// de fichero: "(Disco N)", "(Disc N)", "(CD N)", "(Rev N)", "(Part N)" o "(Parte N)",
// en minúsculas o mayúsculas y con espacios variables alrededor.
var baseNameMarker = regexp.MustCompile(`(?i)\s*\(\s*(?:disco|disc|cd|rev|part|parte)\s*\d+\s*\)\s*$`)

// isValidArchiveCollection aplica heurística para determinar si los archivos dentro
// de un contenedor comprimido están relacionados (ej. discos múltiples) o si
// es un paquete desconectado (romset/recopilación).
func isValidArchiveCollection(files []ScannedFile) bool {
	if len(files) == 0 {
		return false
	}
	if len(files) == 1 {
		return true
	}
	if len(files) > 10 {
		// Umbral lógico excedido: solo se acepta si todos los miembros pertenecen
		// a un único título (juego con muchos discos, DLCs, parches o expansiones).
		return shareSingleBaseName(files)
	}

	prefix := files[0].Filename
	for i := 1; i < len(files); i++ {
		prefix = longestCommonPrefix(prefix, files[i].Filename)
	}

	prefix = strings.TrimSpace(prefix)

	if len(prefix) < 4 {
		return false
	}

	minLen := len(files[0].Filename)
	for _, f := range files {
		if len(f.Filename) < minLen {
			minLen = len(f.Filename)
		}
	}

	if float64(len(prefix)) < float64(minLen)*0.3 {
		return false
	}

	return true
}

// shareSingleBaseName informa si todos los miembros del contenedor pertenecen a un
// mismo título, comparando el nombre base normalizado de cada uno.
func shareSingleBaseName(files []ScannedFile) bool {
	base := normalizedBaseName(files[0].Filename)
	for _, f := range files[1:] {
		if !strings.EqualFold(base, normalizedBaseName(f.Filename)) {
			return false
		}
	}
	return true
}

// normalizedBaseName devuelve el nombre base normalizado de un fichero: el nombre
// sin extensión y sin el marcador final de disco, revisión o parte. Por ejemplo,
// "Juego (Disco 2).nes" y "Juego (Rev 1).nes" comparten el nombre base "Juego".
func normalizedBaseName(filename string) string {
	name := strings.TrimSuffix(filename, filepath.Ext(filename))
	name = baseNameMarker.ReplaceAllString(name, "")
	return strings.TrimSpace(name)
}

func longestCommonPrefix(a, b string) string {
	minLength := len(a)
	if len(b) < minLength {
		minLength = len(b)
	}
	for i := 0; i < minLength; i++ {
		if strings.ToLower(string(a[i])) != strings.ToLower(string(b[i])) {
			return a[:i]
		}
	}
	return a[:minLength]
}

func listArchiveContents(path, relPath string) ([]ScannedFile, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".zip":
		return listZipContents(path, relPath)
	case ".rar":
		return listRarContents(path, relPath)
	case ".7z":
		return list7zContents(path, relPath)
	}
	return nil, fmt.Errorf("formato no soportado: %s", ext)
}

func listZipContents(path, relPath string) ([]ScannedFile, error) {
	var result []ScannedFile
	r, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	for _, f := range r.File {
		if !f.FileInfo().IsDir() && RomExtensions[strings.ToLower(filepath.Ext(f.Name))] {
			result = append(result, ScannedFile{
				RelativePath:  f.Name,
				Filename:      filepath.Base(f.Name),
				ContainerPath: relPath,
			})
		}
	}
	return result, nil
}

func listRarContents(path, relPath string) ([]ScannedFile, error) {
	var result []ScannedFile
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rr, err := rardecode.NewReader(f, "")
	if err != nil {
		return nil, err
	}
	for {
		header, err := rr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if !header.IsDir && RomExtensions[strings.ToLower(filepath.Ext(header.Name))] {
			result = append(result, ScannedFile{
				RelativePath:  header.Name,
				Filename:      filepath.Base(header.Name),
				ContainerPath: relPath,
			})
		}
	}
	return result, nil
}

func list7zContents(path, relPath string) ([]ScannedFile, error) {
	var result []ScannedFile
	sz, err := go7z.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer sz.Close()
	for {
		hdr, err := sz.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if !hdr.IsEmptyStream && !hdr.IsEmptyFile && RomExtensions[strings.ToLower(filepath.Ext(hdr.Name))] {
			result = append(result, ScannedFile{
				RelativePath:  hdr.Name,
				Filename:      filepath.Base(hdr.Name),
				ContainerPath: relPath,
			})
		}
	}
	return result, nil
}
