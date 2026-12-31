"""Turns the frames of a walkthrough into demo.gif."""
import sys
from pathlib import Path

from PIL import Image

out = Path(sys.argv[1])
paths = sorted((out / "frames").glob("*.png"))
frames = [Image.open(path).convert("RGB").crop((400, 0, 900, 860)) for path in paths]
durations = [int(path.stem.split("_")[1]) for path in paths]

# One palette for all frames, from a selection of them, avoids flickering.
selection = frames[:: max(1, len(frames) // 10)]
combined = Image.new("RGB", (500, 860 * len(selection)))
for i, frame in enumerate(selection):
    combined.paste(frame, (0, 860 * i))
palette = combined.quantize(256)
first, *rest = [frame.quantize(palette=palette, dither=Image.Dither.NONE) for frame in frames]
first.save(out / "demo.gif", save_all=True, append_images=rest, duration=durations, loop=0)
