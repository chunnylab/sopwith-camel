package ui

import "embed"

// Assets contains the static files and brand logos for Sopwith Camel's embedded Installer GUI.
//
//go:embed index.html styles.css app.js icons/*.svg icons/*.jpg
var Assets embed.FS
