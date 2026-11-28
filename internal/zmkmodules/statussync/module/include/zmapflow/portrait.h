/* SPDX-License-Identifier: MIT */
#pragma once
#include <stdbool.h>
#include <stdint.h>

/* Logical 32x128 -> physical 128x32, with the reading direction confirmed by
 * the author's mounted Sofle OLEDs. The optional scan-direction overlay adds
 * another 180 degrees; it does not define the default portrait direction. */
static inline void zms_portrait_pixel(uint8_t *frame, int x, int y, bool on,
                                      bool vtiled, bool msb_first, bool mono10) {
    if (x < 0 || x >= 32 || y < 0 || y >= 128) return;
    int px = 127 - y, py = x;
    int index = vtiled ? px + (py / 8) * 128 : px / 8 + py * 16;
    int bit = vtiled ? py % 8 : px % 8;
    if (msb_first) bit = 7 - bit;
    if (on == mono10) frame[index] |= (uint8_t)(1U << bit);
    else frame[index] &= (uint8_t)~(1U << bit);
}

bool zms_portrait_init(void);
