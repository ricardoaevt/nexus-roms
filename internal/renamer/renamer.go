package renamer

import (
	"fmt"
	"os"
	"path/filepath"
	"romsRename/internal/db"
	"strings"
	"sync"
	"time"
)

type TemplateData struct {
	Name      string
	Region    string
	Languages string
	Year      string
	Company   string
	Developer string
	Genre     string
	Players   string
	Rating    string
	RomType   string
	Hash      string
	// OriginalName is the name of the file before the rename, without its
	// extension. It is the fallback used when no usable name can be built
	// from the metadata.
	OriginalName string
}

// invalidFileNameChars are the characters that cannot be used in a file name.
var invalidFileNameChars = []string{"<", ">", ":", "\"", "/", "\\", "|", "?", "*"}

// sanitizeName removes the characters that are not valid in a file name.
func sanitizeName(name string) string {
	for _, char := range invalidFileNameChars {
		name = strings.ReplaceAll(name, char, "-")
	}
	return strings.TrimSpace(name)
}

// removeEmptyGroups removes the bracket groups that hold nothing: they are
// the segments an empty token left behind ("Game ()").
func removeEmptyGroups(name string) string {
	for {
		trimmed := removeEmptyGroupOnce(name)
		if trimmed == name {
			return name
		}
		name = trimmed
	}
}

// removeEmptyGroupOnce removes the empty bracket groups of the name.
func removeEmptyGroupOnce(name string) string {
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		if closing, ok := closingBracket(name[i]); ok {
			if end := strings.IndexByte(name[i+1:], closing); end >= 0 {
				inner := name[i+1 : i+1+end]
				if strings.TrimSpace(inner) == "" {
					// The group holds nothing: it is removed with its
					// brackets.
					i += end + 1
					continue
				}
			}
		}
		b.WriteByte(name[i])
	}
	return b.String()
}

// closingBracket returns the closing bracket of an opening one.
func closingBracket(open byte) (byte, bool) {
	switch open {
	case '(':
		return ')', true
	case '[':
		return ']', true
	case '{':
		return '}', true
	}
	return 0, false
}

// FormatName genera un nombre basado en una plantilla y metadatos
//
// A token whose value is empty is removed together with the empty segments it
// leaves behind (empty brackets and dangling separators), so a rom without a
// region is not renamed to "Game ().zip". When no usable name can be built
// (the name of the game is unknown or every token is empty), the original
// file name is used instead.
func FormatName(template string, data TemplateData) string {
	if template == "" { // Corrected the line that was malformed in the instruction
		template = "{Name} ({Region})"
	}

	// The name of the game is the identity of the file: without it no usable
	// name can be built from the metadata.
	hasNameToken := strings.Contains(template, "{Name}")

	result := template
	result = strings.ReplaceAll(result, "{Name}", data.Name)
	result = strings.ReplaceAll(result, "{Region}", data.Region)
	result = strings.ReplaceAll(result, "{Languages}", data.Languages)
	result = strings.ReplaceAll(result, "{Year}", data.Year)
	result = strings.ReplaceAll(result, "{Company}", data.Company)
	result = strings.ReplaceAll(result, "{Developer}", data.Developer)
	result = strings.ReplaceAll(result, "{Genre}", data.Genre)
	result = strings.ReplaceAll(result, "{Players}", data.Players)
	result = strings.ReplaceAll(result, "{Rating}", data.Rating)
	result = strings.ReplaceAll(result, "{RomType}", data.RomType)
	result = strings.ReplaceAll(result, "{Hash}", data.Hash)

	// The empty brackets left by the empty tokens are removed.
	result = removeEmptyGroups(result)

	// The empty separators left by the empty tokens are removed.
	result = strings.Join(strings.Fields(result), " ")
	result = strings.Trim(result, " \t-_,")

	// Limpiar caracteres no válidos para nombres de archivo
	result = sanitizeName(result)

	if (hasNameToken && data.Name == "") || result == "" {
		// No usable name could be built: the original file name is kept.
		result = sanitizeName(data.OriginalName)
	}

	return result
}

// DisplayName returns the name that identifies a rom in the interface: the
// base name of the container when the rom lives inside an archive, otherwise
// the name of the file itself.
//
// It is the single definition of that rule: the progress event of the
// orchestrator and the failure of a rename must always carry the same name
// for the same file.
func DisplayName(file db.SessionFile) string {
	if file.ContainerPath.Valid && file.ContainerPath.String != "" {
		return filepath.Base(file.ContainerPath.String)
	}
	return file.Filename
}

// OriginalName returns the name of the file before the rename, without its
// extension: it is the fallback used when no usable name can be built from
// the metadata.
func OriginalName(file db.SessionFile) string {
	name := DisplayName(file)
	return strings.TrimSuffix(name, filepath.Ext(name))
}

// RenameResult describes where a file ended up after a rename.
type RenameResult struct {
	// RelativePath is the path of the renamed file relative to the root path
	// of the session. It is empty for a rom that lives inside an archive: the
	// member keeps its name inside the container.
	RelativePath string
	// ContainerPath is the path of the renamed container relative to the root
	// path of the session. It is empty for a rom that does not live inside an
	// archive.
	ContainerPath string
	// AlreadyHandled reports that the container of the archive had already
	// been renamed, so there was nothing to rename.
	AlreadyHandled bool
}

// maxIntentosDuplicado acota los intentos de encontrar un nombre libre dentro
// de la carpeta de duplicados.
const maxIntentosDuplicado = 100

var (
	// ultimoSufijoMutex protege ultimoSufijo.
	ultimoSufijoMutex sync.Mutex
	// ultimoSufijo es el último nanosecondo usado en un sufijo de duplicado.
	ultimoSufijo int64
)

// sufijoDuplicado genera el sufijo hexadecimal de un fichero duplicado. Los
// nanosecondos completos dan la entropía suficiente: el sufijo anterior,
// módulo 4096, solo tenía 4096 valores distintos y se repetía con facilidad.
// Un reloj con poca resolución puede devolver el mismo valor, así que el
// sufijo generado nunca se repite.
//
// Se guarda en una variable para que las pruebas puedan fijar su valor.
var sufijoDuplicado = func() string {
	ultimoSufijoMutex.Lock()
	defer ultimoSufijoMutex.Unlock()

	ns := time.Now().UnixNano()
	if ns <= ultimoSufijo {
		ns = ultimoSufijo + 1
	}
	ultimoSufijo = ns
	return fmt.Sprintf("%x", ns)
}

// destinoExiste indica si la ruta de destino ya está ocupada. Solo "no
// existe" significa que el destino está libre: cualquier otro error aborta el
// renombrado, porque tratarlo como libre haría que os.Rename sobrescribiese el
// fichero que ya está en el destino.
func destinoExiste(path string) (bool, error) {
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("no se pudo comprobar el destino %q: %w", path, err)
	}
	return true, nil
}

// rutaDuplicadaLibre busca un nombre libre dentro de la carpeta de duplicados:
// cada intento usa un sufijo nuevo y el destino se comprueba antes de
// renombrar, porque os.Rename sobrescribe en Unix. Si ningún intento
// encuentra un nombre libre, se devuelve un error en vez de sobrescribir un
// fichero que ya existe.
func rutaDuplicadaLibre(dupeDir, nombre, ext string) (string, error) {
	for intento := 0; intento < maxIntentosDuplicado; intento++ {
		candidato := filepath.Join(dupeDir, nombre+"_sep_"+sufijoDuplicado()+ext)

		existe, err := destinoExiste(candidato)
		if err != nil {
			return "", err
		}
		if !existe {
			return candidato, nil
		}
	}

	return "", fmt.Errorf("no se pudo encontrar un nombre libre para el duplicado %q tras %d intentos",
		nombre, maxIntentosDuplicado)
}

// RenameFileWithResult renames the file on disk and reports where it ended
// up, so the caller can persist the new paths and the row can be renamed
// again.
//
// The container of an archive is the file that is renamed: the members of the
// same archive share it.
func RenameFileWithResult(rootPath string, file db.SessionFile) (RenameResult, error) {
	var result RenameResult

	if !file.NewName.Valid || file.NewName.String == "" {
		return result, fmt.Errorf("el archivo no tiene un nuevo nombre validado")
	}

	inArchive := file.ContainerPath.Valid && file.ContainerPath.String != ""

	var oldPath string
	var relPath string
	var ext string

	if inArchive {
		// Renombramos el contenedor
		oldPath = filepath.Join(rootPath, file.ContainerPath.String)
		relPath = file.ContainerPath.String
		ext = filepath.Ext(file.ContainerPath.String)
	} else {
		// Renombrado directo
		oldPath = filepath.Join(rootPath, file.RelativePath)
		relPath = file.RelativePath
		ext = filepath.Ext(file.RelativePath)
	}

	newDir := filepath.Dir(oldPath)
	newPath := filepath.Join(newDir, file.NewName.String+ext)

	if oldPath == newPath {
		// El archivo ya tiene el nombre definitivo
		if inArchive {
			result.RelativePath = file.RelativePath
			result.ContainerPath = relPath
		} else {
			result.RelativePath = relPath
		}
		return result, nil
	}

	if inArchive {
		// The container of the archive may have been renamed already by
		// another member of the same archive: the member does not exist
		// under the old name of the container anymore, but the rename is
		// already done.
		if _, statErr := os.Stat(oldPath); statErr != nil {
			if _, targetErr := os.Stat(newPath); targetErr == nil {
				newRel, relErr := filepath.Rel(rootPath, newPath)
				if relErr != nil {
					return result, fmt.Errorf("error al calcular la ruta relativa del contenedor renombrado: %w", relErr)
				}
				result.RelativePath = file.RelativePath
				result.ContainerPath = newRel
				result.AlreadyHandled = true
				return result, nil
			}
		}
	}

	// Si hay colisión, mover a duplicados manteniendo la jerarquía relativa.
	//
	// La comprobación distingue "el destino no existe" de cualquier otro
	// error: un error inesperado no puede tratarse como "destino libre",
	// porque el renombrado sobrescribiría el fichero existente.
	existe, err := destinoExiste(newPath)
	if err != nil {
		return result, err
	}
	if existe {
		dupeDir := filepath.Join(rootPath, "duplicados", filepath.Dir(relPath))
		if mkErr := os.MkdirAll(dupeDir, 0755); mkErr != nil {
			return result, fmt.Errorf("error al crear directorio de duplicados: %w", mkErr)
		}

		// Intentar nombre en carpeta duplicados
		newPath = filepath.Join(dupeDir, file.NewName.String+ext)

		// Si también hay colisión en duplicados, se busca un nombre libre con
		// un sufijo único. El destino final se comprueba antes de renombrar,
		// porque os.Rename sobrescribe en Unix.
		ocupado, err := destinoExiste(newPath)
		if err != nil {
			return result, err
		}
		if ocupado {
			newPath, err = rutaDuplicadaLibre(dupeDir, file.NewName.String, ext)
			if err != nil {
				return result, err
			}
		}
	}

	if err := os.Rename(oldPath, newPath); err != nil {
		return result, fmt.Errorf("error al renombrar (posible bloqueo u origen faltante): %w", err)
	}

	newRel, relErr := filepath.Rel(rootPath, newPath)
	if relErr != nil {
		return result, fmt.Errorf("error al calcular la ruta relativa del archivo renombrado: %w", relErr)
	}
	if inArchive {
		// El contenedor se renombra: el miembro conserva su nombre dentro.
		result.RelativePath = file.RelativePath
		result.ContainerPath = newRel
	} else {
		result.RelativePath = newRel
	}
	return result, nil
}
