// Package compat provides the optional C++ backends to the release packager.
// The portable tarsc executable does not link this package.
package compat

import "embed"

//go:embed cpp/LICENSE cpp/CMakeLists.txt cpp/pb2tarscpp/CMakeLists.txt cpp/pb2tarscpp/*.cpp cpp/pb2tarscpp/*.h
var Sources embed.FS
