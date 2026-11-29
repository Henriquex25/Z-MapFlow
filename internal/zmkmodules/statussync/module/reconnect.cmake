# SPDX-License-Identifier: MIT
# Run at the end of the ZMK application directory, after app sources exist.
# Replace one source in the build, never the shared dependency checkout.
function(zmapflow_reconnect_central)
  set(original "${APPLICATION_SOURCE_DIR}/src/split/bluetooth/central.c")
  set(repaired "${PROJECT_BINARY_DIR}/zmapflow-reconnect/central.c")
  execute_process(
    COMMAND "${PYTHON_EXECUTABLE}" "${CMAKE_CURRENT_FUNCTION_LIST_DIR}/reconnect.py" "${original}" "${repaired}"
    RESULT_VARIABLE result ERROR_VARIABLE error)
  if(NOT result EQUAL 0)
    message(FATAL_ERROR "Z-MapFlow split reconnection repair: ${error}")
  endif()
  get_target_property(sources app SOURCES)
  list(FIND sources "${original}" index)
  if(index LESS 0)
    message(FATAL_ERROR "Z-MapFlow could not locate the original split central source")
  endif()
  list(REMOVE_AT sources ${index})
  set_property(TARGET app PROPERTY SOURCES "${sources}")
  target_sources(app PRIVATE "${repaired}")
  set_property(DIRECTORY APPEND PROPERTY CMAKE_CONFIGURE_DEPENDS
    "${original}" "${CMAKE_CURRENT_FUNCTION_LIST_DIR}/reconnect.py")
  message(STATUS "Z-MapFlow: enabled split scan recovery (build-local source)")
endfunction()

cmake_language(DEFER DIRECTORY "${APPLICATION_SOURCE_DIR}" CALL zmapflow_reconnect_central)
