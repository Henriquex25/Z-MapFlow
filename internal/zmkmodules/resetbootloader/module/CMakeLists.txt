# SPDX-License-Identifier: MIT
# Observe the real erase result before arranging a bootloader restart.
if(CONFIG_ZMAPFLOW_RESET_BOOTLOADER)
  target_sources(app PRIVATE ${CMAKE_CURRENT_LIST_DIR}/reset_bootloader.c)
  zephyr_ld_options(-Wl,--wrap=zmk_settings_erase)
endif()
