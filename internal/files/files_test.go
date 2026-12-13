package files_test

import (
	"archive/zip"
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
