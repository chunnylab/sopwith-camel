package ui

import "embed"

// Assets contains the static files and brand logos for Crewfitter's embedded Installer GUI.
//
//go:embed index.html styles.css app.js icons/*.svg
var Assets embed.FS
