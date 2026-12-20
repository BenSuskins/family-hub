#!/usr/bin/env python3
import argparse
import re
from pathlib import Path


parser = argparse.ArgumentParser(description="Point the repository README at a marketing screenshot set.")
parser.add_argument("version")
version = parser.parse_args().version
if not re.fullmatch(r"[0-9]+(?:\.[0-9]+)*", version):
    parser.error("version must be a dotted numeric app version")

screenshots = Path(__file__).resolve().parent
home_image = screenshots / version / "01-home-iphone-6.3.png"
if not home_image.is_file() or home_image.stat().st_size == 0:
    parser.error(f"missing marketing image: {home_image}")

readme = screenshots.parents[2] / "docs" / "README.md"
image_path = f"../ios/marketing/screenshots/{version}/01-home-iphone-6.3.png"
gallery_path = f"../ios/marketing/screenshots/{version}/"
previous_hero = re.compile(
    r'^<img src="(?:ios\.png\?raw=true|\.\./ios/marketing/screenshots/[0-9.]+/01-home-iphone-6\.3\.png)"[^\n]*>\n'
    r'(?:\n\[Browse the full screenshot set\]\(\.\./ios/marketing/screenshots/[0-9.]+/\)\n)?',
    re.MULTILINE,
)
replacement = (
    f'<img src="{image_path}" alt="Family Hub Today screen" title="Family Hub Today" width="300">\n\n'
    f"[Browse the full screenshot set]({gallery_path})\n"
)
updated, count = previous_hero.subn(replacement, readme.read_text())
if count != 1:
    parser.error("expected exactly one marketing image in the repository README")
readme.write_text(updated)
print(f"README now links to marketing screenshots for {version}")
