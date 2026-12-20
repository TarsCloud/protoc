// Generates C++ tars service interface out of Protobuf IDL.
//
// This is a Proto2 compiler plugin.  See net/proto2/compiler/proto/plugin.proto
// and net/proto2/compiler/public/plugin.h for more information on plugins.

#include <memory>

#include <google/protobuf/compiler/plugin.h>
#include <google/protobuf/io/coded_stream.h>
#include <google/protobuf/io/zero_copy_stream.h>
#include <google/protobuf/descriptor.h>

#include "CppPlugin.h"
#include "CppGenCallback.h"
#include "CppGenProxy.h"
#include "CppGenServant.h"


bool CppTarsGenerator::Generate(const google::protobuf::FileDescriptor *file,
                                const std::string &parameter,
                                google::protobuf::compiler::GeneratorContext *context,
                                std::string *error) const {

    if (!_CheckFile(file, error)) {
        return false;
    }

    const auto base = ProtoFileBaseName(std::string(file->name()));
    if (base.empty()) {
        *error = "Expected a safe relative .proto or .protodevel filename";
        return false;
    }
    const std::string package(file->package());
    std::string content = _GenHeader(base);
    if (content.empty()) {
        *error = "Invalid protobuf header name";
        return false;
    }

    // namespace
    content += _GenNamespaceBegin(package);

    const int indent = 1;
    content += LineFeed(indent);
    for (int i = 0; i < file->service_count(); ++i) {
        content += GenPrxCallback(file->service(i), indent);
        content += GenPrx(file->service(i), indent);
        content += GenServant(file->service(i), indent);
    }

    content += _GenNamespaceEnd(package);

    // PluginMain owns stdout and serializes a single response for all files.
    const std::string outputFile = base + ".tars.h";
    std::unique_ptr<google::protobuf::io::ZeroCopyOutputStream> stream(context->Open(outputFile));
    google::protobuf::io::CodedOutputStream output(stream.get());
    output.WriteString(content);
    if (output.HadError()) {
        *error = "Cannot write " + outputFile;
        return false;
    }
    return true;
}

bool CppTarsGenerator::_CheckFile(const google::protobuf::FileDescriptor* file,
                                  std::string* error) const {
    if (file->package().empty()) {
        error->append("package name is missed.");
        return false;
    }
        
    return true;
}

std::string CppTarsGenerator::_GenHeader(const std::string& name) {
    std::string content;
    content.reserve(8 * 1024);

    content += kDeclaration;
    content += "#pragma once\n\n";
    content += "#include <limits>\n";
    content += "#include <map>\n";
    content += "#include <string>\n";
    content += "#include <vector>\n";
    content += "#include \"servant/ServantProxy.h\"\n";
    content += "#include \"servant/Servant.h\"\n";

    // A header-name cannot be escaped like a C++ string. Guard the token
    // boundary here as well, even if the virtual path policy changes later.
    for (unsigned char c : name) {
        if (c < 0x20 || c == 0x7f || c == '"' || c == '\\' || c == '?') {
            return {};
        }
    }
    content += "#include \"" + name + ".pb.h\"\n";

    return content;
}

std::string CppTarsGenerator::_GenNamespaceBegin(const std::string& ns) {
    std::string content;
    content += "\n\nnamespace ";
    content += ns + "\n{";

    return content;
}

std::string CppTarsGenerator::_GenNamespaceEnd(const std::string& ns) {
    return std::string("\n} // end namespace " + ns + "\n\n");
}

int main(int argc, char *argv[]) {
    CppTarsGenerator generator;
    return google::protobuf::compiler::PluginMain(argc, argv, &generator);
}

