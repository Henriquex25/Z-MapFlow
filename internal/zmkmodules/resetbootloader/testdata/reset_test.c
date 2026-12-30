#include <runtime.h>
#include "reset_bootloader.c"
/* Like ZMK's init entry, this pointer must resolve through the linker wrapper. */
static int (*erase_init)(void) = zmk_settings_erase;
int main(void) {
 erase_error = -5;
 assert(erase_init() == -5);
 application_init();
 assert(schedules == 0 && reboot_count == 0);
 erase_error = 0;
 assert(erase_init() == 0);
 application_init();
 assert(schedules == 1 && scheduled_delay == 1500 && reboot_count == 0);
#if CONFIG_RETENTION_BOOT_MODE
 bootmode_error = -1;
 bootloader_work.handler(0);
 assert(requested_mode == BOOT_MODE_TYPE_BOOTLOADER && reboot_count == 0);
 bootmode_error = 0;
 bootloader_work.handler(0);
 assert(reboot_count == 1 && reboot_type == SYS_REBOOT_WARM);
#else
 bootloader_work.handler(0);
 assert(reboot_count == 1 && reboot_type == 0x57);
#endif
 erase_error = -5;
 assert(erase_init() == -5);
 application_init();
 assert(schedules == 1); /* A failed erase must not retain the previous success. */
 return 0;
}
