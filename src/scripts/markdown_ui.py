#!/usr/bin/env python3
"""Check fitted Markdown tables across native window and split sizes."""
import base64
import json
import os
from pathlib import Path
import tempfile

from native_client import NativeApp

ROOT = Path(__file__).resolve().parents[1]


def main():
    binary = Path(os.environ.get("PLAINMARK_BINARY", ROOT / "build/plainmark")).resolve()
    source = (
        "# Markdown tables\n\nMention <br> literally.\n\n"
        "| Семейство | Производитель | Применение | Пример |\n| --- | --- | --- | --- |\n"
        "| **Микроконтроллеры общего назначения** | Texas Instruments | Встраиваемые устройства и датчики | Контроллер домашней автоматики |\n\n"
        "8. First\n9. Second\n10. Third\n11. Fourth\n"
    )
    with tempfile.TemporaryDirectory(prefix="plainmark-markdown-") as temp:
        base = Path(temp)
        notes = base / "notes"
        notes.mkdir()
        note = notes / "table.md"
        note.write_text(source)
        config = base / "config"
        config.mkdir()
        (config / "state.json").write_text(json.dumps({
            "version": 1, "sidebarVisible": False,
            "preferences": {"contentFontSize": 20, "colorMode": "light"},
        }))
        app = NativeApp(binary, base, config, notes)
        try:
            app.menu("View", "Preview")
            app.rpc("idle", timeout=10000)

            def node(label):
                return next(n for n in app.tree() if n.get("label") == label)

            def resize(width):
                bounds = {"x": 80, "y": 80, "width": width, "height": 850}
                app.window_command(Bounds=bounds)
                app.wait(lambda: app.rpc("windows")["windows"][0]["bounds"] == bounds, "resize failed")
                app.rpc("idle", timeout=10000)

            def check(fits):
                first = node("Семейство")["bounds"]
                assert first["height"] > 0, first
                if fits:
                    last = node("Пример")["bounds"]
                    assert last["height"] > 0 and last["width"] > 0, last
                app.rpc("input", events=[{
                    "type": "wheel", "x": first["x"] + 4, "y": first["y"] + 4,
                    "dx": 1000, "dy": 0, "precise": True,
                }])
                app.rpc("idle", timeout=10000)
                after = node("Семейство")["bounds"]
                assert (abs(after["x"] - first["x"]) < 1) == fits, (fits, first, after)

            resize(1220)
            check(True)
            assert node("Mention <br> literally.")
            resize(880)
            check(True)
            resize(1220)
            app.menu("View", "Split View")
            app.wait(lambda: any(n.get("key") == "editor" for n in app.tree()), "split missing")
            check(True)
            output = ROOT / "build/previews/table-native-split.png"
            output.parent.mkdir(parents=True, exist_ok=True)
            output.write_bytes(base64.b64decode(app.rpc("capture")["png"]))
            resize(940)
            check(False)
            assert note.read_text() == source, "rendering changed the note"
            app.quit()
        finally:
            app.close()
    print("PASS: native preview/split resize, wrapping, overflow scrolling, literal br; note unchanged")


if __name__ == "__main__":
    main()
