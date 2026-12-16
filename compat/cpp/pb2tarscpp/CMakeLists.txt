set(MODULE "pb2tarscpp")


if(WIN32)
add_definitions(-DPROTOBUF_USE_DLLS)
endif()

aux_source_directory(. DIR_SRCS)
        
add_executable(pb2tarscpp  ${DIR_SRCS})

if(TARGET thirdparty)
    add_dependencies(pb2tarscpp thirdparty)
endif()

target_link_libraries(pb2tarscpp ${LIB_PROTOC} ${LIB_PROTOBUF})

install(TARGETS "pb2tarscpp"
        RUNTIME DESTINATION tools)

