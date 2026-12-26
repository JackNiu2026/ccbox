import unittest
from unittest.mock import patch, mock_open
import share_guard


class GuardTest(unittest.TestCase):
    def check(self, *, real="/guest/files", entries=(), mounts=b"", ref="/elsewhere", mounted=False):
        with patch.object(share_guard.os.path, "realpath", return_value=real), \
             patch.object(share_guard.os.path, "ismount", return_value=mounted), \
             patch.object(share_guard.os, "listdir", return_value=entries), \
             patch.object(share_guard.os, "readlink", return_value=ref), \
             patch("builtins.open", mock_open(read_data=mounts)):
            share_guard.check("/guest/files", ["1"])

    def test_empty_only(self):
        self.check()
        for args in [dict(entries=["unsaved"]), dict(real="/guest/link"), dict(mounted=True),
                     dict(mounts=b"1 2 3 / /guest/files rw\n"), dict(ref="/guest/files"),
                     dict(ref="/guest/files/work")]:
            with self.subTest(args=args), self.assertRaises(ValueError):
                self.check(**args)
