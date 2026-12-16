// Package compat provides the optional C++ backends to the release packager.
// The portable tarsc executable does not link this package.
package compat

import "embed"

//go:embed cpp/LICENSE cpp/CMakeLists.txt cpp/*/CMakeLists.txt cpp/*/*.cpp cpp/*/*.h cpp/tarsgrammar/tars.l cpp/tarsgrammar/tars.y cpp/tarsgrammar/prebuilt/tars.*
var Sources embed.FS
