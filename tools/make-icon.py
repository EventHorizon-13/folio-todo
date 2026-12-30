# SPDX-License-Identifier: MPL-2.0
# Original Folio mark. Pillow is only a design-time tool, not a runtime dependency.
from pathlib import Path
from PIL import Image, ImageDraw
p=Path(__file__).resolve().parent
s=4
im=Image.new("RGBA",(256*s,256*s),(0,0,0,0))
d=ImageDraw.Draw(im)
def box(*b): return tuple(x*s for x in b)
def pts(seq): return [(x*s,y*s) for x,y in seq]
d.rounded_rectangle(box(12,12,244,244),radius=54*s,fill="#285D96")
d.rounded_rectangle(box(58,42,186,204),radius=14*s,fill="#F8FBFF")
d.polygon(pts([(144,42),(186,42),(186,84)]),fill="#285D96")
d.polygon(pts([(144,42),(186,84),(153,84),(144,75)]),fill="#B9D9F5")
for a,b in [((84,135),(112,162)),((112,162),(165,105))]:
 d.line(pts([a,b]),fill="#285D96",width=18*s)
 for x,y in (a,b):d.ellipse(box(x-9,y-9,x+9,y+9),fill="#285D96")
im.resize((256,256),Image.Resampling.LANCZOS).save(p/"folio.ico",sizes=[(16,16),(24,24),(32,32),(48,48),(64,64),(128,128),(256,256)])
