/* SPDX-License-Identifier: MIT */
#pragma once
#include <stdbool.h>
#include <stdint.h>

/* Clockwise logical 32x128 -> physical 128x32. The SSD1306 scan-direction
 * overlay supplies the optional additional 180-degree rotation. */
static inline void zms_portrait_pixel(uint8_t *frame, int x, int y, bool on,
                                      bool vtiled, bool msb_first, bool mono10) {
    int px = y, py = 31 - x;
    if (x < 0 || x >= 32 || y < 0 || y >= 128) return;
    int index = vtiled ? px + (py / 8) * 128 : px / 8 + py * 16;
    int bit = vtiled ? py % 8 : px % 8;
    if (msb_first) bit = 7 - bit;
    if (on == mono10) frame[index] |= (uint8_t)(1U << bit);
    else frame[index] &= (uint8_t)~(1U << bit);
}

bool zms_portrait_init(void);
