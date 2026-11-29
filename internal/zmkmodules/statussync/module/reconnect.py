#!/usr/bin/env python3
"""Repair scan failure recovery in the pinned ZMK split central.

Write only a build-local copy. Never change the cached ZMK checkout. Keep the
upstream source/license and reject a different revision instead of guessing.
"""

import hashlib
import sys
from pathlib import Path

UPSTREAM_SHA256 = "46455685cbaa16e4508a70fdd27ca5301f0288165efd6b343598eb963c9b0f3b"

SCAN_STATE = "static bool is_scanning = false;"
RETRY = """

/* Z-MapFlow: a transient scan failure must not strand sleeping peripherals.
 * Retry the existing transport, preserving bonds and healthy connections. */
static void zmapflow_scan_retry_cb(struct k_work *work) {
    start_scanning();
}
K_WORK_DELAYABLE_DEFINE(zmapflow_scan_retry, zmapflow_scan_retry_cb);
"""

OLD_STOP = """    is_scanning = false;

    int err = bt_le_scan_stop();
    if (err < 0) {
        LOG_ERR("Stop LE scan failed (err %d)", err);
        return err;
    }

    return 0;"""
NEW_STOP = """    k_work_cancel_delayable(&zmapflow_scan_retry);
    int err = bt_le_scan_stop();
    if (err < 0 && err != -EALREADY) {
        LOG_ERR("Stop LE scan failed (err %d)", err);
        return err;
    }

    is_scanning = false;
    return 0;"""

OLD_RESERVE = """    int err = stop_scanning();
    if (err < 0) {
        return false;
    }"""
NEW_RESERVE = """    int err = stop_scanning();
    if (err < 0) {
        release_peripheral_slot(slot_idx);
        start_scanning();
        return false;
    }"""

OLD_START = """    // Start scanning otherwise.
    is_scanning = true;
    int err = bt_le_scan_start(BT_LE_SCAN_PASSIVE, split_central_device_found);
    if (err < 0) {
        LOG_ERR("Scanning failed to start (err %d)", err);
        return err;
    }

    LOG_DBG("Scanning successfully started");"""
NEW_START = """    // Mark the pending start, but roll it back on controller failure.
    // Advertising callbacks can stop scanning before this API returns.
    is_scanning = true;
    int err = bt_le_scan_start(BT_LE_SCAN_PASSIVE, split_central_device_found);
    if (err < 0 && err != -EALREADY) {
        is_scanning = false;
        LOG_ERR("Scanning failed to start (err %d); retrying in 500 ms", err);
        k_work_reschedule(&zmapflow_scan_retry, K_MSEC(500));
        return err;
    }
    k_work_cancel_delayable(&zmapflow_scan_retry);

    LOG_DBG("Scanning successfully started");"""


def repair(source: str) -> str:
    for old, new in (
        (SCAN_STATE, SCAN_STATE + RETRY),
        (OLD_STOP, NEW_STOP),
        (OLD_RESERVE, NEW_RESERVE),
        (OLD_START, NEW_START),
    ):
        if source.count(old) != 1:
            raise ValueError("Unsupported ZMK split central: recovery block differs")
        source = source.replace(old, new, 1)
    return source


def generate(original: Path, destination: Path) -> None:
    raw = original.read_bytes()
    if hashlib.sha256(raw).hexdigest() != UPSTREAM_SHA256:
        raise ValueError("Unsupported ZMK split central revision; review reconnect repair")
    output = repair(raw.decode("utf-8"))
    destination.parent.mkdir(parents=True, exist_ok=True)
    destination.write_text(output, encoding="utf-8", newline="\n")


if __name__ == "__main__":
    try:
        generate(Path(sys.argv[1]), Path(sys.argv[2]))
    except (IndexError, OSError, ValueError) as error:
        sys.exit(str(error))
