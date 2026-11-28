/* SPDX-License-Identifier: MIT */
#pragma once
#include <stdbool.h>
extern bool zms_smoke_connected;
static inline bool zmk_split_bt_peripheral_is_connected(void) { return zms_smoke_connected; }
