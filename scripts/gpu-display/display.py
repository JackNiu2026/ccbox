#!/usr/bin/python3 -I
"""One local CCBox browser screen. Ordinary desktops retain Xtigervnc.
DRM probe and Sway geometry adapted from Claude Cage a2410145
(Copyright 2026 Claude Cage contributors and Sylvain Zimmer, MIT; see NOTICE).
"""
import os
from pathlib import Path
import re
import socket
import struct
import subprocess
import sys
import time

RUNTIME = Path("/run/ccbox-gpu-browser")
REAL_RANDR = "/run/ccbox-gpu-tools/xrandr"
SESSION = Path("/run/ccbox-gpu-id/session")

def connectors(root='/sys/class/drm'):
    """virtio-gpu connectors (Virtual-N), in output order."""
    found = []
    try:
        names = os.listdir(root)
    except OSError:
        return found
    for name in names:
        m = re.match(r'^card[0-9]+-(Virtual-([0-9]+))$', name)
        if m:
            found.append((int(m.group(2)), m.group(1)))
    return [name for _, name in sorted(found)]


# DRM_IOCTL_VIRTGPU_GETPARAM (_IOWR('d', 0x43, 16 bytes)) for
# VIRTGPU_PARAM_3D_FEATURES.
VIRTGPU_GETPARAM = 0xc0106443
VIRTGPU_PARAM_3D_FEATURES = 1


def accelerated(root='/dev/dri'):
    """Whether the virtio-gpu device has 3D (virgl): asked of its render
    node. False for the 2D device, and where no render node answers."""
    try:
        names = sorted(n for n in os.listdir(root) if n.startswith('renderD'))
    except OSError:
        return False
    if not names:
        return False
    import ctypes
    import fcntl
    for name in names:
        try:
            fd = os.open(os.path.join(root, name), os.O_RDWR | os.O_CLOEXEC)
        except OSError:
            continue
        try:
            value = ctypes.c_uint64(0)
            fcntl.ioctl(fd, VIRTGPU_GETPARAM, struct.pack('QQ', VIRTGPU_PARAM_3D_FEATURES, ctypes.addressof(value)))
            return value.value != 0
        except OSError:
            continue  # not a virtio-gpu device
        finally:
            os.close(fd)
    return False

def session(raw=SESSION):
    try:
        value = raw.read_bytes().removesuffix(b"\x00")
    except OSError:
        return None
    return value.decode("ascii") if re.fullmatch(b"[0-9a-f]{32}", value) else None


def mirror(token, passwd):
    return ["/usr/bin/X0tigervnc", "-display", ":77", "-localhost",
            "-rfbport", "15900", "-SecurityTypes", "VncAuth",
            "-PasswordFile", passwd, "-AlwaysShared", "-AcceptSetDesktopSize=0",
            "-desktop", f"ccbox-gpu-{token}-0"]


def resize_args(args, output):
    result = list(args)
    if output and len(args) > 1 and args[0] in ("--output", "--addmode", "--delmode") and args[1] == "VNC-0":
        result[1] = output
    return result


# Preserve the previous picture over a rootful Xwayland mode switch.
# Adapted from Claude Cage gpu-display.py a2410145 (MIT).
COVER_LIMIT = 1.0
OUTPUT_SIZE = "CAGE_OUTPUT_SIZE"


def repeat_edge(picture, gc, width, height, new_width, new_height):
    """Fills picture right of width and below height, up to new_width by
    new_height, with its last column and then its last row repeated: the
    first copy one pixel wide, each next one twice what is filled."""
    x = width
    while x < new_width:
        size = 1 if x == width else min(x - width, new_width - x)
        picture.copy_area(gc, picture, width - 1 if x == width else width, 0, size, height, x, 0)
        x += size
    y = height
    while y < new_height:
        size = 1 if y == height else min(y - height, new_height - y)
        picture.copy_area(gc, picture, 0, height - 1 if y == height else height, new_width, size, 0, y)
        y += size


def switch_mode(d, output_name, mode_name):
    """Switches the output named output_name of the display d (an
    Xlib.display.Display) to the mode named mode_name.

    A rootful Xwayland gives its screen a new, empty pixmap at every switch.
    At an unchanged size the output goes on showing what it showed, but the
    screen holds only what is drawn after the switch, and a copy of the
    screen, such as a later switch to a new size takes, is black elsewhere.
    So there the screen's picture, windows included, is copied aside and
    back onto the new screen in one batch with the switch: the server
    handles a client's queued requests one after another and hands its next
    picture to the compositor only after them. At a new size the screen is empty
    until each client has drawn again, and clients that draw with the GPU,
    such as Chromium, show black frames of their own for up to about 200 ms
    after their window takes the new size. So there a window of this
    client's, override-redirect and without input, holds the screen's
    picture over everything from before the switch, as large as the larger
    of the two sizes, the strips the old picture does not reach filled with
    its last column and row. The server paints it again within the switch.

    The picture also goes back onto the screen itself in the batch, at
    either size. Xwayland scales its screen onto the output through a
    viewport whose source takes the screen's new size at the switch, while
    a buffer of that size goes out only with the next drawing on the screen;
    a commit in between, such as the one Xwayland makes when the output then
    takes the new size, sends the larger source with the smaller buffer, and
    sway ends the connection (source rectangle out of buffer bounds). Under
    a compositing manager such as xcompmgr -n the server draws nothing onto
    the screen by itself, the cover included, until the manager paints
    again; drawn here, the new buffer goes out with the switch.
    Returns the cover window, or None at an unchanged size; it stays until
    destroyed or until d closes.
    """
    from Xlib import X
    from Xlib.ext import randr
    root = d.screen().root
    resources = root.xrandr_get_screen_resources()
    offset, mode = 0, None
    for candidate in resources.modes:
        if resources.mode_names[offset:offset + candidate.name_length] == mode_name:
            mode = candidate
        offset += candidate.name_length
    if mode is None:
        raise ValueError(f'no mode {mode_name}')
    for output in resources.outputs:
        info = d.xrandr_get_output_info(output, resources.config_timestamp)
        if info.name == output_name:
            break
    else:
        raise ValueError(f'no output {output_name}')
    if not info.crtc:
        raise ValueError(f'{output_name} has no CRTC')
    crtc = d.xrandr_get_crtc_info(info.crtc, resources.config_timestamp)
    screen = root.get_geometry()
    resized = (mode.width, mode.height) != (screen.width, screen.height)
    width, height = max(screen.width, mode.width), max(screen.height, mode.height)
    cover = None
    # As xrandr does; here it also keeps other clients' drawing out of the
    # time between the copy of the picture and the switch.
    d.grab_server()
    picture = root.create_pixmap(width, height, screen.depth)
    gc = root.create_gc(subwindow_mode=X.IncludeInferiors, graphics_exposures=False)
    picture.copy_area(gc, root, 0, 0, screen.width, screen.height, 0, 0)
    if resized:
        repeat_edge(picture, gc, screen.width, screen.height, width, height)
        cover = root.create_window(0, 0, width, height, 0, screen.depth, X.InputOutput, X.CopyFromParent,
                                   background_pixmap=picture, override_redirect=True)
        if d.has_extension('SHAPE'):
            from Xlib.ext import shape
            # Pointer events go to the windows below.
            cover.shape_rectangles(shape.SO.Set, shape.SK.Input, X.Unsorted, 0, 0, [])
        cover.map()
    # Queued with its reply read afterwards, so a copy back goes out with it.
    request = randr.SetCrtcConfig(display=d.display, opcode=d.display.get_extension_major(randr.extname), defer=True,
                                  crtc=info.crtc, timestamp=X.CurrentTime, config_timestamp=resources.config_timestamp,
                                  x=crtc.x, y=crtc.y, mode=mode.id, rotation=crtc.rotation, outputs=list(crtc.outputs))
    root.copy_area(gc, picture, 0, 0, mode.width, mode.height, 0, 0)
    # A window keeps its background.
    picture.free()
    gc.free()
    d.ungrab_server()
    d.flush()
    request.reply()
    if request.status != 0:
        if cover:
            cover.destroy()
            d.flush()
        raise RuntimeError(f'{output_name} refused {mode_name} (RandR status {request.status})')
    return cover


def run_mode(argv):
    if len(argv) != 2:
        print(__doc__, file=sys.stderr)
        return 2
    from Xlib import X, display, error
    try:
        d = display.Display()
    except error.DisplayError as failure:
        print(f'CCBox display: {failure}', file=sys.stderr, flush=True)
        return 1
    root = d.screen().root
    try:
        # Before the switch: the output's report can come before the child
        # below runs.
        root.change_attributes(event_mask=X.PropertyChangeMask)
        cover = switch_mode(d, argv[0], argv[1])
    except (ValueError, RuntimeError, error.XError) as failure:
        print(f'CCBox display: {failure}', file=sys.stderr, flush=True)
        d.close()
        return 1
    if cover is None:
        d.close()
        return 0
    # The caller goes on at once. A child keeps the connection, and with it
    # the window over the screen, away from the caller's output pipes; the
    # server destroys the window when the connection closes.
    if os.fork():
        os._exit(0)
    os.setsid()
    null = os.open(os.devnull, os.O_RDWR)
    for fd in (0, 1, 2):
        os.dup2(null, fd)
    try:
        wait_output(d, root, COVER_LIMIT)
    except error.XError:
        pass
    os._exit(0)


def wait_output(d, root, limit):
    """Waits, at most limit seconds, until OUTPUT_SIZE on root is set anew to
    the screen's size: the display's output took it. From the output's mode
    change on, the QEMU head that shows it keeps its last picture while the
    clients draw at the new size (scripts/gpu-display/qemu/0007). Returns whether it was
    set. The caller has selected PropertyChangeMask on root."""
    import select
    from Xlib import X
    atom = d.intern_atom(OUTPUT_SIZE)
    deadline = time.monotonic() + limit
    while True:
        while d.pending_events():
            event = d.next_event()
            if event.type != X.PropertyNotify or event.atom != atom or event.state != X.PropertyNewValue:
                continue
            took = root.get_full_property(atom, X.AnyPropertyType)
            screen = root.get_geometry()
            value = took.value if took is not None else b''
            if isinstance(value, str):
                value = value.encode()
            if value == b'%dx%d' % (screen.width, screen.height):
                return True
        left = deadline - time.monotonic()
        if left <= 0:
            return False
        select.select([d.fileno()], [], [], left)


def randr(args):
    # Only inside the browser service's mount namespace. Do not replace
    # /usr/bin/xrandr on disk or alter other sessions.
    if os.path.samefile(REAL_RANDR, __file__):
        raise RuntimeError("invalid xrandr service mount")
    if len(args) >= 2 and args[1] == "VNC-0":
        reply = subprocess.run([REAL_RANDR, "--query"], capture_output=True, text=True, timeout=3)
        match = re.search(r"^(XWAYLAND-?[0-9]+) connected\b", reply.stdout, re.M)
        if match:
            args = resize_args(args, match.group(1))
            if len(args) == 4 and args[0] == "--output" and args[2] == "--mode":
                if run_mode([args[1], args[3]]) == 0:
                    return
    os.execv(REAL_RANDR, [REAL_RANDR, *args])


def wait_for(find, children, seconds=5):
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline:
        if any(p.poll() is not None for p in children):
            raise RuntimeError("graphics process exited")
        value = find()
        if value:
            return value
        time.sleep(.05)
    raise TimeoutError("graphics initialization timed out")


def ready():
    try:
        with socket.create_connection(("127.0.0.1", 15900), timeout=.5) as conn:
            return conn.recv(12).startswith(b"RFB ")
    except OSError:
        return False


def run_gpu(children, geometry):
    token = session()
    outputs = connectors()
    if not token or outputs != ["Virtual-1"] or not accelerated() or not Path("/run/seatd.sock").is_socket():
        return
    passwd = Path.home()/".vnc/passwd"
    if not passwd.is_file() or not Path("/usr/bin/X0tigervnc").is_file():
        return
    env = dict(os.environ, XDG_RUNTIME_DIR=str(RUNTIME), LIBSEAT_BACKEND="seatd",
               WLR_RENDERER="gles2", WLR_LIBINPUT_NO_DEVICES="1", WLR_NO_HARDWARE_CURSORS="1")
    config = RUNTIME/"sway.conf"
    config.write_text("output * bg #000000 solid_color\noutput * scale 1\ndefault_border none\n"
                      "xwayland disable\nfor_window [app_id=\".*\"] fullscreen enable\n")
    def launch(argv):
        children.append(subprocess.Popen(argv, env=env, stdin=subprocess.DEVNULL))
    def sock(pattern):
        return next((p for p in RUNTIME.glob(pattern) if p.is_socket()), None)
    launch(["/usr/bin/sway", "-c", str(config)])
    env["WAYLAND_DISPLAY"] = wait_for(lambda: sock("wayland-[0-9]*"), children).name
    ipc = wait_for(lambda: sock("sway-ipc.*"), children)
    def mode(size):
        subprocess.run(["/usr/bin/swaymsg", "-s", str(ipc), "--", "output", outputs[0],
                        "enable", "mode", "--custom", size], env=env, timeout=3, check=True)
    mode(geometry)
    launch(["/usr/bin/Xwayland", ":77", "-fullscreen", "-output", outputs[0], "-geometry",
            geometry, "-nolisten", "tcp", "-noreset"])
    env["DISPLAY"] = ":77"
    wait_for(lambda: Path("/tmp/.X11-unix/X77").is_socket(), children)
    def query():
        reply = subprocess.run(["/usr/bin/xrandr", "--query"], env=env, capture_output=True,
                               text=True, timeout=2)
        match = re.search(r"^XWAYLAND-?\d+ connected (?:primary )?(\d+x\d+)\+", reply.stdout, re.M)
        return match.group(1) if match else None
    size = wait_for(query, children)
    if Path("/usr/bin/xcompmgr").is_file():
        launch(["/usr/bin/xcompmgr", "-n"])
    launch(mirror(token, str(passwd)))
    wait_for(ready, children)
    # Keep a real pixel-bearing VNC connection for input and immediate fallback.
    # React only to root size changes, not to damage on every frame.
    from Xlib import X, display
    import select
    d = display.Display(":77")
    root = d.screen().root
    root.change_attributes(event_mask=X.StructureNotifyMask)
    d.sync()
    retries = 0
    while all(p.poll() is None for p in children[:-1]):
        # A lost mirror does not require killing Chromium or its display.
        if children[-1].poll() is not None:
            if retries >= 2:
                return
            retries += 1
            children.pop()
            launch(mirror(token, str(passwd)))
            wait_for(ready, children)
        if not d.pending_events() and not select.select([d.fileno()], [], [], .4)[0]:
            continue
        while d.pending_events():
            d.next_event()
        rect = root.get_geometry()
        current = f"{rect.width}x{rect.height}"
        if size != current:
            mode(current)
            size = current
            root.change_property(d.intern_atom(OUTPUT_SIZE), d.intern_atom("STRING"), 8, size.encode())
            d.flush()


def start(argv):
    children = []
    try:
        geometry = argv[argv.index("-geometry")+1] if "-geometry" in argv else "2880x1800"
        if re.fullmatch(r"[0-9]{3,4}x[0-9]{3,4}", geometry):
            run_gpu(children, geometry)
    except Exception as exc:
        print("CCBox display: using VNC:", type(exc).__name__, file=sys.stderr, flush=True)
    finally:
        for child in reversed(children):
            if child.poll() is None:
                child.terminate()
                try:
                    child.wait(timeout=2)
                except subprocess.TimeoutExpired:
                    child.kill()
                    child.wait()
    os.execv("/usr/bin/Xtigervnc", ["/usr/bin/Xtigervnc", *argv])


if __name__ == "__main__":
    if Path(sys.argv[0]).name == "xrandr":
        randr(sys.argv[1:])
    elif sys.argv[1:] == ["--wait-ready"]:
        # Avoid exhausting systemd's restart limit for Openbox or Chromium
        # while a slow renderer is still probing or falling back.
        wait_for(ready, [], seconds=45)
    else:
        start(sys.argv[1:])
