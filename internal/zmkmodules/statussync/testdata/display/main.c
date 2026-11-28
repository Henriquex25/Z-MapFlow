/* SPDX-License-Identifier: MIT */
#include <zephyr/kernel.h>
#include <zephyr/device.h>
#include <zephyr/drivers/display.h>
#include <zephyr/init.h>
#include <lvgl.h>
#include <zmapflow/status.h>
#include <stdio.h>
#include <string.h>
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
#include <zmapflow/portrait_font.h>
#endif

#define CHECK(condition) do { if (!(condition)) { \
    printf("SCREEN_FAILED: line %d: %s\n", __LINE__, #condition); return 1; \
} } while (0)

lv_obj_t *zmk_display_status_screen(void);
void zms_screen_smoke_update(void);
static struct zms_snapshot snapshot;
bool zms_smoke_connected;
int zms_smoke_battery = 85;
struct zms_snapshot zms_get_snapshot(void) { return snapshot; }
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
extern const uint8_t *zms_portrait_frame(void);
static void dump_frame(const char *name) {
    printf("%s=", name);
    for (int i=0; i<512; i++) printf("%02x", zms_portrait_frame()[i]);
    puts("");
}
#endif
static int set_mono(void) {
    return display_set_pixel_format(DEVICE_DT_GET(DT_CHOSEN(zephyr_display)), PIXEL_FORMAT_MONO10);
}
SYS_INIT(set_mono, APPLICATION, 0);

int main(void) {
    printf("POOL=%d DISPLAY_READY=%d\n", CONFIG_LV_Z_MEM_POOL_SIZE, lv_display_get_default() != NULL);
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
    printf("PORTRAIT_STYLE=%d\n", CONFIG_ZMAPFLOW_OLED_LAYER_STYLE);
#endif
    lv_display_t *display = lv_display_get_default();
    lv_theme_t *theme = lv_theme_mono_init(display, false, CONFIG_LV_FONT_DEFAULT,
                                          &lv_font_montserrat_12, CONFIG_LV_FONT_DEFAULT);
    lv_display_set_theme(display, theme);
    /* Compare to a plain screen, just as ZMK's built-in screen is created. */
    lv_obj_t *reference = lv_obj_create(NULL);
    lv_color_t background = lv_obj_get_style_bg_color(reference, LV_PART_MAIN);
    lv_color_t foreground = lv_obj_get_style_text_color(reference, LV_PART_MAIN);
    lv_obj_delete(reference);
    lv_obj_t *screen = zmk_display_status_screen();
    if (!screen) {
        puts("SCREEN_UNAVAILABLE");
        return 1;
    }
    lv_screen_load(screen);
    lv_timer_handler();
    lv_obj_t *layer = lv_obj_get_child(screen, 0);
    lv_obj_t *output = lv_obj_get_child(screen, 1);
    lv_obj_t *battery = lv_obj_get_child(screen, 2);
    CHECK(lv_color_eq(lv_obj_get_style_bg_color(screen, 0), background));
    CHECK(lv_color_eq(lv_obj_get_style_text_color(screen, 0), foreground));
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
    CHECK(lv_obj_get_style_text_font(output, 0) == &zms_portrait_font);
    CHECK(lv_obj_get_style_text_font(battery, 0) == &zms_portrait_font);
    CHECK(zms_portrait_font.fallback == &lv_font_montserrat_14);
    CHECK(zms_portrait_font.line_height == 16);
    CHECK(lv_display_get_horizontal_resolution(display) == 32);
    CHECK(lv_display_get_vertical_resolution(display) == 128);
    CHECK(lv_obj_get_child_count(screen) == 6);
    int initial_output_y = lv_obj_get_y(output);
    int initial_output_height = lv_obj_get_height(output);
    int initial_battery_y = lv_obj_get_y(battery);
#else
    CHECK(lv_obj_get_style_text_font(output, 0) == &lv_font_montserrat_16);
    CHECK(lv_obj_get_style_text_font(battery, 0) == &lv_font_montserrat_16);
#endif
    const lv_font_t *layer_font = lv_obj_get_style_text_font(layer, 0);
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
    CHECK(layer_font == &zms_portrait_font);
    for(int c=33; c<128; c++) {
        lv_font_glyph_dsc_t glyph;
        CHECK(lv_font_get_glyph_dsc(layer_font, &glyph, c, 0));
        CHECK(glyph.adv_w == 8 && glyph.box_w <= 8);
        int y = layer_font->line_height - layer_font->base_line - glyph.box_h - glyph.ofs_y;
        CHECK(y >= 0 && y + glyph.box_h <= layer_font->line_height);
    }
    uint32_t symbols[] = {0xf1eb,0xf00c,0xf00d,0xf240,0xf241,0xf242,0xf243,0xf244,0xf0e7,0xf11c,0xf287,0xf013};
    for(int i=0; i<ARRAY_SIZE(symbols); i++) {
        lv_font_glyph_dsc_t glyph;
        CHECK(lv_font_get_glyph_dsc(layer_font, &glyph, symbols[i], 0));
        CHECK(!glyph.is_placeholder && glyph.resolved_font == &lv_font_montserrat_14);
        CHECK(glyph.box_w <= 32);
        int y = layer_font->line_height - layer_font->base_line - glyph.box_h - glyph.ofs_y;
        CHECK(y >= 0 && y + glyph.box_h <= layer_font->line_height);
    }
#else
    CHECK(layer_font == &lv_font_montserrat_12);
#endif
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT) && !IS_ENABLED(CONFIG_ZMAPFLOW_STATUS_SYNC)
    for (int i=0; i<3; i++) {
        zms_smoke_connected = i == 1;
        zms_screen_smoke_update();
        lv_timer_handler();
        CHECK(strcmp(lv_label_get_text(output), i == 1 ? LV_SYMBOL_WIFI "\n" LV_SYMBOL_OK : LV_SYMBOL_WIFI "\n" LV_SYMBOL_CLOSE) == 0);
        CHECK(strcmp(lv_label_get_text(layer), "") == 0);
        CHECK(lv_obj_has_flag(layer,LV_OBJ_FLAG_HIDDEN));
        CHECK(lv_obj_has_flag(lv_obj_get_child(screen,4),LV_OBJ_FLAG_HIDDEN));
        CHECK(lv_obj_has_flag(lv_obj_get_child(screen,5),LV_OBJ_FLAG_HIDDEN));
        CHECK(lv_label_get_long_mode(output) == LV_LABEL_LONG_MODE_CLIP);
        CHECK(strcmp(lv_label_get_text(battery),"85%") == 0);
        CHECK(lv_obj_get_y(lv_obj_get_child(screen,3)) < lv_obj_get_y(battery));
        CHECK(lv_obj_get_y(battery) + lv_obj_get_height(battery) < lv_obj_get_y(output));
        CHECK(lv_obj_get_y(output) == initial_output_y);
        CHECK(lv_obj_get_height(output) == initial_output_height);
        CHECK(lv_obj_get_y(battery) == initial_battery_y);
        lv_refr_now(display);
        const char *frames[] = {"DISCONNECTED_FRAME", "CONNECTED_FRAME", "DISCONNECTED_AGAIN_FRAME"};
        dump_frame(frames[i]);
    }
    puts("SCREEN_OK: peripheral disconnected/connected/reconnected, icons and battery only");
    for (;;) k_sleep(K_SECONDS(1));
#endif
    CHECK(strcmp(lv_label_get_text(layer), "Waiting for dongle") == 0);
    CHECK(strcmp(lv_label_get_text(battery), "85%") == 0);
    snapshot.valid = true;
    snapshot.packet = (struct zms_packet){.version=ZMS_VERSION, .profile=1, .output=ZMS_OUTPUT_USB};
    for (int i = 0; i < 100; i++) {
        snapshot.packet.layer = i % 32;
        zms_copy_name(snapshot.packet.name, i % 2 ? "NAV LEFT" : "LONG_LAYER_NAME");
        zms_screen_smoke_update();
        lv_timer_handler();
        k_msleep(10);
    }
    CHECK(strcmp(lv_label_get_text(output), LV_SYMBOL_USB) == 0);
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
    lv_obj_t *number = lv_obj_get_child(screen,5);
    for (int i=0;i<6;i++) {
        lv_obj_t *label = lv_obj_get_child(screen,i);
        printf("LABEL=%d x=%d y=%d w=%d h=%d\n", i, (int)lv_obj_get_x(label), (int)lv_obj_get_y(label),(int)lv_obj_get_width(label),(int)lv_obj_get_height(label));
        CHECK(lv_obj_get_width(label) <= 32);
        CHECK(lv_obj_get_x(label) >= 0 && lv_obj_get_y(label) >= 0);
        CHECK(lv_obj_get_x(label)+lv_obj_get_width(label) <= 32);
        CHECK(lv_obj_get_y(label)+lv_obj_get_height(label) <= 128);
        CHECK(lv_obj_get_style_text_font(label, 0) == &zms_portrait_font);
        CHECK(lv_label_get_long_mode(label) == (i == 0 ? LV_LABEL_LONG_MODE_SCROLL_CIRCULAR : LV_LABEL_LONG_MODE_CLIP));
    }
    CHECK(lv_obj_has_flag(layer,LV_OBJ_FLAG_HIDDEN) == (CONFIG_ZMAPFLOW_OLED_LAYER_STYLE==1));
    CHECK(lv_obj_has_flag(number,LV_OBJ_FLAG_HIDDEN) == (CONFIG_ZMAPFLOW_OLED_LAYER_STYLE==0));
    CHECK(strcmp(lv_label_get_text(number),"3")==0);
    /* USB has one route row: keyboard follows it with the ordinary gap,
     * rather than reserving an invisible Bluetooth profile/status row. */
    int usb_keyboard_y = lv_obj_get_y(lv_obj_get_child(screen,4));
    int usb_gap = lv_obj_get_style_text_line_space(output,0);
    CHECK(usb_keyboard_y == lv_obj_get_y(output)+lv_obj_get_height(output)+usb_gap);
    /* Dump real LVGL-rendered pixels for a reviewable portrait preview. */
    dump_frame("FRAME");
#else
    CHECK(lv_obj_get_y(output) == 0 && lv_obj_get_y(battery) == 0);
    CHECK(lv_obj_get_x(battery) + lv_obj_get_width(battery) <= 128);
    CHECK(lv_obj_get_x(output) + lv_obj_get_width(output) < lv_obj_get_x(battery));
    CHECK(lv_obj_get_y(layer) >= 16 && lv_obj_get_y(layer) + lv_obj_get_height(layer) <= 32);
#endif
    /* Short names remain static; measure the configured font, not strlen. */
    zms_copy_name(snapshot.packet.name, "BASE");
    zms_screen_smoke_update();
    lv_timer_handler();
    printf("BASE_WIDTH=%d\n", (int)lv_text_get_width("BASE",4,layer_font,lv_obj_get_style_text_letter_space(layer,0)));
    CHECK(lv_label_get_long_mode(layer) == LV_LABEL_LONG_MODE_CLIP);
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
    CHECK(lv_text_get_width("BASE",4,layer_font,lv_obj_get_style_text_letter_space(layer,0)) == 32);
    CHECK(lv_anim_count_running() == 0);
    lv_refr_now(display);
    dump_frame("USB_FRAME");
#endif
    zms_copy_name(snapshot.packet.name, "LONG_LAYER_NAME");
    zms_screen_smoke_update();
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
    CHECK(lv_label_get_long_mode(layer) == LV_LABEL_LONG_MODE_SCROLL_CIRCULAR);
#endif
    snapshot.packet.output = ZMS_OUTPUT_BLE;
    snapshot.packet.flags = ZMS_PROFILE_BONDED | ZMS_PROFILE_CONNECTED;
    zms_smoke_battery = 100;
    zms_screen_smoke_update();
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
    lv_timer_handler();
    CHECK(strcmp(lv_label_get_text(output), LV_SYMBOL_WIFI "\n2 " LV_SYMBOL_OK) == 0);
    CHECK(lv_obj_get_y(output) == initial_output_y);
    CHECK(lv_obj_get_y(battery) == initial_battery_y);
    CHECK(strcmp(lv_label_get_text(battery), "100%") == 0);
    CHECK(lv_label_get_long_mode(battery) == LV_LABEL_LONG_MODE_CLIP);
    int gap = lv_obj_get_style_text_line_space(output, 0);
    CHECK(gap >= (CONFIG_ZMAPFLOW_OLED_LAYER_STYLE == 2 ? 2 : 5));
    printf("PORTRAIT_FONT=14 GAP=%d\n", gap);
    lv_obj_t *icon = lv_obj_get_child(screen,3);
    lv_obj_t *keyboard = lv_obj_get_child(screen,4);
    CHECK(lv_obj_get_y(keyboard) == usb_keyboard_y+zms_portrait_font.line_height+gap);
    CHECK(lv_obj_get_y(battery) >= lv_obj_get_y(icon)+lv_obj_get_height(icon)+gap);
    CHECK(lv_obj_get_y(output) >= lv_obj_get_y(battery)+lv_obj_get_height(battery)+gap);
    CHECK(lv_obj_get_y(keyboard) >= lv_obj_get_y(output)+lv_obj_get_height(output)+gap);
    lv_obj_t *footer = CONFIG_ZMAPFLOW_OLED_LAYER_STYLE == 1 ? number : layer;
    CHECK(lv_obj_get_y(footer) >= lv_obj_get_y(keyboard)+lv_obj_get_height(keyboard)+gap);
    if (CONFIG_ZMAPFLOW_OLED_LAYER_STYLE == 2)
        CHECK(lv_obj_get_y(number) >= lv_obj_get_y(layer)+lv_obj_get_height(layer)+gap);
    /* Capture an idle, fitting BASE + full battery + active BLE profile using
     * the real rasterizer, not a diagram with independently chosen fonts. */
    zms_copy_name(snapshot.packet.name, "BASE");
    snapshot.packet.layer = 0;
    zms_screen_smoke_update();
    lv_refr_now(display);
    dump_frame("UNIFORM_FRAME");
    CHECK(lv_anim_count_running() == 0);
    /* Repeated USB/BLE changes leave no stale empty row or scrolling text. */
    for (int i=0; i<4; i++) {
        snapshot.packet.output = i % 2 ? ZMS_OUTPUT_BLE : ZMS_OUTPUT_USB;
        zms_screen_smoke_update();
        lv_timer_handler();
        CHECK(lv_obj_get_y(keyboard) == usb_keyboard_y+(i%2 ? zms_portrait_font.line_height+gap : 0));
        CHECK(lv_obj_get_y(output) == initial_output_y);
        CHECK(lv_obj_get_y(battery) == initial_battery_y);
        CHECK(lv_anim_count_running() == 0);
    }
    snapshot.packet.layer = 3;
    zms_copy_name(snapshot.packet.name, "LONG_LAYER_NAME");
#else
    CHECK(strcmp(lv_label_get_text(output), LV_SYMBOL_WIFI " 2 " LV_SYMBOL_OK) == 0);
#endif
    snapshot.packet.output = ZMS_OUTPUT_NONE;
    zms_screen_smoke_update();
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
    CHECK(strcmp(lv_label_get_text(output), LV_SYMBOL_WIFI "\n2 " LV_SYMBOL_CLOSE) == 0);
#else
    CHECK(strcmp(lv_label_get_text(output), LV_SYMBOL_WIFI " 2 " LV_SYMBOL_CLOSE) == 0);
#endif
    snapshot.packet.flags = 0;
    zms_screen_smoke_update();
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
    CHECK(strcmp(lv_label_get_text(output), LV_SYMBOL_WIFI "\n2 " LV_SYMBOL_SETTINGS) == 0);
#else
    CHECK(strcmp(lv_label_get_text(output), LV_SYMBOL_WIFI " 2 " LV_SYMBOL_SETTINGS) == 0);
#endif
    snapshot.packet.name[0] = '\0';
    zms_screen_smoke_update();
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
    CHECK(!lv_obj_has_flag(number,LV_OBJ_FLAG_HIDDEN));
    CHECK(strcmp(lv_label_get_text(number),"3")==0);
#else
    CHECK(strcmp(lv_label_get_text(layer), LV_SYMBOL_KEYBOARD " 3") == 0);
#endif
    snapshot.valid = false;
    zms_screen_smoke_update();
    lv_timer_handler();
    CHECK(strcmp(lv_label_get_text(layer), "Waiting for dongle") == 0);
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
    CHECK(!lv_obj_has_flag(layer,LV_OBJ_FLAG_HIDDEN));
    CHECK(lv_obj_has_flag(number,LV_OBJ_FLAG_HIDDEN));
    CHECK(lv_anim_count_running() > 0);
    CHECK(lv_obj_get_y(output) == initial_output_y);
    CHECK(lv_obj_get_y(battery) == initial_battery_y);
    CHECK(lv_obj_get_height(output) == initial_output_height);
#endif
    /* An explicit inversion must still follow the same native theme. */
    theme = lv_theme_mono_init(display, true, CONFIG_LV_FONT_DEFAULT,
                               &lv_font_montserrat_12, CONFIG_LV_FONT_DEFAULT);
    lv_display_set_theme(display, theme);
    lv_obj_report_style_change(NULL);
    CHECK(!lv_color_eq(lv_obj_get_style_bg_color(screen, 0), background));
    puts("SCREEN_OK: native theme/inversion, fonts, symbols, layout, 100 updates and stale state");
    for (;;) k_sleep(K_SECONDS(1));
    return 0;
}
