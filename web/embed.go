package web

import "embed"

//go:embed index.html setup.html cam-receiver.html manifest.json styles.css app.js setup.js icon.svg apple-touch-icon.png nosleep.mp4
var Assets embed.FS
