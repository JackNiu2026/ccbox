import unittest
from unittest.mock import patch
import display
import tempfile
from pathlib import Path

class Display(unittest.TestCase):
    def test_guards(self):
        with tempfile.TemporaryDirectory() as tmp:
            raw=Path(tmp)/"raw"
            self.assertIsNone(display.session(raw))
            for bad in (b"0"*31,b"a"*33,b"../bad",b"A"*32):
                raw.write_bytes(bad)
                self.assertIsNone(display.session(raw))
            raw.write_bytes(b"a"*32+b"\0")
            self.assertEqual(display.session(raw),"a"*32)
            self.assertFalse(display.accelerated(tmp))
            self.assertFalse(display.connectors(tmp))
    def test_auth(self):
        args=display.mirror("1"*32,"/home/profile/.vnc/passwd")
        for item in ("-localhost","VncAuth","-PasswordFile","15900","ccbox-gpu-"+"1"*32+"-0"):
            self.assertIn(item,args)
        self.assertNotIn("None",args)
        self.assertEqual(args[0],"/usr/bin/X0tigervnc")
    def test_no_device_or_crash_falls_back(self):
        with patch.object(display,"run_gpu",side_effect=OSError("lost")), patch.object(display.os,"execv") as call:
            display.start(["original","options"])
            call.assert_called_once_with("/usr/bin/Xtigervnc",["/usr/bin/Xtigervnc","original","options"])
    def test_no_session_starts_standard_server(self):
        with patch.object(display,"session",return_value=None), patch.object(display.os,"execv") as call:
            display.start([":77","-localhost","-AlwaysShared"])
            call.assert_called_once_with("/usr/bin/Xtigervnc",["/usr/bin/Xtigervnc",":77","-localhost","-AlwaysShared"])
    def test_randr_switch(self):
        with patch.object(display.os.path,"samefile",return_value=False), patch.object(display.subprocess,"run") as cmd, patch.object(display.os,"execv") as fallback, patch.object(display,"run_mode",return_value=0) as switch:
            for name in ("XWAYLAND0","XWAYLAND-1"):
                cmd.return_value.stdout=name+" connected 1440x900+0+0"
                display.randr(["--output","VNC-0","--mode","cage-1500x1050"])
                switch.assert_called_with([name,"cage-1500x1050"])
            fallback.assert_not_called()
            cmd.return_value.stdout="VNC-0 connected 1440x900+0+0"
            display.randr(["--output","VNC-0","--mode","old"])
            fallback.assert_called_once_with(display.REAL_RANDR,[display.REAL_RANDR,"--output","VNC-0","--mode","old"])
    def test_output_selection(self):
        args=["--output","VNC-0","--mode","cage-1500x1050"]
        self.assertEqual(display.resize_args(args,"XWAYLAND0")[1],"XWAYLAND0")
        self.assertEqual(display.resize_args(args,None),args)
        self.assertEqual(display.resize_args(["--addmode","VNC-0","a"],"XWAYLAND0"),["--addmode","XWAYLAND0","a"])
        self.assertEqual(display.resize_args(["--newmode","VNC-0"],"XWAYLAND0"),["--newmode","VNC-0"])

if __name__=="__main__":unittest.main()
