import unittest
from generate_oled_font import compact_bitmap, generate


class PortraitFontTest(unittest.TestCase):
    def test_removes_doubled_columns_without_changing_rows(self):
        # 1100 / 1100 / 0011 / 0011 -> 10 / 10 / 01 / 01
        self.assertEqual(compact_bitmap(bytes([0xCC, 0x33]), 4, 4), bytes([0xA5]))

    def test_packed_rows_need_not_be_byte_aligned(self):
        # 101 / 010 -> 11 / 00, padded at the end of the glyph only.
        self.assertEqual(compact_bitmap(bytes([0xA8]), 3, 2), bytes([0xC0]))
        self.assertEqual(compact_bitmap(b'', 0, 0), b'')

    def test_rejects_truncated_data_and_unreviewed_upstream_changes(self):
        with self.assertRaises(ValueError):
            compact_bitmap(b'\0', 16, 16)
        with self.assertRaises(ValueError):
            generate('a different upstream font')


if __name__ == '__main__':
    unittest.main()
