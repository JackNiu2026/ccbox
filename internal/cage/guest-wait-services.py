import argparse
import json
import time
import urllib.error
import urllib.request
from pathlib import Path


def wait(config_path='/etc/claude-cage/browser-control.json', endpoints=None, timeout=60):
    token = json.loads(Path(config_path).read_text())['token']
    endpoints = endpoints or (
        ('http://127.0.0.1:16080/vnc.html', False),
        ('http://127.0.0.1:18500/health', True),
    )
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    started = time.monotonic()
    deadline = started + timeout
    stage = 'display'
    next_report = started + 10
    first_ready = {}
    while time.monotonic() < deadline:
        try:
            for address, browser in endpoints:
                stage = 'browser' if browser else 'display'
                remaining = deadline - time.monotonic()
                if remaining <= 0:
                    raise TimeoutError
                headers = {'Authorization': 'Bearer ' + token} if browser else {}
                request = urllib.request.Request(address, headers=headers)
                with opener.open(request, timeout=min(remaining, 2)) as response:
                    if browser:
                        data = json.loads(response.read(1024))
                        if not isinstance(data, dict) or data.get('ready') is not True:
                            raise ValueError('Browser is starting')
                    first_ready.setdefault(stage, int((time.monotonic() - started) * 1000))
            print('CCBox readiness ' + ' '.join(f'{key}_ms={value}' for key, value in first_ready.items()), flush=True)
            return
        except (OSError, ValueError, urllib.error.URLError):
            now = time.monotonic()
            if now >= deadline:
                break
            if now >= next_report:
                print(f'CCBox waiting for {stage} ({int(now - started)}s)', flush=True)
                next_report = now + 10
            time.sleep(min(0.2 if now - started < 20 else 1, deadline - now))
    raise SystemExit(f'CCBox {stage} service did not become ready in {timeout}s. Inspect the guest service logs and retry.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--cold', action='store_true')
    wait(timeout=180 if parser.parse_args().cold else 60)
