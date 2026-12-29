#ifndef RESET_RUNTIME_H
#define RESET_RUNTIME_H
#include <stdbool.h>
#include <assert.h>
#define IS_ENABLED(x) (x)
#define LOG_LEVEL_INF 3
#define LOG_MODULE_REGISTER(...)
#define LOG_ERR(...)
#define SYS_REBOOT_WARM 1
#define CONFIG_APPLICATION_INIT_PRIORITY 90
#define APPLICATION 0
#define SYS_INIT(fn, level, priority) static int (*application_init)(void) = fn
#define BOOT_MODE_TYPE_BOOTLOADER 2
#define K_MSEC(ms) (ms)
struct k_work { int unused; };
struct k_work_delayable { void (*handler)(struct k_work *); };
#define K_WORK_DELAYABLE_DEFINE(name, fn) struct k_work_delayable name = { .handler = fn }
static int schedules, scheduled_delay, reboot_count, reboot_type, bootmode_error, requested_mode;
static int k_work_schedule(struct k_work_delayable *work, int delay) {
 (void)work; schedules++; scheduled_delay = delay; return 0;
}
static void sys_reboot(int type) { reboot_count++; reboot_type = type; }
#if CONFIG_RETENTION_BOOT_MODE
static int bootmode_set(int mode) { requested_mode = mode; return bootmode_error; }
#endif
extern int erase_error;
int zmk_settings_erase(void);
#endif
