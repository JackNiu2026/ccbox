"""Verify a real RFB login and an uncompressed pixel update on the QA guest."""
import socket
import sys
import struct
from pathlib import Path
from Cryptodome.Cipher import DES

def check(condition, label):
    if not condition:
        raise RuntimeError(label)

with socket.create_connection(("127.0.0.1",15900),timeout=8) as conn:
    def read(count):
        data = bytearray()
        while len(data) < count:
            block = conn.recv(count-len(data))
            if not block:
                raise RuntimeError("RFB connection closed")
            data.extend(block)
        return bytes(data)

    def number(size):
        return int.from_bytes(read(size),"big")

    check(read(12)==b"RFB 003.008\n","RFB version")
    conn.sendall(b"RFB 003.008\n")
    check(read(number(1))==b"\x02","expected VncAuth only")
    conn.sendall(b"\x02")
    full_guest = len(sys.argv) == 2
    password = sys.stdin.buffer.read(8) if full_guest else b"test-rfb"
    key = bytes(int(f"{n:08b}"[::-1],2) for n in password)
    conn.sendall(DES.new(key, DES.MODE_ECB).encrypt(read(16)))
    check(number(4)==0,"VNC login")
    conn.sendall(b"\x01")
    w,h = number(2),number(2)
    pixel_bytes = read(16)[0]//8
    name = read(number(4))
    token = Path("/run/ccbox-gpu-id/session")
    gpu = sys.argv[1] == "gpu" if full_guest else token.is_file() and "ccbox_no_seat" not in Path("/proc/cmdline").read_text()
    if gpu:
        session = token.read_bytes().rstrip(b"\x00")
        check(name==b"ccbox-gpu-"+session+b"-0",f"unexpected GPU name {name!r}")
    else:
        check(not name.startswith(b"ccbox-gpu-"),"unexpected GPU overlay")
    check((w,h) == ((1280,800) if full_guest else (2880,1800)), "wrong geometry")
    conn.sendall(struct.pack(">BBHi",2,0,1,0))
    conn.sendall(struct.pack(">BBHHHH",3,0,0,0,32,32))
    check(read(2)==b"\0\0" and number(2)>0,"expected frame")
    x,y,width,height,encoding = struct.unpack(">HHHHi",read(12))
    check(encoding==0 and width*height>0,"missing raw pixels")
    print("CCBOX_RFB_PIXELS",w,h,len(read(width*height*pixel_bytes)),flush=True)
    from Xlib import X, display
    import time
    d = display.Display()
    root = d.screen().root
    check((w, h) == (d.screen().width_in_pixels, d.screen().height_in_pixels), "X11/RFB size mismatch")
    target = root.create_window(8,8,100,100,0,d.screen().root_depth,
                                override_redirect=True,event_mask=X.KeyPressMask)
    target.map()
    target.set_input_focus(X.RevertToParent,X.CurrentTime)
    d.sync()
    for down in (1,0):
        conn.sendall(struct.pack(">BBHI",4,down,0,ord("a")))
    deadline = time.monotonic()+3
    while time.monotonic() < deadline:
        if d.pending_events():
            event=d.next_event()
            if event.type==X.KeyPress and d.keycode_to_keysym(event.detail,0)==ord("a"):
                print("CCBOX_RFB_KEY",flush=True)
                break
        time.sleep(.01)
    else:
        raise RuntimeError("missing VNC key event")
    d.close()
