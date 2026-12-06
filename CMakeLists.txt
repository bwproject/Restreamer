cmake_minimum_required(VERSION 3.28)
project(bw-enhanced-rtmp VERSION 0.2.0 LANGUAGES CXX)

find_package(libobs REQUIRED)

add_library(bw-enhanced-rtmp MODULE
    src/plugin-main.cpp
)

target_compile_features(bw-enhanced-rtmp PRIVATE cxx_std_17)
target_link_libraries(bw-enhanced-rtmp PRIVATE OBS::libobs)
target_compile_definitions(bw-enhanced-rtmp PRIVATE
    PLUGIN_VERSION="${PROJECT_VERSION}"
)

set_target_properties(bw-enhanced-rtmp PROPERTIES
    PREFIX ""
    OUTPUT_NAME "bw-enhanced-rtmp"
)
