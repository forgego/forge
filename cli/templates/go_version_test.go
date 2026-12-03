package templates

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScaffoldTemplatesPinSupportedGoVersion(t *testing.T) {
	goMod, err := RenderTemplate("go_mod.tmpl", TemplateData{
		ProjectName:  "example",
		GosazVersion: "v0.2.0",
	})
	require.NoError(t, err)
	assert.Contains(t, string(goMod), "go 1.26.11\n")

	dockerfile, err := ReadTemplate("dockerfile.tmpl")
	require.NoError(t, err)
	assert.Contains(t, string(dockerfile), "FROM golang:1.26.11-alpine AS builder")
}
