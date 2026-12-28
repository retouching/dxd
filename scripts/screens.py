"""Put three screens of the site together for README.md: a laptop, a tablet and a phone. docs/agents/frontend.md says how to take them.

Usage: python scripts/screens.py <files.png> <album.png> <upload.png>
Needs: pillow, and Chrome or Chromium. The devices are in screens.html
"""

import shutil
import subprocess
import sys
from pathlib import Path
from tempfile import TemporaryDirectory

from PIL import Image

ROOT = Path(__file__).parent.parent
OUTPUT = ROOT / ".github/assets/screens.webp"
SIZE = (1660, 996)  # twice the size in the page, and the size of the body of screens.html
BROWSERS = ["google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome"]


def main(files, album, upload):
    browser = next(filter(None, map(shutil.which, BROWSERS)), None)
    if not browser:
        sys.exit("Chrome or Chromium is needed.")
    page = Path(__file__).with_suffix(".html").read_text(encoding="utf-8")
    pictures = {"ICON": ROOT / "web/public/favicon.svg", "FILES": files, "ALBUM": album, "UPLOAD": upload}
    for name, path in pictures.items():
        page = page.replace(f'src="{name}"', f'src="{Path(path).resolve().as_uri()}"')
    with TemporaryDirectory() as folder:
        source, shot = Path(folder, "page.html"), Path(folder, "shot.png")
        source.write_text(page, encoding="utf-8")
        options = ["--headless", f"--user-data-dir={folder}/profile", f"--screenshot={shot}", f"--window-size={SIZE[0]},{SIZE[1]}"]
        options += ["--force-device-scale-factor=2", "--default-background-color=00000000", "--hide-scrollbars", "--allow-file-access-from-files"]
        subprocess.run([browser, *options, source.as_uri()], check=True, capture_output=True, timeout=60)
        with Image.open(shot) as picture:
            picture.resize(SIZE, Image.Resampling.LANCZOS).save(OUTPUT, quality=88, method=6)


if __name__ == "__main__":
    main(*sys.argv[1:])
