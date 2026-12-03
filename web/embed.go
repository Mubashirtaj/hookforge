package web

import "embed"

//go:embed index.html project.html static/*
var Assets embed.FS
