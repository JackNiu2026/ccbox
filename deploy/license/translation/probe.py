"""Verify both directions with synthetic input on this host only."""
import argparse
import json
import re
import urllib.request

parser = argparse.ArgumentParser()
parser.add_argument("--port", type=int, default=5000)
parser.add_argument("--health", action="store_true")
args = parser.parse_args()
origin = f"http://127.0.0.1:{args.port}"
client = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def probe():
    with client.open(origin + "/languages", timeout=5) as response:
        pairs = {row["code"]: row["targets"] for row in json.load(response)}
    chinese = "zh-Hans" if "zh-Hans" in pairs else "zh"
    if chinese not in pairs.get("en", []) or "en" not in pairs.get(chinese, []):
        raise SystemExit("Missing en-zh or zh-en model")
    if args.health:
        return
    for source, target, text, pattern in (
        ("zh", "en", "请分析这段代码。", "[A-Za-z]{3}"),
        ("en", "zh", "How can I help you?", "[\u4e00-\u9fff]"),
    ):
        payload = json.dumps(dict(q=text, source=source, target=target, format="text"))
        req = urllib.request.Request(origin + "/translate", data=payload.encode(),
                                     headers={"Content-Type": "application/json"})
        with client.open(req, timeout=30) as response:
            if not re.search(pattern, json.load(response)["translatedText"]):
                raise SystemExit("Translation failed")
        print(source, "->", target, "OK")


if __name__ == "__main__":
    probe()
