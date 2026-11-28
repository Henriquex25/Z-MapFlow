/* SPDX-License-Identifier: MIT
 * Status screen updates run on ZMK's display queue, never in Bluetooth RX.
 */
#include <zephyr/kernel.h>
#include <lvgl.h>
#include <zmk/display.h>
#include <zmk/battery.h>
#include <zmk/events/battery_state_changed.h>
#if IS_ENABLED(CONFIG_USB_DEVICE_STACK)
#include <zmk/usb.h>
#include <zmk/events/usb_conn_state_changed.h>
#endif
#include <zmapflow/status.h>
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
#include <zmapflow/portrait.h>
#if IS_ENABLED(CONFIG_ZMK_SPLIT_ROLE_CENTRAL)
#include <zmk/keymap.h>
#include <zmk/endpoints.h>
#include <zmk/ble.h>
#include <zmk/events/layer_state_changed.h>
#include <zmk/events/endpoint_changed.h>
#include <zmk/events/ble_active_profile_changed.h>
#elif !IS_ENABLED(CONFIG_ZMAPFLOW_STATUS_SYNC)
#include <zmk/split/bluetooth/peripheral.h>
#include <zmk/events/split_peripheral_status_changed.h>
#endif
#endif
#include <stdio.h>
#include <string.h>

static lv_obj_t *layer_label, *output_label, *battery_label;
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
static lv_obj_t *battery_icon, *layer_icon, *layer_number;
#endif
struct screen_state {
    struct zms_snapshot remote;
    int battery;
    bool usb_powered, layer_known;
    char name[64];
};
static struct screen_state get_state(const zmk_event_t *eh) {
    struct screen_state state = {.battery=-1};
#if IS_ENABLED(CONFIG_ZMAPFLOW_STATUS_SYNC) && !IS_ENABLED(CONFIG_ZMK_SPLIT_ROLE_CENTRAL)
    state.remote = zms_get_snapshot();
    state.layer_known = state.remote.valid;
    snprintf(state.name, sizeof(state.name), "%s", state.remote.packet.name);
#elif IS_ENABLED(CONFIG_ZMK_SPLIT_ROLE_CENTRAL)
    state.remote.valid = state.layer_known = true;
    struct zms_packet *p = &state.remote.packet;
    p->layer = zmk_keymap_highest_layer_active();
    const char *name = zmk_keymap_layer_name(zmk_keymap_layer_index_to_id(p->layer));
    snprintf(state.name, sizeof(state.name), "%s", name ? name : "");
    p->profile = zmk_ble_active_profile_index();
    if (zmk_ble_active_profile_is_connected()) p->flags |= ZMS_PROFILE_CONNECTED;
    if (!zmk_ble_active_profile_is_open()) p->flags |= ZMS_PROFILE_BONDED;
    struct zmk_endpoint_instance endpoint = zmk_endpoint_get_selected();
    p->output = endpoint.transport == ZMK_TRANSPORT_USB ? ZMS_OUTPUT_USB :
                endpoint.transport == ZMK_TRANSPORT_BLE ? ZMS_OUTPUT_BLE : ZMS_OUTPUT_NONE;
    if (endpoint.transport == ZMK_TRANSPORT_BLE) p->profile = endpoint.ble.profile_index;
#else
    /* A normal peripheral does not know the central's layer/host output. */
    state.remote.valid = zmk_split_bt_peripheral_is_connected();
#endif
#if IS_ENABLED(CONFIG_ZMK_BATTERY_REPORTING)
    state.battery = zmk_battery_state_of_charge();
#endif
#if IS_ENABLED(CONFIG_USB_DEVICE_STACK)
    state.usb_powered = zmk_usb_is_powered();
#endif
    return state;
}
/* Battery/USB events must not restart a name/message's scrolling animation. */
static void set_text(lv_obj_t *label, const char *text) {
    if (strcmp(lv_label_get_text(label), text)) lv_label_set_text(label, text);
    lv_obj_update_layout(label);
    lv_point_t size;
    lv_text_get_size(&size, text, lv_obj_get_style_text_font(label, LV_PART_MAIN),
                    lv_obj_get_style_text_letter_space(label, LV_PART_MAIN),
                    lv_obj_get_style_text_line_space(label, LV_PART_MAIN),
                    LV_COORD_MAX, LV_TEXT_FLAG_NONE);
    int width = lv_obj_get_content_width(label);
    lv_label_long_mode_t mode = width > 0 && size.x > width ?
        LV_LABEL_LONG_MODE_SCROLL_CIRCULAR : LV_LABEL_LONG_MODE_CLIP;
    if (lv_label_get_long_mode(label) != mode) lv_label_set_long_mode(label, mode);
}
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
static void layout_portrait(bool show_name, bool show_number) {
    /* Keep two rows for the connection/profile, even on USB, so the battery
     * does not jump when the output changes. All fields use the small theme
     * font: the largest stock theme size that fits BASE and 100% in 32px. */
    int line = lv_font_get_line_height(lv_obj_get_style_text_font(output_label, LV_PART_MAIN));
    bool extra_row = show_name && show_number;
    int rows = extra_row ? 7 : 6;
    int gap = MIN(5, MAX(0, (128 - 4 - rows * line) / (rows - 1)));
    int top = extra_row ? 2 : 4;
    int step = line + gap;
    lv_obj_t *labels[] = {output_label, battery_icon, battery_label, layer_icon, layer_label, layer_number};
    const int slots[] = {0, 2, 3, 4, 5, extra_row ? 6 : 5};
    for (int i = 0; i < ARRAY_SIZE(labels); i++) {
        int y = top + slots[i] * step;
        if (lv_obj_get_y(labels[i]) != y) lv_obj_set_y(labels[i], y);
    }
    if (lv_obj_get_style_text_line_space(output_label, LV_PART_MAIN) != gap)
        lv_obj_set_style_text_line_space(output_label, gap, LV_PART_MAIN);
}
#endif
static void render(struct screen_state state) {
    if (!layer_label || !output_label || !battery_label) return;
    char layer[80], battery[16], route[24];
    const struct zms_packet *p = &state.remote.packet;
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
    const char *status = !(p->flags & ZMS_PROFILE_BONDED) ? LV_SYMBOL_SETTINGS :
                         p->output == ZMS_OUTPUT_BLE ? LV_SYMBOL_OK : LV_SYMBOL_CLOSE;
    if (!state.remote.valid) {
        snprintf(layer, sizeof(layer), "%s", IS_ENABLED(CONFIG_ZMAPFLOW_STATUS_SYNC) ?
                 "Waiting for dongle" : "");
        snprintf(route, sizeof(route), LV_SYMBOL_WIFI LV_SYMBOL_CLOSE);
    } else if (!state.layer_known) {
        layer[0] = '\0';
        snprintf(route, sizeof(route), LV_SYMBOL_WIFI "\n" LV_SYMBOL_OK);
    } else {
        snprintf(layer, sizeof(layer), "%s", state.name[0] ? state.name : "Layer");
        if (p->output == ZMS_OUTPUT_USB) snprintf(route, sizeof(route), LV_SYMBOL_USB);
        else snprintf(route, sizeof(route), LV_SYMBOL_WIFI "\n%u %s", p->profile+1, status);
    }
    bool show_number = state.layer_known && (CONFIG_ZMAPFLOW_OLED_LAYER_STYLE != 0 || !state.name[0]);
    bool show_name = state.layer_known ? CONFIG_ZMAPFLOW_OLED_LAYER_STYLE != 1 :
                     IS_ENABLED(CONFIG_ZMAPFLOW_STATUS_SYNC);
    if (show_name) lv_obj_remove_flag(layer_label, LV_OBJ_FLAG_HIDDEN);
    else lv_obj_add_flag(layer_label, LV_OBJ_FLAG_HIDDEN);
    if (show_number) lv_obj_remove_flag(layer_number, LV_OBJ_FLAG_HIDDEN);
    else lv_obj_add_flag(layer_number, LV_OBJ_FLAG_HIDDEN);
    if (state.layer_known) lv_obj_remove_flag(layer_icon, LV_OBJ_FLAG_HIDDEN);
    else lv_obj_add_flag(layer_icon, LV_OBJ_FLAG_HIDDEN);
    layout_portrait(show_name, show_number);
    char number[8];
    snprintf(number, sizeof(number), "%u", p->layer);
    set_text(layer_number, number);
    const char *icon = state.battery > 95 ? LV_SYMBOL_BATTERY_FULL :
                       state.battery > 65 ? LV_SYMBOL_BATTERY_3 :
                       state.battery > 35 ? LV_SYMBOL_BATTERY_2 :
                       state.battery > 5 ? LV_SYMBOL_BATTERY_1 : LV_SYMBOL_BATTERY_EMPTY;
    set_text(battery_icon, state.usb_powered ? LV_SYMBOL_CHARGE : icon);
    if (state.battery >= 0) snprintf(battery, sizeof(battery), "%d%%", state.battery);
    else snprintf(battery, sizeof(battery), "--");
#else
    if (!state.remote.valid) {
        snprintf(layer, sizeof(layer), "Waiting for dongle");
        snprintf(route, sizeof(route), LV_SYMBOL_WIFI " " LV_SYMBOL_CLOSE);
    } else {
        if (p->name[0]) snprintf(layer, sizeof(layer), LV_SYMBOL_KEYBOARD " %s", p->name);
        else snprintf(layer, sizeof(layer), LV_SYMBOL_KEYBOARD " %u", p->layer);
        if (p->output == ZMS_OUTPUT_USB) snprintf(route, sizeof(route), LV_SYMBOL_USB);
        else snprintf(route, sizeof(route), LV_SYMBOL_WIFI " %u %s", p->profile+1,
                      !(p->flags & ZMS_PROFILE_BONDED) ? LV_SYMBOL_SETTINGS :
                      p->output == ZMS_OUTPUT_BLE ? LV_SYMBOL_OK : LV_SYMBOL_CLOSE);
    }
    const char *charge = state.usb_powered ? LV_SYMBOL_CHARGE " " : "";
    if (state.battery >= 0) snprintf(battery,sizeof(battery),"%s%d%%",charge,state.battery);
    else snprintf(battery,sizeof(battery),"%s--",charge);
#endif
    set_text(layer_label,layer);
    set_text(output_label,route);
    set_text(battery_label,battery);
}
ZMK_DISPLAY_WIDGET_LISTENER(zms_screen, struct screen_state, render, get_state)
#if IS_ENABLED(CONFIG_ZMAPFLOW_STATUS_SYNC) && !IS_ENABLED(CONFIG_ZMK_SPLIT_ROLE_CENTRAL)
ZMK_SUBSCRIPTION(zms_screen, zms_status_changed);
#elif IS_ENABLED(CONFIG_ZMK_SPLIT_ROLE_CENTRAL)
ZMK_SUBSCRIPTION(zms_screen, zmk_layer_state_changed);
ZMK_SUBSCRIPTION(zms_screen, zmk_endpoint_changed);
ZMK_SUBSCRIPTION(zms_screen, zmk_ble_active_profile_changed);
#else
ZMK_SUBSCRIPTION(zms_screen, zmk_split_peripheral_status_changed);
#endif
#if IS_ENABLED(CONFIG_ZMK_BATTERY_REPORTING)
ZMK_SUBSCRIPTION(zms_screen, zmk_battery_state_changed);
#endif
#if IS_ENABLED(CONFIG_USB_DEVICE_STACK)
ZMK_SUBSCRIPTION(zms_screen, zmk_usb_conn_state_changed);
#endif

lv_obj_t *zmk_display_status_screen(void) {
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
    if (!zms_portrait_init()) return NULL;
#endif
    lv_obj_t *root = lv_obj_create(NULL);
    if (!root) return NULL;
    /* Inherit ZMK's monochrome theme, inversion and fonts exactly as its
     * built-in status screen does. Logical black/white need not match the
     * physical OLED's on/off pixels; forcing colors reverses some drivers. */
    layer_label = lv_label_create(root);
    output_label = lv_label_create(root);
    battery_label = lv_label_create(root);
    if (!layer_label || !output_label || !battery_label) {
        lv_obj_delete(root);
        layer_label = output_label = battery_label = NULL;
        return NULL;
    }
    lv_obj_set_width(layer_label,lv_pct(100));
    lv_obj_set_style_text_font(layer_label,lv_theme_get_font_small(root),LV_PART_MAIN);
    lv_label_set_long_mode(layer_label,LV_LABEL_LONG_MODE_SCROLL_CIRCULAR);
    lv_label_set_long_mode(output_label,LV_LABEL_LONG_MODE_CLIP);
    lv_obj_align(layer_label,LV_ALIGN_BOTTOM_LEFT,0,0);
    lv_obj_align(output_label,LV_ALIGN_TOP_LEFT,0,0);
    lv_obj_align(battery_label,LV_ALIGN_TOP_RIGHT,0,0);
#if IS_ENABLED(CONFIG_ZMAPFLOW_OLED_PORTRAIT)
    battery_icon = lv_label_create(root);
    layer_icon = lv_label_create(root);
    layer_number = lv_label_create(root);
    if (!battery_icon || !layer_icon || !layer_number) { lv_obj_delete(root); return NULL; }
    set_text(layer_icon, LV_SYMBOL_KEYBOARD);
    lv_obj_t *labels[] = {output_label, battery_icon, battery_label, layer_icon, layer_label, layer_number};
    for (int i = 0; i < ARRAY_SIZE(labels); i++) {
        lv_obj_set_align(labels[i], LV_ALIGN_TOP_LEFT);
        lv_obj_set_pos(labels[i], 0, 0);
        lv_obj_set_width(labels[i], 32);
        lv_obj_set_style_text_font(labels[i], lv_theme_get_font_small(root), LV_PART_MAIN);
        lv_obj_set_style_text_align(labels[i], LV_TEXT_ALIGN_CENTER, LV_PART_MAIN);
        lv_label_set_long_mode(labels[i], LV_LABEL_LONG_MODE_CLIP);
    }
    /* Montserrat 12 "BASE" is 33px at the theme's normal spacing. Preserve
     * the font size and tighten the small text by 1px to fit common names. */
    lv_obj_set_style_text_letter_space(layer_label, -1, LV_PART_MAIN);
    lv_obj_set_style_text_letter_space(battery_label, -1, LV_PART_MAIN);
#endif
    zms_screen_init();
    return root;
}
