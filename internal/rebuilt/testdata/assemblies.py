"""Create two independent build instances of one nested reference resource."""
from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED

here = Path(__file__).resolve().parent
with ZipFile(here / "bin-true.3mf") as ref, ZipFile(here / "assembly.3mf", "w", ZIP_DEFLATED) as out:
    for name in ref.namelist():
        data = ref.read(name)
        if name.endswith(".model"):
            xml = data.decode().replace('unit="millimeter"', 'unit="centimeter"')
            resources = xml.index("</resources>")
            # Local mesh vertices are in the new centimetre unit. A scaled
            # component restores the original physical size before placement.
            xml = xml[:resources] + """
              <object id="3" type="model"><components>
                <component objectid="2" transform="0.1 0 0 0 0.1 0 0 0 0.1 1 2 3"/>
              </components></object>
              <object id="4" type="model"><components>
                <component objectid="3" transform="0 1 0 0 0 1 1 0 0 4 5 6"/>
              </components></object>
              </resources>
              <build>
                <item objectid="4" transform="0.8660254 0.5 0 -0.5 0.8660254 0 0 0 1 10 11 12"/>
                <item objectid="3" transform="1.2 0 0 0 1.2 0 0 0 1.2 22 33 44"/>
              </build></model>"""
            data = xml.encode()
        out.writestr(name, data)
