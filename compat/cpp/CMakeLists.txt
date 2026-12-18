cmake_minimum_required(VERSION 3.16)
project(tarsc_compat LANGUAGES CXX)

# Tars IDL is handled by the host tarsc. Only the optional Google Protobuf
# plugin still needs a C++ build.
if(CMAKE_SOURCE_DIR STREQUAL CMAKE_CURRENT_SOURCE_DIR)
    set(CMAKE_CXX_STANDARD 17)
    set(CMAKE_RUNTIME_OUTPUT_DIRECTORY "${CMAKE_BINARY_DIR}/bin")
    option(TARS_PROTOBUF "Build pb2tarscpp with installed Protobuf" ON)
    if(TARS_PROTOBUF)
        find_package(Protobuf REQUIRED)
        set(LIB_PROTOC protobuf::libprotoc)
        set(LIB_PROTOBUF protobuf::libprotobuf)
    endif()
endif()
if(TARS_PROTOBUF)
    add_subdirectory(pb2tarscpp)
endif()
