package ui

import "embed"

// Assets contains the static files for Crewfitter's embedded Web GUI.
//
//go:embed index.html styles.css app.js
var Assets embed.FS
