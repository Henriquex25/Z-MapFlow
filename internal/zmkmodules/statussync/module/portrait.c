/* SPDX-License-Identifier: MIT
 * Zephyr's LVGL monochrome flush does not rotate pixels. Preserve a physical
 * frame across partial LVGL flushes and send it only at the end of a refresh.
 * All calls run on ZMK's display queue. No allocation or Bluetooth work here.
 */
#include <zephyr/kernel.h>
#include <zephyr/device.h>
#include <zephyr/drivers/display.h>
#include <lvgl.h>
#include <zmapflow/portrait.h>
#include <string.h>

static uint8_t frame[512];
static struct display_capabilities caps;
static const struct device *panel = DEVICE_DT_GET(DT_CHOSEN(zephyr_display));

static void portrait_flush(lv_display_t *display, const lv_area_t *area, uint8_t *pixels) {
    int width = lv_area_get_width(area), height = lv_area_get_height(area);
    int stride = lv_draw_buf_width_to_stride(width, LV_COLOR_FORMAT_I1);
    pixels += 8; /* LVGL I1 palette, followed by MSB-first packed rows. */
    for (int y = 0; y < height; y++) {
        for (int x = 0; x < width; x++) {
            bool on = (pixels[y * stride + x / 8] >> (7 - x % 8)) & 1;
            zms_portrait_pixel(frame, area->x1+x, area->y1+y, on,
                               caps.screen_info & SCREEN_INFO_MONO_VTILED,
                               caps.screen_info & SCREEN_INFO_MONO_MSB_FIRST,
                               caps.current_pixel_format == PIXEL_FORMAT_MONO10);
        }
    }
    if (lv_display_flush_is_last(display)) {
        struct display_buffer_descriptor desc = {
            .width=128, .height=32, .pitch=128, .buf_size=sizeof(frame),
        };
        display_write(panel, 0, 0, &desc, frame);
    }
    lv_display_flush_ready(display);
}

bool zms_portrait_init(void) {
    lv_display_t *display = lv_display_get_default();
    display_get_capabilities(panel, &caps);
    if (!display || !device_is_ready(panel) || caps.x_resolution != 128 || caps.y_resolution != 32 ||
        (caps.current_pixel_format != PIXEL_FORMAT_MONO01 && caps.current_pixel_format != PIXEL_FORMAT_MONO10))
        return false;
    memset(frame, caps.current_pixel_format == PIXEL_FORMAT_MONO10 ? 0 : 255, sizeof(frame));
    lv_display_set_flush_cb(display, portrait_flush);
    lv_display_set_resolution(display, 32, 128);
    return true;
}

#ifdef ZMS_SCREEN_SMOKE
const uint8_t *zms_portrait_frame(void) { return frame; }
#endif
