/* SPDX-License-Identifier: MIT */
#include <zephyr/kernel.h>
#include <zephyr/init.h>
#include <zephyr/sys/reboot.h>
#include <zephyr/logging/log.h>
#if IS_ENABLED(CONFIG_RETENTION_BOOT_MODE)
#include <zephyr/retention/bootmode.h>
#endif

LOG_MODULE_REGISTER(zmapflow_reset, LOG_LEVEL_INF);
static bool erase_succeeded;

int __real_zmk_settings_erase(void);
int __wrap_zmk_settings_erase(void) {
    int rc = __real_zmk_settings_erase();
    erase_succeeded = (rc == 0);
    if (rc != 0) {
        LOG_ERR("Settings erase failed (%d); staying in reset firmware", rc);
    }
    return rc;
}

static void enter_bootloader(struct k_work *work) {
#if IS_ENABLED(CONFIG_RETENTION_BOOT_MODE)
    int rc = bootmode_set(BOOT_MODE_TYPE_BOOTLOADER);
    if (rc < 0) {
        LOG_ERR("Cannot request bootloader (%d)", rc);
        return;
    }
    sys_reboot(SYS_REBOOT_WARM);
#else
    /* Same Adafruit nRF52 UF2 request used by ZMK v0.3 &bootloader. */
    sys_reboot(0x57);
#endif
}
K_WORK_DELAYABLE_DEFINE(bootloader_work, enter_bootloader);

static int schedule_bootloader(void) {
    if (erase_succeeded) {
        /* Allow the host to observe USB removal before the UF2 volume returns. */
        k_work_schedule(&bootloader_work, K_MSEC(1500));
    }
    return 0;
}
SYS_INIT(schedule_bootloader, APPLICATION, CONFIG_APPLICATION_INIT_PRIORITY);
