from pathlib import Path

app = Path(defines["app"])
files = [str(app)]
symlinks = {"Applications": "/Applications"}
icon = str(app / "Contents/Resources/AppIcon.icns")
background = defines["background"]
window_rect = ((180, 120), (540, 340))
icon_locations = {app.name: (130, 175), "Applications": (410, 175)}
icon_size = 80
text_size = 14
format = "UDZO"
