// Generates C++ tars service interface out of Protobuf IDL.
//
// This is a Proto2 compiler plugin.  See net/proto2/compiler/proto/plugin.proto
// and net/proto2/compiler/public/plugin.h for more information on plugins.

#include "CppPbUtils.h"


std::string ProtoFileBaseName(const std::string& fullName) {
    // A quoted header-name is not a C++ string literal. Restrict both the
    // include operand and the plugin output to portable virtual path components.
    if (fullName.find_first_not_of(
            "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_./-+ ") != std::string::npos) {
        return {};
    }
    std::size_t start = 0;
    for (;;) {
        const auto end = fullName.find('/', start);
        const auto part = fullName.substr(start, end - start);
        if (part.empty() || part.front() == ' ' || part.back() == ' ' || part.back() == '.') {
            return {};
        }
        if (end == std::string::npos) {
            const auto dot = part.rfind('.');
            if (dot == std::string::npos || dot == 0 ||
                (part.substr(dot) != ".proto" && part.substr(dot) != ".protodevel")) {
                return {};
            }
            return fullName.substr(0, start + dot);
        }
        start = end + 1;
    }
}

// ParseFromArray takes an int. Short-circuit before narrowing and use a
// non-null address even for a valid zero-byte protobuf message.
std::string GenParseFailure(const std::string& message, const std::string& buffer, int indent) {
    return "const auto& _pbBuffer = " + buffer + ";" + LineFeed(indent) +
           "if (_pbBuffer.size() > static_cast<std::size_t>((std::numeric_limits<int>::max)()) ||" +
           LineFeed(indent + 1) + "!" + message +
           ".ParseFromArray(_pbBuffer.empty() ? \"\" : _pbBuffer.data(), static_cast<int>(_pbBuffer.size())))" +
           LineFeed(indent);
}

const std::string kDeclaration = "/**\n" 
              " * Tencent is pleased to support the open source community by making Tars available.\n"
              " * Copyright (C) 2016 THL A29 Limited, a Tencent company. All rights reserved.\n"
              " * Licensed under the BSD 3-Clause License (the \"License\"); you may not use this file\n"
              " * except in compliance with the License. You may obtain a copy of the License at\n"
              " * https://opensource.org/licenses/BSD-3-Clause\n"
              " * Unless required by applicable law or agreed to in writing, software distributed\n"
              " * under the License is distributed on an \"AS IS\" BASIS, WITHOUT WARRANTIES OR\n"
              " * CONDITIONS OF ANY KIND, either express or implied. See the License for the\n"
              " * specific language governing permissions and limitations under the License.\n" 
              " */\n\n";

const std::string kIndent = "    "; 

std::string LineFeed(int indent) {
    std::string data("\n");

    for (int i = 0; i < indent; ++i)
        data += kIndent;

    return data;
}

std::string ToCppNamespace(const std::string& name) {
    std::string ret;
    for(auto &c: name) {
        if(c == '.') {
            ret += "::";
        } else {
            ret += c;
        }
    }
    return ret;
}

