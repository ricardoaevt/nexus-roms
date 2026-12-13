-- Contador de intentos por archivo.
--
-- El número de veces que un archivo se ha procesado impide que una sesión
-- reanudada vuelva a procesar indefinidamente un archivo que falla.
--
-- La instrucción solo se ejecuta cuando la columna no existe: db.migrate
-- comprueba PRAGMA table_info antes de aplicarla, de modo que abrir la base
-- de datos varias veces no falla.
ALTER TABLE session_files ADD COLUMN attempts INTEGER NOT NULL DEFAULT 0;
