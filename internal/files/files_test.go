package files_test

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"romsRename/internal/files"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFilesScanner(t *testing.T) {
	tmpDir := t.TempDir()

	t.Run("Scan directory with ROMs", func(t *testing.T) {
		p1 := filepath.Join(tmpDir, "game1.sfc")
		_ = os.WriteFile(p1, []byte("content"), 0644)
		_ = os.WriteFile(filepath.Join(tmpDir, "readme.txt"), []byte("not a rom"), 0644)

		scanned, err := files.ScanDirectory(tmpDir)
		assert.NoError(t, err)
		assert.Len(t, scanned, 1)
		assert.Equal(t, "game1.sfc", scanned[0].Filename)

		_ = os.Remove(p1)
	})

	t.Run("Scan directory with ZIP", func(t *testing.T) {
		zipPath := filepath.Join(tmpDir, "collection.zip")
		f, _ := os.Create(zipPath)
		w := zip.NewWriter(f)
		f1, _ := w.Create("mario.sfc")
		_, _ = f1.Write([]byte("mario rom"))
		_ = w.Close()
		_ = f.Close()

		scanned, err := files.ScanDirectory(tmpDir)
		assert.NoError(t, err)
		assert.Len(t, scanned, 1)
		assert.Equal(t, "mario.sfc", scanned[0].Filename)
		assert.Equal(t, "collection.zip", scanned[0].ContainerPath)
	})
}

// Rule 1: an archive that cannot be listed must be reported to the caller
// instead of being silently skipped.
func TestScanDirectoryReportsArchiveListingFailure(t *testing.T) {
	tmpDir := t.TempDir()

	// A file with a .zip extension that is not a valid zip archive.
	broken := filepath.Join(tmpDir, "broken.zip")
	require.NoError(t, os.WriteFile(broken, []byte("this is not a zip archive"), 0644))

	scanned, err := files.ScanDirectory(tmpDir)

	require.Error(t, err, "a failed archive listing must be reported")
	assert.Contains(t, err.Error(), "broken.zip", "the error must name the offending archive")
	assert.Empty(t, scanned, "no file can be listed from an unreadable archive")
}

// writeZipArchive crea un ZIP en dir con los miembros indicados y devuelve su ruta.
func writeZipArchive(t *testing.T, dir, name string, members []string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	require.NoError(t, err)

	w := zip.NewWriter(f)
	for _, member := range members {
		fw, err := w.Create(member)
		require.NoError(t, err)
		_, err = fw.Write([]byte("rom content"))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	require.NoError(t, f.Close())

	return path
}

// Regla S5: un contenedor con muchos miembros (más de diez) que pertenecen a un
// único título (discos múltiples, DLCs, parches) NO debe descartarse.
func TestScanDirectoryAcceptsLargeCollectionOfSameTitle(t *testing.T) {
	tmpDir := t.TempDir()

	members := make([]string, 0, 12)
	for i := 1; i <= 12; i++ {
		members = append(members, fmt.Sprintf("Juego (Disco %d).nes", i))
	}
	writeZipArchive(t, tmpDir, "juego.zip", members)

	scanned, err := files.ScanDirectory(tmpDir)

	require.NoError(t, err)
	require.Len(t, scanned, 12,
		"un juego de doce discos pertenece a un único título y no debe descartarse por su número de miembros")
	for _, s := range scanned {
		assert.Equal(t, "juego.zip", s.ContainerPath, "cada ROM debe apuntar a su contenedor")
	}
}

// Regla S5: un contenedor con muchos miembros de títulos distintos sigue siendo
// inválido (romset o recopilación).
func TestScanDirectoryRejectsLargeCollectionOfDistinctTitles(t *testing.T) {
	tmpDir := t.TempDir()

	members := make([]string, 0, 12)
	for i := 1; i <= 12; i++ {
		members = append(members, fmt.Sprintf("Juego %d.nes", i))
	}
	writeZipArchive(t, tmpDir, "romset.zip", members)

	scanned, err := files.ScanDirectory(tmpDir)

	require.NoError(t, err)
	assert.Empty(t, scanned, "una recopilación de títulos distintos debe descartarse entera")
}

// Regla S5: el nombre base normalizado ignora el marcador final de disco, revisión
// o parte, así que members con marcadores distintos siguen siendo un único título.
func TestScanDirectoryAcceptsLargeCollectionWithMixedMarkers(t *testing.T) {
	tmpDir := t.TempDir()

	markers := []string{"Disco", "Disc", "CD", "Rev", "Part", "Parte"}
	members := make([]string, 0, 12)
	for i := 1; i <= 12; i++ {
		members = append(members, fmt.Sprintf("Juego (%s %d).nes", markers[(i-1)%len(markers)], i))
	}
	writeZipArchive(t, tmpDir, "juego.zip", members)

	scanned, err := files.ScanDirectory(tmpDir)

	require.NoError(t, err)
	assert.Len(t, scanned, 12,
		"los marcadores de disco, revisión y parte no cambian el título base del juego")
}

// Regla S5: con diez miembros o menos sigue mandando la regla del prefijo común,
// que no cambia con esta corrección.
func TestScanDirectoryKeepsExistingCollectionRules(t *testing.T) {
	t.Run("archivo vacío se descarta", func(t *testing.T) {
		tmpDir := t.TempDir()
		writeZipArchive(t, tmpDir, "vacio.zip", nil)

		scanned, err := files.ScanDirectory(tmpDir)

		require.NoError(t, err)
		assert.Empty(t, scanned, "un contenedor sin ROMs no aporta nada")
	})

	t.Run("un solo miembro se conserva", func(t *testing.T) {
		tmpDir := t.TempDir()
		writeZipArchive(t, tmpDir, "uno.zip", []string{"Juego.nes"})

		scanned, err := files.ScanDirectory(tmpDir)

		require.NoError(t, err)
		require.Len(t, scanned, 1)
		assert.Equal(t, "Juego.nes", scanned[0].Filename)
	})

	t.Run("romset de pocos miembros se descarta", func(t *testing.T) {
		tmpDir := t.TempDir()
		writeZipArchive(t, tmpDir, "romset.zip", []string{"Sonic.nes", "Zelda.nes", "Mario.nes"})

		scanned, err := files.ScanDirectory(tmpDir)

		require.NoError(t, err)
		assert.Empty(t, scanned, "nombres base distintos sin prefijo común: se descarta")
	})

	t.Run("colección pequeña con prefijo común se conserva", func(t *testing.T) {
		tmpDir := t.TempDir()
		writeZipArchive(t, tmpDir, "juego.zip", []string{"Juego (Disco 1).nes", "Juego (Disco 2).nes"})

		scanned, err := files.ScanDirectory(tmpDir)

		require.NoError(t, err)
		assert.Len(t, scanned, 2, "con diez miembros o menos manda la regla del prefijo común")
	})

	t.Run("colección pequeña con prefijo común y títulos distintos se conserva", func(t *testing.T) {
		tmpDir := t.TempDir()
		writeZipArchive(t, tmpDir, "varios.zip", []string{"Juego A.nes", "Juego B.nes", "Juego C.nes"})

		scanned, err := files.ScanDirectory(tmpDir)

		require.NoError(t, err)
		assert.Len(t, scanned, 3, "con diez miembros o menos la regla del prefijo común no cambia")
	})
}

func TestFilesHashing(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.bin")
	content := []byte("hello world")
	_ = os.WriteFile(path, content, 0644)

	t.Run("HashFile", func(t *testing.T) {
		hashes, err := files.HashFile(path)
		assert.NoError(t, err)
		assert.NotEmpty(t, hashes.MD5)
		// md5 for "hello world" is 5eb63bbbe01eeed093cb22bb8f5acdc3
		assert.Equal(t, "5eb63bbbe01eeed093cb22bb8f5acdc3", hashes.MD5)
	})

	t.Run("HashCompressedFile (ZIP)", func(t *testing.T) {
		zipPath := filepath.Join(tmpDir, "hashing.zip")
		f, _ := os.Create(zipPath)
		w := zip.NewWriter(f)
		f1, _ := w.Create("inner.rom")
		_, _ = f1.Write([]byte("hello world"))
		_ = w.Close()
		_ = f.Close()

		hashes, err := files.HashCompressedFile(zipPath, "inner.rom")
		assert.NoError(t, err)
		assert.Equal(t, "5eb63bbbe01eeed093cb22bb8f5acdc3", hashes.MD5)
	})
}
