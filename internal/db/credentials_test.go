package db_test

import (
	"path/filepath"
	"romsRename/internal/db"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// openCredentialsDB abre una base de datos propia de la prueba.
//
// Se usa un fichero en el directorio temporal de la prueba y no la base en
// memoria: el pool de conexiones puede abrir varias conexiones y cada una
// ":memory:" es una base distinta, así que el fichero es lo que garantiza que
// todas las consultas ven los mismos datos.
func openCredentialsDB(t *testing.T, name string) *db.DB {
	t.Helper()

	database, err := db.InitDB(filepath.Join(t.TempDir(), name))
	require.NoError(t, err)
	t.Cleanup(func() { database.Close() })
	return database
}

// Regla (S10): la URL base configurada a mano no puede borrarse en cada
// guardado de credenciales. Un valor vacío significa "sin cambios", igual que
// la contraseña y la clave de API: el resto del formulario (usuario, estado y
// búsqueda) debe seguir guardándose con normalidad.
func TestSaveCredentialsKeepsTheStoredBaseURLWhenTheIncomingOneIsEmpty(t *testing.T) {
	database := openCredentialsDB(t, "credentials-base-url.db")

	require.NoError(t, database.SaveCredentials(db.APICredentials{
		Provider:     "screenscraper",
		Username:     "dev",
		Password:     "secret",
		APIKey:       "key-123",
		BaseURL:      "https://api.example.org",
		IsActive:     true,
		SearchByHash: true,
		SearchByName: true,
	}))

	// El formulario de ajustes manda todos los campos: la URL base vacía
	// significa "sin cambios".
	require.NoError(t, database.SaveCredentials(db.APICredentials{
		Provider:     "screenscraper",
		Username:     "other-dev",
		Password:     "",
		APIKey:       "",
		BaseURL:      "",
		IsActive:     false,
		SearchByHash: false,
		SearchByName: true,
	}))

	saved, err := database.GetCredentials("screenscraper")
	require.NoError(t, err)
	assert.Equal(t, "https://api.example.org", saved.BaseURL,
		"la URL base almacenada debe sobrevivir a un guardado con la URL base vacía")

	// El resto del guardado sigue funcionando igual.
	assert.Equal(t, "screenscraper", saved.Provider)
	assert.Equal(t, "other-dev", saved.Username)
	assert.Equal(t, "secret", saved.Password, "la contraseña almacenada debe sobrevivir a un guardado con la contraseña vacía")
	assert.Equal(t, "key-123", saved.APIKey, "la clave de API almacenada debe sobrevivir a un guardado con la clave vacía")
	assert.False(t, saved.IsActive)
	assert.False(t, saved.SearchByHash)
	assert.True(t, saved.SearchByName)
}

// Regla (S10): una URL base nueva sí sustituye a la almacenada: la regla de
// conservación solo se aplica al valor vacío.
func TestSaveCredentialsReplacesTheStoredBaseURLWithANewOne(t *testing.T) {
	database := openCredentialsDB(t, "credentials-new-base-url.db")

	require.NoError(t, database.SaveCredentials(db.APICredentials{
		Provider: "screenscraper",
		Username: "dev",
		BaseURL:  "https://api.example.org",
	}))

	require.NoError(t, database.SaveCredentials(db.APICredentials{
		Provider: "screenscraper",
		Username: "dev",
		BaseURL:  "https://otro.example.org",
	}))

	saved, err := database.GetCredentials("screenscraper")
	require.NoError(t, err)
	assert.Equal(t, "https://otro.example.org", saved.BaseURL,
		"una URL base nueva debe sustituir a la almacenada")
}

// Regla (S10): la URL base es propia de cada proveedor: la de uno no puede
// pasar al otro.
func TestSaveCredentialsKeepsTheBaseURLOfEachProvider(t *testing.T) {
	database := openCredentialsDB(t, "credentials-per-provider.db")

	require.NoError(t, database.SaveCredentials(db.APICredentials{
		Provider: "screenscraper",
		BaseURL:  "https://screenscraper.example.org",
	}))
	require.NoError(t, database.SaveCredentials(db.APICredentials{
		Provider: "thegamesdb",
		BaseURL:  "https://thegamesdb.example.org",
	}))

	// Un guardado con la URL base vacía no toca ninguna de las dos.
	require.NoError(t, database.SaveCredentials(db.APICredentials{
		Provider: "screenscraper",
		Username: "otro-dev",
	}))
	require.NoError(t, database.SaveCredentials(db.APICredentials{
		Provider: "thegamesdb",
		Username: "otro-dev",
	}))

	screenscraper, err := database.GetCredentials("screenscraper")
	require.NoError(t, err)
	assert.Equal(t, "https://screenscraper.example.org", screenscraper.BaseURL)

	thegamesdb, err := database.GetCredentials("thegamesdb")
	require.NoError(t, err)
	assert.Equal(t, "https://thegamesdb.example.org", thegamesdb.BaseURL)
}
