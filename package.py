"""Package local builds. Only explicitly listed files enter an archive."""
import hashlib
import platform
from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED

base = Path(__file__).resolve().parent
dist = base / 'dist'
files = []
if platform.system() == 'Darwin':
    app = base / 'build' / '小Side.app'
    dest = dist / f'xiao-side-macos-{platform.machine()}.zip'
    with ZipFile(dest, 'w', ZIP_DEFLATED) as archive:
        for name in ['Info.plist', 'MacOS/XiaoSide', 'Resources/Board.icns',
                     'Resources/LICENSE', 'Resources/THIRD_PARTY_GO.txt',
                     '_CodeSignature/CodeResources']:
            path = app / 'Contents' / name
            archive.write(path, path.relative_to(app.parent))
    files.append(dest)
for cpu, label in [('amd64', 'x64'), ('arm64', 'arm64')]:
    src = dist / f'xiao-side-windows-{cpu}.exe'
    dest = dist / f'xiao-side-windows-{label}.zip'
    with ZipFile(dest, 'w', ZIP_DEFLATED) as archive:
        archive.write(src, '小Side.exe')
        archive.write(base / 'LICENSE', 'LICENSE')
        archive.write(base / 'THIRD_PARTY_GO.txt', 'THIRD_PARTY_GO.txt')
    files.append(dest)

with (dist / 'SHA256SUMS.txt').open('w', encoding='ascii') as sums:
    for path in sorted(files):
        with ZipFile(path) as archive:
            if archive.testzip() is not None:
                raise ValueError(f'Invalid archive: {path.name}')
        sums.write(f'{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.name}\n')
