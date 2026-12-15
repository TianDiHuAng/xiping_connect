"""Build the two self-contained Qiping releases and include upstream notices."""
from pathlib import Path
import hashlib
import io
import os
import subprocess
import tarfile
import zipfile

root = Path(__file__).resolve().parent
os.chdir(root)
dist = Path('dist')
dist.mkdir(exist_ok=True)


def go(*args):
    return subprocess.check_output(['go', *args], text=True).strip()


licenses = {'Go': Path(go('env', 'GOROOT')) / 'LICENSE'}
for platform in ('windows','linux'):
    modules = subprocess.check_output(['go','list','-deps','-f','{{if .Module}}{{if .Module.Version}}{{.Module.Path}} {{.Module.Version}}|{{.Module.Dir}}{{end}}{{end}}','.'],
        text=True, env={**os.environ, 'CGO_ENABLED':'0','GOOS':platform,'GOARCH':'amd64'})
    for item in sorted(set(modules.splitlines())):
        if not item:
            continue
        module, folder = item.split('|',1)
        legal = [p for p in sorted(Path(folder).iterdir()) if p.is_file() and p.name.upper().startswith(('LICENSE','COPYING','NOTICE'))]
        if not legal:
            raise RuntimeError('Missing license for '+module)
        for notice in legal:
            licenses[module+' / '+notice.name] = notice
notices = dist / 'THIRD-PARTY.txt'
notices.write_text('\n\n'.join(name + '\n\n' + file.read_text(encoding='utf-8') for name, file in licenses.items()), encoding='utf-8')
for system, name in [('windows', 'Qiping.exe'), ('linux', 'qiping')]:
    env = {**os.environ, 'CGO_ENABLED': '0', 'GOOS': system, 'GOARCH': 'amd64'}
    subprocess.run(['go', 'build', '-trimpath', '-ldflags=-s -w', '-o', str(dist / name), '.'], env=env, check=True)

windows = dist / 'Qiping-0.2.0-windows-x64.zip'
linux = dist / 'Qiping-0.2.0-linux-x64.tar.gz'
common = [Path('README.md'), notices]
with zipfile.ZipFile(windows, 'w', zipfile.ZIP_DEFLATED) as archive:
    for path in [dist / 'Qiping.exe', *common]:
        archive.write(path, path.name)
with tarfile.open(linux, 'w:gz') as archive:
    for path in [dist / 'qiping', Path('virtual.sh'), *common]:
        data = path.read_bytes()
        if path.suffix == '.sh':
            data = data.replace(b'\r\n', b'\n')
        info = tarfile.TarInfo(path.name)
        info.mode = 0o644 if path in common else 0o755
        info.size = len(data)
        archive.addfile(info, io.BytesIO(data))
with zipfile.ZipFile(windows) as archive:
    assert archive.testzip() is None and archive.read('Qiping.exe') == (dist / 'Qiping.exe').read_bytes()
with tarfile.open(linux) as archive:
    assert archive.extractfile('qiping').read() == (dist / 'qiping').read_bytes()
    assert archive.getmember('qiping').mode == 0o755
source = dist / 'Qiping-0.2.0-source.zip'
with zipfile.ZipFile(source, 'w', zipfile.ZIP_DEFLATED) as archive:
    for pattern in ['*.go','go.mod','go.sum','*.mjs','*.py','*.sh','README.md','.gitignore','desktop/*.go','web/*','docs/**/*.md']:
        for path in sorted(Path('.').glob(pattern)):
            if path.is_file():
                archive.write(path)
    archive.write(notices, notices.name)
with zipfile.ZipFile(source) as archive:
    assert archive.testzip() is None and 'web/remote.mjs' in archive.namelist()
checksums = [hashlib.sha256(p.read_bytes()).hexdigest() + '  ' + p.name for p in (windows, linux, source)]
(dist / 'SHA256SUMS.txt').write_text('\n'.join(checksums) + '\n', encoding='ascii', newline='\n')
print(*checksums, sep='\n')
