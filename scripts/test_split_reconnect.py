"""Exercise the repaired upstream scan functions with injected BLE failures."""

import importlib.util
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
MODULE = ROOT / "internal/zmkmodules/statussync/module"
FIXTURE = ROOT / "internal/zmkmodules/statussync/testdata/reconnect_upstream.c"
SPEC = importlib.util.spec_from_file_location("split_reconnect", MODULE / "reconnect.py")
RECONNECT = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(RECONNECT)

RUNTIME = r"""
#include <assert.h>
#include <stdbool.h>
#include <stdint.h>
#include <errno.h>
#include <stddef.h>
#define LOG_DBG(...) ((void)0)
#define LOG_ERR(...) ((void)0)
#define LOG_INF(...) ((void)0)
#define CONFIG_ZMK_SPLIT_BLE_CENTRAL_PERIPHERALS 2
#define CONFIG_ZMK_SPLIT_BLE_PREF_INT 6
#define CONFIG_ZMK_SPLIT_BLE_PREF_LATENCY 30
#define CONFIG_ZMK_SPLIT_BLE_PREF_TIMEOUT 400
#define BT_HCI_OP_LE_CREATE_CONN 0x200d
#define BT_LE_SCAN_PASSIVE NULL
#define BT_CONN_LE_CREATE_CONN NULL
#define BT_LE_CONN_PARAM(...) (&fake_param)
#define K_MSEC(ms) (ms)
struct k_work { int unused; };
struct k_work_delayable { void (*handler)(struct k_work *); int delay; };
#define K_WORK_DELAYABLE_DEFINE(name, fn) static struct k_work_delayable name = {.handler=fn}
static int k_work_reschedule(struct k_work_delayable *w, int ms) { w->delay=ms; return 0; }
static int k_work_cancel_delayable(struct k_work_delayable *w) { w->delay=0; return 0; }
typedef int bt_addr_le_t;
struct bt_conn { int unused; };
struct bt_le_conn_param { int unused; };
static struct bt_le_conn_param fake_param;
static bool is_enabled=true;
struct peripheral_slot { struct bt_conn *conn; bool reserved; };
static struct peripheral_slot peripherals[2];
static struct bt_conn links[2];
static int scan_error,stop_error,create_error,scan_calls,stop_calls,create_calls,releases;
static int (*during_scan_start)(void);
static void split_central_device_found(void) {}
static int bt_le_scan_start(void *p, void (*cb)(void)) {
    scan_calls++;
    if (during_scan_start) {
        int (*callback)(void)=during_scan_start; during_scan_start=NULL; callback();
    }
    return scan_error;
}
static int bt_le_scan_stop(void) { stop_calls++; return stop_error; }
static int reserve_peripheral_slot(const bt_addr_le_t *addr) {
    int slot=*addr;
    if (peripherals[slot].reserved) return -ENOMEM;
    peripherals[slot].reserved=true;
    return slot;
}
static int release_peripheral_slot(int slot) {
    peripherals[slot].conn=NULL; peripherals[slot].reserved=false; releases++; return 0;
}
static int bt_conn_le_create(const bt_addr_le_t *addr, void *p,
                             struct bt_le_conn_param *cp, struct bt_conn **conn) {
    create_calls++;
    if (!create_error) *conn=&links[*addr];
    return create_error;
}
"""


class SplitReconnectTests(unittest.TestCase):
    def run_c(self, body, *, repaired=True):
        cc = shutil.which("cc")
        if not cc:
            self.skipTest("host C compiler unavailable")
        with tempfile.TemporaryDirectory() as directory:
            source = Path(directory) / "reconnect.c"
            upstream = FIXTURE.read_text()
            source.write_text(
                RUNTIME + (RECONNECT.repair(upstream) if repaired else upstream)
                + "\nint main(void) {\n" + body + "\n}\n",
                encoding="utf-8",
            )
            binary = Path(directory) / "reconnect-test"
            result = subprocess.run(
                [cc, "-std=c11", "-Wall", "-Wextra", "-Werror", "-Wno-unused-parameter",
                 "-Wno-unused-function", str(source), "-o", str(binary)],
                capture_output=True, text=True, timeout=30,
            )
            self.assertEqual(result.returncode, 0, result.stderr)
            result = subprocess.run([str(binary)], capture_output=True, text=True, timeout=10)
            self.assertEqual(result.returncode, 0, result.stderr)

    def test_original_upstream_reproduces_both_wedges(self):
        self.run_c("""
            scan_error=-EBUSY;
            assert(start_scanning()==-EBUSY && is_scanning);
            scan_error=0; start_scanning(); assert(scan_calls==1);
            bt_addr_le_t addr=0; stop_error=-EIO;
            split_central_eir_found(&addr); assert(peripherals[0].reserved);
            split_central_eir_found(&addr); assert(stop_calls==1);
        """, repaired=False)

    def test_advertisement_during_scan_start_keeps_stopped_state(self):
        self.run_c("""
            during_scan_start=stop_scanning;
            assert(start_scanning()==0);
            assert(!is_scanning && scan_calls==1 && stop_calls==1);
            start_scanning(); assert(is_scanning && scan_calls==2);
        """)

    def test_scan_failures_retry_and_recover_after_sleep(self):
        self.run_c("""
            peripherals[0].conn=&links[0]; peripherals[1].conn=&links[1];
            assert(start_scanning()==0 && scan_calls==0);
            // Both sleeping halves disappear. A transient controller failure
            // used to leave is_scanning=true and prevent all future attempts.
            peripherals[0].conn=NULL; peripherals[1].conn=NULL;
            scan_error=-EAGAIN;
            for (int i=0; i<8; i++) {
                assert(start_scanning()==-EAGAIN);
                assert(!is_scanning && zmapflow_scan_retry.delay==500);
            }
            scan_error=0; zmapflow_scan_retry.handler(NULL);
            assert(is_scanning && !zmapflow_scan_retry.delay && scan_calls==9);
            assert(start_scanning()==0 && scan_calls==9);
            // A later sleep/disconnect can start a fresh scan again.
            assert(stop_scanning()==0 && !is_scanning);
            assert(start_scanning()==0 && scan_calls==10);
        """)

    def test_failed_stop_releases_reserved_slot(self):
        self.run_c("""
            bt_addr_le_t addr=0; is_scanning=true; stop_error=-EIO;
            assert(!split_central_eir_found(&addr));
            assert(!peripherals[0].reserved && releases==1);
            assert(is_scanning && create_calls==0);
            // Subsequent advertising can retry the same bonded half.
            stop_error=0; assert(!split_central_eir_found(&addr));
            assert(peripherals[0].conn==&links[0] && create_calls==1);
        """)

    def test_failed_create_and_scan_retry_without_reboot(self):
        self.run_c("""
            bt_addr_le_t addr=1; is_scanning=true; create_error=-ENOMEM; scan_error=-EBUSY;
            split_central_eir_found(&addr);
            assert(!peripherals[1].reserved && !is_scanning);
            assert(zmapflow_scan_retry.delay==500);
            create_error=0; scan_error=0; zmapflow_scan_retry.handler(NULL);
            assert(is_scanning); split_central_eir_found(&addr);
            assert(peripherals[1].conn==&links[1] && create_calls==2);
        """)

    def test_already_scanning_and_transport_disable(self):
        self.run_c("""
            scan_error=-EALREADY; assert(start_scanning()==0 && is_scanning);
            stop_error=-EALREADY; assert(stop_scanning()==0 && !is_scanning);
            scan_error=-EBUSY; start_scanning(); assert(zmapflow_scan_retry.delay==500);
            int before=scan_calls; is_enabled=false;
            zmapflow_scan_retry.handler(NULL); assert(scan_calls==before);
            is_enabled=true; scan_error=0; start_scanning();
            assert(is_scanning && !zmapflow_scan_retry.delay);
        """)

    def test_changed_upstream_and_wrong_revision_are_rejected(self):
        with self.assertRaises(ValueError):
            RECONNECT.repair(FIXTURE.read_text().replace(RECONNECT.OLD_START, "changed"))
        with tempfile.TemporaryDirectory() as directory:
            target = Path(directory) / "central.c"
            with self.assertRaises(ValueError):
                RECONNECT.generate(FIXTURE, target)
            self.assertFalse(target.exists())


if __name__ == "__main__":
    unittest.main()
