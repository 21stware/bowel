// Package skins holds what Go programs need of this folder of skin packs:
// the JSON Schema of skin.json (schema.json, written by
// scripts/skin-schema.py). The packs themselves are data, one folder each.
package skins

import _ "embed"

// Schema is schema.json.
//
//go:embed schema.json
var Schema []byte
