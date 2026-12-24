// Generates C++ tars service interface out of Protobuf IDL.
//
// This is a Proto2 compiler plugin.  See net/proto2/compiler/proto/plugin.proto
// and net/proto2/compiler/public/plugin.h for more information on plugins.

#pragma once

#include <string>

// Returns an empty string for an unsafe or non-canonical name.
std::string ProtoFileBaseName(const std::string& fullName);

std::string GenParseFailure(const std::string& message, const std::string& buffer, int indent);

extern const std::string kDeclaration;
extern const std::string kIndent;

std::string LineFeed(int indent = 0) ;


std::string ToCppNamespace(const std::string& name);

