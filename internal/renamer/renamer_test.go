package renamer

import (
	"database/sql"
	"os"
	"path/filepath"
	"romsRename/internal/db"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFormatName(t *testing.T) {
	data := TemplateData{
		Name:      "Super Mario World",
		Region:    "USA",
		Languages: "En",
		Year:      "1991",
		Company:   "Nintendo",
		Developer: "Nintendo",
		Genre:     "Platform",
		Players:   "2",
		Rating:    "5/5",
		RomType:   "rom",
		Hash:      "123abc456def",
	}

	tests := []struct {
		name     string
		template string
		expected string
	}{
		{
			name:     "default template",
			template: "",
			expected: "Super Mario World (USA)",
		},
		{
			name:     "custom template all fields",
			template: "{Name} [{Region}] [{Year}] [{Genre}]",
			expected: "Super Mario World [USA] [1991] [Platform]",
		},
		{
			name:     "invalid characters in metadata",
			template: "{Name}",
			expected: "Super Mario World",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := FormatName(tt.template, data)
			assert.Equal(t, tt.expected, result)
		})
	}

	t.Run("cleaning invalid characters", func(t *testing.T) {
		dataWithInvalid := TemplateData{Name: "Mario: The <Game>?"}
		result := FormatName("{Name}", dataWithInvalid)
		assert.Equal(t, "Mario- The -Game--", result)
	})
}

// Rule 3: a token whose value is empty must not leave an empty segment
// behind, and a name that cannot be built must fall back to the original
// file name instead of producing a broken name like "Game ().zip".
func TestFormatNameOmitsEmptyTokens(t *testing.T) {
	t.Run("empty region", func(t *testing.T) {
		result := FormatName("{Name} ({Region})", TemplateData{
			Name:         "Super Mario World",
			Region:       "",
			OriginalName: "game",
		})
		assert.Equal(t, "Super Mario World", result,
			"the empty parentheses of the missing region must be omitted")
	})

	t.Run("empty name", func(t *testing.T) {
		result := FormatName("{Name} ({Region})", TemplateData{
			Name:         "",
			Region:       "USA",
			OriginalName: "game",
		})
		assert.Equal(t, "game", result,
			"without the name of the game no usable name can be built, so the original file name is kept")
	})

	t.Run("both empty", func(t *testing.T) {
		result := FormatName("{Name} ({Region})", TemplateData{
			Name:         "",
			Region:       "",
			OriginalName: "game",
		})
		assert.Equal(t, "game", result,
			"without any metadata the original file name is kept")
	})

	t.Run("no original name available", func(t *testing.T) {
		result := FormatName("{Name} ({Region})", TemplateData{Name: "", Region: ""})
		assert.Equal(t, "", result,
			"without a usable name and without an original name the result stays empty and the renamer reports it")
	})

	t.Run("empty token of a custom template", func(t *testing.T) {
		result := FormatName("{Name} [{Region}] [{Year}]", TemplateData{
			Name:         "Super Mario World",
			Region:       "",
			Year:         "",
			OriginalName: "game",
		})
		assert.Equal(t, "Super Mario World", result,
			"every empty segment of the template must be omitted")
	})
}

// Rule 6: the display name has a single definition: the base name of the
// container when the rom lives inside an archive, the name of the file
// otherwise.
func TestDisplayName(t *testing.T) {
	t.Run("rom inside an archive", func(t *testing.T) {
		file := db.SessionFile{
			Filename:      "game.sfc",
			ContainerPath: sql.NullString{String: "roms/pack.zip", Valid: true},
		}
		assert.Equal(t, "pack.zip", DisplayName(file),
			"the base name of the container identifies the rom")
	})

	t.Run("rom outside an archive", func(t *testing.T) {
		file := db.SessionFile{Filename: "game.sfc"}
		assert.Equal(t, "game.sfc", DisplayName(file),
			"the name of the file identifies the rom")
	})

	t.Run("empty container path", func(t *testing.T) {
		file := db.SessionFile{
			Filename:      "game.sfc",
			ContainerPath: sql.NullString{String: "", Valid: true},
		}
		assert.Equal(t, "game.sfc", DisplayName(file),
			"an empty container path is not a container")
	})
}

// Rule 6: the original name is the fallback of the naming template: the name
// of the file before the rename, without its extension.
func TestOriginalName(t *testing.T) {
	archive := db.SessionFile{
		Filename:      "game.sfc",
		ContainerPath: sql.NullString{String: "roms/pack.zip", Valid: true},
	}
	assert.Equal(t, "pack", OriginalName(archive),
		"the original name of a rom inside an archive is the name of its container")

	plain := db.SessionFile{Filename: "game.sfc"}
	assert.Equal(t, "game", OriginalName(plain),
		"the original name of a rom outside an archive is the name of the file")
}

// Rule 2: the rename reports where the file ended up, so the caller can
// persist the new paths.
func TestRenameFileWithResultReportsTheNewPaths(t *testing.T) {
	t.Run("rom outside an archive", func(t *testing.T) {
		tmpRoot := t.TempDir()
		relPath := filepath.Join("subdir", "old_rom.sfc")
		require.NoError(t, os.MkdirAll(filepath.Join(tmpRoot, "subdir"), 0755))
		require.NoError(t, os.WriteFile(filepath.Join(tmpRoot, relPath), []byte("rom content"), 0644))

		file := db.SessionFile{
			RelativePath: relPath,
			NewName:      sql.NullString{String: "New Super Mario", Valid: true},
		}

		result, err := RenameFileWithResult(tmpRoot, file)
		require.NoError(t, err)
		assert.Equal(t, filepath.Join("subdir", "New Super Mario.sfc"), result.RelativePath,
			"the new path of the renamed file must be reported")
		assert.Empty(t, result.ContainerPath,
			"a rom outside an archive has no container")
	})

	t.Run("rom inside an archive", func(t *testing.T) {
		tmpRoot := t.TempDir()
		containerRel := filepath.Join("roms", "pack.zip")
		require.NoError(t, os.MkdirAll(filepath.Join(tmpRoot, "roms"), 0755))
		require.NoError(t, os.WriteFile(filepath.Join(tmpRoot, containerRel), []byte("zip content"), 0644))

		file := db.SessionFile{
			RelativePath:  filepath.Join("inner", "game.sfc"),
			ContainerPath: sql.NullString{String: containerRel, Valid: true},
			NewName:       sql.NullString{String: "New Super Mario", Valid: true},
		}

		result, err := RenameFileWithResult(tmpRoot, file)
		require.NoError(t, err)
		assert.Equal(t, filepath.Join("roms", "New Super Mario.zip"), result.ContainerPath,
			"the new path of the renamed container must be reported")
		assert.Equal(t, filepath.Join("inner", "game.sfc"), result.RelativePath,
			"the member of the archive keeps its name inside the container")
	})
}

// Rule 2: the members of the same archive share the container that is
// renamed: the second member must be recognized as already handled instead
// of being reported as a missing source.
func TestRenameFileRecognizesAnAlreadyRenamedContainer(t *testing.T) {
	tmpRoot := t.TempDir()
	containerRel := "pack.zip"
	require.NoError(t, os.WriteFile(filepath.Join(tmpRoot, containerRel), []byte("zip content"), 0644))

	file := db.SessionFile{
		RelativePath:  filepath.Join("inner", "game.sfc"),
		ContainerPath: sql.NullString{String: containerRel, Valid: true},
		NewName:       sql.NullString{String: "New Super Mario", Valid: true},
	}

	// The first member renames the container.
	result, err := RenameFileWithResult(tmpRoot, file)
	require.NoError(t, err)
	require.False(t, result.AlreadyHandled)
	require.FileExists(t, filepath.Join(tmpRoot, "New Super Mario.zip"))

	// The second member of the same archive finds no container under the old
	// name: the rename is already done.
	second := db.SessionFile{
		RelativePath:  filepath.Join("inner", "game2.sfc"),
		ContainerPath: sql.NullString{String: containerRel, Valid: true},
		NewName:       sql.NullString{String: "New Super Mario", Valid: true},
	}

	secondResult, err := RenameFileWithResult(tmpRoot, second)
	require.NoError(t, err,
		"the member of an already renamed archive must not be reported as a missing source")
	assert.True(t, secondResult.AlreadyHandled,
		"the second member must be recognized as already handled")
	assert.Equal(t, "New Super Mario.zip", secondResult.ContainerPath,
		"the new path of the container must be reported")
}

// The rename of a file on disk keeps working: the wrapper that only returned
// the error is gone, so the result of the rename is used directly.
func TestRenameFileWithResultRenamesTheFileOnDisk(t *testing.T) {
	tmpRoot := t.TempDir()

	t.Run("success direct rename", func(t *testing.T) {
		relPath := "subdir/old_rom.sfc"
		oldFullPath := filepath.Join(tmpRoot, relPath)
		err := os.MkdirAll(filepath.Dir(oldFullPath), 0755)
		assert.NoError(t, err)
		err = os.WriteFile(oldFullPath, []byte("rom content"), 0644)
		assert.NoError(t, err)

		file := db.SessionFile{
			RelativePath: relPath,
			NewName:      sql.NullString{String: "New Super Mario", Valid: true},
		}

		_, err = RenameFileWithResult(tmpRoot, file)
		assert.NoError(t, err)

		newPath := filepath.Join(tmpRoot, "subdir", "New Super Mario.sfc")
		assert.FileExists(t, newPath)
		assert.NoFileExists(t, oldFullPath)
	})

	t.Run("success container rename", func(t *testing.T) {
		containerRel := "archive.zip"
		containerPath := filepath.Join(tmpRoot, containerRel)
		err := os.WriteFile(containerPath, []byte("zip content"), 0644)
		assert.NoError(t, err)

		file := db.SessionFile{
			RelativePath:  "internal/file.sfc",
			ContainerPath: sql.NullString{String: containerRel, Valid: true},
			NewName:       sql.NullString{String: "Zipped Mario", Valid: true},
		}

		_, err = RenameFileWithResult(tmpRoot, file)
		assert.NoError(t, err)

		newPath := filepath.Join(tmpRoot, "Zipped Mario.zip")
		assert.FileExists(t, newPath)
		assert.NoFileExists(t, containerPath)
	})

	t.Run("collision handling - move to duplicates", func(t *testing.T) {
		// Setup original file
		oldRel := "game.sfc"
		oldPath := filepath.Join(tmpRoot, oldRel)
		os.WriteFile(oldPath, []byte("content"), 0644)

		// Setup collision file
		collisionPath := filepath.Join(tmpRoot, "Collision.sfc")
		os.WriteFile(collisionPath, []byte("existing"), 0644)

		file := db.SessionFile{
			RelativePath: oldRel,
			NewName:      sql.NullString{String: "Collision", Valid: true},
		}

		_, err := RenameFileWithResult(tmpRoot, file)
		assert.NoError(t, err)

		// Should be in duplicados/.
		dupePath := filepath.Join(tmpRoot, "duplicados", "Collision.sfc")
		assert.FileExists(t, dupePath)
	})

	t.Run("missing new name error", func(t *testing.T) {
		file := db.SessionFile{
			RelativePath: "any.sfc",
			NewName:      sql.NullString{Valid: false},
		}
		_, err := RenameFileWithResult(tmpRoot, file)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "el archivo no tiene un nuevo nombre validado")
	})
}

// useSufijoDuplicado fixes the suffix of the duplicates so the test can
// predict the name that the rename is going to use. The values are returned
// in order; the last one is repeated when the rename asks for more.
func useSufijoDuplicado(t *testing.T, valores ...string) {
	t.Helper()
	require.NotEmpty(t, valores, "the test needs at least one suffix")

	original := sufijoDuplicado
	t.Cleanup(func() { sufijoDuplicado = original })

	indice := 0
	sufijoDuplicado = func() string {
		if indice >= len(valores) {
			return valores[len(valores)-1]
		}
		valor := valores[indice]
		indice++
		return valor
	}
}

// Rule S3: the suffix of a duplicate carries enough entropy to not repeat
// itself. The old suffix was the nanoseconds modulo 4096, so it only had 4096
// possible values.
func TestRenameFileUsesAUniqueSuffixForDuplicates(t *testing.T) {
	tmpRoot := t.TempDir()
	dupeDir := filepath.Join(tmpRoot, "duplicados")

	// The file that is renamed and the file that occupies its destination.
	require.NoError(t, os.WriteFile(filepath.Join(tmpRoot, "game.sfc"), []byte("rom content"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(tmpRoot, "Collision.sfc"), []byte("existing"), 0644))

	// The plain name of the duplicate is occupied too, so the duplicate needs
	// the unique suffix.
	require.NoError(t, os.MkdirAll(dupeDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dupeDir, "Collision.sfc"), []byte("plain duplicate"), 0644))

	file := db.SessionFile{
		RelativePath: "game.sfc",
		NewName:      sql.NullString{String: "Collision", Valid: true},
	}

	result, err := RenameFileWithResult(tmpRoot, file)
	require.NoError(t, err)

	entries, err := os.ReadDir(dupeDir)
	require.NoError(t, err)

	var created []string
	for _, entry := range entries {
		if entry.Name() != "Collision.sfc" {
			created = append(created, entry.Name())
		}
	}
	require.Len(t, created, 1, "the duplicate must be created with a unique suffix")
	assert.Regexp(t, `^Collision_sep_[0-9a-f]{8,}\.sfc$`, created[0],
		"the suffix must carry the whole nanoseconds in hexadecimal, not a module of 4096")
	assert.Equal(t, filepath.Join("duplicados", created[0]), result.RelativePath,
		"the path of the duplicate must be reported")
}

// Rule S3: the final destination is checked again before the rename. When it
// is occupied another suffix is tried and the file that is already there is
// never overwritten.
func TestRenameFileRevalidatesTheDuplicateDestination(t *testing.T) {
	tmpRoot := t.TempDir()
	dupeDir := filepath.Join(tmpRoot, "duplicados")
	require.NoError(t, os.MkdirAll(dupeDir, 0755))

	require.NoError(t, os.WriteFile(filepath.Join(tmpRoot, "game.sfc"), []byte("rom content"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(tmpRoot, "Collision.sfc"), []byte("existing"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dupeDir, "Collision.sfc"), []byte("plain duplicate"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dupeDir, "Collision_sep_aaa.sfc"), []byte("first suffix"), 0644))

	// The first suffix is occupied: the rename must try another one.
	useSufijoDuplicado(t, "aaa", "bbb")

	file := db.SessionFile{
		RelativePath: "game.sfc",
		NewName:      sql.NullString{String: "Collision", Valid: true},
	}

	result, err := RenameFileWithResult(tmpRoot, file)
	require.NoError(t, err)

	assert.Equal(t, filepath.Join("duplicados", "Collision_sep_bbb.sfc"), result.RelativePath,
		"the rename must use another suffix when the final destination is occupied")

	content, err := os.ReadFile(filepath.Join(dupeDir, "Collision_sep_bbb.sfc"))
	require.NoError(t, err)
	assert.Equal(t, "rom content", string(content),
		"the renamed file must hold the content of the source file")

	content, err = os.ReadFile(filepath.Join(dupeDir, "Collision_sep_aaa.sfc"))
	require.NoError(t, err)
	assert.Equal(t, "first suffix", string(content),
		"a destination that is already occupied must never be overwritten")

	content, err = os.ReadFile(filepath.Join(dupeDir, "Collision.sfc"))
	require.NoError(t, err)
	assert.Equal(t, "plain duplicate", string(content),
		"a destination that is already occupied must never be overwritten")
}

// Rule S3: the attempts to find a free name are bounded. When every attempt
// finds the destination occupied the rename fails with an explicit error
// instead of overwriting the file that is already there.
func TestRenameFileFailsWhenNoDuplicateNameIsFree(t *testing.T) {
	tmpRoot := t.TempDir()
	dupeDir := filepath.Join(tmpRoot, "duplicados")
	require.NoError(t, os.MkdirAll(dupeDir, 0755))

	require.NoError(t, os.WriteFile(filepath.Join(tmpRoot, "game.sfc"), []byte("rom content"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(tmpRoot, "Collision.sfc"), []byte("existing"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dupeDir, "Collision.sfc"), []byte("plain duplicate"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dupeDir, "Collision_sep_zzz.sfc"), []byte("occupied"), 0644))

	// The suffix never changes: every attempt finds the destination occupied.
	useSufijoDuplicado(t, "zzz")

	file := db.SessionFile{
		RelativePath: "game.sfc",
		NewName:      sql.NullString{String: "Collision", Valid: true},
	}

	_, err := RenameFileWithResult(tmpRoot, file)
	require.Error(t, err, "the rename must fail when no free name is found")
	assert.Contains(t, err.Error(), "no se pudo encontrar un nombre libre")

	assert.FileExists(t, filepath.Join(tmpRoot, "game.sfc"),
		"the file must not be renamed when no free name is found")

	content, err := os.ReadFile(filepath.Join(dupeDir, "Collision_sep_zzz.sfc"))
	require.NoError(t, err)
	assert.Equal(t, "occupied", string(content),
		"a destination that is already occupied must never be overwritten")
}

// Rule S4: the collision check tells "the destination does not exist" apart
// from any other error. When the destination cannot be checked the rename is
// aborted with an explicit error instead of overwriting the existing file.
func TestRenameFileAbortsWhenTheDestinationCannotBeChecked(t *testing.T) {
	tmpRoot := t.TempDir()
	sourcePath := filepath.Join(tmpRoot, "game.sfc")
	require.NoError(t, os.WriteFile(sourcePath, []byte("rom content"), 0644))

	// A name longer than the limit of the file system cannot be checked: the
	// error is not "the file does not exist".
	longName := strings.Repeat("a", 300)

	file := db.SessionFile{
		RelativePath: "game.sfc",
		NewName:      sql.NullString{String: longName, Valid: true},
	}

	_, err := RenameFileWithResult(tmpRoot, file)
	require.Error(t, err, "the rename must be aborted when the destination cannot be checked")
	assert.Contains(t, err.Error(), "no se pudo comprobar el destino")
	assert.ErrorIs(t, err, syscall.ENAMETOOLONG,
		"the error of the check must be wrapped")
	assert.FileExists(t, sourcePath,
		"the file must not be renamed when the destination cannot be checked")
}
