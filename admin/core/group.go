package core

import (
	"path"
	"reflect"
)

// defaultGroupForType derives the default sidebar group (app) label from a
// model type's Go package name. It returns "" for unnamed/builtin types or
// types declared in package main.
func defaultGroupForType(t reflect.Type) string {
	if t == nil {
		return ""
	}
	for t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	pkgPath := t.PkgPath()
	if pkgPath == "" {
		return ""
	}
	pkg := path.Base(pkgPath)
	if pkg == "main" {
		return ""
	}
	return pkg
}
